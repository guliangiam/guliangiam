import { describe, expect, it } from "vitest";
import {
  USER_DETAIL_DEFAULT_TAB,
  USER_DETAIL_TAB_KEYS,
  resolveUserDetailTab,
  resolveUserDetailTabForField,
} from "./user-detail-tabs";

describe("resolveUserDetailTab", () => {
  it("keeps every canonical section key", () => {
    for (const key of USER_DETAIL_TAB_KEYS) {
      expect(resolveUserDetailTab(key)).toBe(key);
    }
  });

  it("folds the old profile keys into the profile section", () => {
    // DES-014 §5.5：basic 保留为别名并解析为 profile；自定义属性等旧写法同样折叠。
    expect(resolveUserDetailTab("basic")).toBe("profile");
    expect(resolveUserDetailTab("overview")).toBe("profile");
    expect(resolveUserDetailTab("properties")).toBe("profile");
    expect(resolveUserDetailTab("custom")).toBe("profile");
    expect(resolveUserDetailTab("attributes")).toBe("profile");
    expect(resolveUserDetailTab("real-name")).toBe("realname");
    expect(resolveUserDetailTab("consents")).toBe("sessions");
    expect(resolveUserDetailTab("finance")).toBe("assets");
    expect(resolveUserDetailTab("managed-accounts")).toBe("assets");
  });

  it("is case-insensitive for legacy values", () => {
    expect(resolveUserDetailTab("managedAccounts")).toBe("assets");
    expect(resolveUserDetailTab("  ")).toBe(USER_DETAIL_DEFAULT_TAB);
  });

  it("falls back to profile for unknown values", () => {
    expect(USER_DETAIL_DEFAULT_TAB).toBe("profile");
    expect(resolveUserDetailTab("unknown")).toBe("profile");
    expect(resolveUserDetailTab("")).toBe("profile");
    expect(resolveUserDetailTab(null)).toBe("profile");
  });
});

describe("resolveUserDetailTabForField", () => {
  it("maps every profile field to the section that renders it", () => {
    expect(resolveUserDetailTabForField("displayName")).toBe("profile");
    expect(resolveUserDetailTabForField("birthday")).toBe("profile");
    expect(resolveUserDetailTabForField("email")).toBe("contact");
    expect(resolveUserDetailTabForField("phone")).toBe("contact");
    expect(resolveUserDetailTabForField("homepage")).toBe("extended");
    expect(resolveUserDetailTabForField("affiliation")).toBe("extended");
    expect(resolveUserDetailTabForField("accountStatus")).toBe("account");
    expect(resolveUserDetailTabForField("idCard")).toBe("realname");
  });

  it("normalizes nested collection paths and ignores unknown fields", () => {
    expect(resolveUserDetailTabForField("addresses[0].city")).toBe("contact");
    expect(resolveUserDetailTabForField("mfaMethods[0].type")).toBeUndefined();
    expect(resolveUserDetailTabForField(undefined)).toBeUndefined();
  });
});
