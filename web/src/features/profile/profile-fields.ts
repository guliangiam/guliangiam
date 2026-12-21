/**
 * 资料字段单份清单（DES-014 §4.1 / §6.1）。
 *
 * 账户中心与用户详情共用同一份字段描述符：字段名、顺序、控件语义与组织账户项
 * 键只在这里维护。两页分别在「基本资料」与「扩展资料」分区内渲染同一份清单，
 * 页面中不允许再写第二份 `Form.Item` 名字与标签映射。
 */

export type ProfileFieldName =
  | "displayName"
  | "firstName"
  | "lastName"
  | "homepage"
  | "education"
  | "title"
  | "affiliation"
  | "language"
  | "countryCode"
  | "region"
  | "location"
  | "gender"
  | "birthday"
  | "bio";

export type ProfileFieldControl =
  | "url"
  | "text"
  | "language"
  | "country"
  | "gender"
  | "birthday"
  | "textarea";

export type ProfileFieldDescriptor = {
  name: ProfileFieldName;
  control: ProfileFieldControl;
  /** 组织账户项（`accountItems`）里对应的字段名，用于可见/可改/正则策略。 */
  accountItem: string;
  /** 默认标签键；页面可用 labelOverrides 覆盖。 */
  labelKey: string;
  /** 标签键所属命名空间，缺省 resource。 */
  labelNamespace?: "resource" | "common";
  /** 必填字段：渲染器统一加 required + whitespace 规则，提示键可由页面覆盖。 */
  required?: boolean;
  /** 桌面整行（跨两列）。DES-014 §5.4 规定显示名整行。 */
  fullWidth?: boolean;
};

/**
 * 基本资料分区（DES-014 §5.4）。显示名、名、姓、性别、生日、语言六项同属一个
 * 视觉单元，与「扩展资料」各自独立卡片但共用同一次保存。
 *
 * 头像不在本清单内：§5.4 约束 1 要求头像只在「身份概览」出现一次，避免同一
 * 字段两个入口；名/姓是 users_profile 的真实列（first_name/last_name）。
 */
export const PROFILE_BASIC_FIELDS: readonly ProfileFieldDescriptor[] = [
  {
    name: "displayName",
    control: "text",
    accountItem: "Display name",
    labelKey: "displayName",
    labelNamespace: "common",
    required: true,
    fullWidth: true,
  },
  {
    name: "firstName",
    control: "text",
    accountItem: "First name",
    labelKey: "user.firstName",
  },
  {
    name: "lastName",
    control: "text",
    accountItem: "Last name",
    labelKey: "user.lastName",
  },
  {
    name: "gender",
    control: "gender",
    accountItem: "Gender",
    labelKey: "user.gender",
  },
  {
    name: "birthday",
    control: "birthday",
    accountItem: "Birthday",
    labelKey: "user.birthday",
  },
  {
    name: "language",
    control: "language",
    accountItem: "Language",
    labelKey: "language",
    labelNamespace: "common",
  },
] as const;

/**
 * 扩展资料分区的固定顺序。设计基线要求两页顺序一致，因此顺序只在这里定义。
 * 地域字段（国家/地区、省份、所在地）留在扩展资料，基本资料不再重复承载；
 * 职位与所属机构同属非必填补充信息，与主页/学历同组（DES-014 §4.1）。
 */
export const PROFILE_EXTENDED_FIELDS: readonly ProfileFieldDescriptor[] = [
  { name: "homepage", control: "url", accountItem: "Homepage", labelKey: "user.homepage" },
  { name: "education", control: "text", accountItem: "Education", labelKey: "user.education" },
  { name: "title", control: "text", accountItem: "Title", labelKey: "user.jobTitle" },
  {
    name: "affiliation",
    control: "text",
    accountItem: "Affiliation",
    labelKey: "user.affiliation",
  },
  {
    name: "countryCode",
    control: "country",
    accountItem: "Country/Region",
    labelKey: "user.countryCode",
  },
  { name: "region", control: "text", accountItem: "Region", labelKey: "user.province" },
  // DES-014 §5.5：扩展资料桌面两列时，所在地与简介整行，其余各占一列。
  {
    name: "location",
    control: "text",
    accountItem: "Location",
    labelKey: "user.location",
    fullWidth: true,
  },
  {
    name: "bio",
    control: "textarea",
    accountItem: "Bio",
    labelKey: "user.bio",
    fullWidth: true,
  },
] as const;

export const PROFILE_BASIC_FIELD_NAMES: readonly ProfileFieldName[] = PROFILE_BASIC_FIELDS.map(
  (field) => field.name,
);

export const PROFILE_EXTENDED_FIELD_NAMES: readonly ProfileFieldName[] =
  PROFILE_EXTENDED_FIELDS.map((field) => field.name);

/**
 * 自助资料补丁：联系方式必须从提交体中剔除（DES-014 §4.3 / UXF02）。
 *
 * 服务端自助 DTO 对 `email`/`phone` 采用严格解码，携带即 400；因此这不是
 * 「不显示」而是「永不提交」，任何页面都只能经此函数构造自助补丁。
 */
export function buildSelfProfilePatch(values: Record<string, unknown>): Record<string, unknown> {
  const patch: Record<string, unknown> = {};
  for (const [key, value] of Object.entries(values)) {
    if (key === "email" || key === "phone") continue;
    patch[key] = value;
  }
  return patch;
}
