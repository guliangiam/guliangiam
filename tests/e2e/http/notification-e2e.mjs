#!/usr/bin/env node
/**
 * Notification refactor E2E (round: notification-refactor-integration @ b42d79da).
 *
 * Scope: the unified publisher, delivery ledger, channel policies, template
 * centre, delivery worker and the personal inbox. Everything runs against a
 * real server + real PostgreSQL 18; external channels are terminated by a fake
 * SMTP sink or the process-local mock senders — no vendor endpoint is called.
 *
 * Usage:
 *   E2E_DSN='postgres://postgres@127.0.0.1:5432/guliangiam_e2e' \
 *   E2E_BASE_URL=http://127.0.0.1:8001 \
 *   node tests/e2e/http/notification-e2e.mjs
 *
 * Exit code 0 when every case passes, 1 otherwise (failed cases are reported).
 */
import { execFileSync, spawn } from "node:child_process";
import { createHash, randomBytes, randomUUID } from "node:crypto";
import { mkdirSync, writeFileSync } from "node:fs";
import net from "node:net";
import { dirname, resolve } from "node:path";

const BASE_URL = (process.env.E2E_BASE_URL || "http://127.0.0.1:8001").replace(/\/$/, "");
const DSN = process.env.E2E_DSN || "";
const APP_ROLE = process.env.E2E_APP_ROLE || "guliangiam_app";
const ADMIN_USERNAME = process.env.E2E_ADMIN_USERNAME || "admin";
const ADMIN_BOOTSTRAP_PASSWORD = process.env.E2E_ADMIN_BOOTSTRAP_PASSWORD || "Guliang@2026";
const ADMIN_PASSWORD = process.env.E2E_ADMIN_PASSWORD || "GuliangE2E@2026!x";
const ORG_SLUG = process.env.E2E_ORG_SLUG || "built-in";
const SMTP_PORT = Number(process.env.E2E_SMTP_PORT || 2525);
const SECOND_BINARY = process.env.E2E_BINARY || "";
const WORKER_WAIT_MS = Number(process.env.E2E_WORKER_WAIT_MS || 45000);
const RUN_ID = `ntf${Date.now().toString(36)}`;
const RESULT_PATH =
  process.env.E2E_RESULT_PATH ||
  resolve(process.cwd(), ".trae/documents/2026-12-20-notification-e2e/notification-e2e-results.json");

// ---------------------------------------------------------------------------
// infrastructure helpers
// ---------------------------------------------------------------------------

const CROCKFORD = "0123456789ABCDEFGHJKMNPQRSTVWXYZ";

/** Idempotency-Key must be a canonical ULID/UUIDv7 (ADR-018). */
function ulid() {
  let time = Date.now();
  let head = "";
  for (let i = 0; i < 10; i += 1) {
    head = CROCKFORD[time % 32] + head;
    time = Math.floor(time / 32);
  }
  const bytes = randomBytes(16);
  let tail = "";
  for (let i = 0; i < 16; i += 1) tail += CROCKFORD[bytes[i] % 32];
  return head + tail;
}

function sha256Hex(value) {
  return createHash("sha256").update(value).digest("hex");
}

/** Runs one SQL statement (or a BEGIN..COMMIT block) through psql. */
function psql(sqlText, options = {}) {
  if (!DSN) throw new Error("E2E_DSN 未设置：数据库断言需要真实库连接串");
  const args = [DSN, "-X", "-q", "-A", "-t", "-F", "\t", "-v", "ON_ERROR_STOP=1", "-c", sqlText];
  try {
    const out = execFileSync("psql", args, { encoding: "utf8", stdio: ["ignore", "pipe", "pipe"] });
    return { ok: true, out: out.trim() };
  } catch (error) {
    const detail = `${error.stderr || ""}${error.stdout || ""}${error.message || ""}`.trim();
    if (options.expectError) return { ok: false, err: detail };
    throw new Error(`psql 失败: ${detail.slice(0, 400)}`);
  }
}

function scalar(sqlText) {
  return psql(sqlText).out;
}

function sqlQuote(value) {
  return `'${String(value).replaceAll("'", "''")}'`;
}

const sleep = (ms) => new Promise((done) => setTimeout(done, ms));

async function waitFor(label, predicate, timeoutMs = WORKER_WAIT_MS, intervalMs = 1500) {
  const deadline = Date.now() + timeoutMs;
  let last;
  while (Date.now() < deadline) {
    last = await predicate();
    if (last) return last;
    await sleep(intervalMs);
  }
  throw new Error(`等待超时（${timeoutMs}ms）：${label}（最后一次结果 ${JSON.stringify(last)}）`);
}

/** Minimal SMTP sink: enough of RFC 5321 for net/smtp to complete a delivery. */
class FakeSMTP {
  constructor(port) {
    this.port = port;
    this.messages = [];
    this.server = null;
    this.sockets = new Set();
  }

  start() {
    return new Promise((resolveStart, rejectStart) => {
      if (this.server) return resolveStart();
      const server = net.createServer((socket) => {
        this.sockets.add(socket);
        socket.on("close", () => this.sockets.delete(socket));
        socket.write("220 fake-e2e ESMTP ready\r\n");
        let buffer = "";
        let inData = false;
        socket.on("data", (chunk) => {
          buffer += chunk.toString("utf8");
          for (;;) {
            if (inData) {
              const end = buffer.indexOf("\r\n.\r\n");
              if (end < 0) return;
              const body = buffer.slice(0, end);
              buffer = buffer.slice(end + 5);
              inData = false;
              this.messages.push(body);
              socket.write("250 2.0.0 Ok: queued as E2E\r\n");
              continue;
            }
            const lineEnd = buffer.indexOf("\r\n");
            if (lineEnd < 0) return;
            const line = buffer.slice(0, lineEnd);
            buffer = buffer.slice(lineEnd + 2);
            const verb = line.slice(0, 4).toUpperCase();
            if (verb === "EHLO") socket.write("250-fake-e2e\r\n250 HELP\r\n");
            else if (verb === "HELO") socket.write("250 fake-e2e\r\n");
            else if (verb.startsWith("MAIL")) socket.write("250 2.1.0 Ok\r\n");
            else if (verb.startsWith("RCPT")) socket.write("250 2.1.5 Ok\r\n");
            else if (verb === "DATA") {
              socket.write("354 End data with <CR><LF>.<CR><LF>\r\n");
              inData = true;
            } else if (verb === "QUIT") {
              socket.write("221 2.0.0 Bye\r\n");
              socket.end();
            } else socket.write("250 Ok\r\n");
          }
        });
      });
      server.once("error", rejectStart);
      server.listen(this.port, "127.0.0.1", () => {
        this.server = server;
        resolveStart();
      });
    });
  }

  stop() {
    return new Promise((resolveStop) => {
      if (!this.server) return resolveStop();
      for (const socket of this.sockets) socket.destroy();
      this.sockets.clear();
      const server = this.server;
      this.server = null;
      server.close(() => resolveStop());
    });
  }
}

// ---------------------------------------------------------------------------
// HTTP client (same contract as api-e2e.mjs: cookie jar + CSRF + ULID)
// ---------------------------------------------------------------------------

class Client {
  constructor(label) {
    this.label = label;
    this.cookies = new Map();
  }

  cookieHeader() {
    return [...this.cookies.entries()].map(([k, v]) => `${k}=${v}`).join("; ");
  }

  csrf() {
    return this.cookies.get("csrf_token") || this.cookies.get("__Host-csrf") || "";
  }

  absorb(headers) {
    const raw = headers.getSetCookie ? headers.getSetCookie() : [];
    for (const line of raw) {
      const [pair] = line.split(";");
      const index = pair.indexOf("=");
      if (index < 0) continue;
      const name = pair.slice(0, index).trim();
      const value = pair.slice(index + 1).trim();
      if (value === "" || /max-age=0/i.test(line)) this.cookies.delete(name);
      else this.cookies.set(name, value);
    }
  }

  async request(method, path, options = {}) {
    const upper = method.toUpperCase();
    const mutating = !["GET", "HEAD", "OPTIONS"].includes(upper);
    const headers = { Accept: "application/json", ...(options.headers || {}) };
    if (options.auth !== false) {
      const cookie = this.cookieHeader();
      if (cookie) headers.Cookie = cookie;
    }
    if (options.body !== undefined) headers["Content-Type"] = "application/json";
    if (mutating && options.csrf !== false && this.csrf()) headers["X-CSRF-Token"] = this.csrf();
    if (mutating && options.idempotency !== false) headers["Idempotency-Key"] = ulid();

    const started = Date.now();
    const response = await fetch(`${BASE_URL}${path}`, {
      method: upper,
      headers,
      body: options.body === undefined ? undefined : JSON.stringify(options.body),
      redirect: "manual",
    });
    this.absorb(response.headers);
    const text = await response.text();
    let json;
    try {
      json = text ? JSON.parse(text) : undefined;
    } catch {
      json = undefined;
    }
    CALLS.push({
      client: this.label,
      method: upper,
      path: path.split("?")[0],
      status: response.status,
      ms: Date.now() - started,
    });
    return { status: response.status, headers: response.headers, text, json };
  }

  get(path, options) {
    return this.request("GET", path, options);
  }
  post(path, body, options) {
    return this.request("POST", path, { ...options, body });
  }
  put(path, body, options) {
    return this.request("PUT", path, { ...options, body });
  }
  patch(path, body, options) {
    return this.request("PATCH", path, { ...options, body });
  }
  del(path, options) {
    return this.request("DELETE", path, options);
  }
}

const CALLS = [];
const RESULTS = [];
const AREAS = {
  prep: "0. 环境与会话准备",
  db: "1. 迁移与数据库（结构账本 / FORCE RLS / 约束）",
  channels: "2. 三渠道主链路（站内信/邮件/短信）",
  policy: "3. 策略与模板（收窄/重排/必达/渲染）",
  worker: "4. Worker（租约/退避/死信/幂等）",
  security: "5. 安全与可观测（脱敏/越权/审计/指标）",
};

/** Marks a case as blocked (not failed) when an earlier case did not produce its fixture. */
function need(value, label) {
  if (value === undefined || value === null || value === "") {
    throw new Error(`前置用例失败：缺少 ${label}`);
  }
  return value;
}

