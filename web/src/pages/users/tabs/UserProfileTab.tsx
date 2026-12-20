import { Alert, Card, Form } from "antd";
import { useTranslation } from "react-i18next";
import PropertyTable from "@/shared/ui/PropertyTable";
import { ProfileFormFields } from "@/shared/ui/ProfileFormFields";
import type { CustomPropertyRow } from "./types";
import type { CustomAttributeDefinition } from "@/shared/api/iam/user";
import { createProfilePolicyResolver } from "@/features/profile/field-policy";
import { toBirthdayFieldValue } from "@/features/profile/profile-values";
import type { AccountItemsMap } from "@/features/account-items/useAccountItems";

interface UserProfileTabProps {
  customProperties: CustomPropertyRow[];
  /** 与「资料」表单共享同一份 state，保存时随 profile 一起提交。 */
  onCustomPropertiesChange: (properties: CustomPropertyRow[]) => void;
  definitions?: CustomAttributeDefinition[];
  /** 无 users:write 时整页只读：控件禁用，避免「能输入但存不进去」。 */
  readOnly?: boolean;
  /** 组织账户项的可见/禁用/正则规则；缺省配置时保持字段全开。 */
  fieldPermissions?: AccountItemsMap;
}

/**
 * 用户详情·资料分区。字段清单、顺序与控件来自共享渲染器（DES-014 §6.1），
 * 与账户中心同源；管理面额外渲染自定义属性表。
 */
export default function UserProfileTab({
  customProperties,
  onCustomPropertiesChange,
  definitions,
  readOnly = false,
  fieldPermissions = {},
}: UserProfileTabProps) {
  const { t } = useTranslation();
  // 三层可写性策略（DES-014 §4.2）：管理面路径 → 组织账户项 → 业务状态。
  const policy = createProfilePolicyResolver({
    mode: "admin",
    accountItems: fieldPermissions,
    readOnly,
  });

  const watchedBirthday = Form.useWatch("birthday");
  const storedBirthday =
    typeof watchedBirthday === "string"
      ? watchedBirthday
      : watchedBirthday && typeof watchedBirthday.format === "function"
        ? watchedBirthday.format("YYYY-MM-DD")
        : "";
  const legacyBirthday = toBirthdayFieldValue(storedBirthday).legacyRaw;

  return (
    <>
      <ProfileFormFields
        policy={policy}
        accountItems={fieldPermissions}
        birthdayControl="date"
        sections={["basic", "extended"]}
      />
      {legacyBirthday && (
        <Alert
          type="warning"
          showIcon
          style={{ marginTop: -8, marginBottom: 16 }}
          title={t("resource:user.unrecognizedBirthday", "Unrecognized date value: {{value}}", {
            value: legacyBirthday,
          })}
          description={t(
            "resource:user.unrecognizedBirthdayHint",
            "Select a valid date before saving. The birthday column is a DATE; if this value came from stored data, it also requires a data-integrity investigation.",
          )}
        />
      )}

      <Card
        title={t("resource:user.tabs.properties", "Properties")}
        size="small"
        style={{ marginTop: 16 }}
      >
        <PropertyTable
          value={customProperties}
          onChange={onCustomPropertiesChange}
          readOnly={readOnly}
          definitions={definitions}
        />
      </Card>
    </>
  );
}
