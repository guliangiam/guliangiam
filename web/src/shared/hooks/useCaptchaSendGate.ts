import { useCallback, useEffect, useState } from "react";
import { useCaptchaChallenge } from "@/shared/hooks/useCaptchaChallenge";

// The server enforces a delivery floor per recipient+channel
// (internal/app/verifications `minSendIntervalSeconds`); the console mirrors it so
// a user is not offered a button that is guaranteed to be refused.
export const VERIFICATION_CODE_COOLDOWN_SECONDS = 60;

export type CaptchaAnswer = { captchaId: string; token: string };

/**
 * Gates a verification-code send behind a modal human check.
 *
 * Clicking 发送验证码 never talks to the SMS/email provider directly: when the
 * organization's delivery gate requires a captcha, the challenge is minted and
 * shown in a modal and the stored send only runs after the answer is confirmed. A
 * rejected send keeps the modal open and reissues the challenge, so a wrong answer
 * costs one image request rather than a provider delivery. When no human check is
 * required the send runs immediately.
 *
 * `enabled` lets a caller scope the gate to one form (for example the code-login
 * tab) while `force` matches the fail-close server gate used by code delivery.
 */
export function useCaptchaSendGate(
  organizationId: string,
  options?: { enabled?: boolean; force?: boolean; cooldownSeconds?: number },
) {
  const cooldownLength = options?.cooldownSeconds ?? VERIFICATION_CODE_COOLDOWN_SECONDS;
  const [open, setOpen] = useState(false);
  const [busy, setBusy] = useState(false);
  const [pending, setPending] = useState<((answer: CaptchaAnswer) => unknown) | null>(null);
  const [cooldownSeconds, setCooldownSeconds] = useState(0);
  const challenge = useCaptchaChallenge(organizationId, options?.enabled !== false, {
    force: options?.force,
    when: open,
  });

  useEffect(() => {
    if (cooldownSeconds <= 0) {
      return;
    }
    const timer = setInterval(
      () => setCooldownSeconds((value) => (value <= 1 ? 0 : value - 1)),
      1000,
    );
    return () => clearInterval(timer);
  }, [cooldownSeconds]);

  const startCooldown = useCallback(
    (seconds?: number) => setCooldownSeconds(Math.max(0, Math.floor(seconds ?? cooldownLength))),
    [cooldownLength],
  );

  const requestSend = useCallback(
    async (send: (answer: CaptchaAnswer) => unknown) => {
      if (cooldownSeconds > 0) {
        return;
      }
      if (!challenge.required) {
        await send({ captchaId: "", token: "" });
        startCooldown();
        return;
      }
      challenge.setToken("");
      setPending(() => send);
      setOpen(true);
    },
    [challenge, cooldownSeconds, startCooldown],
  );

  const confirm = useCallback(async () => {
    if (!pending) {
      return;
    }
    const answer: CaptchaAnswer = { captchaId: challenge.captchaId, token: challenge.token };
    if (!answer.token || !answer.captchaId) {
      return;
    }
    setBusy(true);
    try {
      await pending(answer);
      setPending(null);
      setOpen(false);
      startCooldown();
    } catch (error) {
      // The answer was never adjudicated, so the challenge is spent as far as the
      // user is concerned: issue a fresh one and keep the modal open for a retry.
      challenge.setToken("");
      await challenge.reload().catch(() => undefined);
      throw error;
    } finally {
      setBusy(false);
    }
  }, [challenge, pending, startCooldown]);

  const cancel = useCallback(() => {
    setPending(null);
    setOpen(false);
    challenge.setToken("");
  }, [challenge]);

  return {
    required: challenge.required,
    providerType: challenge.providerType,
    state: challenge.state,
    seed: challenge.seed,
    token: challenge.token,
    setToken: challenge.setToken,
    reload: challenge.reload,
    captchaId: challenge.captchaId,
    open,
    busy,
    cooldownSeconds,
    canSend: cooldownSeconds <= 0,
    startCooldown,
    requestSend,
    confirm,
    cancel,
  };
}

export type CaptchaSendGate = ReturnType<typeof useCaptchaSendGate>;
