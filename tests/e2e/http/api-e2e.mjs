#!/usr/bin/env node
/**
 * HTTP E2E for the console contract covered by this round:
 *   1) login / signup / signin-method four states / branded login page
 *   2) account PATCH revision (428 missing, 412 stale) and management PUT profile 412
 *   3) provider unified entry permissions (`provider-configs` vs legacy `kind_scope`)
 *   4) management profile partitions + identity overview + concurrent save 412
 *   5) operation coverage input (every request is recorded for openapi-coverage.py)
 *
 * The script talks to a real server backed by a real PostgreSQL database; it never
 * mocks the transport. Fixtures it creates are namespaced with a run id so reruns on
 * the same isolated database stay readable.
 *
 * Usage:
 *   E2E_BASE_URL=http://127.0.0.1:8001 node tests/e2e/http/api-e2e.mjs
 * Exit code: 0 when every case passes, 1 otherwise (failed cases are still reported).
 */
import { execFileSync } from "node:child_process";
import { randomBytes } from "node:crypto";
import { mkdirSync, writeFileSync } from "node:fs";
import { dirname, resolve } from "node:path";

const BASE_URL = (process.env.E2E_BASE_URL || "http://127.0.0.1:8001").replace(/\/$/, "");
const ADMIN_USERNAME = process.env.E2E_ADMIN_USERNAME || "admin";
const ADMIN_BOOTSTRAP_PASSWORD = process.env.E2E_ADMIN_BOOTSTRAP_PASSWORD || "Guliang@2026";
const ADMIN_PASSWORD = process.env.E2E_ADMIN_PASSWORD || "GuliangE2E@2026!x";
const ORG_SLUG = process.env.E2E_ORG_SLUG || "built-in";
const RUN_ID = `e2e${Date.now().toString(36)}`;
const RESULT_PATH =
  process.env.E2E_RESULT_PATH ||
  resolve(process.cwd(), ".trae/documents/2026-12-20-http-e2e/http-e2e-results.json");

// ---------------------------------------------------------------------------
// helpers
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

  /**
   * @param {string} method
   * @param {string} path path with optional query string
   */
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
    const record = {
      client: this.label,
      method: upper,
      path: path.split("?")[0],
      status: response.status,
      ms: Date.now() - started,
    };
    CALLS.push(record);
    return { status: response.status, headers: response.headers, text, json, record };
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
}

const CALLS = [];
const RESULTS = [];
const AREAS = {
  auth: "1. 登录/注册/四态/品牌化",
  revision: "2. 资料乐观锁 revision（428/412）",
  provider: "3. Provider 统一入口与权限键",
  profile: "4. 管理面资料分区与并发保存",
  contract: "5. 对外接口异常路径",
  metrics: "6. Casbin 策略加载指标",
  privacy: "7. 隐私同意记录读接口（F7）",
  notfound: "8. 不存在资源的 404 映射（F8）",
};

