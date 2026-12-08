import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { test, expect, type Page } from "@playwright/test";
import { loadFixtureIds } from "./fixtures";
import { shouldRunE2E } from "./helpers";

const AUTH_STATE = path.resolve(path.dirname(fileURLToPath(import.meta.url)), ".auth/admin.json");
if (fs.existsSync(AUTH_STATE)) test.use({ storageState: AUTH_STATE });

const ids = loadFixtureIds();
const prepared = ids.defaultApplicationPrepared === "true";

async function gotoPage(page: Page, target: string) {
  await page.goto(target, { waitUntil: "domcontentloaded" });
  await page.waitForLoadState("networkidle", { timeout: 5000 }).catch(() => undefined);
  expect(new URL(page.url()).pathname, `${target} 会话不可用`).not.toBe("/login");
}

function userPath(username: string, tab: string) {
  return `/users/${encodeURIComponent(ids.organizationSlug)}/${encodeURIComponent(username)}?tab=${tab}`;
}

test.describe("FE-B-18 real management data", () => {
  test.skip(!shouldRunE2E, "ENABLE_E2E 未启用：需要真实后端");

  test("应用列表显示真实 Client ID 与 Redirect URI", async ({ page }) => {
    await gotoPage(page, "/applications");
    const row = page
      .locator(".ant-table-tbody tr")
      .filter({ hasText: ids.applicationName })
      .first();
    await expect(row).toBeVisible();
    await expect(row).toContainText(ids.applicationClientId);
    for (const uri of JSON.parse(ids.applicationRedirectUris) as string[]) {
      await expect(row).toContainText(uri);
    }
  });

  test("组织列表将默认应用 UUID 解析为名称", async ({ page }, testInfo) => {
    test.skip(testInfo.project.name !== "viewport-1440", "FE-B-18 桌面数据断言只在 1440 视口执行");
    test.skip(!prepared, "需要 E2E_PREPARE_FE24_FIXTURES=true 建立默认应用正值夹具");
    await gotoPage(page, "/organizations");
    const row = page
      .locator(".ant-table-tbody tr")
      .filter({ hasText: ids.organizationName })
      .first();
    await expect(row).toBeVisible();
    const cell = row.getByRole("cell", { name: ids.applicationName, exact: true });
    await expect(cell).toBeVisible();
    await expect(row).not.toContainText(ids.applicationId);
  });

  test("用户权限区显示角色与用户组名称而非 UUID", async ({ page }, testInfo) => {
    test.skip(testInfo.project.name !== "viewport-1440", "FE-B-18 桌面数据断言只在 1440 视口执行");
    await gotoPage(page, userPath(ids.userName, "account"));
    const section = (title: string) =>
      page.locator(".gl-form-section").filter({
        has: page.getByRole("heading", { name: title, exact: true }),
      });
    const roles = section("Roles");
    const groups = section("Groups");
    for (const name of JSON.parse(ids.roleNames) as string[]) {
      await expect(roles.getByText(name, { exact: true }).first()).toBeVisible();
    }
    for (const name of JSON.parse(ids.groupNames) as string[]) {
      await expect(groups.getByText(name, { exact: true }).first()).toBeVisible();
    }
    for (const id of JSON.parse(ids.roleIds) as string[]) {
      await expect(roles.locator(".ant-tag").filter({ hasText: id })).toHaveCount(0);
    }
    for (const id of JSON.parse(ids.groupIds) as string[]) {
      await expect(groups.locator(".ant-tag").filter({ hasText: id })).toHaveCount(0);
    }
  });

  test("凭证账户概览逐项显示真实凭据状态", async ({ page }, testInfo) => {
    test.skip(testInfo.project.name !== "viewport-1440", "FE-B-18 桌面数据断言只在 1440 视口执行");
    test.skip(!prepared, "需要 E2E_PREPARE_FE24_FIXTURES=true 建立 Access Key 正值夹具");
    await gotoPage(page, userPath(ids.demoUserName, "credentials"));
    const cell = (label: string) =>
      page
        .getByRole("rowheader", { name: label, exact: true })
        .locator("xpath=following-sibling::td[1]");
    const passwordTag = cell("Password Set").locator(".ant-tag");
    await expect(passwordTag).toHaveText(ids.credentialHasPassword === "true" ? "Yes" : "No");
    if (ids.credentialHasPassword === "true") {
      await expect(passwordTag).toHaveClass(/ant-tag-green/);
    } else {
      await expect(passwordTag).not.toHaveClass(/ant-tag-green/);
    }
    await expect(cell("Password Algorithm")).toHaveText(ids.credentialPasswordAlgo);
    await expect(cell("Access Key Configured").locator(".ant-tag")).toHaveText("Yes");
    await expect(cell("Access Key Configured").locator(".ant-tag")).toHaveClass(/ant-tag-green/);
    await expect(cell("Access Key Preview")).toHaveText(ids.credentialAccessKeyMasked);
    const expectedPasswordDate = await page.evaluate(
      (value) => (value ? new Date(value).toLocaleString() : "-"),
      ids.credentialPasswordUpdatedAt,
    );
    const expectedRotationDate = await page.evaluate(
      (value) => (value ? new Date(value).toLocaleString() : "-"),
      ids.credentialAccessSecretRotatedAt,
    );
    const expectedLastLogin = await page.evaluate(
      (value) => (value ? new Date(value).toLocaleString() : "-"),
      ids.credentialLastLogin,
    );
    await expect(cell("Last Password Change")).toHaveText(expectedPasswordDate);
    await expect(cell("Secret Last Rotated")).toHaveText(expectedRotationDate);
    await expect(cell("Last Login")).toHaveText(expectedLastLogin);
    await expect(cell("Recovery Code Count")).toHaveText(ids.credentialRecoveryCodeCount);
  });

  test("用户 MFA 添加范围由组织配置与已绑定因子共同决定", async ({ page }, testInfo) => {
    test.skip(testInfo.project.name !== "viewport-1440", "FE-B-18 桌面数据断言只在 1440 视口执行");
    await gotoPage(page, userPath(ids.demoUserName, "mfa"));
    await expect(page.getByText("Authenticator App (TOTP)", { exact: true })).toBeVisible();
    const configured = JSON.parse(ids.organizationMfaNames) as string[];
    expect(configured).toEqual(["EMAIL", "TOTP"]);
    const selector = page.getByRole("combobox", {
      name: "Select an MFA method to add",
      exact: true,
    });
    await selector.click();
    const options = page.locator(".ant-select-dropdown:visible .ant-select-item-option");
    await expect(options).toHaveCount(1);
    await expect(options.first()).toContainText("Email");
    await selector.press("ArrowDown");
    await selector.press("Enter");
    const selectRoot = selector.locator(
      "xpath=ancestor::div[contains(concat(' ', normalize-space(@class), ' '), ' ant-select ')][1]",
    );
    const selectedLabel = selectRoot.locator(".ant-select-content");
    await expect(selectedLabel).toHaveAttribute("title", "Email");
    await expect(selectedLabel).toHaveText("Email");
    await expect(page.getByRole("button", { name: "Add method", exact: true })).toBeEnabled();
  });
});