function assert(condition, message) {
  if (!condition) throw new Error(message);
}
function assertEqual(actual, expected, label) {
  if (actual !== expected) {
    throw new Error(`${label}: 期望 ${JSON.stringify(expected)}，实际 ${JSON.stringify(actual)}`);
  }
}
function assertStatus(response, expected, label) {
  const allowed = Array.isArray(expected) ? expected : [expected];
  if (!allowed.includes(response.status)) {
    throw new Error(
      `${label}: 期望 HTTP ${allowed.join("/")}，实际 ${response.status} body=${truncate(response.text)}`,
    );
  }
}
function truncate(value, size = 300) {
  const text = String(value ?? "");
  return text.length > size ? `${text.slice(0, size)}…` : text;
}
function errorCode(response) {
  return response.json?.error?.code;
}

async function run(area, title, fn) {
  const entry = {
    id: `${area}-${String(RESULTS.filter((r) => r.area === area).length + 1).padStart(2, "0")}`,
    area,
    areaLabel: AREAS[area],
    title,
  };
  const callsBefore = CALLS.length;
  const started = Date.now();
  try {
    const detail = await fn();
    Object.assign(entry, { status: "PASS", ms: Date.now() - started, detail: detail ?? null, calls: CALLS.slice(callsBefore) });
  } catch (error) {
    const message = error instanceof Error ? error.message : String(error);
    Object.assign(entry, {
      status: message.startsWith("前置用例失败") ? "BLOCKED" : "FAIL",
      ms: Date.now() - started,
      error: message,
      calls: CALLS.slice(callsBefore),
    });
  }
  RESULTS.push(entry);
  const mark = entry.status;
  console.log(`[${mark}] ${entry.id} ${title}${entry.error ? ` — ${entry.error}` : ""}`);
  return entry;
}

/** The direct-send payload exposes either `deliveries[]` or a single `id`. */
function deliveryIDOf(response) {
  const id = response.json?.deliveries?.[0] || response.json?.id;
  assert(id, `直发响应未返回投递 ID：${truncate(response.text)}`);
  const exists = scalar(
    `SELECT count(*) FROM guliangiam.notification_deliveries WHERE id=${sqlQuote(id)}`,
  );
  assertEqual(exists, "1", `投递 ${id} 未落库`);
  return id;
}

async function login(client, username, password) {
  await client.get(`/api/v1/auth/captcha-status?organizationId=${ORG_SLUG}`, { auth: false });
  return client.post("/api/v1/auth/login", { organizationSlug: ORG_SLUG, username, password });
}

async function loginAdmin(client) {
  let response = await login(client, ADMIN_USERNAME, ADMIN_PASSWORD);
  if (response.status === 401) {
    response = await login(client, ADMIN_USERNAME, ADMIN_BOOTSTRAP_PASSWORD);
    assertStatus(response, 200, "admin bootstrap login");
  } else {
    assertStatus(response, 200, "admin login");
  }
  if (response.json?.needUpdatePassword) {
    const change = await client.post("/api/v1/auth/password/change", {
      oldPassword: ADMIN_BOOTSTRAP_PASSWORD,
      newPassword: ADMIN_PASSWORD,
    });
    assertStatus(change, 200, "clear forced password change");
    client.cookies.clear();
    response = await login(client, ADMIN_USERNAME, ADMIN_PASSWORD);
    assertStatus(response, 200, "admin login after password change");
  }
  assert(response.json?.account?.id, "login response must carry account.id");
  return response.json;
}

const ctx = { runId: RUN_ID, orgId: "", adminId: "", smtp: new FakeSMTP(SMTP_PORT) };
const admin = new Client("admin");

// ---------------------------------------------------------------------------
// 0. session bootstrap (tenant id is required by every database assertion)
// ---------------------------------------------------------------------------
await run("prep", "管理员登录并准备两个收件用户（含已验证邮箱/手机）", async () => {
  const body = await loginAdmin(admin);
  ctx.orgId = body.organization?.id;
  ctx.adminId = body.account?.id;
  assert(ctx.orgId, "登录响应必须带 organization.id");
  ctx.userA = await createUser(`a`);
  ctx.userB = await createUser(`b`);
  return { orgId: ctx.orgId, userA: ctx.userA.id, userB: ctx.userB.id };
});

// ---------------------------------------------------------------------------
// 1. migrations / schema / RLS / constraints
// ---------------------------------------------------------------------------
await run("db", "通知结构版本已应用且账本连续（release 线为 V34，兼容更高版本）", async () => {
  const version = scalar(
    "SELECT max(version) FROM guliangiam.schema_migrations WHERE kind = 'structure'",
  );
  // release 线可能在 V33 之后继续前进（如 V34），这里只要求 V33 已应用且账本连续。
  assert(Number(version) >= 33, `结构迁移最大版本应 >= 33，实际 ${version}`);
  const dataVersion = scalar("SELECT coalesce(max(version), 0) FROM guliangiam.schema_migrations WHERE kind = 'data'");
  const gap = scalar(`
    SELECT count(*) FROM (
      SELECT version, lag(version) OVER (ORDER BY version) AS prev
      FROM guliangiam.schema_migrations WHERE kind = 'structure'
    ) s WHERE prev IS NOT NULL AND version <> prev + 1`);
  assertEqual(gap, "0", "结构账本版本连续性缺口数");
  const row = psql("SELECT name FROM guliangiam.schema_migrations WHERE kind='structure' AND version=33").out;
  return { structureVersion: version, dataVersion, name: row };
});

await run("db", "通知台账 10 张表全部存在", async () => {
  const expected = [
    "notification_events",
    "notification_templates",
    "notification_template_versions",
    "notification_channel_policies",
    "notification_channel_policy_items",
    "notification_deliveries",
    "notification_delivery_attempts",
    "notification_suppressions",
    "notification_provider_secrets",
    "notification_event_preferences",
  ];
  const out = scalar(
    `SELECT string_agg(table_name, ',' ORDER BY table_name) FROM information_schema.tables
     WHERE table_schema='guliangiam' AND table_name IN (${expected.map(sqlQuote).join(",")})`,
  );
  const found = out ? out.split(",") : [];
  const missing = expected.filter((name) => !found.includes(name));
  assertEqual(missing.length, 0, `缺失表 ${missing.join(",")}`);
  return { tables: found.length };
});

await run("db", "10 张表全部 ENABLE+FORCE RLS 且带 tenant_isolation 策略", async () => {
  const tables = scalar(
    `SELECT string_agg(relname, ',' ORDER BY relname) FROM pg_class c
     JOIN pg_namespace n ON n.oid = c.relnamespace
     WHERE n.nspname='guliangiam' AND c.relkind='r'
       AND c.relname IN ('notification_events','notification_templates','notification_template_versions',
         'notification_channel_policies','notification_channel_policy_items','notification_deliveries',
         'notification_delivery_attempts','notification_suppressions','notification_provider_secrets',
         'notification_event_preferences')
       AND c.relrowsecurity AND c.relforcerowsecurity`,
  );
  assertEqual((tables ? tables.split(",").length : 0), 10, "FORCE RLS 表数");
  const policies = scalar(
    `SELECT count(DISTINCT tablename) FROM pg_policies
     WHERE schemaname='guliangiam' AND policyname='tenant_isolation'
       AND tablename IN ('notification_events','notification_templates','notification_template_versions',
         'notification_channel_policies','notification_channel_policy_items','notification_deliveries',
         'notification_delivery_attempts','notification_suppressions','notification_provider_secrets',
         'notification_event_preferences')`,
  );
  assertEqual(policies, "10", "tenant_isolation 策略覆盖表数");
  const guards = scalar(
    `SELECT count(*) FROM pg_policies WHERE schemaname='guliangiam'
       AND policyname IN ('platform_default_insert_guard','platform_default_update_guard','platform_default_delete_guard')`,
  );
  return { forceRlsTables: 10, tenantPolicies: 10, platformDefaultGuards: Number(guards) };
});

await run("db", "租户隔离：应用角色在 orgA 语境下读不到 orgB 投递行，越界写入被 WITH CHECK 拒绝", async () => {
  assert(ctx.orgId, "缺少本租户 ID");
  const orgB = randomUUID();
  psql(`BEGIN;
    SET LOCAL row_security = off;
    INSERT INTO guliangiam.organizations (id, slug, display_name, status, created_at, updated_at, revision)
    VALUES (${sqlQuote(orgB)}, ${sqlQuote(`e2e-b-${RUN_ID}`)}, 'E2E B', 'active', now(), now(), 1);
    INSERT INTO guliangiam.notification_events (id, organization_id, idempotency_key, event_type, source, occurred_at, created_at)
    VALUES (gen_random_uuid(), ${sqlQuote(orgB)}, ${sqlQuote(`${RUN_ID}-b`)}, 'notifications.broadcast.sent', 'e2e', now(), now());
    COMMIT;`);
  const visible = (() => {
    const r = psql(`BEGIN;
      SET LOCAL ROLE ${APP_ROLE};
      SET LOCAL app.current_organization_id = ${sqlQuote(ctx.orgId)};
      SELECT count(*) FROM guliangiam.notification_events WHERE organization_id = ${sqlQuote(orgB)};
      COMMIT;`);
    // psql prints one row per statement; the SELECT is the last non-command row
    const lines = r.out.split("\n").map((line) => line.trim()).filter(Boolean);
    return lines[lines.length - 1];
  })();
  assertEqual(visible, "0", "跨租户可见行数");
  const insertDenied = psql(
    `BEGIN;
     SET LOCAL ROLE ${APP_ROLE};
     SET LOCAL app.current_organization_id = ${sqlQuote(ctx.orgId)};
     INSERT INTO guliangiam.notification_events (id, organization_id, idempotency_key, event_type, source, occurred_at, created_at)
     VALUES (gen_random_uuid(), ${sqlQuote(orgB)}, ${sqlQuote(`${RUN_ID}-forged`)}, 'notifications.broadcast.sent', 'e2e', now(), now());
     COMMIT;`,
    { expectError: true },
  );
  assert(!insertDenied.ok, "越界写入必须被 RLS WITH CHECK 拒绝");
  assert(/row-level security|violates/i.test(insertDenied.err), `拒绝原因应为 RLS：${truncate(insertDenied.err)}`);
  psql(`BEGIN; SET LOCAL row_security = off;
    DELETE FROM guliangiam.notification_events WHERE organization_id = ${sqlQuote(orgB)};
    DELETE FROM guliangiam.organizations WHERE id = ${sqlQuote(orgB)};
    COMMIT;`);
  return { crossTenantRows: 0, insertDenied: true };
});

