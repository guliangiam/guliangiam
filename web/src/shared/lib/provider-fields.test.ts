import { describe, expect, it } from "vitest";
import {
  PROVIDER_FIELD_FAMILIES,
  PROVIDER_SECTION_ORDER,
  countFilledCredentialFields,
  providerClearedCredentialFields,
  providerFieldFamily,
  providerSectionAvailability,
} from "./provider-fields";
import {
  PROVIDER_CATEGORIES,
  categoryCredentialFields,
  categorySupportsUserMapping,
} from "@/shared/hooks/useProviderCategories";

/**
 * DES-016 §5.1 / §12 UXP12：字段能力必须来自注册表。
 * 这些断言把注册表、类别目录与既有 helper 钉在一起，任何一处漂移都会失败。
 */
describe("provider field registry", () => {
  it("declares the seven sections in the designed order", () => {
    expect(PROVIDER_SECTION_ORDER).toEqual([
      "basic",
      "credentials",
      "dynamic",
      "policy",
      "user-mapping",
      "auth-switches",
      "test",
    ]);
  });

  it("covers every known category exactly once", () => {
    const covered = PROVIDER_FIELD_FAMILIES.flatMap((family) => family.categories);
    const catalog = PROVIDER_CATEGORIES.map((category) => category.value);
    expect([...covered].sort()).toEqual([...catalog].sort());
    expect(new Set(covered).size).toBe(covered.length);
  });

  it("keeps credential and user-mapping capabilities aligned with the helpers", () => {
    for (const { value } of PROVIDER_CATEGORIES) {
      const availability = providerSectionAvailability(value);
      const credentials = categoryCredentialFields(value);
      expect(availability.credentials).toBe(credentials.clientId || credentials.clientSecret);
      expect(availability["user-mapping"]).toBe(categorySupportsUserMapping(value));
    }
  });

  it("keeps basic, dynamic, policy and test available for every category", () => {
    for (const { value } of PROVIDER_CATEGORIES) {
      const availability = providerSectionAvailability(value);
      expect(availability.basic).toBe(true);
      expect(availability.dynamic).toBe(true);
      expect(availability.policy).toBe(true);
      expect(availability.test).toBe(true);
    }
  });

  it("falls back to a conservative profile for unknown categories", () => {
    const family = providerFieldFamily("Unknown");
    expect(family.family).toBe("other");
    expect(family.clearedCredentialFields).toEqual([]);
    expect(providerSectionAvailability("Unknown").credentials).toBe(false);
  });

  it("counts only filled credential fields declared by the registry", () => {
    const values = {
      name: "demo",
      organizationId: "org-1",
      clientId: "client",
      clientSecret: "  ",
      accessKeySecret: "secret",
    };
    // identity 声明的凭据里只有 clientId 有值（clientSecret 是空白）。
    expect(countFilledCredentialFields(values, "OAuth")).toBe(1);
    // faceid 只看 AccessKey 两项，identity 的 clientId 不计入。
    expect(countFilledCredentialFields(values, "FaceId")).toBe(1);
    expect(countFilledCredentialFields(null, "OAuth")).toBe(0);
  });

  it("exposes the cleared-credential list per family", () => {
    expect(providerClearedCredentialFields("FaceId")).toEqual(["accessKeyId", "accessKeySecret"]);
    expect(providerClearedCredentialFields("Notification")).toContain("corpId");
  });
});
