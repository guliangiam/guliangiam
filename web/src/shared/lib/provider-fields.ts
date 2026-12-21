/**
 * 提供商字段能力注册表的前端投影（DES-016 §4.4 / §5.1）。
 *
 * 契约事实源是 `contracts/registries/provider-fields.yaml`；本模块是它的运行时
 * 投影，页面与 hook 只从这里读取「某类别有哪些分区、切换类别要清理哪些字段」，
 * 不再各自写 `category === "X"` 的分支。`scripts/check-provider-fields.py`
 * 校验 YAML 与类别目录一致，`provider-fields.test.ts` 校验本投影与 YAML 语义一致。
 */

/** 分区清单固定七项，顺序即设计基线，不随类别抖动（DES-016 §4.4）。 */
export const PROVIDER_SECTION_ORDER = [
  "basic",
  "credentials",
  "dynamic",
  "policy",
  "user-mapping",
  "auth-switches",
  "test",
] as const;

export type ProviderSectionKey = (typeof PROVIDER_SECTION_ORDER)[number];

/** 四类统一新建入口族 + 其余类别的兜底族。 */
export type ProviderFieldFamilyKey =
  | "identity"
  | "captcha"
  | "faceid"
  | "notification"
  | "messaging"
  | "storage"
  | "other";

export type ProviderCredentialFields = { clientId: boolean; clientSecret: boolean };

export type ProviderFieldFamily = {
  family: ProviderFieldFamilyKey;
  /** 该族覆盖的 UI 类别值（与 useProviderCategories 的 category value 同集合）。 */
  categories: readonly string[];
  /** 连接与凭据分区渲染哪几个通用凭据输入。 */
  credentials: ProviderCredentialFields;
  /** 用户映射分区是否适用。 */
  userMapping: boolean;
  /** 认证开关分区是否适用（区内字段仍按 isAuthSwitchApplicable 逐个判定）。 */
  authSwitches: boolean;
  /**
   * 切换类别/类型时必须清空的凭据字段。用于统计「已清空 N 项凭据」提示，
   * 与 provider-create-state 的整表清理清单同源（后者覆盖面更大）。
   */
  clearedCredentialFields: readonly string[];
};

/**
 * 分区可用性。`basic`/`dynamic`/`policy`/`test` 对全部类别成立 —— 策略区承载
 * 「是否可登录」与只读能力摘要，测试区承载探针或「该类型无连接探针」说明，
 * 两者始终有可呈现内容，因此不参与按族裁剪。
 */
export type ProviderSectionAvailability = Record<ProviderSectionKey, boolean>;

export const PROVIDER_FIELD_FAMILIES: readonly ProviderFieldFamily[] = [
  {
    family: "identity",
    categories: ["OAuth", "OIDC", "SAML"],
    // 身份类的 Client ID / Secret 目前由 DynamicProviderFields 按类型渲染；
    // 拆到独立凭据分区属于 DES-011 §6 的落地项，这里保持与现状一致。
    credentials: { clientId: false, clientSecret: false },
    userMapping: true,
    authSwitches: true,
    clearedCredentialFields: [
      "clientId",
      "clientSecret",
      "clientId2",
      "clientSecret2",
      "cert",
      "metadata",
    ],
  },
  {
    family: "captcha",
    categories: ["Captcha"],
    credentials: { clientId: false, clientSecret: false },
    userMapping: false,
    authSwitches: true,
    clearedCredentialFields: ["clientId", "clientSecret"],
  },
  {
    family: "faceid",
    categories: ["FaceId"],
    credentials: { clientId: false, clientSecret: false },
    userMapping: false,
    authSwitches: true,
    clearedCredentialFields: ["accessKeyId", "accessKeySecret"],
  },
  {
    family: "notification",
    categories: ["Notification"],
    credentials: { clientId: false, clientSecret: false },
    userMapping: false,
    authSwitches: true,
    clearedCredentialFields: [
      "webhookUrl",
      "accessToken",
      "corpId",
      "agentId",
      "appId",
      "templateId",
      "smtpHost",
      "smtpPort",
      "fromAddress",
      "smtpUsername",
      "signName",
      "templateCode",
      "accessKeyId",
      "accessKeySecret",
    ],
  },
  {
    family: "messaging",
    categories: ["Email", "SMS"],
    credentials: { clientId: false, clientSecret: false },
    userMapping: false,
    authSwitches: true,
    clearedCredentialFields: [
      "accessKeyId",
      "accessKeySecret",
      "password",
      "appSecret",
      "host",
      "port",
    ],
  },
  {
    family: "storage",
    categories: ["Storage"],
    credentials: { clientId: false, clientSecret: false },
    userMapping: false,
    authSwitches: true,
    clearedCredentialFields: ["accessKeyId", "accessKeySecret", "customApi", "host", "port"],
  },
  {
    family: "other",
    categories: ["MFA", "Payment", "Web3", "Scan", "IDVerification", "Log", "Audit"],
    // Scan 的 App Secret 只能由通用凭据分区承载，其余类别在动态区自渲染。
    credentials: { clientId: true, clientSecret: false },
    userMapping: false,
    authSwitches: true,
    clearedCredentialFields: ["clientId", "clientSecret", "password", "appSecret"],
  },
] as const;

const FAMILY_BY_CATEGORY: ReadonlyMap<string, ProviderFieldFamily> = new Map(
  PROVIDER_FIELD_FAMILIES.flatMap((family) =>
    family.categories.map((category) => [category, family] as const),
  ),
);

const FALLBACK_FAMILY: ProviderFieldFamily = {
  family: "other",
  categories: [],
  credentials: { clientId: false, clientSecret: false },
  userMapping: false,
  authSwitches: true,
  clearedCredentialFields: [],
};

/** 未知类别回落到与 `other` 相同的保守能力集（不额外暴露凭据分区）。 */
export function providerFieldFamily(category: string | null | undefined): ProviderFieldFamily {
  if (!category) return FALLBACK_FAMILY;
  const family = FAMILY_BY_CATEGORY.get(category);
  if (family) return family;
  return { ...FALLBACK_FAMILY, categories: [] };
}

/** 七分区在该类别下是否可用；不可用的分区在导航中置灰而不隐藏。 */
export function providerSectionAvailability(
  category: string | null | undefined,
): ProviderSectionAvailability {
  const family = providerFieldFamily(category);
  return {
    basic: true,
    credentials: family.credentials.clientId || family.credentials.clientSecret,
    dynamic: true,
    policy: true,
    "user-mapping": family.userMapping,
    "auth-switches": family.authSwitches,
    test: true,
  };
}

/** 切换类别时必须清理的凭据字段（用于「已清空 N 项凭据」提示）。 */
export function providerClearedCredentialFields(category: string | null | undefined): string[] {
  return [...providerFieldFamily(category).clearedCredentialFields];
}

/**
 * 统计切换前实际填写了值的凭据字段数量。只统计注册表声明的字段，
 * 避免把名称/组织等身份字段算作凭据。
 */
export function countFilledCredentialFields(
  values: Record<string, unknown> | null | undefined,
  category: string | null | undefined,
): number {
  if (!values) return 0;
  return providerClearedCredentialFields(category).filter((field) => {
    const value = values[field];
    if (value === undefined || value === null) return false;
    if (typeof value === "string") return value.trim().length > 0;
    if (Array.isArray(value)) return value.length > 0;
    return true;
  }).length;
}
