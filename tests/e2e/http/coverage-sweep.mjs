#!/usr/bin/env node
/**
 * Operation surface sweep (coverage-oriented, not behavioural).
 *
 * Purpose: raise OpenAPI operation coverage for the console/API surface without
 * duplicating the semantic assertions that live in ``api-e2e.mjs``.
 *
 *   Phase 1 (read)    every GET operation is called; path ids are resolved from
 *                     ids harvested out of the matching collection endpoints, so
 *                     detail reads usually return 2xx.
 *   Phase 2 (write)   PATCH/PUT/DELETE/POST-with-path-id operations are called
 *                     against throwaway ids. They are expected to fail with
 *                     4xx (404/403/422); the point is to exercise routing,
 *                     validation and authorization wiring, not to mutate data.
 *   Phase 3 (skip)    collection POSTs and dangerous modules (system reset,
 *                     payments, notifications, webhooks, SCIM/SAML/CAS, keys,
 *                     tokens) are deliberately not called; the report lists them
 *                     as sweep-skipped so the gap stays explicit.
 *
 * Every call is recorded in the same ``calls`` shape ``openapi-coverage.py``
 * consumes, so the sweep result can be merged with the behavioural run.
 *
 * Usage:
 *   python3 tests/e2e/http/build-operation-manifest.py --out /tmp/ops.json
 *   E2E_MANIFEST=/tmp/ops.json node tests/e2e/http/coverage-sweep.mjs
 */
import { randomBytes, randomUUID } from "node:crypto";
import { mkdirSync, readFileSync, writeFileSync } from "node:fs";
import { dirname, resolve } from "node:path";

const BASE_URL = (process.env.E2E_BASE_URL || "http://127.0.0.1:8001").replace(/\/$/, "");
const ADMIN_USERNAME = process.env.E2E_ADMIN_USERNAME || "admin";
const ADMIN_PASSWORD = process.env.E2E_ADMIN_PASSWORD || "GuliangE2E@2026!x";
const ADMIN_BOOTSTRAP_PASSWORD = process.env.E2E_ADMIN_BOOTSTRAP_PASSWORD || "Guliang@2026";
const ORG_SLUG = process.env.E2E_ORG_SLUG || "built-in";
const MANIFEST = process.env.E2E_MANIFEST || "/tmp/ops.json";
const OUT =
  process.env.E2E_RESULT_PATH ||
  resolve(process.cwd(), ".trae/documents/2026-12-20-http-e2e-sweep/sweep-results.json");
const RUN_ID = `sweep${Date.now().toString(36)}`;

/** Reads that would end our own session or start a protocol dance. */
const READ_SKIP = [
  /\/auth\/logout/,
  /\/auth\/cas\//,
  /\/auth\/saml\//,
  /\/auth\/ldap/,
  /\/auth\/oidc/,
  /\/auth\/callback/,
  /\/auth\/authorize$/,
  /\/sso\//,
];

/** Modules whose write endpoints are never probed (side effects or external I/O). */
const WRITE_DENY = [
  /^\/api\/v1\/system\//,
  /^\/api\/v1\/platform-admins/,
  /^\/api\/v1\/payments/,
  /^\/api\/v1\/orders/,
  /^\/api\/v1\/refunds/,
  /^\/api\/v1\/transactions/,
  /^\/api\/v1\/notifications/,
  /^\/api\/v1\/webhooks/,
  /^\/api\/v1\/keys/,
  /^\/api\/v1\/tokens/,
  /^\/api\/v1\/certs/,
  /^\/api\/v1\/ldap-sync-configs/,
  /^\/api\/v1\/syncers/,
  /^\/scim\//,
  /^\/saml\//,
  /^\/cas\//,
  /^\/oauth2\//,
  /^\/.well-known\//,
];

const CROCKFORD = "0123456789ABCDEFGHJKMNPQRSTVWXYZ";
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

