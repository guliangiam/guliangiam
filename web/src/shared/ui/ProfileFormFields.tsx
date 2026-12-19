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
  /** 管理面用日期选择器，自助面保留可承载历史脏值的文本框。 */
  birthdayControl?: "date" | "text";
  /** 两列布局（≥768px），单列用于窄屏或嵌在卡片内。 */
  columns?: 1 | 2;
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
 * 只负责「扩展资料」分区：显示名与联系方式的归属在账户中心是基本资料、
 * 在用户详情是 UserBasicTab，纳入同一渲染器会与既有分区重复注册同名字段。
 */
export function ProfileFormFields({
  policy,
  accountItems,
  labelOverrides,
  birthdayControl = "text",
  columns = 2,
}: ProfileFormFieldsProps) {
  const { t } = useTranslation("resource");
  const { t: tc } = useTranslation("common");

  const rulesFor = (field: ProfileFieldDescriptor, baseline: Rule[] = []): Rule[] =>
    buildAccountItemRules(accountItems ?? {}, field.accountItem, baseline, {
      message: tc("form.patternInvalid"),
    });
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
      {PROFILE_EXTENDED_FIELDS.map((field) => {
        const fieldPolicy = policy(field.accountItem);
        if (!fieldPolicy.visible) return null;
        const disabled = !fieldPolicy.editable;
        const label = fieldLabel(field, labelOverrides, t, tc);

        switch (field.control) {
          case "country":
            return (
              <Col key={field.name} {...colSpan}>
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
              <Col key={field.name} {...colSpan}>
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
              <Col key={field.name} {...colSpan}>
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
              <Col key={field.name} {...colSpan}>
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
              <Col key={field.name} {...colSpan}>
                <Form.Item label={label} name={field.name} rules={rulesFor(field)}>
                  <Input.TextArea rows={2} disabled={disabled} />
                </Form.Item>
              </Col>
            );
          case "url":
            return (
              <Col key={field.name} {...colSpan}>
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
              <Col key={field.name} {...colSpan}>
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
