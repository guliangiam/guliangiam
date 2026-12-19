import { Card, Form, Input, Segmented, Select, Space } from "antd";
import { Fragment, lazy, useCallback, useMemo, useState } from "react";
import { useTranslation } from "react-i18next";
import type { ApplicationItem } from "@/shared/types/domain";
import { buildProviderSigninOptions } from "@/shared/lib/auth-provider-signin";
import { getFaceIdProvider, getVisibleSigninProviders } from "@/shared/lib/auth-signin-providers";
import { useBrowserCapabilities } from "@/shared/hooks/useBrowserCapabilities";
import { useCaptchaFlow } from "@/shared/hooks/useCaptchaFlow";
import type { QrSigninState } from "@/shared/hooks/useQrSigninFlow";
import {
  getForgetPasswordUrl,
  getFormPositionStyles,
  getIsSplitLayout,
  getOuterBackground,
  getSigninMethodTabs,
  getUsernamePlaceholder,
  isCustomSigninItem,
  getSignupUrl,
  isSigninItemShown,
  type LoginMethodKey,
  type SigninCapabilities,
  type SigninItemConfig,
} from "@/shared/lib/auth-signin-items";
import { sanitizeHtml } from "@/shared/lib/dom-purify";
import { resolveSigninState } from "@/shared/lib/signin-state";
import { renderSigninItemCss } from "@/shared/ui/SigninItemStyle";
import { LoginShellLayout } from "@/pages/auth/LoginShellLayout";
import { LoginHeaderSection } from "@/pages/auth/LoginHeaderSection";
import { FormHeading, LoginMethodSupportAlert } from "@/pages/auth/LoginAuxiliaryLayout";
import {
  AgreementSigninItem,
  ForgotPasswordSigninItem,
  LoginButtonSigninItem,
  PasswordSigninItem,
  SelectOrganizationSigninItem,
  SigninMethodsItem,
  SignupLinkSigninItem,
  VerificationCodeSigninItem,
} from "@/pages/auth/LoginAuxiliarySigninItems";
import {
  CaptchaSigninItem,
  ProvidersSigninItem,
  UsernameSigninItem,
} from "@/pages/auth/LoginSigninItems";
import type { SigninItem } from "@/shared/api/iam/application";

export type PreviewBreakpoint = "desktop" | "mobile";

type LoginPreviewPanelProps = {
  formBackgroundUrl?: string;
  formOffset?: string | number;
  formCss?: string;
  formSideHtml?: string;
  headerHtml?: string;
  footerHtml?: string;
  customCss?: string;
  formBackgroundUrlMobile?: string;
  formCssMobile?: string;
  signinHtml?: string;
  applicationName?: string;
  applicationDescription?: string;
  logoUrl?: string;
  signinItems?: SigninItem[];
  /** 应用登录方式（`app_signin_config.signin_methods`）：预览与真实页同一四态判定。 */
  signinMethods?: string[];
  /** 已保存应用的真实第三方登录绑定（与真实登录页同源字段，非预览桩数据）。 */
  providers?: ApplicationItem["providers"];
  /** 组织自身的语言列表（真实页取 application.organizationObj.languages）。 */
  organizationLanguages?: string[];
  /** 已保存应用的 id/organizationId：扫码登录 tab 的可达性判定依赖它。 */
  applicationId?: string;
  organizationId?: string;
  /** 已保存应用的 clientId：第三方登录提示支持性与真实页同一判定。 */
  clientId?: string;
  /** 应用配置的注册/找回密码入口与注册开关（真实页同一来源字段）。 */
  signupUrl?: string;
  forgetUrl?: string;
  enableSignUp?: boolean;

  /** 嵌入模式：由外层固定断点（不显示 Segmented/语言切换），用于 Grid 两帧并排。 */
  compactBreakpoint?: PreviewBreakpoint;
  /** 紧凑渲染：不包 Card，直接返回帧内容（外层帧容器提供 border/shadow/overflow）。 */
  compact?: boolean;
};

/**
 * 预览不创建扫码会话：配置页点“扫码登录”不应真的签发 code（登录握手副作用属于
 * 真实登录页），因此 tab 可达性与真实页一致，但卡片始终停在 idle 态。
 */
