import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { test, expect, type APIRequestContext } from "@playwright/test";
import {
  APPLICATIONS,
  AUTH_ACCOUNT,
  GROUPS,
  ORGANIZATION_BY_ID,
  ORGANIZATION_SETTINGS,
  ROLES,
  USERS,
  USER_BY_ID,
  USER_CREDENTIALS,
} from "../src/shared/api/paths";
import { FIXTURES_FILE } from "./fixtures";
import { shouldRunE2E } from "./helpers";
import { assertIsolatedFixtureTarget } from "./isolated-database";

const HERE = path.dirname(fileURLToPath(import.meta.url));
const AUTH_STATE = path.resolve(HERE, ".auth/admin.json");
if (fs.existsSync(AUTH_STATE)) test.use({ storageState: AUTH_STATE });

type Item = Record<string, unknown>;
type ListBody = { items?: Item[] };
type CredentialSummary = {
  hasPassword?: boolean;
  passwordAlgo?: string;
  passwordUpdatedAt?: string | null;
  hasAccessKey?: boolean;
  accessKeyMasked?: string;
  accessSecretRotatedAt?: string | null;
};

async function getJson(request: APIRequestContext, url: string): Promise<Item> {
  const response = await request.get(url);
  expect(response.ok(), `fixtures GET ${url} status=${response.status()}`).toBeTruthy();
  return (await response.json()) as Item;
}

function stringValue(value: unknown): string {
  return typeof value === "string" ? value : "";
}

