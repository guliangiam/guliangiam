/**
 * 资料字段单份清单（DES-014 §4.1 / §6.1）。
 *
 * 账户中心与用户详情共用同一份字段描述符：字段名、顺序、控件语义与组织账户项
 * 键只在这里维护。两页分别在「基本资料」与「扩展资料」分区内渲染同一份清单，
 * 页面中不允许再写第二份 `Form.Item` 名字与标签映射。
 */

export type ProfileFieldName =
  | "homepage"
  | "education"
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
};

/**
 * 基本资料分区（DES-014 §5.4）。设计顺序为显示名、名、姓、头像、性别、生日、语言；
 * 名/姓与头像不在资料表单里（schema 无对应列，头像在身份概览出现一次），
 * 因此这里只承载性别、生日、语言三项，显示名仍由页面的基本资料卡片直接渲染。
 */
export const PROFILE_BASIC_FIELDS: readonly ProfileFieldDescriptor[] = [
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
 * 地域字段（国家/地区、省份、所在地）留在扩展资料，基本资料不再重复承载。
 */
export const PROFILE_EXTENDED_FIELDS: readonly ProfileFieldDescriptor[] = [
  { name: "homepage", control: "url", accountItem: "Homepage", labelKey: "user.homepage" },
  { name: "education", control: "text", accountItem: "Education", labelKey: "user.education" },
  {
    name: "countryCode",
    control: "country",
    accountItem: "Country/Region",
    labelKey: "user.countryCode",
  },
  { name: "region", control: "text", accountItem: "Region", labelKey: "user.province" },
  { name: "location", control: "text", accountItem: "Location", labelKey: "user.location" },
  { name: "bio", control: "textarea", accountItem: "Bio", labelKey: "user.bio" },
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
