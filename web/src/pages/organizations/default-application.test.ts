import { describe, expect, it } from "vitest";
import { defaultApplicationLabel } from "./default-application";

describe("defaultApplicationLabel", () => {
  it("renders the joined application name with the id as title", () => {
    expect(defaultApplicationLabel("app-1", "Console")).toEqual({
      label: "Console",
      title: "app-1",
    });
  });

  it("falls back to the id when the name is unavailable", () => {
    expect(defaultApplicationLabel("app-1", "")).toEqual({ label: "app-1", title: "app-1" });
    expect(defaultApplicationLabel("app-1", "   ")).toEqual({ label: "app-1", title: "app-1" });
    expect(defaultApplicationLabel("app-1")).toEqual({ label: "app-1", title: "app-1" });
  });

  it("renders nothing for an empty id", () => {
    expect(defaultApplicationLabel(undefined, "Console")).toBeNull();
    expect(defaultApplicationLabel("  ", "Console")).toBeNull();
  });
});
