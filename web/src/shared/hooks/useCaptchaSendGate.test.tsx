import { act, renderHook, waitFor } from "@testing-library/react";
import type { ReactNode } from "react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { createTestWrapper } from "@/test-utils/render";
import { useCaptchaSendGate } from "./useCaptchaSendGate";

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

describe("useCaptchaSendGate", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    mocks.getCaptchaStatus.mockResolvedValue({
      required: false,
      providerType: null,
      siteKey: null,
    });
    mocks.getCaptcha.mockResolvedValue({
      captchaId: "cap-9",
      captchaImage: "img",
      type: "default",
    });
  });

  // 组织没开人机校验时，点「发送验证码」必须直接提交，不能被弹框打断。
  it("submits directly when no human check is required", async () => {
    const { result } = renderHook(() => useCaptchaSendGate("org-1", { force: false }), {
      wrapper: makeWrapper(),
    });
    await waitFor(() => expect(result.current.required).toBe(false));

    const send = vi.fn<() => Promise<void>>().mockResolvedValue(undefined);
    await act(async () => {
      await result.current.requestSend(send);
    });

    expect(send).toHaveBeenCalledWith({ captchaId: "", token: "" });
    expect(result.current.open).toBe(false);
  });

  // 发码是花组织钱的动作：弹框确认之前一个字节都不能出去。
  it("holds the send until the modal is confirmed", async () => {
    mocks.getCaptchaStatus.mockResolvedValue({
      required: true,
      providerType: "default",
      siteKey: null,
    });
    const { result } = renderHook(() => useCaptchaSendGate("org-1", { force: true }), {
      wrapper: makeWrapper(),
    });
    await waitFor(() => expect(result.current.required).toBe(true));

    const send = vi.fn<() => Promise<void>>().mockResolvedValue(undefined);
    await act(async () => {
      await result.current.requestSend(send);
    });
    expect(send).not.toHaveBeenCalled();
    expect(result.current.open).toBe(true);
    // 题目在弹框打开时才下发，未点击发送的组织不会占用出题配额。
    await waitFor(() => expect(result.current.captchaId).toBe("cap-9"));

    act(() => result.current.setToken("abc123"));
    await act(async () => {
      await result.current.confirm();
    });

    expect(send).toHaveBeenCalledWith({ captchaId: "cap-9", token: "abc123" });
    expect(result.current.open).toBe(false);
  });

  // 答案为空时确认无效，避免把空 token 交给服务端判失败。
  it("refuses to confirm without an answer", async () => {
    mocks.getCaptchaStatus.mockResolvedValue({
      required: true,
      providerType: "default",
      siteKey: null,
    });
    const { result } = renderHook(() => useCaptchaSendGate("org-1", { force: true }), {
      wrapper: makeWrapper(),
    });
    await waitFor(() => expect(result.current.required).toBe(true));

    const send = vi.fn<() => Promise<void>>();
    await act(async () => {
      await result.current.requestSend(send);
    });
    await waitFor(() => expect(result.current.captchaId).toBe("cap-9"));
    await act(async () => {
      await result.current.confirm();
    });
    expect(send).not.toHaveBeenCalled();
    expect(result.current.open).toBe(true);
  });

  // 发送失败（限流、provider 不可用）时保留弹框并换新题，用户可直接重试。
  it("keeps the modal open and reissues the challenge when the send fails", async () => {
    mocks.getCaptchaStatus.mockResolvedValue({
      required: true,
      providerType: "default",
      siteKey: null,
    });
    const { result } = renderHook(() => useCaptchaSendGate("org-1", { force: true }), {
      wrapper: makeWrapper(),
    });
    await waitFor(() => expect(result.current.required).toBe(true));

    const send = vi.fn<() => Promise<void>>().mockRejectedValue(new Error("provider unavailable"));
    await act(async () => {
      await result.current.requestSend(send);
    });
    await waitFor(() => expect(result.current.captchaId).toBe("cap-9"));

    mocks.getCaptcha.mockResolvedValue({
      captchaId: "cap-10",
      captchaImage: "img",
      type: "default",
    });
    act(() => result.current.setToken("abc123"));
    await act(async () => {
      await result.current.confirm().catch(() => undefined);
    });

    expect(result.current.open).toBe(true);
    await waitFor(() => expect(result.current.captchaId).toBe("cap-10"));
  });

  // 60 秒冷却由服务端强制执行，前端只负责把窗口显示出来并锁住按钮。
  it("blocks a resend while the cooldown runs", async () => {
    vi.useFakeTimers();
    try {
      const { result } = renderHook(() => useCaptchaSendGate("org-1"), { wrapper: makeWrapper() });
      await act(async () => {
        result.current.startCooldown();
      });
      expect(result.current.cooldownSeconds).toBe(60);
      expect(result.current.canSend).toBe(false);

      const send = vi.fn<() => Promise<void>>();
      await act(async () => {
        await result.current.requestSend(send);
      });
      expect(send).not.toHaveBeenCalled();

      await act(async () => {
        vi.advanceTimersByTime(60_000);
      });
      expect(result.current.cooldownSeconds).toBe(0);
      expect(result.current.canSend).toBe(true);

      await act(async () => {
        await result.current.requestSend(send);
      });
      expect(send).toHaveBeenCalledTimes(1);
    } finally {
      vi.useRealTimers();
    }
  });
});
