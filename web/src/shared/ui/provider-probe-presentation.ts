import type { TFunction } from "i18next";
import type { TestConnectionResult } from "@/shared/api/iam/provider-extended";

/**
 * DES-016 §14.4 六态：未测试 / 测试中 / 成功 / 业务失败 / 仅结构校验 /
 * 限流或超时。
 */
export type ProbeAlertState =
  | { phase: "idle" }
  | { phase: "loading" }
  | { phase: "result"; result: TestConnectionResult }
  | { phase: "error"; description: string };

export type ProbeTone = "success" | "info" | "warning" | "error";

export type ProbePresentation = {
  tone: ProbeTone;
  title: string;
  description?: string;
};

function rateLimitDescription(result: TestConnectionResult, t: TFunction): string {
  const seconds =
    typeof result.retryAfterSeconds === "number" && result.retryAfterSeconds > 0
      ? result.retryAfterSeconds
      : undefined;
  return seconds === undefined
    ? t("provider.probe.rateLimitedDescriptionNoRetry")
    : t("provider.probe.rateLimitedDescription", { seconds });
}

/**
 * 把后端七值 category + reasonCode 映射为 Alert 语气与本地化标题/描述。
 * reasonCode 优先于 category（如 field_validation_failed + ssrf_blocked
 * 必须显示 SSRF 专用文案）。未知枚举值按 connected/error 旧契约兜底。
 */
export function resolveProbePresentation(
  result: TestConnectionResult,
  t: TFunction,
): ProbePresentation {
  switch (result.reasonCode) {
    case "ssrf_blocked":
      return {
        tone: "error",
        title: t("provider.probe.ssrfTitle"),
        description: t("provider.probe.ssrfDescription"),
      };
    case "timeout":
      return {
        tone: "warning",
        title: t("provider.probe.timeoutTitle"),
        description: t("provider.probe.timeoutDescription"),
      };
    case "network_unreachable":
      return {
        tone: "error",
        title: t("provider.probe.networkTitle"),
        description: t("provider.probe.networkDescription"),
      };
    case "structural_only":
      return {
        tone: "warning",
        title: t("provider.probe.structuralTitle"),
        description: t("provider.probe.structuralDescription"),
      };
    default:
      break;
  }

  switch (result.category) {
    case "ok":
      return {
        tone: "success",
        title: t("provider.probe.okTitle"),
        description: t("provider.probe.okDescription"),
      };
    case "field_validation_failed":
      return {
        tone: "warning",
        title: t("provider.probe.fieldValidationTitle"),
        description: t("provider.probe.fieldValidationDescription"),
      };
    case "unreachable_timeout":
      return {
        tone: "warning",
        title: t("provider.probe.timeoutTitle"),
        description: t("provider.probe.timeoutDescription"),
      };
    case "upstream_auth_failed":
      return {
        tone: "error",
        title: t("provider.probe.authTitle"),
        description: t("provider.probe.authDescription"),
      };
    case "upstream_forbidden_or_not_found":
      return {
        tone: "error",
        title: t("provider.probe.forbiddenTitle"),
        description: t("provider.probe.forbiddenDescription"),
      };
    case "rate_limited":
      return {
        tone: "warning",
        title: t("provider.probe.rateLimitedTitle"),
        description: rateLimitDescription(result, t),
      };
    case "unsupported_structural_only":
      return {
        tone: "warning",
        title: t("provider.probe.structuralTitle"),
        description: t("provider.probe.structuralDescription"),
      };
    default:
      // 旧服务端/未知值兼容：connected 是唯一稳定信号。
      return result.connected
        ? {
            tone: "success",
            title: t("provider.testConnectionSuccess"),
            description: result.summary,
          }
        : {
            tone: "error",
            title: t("provider.testConnectionFailed"),
            description: result.summary ?? result.error,
          };
  }
}

/** Toast 标题复用同一套分级映射，避免提示与内联结果口径不一致。 */
export function probeResultTitle(result: TestConnectionResult, t: TFunction): string {
  return resolveProbePresentation(result, t).title;
}
