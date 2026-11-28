import { useCallback, useEffect, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { getCaptcha, getCaptchaStatus, type CaptchaState } from "@/shared/lib/auth-captcha-shim";

const SERVER_GENERATED_TYPES = new Set(["default", "go_captcha"]);

/**
 * Organization-scoped human-check challenge for signup and verification-code
 * delivery. Unlike the login-coupled useCaptchaFlow, this hook only needs the
 * organization slug/id: the server decides whether a captcha provider is
 * enabled (captcha-status.required) and which type renders. The collected
 * `token` plus `captchaId` are submitted alongside the guarded action so the
 * backend EnforceCaptcha gate can verify them.
 *
 * `force` is for callers whose server-side gate cannot be opted out of —
 * verification-code delivery (`EnforceCaptchaForCodeDelivery`). An organization
 * without a configured provider still has to show a challenge, and the built-in
 * `default` type needs no configuration to issue one.
 *
 * `when: false` suspends auto-issuing: the status lookup still runs (so a caller
 * knows whether a challenge will be needed) but no challenge is minted until
 * `when` flips true or `reload()` is called. The send-modal gate passes the modal
 * visibility so a code send only costs an image request once the user clicks
 * 发送验证码.
 */
export function useCaptchaChallenge(
  organizationId: string,
  enabled = true,
  options?: { force?: boolean; when?: boolean },
) {
  const [state, setState] = useState<CaptchaState | null>(null);
  const [token, setToken] = useState("");
  const [seed, setSeed] = useState(0);
  const force = options?.force === true;
  const mint = options?.when !== false;

  const statusQuery = useQuery({
    queryKey: ["captcha-challenge-status", organizationId],
    enabled: enabled && Boolean(organizationId),
    queryFn: () => getCaptchaStatus({ organizationId }),
  });

  // enabled=false 时调用方当前不需要出题（例如登录页的密码方式）：强制位不能越过
  // 它，否则未配置 provider 的组织会在无关表单上凭空多出一道必须答的题。
  const required = enabled && (force || statusQuery.data?.required === true);
  // The built-in fallback may only be chosen once the status lookup settles:
  // issuing a challenge first would call the server-generated endpoint for an
  // organization that actually configured a third-party widget (which rejects
  // generate), and would briefly render the wrong challenge kind.
  const providerResolved = !enabled || statusQuery.isFetched;
  const providerType = required
    ? (statusQuery.data?.providerType ?? (providerResolved ? "default" : undefined))
    : undefined;
  const siteKey = statusQuery.data?.siteKey ?? undefined;

  const reload = useCallback(async () => {
    setToken("");
    if (!required || !organizationId || !providerResolved) {
      setState(null);
      return;
    }
    // Third-party widgets render client-side from the public site key; only
    // server-generated challenges need a fetched image (the factory rejects
    // generate for third-party types).
    if (providerType && !SERVER_GENERATED_TYPES.has(providerType)) {
      setState({ type: providerType, clientId: siteKey ?? null });
      setSeed((value) => value + 1);
      return;
    }
    const captcha = await getCaptcha({ organizationId });
    setState({ ...captcha, type: captcha.type ?? providerType ?? null, clientId: siteKey ?? null });
    setSeed((value) => value + 1);
  }, [required, organizationId, providerResolved, providerType, siteKey]);

  useEffect(() => {
    if (!mint) {
      return;
    }
    async function syncChallenge() {
      // 请求失败没有调用方接管，就地吞掉，否则抛成未处理拒绝。
      await reload().catch(() => undefined);
    }
    void syncChallenge();
  }, [mint, reload]);

  return {
    required,
    providerType,
    state,
    seed,
    token,
    setToken,
    reload,
    captchaId: state?.captchaId ?? "",
  };
}
