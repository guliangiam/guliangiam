import {
  App,
  Button,
  Col,
  Form,
  Input,
  InputNumber,
  Row,
  Select,
  Space,
  Switch,
  Tag,
  Typography,
} from "antd";
import type { FormInstance } from "antd";
import { useTranslation } from "react-i18next";
import { CopyOutlined, LinkOutlined } from "@ant-design/icons";
import { copyText } from "@/shared/lib/clipboard";
import { FormSection } from "@/shared/ui/FormSection";
import type { ApplicationConfigFormValues } from "./types";
import { checkAccessUrl } from "../access-url-check";
import type {
  AccessUrlCheckContext,
  AccessUrlIssue as AccessUrlIssueValue,
} from "../access-url-check";
import {
  defaultSigninUrl,
  defaultSignupUrl,
  effectiveAccessUrl,
  isCustomAccessUrl,
} from "../application-urls";

// Keep in sync with internal/app/applications/field_names.go. The database
// columns are LONGTEXT/TEXT; the ceiling is an API and request-size bound.
export const MAX_APPLICATION_LEGAL_TEXT_LENGTH = 100_000;

type BasicTabProps = {
  form: FormInstance<ApplicationConfigFormValues>;
  isNew: boolean;
  existingApplicationSlugs: Set<string>;
  isSlugValidationLoading: boolean;
  appName?: string;
  /** 当前应用所属组织的 slug，用于拼默认登录/注册地址。 */
  organizationSlug?: string;
};

function AccessUrlRow({
  label,
  hint,
  value,
  custom,
  disabled,
  onCopy,
}: {
  label: string;
  hint: string;
  value: string;
  custom: boolean;
  disabled: boolean;
  onCopy: (value: string) => void;
}) {
  const { t: tr } = useTranslation("resource");
  return (
    <Space orientation="vertical" size={4} style={{ width: "100%" }}>
      <Space size={8} wrap>
        <Typography.Text strong>{label}</Typography.Text>
        <Tag color={custom ? "gold" : "blue"}>
          {custom ? tr("application.accessUrl.custom") : tr("application.accessUrl.default")}
        </Tag>
      </Space>
      <Space.Compact style={{ width: "100%" }}>
        <Input readOnly value={value} prefix={<LinkOutlined />} />
        <Button icon={<CopyOutlined />} onClick={() => onCopy(value)} disabled={disabled || !value}>
          {tr("application.accessUrl.copy")}
        </Button>
      </Space.Compact>
      <Typography.Text type="secondary">{hint}</Typography.Text>
    </Space>
  );
}

function AccessUrlIssue({
  issue,
  context,
}: {
  issue: AccessUrlIssueValue | null;
  context: AccessUrlCheckContext;
}) {
  const { t: tr } = useTranslation("resource");
  if (!issue) {
    return null;
  }

  const text =
    issue.code === "orgMismatch"
      ? tr("application.accessUrl.issueOrgMismatch", {
          actualOrganization: issue.actualOrganization,
          expectedOrganization: context.organizationSlug,
        })
      : issue.code === "missingApplication"
        ? tr("application.accessUrl.issueMissingApplication", {
            application: context.applicationSlug,
          })
        : issue.code === "applicationMismatch"
          ? tr("application.accessUrl.issueApplicationMismatch", {
              actualApplication: issue.actualApplication,
              expectedApplication: context.applicationSlug,
            })
          : tr("application.accessUrl.issueInvalidOrUnknownPath");

  return <Typography.Text type="warning">{text}</Typography.Text>;
}

function AccessUrlUseDefault({
  issue,
  onUseDefault,
}: {
  issue: AccessUrlIssueValue | null;
  onUseDefault: () => void;
}) {
  const { t: tr } = useTranslation("resource");
  if (!issue) {
    return null;
  }

  return (
    <Button size="small" type="link" style={{ paddingInline: 0 }} onClick={onUseDefault}>
      {tr("application.accessUrl.useDefault")}
    </Button>
  );
}

