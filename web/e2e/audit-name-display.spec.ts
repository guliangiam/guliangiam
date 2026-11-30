import { expect, test } from "@playwright/test";

const organizationId = "11111111-1111-7111-8111-111111111111";
const actorId = "22222222-2222-7222-8222-222222222222";
const roleId = "33333333-3333-7333-8333-333333333333";
const applicationId = "44444444-4444-7444-8444-444444444444";

const record = {
  id: "55555555-5555-7555-8555-555555555555",
  organizationId,
  organizationName: "Backend Organization",
  actorId,
  actorName: null,
  action: "role.updated",
  resourceType: "role",
  resourceId: roleId,
  resourceName: "Backend Auditor",
  ip: "127.0.0.1",
  userAgent: "audit-e2e",
  metadata: {},
  createdAt: "2026-11-30T00:00:00Z",
};

const applicationRecord = {
  ...record,
  id: "77777777-7777-7777-8777-777777777777",
  action: "application.update.failed",
  resourceType: "Application",
  resourceId: applicationId,
  applicationId,
  applicationName: "Audit Portal",
  resourceName: null,
};

const metadataApplicationRecord = {
  ...record,
  id: "88888888-8888-8888-8888-888888888888",
  action: "auth.login.failed",
  resourceType: "session",
  resourceId: "",
  applicationId,
  applicationName: "Audit Portal",
  resourceName: null,
};

function list(items: unknown[]) {
  return { items, page: { page: 1, pageSize: 50, total: items.length } };
}

test.beforeEach(async ({ page }) => {
  await page.route("**/api/v1/**", async (route) => {
    const path = new URL(route.request().url()).pathname;
    let body: unknown = {};
    if (path === "/api/v1/auth/account") {
      body = {
        account: { owner: "built-in", name: "admin", isAdmin: true },
        organization: {
          id: organizationId,
          name: "built-in",
          displayName: "Backend Organization",
          navItems: [],
          userNavItems: [],
        },
        needUpdatePassword: false,
      };
    } else if (path === "/api/v1/auth/permissions") {
      body = {
        menus: ["/audit/operation-logs", "/audit/error-logs", "/audit/login-logs", "/records"],
        actions: ["record:read"],
        resources: ["record"],
      };
    } else if (path === "/api/v1/records/audit-logs") {
      body = list([record, applicationRecord, metadataApplicationRecord]);
    } else if (path === "/api/v1/records/login-logs") {
      body = list([
        {
          id: "66666666-6666-7666-8666-666666666666",
          username: "admin",
          result: "failure",
          organizationId,
          organizationName: null,
          applicationId,
          applicationName: null,
          ip: "127.0.0.1",
          reason: "bad credentials",
          createdAt: "2026-11-30T00:00:00Z",
        },
      ]);
    } else if (path === "/api/v1/records") {
      body = list([record, applicationRecord, metadataApplicationRecord]);
    } else if (path === "/api/v1/users") {
      body = list([
        {
          id: actorId,
          organizationId,
          username: "mapped-actor",
          displayName: "Mapped Actor",
          avatarUrl: "",
          email: "",
          phone: "",
          userType: "member",
          status: "active",
          isAdmin: false,
          isForbidden: false,
          createdAt: "2026-11-30T00:00:00Z",
        },
      ]);
    } else if (path === "/api/v1/organizations") {
      body = list([
        {
          id: organizationId,
          slug: "built-in",
          displayName: "Mapped Organization",
          websiteUrl: "",
          logoUrl: "",
          defaultApplicationId: "",
          status: "active",
          createdAt: "2026-11-30T00:00:00Z",
          updatedAt: "2026-11-30T00:00:00Z",
        },
      ]);
    } else if (path === "/api/v1/applications") {
      body = list([
        {
          id: applicationId,
          organizationId,
          slug: "portal",
          name: "portal",
          displayName: "Mapped Application",
          category: "web",
          appType: "oidc",
          domain: "",
          status: "active",
          createdAt: "2026-11-30T00:00:00Z",
          updatedAt: "2026-11-30T00:00:00Z",
        },
      ]);
    }
    await route.fulfill({
      status: 200,
      contentType: "application/json",
      body: JSON.stringify(body),
    });
  });
});

for (const path of ["/audit/operation-logs", "/audit/error-logs", "/records"]) {
  test(`audit names render without UUID-only labels: ${path}`, async ({ page }) => {
    await page.goto(path);
    await expect(page.getByText("Backend Auditor", { exact: true })).toBeVisible();
    await expect(page.getByText("Audit Portal", { exact: true })).toHaveCount(2);
    await expect(page.getByTitle(applicationId)).toHaveCount(2);
    await expect(page.getByText("Mapped Actor", { exact: true })).toHaveCount(3);
    await expect(page.getByText(actorId, { exact: true })).toHaveCount(0);
    await expect(page.getByText(roleId, { exact: true })).toHaveCount(0);
    await expect(page.getByTitle(actorId)).toHaveCount(3);
    await expect(page.getByTitle(roleId)).toBeVisible();
  });
}

test("login audit names render without UUID-only labels", async ({ page }) => {
  await page.goto("/audit/login-logs");
  await expect(page.getByText("Mapped Organization", { exact: true })).toBeVisible();
  await expect(page.getByText("Mapped Application", { exact: true })).toBeVisible();
  await expect(page.getByText(organizationId, { exact: true })).toHaveCount(0);
  await expect(page.getByText(applicationId, { exact: true })).toHaveCount(0);
  await expect(page.getByTitle(organizationId)).toBeVisible();
  await expect(page.getByTitle(applicationId)).toBeVisible();
});
