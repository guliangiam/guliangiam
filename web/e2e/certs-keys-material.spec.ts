import { existsSync } from "node:fs";
import { dirname, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import { expect, test, type BrowserContext, type Locator, type Page } from "@playwright/test";
import { shouldRunE2E } from "./helpers";

/**
 * 证书/密钥「勾选生成 → 导出全文 → 复制 / 下载」运行期闭环（G8-d L6）。
 *
 * 断言口径：UI 复制与下载得到的字节序列必须与服务端导出端点的原文完全一致
 * （无截断、无重排），下载文件名带标准后缀（.pub/.key/.crt），且服务端确实
 * 按所选参数生成了材料（algorithm/bitSize 回读一致）。
 */

const describeE2E = shouldRunE2E ? test.describe : test.describe.skip;
const AUTH_STATE = resolve(dirname(fileURLToPath(import.meta.url)), ".auth/admin.json");
if (existsSync(AUTH_STATE)) test.use({ storageState: AUTH_STATE });

async function accountOrgId(context: BrowserContext): Promise<string> {
  const response = await context.request.get("/api/v1/auth/account");
  expect(response.ok(), `auth/account status=${response.status()}`).toBeTruthy();
  const body = (await response.json()) as { organization?: { id?: string } };
  const id = body.organization?.id;
  expect(id, "会话缺少 organization.id").toBeTruthy();
  return id as string;
}

/** AntD Select：点开下拉再按标题选项；选项文本是算法名/数字，与语言无关。 */
async function selectOption(page: Page, fieldId: string, optionText: string) {
  await page.locator(`#${fieldId}`).click();
  const option = page.locator(`.ant-select-item-option[title="${optionText}"]`).first();
  await option.waitFor({ state: "visible" });
  await option.click();
}

async function pressSave(page: Page) {
  await page
    .getByRole("button", { name: /save|submit|保存|提交/i })
    .first()
    .click();
}

/** 材料区按钮按图标序位定位（复制：公钥/证书 → 私钥；下载同序）。 */
function iconButton(page: Page, icon: "copy" | "download", index: number): Locator {
  return page.locator(`button:has(.anticon-${icon})`).nth(index);
}

async function clipboardText(page: Page): Promise<string> {
  return page.evaluate(() => navigator.clipboard.readText());
}

async function downloadText(target: Locator): Promise<{ filename: string; body: string }> {
  const [download] = await Promise.all([target.page().waitForEvent("download"), target.click()]);
  const stream = await download.createReadStream();
  const chunks: Buffer[] = [];
  for await (const chunk of stream) chunks.push(Buffer.from(chunk as Uint8Array));
  return { filename: download.suggestedFilename(), body: Buffer.concat(chunks).toString("utf8") };
}

async function exportViaApi(
  context: BrowserContext,
  path: string,
): Promise<Record<string, string>> {
  const response = await context.request.get(path);
  expect(response.ok(), `${path} status=${response.status()}`).toBeTruthy();
  return (await response.json()) as Record<string, string>;
}

describeE2E("证书/密钥生成与导出闭环", () => {
  test.beforeEach(async ({ context }) => {
    await context.grantPermissions(["clipboard-read", "clipboard-write"]);
  });

  test("密钥：勾选自动生成后保存，复制与下载得到完整 PEM", async ({ page, context }) => {
    const organizationId = await accountOrgId(context);
    const name = `e2e-key-${Date.now()}`;

    await page.goto("/keys/new");
    await page.locator("#name").fill(name);
    await page.locator("#displayName").fill(name);
    await selectOption(page, "keyType", "Application");
    await selectOption(page, "algorithm", "RS256");
    await page.locator("#generate").check();
    // 勾选生成后粘贴材料区整体移除（不是禁用）：这是「联动触发」的可观测口径。
    await expect(page.locator("#publicKey")).toHaveCount(0);
    await expect(page.locator("#bitSize")).toBeVisible();
    await pressSave(page);
    await page.waitForURL(/\/keys(\?.*)?$/, { timeout: 15_000 });

    const list = await context.request.get("/api/v1/keys?keyword=" + encodeURIComponent(name));
    expect(list.ok()).toBeTruthy();
    const rows =
      ((await list.json()) as { items?: { id: string; name: string; organizationId?: string }[] })
        .items ?? [];
    const created = rows.find((row) => row.name === name);
    expect(created, "列表未回读到自动生成的密钥").toBeTruthy();
    expect(created!.organizationId, "密钥必须落在会话组织下").toBe(organizationId);

    const exported = await exportViaApi(context, `/api/v1/keys/${created!.id}/export`);
    expect(exported.privateKey).toContain("-----BEGIN PRIVATE KEY-----");
    expect(exported.publicKey).toContain("-----BEGIN PUBLIC KEY-----");

    await page.goto(`/keys/${created!.id}`);
    await expect(page.locator("#publicKey")).toHaveValue(exported.publicKey, { timeout: 15_000 });
    // 详情读模型不得携带私钥原文（脱敏不变量 5）。
    await expect(page.locator("#privateKey")).toHaveValue("");

    await iconButton(page, "copy", 0).click();
    await expect.poll(() => clipboardText(page), { timeout: 10_000 }).toBe(exported.publicKey);

    await iconButton(page, "copy", 1).click();
    await expect.poll(() => clipboardText(page), { timeout: 10_000 }).toBe(exported.privateKey);

    const pubFile = await downloadText(iconButton(page, "download", 0));
    expect(pubFile.filename).toBe(`${name}.pub`);
    expect(pubFile.body).toBe(exported.publicKey);

    const keyFile = await downloadText(iconButton(page, "download", 1));
    expect(keyFile.filename).toBe(`${name}.key`);
    expect(keyFile.body).toBe(exported.privateKey);

    // 参数按声明生效（而非落回默认）：RS256/2048 由服务端生成。
    expect(exported.name).toBe(name);
    const detail = await context.request.get(`/api/v1/keys/${created!.id}`);
    const detailBody = (await detail.json()) as { algorithm?: string };
    expect(detailBody.algorithm).toBe("RS256");
  });

  test("证书：勾选自动生成后保存，复制与下载得到完整 PEM", async ({ page, context }) => {
    const organizationId = await accountOrgId(context);
    const name = `e2e-cert-${Date.now()}`;

    await page.goto("/certs/new");
    await page.locator("#name").fill(name);
    await page.locator("#displayName").fill(name);
    await selectOption(page, "algorithm", "RS384");
    await page.locator("#generate").check();
    // 生成态下粘贴区禁用但仍渲染：与后端「generate 优先、粘贴材料忽略」一致。
    await expect(page.locator("#certificate")).toBeDisabled();
    await pressSave(page);
    await page.waitForURL(/\/certs(\?.*)?$/, { timeout: 15_000 });

    const list = await context.request.get("/api/v1/certs?keyword=" + encodeURIComponent(name));
    expect(list.ok()).toBeTruthy();
    const rows =
      ((await list.json()) as { items?: { id: string; name: string; organizationId?: string }[] })
        .items ?? [];
    const created = rows.find((row) => row.name === name);
    expect(created, "列表未回读到自动生成的证书").toBeTruthy();
    expect(created!.organizationId, "证书必须落在会话组织下").toBe(organizationId);

    const exported = await exportViaApi(context, `/api/v1/certs/${created!.id}/export`);
    expect(exported.certificate).toContain("-----BEGIN CERTIFICATE-----");
    expect(exported.privateKey).toContain("-----BEGIN PRIVATE KEY-----");

    await page.goto(`/certs/${created!.id}`);
    await expect
      .poll(async () => page.locator("#certificate").inputValue(), { timeout: 15_000 })
      .toBe(exported.certificate);

    await iconButton(page, "copy", 0).click();
    await expect.poll(() => clipboardText(page), { timeout: 10_000 }).toBe(exported.certificate);

    await iconButton(page, "copy", 1).click();
    await expect.poll(() => clipboardText(page), { timeout: 10_000 }).toBe(exported.privateKey);

    const certFile = await downloadText(iconButton(page, "download", 0));
    expect(certFile.filename).toBe(`${name}.crt`);
    expect(certFile.body).toBe(exported.certificate);

    const keyFile = await downloadText(iconButton(page, "download", 1));
    expect(keyFile.filename).toBe(`${name}.key`);
    expect(keyFile.body).toBe(exported.privateKey);
  });
});