const IDLE_QR_STATE: QrSigninState = {
  status: "idle",
  code: null,
  expiresIn: null,
  error: null,
};

/** 与真实登录页同一个验证码 widget（LoginSigninContent.tsx 同款 lazy 引入，同一模块）。 */
const RealCaptchaWidget = lazy(async () => {
  const module = await import("@/pages/auth/CaptchaWidget");
  return { default: module.CaptchaWidget };
});

/**
 * 登录预览面板 —— 对标 casdoor ApplicationPreview：直接复用真实登录页的
 * item 渲染组件（LoginSigninForm 的同一批导出），而非重写 switch-case。
 *
 * 结构对齐真实链路：
 *   LoginShellLayout（真实壳）
 *     ├─ LoginHeaderSection（真实 Header：Logo / Languages / Back button）
 *     ├─ FormHeading（真实标题区）
 *     └─ Form
 *         ├─ hidden application / organization
 *         ├─ LoginMethodSupportAlert（真实组件）
 *         └─ signinItems.map → 真实 item 组件逐 name 分支
 *
 * tabs 由 getSigninMethodTabs(pseudoApp, capabilities) 派生：关闭 Password
 * 登录项 → password/ldap tab 即时 disabled；loginMethod 自动回退首个可用方式；
 * placeholder/rule/customCss 全部由真实组件消费，预览与真实页零漂移。
 *
 * OPEN-FE-12：能力探测、第三方登录项、验证码链路与语言列表全部走真实页的
 * 同一批派生函数（useBrowserCapabilities / getVisibleSigninProviders /
 * buildProviderSigninOptions / useCaptchaFlow），预览不再持有桩数据。
 */
