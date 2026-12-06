import { describe, expect, it } from "vitest";
import { summarizeSyncerRun } from "./migration-run-outcome";

describe("summarizeSyncerRun", () => {
  it("treats user and group per-item failures as partial success", () => {
    expect(
      summarizeSyncerRun({
        userSync: { failedUsers: 2 },
        groupSync: { failedGroups: 1, errors: ["group boom"] },
      }),
    ).toEqual({ failed: 3, errors: ["group boom"], partial: true });
  });

  it("treats an error without counters as partial failure", () => {
    expect(summarizeSyncerRun({ groupSync: { errors: ["sync groups failed"] } }).partial).toBe(
      true,
    );
  });

  it("accepts a clean result and an empty legacy payload", () => {
    expect(summarizeSyncerRun({ userSync: { failedUsers: 0 }, groupSync: {} }).partial).toBe(
      false,
    );
    expect(summarizeSyncerRun(undefined).partial).toBe(false);
  });
});
