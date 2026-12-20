/**
 * 用户详情页的分区导航模型（DES-014 §5.1 / §5.5）。
 *
 * 资料分区按产品裁决拆为三条 Tab（`profile` 基本资料、`contact` 联系与验证、
 * `extended` 扩展资料）；身份概览是页头只读摘要（不占 Tab），账号属性并入
 * `account` Tab 顶部。禁止再把多张互相独立的资料卡堆进同一个锚点。
 *
 * URL 只保存 `?tab=<分区 key>`；旧 key 通过别名折叠到新分区，未知值回落 `profile`。
 */

export type UserDetailTabKey =
  | "profile"
  | "contact"
  | "extended"
  | "realname"
  | "identity"
  | "account"
  | "credentials"
  | "mfa"
  | "sessions"
  | "assets";

export type UserDetailTabEntry = {
  key: UserDetailTabKey;
  labelKey: string;
};

/** 默认分区：未知/缺省 `?tab=` 一律落到基本资料。 */
export const USER_DETAIL_DEFAULT_TAB: UserDetailTabKey = "profile";

/** 全部业务分区，顺序即默认导航顺序（DES-014 §5.1）。 */
export const USER_DETAIL_TABS: readonly UserDetailTabEntry[] = [
  { key: "profile", labelKey: "resource:user.basicSection" },
  { key: "contact", labelKey: "resource:user.contactSection" },
  { key: "extended", labelKey: "resource:user.extendedSection" },
  { key: "realname", labelKey: "resource:user.tabs.realname" },
  { key: "identity", labelKey: "resource:user.tabs.identity" },
  { key: "account", labelKey: "resource:user.tabs.account" },
  { key: "credentials", labelKey: "resource:user.tabs.credentials" },
  { key: "mfa", labelKey: "resource:user.tabs.mfa" },
  { key: "sessions", labelKey: "resource:user.tabs.sessions" },
  { key: "assets", labelKey: "resource:user.tabs.assets" },
];

export const USER_DETAIL_TAB_KEYS: readonly UserDetailTabKey[] = USER_DETAIL_TABS.map(
  (tab) => tab.key,
);

const USER_DETAIL_TAB_KEY_SET = new Set<string>(USER_DETAIL_TAB_KEYS);

/**
 * 旧参数/自然写法别名。`basic` 仍是最常用的老深链，与 `properties`/`custom`/
 * `attributes` 一起折叠到 `profile`；实名认证、会话、资产、身份保留各自写法。
 */
const TAB_ALIASES: Record<string, UserDetailTabKey> = {
  basic: "profile",
  overview: "profile",
  properties: "profile",
  custom: "profile",
  attributes: "profile",
  "real-name": "realname",
  consents: "sessions",
  session: "sessions",
  finance: "assets",
  "managed-accounts": "assets",
  managedaccounts: "assets",
  payment: "assets",
  payments: "assets",
  access: "identity",
};

/** URL `?tab=` → 可渲染的分区 key；未知值回落到 `profile`。 */
export function resolveUserDetailTab(raw: string | null | undefined): UserDetailTabKey {
  const value = (raw ?? "").trim();
  if (!value) return USER_DETAIL_DEFAULT_TAB;
  if (USER_DETAIL_TAB_KEY_SET.has(value)) return value as UserDetailTabKey;
  return TAB_ALIASES[value] ?? TAB_ALIASES[value.toLowerCase()] ?? USER_DETAIL_DEFAULT_TAB;
}

/**
 * 表单字段 → 分区（UXF16）。保存校验失败时据此切换到错误所在分区，
 * 再由 `ResourceFormPage` 聚焦首个错误字段；未登记的字段不触发切换。
 */
const FIELD_TAB_MAP: Record<string, UserDetailTabKey> = {
  displayName: "profile",
  firstName: "profile",
  lastName: "profile",
  gender: "profile",
  birthday: "profile",
  language: "profile",
  avatarUrl: "profile",
  email: "contact",
  phone: "contact",
  addresses: "contact",
  homepage: "extended",
  education: "extended",
  title: "extended",
  affiliation: "extended",
  countryCode: "extended",
  region: "extended",
  location: "extended",
  bio: "extended",
  properties: "extended",
  userType: "account",
  accountStatus: "account",
  isAdmin: "account",
  tag: "account",
  externalId: "account",
  realName: "realname",
  idCardType: "realname",
  idCard: "realname",
  passportNo: "realname",
  issueCountry: "realname",
  issuingAuthority: "realname",
  idCardExpiry: "realname",
  driverLicenseNo: "realname",
};

/** 字段名（支持 `a.b` / `a[0].b` 形态）→ 分区；未登记返回 undefined。 */
export function resolveUserDetailTabForField(
  field: string | undefined,
): UserDetailTabKey | undefined {
  if (!field) return undefined;
  const normalized = field.replace(/\[\d+\]/g, "").split(".")[0];
  return FIELD_TAB_MAP[field] ?? FIELD_TAB_MAP[normalized];
}
