import { useCallback, useEffect, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import {
  getCaptcha,
  getCaptchaStatus,
  getCaptchaClientSecret,
  type CaptchaState,
} from "@/shared/lib/auth-captcha-shim";
import {
  getSigninItems,
  usesPasswordInput,
  isSigninItemShown,
  type LoginMethodKey,
} from "@/shared/lib/auth-signin-items";
import type { ApplicationItem } from "@/shared/types/domain";

// Re-exported from the shim so the captcha payload has exactly one definition.
export { getCaptchaClientSecret, type CaptchaState };

type UseCaptchaFlowValues = {
  application: ApplicationItem | null;
  loginMethod: LoginMethodKey;
  watchedOrganization: string;
  watchedUsername: string;
  watchedApplication: string;
  resetCaptchaToken: () => void;
};

export function getCaptchaRule(application: ApplicationItem | null) {
  const captcha = getSigninItems(application).find((item) => item.name === "Captcha");
  return captcha && isSigninItemShown(captcha) ? ("Always" as const) : ("Never" as const);
}

export function useCaptchaFlow(values: UseCaptchaFlowValues) {
  const {
    application,
    loginMethod,
    resetCaptchaToken,
    watchedApplication,
    watchedOrganization,
    watchedUsername,
  } = values;
  const [captchaState, setCaptchaState] = useState<CaptchaState | null>(null);
  const [captchaReloadSeed, setCaptchaReloadSeed] = useState(0);

  const captchaRule = getCaptchaRule(application);

  const captchaStatusQuery = useQuery({
    queryKey: [
      "auth",
      "captcha-status",
      watchedOrganization,
      watchedUsername,
      watchedApplication,
      loginMethod,
      captchaRule,
    ],
    enabled:
      captchaRule !== "Never" &&
      usesPasswordInput(loginMethod) &&
      Boolean(watchedOrganization && watchedUsername && watchedApplication),
    queryFn: async () => getCaptchaStatus({ organizationId: watchedOrganization }),
  });

  // Derived during render: the rule and the server-side risk result fully
  // determine whether a captcha is required, so nothing needs to be mirrored
  // into state from an effect.
  const captchaProviderType = captchaStatusQuery.data?.providerType ?? undefined;
  const captchaSiteKey = captchaStatusQuery.data?.siteKey ?? undefined;
  const captchaRequired = captchaRule === "Always" && captchaStatusQuery.data?.required === true;

  // The challenge document carries the id/image/type; the status document
  // carries the public site key a third-party widget renders with. Merge both
  // so the widget has everything it needs in one state object.
  const mergeStatus = useCallback(
    (captcha: Awaited<ReturnType<typeof getCaptcha>>) => ({
      ...captcha,
      type: captcha.type ?? captchaProviderType ?? null,
      clientId: captchaSiteKey ?? null,
    }),
    [captchaProviderType, captchaSiteKey],
  );

  useEffect(() => {
    async function loadCaptcha() {
      if (!captchaRequired || !application?.id) {
        setCaptchaState(null);
        setCaptchaReloadSeed(0);
        resetCaptchaToken();
        return;
      }

      const captcha = await getCaptcha({ organizationId: watchedOrganization });
      setCaptchaState(mergeStatus(captcha));
      setCaptchaReloadSeed((seed) => seed + 1);
      resetCaptchaToken();
    }

    void loadCaptcha();
  }, [application, captchaRequired, mergeStatus, resetCaptchaToken, watchedOrganization]);

  const reloadCaptcha = useCallback(async () => {
    if (!application?.id || !captchaRequired) {
      return;
    }

    const captcha = await getCaptcha({ organizationId: watchedOrganization });
    setCaptchaState(mergeStatus(captcha));
    setCaptchaReloadSeed((seed) => seed + 1);
    resetCaptchaToken();
  }, [application, captchaRequired, mergeStatus, resetCaptchaToken, watchedOrganization]);

  return {
    captchaRule,
    captchaState,
    captchaRequired,
    captchaReloadSeed,
    reloadCaptcha,
  };
}