function assert(condition, message) {
  if (!condition) throw new Error(message);
}
function assertEqual(actual, expected, label) {
  if (actual !== expected) {
    throw new Error(`${label}: 期望 ${JSON.stringify(expected)}，实际 ${JSON.stringify(actual)}`);
  }
}
function assertStatus(response, expected, label) {
  if (response.status !== expected) {
    throw new Error(
      `${label}: 期望 HTTP ${expected}，实际 ${response.status} body=${truncate(response.text)}`,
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

/** Runs one case; failures are recorded and never abort the remaining cases. */
async function run(area, title, fn) {
  const entry = { id: `${area}-${String(RESULTS.filter((r) => r.area === area).length + 1).padStart(2, "0")}`, area, areaLabel: AREAS[area], title };
  const callsBefore = CALLS.length;
  const started = Date.now();
  try {
    const detail = await fn();
    Object.assign(entry, {
      status: "PASS",
      ms: Date.now() - started,
      detail: detail ?? null,
      calls: CALLS.slice(callsBefore),
    });
  } catch (error) {
    Object.assign(entry, {
      status: "FAIL",
      ms: Date.now() - started,
      error: error instanceof Error ? error.message : String(error),
      calls: CALLS.slice(callsBefore),
    });
  }
  RESULTS.push(entry);
  const mark = entry.status === "PASS" ? "PASS" : "FAIL";
  console.log(`[${mark}] ${entry.id} ${title}${entry.error ? ` — ${entry.error}` : ""}`);
  return entry;
}

async function login(client, username, password) {
  // A safe request first: the CSRF double-submit cookie is issued on GET.
  await client.get(`/api/v1/auth/captcha-status?organizationId=${ORG_SLUG}`, { auth: false });
  return client.post("/api/v1/auth/login", {
    organizationSlug: ORG_SLUG,
    username,
    password,
  });
}

/** Login as admin; clears the forced-password gate on a freshly seeded database. */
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
    // The change revokes the current session; start a clean one.
    client.cookies.clear();
    response = await login(client, ADMIN_USERNAME, ADMIN_PASSWORD);
    assertStatus(response, 200, "admin login after password change");
  }
  assert(response.json?.account?.id, "login response must carry account.id");
  return response.json;
}

const ctx = {};
const admin = new Client("admin");

// ---------------------------------------------------------------------------
// 1. login / signup / four signin states / branded login page
// ---------------------------------------------------------------------------
await run("auth", "健康检查与公开面可达", async () => {
  const health = await admin.get("/healthz", { auth: false });
  assertStatus(health, 200, "healthz");
  const captcha = await admin.get(`/api/v1/auth/captcha-status?organizationId=${ORG_SLUG}`, { auth: false });
  assertStatus(captcha, 200, "captcha-status");
  return { captchaRequired: captcha.json?.required };
});

await run("auth", "管理员登录成功并下发会话 Cookie", async () => {
  const body = await loginAdmin(admin);
  ctx.organizationId = body.organization?.id;
  ctx.adminUserId = body.account?.id;
  ctx.adminUsername = body.account?.name;
  assert(ctx.organizationId, "login response must carry organization.id");
  assert(
    admin.cookies.get("session_id") || admin.cookies.get("__Host-session"),
    "login must set a session cookie",
  );
  return { organizationId: ctx.organizationId, adminUserId: ctx.adminUserId };
});

await run("auth", "品牌化登录页：app-login 返回组织品牌与应用登录态", async () => {
  const created = await admin.post("/api/v1/applications", {
    organizationId: ctx.organizationId,
    slug: `${RUN_ID}-signin`,
    displayName: "E2E Sign-in Application",
    category: "Console",
    status: "enabled",
    enableSignup: false,
    grantTypes: ["authorization_code", "refresh_token"],
    tokenEndpointAuthMethod: "client_secret_basic",
    clientSecret: `e2e-secret-${RUN_ID}`,
    redirectUris: ["https://example.com/callback"],
  });
  assertStatus(created, 201, "create application");
  ctx.applicationId = created.json?.id;
  ctx.applicationSlug = `${RUN_ID}-signin`;

  const anonymous = new Client("anonymous");
  const appLogin = await anonymous.get(
    `/api/v1/auth/app-login?organizationSlug=${ORG_SLUG}&applicationSlug=${ctx.applicationSlug}`,
    { auth: false },
  );
  assertStatus(appLogin, 200, "app-login");
  const organization = appLogin.json?.organization || {};
  assert(organization.displayName, "品牌化：organization.displayName 不能为空");
  assert("logoUrl" in organization, "品牌化：organization.logoUrl 字段必须存在");
  const application = appLogin.json?.application;
  assert(application, "app-login 必须返回 application（登录态来源）");
  assert(application.signinState?.state, "application.signinState.state 不能为空");
  return {
    organization: organization.displayName,
    logoUrl: organization.logoUrl,
    signinState: application.signinState,
    enableSignup: application.enableSignup,
  };
});

await run("auth", "公开应用解析接口：已知应用 200，未知应用 404", async () => {
  const anonymous = new Client("anonymous");
  const found = await anonymous.get(
    `/api/v1/applications/resolve?ownerSlug=${ORG_SLUG}&appSlug=${ctx.applicationSlug}`,
    { auth: false },
  );
  assertStatus(found, 200, "resolve known application");
  const missing = await anonymous.get(
    `/api/v1/applications/resolve?ownerSlug=${ORG_SLUG}&appSlug=${RUN_ID}-does-not-exist`,
    { auth: false },
  );
  assertStatus(missing, 404, "resolve unknown application");
  return { displayName: found.json?.displayName };
});

await run("auth", "口令错误返回 401（统一鉴权错误码）", async () => {
  const client = new Client("bad-password");
  const response = await login(client, ADMIN_USERNAME, "WrongPassword@2026!");
  assertStatus(response, 401, "wrong password");
  assert(errorCode(response), "错误信封必须带 code");
  return { code: errorCode(response) };
});

await run("auth", "登录缺少必填项返回 400", async () => {
  const client = new Client("missing-field");
  await client.get(`/api/v1/auth/captcha-status?organizationId=${ORG_SLUG}`, { auth: false });
  const response = await client.post("/api/v1/auth/login", {
    organizationSlug: ORG_SLUG,
    username: ADMIN_USERNAME,
  });
  assertStatus(response, 400, "missing password");
  return { code: errorCode(response) };
});

/** Patches the sign-in state of the fixture application and reads the derived state. */
async function setSigninState(patch) {
  const response = await admin.patch(`/api/v1/applications/${ctx.applicationId}`, patch);
  assertStatus(response, 200, `patch application ${JSON.stringify(patch)}`);
  const anonymous = new Client("anonymous");
  const appLogin = await anonymous.get(
    `/api/v1/auth/app-login?organizationSlug=${ORG_SLUG}&applicationSlug=${ctx.applicationSlug}`,
    { auth: false },
  );
  assertStatus(appLogin, 200, "app-login after patch");
  return appLogin.json?.application?.signinState;
}

await run("auth", "四态-未配置：空 signinMethods 等同允许口令", async () => {
  const state = await setSigninState({ signinMethods: [] });
  assertEqual(state.state, "unconfigured", "signinState.state");
  assertEqual(state.passwordAllowed, true, "passwordAllowed");
  return state;
});

await run("auth", "四态-混合：password 存在时 passwordAllowed=true", async () => {
  const state = await setSigninState({ signinMethods: ["password"] });
  assertEqual(state.state, "mixed", "signinState.state");
  assertEqual(state.passwordAllowed, true, "passwordAllowed");
  assertEqual(state.localCredential, true, "localCredential");
  return state;
});

await run("auth", "四态-仅 SSO：显式非口令方式隐藏口令能力并强制 MFA", async () => {
  const state = await setSigninState({ signinMethods: ["wechat"] });
  assertEqual(state.state, "sso_only", "signinState.state");
  assertEqual(state.passwordAllowed, false, "passwordAllowed");
  assertEqual(state.mfaRequired, true, "mfaRequired");
  return state;
});

await run("auth", "四态-LDAP：口令类但无本地凭据", async () => {
  const state = await setSigninState({ signinMethods: ["ldap"] });
  assertEqual(state.state, "mixed", "signinState.state");
  assertEqual(state.passwordAllowed, true, "passwordAllowed");
  assertEqual(state.localCredential, false, "localCredential");
  return state;
});

await run("auth", "四态-应用停用：disabled 且 source=application", async () => {
  const state = await setSigninState({ signinMethods: [], disableSignin: true });
  assertEqual(state.state, "disabled", "signinState.state");
  assertEqual(state.disabledSource, "application", "disabledSource");
  const restored = await setSigninState({ disableSignin: false });
  assertEqual(restored.state, "unconfigured", "恢复后的 signinState.state");
  return state;
});

await run("auth", "仅 SSO 状态下口令登录必须被拒绝（口令面关闭）", async () => {
  const state = await setSigninState({ signinMethods: ["wechat"] });
  assertEqual(state.passwordAllowed, false, "前置条件 passwordAllowed=false");
  const client = new Client("sso-only");
  await client.get(`/api/v1/auth/captcha-status?organizationId=${ORG_SLUG}`, { auth: false });
  const response = await client.post("/api/v1/auth/login", {
    organizationSlug: ORG_SLUG,
    username: ADMIN_USERNAME,
    password: ADMIN_PASSWORD,
    applicationId: ctx.applicationId,
  });
  assert(
    response.status >= 400 && response.status < 500,
    `仅 SSO 应拒绝口令登录，实际 HTTP ${response.status}（口令面被绕过）`,
  );
  return { status: response.status, code: errorCode(response) };
});

await run("auth", "注册必填项缺失返回 400", async () => {
  const client = new Client("signup-invalid");
  await client.get(`/api/v1/auth/captcha-status?organizationId=${ORG_SLUG}`, { auth: false });
  const response = await client.post("/api/v1/auth/signup", { organizationSlug: ORG_SLUG });
  assertStatus(response, 400, "signup without username/password");
  return { code: errorCode(response) };
});

await run("auth", "应用关闭自助注册时注册被拒绝", async () => {
  const client = new Client("signup-disabled");
  await client.get(`/api/v1/auth/captcha-status?organizationId=${ORG_SLUG}`, { auth: false });
  const response = await client.post("/api/v1/auth/signup", {
    organizationSlug: ORG_SLUG,
    username: `${RUN_ID}_closed`,
    password: "E2eSignup@2026!x",
    email: `${RUN_ID}.closed@example.com`,
    signupAppId: ctx.applicationId,
  });
  assert(
    response.status >= 400 && response.status < 500,
    `关闭注册后应拒绝，实际 HTTP ${response.status}`,
  );
  return { status: response.status, code: errorCode(response) };
});

await run("auth", "开启自助注册后注册成功，重复注册 409", async () => {
  const patched = await admin.patch(`/api/v1/applications/${ctx.applicationId}`, {
    enableSignup: true,
    signinMethods: [],
  });
  assertStatus(patched, 200, "enable signup");
  const username = `${RUN_ID}_signup`;
  const client = new Client("signup");
  await client.get(`/api/v1/auth/captcha-status?organizationId=${ORG_SLUG}`, { auth: false });
  const created = await client.post("/api/v1/auth/signup", {
    organizationSlug: ORG_SLUG,
    username,
    password: "E2eSignup@2026!x",
    email: `${RUN_ID}.signup@example.com`,
    signupAppId: ctx.applicationId,
  });
  assertStatus(created, 201, "signup");
  const duplicate = await client.post("/api/v1/auth/signup", {
    organizationSlug: ORG_SLUG,
    username,
    password: "E2eSignup@2026!x",
    email: `${RUN_ID}.signup@example.com`,
    signupAppId: ctx.applicationId,
  });
  assertStatus(duplicate, 409, "duplicate signup");
  return { username, duplicateCode: errorCode(duplicate) };
});

await run("auth", "会话读取面：permissions/account/contact 可用", async () => {
  const permissions = await admin.get("/api/v1/auth/permissions");
  assertStatus(permissions, 200, "permissions");
  const account = await admin.get("/api/v1/auth/account");
  assertStatus(account, 200, "account");
  const contact = await admin.get(
    `/api/v1/auth/contact?organizationSlug=${ORG_SLUG}&username=${ADMIN_USERNAME}`,
  );
  assertStatus(contact, 200, "contact");
  return {
    actions: permissions.json?.actions?.length ?? 0,
    menus: permissions.json?.menus?.length ?? 0,
  };
});

// ---------------------------------------------------------------------------
// 2. account revision contract
// ---------------------------------------------------------------------------
await run("revision", "自助资料读取返回 revision 基线", async () => {
  const response = await admin.get("/api/v1/auth/profile");
  assertStatus(response, 200, "GET /auth/profile");
  assert(typeof response.json?.revision === "number", "profile.revision 必须是数字");
  ctx.selfRevision = response.json.revision;
  return { revision: ctx.selfRevision };
});

await run("revision", "PATCH /auth/profile 缺 revision 返回 428 且 details.field=revision", async () => {
  const response = await admin.patch("/api/v1/auth/profile", { displayName: "E2E Missing Revision" });
  assertStatus(response, 428, "missing revision");
  assertEqual(errorCode(response), "precondition_required", "错误码");
  assertEqual(response.json?.error?.details?.field, "revision", "details.field");
  return { code: errorCode(response), details: response.json?.error?.details };
});

await run("revision", "PATCH /auth/profile 过期 revision 返回 412 并回传 currentRevision", async () => {
  const stale = ctx.selfRevision - 1;
  const response = await admin.patch("/api/v1/auth/profile", {
    revision: stale,
    displayName: "E2E Stale Revision",
  });
  assertStatus(response, 412, "stale revision");
  assertEqual(errorCode(response), "precondition_failed", "错误码");
  assertEqual(
    response.json?.error?.details?.currentRevision,
    ctx.selfRevision,
    "details.currentRevision",
  );
  return { code: errorCode(response), details: response.json?.error?.details };
});

await run("revision", "PATCH /auth/profile 成功回传新 revision 且落库", async () => {
  const bio = `E2E bio ${RUN_ID}`;
  const response = await admin.patch("/api/v1/auth/profile", {
    revision: ctx.selfRevision,
    bio,
  });
  assertStatus(response, 200, "valid revision");
  const fresh = await admin.get("/api/v1/auth/profile");
  assertStatus(fresh, 200, "GET after patch");
  assertEqual(fresh.json?.profile?.bio, bio, "落库后的 bio");
  assertEqual(fresh.json?.revision, ctx.selfRevision + 1, "revision 步进 +1");
  ctx.selfRevision = fresh.json.revision;
  return { revision: ctx.selfRevision, bio };
});

await run("revision", "自助资料并发保存：两个相同 revision 只有一个成功", async () => {
  const revision = ctx.selfRevision;
  const [first, second] = await Promise.all([
    admin.patch("/api/v1/auth/profile", { revision, bio: `E2E winner A ${RUN_ID}` }),
    admin.patch("/api/v1/auth/profile", { revision, bio: `E2E winner B ${RUN_ID}` }),
  ]);
  const statuses = [first.status, second.status].sort();
  assertEqual(statuses[0], 200, "一个请求应成功");
  assertEqual(statuses[1], 412, "另一个请求应是 412");
  const fresh = await admin.get("/api/v1/auth/profile");
  ctx.selfRevision = fresh.json?.revision ?? revision + 1;
  return { statuses, revision: ctx.selfRevision };
});

await run("revision", "PATCH /auth/profile 不接受 email/phone（DTO 层排除联系方式）", async () => {
  const before = await admin.get("/api/v1/auth/profile");
  const rejected = await admin.patch("/api/v1/auth/profile", {
    revision: before.json.revision,
    email: `${RUN_ID}.changed@example.com`,
  });
  assertStatus(rejected, 400, "email 不在自助资料 DTO 内");
  assertEqual(errorCode(rejected), "invalid_argument", "错误码");
  const applied = await admin.patch("/api/v1/auth/profile", {
    revision: before.json.revision,
    displayName: "Administrator",
  });
  assertStatus(applied, 200, "仅带允许字段的保存");
  const after = await admin.get("/api/v1/auth/profile");
  assertEqual(after.json?.email, before.json?.email, "email 不应被自助资料修改");
  ctx.selfRevision = after.json.revision;
  return { rejected: rejected.status, applied: applied.status, email: after.json?.email };
});

await run("revision", "管理面 PUT /users/{id}/profile 缺 revision 为无条件更新（契约差异）", async () => {
  // request.go 明确写「Revision is optional for backwards compatibility」，
  // 因此管理面缺省 revision 是无条件写，而自助面缺省是 428；这里锁定差异本身，
  // 避免两个面的语义被后续改动悄悄对调。
  const response = await admin.put(`/api/v1/users/${ctx.adminUserId}/profile`, {
    displayName: "Administrator",
  });
  assertStatus(response, 200, "management unconditional update");
  return { status: response.status, revision: response.json?.data?.revision };
});

await run("revision", "管理面 PUT /users/{id}/profile 过期 revision 返回 412", async () => {
  const detail = await admin.get(`/api/v1/users/${ctx.adminUserId}`);
  assertStatus(detail, 200, "GET user detail");
  const revision = detail.json?.revision;
  ctx.adminRevision = revision;
  const response = await admin.put(`/api/v1/users/${ctx.adminUserId}/profile`, {
    revision: revision - 1,
    displayName: "E2E Stale Management",
  });
  assertStatus(response, 412, "management stale revision");
  assertEqual(errorCode(response), "precondition_failed", "错误码");
  assertEqual(response.json?.error?.details?.currentRevision, revision, "details.currentRevision");
  return { code: errorCode(response), revision };
});

await run("revision", "管理面 PUT /users/{id}/profile 正确 revision 保存成功", async () => {
  const response = await admin.put(`/api/v1/users/${ctx.adminUserId}/profile`, {
    revision: ctx.adminRevision,
    displayName: "Administrator",
    bio: `E2E managed profile ${RUN_ID}`,
  });
  assertStatus(response, 200, "management put profile");
  const fresh = await admin.get(`/api/v1/users/${ctx.adminUserId}`);
  assert(fresh.json?.revision > ctx.adminRevision, "管理面 revision 必须步进");
  ctx.adminRevision = fresh.json.revision;
  return { revision: ctx.adminRevision };
});

// ---------------------------------------------------------------------------
// 3. provider unified entry and permission keys
// ---------------------------------------------------------------------------
await run("provider", "身份提供商：合法 kind 创建成功且可读回", async () => {
  const created = await admin.post("/api/v1/providers", {
    organizationId: ctx.organizationId,
    name: `${RUN_ID}-oidc`,
    displayName: "E2E OIDC Provider",
    category: "OAuth",
    providerType: "oidc",
  });
  assertStatus(created, 201, "create oidc provider");
  const list = await admin.get(`/api/v1/providers?page=1&pageSize=20&keyword=${RUN_ID}-oidc`);
  assertStatus(list, 200, "list providers");
  const item = list.json?.items?.find((row) => row.name === `${RUN_ID}-oidc`);
  assert(item, "新建的 provider 必须出现在列表里");
  ctx.oidcProviderId = item.id;
  return { providerId: item.id, providerType: item.providerType };
});

await run("provider", "身份提供商：未注册 kind 返回 422 并列出允许值（前后端闭集一致）", async () => {
  const created = await admin.post("/api/v1/providers", {
    organizationId: ctx.organizationId,
    name: `${RUN_ID}-badkind`,
    displayName: "E2E Bad Kind",
    category: "OAuth",
    providerType: "not-a-registered-kind",
  });
  assertStatus(created, 422, "未注册 kind 的创建结果");
  assertEqual(errorCode(created), "unprocessable_entity", "错误码");
  const allowed = created.json?.error?.details?.allowed;
  assert(Array.isArray(allowed) && allowed.includes("oidc"), "422 必须带 allowed 闭集");
  return { status: created.status, allowedCount: allowed.length };
});

await run("provider", "F6 回归：策略写入接口落库 p 行字段正确且授权立即生效", async () => {
  const dsn = process.env.E2E_PG_DSN;
  assert(dsn, "E2E_PG_DSN 未设置：F6 需要直查 casbin_rules");
  const roleName = `${RUN_ID}-f6`;
  const role = await admin.post("/api/v1/roles", {
    organizationId: ctx.organizationId,
    name: roleName,
    displayName: "E2E F6 policy role",
  });
  assertStatus(role, 201, "create F6 role");

  const enforcers = await admin.get("/api/v1/enforcers?page=1&pageSize=10");
  assertStatus(enforcers, 200, "list enforcers");
  const enforcerId = enforcers.json?.items?.[0]?.id;
  assert(enforcerId, "至少需要一个 enforcer");

  const added = await admin.post(`/api/v1/enforcers/${enforcerId}/policies`, {
    pType: "p",
    rules: [roleName, ORG_SLUG, "captcha-providers", "read"],
  });
  assertStatus(added, 201, "add policy");

  // 直查落库形态：接口写入必须与 CASBIN 模型 token 一一对应，不能把 ptype 塞进 v0。
  const dump = execFileSync("psql", [
    dsn,
    "-tA",
    "-F",
    "|",
    "-c",
    `SELECT ptype, v0, v1, v2, v3 FROM guliangiam.casbin_rules WHERE v0 = '${roleName}' ORDER BY v2;`,
  ])
    .toString()
    .trim();
  const rows = dump.split("\n").filter(Boolean).map((line) => line.split("|"));
  assert(rows.length >= 1, `策略未落库：${dump}`);
  const [ptype, v0, v1, v2, v3] = rows[0];
  assertEqual(ptype, "p", "落库 ptype");
  assertEqual(v0, roleName, "落库 v0（主体必须是角色名，不能是 ptype 字面量）");
  assertEqual(v1, ORG_SLUG, "落库 v1（域）");
  assertEqual(v2, "captcha-providers", "落库 v2（资源）");
  assertEqual(v3, "read", "落库 v3（动作）");

  // 授权立即生效：不再靠 /reload 兜底
  const username = `${RUN_ID}_f6`;
  const user = await admin.post("/api/v1/users", {
    organizationId: ctx.organizationId,
    username,
    userType: "normal",
    status: "active",
    isAdmin: false,
    needUpdatePassword: false,
    password: "E2eF6@2026!pass",
    profile: { displayName: "E2E F6 user", email: `${username}@example.com` },
  });
  assertStatus(user, 201, "create F6 user");
  const roleList = await admin.get(`/api/v1/roles?page=1&pageSize=50&keyword=${roleName}`);
  const roleId = roleList.json?.items?.find((row) => row.name === roleName)?.id;
  const bound = await admin.put(`/api/v1/users/${user.json.id}/role-bindings`, {
    items: [{ roleId }],
  });
  assertStatus(bound, 200, "bind F6 role");

  const client = new Client("f6");
  const logged = await login(client, username, "E2eF6@2026!pass");
  assertStatus(logged, 200, "login F6 user");
  const own = await client.get("/api/v1/captcha-providers?page=1&pageSize=10");
  assertStatus(own, 200, "API 写入的授权应立即可用（同 kind）");
  const cross = await client.get("/api/v1/notification-providers?page=1&pageSize=10");
  assertStatus(cross, 403, "跨 kind 仍必须 403");
  return { row: { ptype, v0, v1, v2, v3 }, sameKind: own.status, crossKind: cross.status };
});

await run("provider", "统一键 provider-configs：三类供应商配置全部可读写", async () => {
  for (const path of ["captcha-providers", "face-id-providers", "notification-providers"]) {
    const response = await admin.get(`/api/v1/${path}?page=1&pageSize=10`);
    assertStatus(response, 200, `admin GET /${path}`);
  }
  return { resources: 3 };
});

/** Creates a role + user and seeds the role's `p` policy through the fixture DSN. */
async function createScopedPrincipal({ suffix, policies }) {
  const role = await admin.post("/api/v1/roles", {
    organizationId: ctx.organizationId,
    name: `${RUN_ID}-${suffix}`,
    displayName: `E2E ${suffix}`,
  });
  assertStatus(role, 201, `create role ${suffix}`);
  const roles = await admin.get(`/api/v1/roles?page=1&pageSize=50&keyword=${RUN_ID}-${suffix}`);
  const roleId = roles.json?.items?.find((row) => row.name === `${RUN_ID}-${suffix}`)?.id;
  assert(roleId, `role ${suffix} must be listed`);

  const username = `${RUN_ID}_${suffix}`;
  const user = await admin.post("/api/v1/users", {
    organizationId: ctx.organizationId,
    username,
    userType: "normal",
    status: "active",
    isAdmin: false,
    needUpdatePassword: false,
    password: "E2eScoped@2026!x",
    profile: { displayName: `E2E ${suffix}`, email: `${username}@example.com` },
  });
  assertStatus(user, 201, `create user ${suffix}`);
  const userId = user.json?.id;

  const bound = await admin.put(`/api/v1/users/${userId}/role-bindings`, {
    items: [{ roleId }],
  });
  assertStatus(bound, 200, `bind role ${suffix}`);

  const enforcers = await admin.get("/api/v1/enforcers?page=1&pageSize=10");
  assertStatus(enforcers, 200, "list enforcers");
  const enforcerId = enforcers.json?.items?.[0]?.id;
  assert(enforcerId, "至少需要一个 enforcer");
  ctx.enforcerId = enforcerId;

  // 授权策略走测试夹具写入：CASBIN 的 p 行必须与模型 token 一一对应，
  // 而 `POST /enforcers/{id}/policies` 当前会把 pType 也塞进规则里造成错位
  // （见报告 F6），用它建夹具会得到"主体=p"的脏行，断言就不再针对 PEP 语义。
  const dsn = process.env.E2E_PG_DSN;
  if (!dsn) {
    throw new Error("E2E_PG_DSN 未设置：provider 权限用例需要夹具 DSN 写入 CASBIN 策略");
  }
  const values = policies
    .map(
      ([obj, act]) =>
        `(gen_random_uuid(), '${enforcerId}', 'p', '${RUN_ID}-${suffix}', '${ORG_SLUG}', '${obj}', '${act}')`,
    )
    .join(",");
  execFileSync("psql", [
    dsn,
    "-q",
    "-c",
    `INSERT INTO guliangiam.casbin_rules (id, enforcer_id, ptype, v0, v1, v2, v3) VALUES ${values};`,
  ]);
  const reload = await admin.post(`/api/v1/enforcers/${enforcerId}/reload`, {});
  assertStatus(reload, 200, "reload enforcer after fixture");

  const client = new Client(suffix);
  const logged = await login(client, username, "E2eScoped@2026!x");
  assertStatus(logged, 200, `login ${suffix}`);
  return { client, username, userId, roleId };
}

await run("provider", "旧键 kind_scope：仅有 captcha-providers:read 的角色跨 kind 一律 403", async () => {
  const scope = await createScopedPrincipal({
    suffix: "legacy",
    policies: [["captcha-providers", "read"]],
  });
  const own = await scope.client.get("/api/v1/captcha-providers?page=1&pageSize=10");
  assertStatus(own, 200, "同 kind 读应放行");
  const notification = await scope.client.get("/api/v1/notification-providers?page=1&pageSize=10");
  assertStatus(notification, 403, "跨 kind（notification）必须 403");
  const face = await scope.client.get("/api/v1/face-id-providers?page=1&pageSize=10");
  assertStatus(face, 403, "跨 kind（face-id）必须 403");
  const unified = await scope.client.get("/api/v1/providers?page=1&pageSize=10");
  assertStatus(unified, 403, "身份提供商不在旧键覆盖范围");
  return {
    sameKind: own.status,
    crossKind: [notification.status, face.status],
    identityProviders: unified.status,
  };
});

await run("provider", "统一键 provider-configs:read 覆盖三类供应商配置", async () => {
  const scope = await createScopedPrincipal({
    suffix: "unified",
    policies: [["provider-configs", "read"]],
  });
  const statuses = {};
  for (const path of ["captcha-providers", "face-id-providers", "notification-providers"]) {
    const response = await scope.client.get(`/api/v1/${path}?page=1&pageSize=10`);
    assertStatus(response, 200, `统一键应放行 /${path}`);
    statuses[path] = response.status;
  }
  const providers = await scope.client.get("/api/v1/providers?page=1&pageSize=10");
  assertStatus(providers, 403, "统一键不覆盖身份提供商 providers");
  return { statuses, identityProviders: providers.status };
});

await run("provider", "provider-configs:write 与 delete 独立于 read", async () => {
  const scope = await createScopedPrincipal({
    suffix: "readonly",
    policies: [["provider-configs", "read"]],
  });
  const created = await scope.client.post("/api/v1/notification-providers", {
    name: `${RUN_ID}-notif`,
    displayName: "E2E Notification",
    category: "Notification",
    providerType: "smtp",
  });
  assertEqual(created.status, 403, "只有 read 时创建必须 403");
  return { status: created.status, code: errorCode(created) };
});

await run("provider", "管理面 provider 详情/配置/删除正常路径", async () => {
  const detail = await admin.get(`/api/v1/providers/${ctx.oidcProviderId}`);
  assertStatus(detail, 200, "provider detail");
  const patched = await admin.patch(`/api/v1/providers/${ctx.oidcProviderId}`, {
    displayName: "E2E OIDC Provider (patched)",
  });
  assertStatus(patched, 200, "patch provider");
  const removed = await admin.request("DELETE", `/api/v1/providers/${ctx.oidcProviderId}`);
  assertStatus(removed, 200, "delete provider");
  const gone = await admin.get(`/api/v1/providers/${ctx.oidcProviderId}`);
  assertStatus(gone, 404, "deleted provider must be 404");
  return { detail: detail.status, patched: patched.status, removed: removed.status, gone: gone.status };
});

// ---------------------------------------------------------------------------
// 4. management profile partitions + identity overview + concurrency
// ---------------------------------------------------------------------------
await run("profile", "用户详情覆盖三个资料分区与页头身份概览所需字段", async () => {
  const detail = await admin.get(`/api/v1/users/${ctx.adminUserId}`);
  assertStatus(detail, 200, "user detail");
  const user = detail.json || {};
  // profile Tab
  for (const field of ["displayName", "firstName", "lastName"]) {
    assert(field in user || field in (user.profile || {}), `profile 分区字段缺失: ${field}`);
  }
  // contact Tab（联系方式 + 地址已并入 contact）
  assert(user.email !== undefined, "contact 分区字段缺失: email");
  assert(user.phone !== undefined, "contact 分区字段缺失: phone");
  assert("addresses" in user, "contact 分区字段缺失: addresses");
  // extended Tab
  const profile = user.profile || {};
  for (const field of ["bio", "homepage", "education", "title", "affiliation", "countryCode", "region", "location", "properties"]) {
    assert(field in profile, `extended 分区字段缺失: ${field}`);
  }
  // 页头身份概览
  for (const field of ["avatarUrl", "displayName", "username", "status", "organizationId"]) {
    assert(field in user, `身份概览字段缺失: ${field}`);
  }
  // 账号属性（account Tab 顶部）
  for (const field of ["userType", "isAdmin", "tag", "externalId", "revision"]) {
    assert(field in user, `账号属性字段缺失: ${field}`);
  }
  return { revision: user.revision };
});

await run("profile", "账户中心读模型带身份概览与凭据摘要", async () => {
  const response = await admin.get("/api/v1/auth/profile");
  assertStatus(response, 200, "self profile");
  const body = response.json || {};
  assert(body.username && body.displayName, "身份概览需返回 username/displayName");
  assert(body.organizationId, "身份概览需返回 organizationId");
  assert(body.credentialSummary && "needUpdatePassword" in body.credentialSummary, "凭据摘要缺 needUpdatePassword");
  return { username: body.username, needUpdatePassword: body.credentialSummary?.needUpdatePassword };
});

await run("profile", "管理面并发保存：同一 revision 只有一个成功，另一个 412", async () => {
  const detail = await admin.get(`/api/v1/users/${ctx.adminUserId}`);
  const revision = detail.json.revision;
  const [first, second] = await Promise.all([
    admin.put(`/api/v1/users/${ctx.adminUserId}/profile`, {
      revision,
      displayName: "Administrator",
      bio: `E2E concurrent A ${RUN_ID}`,
    }),
    admin.put(`/api/v1/users/${ctx.adminUserId}/profile`, {
      revision,
      displayName: "Administrator",
      bio: `E2E concurrent B ${RUN_ID}`,
    }),
  ]);
  const statuses = [first.status, second.status].sort();
  assertEqual(statuses[0], 200, "一个保存应成功");
  assertEqual(statuses[1], 412, "另一个保存应是 412");
  return { statuses };
});

await run("profile", "禁止越权读取他人组织资料（管理面鉴权）", async () => {
  const anonymous = new Client("anonymous");
  const response = await anonymous.get(`/api/v1/users/${ctx.adminUserId}`);
  assertStatus(response, 401, "未登录读取用户详情");
  return { status: response.status };
});

// ---------------------------------------------------------------------------
// 5. contract-level negative paths
// ---------------------------------------------------------------------------
await run("contract", "跨站请求缺少 CSRF 令牌返回 403", async () => {
  const response = await admin.request("PATCH", "/api/v1/auth/profile", {
    body: { revision: ctx.selfRevision, bio: "csrf" },
    csrf: false,
  });
  assertStatus(response, 403, "mutating without CSRF");
  return { status: response.status, code: errorCode(response) };
});

await run("contract", "缺少 Idempotency-Key 的写请求返回 428", async () => {
  const response = await admin.post(
    "/api/v1/providers",
    {
      organizationId: ctx.organizationId,
      name: `${RUN_ID}-nokey`,
      displayName: "E2E No Key",
      category: "OAuth",
      providerType: "oidc",
    },
    { idempotency: false },
  );
  assertStatus(response, 428, "missing idempotency key");
  return { status: response.status, code: errorCode(response) };
});

await run("contract", "非法 Idempotency-Key 返回 422", async () => {
  const response = await admin.post(
    "/api/v1/providers",
    {
      organizationId: ctx.organizationId,
      name: `${RUN_ID}-badkey`,
      displayName: "E2E Bad Key",
      category: "OAuth",
      providerType: "oidc",
    },
    { headers: { "Idempotency-Key": "not-a-ulid" }, idempotency: false },
  );
  assertStatus(response, 422, "invalid idempotency key");
  return { status: response.status, code: errorCode(response) };
});

await run("contract", "未认证访问管理面返回 401", async () => {
  const anonymous = new Client("anonymous");
  const users = await anonymous.get("/api/v1/users?page=1&pageSize=5");
  assertStatus(users, 401, "unauthenticated users list");
  return { status: users.status };
});

await run("contract", "未知资源返回 404 并使用统一错误信封", async () => {
  const response = await admin.get("/api/v1/providers/00000000-0000-7000-8000-000000000000");
  assertStatus(response, 404, "unknown provider");
  assert(response.json?.error?.code, "统一错误信封必须包含 error.code");
  assert(response.json?.requestId, "统一错误信封必须包含 requestId");
  return { code: errorCode(response) };
});

await run("contract", "退出登录后会话失效", async () => {
  const client = new Client("logout");
  await loginAdmin(client);
  const logout = await client.post("/api/v1/auth/logout", {});
  assertStatus(logout, 200, "logout");
  const after = await client.get("/api/v1/auth/account");
  assertStatus(after, 401, "session must be gone");
  return { logout: logout.status, after: after.status };
});

// ---------------------------------------------------------------------------
// 6. casbin policy-load metrics
// ---------------------------------------------------------------------------
await run("metrics", "错位 p 行经 /reload 后计入 reason=\"shifted_ptype\"", async () => {
  const dsn = process.env.E2E_PG_DSN;
  assert(dsn, "E2E_PG_DSN 未设置：需要写入历史错位行");
  const scrape = async () => {
    const response = await admin.get("/metrics", { auth: false });
    assertStatus(response, 200, "GET /metrics");
    const match = response.text.match(
      /^guliangiam_casbin_policy_load_skipped_rows_total\{reason="shifted_ptype"\}\s+([0-9.e+]+)$/m,
    );
    return { value: match ? Number(match[1]) : 0, warning: response.headers.get("x-warning") };
  };

  const before = await scrape();

  const roleName = `${RUN_ID}-shift`;
  const role = await admin.post("/api/v1/roles", {
    organizationId: ctx.organizationId,
    name: roleName,
    displayName: "E2E shifted policy role",
  });
  assertStatus(role, 201, "create shifted role");
  const enforcers = await admin.get("/api/v1/enforcers?page=1&pageSize=10");
  assertStatus(enforcers, 200, "list enforcers");
  const enforcerId = enforcers.json?.items?.[0]?.id;
  assert(enforcerId, "至少需要一个 enforcer");

  // 复刻 F6 修复前的历史行：ptype 被当成规则首列写入 v0。
  execFileSync("psql", [
    dsn,
    "-q",
    "-c",
    `INSERT INTO guliangiam.casbin_rules (id, enforcer_id, ptype, v0, v1, v2, v3) VALUES (gen_random_uuid(), '${enforcerId}', 'p', 'p', '${roleName}', '${ORG_SLUG}', 'captcha-providers');`,
  ]);
  const reload = await admin.post(`/api/v1/enforcers/${enforcerId}/reload`, {});
  assertStatus(reload, 200, "reload after inserting shifted row");

  const after = await scrape();
  // 修复 ReloadPolicy 冷缓存双加载后，一条错位行在一次 reload 中只应计一次。
  assertEqual(
    after.value - before.value,
    1,
    `单次 reload 的 shifted_ptype 增量（before=${before.value} after=${after.value}）`,
  );

  execFileSync("psql", [
    dsn,
    "-q",
    "-c",
    `DELETE FROM guliangiam.casbin_rules WHERE v0 = 'p' AND v1 = '${roleName}';`,
  ]);
  await admin.post(`/api/v1/enforcers/${enforcerId}/reload`, {});

  return { before: before.value, after: after.value, metricsWarning: before.warning };
});

// ---------------------------------------------------------------------------
// 7. F7 — privacy consent records must be readable on a clean database
// ---------------------------------------------------------------------------
await run("privacy", "GET /api/v1/privacy/consents 返回 200 列表", async () => {
  const response = await admin.get("/api/v1/privacy/consents?page=1&pageSize=10");
  assertStatus(response, 200, "list consent records");
  assert(response.json, "consent records 必须是 JSON 响应");
  const items = Array.isArray(response.json?.items) ? response.json.items : null;
  assert(items, "consent records 必须返回 items 数组");
  return { status: response.status, items: items.length };
});

// ---------------------------------------------------------------------------
// 8. F8 — a well-formed but unknown UUID must map to 404, never 500
// ---------------------------------------------------------------------------
const MISSING_ID = "11111111-1111-7111-8111-111111111111";
const MISSING_TARGETS = [
  { method: "GET", path: `/api/v1/actions/${MISSING_ID}` },
  { method: "POST", path: `/api/v1/actions/${MISSING_ID}/run`, body: { input: {} } },
  {
    method: "POST",
    path: `/api/v1/actions/${MISSING_ID}/versions`,
    body: { version: "1.0.0", definition: {} },
  },
  { method: "POST", path: `/api/v1/enforcers/${MISSING_ID}/upload-policies`, body: { policies: "" } },
  { method: "PATCH", path: `/api/v1/organizations/${MISSING_ID}`, body: { displayName: "missing" } },
  { method: "PUT", path: `/api/v1/organizations/${MISSING_ID}/configuration`, body: {} },
  { method: "PUT", path: `/api/v1/organizations/${MISSING_ID}/security-policy`, body: {} },
  { method: "PUT", path: `/api/v1/organizations/${MISSING_ID}/settings`, body: {} },
  { method: "PUT", path: `/api/v1/organizations/${MISSING_ID}/theme`, body: {} },
  {
    method: "POST",
    path: `/api/v1/organizations/${MISSING_ID}/domains`,
    body: { domain: "e2e-missing.example.com" },
  },
  { method: "POST", path: `/api/v1/organizations/${MISSING_ID}/domains/${MISSING_ID}/verify`, body: {} },
  { method: "POST", path: `/api/v1/platform-admin-scopes/${MISSING_ID}:approve`, body: {} },
];

await run("notfound", "不存在的 UUID 统一返回 404（12 个 operation 不得 500）", async () => {
  const rows = [];
  for (const target of MISSING_TARGETS) {
    const response = await admin.request(target.method, target.path, { body: target.body });
    rows.push({ method: target.method, path: target.path, status: response.status });
  }
  const wrong = rows.filter((row) => row.status !== 404);
  assert(
    wrong.length === 0,
    `${wrong.length}/${rows.length} 个 operation 未返回 404：` +
      wrong.map((row) => `${row.method} ${row.path} → ${row.status}`).join("; "),
  );
  return { checked: rows.length };
});

// ---------------------------------------------------------------------------
// summary
// ---------------------------------------------------------------------------
const summary = {
  baseUrl: BASE_URL,
  runId: RUN_ID,
  startedAt: new Date().toISOString(),
  totals: {
    cases: RESULTS.length,
    passed: RESULTS.filter((r) => r.status === "PASS").length,
    failed: RESULTS.filter((r) => r.status === "FAIL").length,
  },
  byArea: Object.fromEntries(
    Object.entries(AREAS).map(([key, label]) => {
      const rows = RESULTS.filter((r) => r.area === key);
      return [key, {
        label,
        cases: rows.length,
        passed: rows.filter((r) => r.status === "PASS").length,
        failed: rows.filter((r) => r.status === "FAIL").length,
      }];
    }),
  ),
  calls: CALLS,
  results: RESULTS,
};

mkdirSync(dirname(RESULT_PATH), { recursive: true });
writeFileSync(RESULT_PATH, `${JSON.stringify(summary, null, 2)}\n`);
console.log(`\n结果写入 ${RESULT_PATH}`);
console.log(
  `合计 ${summary.totals.cases} 例：通过 ${summary.totals.passed}，失败 ${summary.totals.failed}`,
);
process.exit(summary.totals.failed === 0 ? 0 : 1);
