import { describe, expect, it } from "vitest";
import { changedProfileFields } from "./profile-conflict";

describe("changedProfileFields", () => {
  it("returns nothing when the refreshed snapshot equals the baseline", () => {
    const snapshot = {
      displayName: "Alice",
      email: "alice@example.com",
      phone: "13800000000",
      profile: { homepage: "https://a.example.com", properties: { education: "bachelor" } },
    };
    expect(changedProfileFields(snapshot, { ...snapshot })).toEqual([]);
  });

  it("lists core columns changed by another writer", () => {
    const changed = changedProfileFields(
      { displayName: "Alice", email: "alice@example.com" },
      { displayName: "Alice Smith", email: "alice@example.com" },
    );
    expect(changed.map((field) => field.name)).toEqual(["displayName"]);
    expect(changed[0]).toMatchObject({ labelKey: "user.displayName", namespace: "resource" });
  });

  it("reads extended fields from the profile projection and its properties bag", () => {
    const changed = changedProfileFields(
      { profile: { homepage: "https://old.example.com", properties: { education: "bachelor" } } },
      { profile: { homepage: "https://new.example.com", properties: { education: "master" } } },
    );
    expect(changed.map((field) => field.name)).toEqual(["homepage", "education"]);
  });

  it("normalizes missing values to empty strings so null and undefined never differ", () => {
    const changed = changedProfileFields(
      { displayName: undefined, profile: null },
      { displayName: "", profile: {} },
    );
    expect(changed).toEqual([]);
  });

  it("keeps the shared field order (core columns first, then extended fields)", () => {
    const changed = changedProfileFields(
      { displayName: "A", profile: { bio: "old", homepage: "https://old" } },
      { displayName: "B", profile: { bio: "new", homepage: "https://new" } },
    );
    expect(changed.map((field) => field.name)).toEqual(["displayName", "homepage", "bio"]);
  });
});