await run("db", "唯一约束：(organization_id, idempotency_key) 与 (delivery_id, attempt_no) 重复即拒绝", async () => {
  assert(ctx.orgId, "缺少本租户 ID");
  const key = `${RUN_ID}-uniq`;
  psql(`INSERT INTO guliangiam.notification_events (id, organization_id, idempotency_key, event_type, source, occurred_at, created_at)
        VALUES (gen_random_uuid(), ${sqlQuote(ctx.orgId)}, ${sqlQuote(key)}, 'notifications.broadcast.sent', 'e2e', now(), now())`);
  const duplicate = psql(
    `INSERT INTO guliangiam.notification_events (id, organization_id, idempotency_key, event_type, source, occurred_at, created_at)
     VALUES (gen_random_uuid(), ${sqlQuote(ctx.orgId)}, ${sqlQuote(key)}, 'notifications.broadcast.sent', 'e2e', now(), now())`,
    { expectError: true },
  );
  assert(!duplicate.ok, "重复 idempotency_key 必须被唯一约束拒绝");
  assert(/duplicate key|unique/i.test(duplicate.err), `期望唯一约束错误：${truncate(duplicate.err)}`);
  psql(`DELETE FROM guliangiam.notification_events WHERE organization_id=${sqlQuote(ctx.orgId)} AND idempotency_key=${sqlQuote(key)}`);
  return { duplicateRejected: true };
});

await run("db", "CHECK 约束：status/channel/render_source/attempts 与租约配对不可绕过", async () => {
  assert(ctx.orgId, "缺少本租户 ID");
  const eventID = randomUUID();
  psql(`INSERT INTO guliangiam.notification_events (id, organization_id, idempotency_key, event_type, source, occurred_at, created_at)
        VALUES (${sqlQuote(eventID)}, ${sqlQuote(ctx.orgId)}, ${sqlQuote(`${RUN_ID}-ck`)}, 'notifications.broadcast.sent', 'e2e', now(), now())`);
  const base = (overrides) => `INSERT INTO guliangiam.notification_deliveries
      (id, organization_id, event_id, event_type, channel, content, recipient_enc, recipient_masked,
       idempotency_key, status, attempts, max_attempts, available_at, created_at, updated_at${overrides.extraCols || ""})
     VALUES (gen_random_uuid(), ${sqlQuote(ctx.orgId)}, ${sqlQuote(eventID)}, 'notifications.broadcast.sent',
       ${sqlQuote(overrides.channel || "email")}, 'body', 'enc', 'e***@example.test',
       ${sqlQuote(`${RUN_ID}-ck-${Math.random().toString(36).slice(2)}`)}, ${sqlQuote(overrides.status || "pending")},
       ${overrides.attempts ?? 0}, ${overrides.maxAttempts ?? 6}, now(), now(), now()${overrides.extraVals || ""})`;
  const cases = [
    { label: "非法 status", sql: base({ status: "bogus" }), pattern: /ck_notification_deliveries_status/ },
    { label: "非法 channel", sql: base({ channel: "pigeon" }), pattern: /ck_notification_deliveries_channel/ },
    { label: "attempts > max_attempts", sql: base({ attempts: 7, maxAttempts: 6 }), pattern: /ck_notification_deliveries_attempts/ },
    {
      label: "租约只写一半",
      sql: base({ extraCols: ", locked_by, lease_expires_at", extraVals: ", 'owner-x', NULL" }).replace(", NULL)", ")"),
      pattern: /ck_notification_deliveries_lease_pair/,
    },
  ];
  // The lease case needs locked_by set while lease_expires_at stays NULL; rebuild explicitly.
  cases[3].sql = `INSERT INTO guliangiam.notification_deliveries
      (id, organization_id, event_id, event_type, channel, content, recipient_enc, recipient_masked,
       idempotency_key, status, attempts, max_attempts, available_at, created_at, updated_at, locked_by)
     VALUES (gen_random_uuid(), ${sqlQuote(ctx.orgId)}, ${sqlQuote(eventID)}, 'notifications.broadcast.sent',
       'email', 'body', 'enc', 'e***@example.test', ${sqlQuote(`${RUN_ID}-lease`)}, 'pending', 0, 6, now(), now(), now(), 'owner-x')`;
  const rejected = [];
  for (const item of cases) {
    const result = psql(item.sql, { expectError: true });
    assert(!result.ok, `${item.label} 应被拒绝`);
    assert(item.pattern.test(result.err), `${item.label} 期望命中 ${item.pattern}，实际 ${truncate(result.err)}`);
    rejected.push(item.label);
  }
  psql(`DELETE FROM guliangiam.notification_deliveries WHERE event_id=${sqlQuote(eventID)};
        DELETE FROM guliangiam.notification_events WHERE id=${sqlQuote(eventID)};`);
  return { rejected };
});

await run("db", "尝试/抑制/密钥表：枚举、唯一键与非空校验生效", async () => {
  assert(ctx.orgId, "缺少本租户 ID");
  const eventID = randomUUID();
  const deliveryID = randomUUID();
  psql(`INSERT INTO guliangiam.notification_events (id, organization_id, idempotency_key, event_type, source, occurred_at, created_at)
        VALUES (${sqlQuote(eventID)}, ${sqlQuote(ctx.orgId)}, ${sqlQuote(`${RUN_ID}-att`)}, 'notifications.broadcast.sent', 'e2e', now(), now());
        INSERT INTO guliangiam.notification_deliveries
          (id, organization_id, event_id, event_type, channel, content, recipient_enc, recipient_masked, idempotency_key, status, available_at, created_at, updated_at)
        VALUES (${sqlQuote(deliveryID)}, ${sqlQuote(ctx.orgId)}, ${sqlQuote(eventID)}, 'notifications.broadcast.sent', 'email', 'body', 'enc', 'e***@example.test', ${sqlQuote(`${RUN_ID}-att-d`)}, 'pending', now(), now(), now());
        INSERT INTO guliangiam.notification_delivery_attempts (id, organization_id, delivery_id, attempt_no, status, error_class)
        VALUES (gen_random_uuid(), ${sqlQuote(ctx.orgId)}, ${sqlQuote(deliveryID)}, 1, 'sent', NULL);`);
  const dupAttempt = psql(
    `INSERT INTO guliangiam.notification_delivery_attempts (id, organization_id, delivery_id, attempt_no, status)
     VALUES (gen_random_uuid(), ${sqlQuote(ctx.orgId)}, ${sqlQuote(deliveryID)}, 1, 'sent')`,
    { expectError: true },
  );
  assert(!dupAttempt.ok && /duplicate key|unique/i.test(dupAttempt.err), `attempt_no 唯一键未生效：${truncate(dupAttempt.err)}`);
  const badAttemptStatus = psql(
    `INSERT INTO guliangiam.notification_delivery_attempts (id, organization_id, delivery_id, attempt_no, status)
     VALUES (gen_random_uuid(), ${sqlQuote(ctx.orgId)}, ${sqlQuote(deliveryID)}, 2, 'lost')`,
    { expectError: true },
  );
  assert(!badAttemptStatus.ok && /ck_notification_delivery_attempts_status/.test(badAttemptStatus.err), "attempt status 枚举未生效");
  const hash = sha256Hex(`e2e-${RUN_ID}@example.test`);
  psql(`INSERT INTO guliangiam.notification_suppressions
          (id, organization_id, scope_organization_id, channel, recipient_hash, reason, source, created_at, updated_at)
        VALUES (gen_random_uuid(), ${sqlQuote(ctx.orgId)}, ${sqlQuote(ctx.orgId)}, 'email', ${sqlQuote(hash)}, 'bounce', 'e2e', now(), now())`);
  const dupSuppression = psql(
    `INSERT INTO guliangiam.notification_suppressions
       (id, organization_id, scope_organization_id, channel, recipient_hash, reason, source, created_at, updated_at)
     VALUES (gen_random_uuid(), ${sqlQuote(ctx.orgId)}, ${sqlQuote(ctx.orgId)}, 'email', ${sqlQuote(hash)}, 'bounce', 'e2e', now(), now())`,
    { expectError: true },
  );
  assert(!dupSuppression.ok && /duplicate key|unique/i.test(dupSuppression.err), "抑制唯一键未生效");
  const badReason = psql(
    `INSERT INTO guliangiam.notification_suppressions
       (id, organization_id, scope_organization_id, channel, recipient_hash, reason, source, created_at, updated_at)
     VALUES (gen_random_uuid(), ${sqlQuote(ctx.orgId)}, ${sqlQuote(ctx.orgId)}, 'email', ${sqlQuote(sha256Hex("x" + RUN_ID))}, 'bored', 'e2e', now(), now())`,
    { expectError: true },
  );
  assert(!badReason.ok && /ck_notification_suppressions_reason/.test(badReason.err), "suppression reason 枚举未生效");
  psql(`DELETE FROM guliangiam.notification_suppressions WHERE recipient_hash=${sqlQuote(hash)};
        DELETE FROM guliangiam.notification_delivery_attempts WHERE delivery_id=${sqlQuote(deliveryID)};
        DELETE FROM guliangiam.notification_deliveries WHERE id=${sqlQuote(deliveryID)};
        DELETE FROM guliangiam.notification_events WHERE id=${sqlQuote(eventID)};`);
  return { attemptUnique: true, attemptStatus: true, suppressionUnique: true, suppressionReason: true };
});

