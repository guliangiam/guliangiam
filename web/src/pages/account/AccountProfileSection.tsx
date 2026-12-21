import { useEffect, useRef } from "react";
import { Alert, Avatar, Button, Form, Input, Space, Tag } from "antd";
import type { Rule } from "antd/es/form";
import { useTranslation } from "react-i18next";
import type { UserDetail, UpdateUserProfilePayload } from "@/shared/api/iam/user-types";
import type { AuthAccountContext } from "@/shared/api/iam/auth";
import type { AccountItem } from "@/shared/api/iam/organization";
import type { UseMutationResult } from "@tanstack/react-query";
import { normalizeIsoCountryCode, toDialCode } from "@/shared/ui/country-data";
import { toPhoneFieldValue } from "@/features/profile/profile-values";
import { clearTouchedFields } from "@/features/profile/profile-sync";
import { buildSelfProfilePatch } from "@/features/profile/profile-fields";
import { FormSection } from "@/shared/ui/FormSection";
import { ProfileFormFields } from "@/shared/ui/ProfileFormFields";
import { isHttpError } from "@/shared/api/http";
import { applyServerFieldErrors, buildServerFieldResolver } from "@/shared/lib/server-error";
import { createProfilePolicyResolver } from "@/features/profile/field-policy";
import { useAccountItems, buildAccountItemRules } from "@/features/account-items/useAccountItems";

type AccountProfileSectionProps = {
  account: AuthAccountContext | undefined;
  user: UserDetail | undefined;
  profileForm: ReturnType<typeof Form.useForm>[0];
  /** @deprecated Draft preservation is handled by touched-field inspection. */
  preserveFormThroughRefetch?: { current: boolean };
  updateProfileMutation: UseMutationResult<number | undefined, Error, UpdateUserProfilePayload>;
  /** 组织级账户项规则；仅明确为空配置时全部字段可见可编辑。 */
  accountItems?: AccountItem[];
  accountItemsError?: boolean;
  onRetryAccountItems?: () => void;
};

