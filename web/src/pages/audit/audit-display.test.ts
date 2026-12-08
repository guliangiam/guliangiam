import { describe, expect, it } from "vitest";
import { auditDisplayName } from "./audit-display";

describe("auditDisplayName", () => {
  it("prefers the server-side name and preserves the identifier", () => {
    expect(auditDisplayName({ id: "user-1", name: "alice" })).toEqual({
      label: "alice",
      id: "user-1",
    });
  });

  it("falls back to a known resource name", () => {
    expect(auditDisplayName({ id: "app-1" }, new Map([["app-1", "Portal"]]))).toEqual({
      label: "Portal",
      id: "app-1",
    });
  });

  it("keeps the UUID for deleted or unknown entities", () => {
    expect(auditDisplayName({ id: "deleted-user", name: "" })).toEqual({
      label: "deleted-user",
      id: "deleted-user",
    });
  });

  it("renders a dash when both name and identifier are absent", () => {
    expect(auditDisplayName({ id: null, name: null })).toEqual({ label: "-", id: "" });
  });
});