await run("db", "模板：发布唯一索引与状态/时间一致性约束生效", async () => {
  assert(ctx.orgId, "缺少本租户 ID");
  const templateID = randomUUID();
  // The template centre may already own this (event, channel, locale) key from a
  // previous run; the constraint test needs a clean tuple.
  psql(`DELETE FROM guliangiam.notification_template_versions WHERE template_id IN (
          SELECT id FROM guliangiam.notification_templates
          WHERE scope_organization_id=${sqlQuote(ctx.orgId)} AND event_type='user.registration.e2e' AND channel='email' AND locale='zh-CN');
        DELETE FROM guliangiam.notification_templates
          WHERE scope_organization_id=${sqlQuote(ctx.orgId)} AND event_type='user.registration.e2e' AND channel='email' AND locale='zh-CN';
        INSERT INTO guliangiam.notification_templates (id, organization_id, scope_organization_id, event_type, channel, locale, created_at, updated_at)
        VALUES (${sqlQuote(templateID)}, ${sqlQuote(ctx.orgId)}, ${sqlQuote(ctx.orgId)}, 'user.registration.e2e', 'email', 'zh-CN', now(), now());
        INSERT INTO guliangiam.notification_template_versions
          (id, template_id, organization_id, scope_organization_id, version, status, body_template, checksum, published_at)
        VALUES (gen_random_uuid(), ${sqlQuote(templateID)}, ${sqlQuote(ctx.orgId)}, ${sqlQuote(ctx.orgId)}, 1, 'published', 'v1 {{username}}', 'ck1', now())`);
  const secondPublished = psql(
    `INSERT INTO guliangiam.notification_template_versions
       (id, template_id, organization_id, scope_organization_id, version, status, body_template, checksum, published_at)
     VALUES (gen_random_uuid(), ${sqlQuote(templateID)}, ${sqlQuote(ctx.orgId)}, ${sqlQuote(ctx.orgId)}, 2, 'published', 'v2', 'ck2', now())`,
    { expectError: true },
  );
  assert(!secondPublished.ok, "同模板第二个 published 版本必须被唯一索引拒绝");
  assert(/uq_notification_template_versions_one_published|duplicate key/i.test(secondPublished.err), `期望 one_published 索引：${truncate(secondPublished.err)}`);
  const publishedWithoutTime = psql(
    `INSERT INTO guliangiam.notification_template_versions
       (id, template_id, organization_id, scope_organization_id, version, status, body_template, checksum, published_at)
     VALUES (gen_random_uuid(), ${sqlQuote(templateID)}, ${sqlQuote(ctx.orgId)}, ${sqlQuote(ctx.orgId)}, 3, 'published', 'v3', 'ck3', NULL)`,
    { expectError: true },
  );
  assert(!publishedWithoutTime.ok && /ck_notification_template_versions_published_at/.test(publishedWithoutTime.err), "published 缺 published_at 未被拒绝");
  psql(`DELETE FROM guliangiam.notification_template_versions WHERE template_id=${sqlQuote(templateID)};
        DELETE FROM guliangiam.notification_templates WHERE id=${sqlQuote(templateID)};`);
  return { onePublished: true, publishedAtRequired: true };
});

// ---------------------------------------------------------------------------
// 2. three channels
// ---------------------------------------------------------------------------
async function createUser(suffix) {
  const username = `${RUN_ID}_${suffix}`;
  const created = await admin.post("/api/v1/users", {
    organizationId: ctx.orgId,
    username,
    userType: "normal",
    status: "active",
    isAdmin: false,
    needUpdatePassword: false,
    password: `E2eNtf@2026!${suffix}x`,
    profile: {
      displayName: `E2E notification ${suffix}`,
      email: `${username}@example.test`,
      phone: `+8613800${suffix === "a" ? "000101" : "000102"}`,
    },
  });
  assertStatus(created, 201, `create user ${suffix}`);
  const id = created.json?.id || created.json?.userId;
  assert(id, `create user ${suffix} 未返回 id: ${truncate(created.text)}`);
  // External channels only use verified contacts (notificationContactResolver);
  // mark both addresses verified so email/SMS planning is exercised for real.
  psql(`UPDATE guliangiam.user_profiles SET email_verified=true, phone_verified=true, updated_at=now()
        WHERE user_id=${sqlQuote(id)}`);
  return { id, username, password: `E2eNtf@2026!${suffix}x`, email: `${username}@example.test`, phone: `+8613800${suffix === "a" ? "000101" : "000102"}` };
}

await run("channels", "站内信：管理员广播发布后写入收件箱", async () => {
  const title = `E2E broadcast ${RUN_ID}`;
  const response = await admin.post("/api/v1/notifications/broadcast", {
    organizationId: ctx.orgId,
    userIds: [ctx.userA.id],
    category: "system",
    title,
    content: "通知模块重构 E2E 站内信",
    allowReply: true,
  });
  assertStatus(response, 201, "broadcast");
  ctx.broadcastTitle = title;
  assertEqual(response.json?.delivered, 1, "广播投递人数");
  // The inbox row and the ledger row are written in the same transaction.
  const delivery = psql(
    `SELECT id, status, render_source FROM guliangiam.notification_deliveries
     WHERE organization_id=${sqlQuote(ctx.orgId)} AND event_type='notifications.broadcast.sent'
       AND user_id=${sqlQuote(ctx.userA.id)} ORDER BY created_at DESC LIMIT 1`,
  ).out;
  assert(delivery, "广播应写入投递台账");
  const [deliveryID, status] = delivery.split("\t");
  assertEqual(status, "sent", "站内信台账状态（事务内即成功）");
  ctx.broadcastDeliveryID = deliveryID;
  return { delivered: 1, deliveryStatus: status };
});

await run("channels", "站内信：/me/notifications 可见且未读数为 1", async () => {
  need(ctx.broadcastTitle, "广播标题");
  const client = new Client("user-a");
  const logged = await login(client, ctx.userA.username, ctx.userA.password);
  assertStatus(logged, 200, "user-a login");
  ctx.userAClient = client;
  const list = await client.get("/api/v1/me/notifications?page=1&pageSize=20");
  assertStatus(list, 200, "list my notifications");
  const items = list.json?.items || [];
  const hit = items.find((item) => item.title === ctx.broadcastTitle);
  assert(hit, `收件箱未出现广播消息：${truncate(list.text)}`);
  ctx.inboxNotificationID = hit.id;
  const unread = await client.get("/api/v1/me/notifications/unread-count");
  assertStatus(unread, 200, "unread-count");
  assertEqual(unread.json?.count, 1, "未读数");
  return { notificationId: hit.id, unread: unread.json?.count };
});

await run("channels", "站内信：单条已读/未读与批量已读生效", async () => {
  need(ctx.inboxNotificationID, "收件箱消息 ID");
  const client = ctx.userAClient;
  const read = await client.post(`/api/v1/me/notifications/${ctx.inboxNotificationID}/read`);
  assertStatus(read, 200, "mark read");
  const afterRead = await client.get("/api/v1/me/notifications/unread-count");
  assertEqual(afterRead.json?.count, 0, "已读后未读数");
  const unread = await client.post(`/api/v1/me/notifications/${ctx.inboxNotificationID}/unread`);
  assertStatus(unread, 200, "mark unread");
  const afterUnread = await client.get("/api/v1/me/notifications/unread-count");
  assertEqual(afterUnread.json?.count, 1, "标记未读后未读数");
  const batch = await client.post("/api/v1/me/notifications/batch-read", { ids: [ctx.inboxNotificationID] });
  assertStatus(batch, 200, "batch-read");
  assertEqual(batch.json?.data?.count ?? batch.json?.count, 1, "批量已读条数");
  const all = await client.post("/api/v1/me/notifications/read-all");
  assertStatus(all, 200, "read-all");
  const finalCount = await client.get("/api/v1/me/notifications/unread-count");
  assertEqual(finalCount.json?.count, 0, "全部已读后未读数");
  return { single: true, batch: true, readAll: true };
});

await run("channels", "邮件渠道：SMTP sink 收到投递且台账 sent", async () => {
  await ctx.smtp.start();
  await ensureProvider("email", {
    name: `${RUN_ID}-smtp`,
    config: { host: "127.0.0.1", port: SMTP_PORT, from: "noreply@e2e.test" },
  });
  const before = ctx.smtp.messages.length;
  const sent = await admin.post("/api/v1/notifications", {
    organizationId: ctx.orgId,
    providerId: ctx.providers.email.id,
    recipient: `mail-${RUN_ID}@example.test`,
    subject: "E2E SMTP subject",
    content: "E2E SMTP body",
    variables: { title: "E2E SMTP subject", content: "E2E SMTP body" },
    eventKey: "notifications.broadcast.sent",
  });
  assertStatus(sent, 201, "direct send email");
  const deliveryID = deliveryIDOf(sent);
  ctx.emailDeliveryID = deliveryID;
  await waitFor("邮件投递 sent", () => {
    const row = psql(`SELECT status, attempts FROM guliangiam.notification_deliveries WHERE id=${sqlQuote(deliveryID)}`).out;
    return row.startsWith("sent\t") ? row : false;
  });
  await waitFor("SMTP sink 收到邮件", () => (ctx.smtp.messages.length > before ? true : false), 20000);
  const attempt = psql(
    `SELECT attempt_no, status FROM guliangiam.notification_delivery_attempts WHERE delivery_id=${sqlQuote(deliveryID)} ORDER BY attempt_no`,
  ).out;
  assertEqual(attempt, "1\tsent", "尝试明细");
  return { deliveryId: deliveryID, smtpMessages: ctx.smtp.messages.length - before, attempt };
});

await run("channels", "短信渠道：测试 Provider（mock）投递成功并留尝试记录", async () => {
  await ensureProvider("sms", { name: `${RUN_ID}-sms`, config: {} });
  const sent = await admin.post("/api/v1/notifications", {
    organizationId: ctx.orgId,
    providerId: ctx.providers.sms.id,
    recipient: "+8613900000103",
    content: "E2E SMS body",
    variables: { content: "E2E SMS body" },
    eventKey: "notifications.broadcast.sent",
  });
  assertStatus(sent, 201, "direct send sms");
  const deliveryID = deliveryIDOf(sent);
  await waitFor("短信投递 sent", () => {
    const row = psql(`SELECT status, attempts FROM guliangiam.notification_deliveries WHERE id=${sqlQuote(deliveryID)}`).out;
    return row.startsWith("sent\t") ? row : false;
  });
  const attempt = psql(
    `SELECT attempt_no, status FROM guliangiam.notification_delivery_attempts WHERE delivery_id=${sqlQuote(deliveryID)} ORDER BY attempt_no`,
  ).out;
  assertEqual(attempt, "1\tsent", "短信尝试明细");
  ctx.smsDeliveryID = deliveryID;
  return { deliveryId: deliveryID, attempt };
});

await run("channels", "直发兼容字段：subject/content 不带 variables 应可直接投递", async () => {
  // Direct send documents subject/content as its payload. The registry template
  // ({{title}}/{{content}}) takes precedence, so without explicit variables the
  // rendered body is empty and the request is rejected — the compatibility
  // fields are dead in practice.
  const response = await admin.post("/api/v1/notifications", {
    organizationId: ctx.orgId,
    providerId: ctx.providers.email.id,
    recipient: `legacy-${RUN_ID}@example.test`,
    subject: "E2E legacy subject",
    content: "E2E legacy body",
    eventKey: "notifications.broadcast.sent",
  });
  assertStatus(response, 201, "direct send with subject/content only");
  return { status: response.status };
});

