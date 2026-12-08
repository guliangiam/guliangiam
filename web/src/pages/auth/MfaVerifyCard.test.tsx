import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { createTestWrapper } from "@/test-utils/render";
import { MfaVerifyCard } from "./MfaVerifyCard";
import type { MfaPropsItem } from "@/shared/types/domain";

vi.mock("react-i18next", () => ({
  useTranslation: () => ({
    // 带插值时把参数回显出来，才能断言「记住该设备 N 小时」用的是组织列的值。
    t: (key: string, options?: Record<string, unknown>) =>
      options ? `${key}:${JSON.stringify(options)}` : key,
  }),
}));

const mocks = vi.hoisted(() => ({
  getCaptchaStatus: vi.fn<(...args: unknown[]) => unknown>(),
  getCaptcha: vi.fn<(...args: unknown[]) => unknown>(),
  sendVerificationCode: vi.fn<(...args: unknown[]) => unknown>(),
}));

// 只桩 HTTP 层：真实的 useCaptchaSendGate 才证明「点击才弹框、确认才投递」。
vi.mock("@/shared/lib/auth-captcha-shim", () => ({
  getCaptchaStatus: mocks.getCaptchaStatus,
  getCaptcha: mocks.getCaptcha,
}));

vi.mock("@/shared/lib/auth-verification-shim", () => ({
  sendVerificationCode: mocks.sendVerificationCode,
}));

const TestProvider = createTestWrapper();

function renderCard(mfaType: "radius" | "totp") {
  const mfaProps: MfaPropsItem[] = [{ mfaType, secret: "synthetic-target", isPreferred: true }];
  return render(
    <TestProvider>
      <MfaVerifyCard
        mfaProps={mfaProps}
        onBack={() => undefined}
        onVerify={() => Promise.resolve()}
      />
    </TestProvider>,
  );
}

describe("MfaVerifyCard passcode input", () => {
  it("masks the RADIUS password", () => {
    renderCard("radius");
    expect(screen.getByLabelText("verificationCode")).toHaveAttribute("type", "password");
  });

  it("keeps the TOTP code visible", () => {
    renderCard("totp");
    expect(screen.getByLabelText("verificationCode")).toHaveAttribute("type", "text");
  });

  it("labels the remember checkbox with the hours carried by the login response", () => {
    const mfaProps: MfaPropsItem[] = [
      { mfaType: "totp", secret: "synthetic-target", isPreferred: true, mfaRememberInHours: 12 },
    ];
    render(
      <TestProvider>
        <MfaVerifyCard
          mfaProps={mfaProps}
          onBack={() => undefined}
          onVerify={() => Promise.resolve()}
        />
      </TestProvider>,
    );
    // 组织管理详情页改记住时长后，登录页提示必须跟着变，不能停在 0。
    expect(
      screen.getByRole("checkbox", { name: 'rememberDevice:{"hours":12}' }),
    ).toBeInTheDocument();
  });
});

describe("MfaVerifyCard 发码弹框门", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    mocks.getCaptchaStatus.mockResolvedValue({
      required: false,
      providerType: null,
      siteKey: null,
    });
    mocks.getCaptcha.mockResolvedValue({
      captchaId: "cap-1",
      captchaImage: "c3ludGhldGlj",
      type: "default",
    });
    mocks.sendVerificationCode.mockResolvedValue({ id: "verification-1" });
  });

  function renderEmailCard() {
    const mfaProps: MfaPropsItem[] = [
      { mfaType: "email", secret: "user@example.com", isPreferred: true },
    ];
    return render(
      <TestProvider>
        <MfaVerifyCard
          mfaProps={mfaProps}
          organizationId="org-1"
          onBack={() => undefined}
          onVerify={() => Promise.resolve()}
        />
      </TestProvider>,
    );
  }

  it("opens the challenge as a modal on click and delivers only after it is confirmed", async () => {
    renderEmailCard();

    expect(screen.queryByPlaceholderText("enterCaptcha")).toBeNull();
    expect(mocks.getCaptcha).not.toHaveBeenCalled();

    fireEvent.click(screen.getByRole("button", { name: "sendMfaCode" }));

    const challenge = await waitFor(() => screen.getByPlaceholderText("enterCaptcha"));
    expect(mocks.sendVerificationCode).not.toHaveBeenCalled();

    fireEvent.change(challenge, { target: { value: "answer-1" } });
    fireEvent.click(screen.getByRole("button", { name: "captchaGateConfirm" }));

    await waitFor(() =>
      expect(mocks.sendVerificationCode).toHaveBeenCalledWith(
        expect.objectContaining({
          dest: "user@example.com",
          type: "email",
          captchaId: "cap-1",
          captchaToken: "answer-1",
        }),
      ),
    );
  });

  it("counts the send button down after delivery so a resend is refused for a minute", async () => {
    renderEmailCard();
    fireEvent.click(screen.getByRole("button", { name: "sendMfaCode" }));
    const challenge = await waitFor(() => screen.getByPlaceholderText("enterCaptcha"));
    fireEvent.change(challenge, { target: { value: "answer-1" } });
    fireEvent.click(screen.getByRole("button", { name: "captchaGateConfirm" }));
    await waitFor(() => expect(mocks.sendVerificationCode).toHaveBeenCalledTimes(1));

    const cooldownButton = await waitFor(() => screen.getByText(/^resendInSec/));
    expect(cooldownButton.closest("button")).toBeDisabled();

    fireEvent.click(cooldownButton.closest("button") as HTMLElement);
    expect(mocks.sendVerificationCode).toHaveBeenCalledTimes(1);
  });
});
