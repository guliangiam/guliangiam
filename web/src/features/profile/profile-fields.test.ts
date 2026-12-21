import { describe, expect, it } from "vitest";
import {
  PROFILE_BASIC_FIELDS,
  PROFILE_BASIC_FIELD_NAMES,
  PROFILE_EXTENDED_FIELDS,
  PROFILE_EXTENDED_FIELD_NAMES,
  buildSelfProfilePatch,
} from "./profile-fields";
import { createProfilePolicyResolver, resolveProfileFieldPolicy } from "./field-policy";
import type { AccountItemsMap } from "@/features/account-items/useAccountItems";

/**
 * DES-014：单份字段清单 + 三层可写性策略 + 自助补丁硬边界。
 */
describe("profile field descriptors", () => {
  it("declares a stable order and unique field names", () => {
    // DES-014 §5.4：显示名、名、姓、性别、生日、语言同属基本资料（显示名整行），
    // 地域字段留在扩展资料。
    expect(PROFILE_BASIC_FIELD_NAMES).toEqual([
      "displayName",
      "firstName",
      "lastName",
      "gender",
      "birthday",
      "language",
    ]);
    expect(PROFILE_EXTENDED_FIELD_NAMES).toEqual([
      "homepage",
      "education",
      "title",
      "affiliation",
      "countryCode",
      "region",
      "location",
      "bio",
    ]);
    const allNames = [...PROFILE_BASIC_FIELD_NAMES, ...PROFILE_EXTENDED_FIELD_NAMES];
    expect(new Set(allNames).size).toBe(allNames.length);
    expect(new Set(PROFILE_EXTENDED_FIELD_NAMES).size).toBe(PROFILE_EXTENDED_FIELDS.length);
  });

  it("keeps displayName required and full-width inside the basic group", () => {
    const displayName = PROFILE_BASIC_FIELDS.find((field) => field.name === "displayName");
    expect(displayName).toMatchObject({
      required: true,
      fullWidth: true,
      accountItem: "Display name",
    });
    // 其余基本资料字段可选，不引入新的必填约束。
    const optional = PROFILE_BASIC_FIELDS.filter((field) => field.name !== "displayName");
    expect(optional.every((field) => !field.required)).toBe(true);
  });

  it("never lists avatar in the profile groups", () => {
    // §5.4 约束 1：头像只在身份概览出现一次。
    const names: readonly string[] = [
      ...PROFILE_BASIC_FIELD_NAMES,
      ...PROFILE_EXTENDED_FIELD_NAMES,
    ];
    expect(names).not.toContain("avatar");
  });

  it("maps every field to an account-item name so organization rules always apply", () => {
    for (const field of [...PROFILE_BASIC_FIELDS, ...PROFILE_EXTENDED_FIELDS]) {
      expect(field.accountItem.length).toBeGreaterThan(0);
      expect(field.labelKey.length).toBeGreaterThan(0);
    }
  });

  it("never submits self-service contact fields", () => {
    const patch = buildSelfProfilePatch({
      displayName: "Demo",
      email: "a@b.c",
      phone: "13800000000",
      bio: "hi",
    });
    expect(patch).not.toHaveProperty("email");
    expect(patch).not.toHaveProperty("phone");
    expect(patch).toMatchObject({ displayName: "Demo", bio: "hi" });
  });
});

describe("profile field policy", () => {
  const adminOnly: AccountItemsMap = {
    Location: { visible: true, disabled: false },
    Bio: { visible: true, disabled: true },
  };

  it("hides fields whose viewRule excludes the viewer", () => {
    const items: AccountItemsMap = { Bio: { visible: false, disabled: false } };
    expect(resolveProfileFieldPolicy("Bio", { mode: "self", accountItems: items })).toEqual({
      visible: false,
      editable: false,
    });
  });

  it("locks self-service contact fields regardless of organization rules", () => {
    expect(resolveProfileFieldPolicy("email", { mode: "self" })).toEqual({
      visible: true,
      editable: false,
      reason: "permission",
    });
    // 管理面允许写联系方式（需验证码），因此不受该硬边界影响。
    expect(resolveProfileFieldPolicy("email", { mode: "admin" }).editable).toBe(true);
  });

  it("locks every field when organization rules are unavailable", () => {
    const policy = createProfilePolicyResolver({ mode: "admin", accountItemsError: true });
    expect(policy("Bio")).toEqual({ visible: true, editable: false, reason: "policy" });
  });

  it("applies read-only, suspension and verified locks with distinct reasons", () => {
    expect(resolveProfileFieldPolicy("Bio", { mode: "admin", readOnly: true }).reason).toBe(
      "readonly",
    );
    expect(resolveProfileFieldPolicy("Bio", { mode: "admin", suspended: true }).reason).toBe(
      "suspended",
    );
    expect(
      resolveProfileFieldPolicy("Bio", { mode: "admin", lockedByVerification: ["Bio"] }).reason,
    ).toBe("verified");
  });

  it("honors organization modifyRule after the path layer", () => {
    expect(
      resolveProfileFieldPolicy("Bio", { mode: "self", accountItems: adminOnly }),
    ).toMatchObject({ editable: false, reason: "policy" });
    expect(
      resolveProfileFieldPolicy("Location", { mode: "self", accountItems: adminOnly }).editable,
    ).toBe(true);
  });
});