await run("channels", "尝试明细接口：按投递返回 attempt_no/status/latency", async () => {
  const response = await admin.get(`/api/v1/notifications/${ctx.emailDeliveryID}/attempts?organizationId=${ctx.orgId}`);
  assertStatus(response, 200, "list attempts");
  const items = response.json?.items || response.json || [];
  assert(Array.isArray(items) && items.length >= 1, `尝试明细为空：${truncate(response.text)}`);
  const first = items[0];
  assert(first.attemptNo === 1 || first.attempt_no === 1, `attemptNo 不为 1：${truncate(JSON.stringify(first))}`);
  return { attempts: items.length };
});

await run("channels", "邮件失败：SMTP 不可达 → retry_wait 且记录 transient 错误", async () => {
  await ctx.smtp.stop();
  const sent = await admin.post("/api/v1/notifications", {
    organizationId: ctx.orgId,
    providerId: ctx.providers.email.id,
    recipient: `retry-${RUN_ID}@example.test`,
    subject: "E2E retry subject",
    content: "E2E retry body",
    variables: { title: "E2E retry subject", content: "E2E retry body" },
    eventKey: "notifications.broadcast.sent",
  });
  assertStatus(sent, 201, "direct send email (smtp down)");
  const deliveryID = deliveryIDOf(sent);
  ctx.retryDeliveryID = deliveryID;
  const row = await waitFor("进入 retry_wait", () => {
    const out = psql(
      `SELECT status, attempts, last_error_code, extract(epoch from (available_at - now()))::int
       FROM guliangiam.notification_deliveries WHERE id=${sqlQuote(deliveryID)}`,
    ).out;
    return out.startsWith("retry_wait\t") ? out : false;
  });
  const [status, attempts, code, delay] = row.split("\t");
  assertEqual(status, "retry_wait", "状态");
  assertEqual(attempts, "1", "尝试次数");
  assert(code && code !== "", "last_error_code 不能为空");
  const delaySeconds = Number(delay);
  assert(delaySeconds >= 40 && delaySeconds <= 120, `首次退避应约 60s，实际 ${delaySeconds}s`);
  return { status, attempts, code, delaySeconds };
});

await run("channels", "邮件恢复：指数退避后下一轮投递成功（attempts=2）", async () => {
  need(ctx.retryDeliveryID, "重试投递 ID");
  await ctx.smtp.start();
  psql(`UPDATE guliangiam.notification_deliveries SET available_at = now() - interval '1 second'
        WHERE id=${sqlQuote(ctx.retryDeliveryID)} AND status='retry_wait'`);
  const row = await waitFor("重试后 sent", () => {
    const out = psql(`SELECT status, attempts FROM guliangiam.notification_deliveries WHERE id=${sqlQuote(ctx.retryDeliveryID)}`).out;
    return out.startsWith("sent\t") ? out : false;
  });
  const attempts = psql(
    `SELECT string_agg(attempt_no || ':' || status, ',' ORDER BY attempt_no)
     FROM guliangiam.notification_delivery_attempts WHERE delivery_id=${sqlQuote(ctx.retryDeliveryID)}`,
  ).out;
  assertEqual(attempts, "1:failed,2:sent", "两次尝试明细");
  return { row, attempts };
});

await run("channels", "无可用 Provider：投递进入死信并保留 provider_unavailable 原因", async () => {
  const provider = await createProvider("email", {
    name: `${RUN_ID}-orphan`,
    config: { host: "127.0.0.1", port: SMTP_PORT, from: "noreply@e2e.test" },
  });
  const sent = await admin.post("/api/v1/notifications", {
    organizationId: ctx.orgId,
    providerId: provider.id,
    recipient: `orphan-${RUN_ID}@example.test`,
    subject: "E2E orphan subject",
    content: "E2E orphan body",
    variables: { title: "E2E orphan subject", content: "E2E orphan body" },
    eventKey: "notifications.broadcast.sent",
  });
  assertStatus(sent, 201, "direct send email (provider to be removed)");
  const deliveryID = deliveryIDOf(sent);
  // 投递台账不固化 providerId：Worker 在领取时按渠道重新解析候选 Provider，
  // 只删新建的这一条会 failover 到既有 SMTP Provider 并投递成功。为了让
  // “无可用 Provider” 前缀成立，删除孤儿 Provider 的同时临时停用同租户其他
  // email Provider，断言后再恢复。
  const others = psql(
    `SELECT COALESCE(string_agg(quote_literal(id::text), ','), '') FROM guliangiam.notification_providers
     WHERE organization_id=${sqlQuote(ctx.orgId)} AND provider_type='email' AND id<>${sqlQuote(provider.id)}`,
  ).out;
  psql(`DELETE FROM guliangiam.notification_providers WHERE id=${sqlQuote(provider.id)};
        UPDATE guliangiam.notification_providers SET is_enabled=false, updated_at=now()
        WHERE organization_id=${sqlQuote(ctx.orgId)} AND provider_type='email' AND id<>${sqlQuote(provider.id)};`);
  let row;
  try {
    row = await waitFor("进入 dead", () => {
      const out = psql(
        `SELECT status, last_error_code FROM guliangiam.notification_deliveries WHERE id=${sqlQuote(deliveryID)}`,
      ).out;
      return out.startsWith("dead\t") ? out : false;
    });
  } finally {
    if (others) {
      psql(`UPDATE guliangiam.notification_providers SET is_enabled=true, updated_at=now()
            WHERE id IN (${others})`);
    }
  }
  const [status, code] = row.split("\t");
  assertEqual(status, "dead", "状态");
  assertEqual(code, "provider_unavailable", "死信原因");
  ctx.deadDeliveryID = deliveryID;
  return { status, code };
});

await run("channels", "死信重放：POST /retry 重新入队并再次投递成功", async () => {
  need(ctx.deadDeliveryID, "死信投递 ID");
  const replay = await admin.post(`/api/v1/notifications/${ctx.deadDeliveryID}/retry?organizationId=${ctx.orgId}`, {
    reason: "E2E replay after provider restored",
  });
  assertStatus(replay, 200, "retry delivery");
  assertEqual(replay.json?.requested, 1, "请求重放条数");
  assert((replay.json?.enqueued || []).includes(ctx.deadDeliveryID), `未入队：${truncate(replay.text)}`);
  // Restore a working sender, then wait for the worker to pick the requeued row.
  await ensureProvider("email", { name: `${RUN_ID}-smtp`, config: { host: "127.0.0.1", port: SMTP_PORT, from: "noreply@e2e.test" } });
  const row = await waitFor("重放后 sent", () => {
    const out = psql(
      `SELECT status, attempts FROM guliangiam.notification_deliveries WHERE id=${sqlQuote(ctx.deadDeliveryID)}`,
    ).out;
    return out.startsWith("sent\t") ? out : false;
  });
  return { replay: replay.json, row };
});

// ---------------------------------------------------------------------------
// 3. policy & templates
// ---------------------------------------------------------------------------
await run("policy", "模板中心：创建 draft → 更新 → 提交 → 发布 → 退役", async () => {
  const created = await admin.post("/api/v1/notification-templates", {
    organizationId: ctx.orgId,
    eventType: "user.registered",
    channel: "email",
    locale: "zh-CN",
    content: {
      subjectTemplate: "欢迎 {{username}}",
      bodyTemplate: "<p>你好 {{username}}，来自 {{orgName}}</p>",
      format: "html",
      variables: [
        { name: "username", type: "string", required: true },
        { name: "orgName", type: "string", required: false },
      ],
      linkPattern: "/console/users",
    },
  });
  assertStatus(created, 201, "create template");
  const templateID = created.json?.id;
  const versionID = created.json?.version?.id || created.json?.versions?.[0]?.id;
  assert(templateID && versionID, `创建模板未返回 id/version：${truncate(created.text)}`);
  assertEqual(created.json?.version?.status, "draft", "初始版本状态");
  const checksum = created.json?.version?.checksum;
  assert(checksum, "版本必须带 checksum");

  const patched = await admin.patch(
    `/api/v1/notification-templates/${templateID}/versions/${versionID}?organizationId=${ctx.orgId}`,
    {
      content: {
        subjectTemplate: "欢迎 {{username}}",
        bodyTemplate: "<p>你好 {{username}}，来自 {{orgName}}（新版）</p>",
        format: "html",
        variables: [
          { name: "username", type: "string", required: true },
          { name: "orgName", type: "string", required: false },
        ],
        linkPattern: "/console/users",
      },
    },
  );
  assertStatus(patched, 200, "patch draft");

  const submitted = await admin.post(
    `/api/v1/notification-templates/${templateID}/versions/${versionID}/submit?organizationId=${ctx.orgId}`,
    {},
  );
  assertStatus(submitted, 200, "submit version");
  const published = await admin.post(
    `/api/v1/notification-templates/${templateID}/versions/${versionID}/publish?organizationId=${ctx.orgId}`,
    { reviewedBy: "e2e-admin" },
  );
  assertStatus(published, 200, "publish version");
  const detail = await admin.get(`/api/v1/notification-templates/${templateID}?organizationId=${ctx.orgId}`);
  assertStatus(detail, 200, "get template");
  const version = detail.json?.version || detail.json?.versions?.[0];
  assertEqual(version?.status, "published", "发布后版本状态");
  assert(version?.publishedAt, "发布后必须写 publishedAt");
  assert(version?.checksum !== checksum, "更新 draft 后 checksum 必须变化");
  ctx.template = { id: templateID, versionId: versionID };
  return { templateId: templateID, versionId: versionID, status: version?.status };
});

await run("policy", "已发布版本不可再改（PATCH 返回 4xx）", async () => {
  const patched = await admin.patch(
    `/api/v1/notification-templates/${ctx.template.id}/versions/${ctx.template.versionId}?organizationId=${ctx.orgId}`,
    { content: { subjectTemplate: "x", bodyTemplate: "y", format: "html" } },
  );
  assertStatus(patched, [400, 409, 422], "patch published version");
  return { status: patched.status, code: errorCode(patched) };
});

