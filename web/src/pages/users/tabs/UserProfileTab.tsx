import { Card } from "antd";
import { useTranslation } from "react-i18next";
import PropertyTable from "@/shared/ui/PropertyTable";
import { FormSection } from "@/shared/ui/FormSection";
import { ProfileFormFields } from "@/shared/ui/ProfileFormFields";
import type { CustomPropertyRow } from "./types";
import type { CustomAttributeDefinition } from "@/shared/api/iam/user";
import { createProfilePolicyResolver } from "@/features/profile/field-policy";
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
 * 用户详情·扩展资料分区。字段清单、顺序与控件来自共享渲染器（DES-014 §6.1），
 * 与账户中心同源；基本资料与联系信息已由 `UserBasicTab` 的独立卡片承载，
 * 这里只渲染扩展资料与自定义属性，避免同一字段出现在两个分区（§5.4 约束 3）。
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

  return (
    <>
      <FormSection
        title={t("resource:user.extendedSection")}
        description={t("resource:user.profileSectionDesc")}
      >
        <ProfileFormFields
          policy={policy}
          accountItems={fieldPermissions}
          birthdayControl="date"
          sections={["extended"]}
        />
      </FormSection>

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
