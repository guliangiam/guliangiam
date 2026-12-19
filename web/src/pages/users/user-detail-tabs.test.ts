import { describe, expect, it } from "vitest";
import { USER_DETAIL_TAB_KEYS, resolveUserDetailTab } from "./user-detail-tabs";

describe("resolveUserDetailTab", () => {
  it("keeps every canonical section key", () => {
    for (const key of USER_DETAIL_TAB_KEYS) {
      expect(resolveUserDetailTab(key)).toBe(key);
    }
  });

  it("folds the old 12-tab keys into the merged business sections", () => {
    // 「扩展资料」自 2026-12-20 起是独立分区（DES-014 §5.1），
    // 自定义属性仍折叠进该分区。
    expect(resolveUserDetailTab("profile")).toBe("profile");
    expect(resolveUserDetailTab("properties")).toBe("profile");
    expect(resolveUserDetailTab("custom")).toBe("profile");
    expect(resolveUserDetailTab("real-name")).toBe("realname");
    expect(resolveUserDetailTab("consents")).toBe("sessions");
    expect(resolveUserDetailTab("finance")).toBe("assets");
    expect(resolveUserDetailTab("managed-accounts")).toBe("assets");
  });

  it("is case-insensitive for legacy values", () => {
    expect(resolveUserDetailTab("managedAccounts")).toBe("assets");
    expect(resolveUserDetailTab("  ")).toBe("basic");
  });

  it("falls back to basic for unknown values", () => {
    expect(resolveUserDetailTab("unknown")).toBe("basic");
    expect(resolveUserDetailTab("")).toBe("basic");
    expect(resolveUserDetailTab(null)).toBe("basic");
  });
});