await run("policy", "同键模板再次创建：回到同一模板并追加新 draft 版本", async () => {
  const duplicate = await admin.post("/api/v1/notification-templates", {
    organizationId: ctx.orgId,
    eventType: "user.registered",
    channel: "email",
    locale: "zh-CN",
    content: { subjectTemplate: "dup", bodyTemplate: "dup", format: "text" },
  });
  assertStatus(duplicate, [200, 201], "re-create template key");
  assertEqual(duplicate.json?.version?.templateId, ctx.template.id, "必须复用同一模板（作用域键唯一）");
  assert(Number(duplicate.json?.version?.version) >= 2, `必须追加新版本，实际 ${duplicate.json?.version?.version}`);
  assertEqual(duplicate.json?.version?.status, "draft", "新版本状态");
  return { templateId: duplicate.json?.version?.templateId, version: duplicate.json?.version?.version };
});

await run("policy", "模板预览：locale 回退 + 变量转义（email HTML / 站内信实体）", async () => {
  const preview = await admin.post("/api/v1/notification-templates/preview", {
    organizationId: ctx.orgId,
    eventKey: "user.registered",
    userId: ctx.userA.id,
    locale: "en",
    variables: { username: "<img src=x onerror=alert(1)>", orgName: "ACME <b>" },
  });
  assertStatus(preview, 200, "preview template");
  const channels = preview.json?.channels || [];
  const email = channels.find((item) => item.channel === "email");
  const inapp = channels.find((item) => item.channel === "inapp");
  assert(email, `预览缺少 email 渠道：${truncate(preview.text)}`);
  assert(inapp, "预览缺少站内信渠道（兜底不可关闭）");
  assert(
    email.content.includes("&lt;img") && !email.content.includes("<img src=x"),
    `email 变量未做 HTML 转义：${truncate(email.content)}`,
  );
  assert(
    inapp.content.includes("&lt;img") && !inapp.content.includes("<img src=x"),
    `站内信变量未做实体化：${truncate(inapp.content)}`,
  );
  // Locale fell back to the zh-CN template we published (body carries 「新版」).
  assert(
    email.content.includes("新版"),
    `en 请求未回退 zh-CN 模板：${truncate(email.content)}`,
  );
  assertEqual(email.renderSource, "template", "预览 renderSource");
  return { channels: channels.map((item) => item.channel), emailSubject: email.subject };
});

await run("policy", "非法链接：javascript:/协议相对/绝对 URL 在渲染期被拒", async () => {
  const cases = ["javascript:alert(1)", "//evil.example/path", "https://evil.example/x"];
  const statuses = [];
  for (const link of cases) {
    const response = await admin.post("/api/v1/notification-templates/preview", {
      organizationId: ctx.orgId,
      eventKey: "user.registered",
      link,
      variables: { username: "u" },
    });
    assertStatus(response, 400, `preview link=${link}`);
    assertEqual(errorCode(response), "invalid_argument", `错误码 link=${link}`);
    statuses.push({ link, status: response.status });
  }
  return { rejected: statuses };
});

await run("policy", "平台默认 → 租户覆盖：items 收窄后短信不再入队，站内信兜底保留", async () => {
  // Control: an override without items exercises the same upsert path minus the
  // item rows, which isolates where the failure below comes from.
  const emptyItems = await admin.put(
    `/api/v1/notification-channel-policies/auth.password.changed?organizationId=${ctx.orgId}`,
    { enabled: true, items: [] },
  );
  assertStatus(emptyItems, 200, "upsert policy without items");

  const policy = await admin.put(`/api/v1/notification-channel-policies/auth.password.changed?organizationId=${ctx.orgId}`, {
    enabled: true,
    items: [
      { channel: "email", position: 0, priority: 10, weight: 100 },
      { channel: "sms", position: 1, priority: 20, weight: 100 },
    ],
  });
  assertStatus(policy, 200, "upsert policy");
  const listed = await admin.get(`/api/v1/notification-channel-policies?organizationId=${ctx.orgId}`);
  assertStatus(listed, 200, "list policies");
  const row = (listed.json?.items || listed.json || []).find((item) => item.eventType === "auth.password.changed");
  assert(row, `策略列表未包含写入项：${truncate(listed.text)}`);
  assertEqual((row.items || []).length, 2, "策略项数量");

  // Narrow further to email only: sms must disappear, inapp must stay.
  const narrowed = await admin.put(`/api/v1/notification-channel-policies/auth.password.changed?organizationId=${ctx.orgId}`, {
    enabled: true,
    items: [{ channel: "email", position: 0, priority: 10, weight: 100 }],
  });
  assertStatus(narrowed, 200, "narrow policy");

  const result = await changePassword(ctx.userA, ctx.userAClient);
  const channels = psql(
    `SELECT string_agg(channel, ',' ORDER BY channel) FROM guliangiam.notification_deliveries
     WHERE organization_id=${sqlQuote(ctx.orgId)} AND event_id=${sqlQuote(result.eventID)}`,
  ).out;
  assertEqual(channels, "email,inapp", "收窄后的渠道集合");
  ctx.policyEventID = result.eventID;
  return { channels, policyId: row.id ?? row.eventType };
});

await run("policy", "删除租户覆盖：恢复平台默认渠道集合", async () => {
  const removed = await admin.del(`/api/v1/notification-channel-policies/auth.password.changed?organizationId=${ctx.orgId}`);
  assertStatus(removed, 200, "delete policy");
  const listed = await admin.get(`/api/v1/notification-channel-policies?organizationId=${ctx.orgId}`);
  const row = (listed.json?.items || listed.json || []).find((item) => item.eventType === "auth.password.changed");
  assert(!row, "删除后策略列表不应再包含该事件");
  const result = await changePassword(ctx.userA, ctx.userAClient);
  const channels = psql(
    `SELECT string_agg(channel, ',' ORDER BY channel) FROM guliangiam.notification_deliveries
     WHERE organization_id=${sqlQuote(ctx.orgId)} AND event_id=${sqlQuote(result.eventID)}`,
  ).out;
  assertEqual(channels, "email,inapp,sms", "恢复后的渠道集合");
  return { channels };
});

await run("policy", "必达类别跳过用户退订，但渠道反馈抑制仍然生效", async () => {
  const emailHash = sha256Hex(ctx.userA.email.toLowerCase());
  // L3: user opt-out must be ignored for a mandatory event.
  psql(`INSERT INTO guliangiam.notification_suppressions
          (id, organization_id, scope_organization_id, channel, recipient_hash, reason, source, created_at, updated_at)
        VALUES (gen_random_uuid(), ${sqlQuote(ctx.orgId)}, ${sqlQuote(ctx.orgId)}, 'email', ${sqlQuote(emailHash)}, 'user_optout', 'e2e', now(), now())`);
  const optOut = await changePassword(ctx.userA, ctx.userAClient);
  const optOutChannels = psql(
    `SELECT string_agg(channel, ',' ORDER BY channel) FROM guliangiam.notification_deliveries
     WHERE organization_id=${sqlQuote(ctx.orgId)} AND event_id=${sqlQuote(optOut.eventID)}`,
  ).out;
  assert(optOutChannels.split(",").includes("email"), `必达类别不应被 user_optout 剔除：${optOutChannels}`);

  // Channel feedback (bounce) always wins, even for mandatory events.
  psql(`UPDATE guliangiam.notification_suppressions SET reason='bounce', updated_at=now()
        WHERE organization_id=${sqlQuote(ctx.orgId)} AND channel='email' AND recipient_hash=${sqlQuote(emailHash)}`);
  const bounce = await changePassword(ctx.userA, ctx.userAClient);
  const bounceChannels = psql(
    `SELECT string_agg(channel, ',' ORDER BY channel) FROM guliangiam.notification_deliveries
     WHERE organization_id=${sqlQuote(ctx.orgId)} AND event_id=${sqlQuote(bounce.eventID)}`,
  ).out;
  assert(!bounceChannels.split(",").includes("email"), `bounce 抑制必须生效：${bounceChannels}`);
  assert(bounceChannels.includes("inapp"), `站内信兜底必须保留：${bounceChannels}`);

  psql(`DELETE FROM guliangiam.notification_suppressions
        WHERE organization_id=${sqlQuote(ctx.orgId)} AND channel='email' AND recipient_hash=${sqlQuote(emailHash)}`);
  return { optOutChannels, bounceChannels };
});

await run("policy", "事件级订阅：用户偏好写入并可回读（L3 输入）", async () => {
  const client = ctx.userAClient;
  const updated = await client.put("/api/v1/me/notification-preferences", {
    preferences: [{ category: "system", channel: "email", enabled: false }],
  });
  assertStatus(updated, 200, "update preferences");
  const listed = await client.get("/api/v1/me/notification-preferences");
  assertStatus(listed, 200, "list preferences");
  const items = Array.isArray(listed.json) ? listed.json : listed.json?.items || [];
  const row = items.find((item) => item.category === "system" && item.channel === "email");
  assert(row && row.enabled === false, `偏好未落库：${truncate(listed.text)}`);
  return { preference: row };
});

await run("policy", "未登记事件键不可写策略（400）", async () => {
  const response = await admin.put(`/api/v1/notification-channel-policies/not.a.real.event?organizationId=${ctx.orgId}`, {
    enabled: true,
    items: [{ channel: "email", position: 0, priority: 10, weight: 100 }],
  });
  assertStatus(response, 400, "upsert unknown event policy");
  return { status: response.status, code: errorCode(response) };
});

await run("policy", "模板退役后不再参与渲染（预览回退注册表文案）", async () => {
  const retired = await admin.post(
    `/api/v1/notification-templates/${ctx.template.id}/versions/${ctx.template.versionId}/retire?organizationId=${ctx.orgId}`,
    {},
  );
  assertStatus(retired, 200, "retire version");
  const detail = await admin.get(`/api/v1/notification-templates/${ctx.template.id}?organizationId=${ctx.orgId}`);
  const versions = detail.json?.versions || [];
  const version = versions.find((item) => item.id === ctx.template.versionId) || detail.json?.version;
  assertEqual(version?.status, "retired", "退役后版本状态");
  const preview = await admin.post("/api/v1/notification-templates/preview", {
    organizationId: ctx.orgId,
    eventKey: "user.registered",
    userId: ctx.userA.id,
    locale: "zh-CN",
    variables: { username: "u" },
  });
  assertStatus(preview, 200, "preview after retire");
  const email = (preview.json?.channels || []).find((item) => item.channel === "email");
  assert(email && !email.content.includes("新版"), `退役模板仍被使用：${truncate(email?.content)}`);
  return { status: version?.status, fallbackSource: email?.renderSource };
});

