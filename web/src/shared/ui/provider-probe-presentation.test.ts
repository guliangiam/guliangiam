import { describe, expect, it } from "vitest";
import type { TFunction } from "i18next";
import { probeResultTitle, resolveProbePresentation } from "./provider-probe-presentation";
import type { TestConnectionResult } from "@/shared/api/iam/provider-extended";

// Keys are echoed so the test asserts the exact i18n selection, not English copy.
const t = ((key: string, options?: unknown) =>
  options === undefined ? key : `${key} ${JSON.stringify(options)}`) as TFunction;

function result(partial: Partial<TestConnectionResult>): TestConnectionResult {
  return { connected: false, ...partial };
}

describe("resolveProbePresentation — DES-016 §14.2 seven-category matrix", () => {
  it.each([
    ["ok", "success", "provider.probe.okTitle"],
    ["field_validation_failed", "warning", "provider.probe.fieldValidationTitle"],
    ["unreachable_timeout", "warning", "provider.probe.timeoutTitle"],
    ["upstream_auth_failed", "error", "provider.probe.authTitle"],
    ["upstream_forbidden_or_not_found", "error", "provider.probe.forbiddenTitle"],
    ["rate_limited", "warning", "provider.probe.rateLimitedTitle"],
    ["unsupported_structural_only", "warning", "provider.probe.structuralTitle"],
  ] as const)("maps category %s to tone/title", (category, tone, titleKey) => {
    const presentation = resolveProbePresentation(
      result({ category, connected: category === "ok" }),
      t,
    );
    expect(presentation.tone).toBe(tone);
    expect(presentation.title).toBe(titleKey);
  });

  it("maps reasonCode ssrf_blocked to the dedicated SSRF copy before category", () => {
    const presentation = resolveProbePresentation(
      result({ category: "field_validation_failed", reasonCode: "ssrf_blocked" }),
      t,
    );
    expect(presentation.tone).toBe("error");
    expect(presentation.title).toBe("provider.probe.ssrfTitle");
    expect(presentation.description).toBe("provider.probe.ssrfDescription");
  });

  it("maps timeout / network / structural reason codes", () => {
    expect(resolveProbePresentation(result({ reasonCode: "timeout" }), t).title).toBe(
      "provider.probe.timeoutTitle",
    );
    expect(resolveProbePresentation(result({ reasonCode: "network_unreachable" }), t).title).toBe(
      "provider.probe.networkTitle",
    );
    expect(resolveProbePresentation(result({ reasonCode: "structural_only" }), t).tone).toBe(
      "warning",
    );
  });

  it("passes Retry-After seconds into the rate-limit description", () => {
    const withSeconds = resolveProbePresentation(
      result({ category: "rate_limited", retryAfterSeconds: 3 }),
      t,
    );
    expect(withSeconds.description).toContain('"seconds":3');

    const withoutSeconds = resolveProbePresentation(result({ category: "rate_limited" }), t);
    expect(withoutSeconds.description).toBe("provider.probe.rateLimitedDescriptionNoRetry");
  });

  it("never presents unsupported_structural_only as success", () => {
    const presentation = resolveProbePresentation(
      result({ category: "unsupported_structural_only", connected: true }),
      t,
    );
    expect(presentation.tone).toBe("warning");
    expect(presentation.title).not.toBe("provider.probe.okTitle");
  });

  it("falls back to connected/error legacy shape when category is absent", () => {
    const ok = resolveProbePresentation(result({ connected: true }), t);
    expect(ok.tone).toBe("success");
    expect(ok.title).toBe("provider.testConnectionSuccess");

    const failed = resolveProbePresentation(result({ connected: false, error: "boom" }), t);
    expect(failed.tone).toBe("error");
    expect(failed.title).toBe("provider.testConnectionFailed");
    expect(failed.description).toBe("boom");
  });

  it("probeResultTitle matches the alert title for toasts", () => {
    const r = result({ category: "upstream_auth_failed" });
    expect(probeResultTitle(r, t)).toBe(resolveProbePresentation(r, t).title);
  });
});
