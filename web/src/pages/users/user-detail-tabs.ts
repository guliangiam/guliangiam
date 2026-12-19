/**
 * 用户详情页的分区导航模型。
 *
 * 资料分区分按 DES-014 §5.1 拆成独立锚点（身份概览 / 基本资料 / 联系与验证 /
 * 扩展资料 / 账号属性），其余业务维度保持原 8 个分区中的实名认证、身份、权限、
 * 凭证、MFA、会话与授权、资产与托管。
 *
 * URL 只保存 `?tab=<分区 key>`；旧 Tab key 通过别名折叠，保证老链接仍能定位。
 */

export type UserDetailTabKey =
  | "overview"
  | "basic"
  | "contact"
  | "profile"
  | "realname"
  | "attributes"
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

/** 全部业务分区，顺序即默认导航顺序（资料组按 DES-014 §5.1 排列）。 */
export const USER_DETAIL_TABS: readonly UserDetailTabEntry[] = [
  { key: "overview", labelKey: "resource:user.identityOverviewSection" },
  { key: "basic", labelKey: "resource:user.basicSection" },
  { key: "contact", labelKey: "resource:user.contactSection" },
  { key: "profile", labelKey: "resource:user.extendedSection" },
  { key: "realname", labelKey: "resource:user.tabs.realname" },
  { key: "attributes", labelKey: "resource:user.accountAttributesSection" },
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
 * 旧参数/自然写法别名。原 12 个 Tab 与更早的分组名都折叠到新分区：
 * 实名认证字段归入实名认证，自定义属性归入扩展资料，consents 归入会话，
 * finance/managed 归入资产，access 归入身份。
 */
const TAB_ALIASES: Record<string, UserDetailTabKey> = {
  properties: "profile",
  custom: "profile",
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

/** URL `?tab=` → 可渲染的分区 key；未知值回落到默认 Basic。 */
export function resolveUserDetailTab(raw: string | null | undefined): UserDetailTabKey {
  const value = (raw ?? "").trim();
  if (!value) return "basic";
  if (USER_DETAIL_TAB_KEY_SET.has(value)) return value as UserDetailTabKey;
  return TAB_ALIASES[value] ?? TAB_ALIASES[value.toLowerCase()] ?? "basic";
}