// ---------------------------------------------------------------------------
// 4. worker
// ---------------------------------------------------------------------------
await run("worker", "租约领取：投递完成后释放租约并推进 revision", async () => {
  const row = psql(
    `SELECT status, attempts, locked_by IS NULL, revision, sent_at IS NOT NULL
     FROM guliangiam.notification_deliveries WHERE id=${sqlQuote(ctx.emailDeliveryID)}`,
  ).out;
  const [status, attempts, leaseFreed, revision, sentAt] = row.split("\t");
  assertEqual(status, "sent", "状态");
  assertEqual(leaseFreed, "t", "投递结束后必须释放租约");
  assertEqual(sentAt, "t", "sent_at 必须有值");
  assert(Number(revision) >= 2, `revision 应至少推进一次，实际 ${revision}`);
  return { status, attempts, leaseFreed, revision };
});

await run("worker", "过期租约回收：processing+过期 lease 被重新领取且只产生一次尝试", async () => {
  const sent = await admin.post("/api/v1/notifications", {
    organizationId: ctx.orgId,
    providerId: ctx.providers.sms.id,
    recipient: "+8613900000104",
    content: "E2E lease reclaim",
    variables: { content: "E2E lease reclaim" },
    eventKey: "notifications.broadcast.sent",
  });
  assertStatus(sent, 201, "direct send (lease reclaim)");
  const deliveryID = deliveryIDOf(sent);
  const moved = psql(
    `UPDATE guliangiam.notification_deliveries
     SET status='processing', locked_by='e2e-dead-owner', locked_at=now() - interval '10 minutes',
         lease_expires_at=now() - interval '5 minutes', updated_at=now()
     WHERE id=${sqlQuote(deliveryID)} AND status='pending' RETURNING id`,
  ).out;
  assert(moved, "投递行已被 worker 抢先处理，无法构造过期租约场景");
  const row = await waitFor("回收后 sent", () => {
    const out = psql(`SELECT status, attempts FROM guliangiam.notification_deliveries WHERE id=${sqlQuote(deliveryID)}`).out;
    return out.startsWith("sent\t") ? out : false;
  });
  const attempts = psql(
    `SELECT count(*) || ':' || coalesce(min(attempt_no), 0) FROM guliangiam.notification_delivery_attempts WHERE delivery_id=${sqlQuote(deliveryID)}`,
  ).out;
  assertEqual(attempts, "1:1", "回收后只应有 1 条 attempt_no=1 的尝试");
  return { row, attempts };
});

await run("worker", "死信：max_attempts=1 时首次永久失败立即进入 dead", async () => {
  await ctx.smtp.stop();
  const sent = await admin.post("/api/v1/notifications", {
    organizationId: ctx.orgId,
    providerId: ctx.providers.email.id,
    recipient: `dead-${RUN_ID}@example.test`,
    subject: "E2E dead subject",
    content: "E2E dead body",
    variables: { title: "E2E dead subject", content: "E2E dead body" },
    eventKey: "notifications.broadcast.sent",
  });
  assertStatus(sent, 201, "direct send (dead)");
  const deliveryID = deliveryIDOf(sent);
  psql(`UPDATE guliangiam.notification_deliveries SET max_attempts=1 WHERE id=${sqlQuote(deliveryID)} AND status='pending'`);
  const row = await waitFor("进入 dead", () => {
    const out = psql(
      `SELECT status, attempts, dead_at IS NOT NULL, last_error_code FROM guliangiam.notification_deliveries WHERE id=${sqlQuote(deliveryID)}`,
    ).out;
    return out.startsWith("dead\t") ? out : false;
  });
  const [status, attempts, deadAt, code] = row.split("\t");
  assertEqual(status, "dead", "状态");
  assertEqual(deadAt, "t", "dead_at 必须有值");
  assert(code && code !== "", "死信必须保留错误码");
  await ctx.smtp.start();
  return { status, attempts, code };
});

await run("worker", "指数退避：第二次失败把可用时间推后到约 120s", async () => {
  await ctx.smtp.stop();
  // 前面 channels-08/09/10 已把共享 email Provider 打到熔断（冷却 60s）。
  // 本用例自带一个新 Provider，避免旧熔断状态把退避断言变成等待冷却。
  const backoffProvider = await createProvider("email", {
    name: `${RUN_ID}-backoff`,
    config: { host: "127.0.0.1", port: SMTP_PORT, from: "noreply@e2e.test" },
  });
  const sent = await admin.post("/api/v1/notifications", {
    organizationId: ctx.orgId,
    providerId: backoffProvider.id,
    recipient: `backoff-${RUN_ID}@example.test`,
    subject: "E2E backoff",
    content: "E2E backoff body",
    variables: { title: "E2E backoff", content: "E2E backoff body" },
    eventKey: "notifications.broadcast.sent",
  });
  assertStatus(sent, 201, "direct send (backoff)");
  const deliveryID = deliveryIDOf(sent);
  await waitFor("首次 retry_wait", () => {
    const out = psql(`SELECT status FROM guliangiam.notification_deliveries WHERE id=${sqlQuote(deliveryID)}`).out;
    return out === "retry_wait" ? out : false;
  });
  psql(`UPDATE guliangiam.notification_deliveries SET available_at=now() - interval '1 second'
        WHERE id=${sqlQuote(deliveryID)} AND status='retry_wait'`);
  const row = await waitFor("第二次 retry_wait 且 attempts=2", () => {
    const out = psql(
      `SELECT attempts, extract(epoch from (available_at - now()))::int
       FROM guliangiam.notification_deliveries WHERE id=${sqlQuote(deliveryID)} AND status='retry_wait'`,
    ).out;
    return out.startsWith("2\t") ? out : false;
  });
  const [attempts, delay] = row.split("\t");
  const delaySeconds = Number(delay);
  assert(delaySeconds >= 90 && delaySeconds <= 180, `第二次退避应约 120s，实际 ${delaySeconds}s`);
  await ctx.smtp.start();
  // Leave no retry_wait rows behind: force the next attempt to succeed.
  psql(`UPDATE guliangiam.notification_deliveries SET available_at=now() - interval '1 second'
        WHERE id=${sqlQuote(deliveryID)} AND status='retry_wait'`);
  await waitFor("退避后最终 sent", () => {
    const out = psql(`SELECT status FROM guliangiam.notification_deliveries WHERE id=${sqlQuote(deliveryID)}`).out;
    return out === "sent" ? out : false;
  });
  return { attempts, delaySeconds };
});

await run("worker", "重放幂等：对已 sent 的投递再次重放被拒绝且不重复入队", async () => {
  need(ctx.deadDeliveryID, "死信投递 ID");
  const replay = await admin.post(`/api/v1/notifications/${ctx.deadDeliveryID}/retry?organizationId=${ctx.orgId}`, {
    reason: "E2E second replay must be rejected",
  });
  assertStatus(replay, 200, "retry sent delivery");
  assertEqual((replay.json?.enqueued || []).length, 0, "已 sent 的投递不应再次入队");
  assertEqual((replay.json?.failed || []).length, 1, "应报告 1 条失败");
  const attemptCount = psql(
    `SELECT count(*) FROM guliangiam.notification_delivery_attempts WHERE delivery_id=${sqlQuote(ctx.deadDeliveryID)} AND status='sent'`,
  ).out;
  assert(Number(attemptCount) >= 1, "重放被拒不应新增投递");
  return { replay: replay.json, sentAttempts: attemptCount };
});

if (SECOND_BINARY) {
  await run("worker", "多实例并发：两个 worker 同库轮询，同一投递不重复发送", async () => {
    const ids = [];
    for (let index = 0; index < 12; index += 1) {
      const response = await admin.post("/api/v1/notifications", {
        organizationId: ctx.orgId,
        providerId: ctx.providers.sms.id,
        recipient: `+86139000002${String(index).padStart(2, "0")}`,
        content: `E2E multi-instance ${index}`,
        variables: { content: `E2E multi-instance ${index}` },
        eventKey: "notifications.broadcast.sent",
      });
      assertStatus(response, 201, `direct send #${index}`);
      ids.push(deliveryIDOf(response));
    }
    const child = spawn(SECOND_BINARY, [], {
      env: { ...process.env, HTTP_PORT: "8002" },
      stdio: "ignore",
      detached: false,
    });
    try {
      // The second instance must actually be listening before the contention window starts.
      await waitFor("第二个实例存活", async () => {
        try {
          const health = await fetch("http://127.0.0.1:8002/healthz");
          return health.ok ? true : false;
        } catch {
          return false;
        }
      }, 30000);
      await sleep(5000);
      const inList = ids.map((id) => sqlQuote(id)).join(",");
      const pending = await waitFor("全部投递完成", () => {
        const out = psql(
          `SELECT count(*) FROM guliangiam.notification_deliveries WHERE id IN (${inList}) AND status IN ('pending','processing','retry_wait')`,
        ).out;
        return out === "0" ? out : false;
      }, 120000);
      const duplicates = scalar(
        `SELECT count(*) FROM (
           SELECT delivery_id FROM guliangiam.notification_delivery_attempts
           WHERE delivery_id IN (${inList}) GROUP BY delivery_id HAVING count(*) > 1
         ) d`,
      );
      const attempts = scalar(
        `SELECT string_agg(attempts::text, ',' ORDER BY attempts) FROM guliangiam.notification_deliveries WHERE id IN (${inList})`,
      );
      assertEqual(duplicates, "0", "重复尝试的投递数");
      assert(attempts.split(",").every((value) => value === "1"), `每条投递应只尝试一次，实际 ${attempts}`);
      assertEqual(pending, "0", "残留未完成投递数");
      return { deliveries: ids.length, duplicates, attempts };
    } finally {
      child.kill("SIGTERM");
      await sleep(1500);
      if (!child.killed) child.kill("SIGKILL");
    }
  });
}