export function LoginPreviewPanel({
  formBackgroundUrl,
  formOffset,
  formCss,
  formSideHtml,
  headerHtml,
  footerHtml,
  customCss,
  formBackgroundUrlMobile,
  formCssMobile,
  signinHtml,
  applicationName,
  applicationDescription,
  logoUrl,
  signinItems,
  signinMethods,
  providers,
  organizationLanguages,
  applicationId,
  organizationId,
  clientId,
  signupUrl,
  forgetUrl,
  enableSignUp,
  compactBreakpoint,
  compact,
}: LoginPreviewPanelProps) {
  const { t, i18n } = useTranslation("auth");
  const { t: ta } = useTranslation("resource");
  const [innerBreakpoint, setInnerBreakpoint] = useState<PreviewBreakpoint>("desktop");
  const [form] = Form.useForm();
  const [loginMethod, setLoginMethod] = useState<LoginMethodKey>("password");

  const breakpoint = compactBreakpoint ?? innerBreakpoint;
  const isMobile = breakpoint === "mobile";
  const isSplitLayout = getIsSplitLayout(formOffset);
  const activeBackgroundUrl = isMobile ? formBackgroundUrlMobile : formBackgroundUrl;
  const outerBackground = getOuterBackground(activeBackgroundUrl);

  const configItems = useMemo(
    () => (signinItems ?? []) as unknown as SigninItemConfig[],
    [signinItems],
  );

  // 伪应用对象：真实派生函数只消费 id/organizationId/providers/signinItems/name；
  // id/organizationId 缺失时 qrcode tab disabled（与真实页同一判定）。
  const pseudoApplication = useMemo(
    () =>
      ({
        id: applicationId,
        organizationId,
        clientId,
        signupUrl,
        forgetUrl,
        enableSignUp,
        name: applicationName ?? "app-built-in",
        displayName: applicationName ?? "app-built-in",
        organization: "built-in",
        providers: providers ?? [],
        signinItems: configItems,
        signinMethods: signinMethods ?? [],
      }) as unknown as ApplicationItem,
    [
      applicationId,
      applicationName,
      clientId,
      configItems,
      enableSignUp,
      forgetUrl,
      organizationId,
      providers,
      signinMethods,
      signupUrl,
    ],
  );

  const browserCaps = useBrowserCapabilities();
  const signinCapabilities: SigninCapabilities = useMemo(
    () => ({
      hasFaceIdProvider: Boolean(getFaceIdProvider(pseudoApplication)),
      supportsWebAuthn: browserCaps.supportsWebAuthn && browserCaps.isSecureContext,
      isSecureContext: browserCaps.isSecureContext,
      hasMediaDevices: browserCaps.hasMediaDevices,
      supportsPlatformAuth: browserCaps.supportsPlatformAuth,
    }),
    [browserCaps, pseudoApplication],
  );

  // 四态投影与真实页同一派生：SSO-only 下预览同步隐藏口令项与口令 Tab。
  const previewSigninState = useMemo(
    () => resolveSigninState(pseudoApplication),
    [pseudoApplication],
  );

  const signinMethodTabs = useMemo(
    () => getSigninMethodTabs(pseudoApplication, signinCapabilities, previewSigninState),
    [pseudoApplication, signinCapabilities, previewSigninState],
  );

  // 当前方式对应 tab 被禁用（如关闭 Password 登录项）时，自动回退首个可用方式 ——
  // 与真实页 getDefaultLoginMethod 同一语义。
  const effectiveLoginMethod: LoginMethodKey = useMemo(() => {
    const current = signinMethodTabs.find((tab) => tab.key === loginMethod);
    if (current && !current.disabled) {
      return loginMethod;
    }
    return signinMethodTabs.find((tab) => !tab.disabled)?.key ?? "password";
  }, [signinMethodTabs, loginMethod]);

  // 第三方登录项：与真实页同一可见性口径 + 同一 option 构造器。
  const visibleProviders = useMemo(
    () => getVisibleSigninProviders(pseudoApplication),
    [pseudoApplication],
  );
  const providerSigninOptions = useMemo(
    () =>
      buildProviderSigninOptions({
        providerItems: visibleProviders,
        pathname: "/login",
        currentHref: typeof window === "undefined" ? "/login" : window.location.href,
        origin: typeof window === "undefined" ? "" : window.location.origin,
        hash: typeof window === "undefined" ? "" : window.location.hash,
        search: "",
        oauthContext: null,
        applicationClientId: undefined,
        applicationName: pseudoApplication.name,
      }),
    [pseudoApplication.name, visibleProviders],
  );

  // 验证码：真实 useCaptchaFlow —— rule 判定、风险状态查询与题面获取全部与真实页
  // 同一实现（题面在 applicationId 存在时由该 hook 自行拉取）。
  const watchedOrganization = Form.useWatch("organization", form) || "built-in";
  const watchedApplication = Form.useWatch("application", form) || pseudoApplication.name;
  const watchedUsername = Form.useWatch("username", form) || "";
  const resetCaptchaToken = useCallback(
    () => form.setFieldValue("captchaToken", undefined),
    [form],
  );
  const captchaFlow = useCaptchaFlow({
    application: pseudoApplication,
    loginMethod: effectiveLoginMethod,
    watchedOrganization,
    watchedUsername,
    watchedApplication,
    resetCaptchaToken,
  });

  // Header 项（Logo/Languages/Back button）与 Form 项分离 —— 与真实 LoginPanelSection 一致。
  const headerNames = new Set(["Logo", "Languages", "Back button"]);
  const headerItems = configItems.filter((item) => headerNames.has(item.name ?? ""));
  const formItems = configItems.filter((item) => !headerNames.has(item.name ?? ""));
  const showSelectOrganization = formItems.some(
    (item) => item.name === "Select organization" && isSigninItemShown(item),
  );
  const availableLanguages = organizationLanguages ?? [];
  const providersItem = formItems.find((item) => item.name === "Providers") ?? null;
  const showProviders = isSigninItemShown(providersItem) && visibleProviders.length > 0;
  const hasInlineSigninForm = signinMethodTabs.some(
    (tab) =>
      (tab.key === "password" ||
        tab.key === "ldap" ||
        tab.key === "verificationCode" ||
        tab.key === "webauthn") &&
      !tab.disabled,
  );

  // 与真实 LoginSigninForm.renderOrderedSigninFormItem 同一 switch 结构，
  // 分支内直接调用真实 item 组件，stub 仅用于满足交互态 props。
  const renderFormItem = (item: SigninItemConfig, index: number) => {
    if (
      !isSigninItemShown(item, { passwordAllowed: previewSigninState.passwordAllowed }) &&
      item.name !== "Forgot password?"
    ) {
      return null;
    }

    const itemKey = `preview_${item.name ?? "item"}_${index}`;

    if (isCustomSigninItem(item)) {
      if (!item.customCss?.trim()) {
        return null;
      }
      return (
        <div
          key={itemKey}
          className="login-custom-signin-item"
          dangerouslySetInnerHTML={{ __html: sanitizeHtml(item.customCss) }}
        />
      );
    }

    switch (item.name) {
      case "Signin methods":
        return (
          <SigninMethodsItem
            item={item}
            itemKey={itemKey}
            loginMethod={effectiveLoginMethod}
            onChangeLoginMethod={setLoginMethod}
            renderSigninItemCss={renderSigninItemCss}
            signinMethodTabs={signinMethodTabs}
          />
        );
      case "Select organization":
        return (
          <SelectOrganizationSigninItem
            fallbackInputDisabled={false}
            isError={false}
            isLoading={false}
            item={item}
            itemKey={itemKey}
            onSelectOrganization={() => undefined}
            options={[{ label: "Built-in Organization", value: "built-in" }]}
            showSelectOrganization
            renderSigninItemCss={renderSigninItemCss}
          />
        );
      case "Username":
        return (
          <UsernameSigninItem
            availableCountryCodes={[]}
            form={form}
            item={item}
            itemKey={itemKey}
            loginMethod={effectiveLoginMethod}
            onReloadQrSignin={() => undefined}
            qrSigninState={IDLE_QR_STATE}
            renderSigninItemCss={renderSigninItemCss}
            submitting={false}
            usernamePlaceholder={getUsernamePlaceholder(effectiveLoginMethod)}
          />
        );
      case "Password":
        return (
          <PasswordSigninItem
            item={item}
            itemKey={itemKey}
            loginMethod={effectiveLoginMethod}
            renderSigninItemCss={renderSigninItemCss}
          />
        );
      case "Verification code":
        return (
          <VerificationCodeSigninItem
            item={item}
            itemKey={itemKey}
            loginMethod={effectiveLoginMethod}
            onSendCode={() => undefined}
            renderSigninItemCss={renderSigninItemCss}
            sendCodePending={false}
          />
        );
      case "Agreement":
        return (
          <AgreementSigninItem
            agreementRequired
            hasTermsOfUse
            item={item}
            itemKey={itemKey}
            loginMethod={effectiveLoginMethod}
            onOpenTerms={() => undefined}
            renderSigninItemCss={renderSigninItemCss}
          />
        );
      case "Captcha":
        return (
          <CaptchaSigninItem
            CaptchaWidget={RealCaptchaWidget}
            captchaReloadSeed={captchaFlow.captchaReloadSeed}
            captchaRequired={captchaFlow.captchaRequired}
            captchaState={captchaFlow.captchaState}
            form={form}
            item={item}
            itemKey={itemKey}
            loginMethod={effectiveLoginMethod}
            reloadCaptcha={captchaFlow.reloadCaptcha}
            renderSigninItemCss={renderSigninItemCss}
          />
        );
      case "Login button":
        return (
          <LoginButtonSigninItem
            currentLoginMethodSupported
            disabled={false}
            hasSupportedSigninMethod
            isOauthAuthorize={false}
            isSamlLogin={false}
            isSupportedOauthResponseType
            item={item}
            itemKey={itemKey}
            loading={false}
            loginMethod={effectiveLoginMethod}
            renderSigninItemCss={renderSigninItemCss}
          />
        );
      case "Forgot password?":
        return (
          <ForgotPasswordSigninItem
            forgetPasswordUrl={getForgetPasswordUrl(applicationName ?? "app-built-in", forgetUrl)}
            item={item}
            itemKey={itemKey}
            renderSigninItemCss={renderSigninItemCss}
          />
        );
      case "Signup link":
        return (
          <SignupLinkSigninItem
            enableSignUp={pseudoApplication.enableSignUp !== false}
            item={item}
            itemKey={itemKey}
            onStoreSigninUrl={() => undefined}
            renderSigninItemCss={renderSigninItemCss}
            search=""
            signupUrl={getSignupUrl(pseudoApplication, "/login")}
          />
        );
      case "Providers": {
        // 与真实 LoginSigninForm 同一 displayMode/showProviders 判定。
        const providerDisplayMode =
          item.rule === "small" || item.rule === "big"
            ? item.rule
            : hasInlineSigninForm
              ? "small"
              : "big";
        return (
          <ProvidersSigninItem
            displayMode={providerDisplayMode}
            hasProviderHintSupport={Boolean(pseudoApplication.clientId)}
            item={item}
            itemKey={itemKey}
            onProviderClick={() => undefined}
            providers={providerSigninOptions}
            renderSigninItemCss={renderSigninItemCss}
            showProviders={showProviders}
          />
        );
      }
      default:
        return null;
    }
  };

  const body = (
    <>
      <div
        style={{
          // 嵌入帧容器（定高 flex 列）时填满可用高度；独立 Card 模式保持固定视口。
          ...(compact ? { flex: "1 1 auto", minHeight: 0 } : { height: 560 }),
          width: isMobile ? "min(375px, 100%)" : "100%",
          margin: isMobile ? "0 auto" : undefined,
          overflow: "hidden",
        }}
      >
        <LoginShellLayout
          application={{
            name: applicationName,
            displayName: applicationName,
            description: applicationDescription,
            formCss,
            formCssMobile,
            formSideHtml,
            formBackgroundUrlMobile,
            headerHtml,
            footerHtml,
            customCss,
          }}
          customSigninHtml={signinHtml ?? ""}
          outerBackground={outerBackground}
          formPositionStyles={getFormPositionStyles(formOffset)}
          isSplitLayout={isSplitLayout}
          contentMinHeight={compact ? "100%" : 560}
          previewBreakpoint={breakpoint}
        >
          {/* 外层间距结构对齐真实 LoginPanelSection（Space size=20 + header/heading 分组） */}
          <Space orientation="vertical" size={20} style={{ width: "100%" }}>
            <div>
              <LoginHeaderSection
                availableLanguages={availableLanguages}
                headerSigninItems={headerItems}
                logoAlt={applicationName ?? "Application"}
                logoUrl={logoUrl}
                onBack={() => undefined}
                onChangeLanguage={(nextLanguage) => {
                  void i18n.changeLanguage(nextLanguage);
                }}
                preferredLanguage={i18n.language}
                renderSigninItemCss={renderSigninItemCss}
                resolvedApplicationName={applicationName ?? "app-built-in"}
                resolvedApplicationOrganization="built-in"
              />

              <FormHeading
                description={applicationDescription || t("defaultFormDescription")}
                title={applicationName || "app-built-in"}
                visible
              />
            </div>

            {/* 预览嵌在详情页外层 Form 内：component="div" 保留表单 store 又不产生嵌套 <form> */}
            <Form form={form} component="div" layout="vertical" onFinish={() => undefined}>
              <Form.Item hidden name="application" initialValue={applicationName ?? "app-built-in"}>
                <Input disabled />
              </Form.Item>
              {!showSelectOrganization ? (
                <Form.Item hidden name="organization" initialValue="built-in">
                  <Input disabled />
                </Form.Item>
              ) : null}

              <LoginMethodSupportAlert
                currentLoginMethodSupported
                signinMethodTabsCount={signinMethodTabs.length}
              />

              {formItems.map((item, index) => (
                <Fragment key={`preview_${item.name ?? "item"}_${index}`}>
                  {renderFormItem(item, index)}
                </Fragment>
              ))}
            </Form>
          </Space>
        </LoginShellLayout>
      </div>
    </>
  );

  if (compact) return body;

  return (
    <Card
      title={ta("application.preview")}
      size="small"
      style={{ position: "sticky", top: 16 }}
      styles={{ body: { padding: 0, overflow: "hidden" } }}
      extra={
        <Space size={8}>
          <Segmented
            size="small"
            value={innerBreakpoint}
            onChange={(value) => setInnerBreakpoint(value as PreviewBreakpoint)}
            options={[
              { label: ta("application.previewDesktop"), value: "desktop" },
              { label: ta("application.previewMobile"), value: "mobile" },
            ]}
          />
          <Select
            size="small"
            style={{ width: 110 }}
            aria-label={ta("application.previewLanguage")}
            value={i18n.language}
            onChange={(value) => void i18n.changeLanguage(value as string)}
            options={[
              { label: "中文", value: "zh-CN" },
              { label: "English", value: "en" },
            ]}
          />
        </Space>
      }
    >
      {body}
    </Card>
  );
}