/**
 * 访问入口分区内的一个消费点分组：标题说明这些地址被谁读取，
 * 字段本身沿用既有 `application.*` 标签键。
 */
function AccessUrlGroup({
  title,
  description,
  children,
}: {
  title: string;
  description: string;
  children: React.ReactNode;
}) {
  return (
    <div style={{ marginTop: 20 }}>
      <Typography.Text strong>{title}</Typography.Text>
      <Typography.Paragraph
        type="secondary"
        style={{ fontSize: 12, marginTop: 2, marginBottom: 10 }}
      >
        {description}
      </Typography.Paragraph>
      <Row gutter={16}>{children}</Row>
    </div>
  );
}

export function BasicTab({
  form,
  isNew,
  existingApplicationSlugs,
  isSlugValidationLoading,
  appName,
  organizationSlug,
}: BasicTabProps) {
  const { t: tr } = useTranslation("resource");
  const { message } = App.useApp();
  const watchedSlug = Form.useWatch("slug", form) ?? "";
  const watchedSigninUrl = Form.useWatch("signinUrl", form) ?? "";
  const watchedSignupUrl = Form.useWatch("signupUrl", form) ?? "";

  const origin = typeof window === "undefined" ? "" : window.location.origin;
  const context = {
    origin,
    organizationSlug: (organizationSlug ?? "").trim(),
    // 表单里的 slug 实时优先（编辑后复制到的地址应立即反映新值）。
    applicationSlug: (watchedSlug || appName || "").trim(),
  };
  const signinUrl = effectiveAccessUrl(watchedSigninUrl, defaultSigninUrl(context));
  const signupUrl = effectiveAccessUrl(watchedSignupUrl, defaultSignupUrl(context));
  const canCopy = !isNew && context.organizationSlug !== "" && context.applicationSlug !== "";
  const signinIssue = checkAccessUrl(watchedSigninUrl, "signin", context);
  const signupIssue = checkAccessUrl(watchedSignupUrl, "signup", context);

  const handleCopy = async (value: string) => {
    if (await copyText(value)) {
      message.success(tr("application.copied"));
    } else {
      message.error(tr("application.copyFailed"));
    }
  };

  return (
    <>
      <FormSection title={tr("application.generalSection", "General")}>
        <Row gutter={16}>
          <Col xs={24} sm={12} md={12}>
            <Form.Item
              label={tr("application.slug")}
              name="slug"
              tooltip={tr(
                "application.slugTooltip",
                "Unique application identifier used in callback URLs and OIDC discovery.",
              )}
              rules={[
                {
                  required: true,
                  whitespace: true,
                  message: tr("application.validation.slugRequired"),
                },
                {
                  validator: async (_, value: string | undefined) => {
                    const slug = value?.trim() ?? "";
                    if (slug === "") {
                      return;
                    }
                    if (!/^[a-z0-9]+(?:-[a-z0-9]+)*$/.test(slug)) {
                      throw new Error(tr("application.validation.slugInvalid"));
                    }
                    if (existingApplicationSlugs.has(slug.toLowerCase())) {
                      throw new Error(tr("application.validation.slugDuplicate"));
                    }
                  },
                },
              ]}
              extra={
                isSlugValidationLoading
                  ? tr("application.slugValidationLoading")
                  : isNew
                    ? tr("application.slugExtraNew")
                    : tr("application.slugExtraEdit")
              }
            >
              <Input
                autoComplete="off"
                spellCheck={false}
                placeholder={tr("application.placeholder.slug")}
              />
            </Form.Item>
          </Col>
          <Col xs={24} sm={12} md={12}>
            <Form.Item
              label={tr("application.displayName")}
              name="displayName"
              tooltip={tr(
                "application.displayNameTooltip",
                "Application name shown on the consent screen.",
              )}
              rules={[
                {
                  required: true,
                  whitespace: true,
                  message: tr("application.validation.displayNameRequired"),
                },
              ]}
            >
              <Input autoComplete="off" placeholder={tr("application.placeholder.displayName")} />
            </Form.Item>
          </Col>
        </Row>
        <Row gutter={16}>
          <Col xs={24} sm={12} md={8}>
            <Form.Item label={tr("application.category")} name="category">
              <Select
                allowClear
                placeholder={tr("application.placeholder.category")}
                options={[
                  {
                    label: tr("application.categoryOption.identity", "identity"),
                    value: "identity",
                  },
                  { label: tr("application.categoryOption.web", "web"), value: "web" },
                  { label: tr("application.categoryOption.spa", "spa"), value: "spa" },
                  { label: tr("application.categoryOption.native", "native"), value: "native" },
                  { label: tr("application.categoryOption.machine", "machine"), value: "machine" },
                  { label: tr("application.categoryOption.service", "service"), value: "service" },
                  { label: tr("application.categoryOption.agent", "agent"), value: "agent" },
                ]}
              />
            </Form.Item>
          </Col>
          <Col xs={24} sm={12} md={8}>
            <Form.Item label={tr("application.appType")} name="appType">
              <Select
                allowClear
                placeholder={tr("application.placeholder.appType")}
                options={[
                  { label: tr("application.appTypeOption.Web", "Web"), value: "web" },
                  { label: tr("application.appTypeOption.Native", "Native"), value: "native" },
                  { label: tr("application.appTypeOption.SPA", "SPA"), value: "spa" },
                  { label: tr("application.appTypeOption.Machine", "Machine"), value: "machine" },
                  { label: tr("application.appTypeOption.SAML", "SAML"), value: "saml" },
                  { label: tr("application.appTypeOption.CAS", "CAS"), value: "cas" },
                ]}
              />
            </Form.Item>
          </Col>
          <Col xs={24} sm={12} md={8}>
            <Form.Item
              label={tr("application.status")}
              name="status"
              rules={[
                {
                  required: true,
                  whitespace: true,
                  message: tr("application.validation.statusRequired"),
                },
              ]}
            >
              <Select
                placeholder={tr("application.placeholder.status")}
                options={[
                  { label: tr("application.statusOption.active", "Active"), value: "active" },
                  { label: tr("application.statusOption.inactive", "Inactive"), value: "inactive" },
                  {
                    label: tr("application.statusOption.suspended", "Suspended"),
                    value: "suspended",
                  },
                ]}
              />
            </Form.Item>
          </Col>
        </Row>
        <Row gutter={16}>
          <Col xs={24} sm={12} md={12}>
            <Form.Item label={tr("application.domain")} name="domain">
              <Input
                autoComplete="off"
                placeholder={tr("application.placeholder.domain")}
                spellCheck={false}
              />
            </Form.Item>
          </Col>
          <Col xs={24} sm={12} md={12}>
            <Form.Item
              label={tr("application.homepageUrl")}
              name="homepageUrl"
              rules={[
                {
                  validator: (_, value: string | undefined) => {
                    if (!value || value.trim() === "") return Promise.resolve();
                    try {
                      const parsed = new URL(value);
                      if (!parsed.protocol || !parsed.host)
                        return Promise.reject(new Error(tr("application.validation.urlInvalid")));
                      return Promise.resolve();
                    } catch {
                      return Promise.reject(new Error(tr("application.validation.urlInvalid")));
                    }
                  },
                },
              ]}
            >
              <Input
                type="url"
                inputMode="url"
                autoComplete="url"
                placeholder={tr("application.placeholder.homepageUrl")}
              />
            </Form.Item>
          </Col>
        </Row>
        <Form.Item label={tr("application.description")} name="description">
          <Input.TextArea
            autoComplete="off"
            rows={2}
            placeholder={tr("application.placeholder.description")}
          />
        </Form.Item>
        <Row gutter={16}>
          <Col xs={24} sm={12} md={12}>
            <Form.Item label={tr("application.order")} name="menuOrder">
              <InputNumber style={{ width: "100%" }} min={0} />
            </Form.Item>
          </Col>
          <Col xs={24} sm={12} md={12}>
            <Form.Item label={tr("application.menuMode")} name="menuMode">
              <Select
                allowClear
                placeholder={tr("application.placeholder.menuMode")}
                options={[
                  { label: tr("application.menuModeOption.side", "Side"), value: "side" },
                  { label: tr("application.menuModeOption.top", "Top"), value: "top" },
                  { label: tr("application.menuModeOption.mixed", "Mixed"), value: "mixed" },
                ]}
              />
            </Form.Item>
          </Col>
        </Row>
        <Row gutter={16}>
          <Col xs={24} sm={12} md={6}>
            <Form.Item label={tr("application.isShared")} name="isShared" valuePropName="checked">
              <Switch />
            </Form.Item>
          </Col>
          <Col xs={24} sm={12} md={6}>
            <Form.Item label={tr("application.isPortal")} name="isPortal" valuePropName="checked">
              <Switch />
            </Form.Item>
          </Col>
          <Col xs={24} sm={12} md={6}>
            <Form.Item label={tr("application.isVisible")} name="isVisible" valuePropName="checked">
              <Switch />
            </Form.Item>
          </Col>
        </Row>
        <Form.Item label={tr("application.tags")} name="tags">
          <Select
            mode="tags"
            tokenSeparators={[","]}
            placeholder={tr("application.placeholder.tags")}
          />
        </Form.Item>
      </FormSection>

      <FormSection
        title={tr("application.accessUrl.sectionTitle")}
        description={tr("application.accessUrl.sectionDesc")}
      >
        <Row gutter={[16, 16]}>
          <Col xs={24} md={12}>
            <AccessUrlRow
              label={tr("application.accessUrl.signinLabel")}
              hint={tr("application.accessUrl.signinHint")}
              value={signinUrl}
              custom={isCustomAccessUrl(watchedSigninUrl)}
              disabled={!canCopy}
              onCopy={handleCopy}
            />
          </Col>
          <Col xs={24} md={12}>
            <AccessUrlRow
              label={tr("application.accessUrl.signupLabel")}
              hint={tr("application.accessUrl.signupHint")}
              value={signupUrl}
              custom={isCustomAccessUrl(watchedSignupUrl)}
              disabled={!canCopy}
              onCopy={handleCopy}
            />
          </Col>
        </Row>
        <Row gutter={16} style={{ marginTop: 16 }}>
          <Col xs={24} md={12}>
            <Form.Item
              label={tr("application.accessUrl.customSigninLabel")}
              name="signinUrl"
              validateStatus={signinIssue ? "warning" : undefined}
              extra={
                <>
                  <div>{tr("application.accessUrl.customHint")}</div>
                  <div>{tr("application.accessUrl.recordOnlyHint")}</div>
                  <AccessUrlIssue issue={signinIssue} context={context} />
                </>
              }
            >
              <Input
                autoComplete="off"
                spellCheck={false}
                placeholder={tr("application.accessUrl.customSigninPlaceholder")}
              />
            </Form.Item>
            <AccessUrlUseDefault
              issue={signinIssue}
              onUseDefault={() => form.setFieldValue("signinUrl", "")}
            />
          </Col>
          <Col xs={24} md={12}>
            <Form.Item
              label={tr("application.accessUrl.customSignupLabel")}
              name="signupUrl"
              validateStatus={signupIssue ? "warning" : undefined}
              extra={
                <>
                  <div>{tr("application.accessUrl.customHint")}</div>
                  <AccessUrlIssue issue={signupIssue} context={context} />
                </>
              }
            >
              <Input
                autoComplete="off"
                spellCheck={false}
                placeholder={tr("application.accessUrl.customSignupPlaceholder")}
              />
            </Form.Item>
            <AccessUrlUseDefault
              issue={signupIssue}
              onUseDefault={() => form.setFieldValue("signupUrl", "")}
            />
          </Col>
        </Row>
        <AccessUrlGroup
          title={tr("application.accessUrl.groupLoginLinks")}
          description={tr("application.accessUrl.groupLoginLinksDesc")}
        >
          <Col xs={24} md={12}>
            <Form.Item label={tr("application.forgetUrl")} name="forgetUrl">
              <Input
                type="url"
                inputMode="url"
                autoComplete="url"
                placeholder={tr("application.placeholder.forgetUrl")}
              />
            </Form.Item>
          </Col>
        </AccessUrlGroup>

        <AccessUrlGroup
          title={tr("application.accessUrl.groupPromptLinks")}
          description={tr("application.accessUrl.groupPromptLinksDesc")}
        >
          <Col xs={24} md={12}>
            <Form.Item
              label={tr("application.affiliationUrl")}
              name="affiliationUrl"
              extra={tr("application.accessUrl.affiliationUrlHint")}
            >
              <Input
                type="url"
                inputMode="url"
                autoComplete="url"
                placeholder={tr("application.placeholder.affiliationUrl")}
              />
            </Form.Item>
          </Col>
          <Col xs={24} md={12}>
            <Form.Item
              label={tr("application.promptUrl")}
              name="promptUrl"
              extra={tr("application.accessUrl.runtimeNoopHint")}
            >
              <Input
                type="url"
                inputMode="url"
                autoComplete="url"
                placeholder={tr("application.placeholder.promptUrl")}
              />
            </Form.Item>
          </Col>
        </AccessUrlGroup>

        <AccessUrlGroup
          title={tr("application.accessUrl.groupPolicy")}
          description={tr("application.accessUrl.groupPolicyDesc")}
        >
          <Col xs={24} md={12}>
            <Form.Item label={tr("application.termsOfUse")} name="termsOfUse">
              <Input.TextArea
                rows={4}
                maxLength={MAX_APPLICATION_LEGAL_TEXT_LENGTH}
                showCount
                placeholder="<p>...</p>"
              />
            </Form.Item>
          </Col>
          <Col xs={24} md={12}>
            <Form.Item label={tr("application.privacyPolicy")} name="privacyPolicy">
              <Input.TextArea
                rows={4}
                maxLength={MAX_APPLICATION_LEGAL_TEXT_LENGTH}
                showCount
                placeholder="<p>...</p>"
              />
            </Form.Item>
          </Col>
        </AccessUrlGroup>

        <AccessUrlGroup
          title={tr("application.accessUrl.groupLogout")}
          description={tr("application.accessUrl.groupLogoutDesc")}
        >
          <Col xs={24} md={12}>
            <Form.Item label={tr("application.logoutUrl")} name="logoutUrl">
              <Input
                type="url"
                inputMode="url"
                autoComplete="url"
                placeholder="https://example.com/logout"
              />
            </Form.Item>
          </Col>
          <Col xs={24} md={12}>
            <Form.Item
              label={tr("application.logoutRedirectUrl")}
              name="logoutRedirectUrl"
              extra={tr("application.accessUrl.runtimeNoopHint")}
            >
              <Input
                type="url"
                inputMode="url"
                autoComplete="url"
                placeholder="https://example.com"
              />
            </Form.Item>
          </Col>
          <Col xs={24} md={12}>
            <Form.Item label={tr("application.frontchannelLogoutUri")} name="frontchannelLogoutUri">
              <Input
                type="url"
                inputMode="url"
                autoComplete="url"
                placeholder="https://example.com/frontchannel-logout"
              />
            </Form.Item>
          </Col>
          <Col xs={24} md={12}>
            <Form.Item
              label={tr("application.frontchannelLogoutSessionRequired")}
              name="frontchannelLogoutSessionRequired"
              valuePropName="checked"
            >
              <Switch />
            </Form.Item>
          </Col>
          <Col xs={24} md={12}>
            <Form.Item label={tr("application.backchannelLogoutUri")} name="backchannelLogoutUri">
              <Input
                type="url"
                inputMode="url"
                autoComplete="url"
                placeholder="https://example.com/backchannel-logout"
              />
            </Form.Item>
          </Col>
        </AccessUrlGroup>

        {!isNew ? (
          <Typography.Text type="secondary">
            {tr("application.accessUrl.savedHint")}
          </Typography.Text>
        ) : null}
      </FormSection>
    </>
  );
}