export function AccountProfileSection({
  account,
  user,
  profileForm,
  updateProfileMutation,
  accountItems,
  accountItemsError = false,
  onRetryAccountItems,
}: AccountProfileSectionProps) {
  const { t } = useTranslation("resource");
  const { t: tc } = useTranslation("common");
  const watchedCountryCode = Form.useWatch("countryCode", profileForm) as string | undefined;
  const legacyCountryCodeRef = useRef<string | null>(null);
  // 用户未改动国家时，历史拨号前缀（如 +86）必须省略而不是被清空。
  const loadedCountryCodeRef = useRef<string>("");
  const dialCode = toDialCode(watchedCountryCode ?? "");
  const itemsMap = useAccountItems({ accountItems, viewerRole: "self" });
  // 三层可写性策略（DES-014 §4.2）：路径 → 组织账户项 → 业务状态。
  const policy = createProfilePolicyResolver({
    mode: "self",
    accountItems: itemsMap,
    accountItemsError,
  });
  const isDisabled = (fieldName: string) => !policy(fieldName).editable;
  const isVisible = (fieldName: string) => policy(fieldName).visible;

  // 组织配置的 regex 应用到表单校验；非法表达式由共享 helper 安全忽略。
  const withPattern = (rules: Rule[], itemName: string): Rule[] =>
    buildAccountItemRules(itemsMap, itemName, rules, {
      message: tc("form.patternInvalid", "Value does not match the required pattern"),
    });

  useEffect(() => {
    if (!user) return;
    if (profileForm.isFieldsTouched()) return;
    const profile = user.profile;
    const profileCountryCode = typeof profile.countryCode === "string" ? profile.countryCode : "";
    const storedPhone = typeof profile.phone === "string" ? profile.phone : user.phone;
    const phoneValue = toPhoneFieldValue(profileCountryCode, storedPhone);
    // The select cannot represent a legacy dial prefix such as +86. Keep the
    // raw value so an unrelated save can omit rather than clear it.
    legacyCountryCodeRef.current = phoneValue.legacyCountryCode ?? null;
    loadedCountryCodeRef.current = phoneValue.countryCode;
    profileForm.setFieldsValue({
      displayName: profile.displayName ?? user.displayName ?? "",
      firstName: profile.firstName ?? "",
      lastName: profile.lastName ?? "",
      email: profile.email ?? user.email ?? "",
      phone: phoneValue.localPhone,
      countryCode: phoneValue.countryCode,
      region: profile.region ?? "",
      location: profile.location ?? "",
      gender: profile.gender ?? "",
      birthday: profile.birthday ?? "",
      bio: profile.bio ?? "",
      homepage: profile.homepage ?? profile.websiteUrl ?? "",
      education: profile.education ?? "",
      title: profile.title ?? "",
      affiliation: profile.affiliation ?? "",
      language: profile.language ?? "",
    });
    clearTouchedFields(profileForm, [
      "displayName",
      "firstName",
      "lastName",
      "email",
      "phone",
      "countryCode",
      "region",
      "location",
      "gender",
      "birthday",
      "bio",
      "homepage",
      "education",
      "title",
      "affiliation",
      "language",
    ]);
  }, [user, profileForm]);

  return (
    <>
      {accountItemsError && (
        <Alert
          type="warning"
          showIcon
          style={{ marginBottom: 16 }}
          message={tc("loadFailed", "Failed to load")}
          description={tc(
            "accountItemsLoadFailed",
            "Field visibility and editing rules are unavailable. Profile fields are read-only until the settings are reloaded.",
          )}
          action={
            onRetryAccountItems ? (
              <Button size="small" onClick={onRetryAccountItems}>
                {tc("retry", "Retry")}
              </Button>
            ) : undefined
          }
        />
      )}
      <Form
        form={profileForm}
        layout="vertical"
        scrollToFirstError
        onFinish={async (values) => {
          const profileValues = values as UpdateUserProfilePayload;
          const countryCode = normalizeIsoCountryCode(profileValues.countryCode);
          // Email/phone are read-only here: the strict self-profile DTO rejects
          // them, and verified changes go through the contact binding flow.
          const nextValues = buildSelfProfilePatch(profileValues) as UpdateUserProfilePayload;
          if (countryCode) {
            nextValues.countryCode = countryCode;
          } else if (
            legacyCountryCodeRef.current &&
            profileValues.countryCode === loadedCountryCodeRef.current
          ) {
            // Omit the untouched legacy value; sending "" would clear it.
            delete nextValues.countryCode;
          } else {
            nextValues.countryCode = "";
          }
          // Await the mutation so the submit button stays locked until the request
          // settles; the mutation's onError already surfaces the failure message.
          try {
            await updateProfileMutation.mutateAsync(nextValues);
          } catch (error) {
            // 裸 Form 没有 ResourceFormPage 的集中标红，这里自行落字段红字；
            // toast 仍由 mutation onError 发出。
            if (isHttpError(error)) {
              applyServerFieldErrors(profileForm, error, buildServerFieldResolver(profileForm), tc);
            }
          }
        }}
      >
        {/* 身份概览独立成卡（DES-014 §5.1 第 1 行）：头像、显示名、用户名、组织
            与状态徽标只在这里只读展示；可编辑的显示名在「基本资料」卡片内。 */}
        <FormSection title={t("user.identityOverviewSection")}>
          <Space align="center" size={16} data-help-field="identity-overview">
            <Avatar size={64} src={user?.avatarUrl || account?.account?.avatar || undefined}>
              {(user?.displayName || account?.account?.name || "?").slice(0, 1)}
            </Avatar>
            <Space orientation="vertical" size={2}>
              <strong>{user?.displayName ?? account?.account?.displayName ?? "N/A"}</strong>
              {isVisible("Username") && (
                <span>
                  {t("account.username")}: <span>{account?.account?.name ?? "N/A"}</span>
                </span>
              )}
              <span>
                {t("account.organization")}:{" "}
                <span>
                  {account?.organization?.displayName ?? account?.account?.owner ?? "N/A"}
                </span>
              </span>
              {user && (
                <Tag color={user.status === "active" ? "success" : "default"}>
                  {user.status === "active" ? t("user.statusActive") : t("user.statusDisabled")}
                </Tag>
              )}
            </Space>
          </Space>
        </FormSection>
        <FormSection title={t("user.basicSection")} description={t("user.basicSectionDesc")}>
          {/* 显示名、名、姓、性别、生日、语言同属基本资料（DES-014 §5.4），
              字段与必填校验由共享渲染器统一注册；账户中心只覆盖标签与提示文案。 */}
          <ProfileFormFields
            policy={policy}
            accountItems={itemsMap}
            birthdayControl="text"
            sections={["basic"]}
            labelOverrides={{ displayName: "account.displayName", location: "account.location" }}
            requiredMessages={{ displayName: "account.displayNameRequired" }}
          />
        </FormSection>
        <FormSection title={t("user.contactSection")}>
          {isVisible("Email") && (
            <Form.Item label={t("account.email")} name="email" rules={withPattern([], "Email")}>
              <Input type="email" readOnly disabled={isDisabled("Email")} />
            </Form.Item>
          )}
          {isVisible("Phone") && (
            <Form.Item label={t("account.phone")} name="phone">
              {/* prefix 常驻渲染：账号数据到达后动态增删前后缀会触发 antd 的 DOM 重排警告 */}
              <Input prefix={<span>{dialCode}</span>} readOnly disabled={isDisabled("Phone")} />
            </Form.Item>
          )}
        </FormSection>
        <FormSection title={t("user.extendedSection")} description={t("user.profileSectionDesc")}>
          {/* 扩展资料由共享渲染器承担：字段顺序、控件与校验与用户详情同源
              （DES-014 §6.1）。账户中心的标签沿用既有 account.* 键。 */}
          <ProfileFormFields
            policy={policy}
            accountItems={itemsMap}
            birthdayControl="text"
            labelOverrides={{ displayName: "account.displayName", location: "account.location" }}
          />
        </FormSection>
        <Form.Item>
          <Button
            type="primary"
            htmlType="submit"
            loading={updateProfileMutation.isPending}
            disabled={accountItemsError}
          >
            {t("account.saveChanges")}
          </Button>
        </Form.Item>
      </Form>
    </>
  );
}
