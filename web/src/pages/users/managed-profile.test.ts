import { describe, expect, it, vi } from "vitest";
import { HttpError } from "@/shared/api/http";
import type { UserDetail } from "@/shared/api/iam/user";
import {
  buildManagedProfileRequest,
  isManagedRevisionStep,
  managedProfileConflictLabels,
  runManagedProfileStage,
  UserRevisionJumpError,
} from "./managed-profile";

/**
 * DES-014 §6.1 / §6.2：管理面资料阶段的共享实现。
 *
 * 这些断言锁定的是「不改变既有 412 语义」这件事：请求体仍按全量 profile 装配、
 * revision 仍按 +1 步进、跳变仍抛 412 型错误、冲突字段仍来自共享描述符清单。
 */
describe("buildManagedProfileRequest", () => {
  it("sends the full profile projection and keeps unrelated fields untouched", () => {
    const payload = buildManagedProfileRequest(
      { displayName: "Alice", homepage: "https://a.example.com", language: "en" },
      [{ key: "department", value: "Engineering" }],
      7,
    );
    expect(payload).toMatchObject({
      displayName: "Alice",
      homepage: "https://a.example.com",
      language: "en",
      properties: { department: "Engineering" },
      revision: 7,
    });
  });

  it("omits the revision when no trusted precondition has been observed yet", () => {
    const payload = buildManagedProfileRequest({ displayName: "Alice" }, [], 0);
    // revision=0 表示「尚未拿到可信前提」，按既有语义不发送（无条件更新）。
    expect(payload.revision).toBeUndefined();
    expect(JSON.parse(JSON.stringify(payload))).not.toHaveProperty("revision");
  });
});

describe("isManagedRevisionStep", () => {
  it("accepts the declared increments and rejects every other step", () => {
    expect(isManagedRevisionStep(3, 4, 1)).toBe(true);
    expect(isManagedRevisionStep(3, 3, 0)).toBe(true);
    expect(isManagedRevisionStep(3, 5, 1)).toBe(false);
    expect(isManagedRevisionStep(3, 3, 1)).toBe(false);
    expect(isManagedRevisionStep(3, 4, 0)).toBe(false);
  });
});

describe("runManagedProfileStage", () => {
  it("writes once and advances to the revision the server returned", async () => {
    const write = vi.fn<(payload: Record<string, unknown>) => Promise<number | undefined>>(
      async () => 5,
    );
    const next = await runManagedProfileStage({
      values: { displayName: "Alice" },
      customProperties: [],
      revision: 4,
      write,
    });

    expect(next).toBe(5);
    expect(write).toHaveBeenCalledTimes(1);
    expect(write.mock.calls[0][0]).toMatchObject({ displayName: "Alice", revision: 4 });
  });

  it("keeps the previous revision when the server omits it", async () => {
    const next = await runManagedProfileStage({
      values: { displayName: "Alice" },
      customProperties: [],
      revision: 4,
      write: async () => undefined,
    });
    expect(next).toBe(4);
  });

  it("raises a 412 revision-jump error when another writer advanced the aggregate", async () => {
    const promise = runManagedProfileStage({
      values: { displayName: "Alice" },
      customProperties: [],
      revision: 4,
      write: async () => 9,
    });

    await expect(promise).rejects.toBeInstanceOf(UserRevisionJumpError);
    await expect(promise).rejects.toMatchObject({ status: 412 });
    await expect(promise).rejects.toBeInstanceOf(HttpError);
  });
});

describe("managedProfileConflictLabels", () => {
  const translate = (field: { labelKey: string; namespace: "resource" | "common" }) =>
    `${field.namespace}:${field.labelKey}`;

  function snapshot(overrides: Partial<UserDetail>): UserDetail {
    return {
      id: "u-1",
      displayName: "Alice",
      email: "alice@example.com",
      phone: "+8613800000000",
      profile: { displayName: "Alice", homepage: "https://old.example.com" },
      ...overrides,
    } as unknown as UserDetail;
  }

  it("lists the fields another writer changed", () => {
    const labels = managedProfileConflictLabels(
      snapshot({}),
      snapshot({ profile: { displayName: "Alice", homepage: "https://new.example.com" } }),
      translate,
    );
    expect(labels).toBe("resource:user.homepage");
  });

  it("returns an empty string when nothing changed or a snapshot is missing", () => {
    expect(managedProfileConflictLabels(snapshot({}), snapshot({}), translate)).toBe("");
    expect(managedProfileConflictLabels(undefined, snapshot({}), translate)).toBe("");
    expect(managedProfileConflictLabels(snapshot({}), undefined, translate)).toBe("");
  });
});
