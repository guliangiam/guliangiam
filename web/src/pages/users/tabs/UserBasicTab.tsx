import type { FormInstance } from "antd";
import { Alert, Col, Form, Input, Row, Select, Space, Switch, Tag } from "antd";
import { useTranslation } from "react-i18next";
import { FormSection } from "@/shared/ui/FormSection";
import { ImageCropUpload } from "@/shared/ui/ImageCropUpload";
import { ProfileFormFields } from "@/shared/ui/ProfileFormFields";
import { ResetContactModal } from "@/shared/ui/ResetContactModal";
import { createProfilePolicyResolver } from "@/features/profile/field-policy";
import { toBirthdayFieldValue } from "@/features/profile/profile-values";
import { getAccountStatusOptions, getUserTypeOptions } from "./types";
import type { UserDetailFormValues } from "./types";
import {
  isFieldVisible,
  isFieldDisabled,
  getFieldRegex,
  type AccountItemsMap,
} from "@/features/account-items/useAccountItems";

/** 资料分区的四个独立锚点（DES-014 §5.1）；页面按 `?tab=` 只渲染其中一个。 */
export type UserBasicSection = "overview" | "basic" | "contact" | "attributes";

interface UserBasicTabProps {
  form: FormInstance<UserDetailFormValues>;
  /** 本实例渲染哪一张卡片；缺省渲染全部（兼容既有调用点与单测）。 */
  section?: UserBasicSection;
  owner?: string;
  /** Human-readable organization name; `owner` keeps carrying the UUID. */
  organizationName?: string;
  name?: string;
  userId?: string;
  organizationId?: string;
  currentCountryCode?: string;
  canAdminUsers?: boolean;
  isSelf?: boolean;
  fieldPermissions?: AccountItemsMap;
  /** 联系方式重置/验证成功后回调：刷新页面数据以同步 verified 标记。 */
  onContactUpdated?: () => void;
}

/**
 * 用户详情·资料分区的管理面版式（DES-014 §5.4 / §5.1）。
 *
 * 页面按 `section` 渲染四张独立卡片，各自拥有导航锚点，仍属同一 `<form>`
 * 与同一次保存：
 *   身份概览（组织/用户名/头像，头像只在这里出现一次）→
 *   基本资料（显示名、名、姓、性别、生日、语言，与账户中心同源渲染）→
 *   联系与验证（邮箱、手机号 + 验证状态与重置入口）→
 *   账号属性（类型、状态、管理员标记、标签、外部 ID）。
 * 字段清单与校验只来自 `ProfileFormFields` 与组织账户项，页面不再手写
 * 第二份 `Form.Item` 名字/标签映射（§5.4 约束 3）。
 */
