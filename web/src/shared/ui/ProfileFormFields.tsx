import { Col, DatePicker, Form, Input, Row, Select } from "antd";
import type { Rule } from "antd/es/form";
import { useTranslation } from "react-i18next";
import { CountryCodeSelect } from "@/shared/ui/CountryCodeSelect";
import {
  buildAccountItemRules,
  type AccountItemsMap,
} from "@/features/account-items/useAccountItems";
import type { ProfileFieldPolicy } from "@/features/profile/field-policy";
import {
  PROFILE_BASIC_FIELDS,
  PROFILE_EXTENDED_FIELDS,
  type ProfileFieldDescriptor,
  type ProfileFieldName,
} from "@/features/profile/profile-fields";
import {
  formatBirthdayForAPI,
  getProfileGenderOptions,
  getProfileLanguageOptions,
  toBirthdayFieldValue,
  toCountryFieldValue,
  withLegacyProfileOption,
} from "@/features/profile/profile-values";

export type ProfileFormFieldsProps = {
  /** 字段可写性策略（DES-014 §4.2 三层叠加后的结果）。 */
  policy: (name: string) => ProfileFieldPolicy;
  /** 账户项规则，用于把组织 regex 变成表单校验。 */
  accountItems?: AccountItemsMap;
  /**
   * 页面既有的标签键覆盖。两页的标签键历史不同（`account.location` 与
   * `user.location`），语义一致；统一文案属于 i18n 收口，不在本组件内强改。
   */
  labelOverrides?: Partial<Record<ProfileFieldName, string>>;
  /**
   * 必填字段的提示键覆盖（DES-014 §5.4）。键按 resource 命名空间解析，
   * 缺省 `user.validation.displayNameRequired`；账户中心传 `account.*` 文案。
   */
  requiredMessages?: Partial<Record<ProfileFieldName, string>>;
  /** 管理面用日期选择器，自助面保留可承载历史脏值的文本框。 */
  birthdayControl?: "date" | "text";
  /** 两列布局（≥768px），单列用于窄屏或嵌在卡片内。 */
  columns?: 1 | 2;
  /**
   * 渲染哪些字段组（DES-014 §5.4）。账户中心把基本资料与扩展资料放在两张卡片里，
   * 因此需要分开渲染；缺省只渲染扩展资料，保持既有调用点行为。
   */
  sections?: readonly ("basic" | "extended")[];
};

function fieldLabel(
  field: ProfileFieldDescriptor,
  overrides: ProfileFormFieldsProps["labelOverrides"],
  t: (key: string) => string,
  tc: (key: string) => string,
): string {
  const key = overrides?.[field.name] ?? field.labelKey;
  return field.labelNamespace === "common" ? tc(key) : t(key);
}

/**
 * 共享资料字段渲染器（DES-014 §6.1 `ProfileFormFields`）。
 *
 * 按 `sections` 渲染「基本资料」与「扩展资料」两组字段（含显示名、名、姓）；
 * 页面的分区卡片与保存动作由调用方决定，但字段名、顺序与校验只来自
 * descriptors，避免同名字段在同一个 Form 里被重复注册。
 */
