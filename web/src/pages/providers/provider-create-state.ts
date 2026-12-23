import { DEDICATED_CHANNEL_FIELDS } from "./provider-create-adapters";
import { countFilledCredentialFields } from "@/shared/lib/provider-fields";
import { isHttpError } from "@/shared/api/http";
import { CAPTCHA_PROVIDERS, FACE_ID_PROVIDERS, LDAPS } from "@/shared/api/paths";

/**
 * Fields shared by several provider categories. Switching category must clear
 * values left by the previous dynamic form before a full-store submit.
 */
export const CATEGORY_CONFIG_FIELDS = [
  "subType",
  "method",
  "clientId",
  "clientSecret",
  "clientId2",
  "clientSecret2",
  "authUrl",
  "tokenUrl",
  "userInfoUrl",
  "callbackUrl",
  "signingAlg",
  "idpEntityId",
  "ssoUrl",
  "sloUrl",
  "metadata",
  "issuerUrl",
  "region",
  "host",
  "databaseType",
  "template",
  "customApi",
  "customHeader",
  "customBody",
  "admin",
  "password",
  "appId",
  "agentId",
  "contentType",
  "sender",
  "receiver",
  "providerUrl",
  "userMapping",
  "idvSceneId",
] as const;

export type ProviderCreateCategoryReset = Record<string, unknown> & {
  providerType: undefined;
  scopes: string[];
  port: number;
};

/**
 * 新建态草稿必须按入口隔离。统一新建路由 `/providers/new` 承载所有提供商类别，
 * 若所有深链共用 `providers:new` 一个草稿键，上次编辑 Notification 留下的草稿
 * 会在 FaceId/Captcha 深链硬加载时恢复并覆盖 URL 预置类别。
 *
 * 无 category 的统一入口使用 `new:unified`；显式深链按 category（及 source）
 * 分键，避免 dedicated/unified 通知形态互相污染。
 */
export function providerCreateDraftScope(search: URLSearchParams): string {
  const category = search.get("category");
  if (!category) return "new:unified";
  const source = search.get("source");
  return source ? `new:${category}:${source}` : `new:${category}`;
}

/**
 * 统一新建页的标题必须随当前类别变化。此前固定使用 `provider.newProvider`
 * （“新建 身份提供商”），导致 FaceId/Captcha/Notification 深链与手动切换后
 * 标题仍称“身份提供商”。复用各专用控制台已存在且多语言齐备的标题 key；
 * 其余类别（OAuth/SAML/Email/…）回退到通用 provider.newProvider。
 */
export function providerCreateTitleKey(category: string | undefined | null): string {
  switch (category) {
    case "FaceId":
      return "faceId.newProvider";
    case "Captcha":
      return "captcha.newProvider";
    case "Notification":
      return "notification.newProvider";
    default:
      return "provider.newProvider";
  }
}

/**
 * Cross-category fields are not unmounted consistently by every dynamic
 * provider field. Clear the complete stale-value whitelist before rendering
 * the next category so getFieldsValue(true) cannot submit another category's
 * credentials or endpoint configuration.
 */
export function buildProviderCategoryReset(
  category: string,
  options: { isNew: boolean; canUseDedicatedNotification: boolean },
): ProviderCreateCategoryReset {
  const reset: Record<string, unknown> = { providerType: undefined };
  for (const field of CATEGORY_CONFIG_FIELDS) reset[field] = "";
  for (const field of DEDICATED_CHANNEL_FIELDS) reset[field] = "";
  reset.scopes = [];
  reset.port = 0;

  if (options.isNew) {
    reset.notificationSource =
      category === "Notification" && !options.canUseDedicatedNotification ? "unified" : "dedicated";
    if (category === "FaceId") reset.providerType = "aliyun";
    // Captcha 类型选项的首项是 UI 值 "Default"（经 captchaUITypeToKind 映射为
    // 后端枚举 "default"）；通用播种的 "Custom" 不在 captchaProviderType 枚举内，
    // 不预置会让默认新建路径提交 422。
    if (category === "Captcha") reset.providerType = "Default";
    if (category === "Notification") {
      reset.providerType = reset.notificationSource === "unified" ? "DingTalk" : "email";
    }
  }
  return reset as ProviderCreateCategoryReset;
}

/**
 * 切换类别/类型前已填写的凭据项数（DES-016 §5.4.3）。清理后必须明确告知
 * 「已清空 N 项凭据」，否则用户会以为旧密钥仍被沿用。
 */
export function countClearedCredentials(
  values: Record<string, unknown> | null | undefined,
  category: string | null | undefined,
): number {
  return countFilledCredentialFields(values, category);
}

/** 托管 kind 的专用控制台入口（与 contracts/registries/provider-kinds.yaml 的 managed_via 对应）。 */
const MANAGED_CONSOLE_PATH: Readonly<Record<string, string>> = {
  [LDAPS]: "/ldaps",
  [CAPTCHA_PROVIDERS]: "/providers?category=Captcha",
  [FACE_ID_PROVIDERS]: "/providers?category=FaceId",
};

export type ManagedKindErrorInfo = {
  kind?: string;
  /** 服务端声明的专用管理端点，取值为 paths.ts 中的对应常量（如 CAPTCHA_PROVIDERS）。 */
  managedBy: string;
  /** 前端可跳转的控制台路径。 */
  consolePath: string;
};

/**
 * 识别统一端点的 `422 + meta.managedBy`（DES-016 §8.3）。
 *
 * 托管类型禁止在统一端点写入，必须呈现为顶部告警 + 控制台跳转，而不是
 * 字段级红字——字段标红会让用户反复修改永远不可能通过的输入。
 */
export function managedKindErrorInfo(error: unknown): ManagedKindErrorInfo | null {
  if (!isHttpError(error) || error.status !== 422) return null;
  const details = (error.details ?? error.meta) as Record<string, unknown> | undefined;
  const managedBy = details?.managedBy;
  if (typeof managedBy !== "string" || !managedBy) return null;
  return {
    kind: typeof details?.value === "string" ? details.value : undefined,
    managedBy,
    consolePath: MANAGED_CONSOLE_PATH[managedBy] ?? "/providers",
  };
}
