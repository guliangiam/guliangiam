import { useCallback } from "react";
import type { FormInstance } from "antd";
import { useCaptchaFlow } from "@/shared/hooks/useCaptchaFlow";
import { useCaptchaSendGate } from "@/shared/hooks/useCaptchaSendGate";
import { useLoginFormDefaults } from "@/shared/hooks/useLoginFormDefaults";
import { isVerificationCodeMethod, type LoginMethodKey } from "@/shared/lib/auth-signin-items";
import type { LoginPageAuthContextState } from "./useLoginPageAuthContext";

type LoginFormFlowValues = {
  organization: string;
  application: string;
  countryCode?: string;
  username: string;
  password?: string;
  code?: string;
  captchaToken?: string;
  agreement?: boolean;
  autoSignin?: boolean;
};

type UseLoginPageFormFlowsValues = {
  form: FormInstance<LoginFormFlowValues>;
  loginMethod: LoginMethodKey;
  setLoginMethod: (value: LoginMethodKey) => void;
  authContext: LoginPageAuthContextState;
};

export function useLoginPageFormFlows(values: UseLoginPageFormFlowsValues) {
  const { authContext, form, loginMethod, setLoginMethod } = values;
  const {
    agreementDefaultValue,
    authApplicationQuery,
    autoSigninDefaultValue,
    brandedApplicationQuery,
    defaultCountryCode,
    enabledSigninMethodTabs,
    hasFaceIdProvider,
    loginDefaults,
    resolvedApplication,
    signinMethodTabs,
    watchedApplication,
    watchedOrganization,
    watchedUsername,
  } = authContext;

  const resetCaptchaToken = useCallback(() => {
    form.setFieldValue("captchaToken", "");
  }, [form]);

  const { captchaState, captchaRequired, captchaReloadSeed, reloadCaptcha } = useCaptchaFlow({
    application: resolvedApplication,
    loginMethod,
    watchedOrganization,
    watchedUsername,
    watchedApplication,
    resetCaptchaToken,
  });

  // 验证码登录方式必然发码，而后端 EnforceCaptchaForCodeDelivery 对发码是强制门：
  // 这条挑战独立于「应用 Captcha 登录项 + 组织供应商」的密码登录门，两者互不影响
  // （密码登录的人机校验仍是组织可选的，不能被发码门顺带收紧）。发码挑战走弹框门：
  // 点击「发送验证码」才出题，确认后才把投递提交给服务商。
  const codeDelivery = isVerificationCodeMethod(loginMethod);
  const codeSendGate = useCaptchaSendGate(watchedOrganization, {
    enabled: codeDelivery,
    force: true,
  });

  // 扫码登录的状态由 useLoginPageAuthActions 持有（它才拿得到登录成功后的后处理），
  // 这里只负责表单默认值与验证码。
  //
  // 组织/应用字段以解析出的应用为准：`/login/{应用slug}` 形态下路径段是应用 slug，
  // 组织段要靠入口解析回传值回填，否则提交会打到路径段那个并不存在的组织上。
  const entryApplication = brandedApplicationQuery.data;
  useLoginFormDefaults({
    form,
    loginMethod,
    setLoginMethod,
    resolvedApplication,
    hasFaceIdProvider,
    signinMethodTabs,
    enabledSigninMethodTabs,
    agreementDefaultValue,
    autoSigninDefaultValue,
    defaultCountryCode,
    loginDefaults,
    authApplicationName: authApplicationQuery.data?.name ?? entryApplication?.name,
    authApplicationOrganization:
      authApplicationQuery.data?.organization ?? entryApplication?.organization,
  });

  return {
    captchaState,
    captchaRequired,
    captchaReloadSeed,
    reloadCaptcha,
    // 发码门专用：验证码登录方式的图形码弹框（服务端强制，未配置供应商也出题）。
    codeSendGate,
  };
}

export type LoginPageFormFlowsState = ReturnType<typeof useLoginPageFormFlows>;