export default function UserBasicTab({
  form,
  section,
  owner,
  organizationName,
  name,
  userId,
  organizationId,
  currentCountryCode,
  canAdminUsers = false,
  isSelf = false,
  fieldPermissions = {},
  onContactUpdated,
}: UserBasicTabProps) {
  const { t } = useTranslation();
  const show = (key: UserBasicSection) => section === undefined || section === key;

  // 验证状态直接跟随表单值（保存/重置后由页面回填最新标记）。
  const emailVerified = Form.useWatch("emailVerified", form);
  const phoneVerified = Form.useWatch("phoneVerified", form);

  // i18n-aware option constants
  const ACCOUNT_STATUS_OPTIONS = getAccountStatusOptions(t);
  const USER_TYPE_OPTIONS = getUserTypeOptions(t);

  const fp = fieldPermissions;
  // 三层可写性策略（DES-014 §4.2）：管理面路径 → 组织账户项 → 业务状态。
  const policy = createProfilePolicyResolver({ mode: "admin", accountItems: fp });

  // 生日是 DATE 列：无法归一的历史值保留在表单里并就地提示，不静默变成空值。
  // DatePicker 会把 store 里的值换成 dayjs 对象，而表单值类型只声明了字符串，
  // 因此这里按 unknown 收窄后再判定。
  const watchedBirthday = Form.useWatch("birthday", form) as unknown;
  const storedBirthday =
    typeof watchedBirthday === "string"
      ? watchedBirthday
      : watchedBirthday && typeof (watchedBirthday as { format?: unknown }).format === "function"
        ? (watchedBirthday as { format: (pattern: string) => string }).format("YYYY-MM-DD")
        : "";
  const legacyBirthday = toBirthdayFieldValue(storedBirthday).legacyRaw;

  return (
    <>
      {show("overview") && (
        <FormSection title={t("resource:user.identityOverviewSection")}>
          <Row gutter={16}>
            {isFieldVisible(fp, "Organization") && (
              <Col xs={24} sm={12} md={12}>
                <Form.Item label={t("organization")} name="owner">
                  {/* 表单值仍是组织 UUID；仅把展示换成组织名，避免暴露不可读 id。 */}
                  <Select
                    disabled
                    options={owner ? [{ value: owner, label: organizationName || owner }] : []}
                  />
                </Form.Item>
              </Col>
            )}
            {isFieldVisible(fp, "Name") && (
              <Col xs={24} sm={12} md={12}>
                <Form.Item label={t("name")} name="name">
                  <Input disabled />
                </Form.Item>
              </Col>
            )}
            {isFieldVisible(fp, "Avatar") && (
              <Col xs={24} sm={12} md={12}>
                <Form.Item label={t("resource:user.avatar")} data-help-field="avatar">
                  <ImageCropUpload
                    value={form.getFieldValue("avatarUrl")}
                    onChange={(url) => form.setFieldValue("avatarUrl", url)}
                    tag="avatar"
                    owner={owner}
                    name={name}
                    shape="circle"
                    label={t("uploadPhoto")}
                    disabled={isFieldDisabled(fp, "Avatar")}
                  />
                </Form.Item>
              </Col>
            )}
          </Row>
        </FormSection>
      )}
      {show("basic") && (
        <FormSection
          title={t("resource:user.basicSection")}
          description={t("resource:user.basicSectionDesc")}
        >
          <ProfileFormFields
            policy={policy}
            accountItems={fp}
            birthdayControl="date"
            sections={["basic"]}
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
        </FormSection>
      )}
      {show("contact") && (
        <FormSection title={t("resource:user.contactSection")}>
          <Row gutter={16}>
            {isFieldVisible(fp, "Email") && (
              <Col xs={24} sm={12} md={12}>
                <Form.Item
                  label={
                    <Space size={4}>
                      {t("email")}
                      <Tag
                        color={emailVerified ? "success" : "warning"}
                        style={{ marginInlineEnd: 0 }}
                      >
                        {emailVerified
                          ? t("resource:user.verification.verified", "Verified")
                          : t("resource:user.verification.unverified", "Unverified")}
                      </Tag>
                    </Space>
                  }
                  name="email"
                  rules={
                    getFieldRegex(fp, "Email")
                      ? [
                          {
                            pattern: new RegExp(getFieldRegex(fp, "Email")!),
                            message: t("resource:form.invalidFormat"),
                          },
                        ]
                      : [{ type: "email", message: t("common:form.invalidEmail") }]
                  }
                >
                  <Input
                    type="email"
                    disabled={isFieldDisabled(fp, "Email")}
                    // antd v6 弃用 addonAfter；重置入口放进 suffix，保持 Form.Item
                    // 只有一个受控子元素（否则 value/onChange 无法注入）。
                    suffix={
                      userId ? (
                        <ResetContactModal
                          userId={userId}
                          organizationId={organizationId}
                          mode="email"
                          disabled={isFieldDisabled(fp, "Email")}
                          onSuccess={onContactUpdated}
                        />
                      ) : undefined
                    }
                  />
                </Form.Item>
              </Col>
            )}
            {isFieldVisible(fp, "Phone") && (
              <Col xs={24} sm={12} md={12}>
                <Form.Item
                  label={
                    <Space size={4}>
                      {t("resource:user.phone")}
                      <Tag
                        color={phoneVerified ? "success" : "warning"}
                        style={{ marginInlineEnd: 0 }}
                      >
                        {phoneVerified
                          ? t("resource:user.verification.verified", "Verified")
                          : t("resource:user.verification.unverified", "Unverified")}
                      </Tag>
                    </Space>
                  }
                  name="phone"
                  rules={
                    getFieldRegex(fp, "Phone")
                      ? [
                          {
                            pattern: new RegExp(getFieldRegex(fp, "Phone")!),
                            message: t("resource:form.invalidFormat"),
                          },
                        ]
                      : [
                          {
                            pattern: /^[+]?[\d\s\-()]{6,20}$/,
                            message: t("common:form.invalidPhone"),
                          },
                        ]
                  }
                >
                  <Input
                    disabled={isFieldDisabled(fp, "Phone")}
                    suffix={
                      userId ? (
                        <ResetContactModal
                          userId={userId}
                          organizationId={organizationId}
                          mode="phone"
                          currentCountryCode={currentCountryCode}
                          disabled={isFieldDisabled(fp, "Phone")}
                          onSuccess={onContactUpdated}
                        />
                      ) : undefined
                    }
                  />
                </Form.Item>
              </Col>
            )}
          </Row>
        </FormSection>
      )}
      {show("attributes") && (
        <FormSection title={t("resource:user.accountAttributesSection")}>
          <Row gutter={16}>
            {isFieldVisible(fp, "ID") && (
              <Col xs={24} sm={12} md={12}>
                <Form.Item label={t("resource:user.externalId")} name="externalId">
                  <Input disabled={isFieldDisabled(fp, "ID")} />
                </Form.Item>
              </Col>
            )}
            {isFieldVisible(fp, "User type") && (
              <Col xs={24} sm={12} md={12}>
                <Form.Item label={t("userType")} name="userType">
                  <Select options={USER_TYPE_OPTIONS} disabled={isFieldDisabled(fp, "User type")} />
                </Form.Item>
              </Col>
            )}
            {isFieldVisible(fp, "Status") && (
              <Col xs={24} sm={12} md={12}>
                <Form.Item label={t("resource:user.status")} name="accountStatus">
                  <Select
                    options={ACCOUNT_STATUS_OPTIONS}
                    disabled={isFieldDisabled(fp, "Status")}
                  />
                </Form.Item>
              </Col>
            )}
            {/* 管理员开关从「账号与权限」合并至此：与 userType 同属账号身份，
              避免两处都能改管理员属性。 */}
            {canAdminUsers && isFieldVisible(fp, "User type") && (
              <Col xs={24} sm={12} md={12}>
                <Form.Item
                  label={t("isAdmin", "Administrator")}
                  name="isAdmin"
                  valuePropName="checked"
                  extra={t("resource:user.adminHint", {
                    defaultValue:
                      "Legacy administrator flag for console permission projection and compatible flows. Changing it requires users:admin; self-revocation and removing the last active administrator are rejected.",
                  })}
                >
                  <Switch disabled={isSelf || isFieldDisabled(fp, "User type")} />
                </Form.Item>
              </Col>
            )}
            {isFieldVisible(fp, "Tag") && (
              <Col xs={24} sm={12} md={12}>
                <Form.Item label={t("resource:user.tag")} name="tag">
                  <Input disabled={isFieldDisabled(fp, "Tag")} />
                </Form.Item>
              </Col>
            )}
          </Row>
        </FormSection>
      )}
    </>
  );
}
