import { describe, it, expect, vi } from "vitest";
import type { TFunction } from "i18next";
import { getDefaultSignupItems, getSignupItems, getFieldConfig } from "./signup-field-config";
import enCommon from "@/shared/i18n/locales/en/common.json";
import enAuth from "@/shared/i18n/locales/en/auth.json";
import enResource from "@/shared/i18n/locales/en/resource.json";

describe("getSignupItems", () => {
  it("returns platform defaults when nothing is configured", () => {
    expect(getSignupItems({ signupItems: [] })).toEqual(getDefaultSignupItems());
    expect(getSignupItems({ signupItems: null })).toEqual(getDefaultSignupItems());
    expect(getSignupItems({})).toEqual(getDefaultSignupItems());
  });

  // FE-B-17：管理员配置即权威。默认项不再作基底补进列表，否则预览会渲染出
  // 真实注册页没有的字段，「配置-预览-真实页面」一致性就此失效。
  it("renders only the configured items in the configured order", () => {
    const items = getSignupItems({
      signupItems: [
        { name: "Email", visible: true, required: true, prompted: false },
        { name: "Username", visible: true, required: false, prompted: false },
      ],
    });
    expect(items.map((item) => item.name)).toEqual(["Email", "Username"]);
    expect(items.find((item) => item.name === "Email")?.required).toBe(true);
  });

  it("keeps a configured item's own attributes without merging the default row", () => {
    const items = getSignupItems({
      signupItems: [{ name: "Email", visible: true, required: true, prompted: false }],
    });
    expect(items).toHaveLength(1);
    expect(items[0]).toEqual({ name: "Email", visible: true, required: true, prompted: false });
  });

  it("drops invisible items but keeps a custom-only row", () => {
    const items = getSignupItems({
      signupItems: [
        { name: "Phone", visible: false, required: false, prompted: false },
        { name: "Bio", visible: true, required: false, prompted: false },
      ],
    });
    expect(items.map((item) => item.name)).toEqual(["Bio"]);
  });
});

const identityT = ((key: string) => key) as unknown as TFunction;
const bundles: Record<string, unknown> = {
  common: enCommon,
  auth: enAuth,
  resource: enResource,
};
function resolveKey(fullyQualified: string): unknown {
  const [ns, ...path] = fullyQualified.split(":");
  let node: unknown = bundles[ns];
  for (const seg of path.join(":").split(".")) {
    node = (node as Record<string, unknown>)?.[seg];
  }
  return node;
}

describe("getFieldConfig default label/placeholder localization", () => {
  const extendedNames = [
    "Display name",
    "First name",
    "Last name",
    "Country code",
    "Region",
    "Location",
    "Affiliation",
    "Title",
    "Homepage",
    "Address",
    "Bio",
    "Gender",
    "Birthday",
    "Education",
    "Real name",
    "ID card",
  ];

  it("maps every known field to an existing fully-qualified key", () => {
    for (const name of [
      ...extendedNames,
      "Username",
      "Email",
      "Phone",
      "Password",
      "Confirm password",
    ]) {
      const cfg = getFieldConfig(
        { name, visible: true, required: false, prompted: false },
        identityT,
      );
      expect(cfg.label, `${name} label`).toMatch(/^(common|auth|resource):/);
      expect(typeof resolveKey(cfg.label), `${name} label key ${cfg.label}`).toBe("string");
    }
  });

  it("maps every known field placeholder to an existing fully-qualified key", () => {
    const withKeyedPlaceholder = extendedNames.filter(
      (name) => name !== "Homepage" && name !== "Birthday",
    );
    for (const name of [
      ...withKeyedPlaceholder,
      "Username",
      "Email",
      "Phone",
      "Password",
      "Confirm password",
    ]) {
      const cfg = getFieldConfig(
        { name, visible: true, required: false, prompted: false },
        identityT,
      );
      expect(cfg.placeholder, `${name} placeholder`).toMatch(/^(common|auth|resource):/);
      expect(typeof resolveKey(cfg.placeholder), `${name} placeholder key ${cfg.placeholder}`).toBe(
        "string",
      );
    }
  });

  it("uses literal format hints for homepage and birthday placeholders", () => {
    const homepage = getFieldConfig(
      { name: "Homepage", visible: true, required: false, prompted: false },
      identityT,
    );
    const birthday = getFieldConfig(
      { name: "Birthday", visible: true, required: false, prompted: false },
      identityT,
    );
    expect(homepage.placeholder).toBe("https://example.com");
    expect(birthday.placeholder).toBe("YYYY-MM-DD");
  });

  it("never queries phantom auth.field/auth.placeholder keys for custom names", () => {
    const spy = vi.fn<(key: string) => string>((key) => key);
    const cfg = getFieldConfig(
      { name: "Favorite color", visible: true, required: false, prompted: false },
      spy as unknown as TFunction,
    );
    expect(cfg.label).toBe("Favorite color");
    expect(cfg.placeholder).toBe("Enter your favorite color");
    for (const call of spy.mock.calls) {
      expect(String(call[0])).not.toMatch(/^auth\.(field|placeholder)\./);
    }
  });
});