class Client {
  constructor(label) {
    this.label = label;
    this.cookies = new Map();
  }
  cookieHeader() {
    return [...this.cookies.entries()].map(([k, v]) => `${k}=${v}`).join("; ");
  }
  csrf() {
    return this.cookies.get("csrf_token") || "";
  }
  absorb(headers) {
    const raw = headers.getSetCookie ? headers.getSetCookie() : [];
    for (const line of raw) {
      const [pair] = line.split(";");
      const index = pair.indexOf("=");
      if (index < 0) continue;
      const name = pair.slice(0, index).trim();
      const value = pair.slice(index + 1).trim();
      if (!value || /max-age=0/i.test(line)) this.cookies.delete(name);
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
    if (mutating && this.csrf()) headers["X-CSRF-Token"] = this.csrf();
    if (mutating) headers["Idempotency-Key"] = ulid();
    const started = Date.now();
    const response = await fetch(`${BASE_URL}${path}`, {
      method: upper,
      headers,
      body: options.body === undefined ? undefined : JSON.stringify(options.body),
      redirect: "manual",
    });
    this.absorb(response.headers);
    const text = await response.text();
    CALLS.push({
      client: this.label,
      method: upper,
      path: path.split("?")[0],
      status: response.status,
      ms: Date.now() - started,
      operationId: options.operationId,
    });
    return { status: response.status, text, json: parseJson(text) };
  }
  get(path, options) {
    return this.request("GET", path, options);
  }
  post(path, body, options) {
    return this.request("POST", path, { ...options, body });
  }
  patch(path, body, options) {
    return this.request("PATCH", path, { ...options, body });
  }
  put(path, body, options) {
    return this.request("PUT", path, { ...options, body });
  }
  del(path, options) {
    return this.request("DELETE", path, options);
  }
}

const CALLS = [];

function parseJson(text) {
  try {
    return text ? JSON.parse(text) : undefined;
  } catch {
    return undefined;
  }
}

async function login(client, username, password) {
  await client.get(`/api/v1/auth/captcha-status?organizationId=${ORG_SLUG}`, { auth: false });
  return client.post("/api/v1/auth/login", { organizationSlug: ORG_SLUG, username, password });
}

async function loginAdmin(client) {
  let response = await login(client, ADMIN_USERNAME, ADMIN_PASSWORD);
  if (response.status === 401) response = await login(client, ADMIN_USERNAME, ADMIN_BOOTSTRAP_PASSWORD);
  if (response.status !== 200) throw new Error(`admin login failed: ${response.status}`);
  if (response.json?.needUpdatePassword) {
    await client.post("/api/v1/auth/password/change", {
      oldPassword: ADMIN_BOOTSTRAP_PASSWORD,
      newPassword: ADMIN_PASSWORD,
    });
    client.cookies.clear();
    response = await login(client, ADMIN_USERNAME, ADMIN_PASSWORD);
    if (response.status !== 200) throw new Error(`admin login after password change failed: ${response.status}`);
  }
  return response.json;
}

const operations = JSON.parse(readFileSync(MANIFEST, "utf8"));
const admin = new Client("sweep");
const harvested = new Map();
const fixtures = new Map();

function resourceKeyOf(path) {
  const segments = path.split("/").filter(Boolean);
  return segments[segments.length - 1] || "";
}

function rememberIds(path, json) {
  const key = resourceKeyOf(path);
  const items = Array.isArray(json?.items) ? json.items : Array.isArray(json?.data) ? json.data : null;
  const first = items && items[0];
  const id = first?.id || json?.id;
  if (!key || !id) return;
  if (!harvested.has(key)) harvested.set(key, id);
  const singular = key.endsWith("ies") ? `${key.slice(0, -3)}y` : key.replace(/s$/, "");
  if (singular && !harvested.has(singular)) harvested.set(singular, id);
}

function pickParam(name, schema, parentSegment) {
  if (fixtures.has(name)) return fixtures.get(name);
  const parent = parentSegment || "";
  const singularParent = parent.endsWith("ies") ? `${parent.slice(0, -3)}y` : parent.replace(/s$/, "");
  for (const candidate of [parent, singularParent, `${name}s`, name.replace(/Id$/, "")]) {
    if (candidate && harvested.has(candidate)) return harvested.get(candidate);
  }
  if (name === "id") return randomUUID();
  if (/slug$/i.test(name)) return ORG_SLUG;
  const base = name.replace(/Id$/, "");
  const candidates = [
    name,
    base,
    `${base}s`,
    base.endsWith("y") ? `${base.slice(0, -1)}ies` : `${base}s`,
  ];
  for (const candidate of candidates) {
    if (harvested.has(candidate)) return harvested.get(candidate);
  }
  if (/slug|code|name|kind|provider|method|protocol|state|type$/i.test(name)) return RUN_ID;
  const schemaType = schema?.type;
  const format = schema?.format || "";
  if (schemaType === "integer" || schemaType === "number") return 1;
  if (format === "uuid" || /Id$/.test(name)) return randomUUID();
  return RUN_ID;
}

function buildPath(operation, mode = "read") {
  const segments = operation.path.split("/");
  let path = operation.path;
  for (const param of operation.pathParams || []) {
    const index = segments.findIndex((segment) => segment === `{${param.name}}`);
    const previous = index > 0 ? segments[index - 1] : "";
    const parent = previous.startsWith("{") ? "" : previous;
    // Write probes must never target a harvested (real) id: a PATCH/DELETE sweep
    // that resolves to the admin user or the default enforcer destroys the seed.
    const resolved =
      mode === "write" && /(^id$|Id$)/.test(param.name)
        ? randomUUID()
        : pickParam(param.name, param.schema, parent);
    path = path.replace(`{${param.name}}`, encodeURIComponent(resolved));
  }
  return path;
}

function buildQuery(operation) {
  const declared = operation.queryParams || [];
  if (!declared.length) return "";
  const parts = [];
  for (const name of declared) {
    if (["page", "pageSize", "limit", "offset", "perPage"].includes(name)) {
      parts.push(`${name}=${name === "pageSize" || name === "limit" || name === "perPage" ? 5 : 1}`);
    }
  }
  return parts.length ? `?${parts.join("&")}` : "";
}

function shouldSkipWrite(operation) {
  if (operation.method === "GET" || operation.method === "HEAD") return false;
  if (WRITE_DENY.some((re) => re.test(operation.path))) return true;
  const hasPathParam = (operation.pathParams || []).length > 0;
  // Collection writes need real payload semantics; they are left to the
  // behavioural suite so the sweep never creates unbounded junk rows.
  return !hasPathParam;
}

const perModule = new Map();
function recordModule(operation, status) {
  const segments = operation.path.split("/").filter(Boolean);
  const moduleName =
    segments[0] === "api" && segments[1] === "v1" ? segments[2] || "(root)" : `${segments[0]}/${segments[1] || ""}`;
  const bucket = perModule.get(moduleName) || { calls: 0, ok: 0, client4xx: 0, server5xx: 0, other: 0 };
  bucket.calls += 1;
  if (status >= 200 && status < 300) bucket.ok += 1;
  else if (status >= 400 && status < 500) bucket.client4xx += 1;
  else if (status >= 500) bucket.server5xx += 1;
  else bucket.other += 1;
  perModule.set(moduleName, bucket);
}

const skipped = [];

async function main() {
  const body = await loginAdmin(admin);
  fixtures.set("organizationId", body.organization?.id);
  fixtures.set("userId", body.account?.id);
  fixtures.set("organizationSlug", ORG_SLUG);
  fixtures.set("orgSlug", ORG_SLUG);

  // Phase 1: reads (also harvests ids for later resolution).
  let unauthorised = 0;
  for (const operation of operations.filter((op) => op.method === "GET")) {
    if (READ_SKIP.some((re) => re.test(operation.path))) {
      skipped.push({ method: operation.method, path: operation.path, reason: "read-mutates-session" });
      continue;
    }
    const path = `${buildPath(operation)}${buildQuery(operation)}`;
    const response = await admin.request("GET", path, { operationId: operation.operationId });
    if (response.status === 401) {
      unauthorised += 1;
      if (unauthorised >= 2) {
        admin.cookies.clear();
        await loginAdmin(admin);
        unauthorised = 0;
      }
    } else {
      unauthorised = 0;
    }
    recordModule(operation, response.status);
    if (response.status >= 200 && response.status < 300) {
      try {
        rememberIds(operation.path, JSON.parse(response.text));
      } catch {
        // non-JSON body: nothing to harvest
      }
    }
  }

  // Phase 2: writes against throwaway ids.
  for (const operation of operations.filter((op) => op.method !== "GET" && op.method !== "HEAD")) {
    if (shouldSkipWrite(operation)) {
      skipped.push({ method: operation.method, path: operation.path, reason: "write-out-of-scope" });
      continue;
    }
    const path = buildPath(operation, "write");
    const body = operation.body ?? (operation.method === "DELETE" ? undefined : {});
    const response = await admin.request(operation.method, path, {
      body,
      operationId: operation.operationId,
    });
    recordModule(operation, response.status);
  }

  const statuses = CALLS.reduce((acc, call) => {
    acc[call.status] = (acc[call.status] || 0) + 1;
    return acc;
  }, {});
  const out = {
    runId: RUN_ID,
    mode: "surface-sweep",
    startedAt: new Date().toISOString(),
    totals: {
      calls: CALLS.length,
      ok: Object.entries(statuses)
        .filter(([code]) => Number(code) < 300)
        .reduce((sum, [, n]) => sum + n, 0),
      statuses,
    },
    modules: Object.fromEntries([...perModule.entries()].sort()),
    skipped,
    calls: CALLS,
  };
  mkdirSync(dirname(OUT), { recursive: true });
  writeFileSync(OUT, `${JSON.stringify(out, null, 2)}\n`);
  const fiveHundred = CALLS.filter((call) => call.status >= 500);
  console.log(
    `sweep: ${CALLS.length} calls, 2xx=${out.totals.ok}, skipped=${skipped.length}, 5xx=${fiveHundred.length}`,
  );
  for (const call of fiveHundred.slice(0, 10)) {
    console.log(`  5xx ${call.method} ${call.path} -> ${call.status} (${call.operationId || ""})`);
  }
  console.log(`result -> ${OUT}`);
}

await main();
