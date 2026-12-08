import { act, renderHook, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import type { ReactNode } from "react";
import { createTestWrapper } from "@/test-utils/render";
import { useCaptchaChallenge } from "./useCaptchaChallenge";

const mocks = vi.hoisted(() => ({
  getCaptchaStatus: vi.fn<(...args: unknown[]) => unknown>(),
  getCaptcha: vi.fn<(...args: unknown[]) => unknown>(),
}));

vi.mock("@/shared/lib/auth-captcha-shim", () => ({
  getCaptchaStatus: mocks.getCaptchaStatus,
  getCaptcha: mocks.getCaptcha,
}));

function makeWrapper() {
  const TestProvider = createTestWrapper();
  return function Wrapper({ children }: { children: ReactNode }) {
    return <TestProvider>{children}</TestProvider>;
  };
}

describe("useCaptchaChallenge", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    // 组织未启用任何 captcha provider：状态面回答 required:false。
    mocks.getCaptchaStatus.mockResolvedValue({
      required: false,
      providerType: null,
      siteKey: null,
    });
    mocks.getCaptcha.mockResolvedValue({
      captchaId: "cap-1",
      captchaImage: "img",
      type: "default",
    });
  });

  it("keeps the challenge opt-in when the caller does not force it", async () => {
    const { result } = renderHook(() => useCaptchaChallenge("org-1"), { wrapper: makeWrapper() });

    await waitFor(() => expect(result.current.required).toBe(false));
    expect(mocks.getCaptcha).not.toHaveBeenCalled();
  });

  // 发码前的图形验证码不能被组织配置关掉：内置 default provider 无需配置即可出题，
  // 所以「未启用 provider」只影响用哪家 provider，不影响是否要求人机校验。
  it("forces a built-in challenge when the caller requires it for code delivery", async () => {
    const { result } = renderHook(() => useCaptchaChallenge("org-1", true, { force: true }), {
      wrapper: makeWrapper(),
    });

    await waitFor(() => expect(result.current.required).toBe(true));
    await waitFor(() => expect(result.current.providerType).toBe("default"));
    await act(async () => {
      await result.current.reload();
    });
    await waitFor(() => expect(result.current.captchaId).toBe("cap-1"));
    expect(mocks.getCaptcha).toHaveBeenCalledWith({ organizationId: "org-1" });
  });

  // 登录页只在验证码登录方式下需要出题；密码方式即使 force 也不能被拉进强制门，
  // 否则未配置的组织会在密码登录上凭空多一道题。
  it("stays inactive while the caller is disabled, even when forcing", async () => {
    const { result } = renderHook(() => useCaptchaChallenge("org-1", false, { force: true }), {
      wrapper: makeWrapper(),
    });

    await waitFor(() => expect(mocks.getCaptchaStatus).not.toHaveBeenCalled());
    expect(result.current.required).toBe(false);
  });

  it("prefers the configured provider over the built-in default when forcing", async () => {
    mocks.getCaptchaStatus.mockResolvedValue({
      required: true,
      providerType: "hcaptcha",
      siteKey: "site-9",
    });

    const { result } = renderHook(() => useCaptchaChallenge("org-1", true, { force: true }), {
      wrapper: makeWrapper(),
    });

    await waitFor(() => expect(result.current.required).toBe(true));
    await waitFor(() => expect(result.current.providerType).toBe("hcaptcha"));
    await act(async () => {
      await result.current.reload();
    });
    // 第三方 widget 由客户端按 siteKey 渲染，服务端出题接口会拒绝。
    await waitFor(() => expect(result.current.state?.clientId).toBe("site-9"));
    expect(mocks.getCaptcha).not.toHaveBeenCalled();
  });
});
