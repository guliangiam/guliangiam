import { renderHook, waitFor, act } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { Form } from "antd";
import type { ReactNode } from "react";
import { createTestWrapper } from "@/test-utils/render";
import { useLoginPageFormFlows } from "./useLoginPageFormFlows";
import type { LoginPageAuthContextState } from "./useLoginPageAuthContext";

// 只桩 HTTP 层：真实的 useCaptchaSendGate/useCaptchaChallenge 才证明「点击发送才出题、
// 确认后才投递」这条约束，而不是证明某个桩被调过。出题按调用计数：挂载即出题与点击后
// 出题在返回值上无法区分，只有请求次数能证明先后。
const captchaCalls = vi.hoisted(() => ({ generate: 0 }));

vi.mock("@/shared/lib/auth-captcha-shim", () => ({
  getCaptchaStatus: async () => ({ required: false, providerType: null, siteKey: null }),
  getCaptcha: async () => {
    captchaCalls.generate += 1;
    return { captchaId: "cap-1", captchaImage: "c3ludGhldGlj", type: "default" };
  },
  getCaptchaClientSecret: () => undefined,
}));

vi.mock("react-i18next", () => ({
  useTranslation: () => ({ t: (key: string) => key, i18n: { language: "en" } }),
}));

function authContext(overrides: Partial<LoginPageAuthContextState> = {}) {
  return {
    agreementDefaultValue: false,
    authApplicationQuery: { data: undefined },
    autoSigninDefaultValue: false,
    brandedApplicationQuery: { data: undefined },
    defaultCountryCode: "CN",
    enabledSigninMethodTabs: [],
    hasFaceIdProvider: false,
    loginDefaults: { application: "my-app", organization: "my-org", username: "" },
    resolvedApplication: null,
    signinMethodTabs: [],
    watchedApplication: "my-app",
    watchedOrganization: "my-org",
    watchedUsername: "alice@example.com",
    ...overrides,
  } as unknown as LoginPageAuthContextState;
}

function renderFlows(loginMethod: string) {
  const TestProvider = createTestWrapper();
  const Wrapper = ({ children }: { children: ReactNode }) => (
    <TestProvider>{children}</TestProvider>
  );
  return renderHook(
    () => {
      const [form] = Form.useForm();
      return {
        form,
        flows: useLoginPageFormFlows({
          // eslint-disable-next-line @typescript-eslint/no-explicit-any
          form: form as any,
          loginMethod: loginMethod as never,
          setLoginMethod: () => undefined,
          authContext: authContext(),
        }),
      };
    },
    { wrapper: Wrapper },
  );
}

describe("useLoginPageFormFlows 发码人机校验", () => {
  beforeEach(() => {
    captchaCalls.generate = 0;
  });

  it("forces a human challenge for verification-code login even with nothing configured", async () => {
    const { result } = renderFlows("verificationCodeEmail");

    await waitFor(() => expect(result.current.flows.codeSendGate.required).toBe(true));
    // 弹框门：挂载时只查状态，不消耗出题配额。
    expect(captchaCalls.generate).toBe(0);
    expect(result.current.flows.codeSendGate.open).toBe(false);
  });

  // 用户要求：图形码以弹框形式在点击「发送验证码」时出现，答完确认才把发码请求提交
  // 给服务商；在此之前一次投递都不能发生。
  it("mints the code challenge on click and delivers only after it is confirmed", async () => {
    const { result } = renderFlows("verificationCodeEmail");
    await waitFor(() => expect(result.current.flows.codeSendGate.required).toBe(true));

    const send = vi.fn<() => Promise<void>>().mockResolvedValue(undefined);
    await act(async () => {
      await result.current.flows.codeSendGate.requestSend(send);
    });

    expect(result.current.flows.codeSendGate.open).toBe(true);
    await waitFor(() => expect(captchaCalls.generate).toBe(1));
    expect(send).not.toHaveBeenCalled();

    act(() => result.current.flows.codeSendGate.setToken("answer-1"));
    await act(async () => {
      await result.current.flows.codeSendGate.confirm();
    });

    expect(send).toHaveBeenCalledWith({ captchaId: "cap-1", token: "answer-1" });
    // 60 秒最小发送间隔：投递成功后进入冷却，按钮在窗口内不可点。
    expect(result.current.flows.codeSendGate.canSend).toBe(false);
  });

  it("keeps password-login captcha organisation-opt-in (no over-reach)", async () => {
    const { result } = renderFlows("password");

    expect(result.current.flows.codeSendGate.required).toBe(false);
    expect(result.current.flows.captchaRequired).toBe(false);
    expect(captchaCalls.generate).toBe(0);
  });
});