test("prepare deterministic fixtures", async ({ request, context }) => {
  if (!shouldRunE2E) test.skip(true, "ENABLE_E2E not set; skipping fixtures setup");

  assertIsolatedFixtureTarget();
  const body = await getJson(request, AUTH_ACCOUNT);
  const org = (body.organization ?? {}) as Item;
  const account = (body.account ?? {}) as Item;
  const organizationId = stringValue(org.id);
  const adminUserId = stringValue(account.id);
  expect(organizationId, "会话缺少组织 ID").not.toBe("");
  expect(adminUserId, "会话缺少用户 ID").not.toBe("");

  const query = `organizationId=${encodeURIComponent(organizationId)}&pageSize=50`;
  const [usersBody, applicationsBody, organization] = await Promise.all([
    getJson(request, `${USERS}?${query}`) as Promise<ListBody>,
    getJson(request, `${APPLICATIONS}?page=1&pageSize=50`) as Promise<ListBody>,
    getJson(request, ORGANIZATION_BY_ID(organizationId)),
  ]);
  const demoUser = usersBody.items?.find((item) => item.username === "demo-user");
  const application = applicationsBody.items?.find((item) => item.name === "app-built-in");
  expect(demoUser, "种子缺少 demo-user").toBeDefined();
  expect(application, "种子缺少 app-built-in").toBeDefined();
  const demoUserId = stringValue(demoUser?.id);
  const applicationId = stringValue(application?.id);
  const clientId = stringValue(application?.clientId);
  const redirectUris = Array.isArray(application?.redirectUris)
    ? application.redirectUris.map(stringValue).filter(Boolean)
    : [];
  expect(demoUserId, "demo-user 缺少 ID").not.toBe("");
  expect(applicationId, "内置应用缺少 ID").not.toBe("");
  expect(clientId, "内置应用缺少 Client ID").not.toBe("");
  expect(redirectUris.length, "内置应用缺少 Redirect URI").toBeGreaterThan(0);

  let currentOrganization = organization;
  if (process.env.E2E_PREPARE_FE24_FIXTURES === "true") {
    const csrf = (await context.cookies()).find(
      (cookie) => cookie.name === "__Host-csrf" || cookie.name === "csrf_token",
    );
    expect(csrf, "会话缺少 CSRF Cookie").toBeDefined();
    const headers = { "X-CSRF-Token": csrf!.value };
    const settings = (currentOrganization.settings ?? {}) as Item;
    const settingsResponse = await request.put(ORGANIZATION_SETTINGS(organizationId), {
      headers,
      data: { ...settings, defaultApplicationId: applicationId },
    });
    expect(
      settingsResponse.ok(),
      `设置默认应用失败 status=${settingsResponse.status()}`,
    ).toBeTruthy();
    const rotateResponse = await request.put(`${USER_CREDENTIALS(demoUserId)}?${query}`, {
      headers,
      data: { rotateAccessSecret: true },
    });
    expect(
      rotateResponse.ok(),
      `轮换演示用户 Access Secret 失败 status=${rotateResponse.status()}`,
    ).toBeTruthy();
    currentOrganization = await getJson(request, ORGANIZATION_BY_ID(organizationId));
    expect(
      (currentOrganization.settings as Item)?.defaultApplicationId,
      "默认应用正值夹具未持久化",
    ).toBe(applicationId);
  }

  const [demoDetail, adminDetail, rolesBody, groupsBody] = await Promise.all([
    getJson(request, USER_BY_ID(demoUserId)) as Promise<Item>,
    getJson(request, USER_BY_ID(adminUserId)) as Promise<Item>,
    getJson(request, `${ROLES}?${query}`) as Promise<ListBody>,
    getJson(request, `${GROUPS}?${query}`) as Promise<ListBody>,
  ]);
  const roleNames = ((adminDetail.roleBindings ?? []) as Item[]).map((binding) => {
    const roleId = stringValue(binding.roleId ?? binding.id);
    const role = rolesBody.items?.find((item) => item.id === roleId);
    return stringValue(role?.displayName || role?.name || binding.roleName || binding.displayName);
  });
  const groupNames = ((adminDetail.groupMemberships ?? []) as Item[]).map((binding) => {
    const groupId = stringValue(binding.groupId ?? binding.id);
    const group = groupsBody.items?.find((item) => item.id === groupId);
    return stringValue(
      group?.displayName || group?.name || binding.groupName || binding.displayName,
    );
  });
  expect(roleNames.length, "admin 缺少角色绑定").toBeGreaterThan(0);
  expect(groupNames.length, "admin 缺少用户组绑定").toBeGreaterThan(0);
  expect(roleNames.every(Boolean), "角色名称解析失败").toBeTruthy();
  expect(groupNames.every(Boolean), "用户组名称解析失败").toBeTruthy();

  const credentials = (demoDetail.credentialSummary ?? {}) as CredentialSummary;
  const prepared = process.env.E2E_PREPARE_FE24_FIXTURES === "true";
  if (prepared) {
    expect(credentials.hasAccessKey, "Access Key 正值夹具未持久化").toBe(true);
    expect(credentials.accessKeyMasked, "Access Key 掩码缺失").toBeTruthy();
    expect(credentials.accessSecretRotatedAt, "Access Secret 轮换时间缺失").toBeTruthy();
  }
  const organizationSlug = stringValue(org.slug || org.name) || "built-in";
  const fixtures: Record<string, string> = {
    organizationId,
    orgId: organizationId,
    organizationName: organizationSlug,
    orgName: organizationSlug,
    organizationSlug,
    owner: organizationSlug,
    userId: adminUserId,
    adminUserId,
    demoUserId,
    id: adminUserId,
    username: stringValue(account.name) || "admin",
    userName: stringValue(account.name) || "admin",
    demoUserName: stringValue(demoUser?.username),
    webhookId: demoUserId,
    applicationId,
    applicationName: stringValue(application?.displayName || application?.name),
    appName: stringValue(application?.displayName || application?.name),
    applicationSlug: stringValue(application?.slug || application?.name),
    applicationClientId: clientId,
    applicationRedirectUris: JSON.stringify(redirectUris),
    defaultApplicationPrepared: String(prepared),
    roleNames: JSON.stringify(roleNames),
    roleIds: JSON.stringify(
      ((adminDetail.roleBindings ?? []) as Item[]).map((binding) =>
        stringValue(binding.roleId ?? binding.id),
      ),
    ),
    groupNames: JSON.stringify(groupNames),
    groupIds: JSON.stringify(
      ((adminDetail.groupMemberships ?? []) as Item[]).map((binding) =>
        stringValue(binding.groupId ?? binding.id),
      ),
    ),
    credentialHasPassword: String(credentials.hasPassword === true),
    credentialPasswordAlgo: stringValue(credentials.passwordAlgo),
    credentialPasswordUpdatedAt: stringValue(credentials.passwordUpdatedAt),
    credentialHasAccessKey: String(credentials.hasAccessKey === true),
    credentialAccessKeyMasked: stringValue(credentials.accessKeyMasked),
    credentialAccessSecretRotatedAt: stringValue(credentials.accessSecretRotatedAt),
    credentialLastLogin: stringValue(demoDetail.lastSigninAt),
    credentialRecoveryCodeCount: String((demoDetail.recoveryCodes ?? []).length),
    organizationMfaNames: JSON.stringify(
      (((currentOrganization.settings as Item | undefined)?.mfaItems ?? []) as Item[])
        .map((item) => stringValue(item.name).toUpperCase())
        .filter(Boolean),
    ),
  };
  const requiredKeys = [
    "organizationSlug",
    "userId",
    "demoUserId",
    "demoUserName",
    "applicationId",
    "applicationName",
    "applicationClientId",
    "credentialPasswordAlgo",
  ];
  for (const key of requiredKeys) {
    if (!fixtures[key]) throw new Error(`fixtures 缺少 ${key}`);
  }

  fs.mkdirSync(path.dirname(FIXTURES_FILE), { recursive: true });
  fs.writeFileSync(FIXTURES_FILE, `${JSON.stringify(fixtures, null, 2)}\n`, "utf8");
});

