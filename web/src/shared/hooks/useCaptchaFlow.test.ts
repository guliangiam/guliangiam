import { describe, expect, it } from "vitest";
import type { ApplicationItem } from "@/shared/types/domain";
import { getCaptchaRule } from "./useCaptchaFlow";

function application(values: Partial<ApplicationItem>): ApplicationItem {
  return values as ApplicationItem;
}

describe("getCaptchaRule", () => {
  it("uses the application signin item instead of legacy provider rules", () => {
    const app = application({
      signinItems: [{ name: "Captcha", visible: true }],
      providers: [{ provider: { category: "Captcha" }, rule: "None" }],
    });

    expect(getCaptchaRule(app)).toBe("Always");
  });

  it("does not require captcha when the signin item is hidden", () => {
    const app = application({
      signinItems: [{ name: "Captcha", visible: false }],
      providers: [{ provider: { category: "Captcha" }, rule: "Always" }],
    });

    expect(getCaptchaRule(app)).toBe("Never");
  });

  it("treats the None rule as hidden", () => {
    const app = application({ signinItems: [{ name: "Captcha", visible: true, rule: "None" }] });

    expect(getCaptchaRule(app)).toBe("Never");
  });

  it("keeps the default signin item visible when the application has no override", () => {
    expect(getCaptchaRule(application({}))).toBe("Always");
  });
});