// ---------------------------------------------------------------------------
// 5. security & observability
// ---------------------------------------------------------------------------
await run("security", "收件人脱敏：管理面台账只返回掩码，不回传原地址", async () => {
  const response = await admin.get(`/api/v1/notifications?page=1&pageSize=50&organizationId=${ctx.orgId}`);
  assertStatus(response, 200, "list notifications");
  const items = response.json?.items || [];
  const row = items.find((item) => item.id === ctx.emailDeliveryID);
  assert(row, `台账未包含目标投递（共 ${items.length} 行）`);
  assert(row.recipientMasked && row.recipientMasked.includes("*"), `recipientMasked 未脱敏：${row.recipientMasked}`);
  assert(!String(row.recipientMasked).includes(`mail-${RUN_ID}@example.test`), "掩码不得包含完整地址");
  assertEqual(row.recipientSet, true, "recipientSet");
  assert(!JSON.stringify(row).includes(`mail-${RUN_ID}@example.test`), "台账响应不得泄露完整收件人");
  return { masked: row.recipientMasked };
});

await run("security", "未认证访问个人收件箱返回 401", async () => {
  const anonymous = new Client("anonymous");
  const response = await anonymous.get("/api/v1/me/notifications");
  assertStatus(response, 401, "anonymous /me/notifications");
  return { status: response.status };
});

await run("security", "普通用户无通知权限：管理面台账返回 403", async () => {
  const response = await ctx.userAClient.get(`/api/v1/notifications?page=1&pageSize=10&organizationId=${ctx.orgId}`);
  assertStatus(response, 403, "user /api/v1/notifications");
  return { status: response.status, code: errorCode(response) };
});

await run("security", "伪造 organizationId：普通用户即使伪造租户也被授权拒绝且不落库", async () => {
  const forged = randomUUID();
  const response = await ctx.userAClient.post("/api/v1/notifications/broadcast", {
    organizationId: forged,
    userIds: [ctx.userA.id],
    category: "system",
    title: `E2E forged org ${RUN_ID}`,
    content: "forged tenant must be ignored",
  });
  assertStatus(response, 403, "forged-org broadcast without permission");
  const events = scalar(
    `SELECT count(*) FROM guliangiam.notification_events WHERE organization_id=${sqlQuote(forged)}`,
  );
  assertEqual(events, "0", "伪造租户下不应写入任何行");
  const ownEvents = scalar(
    `SELECT count(*) FROM guliangiam.notification_events
     WHERE organization_id=${sqlQuote(ctx.orgId)} AND event_type='notifications.broadcast.sent'
       AND idempotency_key LIKE '%${RUN_ID}%'`,
  );
  return { forgedOrgEvents: events, ownEvents };
});

await run("security", "IDOR：读取他人收件箱消息返回 404", async () => {
  const other = await createUser("c");
  const title = `E2E idor ${RUN_ID}`;
  const broadcast = await admin.post("/api/v1/notifications/broadcast", {
    organizationId: ctx.orgId,
    userIds: [other.id],
    category: "system",
    title,
    content: "idor target",
  });
  assertStatus(broadcast, 201, "broadcast to other user");
  const row = psql(
    `SELECT id FROM guliangiam.notification_deliveries
     WHERE organization_id=${sqlQuote(ctx.orgId)} AND user_id=${sqlQuote(other.id)} AND channel='inapp'
     ORDER BY created_at DESC LIMIT 1`,
  ).out;
  assert(row, "未找到他人收件箱消息");
  const response = await ctx.userAClient.get(`/api/v1/me/notifications/${row}`);
  assertStatus(response, 404, "cross-user read");
  return { status: response.status, code: errorCode(response) };
});

await run("security", "Provider 审计：actor / ip / request-id 落库（不含凭据）", async () => {
  const requestID = `e2e-req-${RUN_ID}`;
  const sent = await admin.post(
    "/api/v1/notifications/test-send",
    {
      organizationId: ctx.orgId,
      providerId: ctx.providers.sms.id,
      channel: "sms",
      recipient: "+8613900000105",
      subject: "E2E audit",
      content: "E2E audit body",
      variables: { title: "E2E audit", content: "E2E audit body" },
    },
    { headers: { "X-Request-ID": requestID } },
  );
  assertStatus(sent, 202, "test-send");
  const row = await waitFor("审计记录落库", () => {
    const out = psql(
      `SELECT coalesce(actor_id::text,''), coalesce(host(ip),''), request_id, coalesce(user_agent,'')
       FROM guliangiam.records WHERE organization_id=${sqlQuote(ctx.orgId)} AND action='notifications.direct_sent'
         AND request_id=${sqlQuote(requestID)} ORDER BY created_at DESC LIMIT 1`,
    ).out;
    return out || false;
  });
  const [actorID, ip, recordedRequestID, userAgent] = row.split("\t");
  assertEqual(actorID, ctx.adminId, "审计 actor");
  assert(ip !== "", "审计必须记录客户端 IP");
  assertEqual(recordedRequestID, requestID, "审计 request_id");
  assert(userAgent !== "", "审计必须记录 User-Agent");
  return { actorID, ip, requestID: recordedRequestID };
});

await run("security", "发布指标：publish_total 与渲染来源系列可见", async () => {
  const anonymous = new Client("metrics");
  const response = await anonymous.get("/metrics", { auth: false });
  assertStatus(response, 200, "metrics");
  const text = response.text;
  for (const series of [
    "guliangiam_notification_publish_total",
    "guliangiam_notification_render_source_total",
  ]) {
    assert(text.includes(series), `指标缺失：${series}`);
  }
  const published = /guliangiam_notification_publish_total\{[^}]*result="ok"[^}]*\}\s+([\d.]+)/.exec(text);
  assert(published && Number(published[1]) >= 1, "publish_total{result=ok} 未累加");
  return { publishOk: published[1] };
});

await run("security", "投递指标：delivery/dead_letter/queue_depth 随投递推进", async () => {
  const anonymous = new Client("metrics");
  const response = await anonymous.get("/metrics", { auth: false });
  assertStatus(response, 200, "metrics");
  const text = response.text;
  for (const series of [
    "guliangiam_notification_delivery_total",
    "guliangiam_notification_dead_letter_total",
    "guliangiam_notification_queue_depth",
  ]) {
    assert(text.includes(series), `指标缺失：${series}`);
  }
  const dead = /guliangiam_notification_dead_letter_total\{[^}]*\}\s+([\d.]+)/.exec(text);
  assert(dead && Number(dead[1]) >= 1, "死信指标未累加");
  const sentEmail = /guliangiam_notification_delivery_total\{channel="email",status="sent"\}\s+([\d.]+)/.exec(text);
  assert(sentEmail && Number(sentEmail[1]) >= 1, "email sent 指标未累加");
  return { deadLetter: dead[1], emailSent: sentEmail[1] };
});

// ---------------------------------------------------------------------------
// report
// ---------------------------------------------------------------------------
await ctx.smtp.stop().catch(() => {});

const summary = {
  total: RESULTS.length,
  passed: RESULTS.filter((item) => item.status === "PASS").length,
  failed: RESULTS.filter((item) => item.status === "FAIL").length,
  blocked: RESULTS.filter((item) => item.status === "BLOCKED").length,
  byArea: Object.fromEntries(
    Object.keys(AREAS).map((area) => {
      const rows = RESULTS.filter((item) => item.area === area);
      return [area, { total: rows.length, passed: rows.filter((r) => r.status === "PASS").length, failed: rows.filter((r) => r.status === "FAIL").length }];
    }),
  ),
};

const report = {
  generatedAt: new Date().toISOString(),
  baseUrl: BASE_URL,
  runId: RUN_ID,
  summary,
  results: RESULTS,
  calls: CALLS,
};
mkdirSync(dirname(RESULT_PATH), { recursive: true });
writeFileSync(RESULT_PATH, `${JSON.stringify(report, null, 2)}\n`);
console.log(`\n结果：${summary.passed}/${summary.total} 通过，${summary.failed} 失败`);
console.log(`报告：${RESULT_PATH}`);
process.exit(summary.failed === 0 ? 0 : 1);

// ---------------------------------------------------------------------------
// shared helpers that depend on ctx
// ---------------------------------------------------------------------------

/** Creates a provider row without touching the cached default for its channel. */
async function createProvider(providerType, { name, config }) {
  const created = await admin.post("/api/v1/notification-providers", {
    organizationId: ctx.orgId,
    name,
    providerType,
    config,
    isEnabled: true,
  });
  assertStatus(created, 201, `create ${providerType} provider ${name}`);
  const list = await admin.get(
    `/api/v1/notification-providers?page=1&pageSize=100&organizationId=${ctx.orgId}`,
  );
  assertStatus(list, 200, "list providers");
  const hit = (list.json?.items || []).find((item) => item.name === name);
  assert(hit?.id, `创建后未找到 provider ${name}`);
  return hit;
}

async function ensureProvider(providerType, { name, config }) {
  ctx.providers = ctx.providers || {};
  const existing = await admin.get(
    `/api/v1/notification-providers?page=1&pageSize=100&organizationId=${ctx.orgId}`,
  );
  if (existing.status === 200) {
    const hit = (existing.json?.items || []).find((item) => item.name === name);
    if (hit) {
      ctx.providers[providerType] = hit;
      return hit;
    }
  }
  const created = await admin.post("/api/v1/notification-providers", {
    organizationId: ctx.orgId,
    name,
    providerType,
    config,
    isEnabled: true,
  });
  assertStatus(created, 201, `create ${providerType} provider`);
  const list = await admin.get(
    `/api/v1/notification-providers?page=1&pageSize=100&organizationId=${ctx.orgId}`,
  );
  assertStatus(list, 200, "list providers");
  const hit = (list.json?.items || []).find((item) => item.name === name);
  assert(hit?.id, `创建后未找到 provider ${name}`);
  ctx.providers[providerType] = hit;
  return hit;
}

/** Password change publishes `auth.password.changed` (mandatory, inapp+email+sms). */
async function changePassword(user, client) {
  const next = `E2eNtf@2026!${Math.random().toString(36).slice(2, 8)}`;
  const response = await client.post("/api/v1/auth/password/change", {
    oldPassword: user.password,
    newPassword: next,
  });
  assertStatus(response, 200, "password change");
  user.password = next;
  // The change revokes the session; start a clean one for the following cases.
  client.cookies.clear();
  const relogin = await login(client, user.username, next);
  assertStatus(relogin, 200, "re-login after password change");
  const eventID = await waitFor("发布 auth.password.changed 事件", () => {
    const out = psql(
      `SELECT id FROM guliangiam.notification_events
       WHERE organization_id=${sqlQuote(ctx.orgId)} AND event_type='auth.password.changed'
       ORDER BY created_at DESC LIMIT 1`,
    ).out;
    return out || false;
  });
  return { eventID, password: next };
}