const ISOLATION_ENV = [
  "E2E_PREPARE_FE24_FIXTURES",
  "DATABASE_URL",
  "DB_DSN",
  "POSTGRES_DSN",
  "APP_DATABASE_URL",
  "MIGRATION_DATABASE_URL",
  "E2E_ISOLATED_DATABASE_NAME",
  "VITE_API_TARGET",
  "PGHOST",
  "PGHOSTADDR",
];

test.describe("fixture database isolation", () => {
  let previous: Record<string, string | undefined>;

  test.beforeEach(() => {
    previous = Object.fromEntries(ISOLATION_ENV.map((key) => [key, process.env[key]]));
    for (const key of ISOLATION_ENV) delete process.env[key];
    process.env.E2E_PREPARE_FE24_FIXTURES = "true";
  });

  test.afterEach(() => {
    for (const key of ISOLATION_ENV) {
      const value = previous[key];
      if (value === undefined) delete process.env[key];
      else process.env[key] = value;
    }
  });

  test("rejects a write target without explicit database configuration", () => {
    expect(() => assertIsolatedFixtureTarget()).toThrow("DATABASE_URL");
  });

  test("rejects a matching but non-isolated database name", () => {
    process.env.DATABASE_URL = "postgresql:///guliangiam_dev?host=/tmp";
    process.env.E2E_ISOLATED_DATABASE_NAME = "guliangiam_dev";
    expect(() => assertIsolatedFixtureTarget()).toThrow("非隔离命名约定");
  });

  test("rejects a declared name that differs from the DSN", () => {
    process.env.DATABASE_URL = "postgresql:///guliangiam_e2e_fe24_20261129?host=/tmp";
    process.env.E2E_ISOLATED_DATABASE_NAME = "guliangiam_e2e_other";
    expect(() => assertIsolatedFixtureTarget()).toThrow("数据库名不一致");
  });

  test("rejects an application DSN targeting another database", () => {
    process.env.DATABASE_URL = "postgresql:///guliangiam_e2e_fe24_20261129?host=/tmp";
    process.env.E2E_ISOLATED_DATABASE_NAME = "guliangiam_e2e_fe24_20261129";
    process.env.APP_DATABASE_URL = "postgresql:///guliangiam_dev?host=/tmp";
    expect(() => assertIsolatedFixtureTarget()).toThrow("APP_DATABASE_URL");
  });

  test("rejects a higher-priority DSN targeting another database", () => {
    process.env.DATABASE_URL = "postgresql:///guliangiam_e2e_fe24_20261129?host=/tmp";
    process.env.E2E_ISOLATED_DATABASE_NAME = "guliangiam_e2e_fe24_20261129";
    process.env.DB_DSN = "postgresql:///guliangiam_dev?host=/tmp";
    expect(() => assertIsolatedFixtureTarget()).toThrow("DB_DSN");
  });

  test("rejects a remote database with the same isolated name", () => {
    process.env.DATABASE_URL = "postgres://db.example.test:5432/guliangiam_e2e_fe24_20261129";
    process.env.E2E_ISOLATED_DATABASE_NAME = "guliangiam_e2e_fe24_20261129";
    expect(() => assertIsolatedFixtureTarget()).toThrow("本地隔离 PostgreSQL");
  });

  test("rejects a remote host override on an otherwise local URL", () => {
    process.env.DATABASE_URL =
      "postgres://localhost:5432/guliangiam_e2e_fe24_20261129?host=db.example.test";
    process.env.E2E_ISOLATED_DATABASE_NAME = "guliangiam_e2e_fe24_20261129";
    expect(() => assertIsolatedFixtureTarget()).toThrow("本地隔离 PostgreSQL");
  });

  test("rejects a remote hostaddr override on an otherwise local URL", () => {
    process.env.DATABASE_URL =
      "postgres://localhost:5432/guliangiam_e2e_fe24_20261129?hostaddr=192.0.2.10";
    process.env.E2E_ISOLATED_DATABASE_NAME = "guliangiam_e2e_fe24_20261129";
    expect(() => assertIsolatedFixtureTarget()).toThrow("本地隔离 PostgreSQL");
  });

  test("rejects a multi-host target containing a remote host", () => {
    process.env.DATABASE_URL =
      "postgres:///guliangiam_e2e_fe24_20261129?host=localhost,db.example.test";
    process.env.E2E_ISOLATED_DATABASE_NAME = "guliangiam_e2e_fe24_20261129";
    expect(() => assertIsolatedFixtureTarget()).toThrow("本地隔离 PostgreSQL");
  });

  test("rejects a repeated host parameter containing a remote target", () => {
    process.env.DATABASE_URL =
      "postgres://localhost:5432/guliangiam_e2e_fe24_20261129?host=localhost&host=db.example.test";
    process.env.E2E_ISOLATED_DATABASE_NAME = "guliangiam_e2e_fe24_20261129";
    expect(() => assertIsolatedFixtureTarget()).toThrow("本地隔离 PostgreSQL");
  });

  test("rejects a repeated hostaddr parameter containing a remote target", () => {
    process.env.DATABASE_URL =
      "postgres://localhost:5432/guliangiam_e2e_fe24_20261129?hostaddr=127.0.0.1&hostaddr=192.0.2.10";
    process.env.E2E_ISOLATED_DATABASE_NAME = "guliangiam_e2e_fe24_20261129";
    expect(() => assertIsolatedFixtureTarget()).toThrow("本地隔离 PostgreSQL");
  });

  test("rejects an implicit host inherited from the environment", () => {
    process.env.DATABASE_URL = "postgresql:///guliangiam_e2e_fe24_20261129";
    process.env.E2E_ISOLATED_DATABASE_NAME = "guliangiam_e2e_fe24_20261129";
    process.env.PGHOST = "localhost";
    expect(() => assertIsolatedFixtureTarget()).toThrow("必须显式指定本地主机");
  });

  test("rejects a remote inherited hostaddr when the DSN does not override it", () => {
    process.env.DATABASE_URL = "postgres://localhost:5432/guliangiam_e2e_fe24_20261129";
    process.env.E2E_ISOLATED_DATABASE_NAME = "guliangiam_e2e_fe24_20261129";
    process.env.PGHOSTADDR = "192.0.2.10";
    expect(() => assertIsolatedFixtureTarget()).toThrow("本地隔离 PostgreSQL");
  });

  test("rejects a database query override on an otherwise isolated URL", () => {
    process.env.DATABASE_URL =
      "postgres://localhost:5432/guliangiam_e2e_fe24_20261129?dbname=guliangiam_dev";
    process.env.E2E_ISOLATED_DATABASE_NAME = "guliangiam_e2e_fe24_20261129";
    expect(() => assertIsolatedFixtureTarget()).toThrow("数据库名必须来自 URL 路径");
  });

  test("rejects a database alias query override on an otherwise isolated URL", () => {
    process.env.DATABASE_URL =
      "postgres://localhost:5432/guliangiam_e2e_fe24_20261129?database=guliangiam_dev";
    process.env.E2E_ISOLATED_DATABASE_NAME = "guliangiam_e2e_fe24_20261129";
    expect(() => assertIsolatedFixtureTarget()).toThrow("数据库名必须来自 URL 路径");
  });

  test("rejects an API target outside the pinned local origin", () => {
    process.env.DATABASE_URL = "postgresql:///guliangiam_e2e_fe24_20261129?host=/tmp";
    process.env.E2E_ISOLATED_DATABASE_NAME = "guliangiam_e2e_fe24_20261129";
    process.env.VITE_API_TARGET = "https://api.example.test";
    expect(() => assertIsolatedFixtureTarget()).toThrow("本地 HTTP 后端");
  });

  test("accepts a matching isolated database", () => {
    process.env.DATABASE_URL = "postgresql:///guliangiam_e2e_fe24_20261129?host=/tmp";
    process.env.E2E_ISOLATED_DATABASE_NAME = "guliangiam_e2e_fe24_20261129";
    expect(() => assertIsolatedFixtureTarget()).not.toThrow();
  });

  test("does not require write configuration when fixture preparation is disabled", () => {
    delete process.env.E2E_PREPARE_FE24_FIXTURES;
    expect(() => assertIsolatedFixtureTarget()).not.toThrow();
  });
});