export function ProfileFormFields({
  policy,
  accountItems,
  labelOverrides,
  requiredMessages,
  birthdayControl = "text",
  columns = 2,
  sections = ["extended"],
}: ProfileFormFieldsProps) {
  const { t } = useTranslation("resource");
  const { t: tc } = useTranslation("common");

  // 基本资料在前（DES-014 §5.4 顺序），扩展资料在后；两组共用一个渲染循环，
  // 字段清单只来自 descriptors，页面不得再写第二份 Form.Item 映射。
  const fields = [
    ...(sections.includes("basic") ? PROFILE_BASIC_FIELDS : []),
    ...(sections.includes("extended") ? PROFILE_EXTENDED_FIELDS : []),
  ];

  const rulesFor = (field: ProfileFieldDescriptor, baseline: Rule[] = []): Rule[] => {
    const rules = [...baseline];
    if (field.required) {
      rules.push({
        required: true,
        whitespace: true,
        message: t(requiredMessages?.[field.name] ?? "user.validation.displayNameRequired"),
      });
    }
    return buildAccountItemRules(accountItems ?? {}, field.accountItem, rules, {
      message: tc("form.patternInvalid"),
    });
  };
  // 生日是 DATE 列：组织 regex 必须匹配归一后的 YYYY-MM-DD，而不是控件的对象值。
  const birthdayRules = buildAccountItemRules(accountItems ?? {}, "Birthday", [], {
    message: tc("form.patternInvalid"),
    normalize: (value) => formatBirthdayForAPI(value),
  });

  const colSpan = columns === 2 ? { xs: 24, sm: 12 } : { span: 24 };
  const watchedLanguage = Form.useWatch("language");
  const watchedGender = Form.useWatch("gender");
  const watchedCountryCode = Form.useWatch("countryCode");
  const legacyCountry = toCountryFieldValue(
    typeof watchedCountryCode === "string" ? watchedCountryCode : "",
  );

  return (
    <Row gutter={16}>
      {fields.map((field) => {
        const fieldPolicy = policy(field.accountItem);
        if (!fieldPolicy.visible) return null;
        const disabled = !fieldPolicy.editable;
        const label = fieldLabel(field, labelOverrides, t, tc);
        const span = field.fullWidth ? { span: 24 } : colSpan;

        switch (field.control) {
          case "country":
            return (
              <Col key={field.name} {...span}>
                <Form.Item label={label} name={field.name} rules={rulesFor(field)}>
                  <CountryCodeSelect
                    style={{ width: "100%" }}
                    disabled={disabled}
                    ariaLabel={label}
                    legacyValue={legacyCountry.legacyRaw}
                  />
                </Form.Item>
              </Col>
            );
          case "language":
            return (
              <Col key={field.name} {...span}>
                <Form.Item label={label} name={field.name} rules={rulesFor(field)}>
                  <Select
                    allowClear
                    options={withLegacyProfileOption(
                      getProfileLanguageOptions(tc),
                      watchedLanguage,
                    )}
                    disabled={disabled}
                  />
                </Form.Item>
              </Col>
            );
          case "gender":
            return (
              <Col key={field.name} {...span}>
                <Form.Item label={label} name={field.name} rules={rulesFor(field)}>
                  <Select
                    allowClear
                    options={withLegacyProfileOption(getProfileGenderOptions(t), watchedGender)}
                    disabled={disabled}
                  />
                </Form.Item>
              </Col>
            );
          case "birthday":
            return (
              <Col key={field.name} {...span}>
                <Form.Item
                  label={label}
                  name={field.name}
                  rules={field.accountItem === "Birthday" ? birthdayRules : rulesFor(field)}
                  getValueProps={(value) => {
                    if (birthdayControl === "text") return { value };
                    if (value && typeof value === "object" && typeof value.isValid === "function") {
                      return { value: value.isValid() ? value : undefined };
                    }
                    return { value: toBirthdayFieldValue(value).value };
                  }}
                >
                  {birthdayControl === "date" ? (
                    <DatePicker format="YYYY-MM-DD" style={{ width: "100%" }} disabled={disabled} />
                  ) : (
                    <Input placeholder="YYYY-MM-DD" disabled={disabled} />
                  )}
                </Form.Item>
              </Col>
            );
          case "textarea":
            return (
              <Col key={field.name} {...span}>
                <Form.Item label={label} name={field.name} rules={rulesFor(field)}>
                  <Input.TextArea rows={2} disabled={disabled} />
                </Form.Item>
              </Col>
            );
          case "url":
            return (
              <Col key={field.name} {...span}>
                <Form.Item
                  label={label}
                  name={field.name}
                  rules={rulesFor(field, [{ type: "url", message: tc("form.invalidUrl") }])}
                >
                  <Input placeholder="https://example.com" disabled={disabled} />
                </Form.Item>
              </Col>
            );
          default:
            return (
              <Col key={field.name} {...span}>
                <Form.Item label={label} name={field.name} rules={rulesFor(field)}>
                  <Input disabled={disabled} />
                </Form.Item>
              </Col>
            );
        }
      })}
    </Row>
  );
}
