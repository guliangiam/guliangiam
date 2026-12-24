import { describe, expect, it } from "vitest";
import type { DsarRequest } from "@/shared/api/privacy";
import {
  DSAR_REQUEST_TYPES,
  DSAR_STATES,
  DSAR_SUBJECT_TYPES,
  DSAR_STATE_COLORS,
  buildTransitionInput,
  canExportDsar,
  canReviewErasure,
  coolingRemainingMs,
  dsarStateColor,
  dsarStateLabelKey,
  dsarSubjectLabelKey,
  dsarTypeLabelKey,
  filterDsarRows,
  formatDateTime,
  isCoolingOpen,
  isDsarOverdue,
  requiresRejectionReason,
  transitionGate,
  transitionOptions,
} from "./dsar-model";

const NOW = new Date("2026-12-24T08:00:00.000Z").getTime();
const HOUR = 60 * 60 * 1000;
const DAY = 24 * HOUR;

function makeDsar(overrides: Partial<DsarRequest> = {}): DsarRequest {
  return {
    id: "dsar-1",
    organizationId: "org-1",
    subjectType: "user",
    subjectId: "user-1",
    requestType: "access",
    state: "received",
    slaDueAt: new Date(NOW + 3 * DAY).toISOString(),
    coolingUntil: null,
    rejectionReason: null,
    createdBy: "admin",
    createdAt: new Date(NOW - DAY).toISOString(),
    updatedAt: new Date(NOW - HOUR).toISOString(),
    revision: 1,
    ...overrides,
  };
}

describe("DSAR enum/label maps", () => {
  it("exposes the backend enum sets in contract order", () => {
    expect([...DSAR_SUBJECT_TYPES]).toEqual(["user", "contact"]);
    expect([...DSAR_REQUEST_TYPES]).toEqual([
      "access",
      "rectify",
      "freeze",
      "erase",
      "portability",
      "withdraw_consent",
    ]);
    expect([...DSAR_STATES]).toEqual([
      "received",
      "verifying",
      "in_progress",
      "fulfilled",
      "rejected",
    ]);
  });

  it("maps every state to a colour and an i18n key", () => {
    for (const state of DSAR_STATES) {
      expect(DSAR_STATE_COLORS[state]).toBeTruthy();
      expect(dsarStateColor(state)).toBe(DSAR_STATE_COLORS[state]);
      expect(dsarStateLabelKey(state)).toBe(
        `privacy.state.${state === "in_progress" ? "inProgress" : state}`,
      );
    }
  });

  it("maps every subject/request type to its i18n key", () => {
    expect(dsarSubjectLabelKey("user")).toBe("privacy.subject.user");
    expect(dsarSubjectLabelKey("contact")).toBe("privacy.subject.contact");
    expect(dsarTypeLabelKey("withdraw_consent")).toBe("privacy.type.withdrawConsent");
    expect(dsarTypeLabelKey("portability")).toBe("privacy.type.portability");
  });

  it("falls back to the raw value for unknown enums", () => {
    expect(dsarStateColor("future_state")).toBe("default");
    expect(dsarStateLabelKey("future_state")).toBe("future_state");
    expect(dsarTypeLabelKey("future_type")).toBe("future_type");
    expect(dsarSubjectLabelKey("robot")).toBe("robot");
  });
});

describe("cooling window (AC-PRIV-002, 7 days)", () => {
  it("is open only when now is strictly before coolingUntil", () => {
    expect(isCoolingOpen(makeDsar({ coolingUntil: new Date(NOW + DAY).toISOString() }), NOW)).toBe(
      true,
    );
    expect(isCoolingOpen(makeDsar({ coolingUntil: new Date(NOW - 1000).toISOString() }), NOW)).toBe(
      false,
    );
  });

  it("treats missing/invalid coolingUntil as closed", () => {
    expect(isCoolingOpen(makeDsar({ coolingUntil: null }), NOW)).toBe(false);
    expect(isCoolingOpen(makeDsar({ coolingUntil: undefined }), NOW)).toBe(false);
    expect(isCoolingOpen(makeDsar({ coolingUntil: "not-a-date" }), NOW)).toBe(false);
  });

  it("reports remaining milliseconds clamped to zero", () => {
    expect(
      coolingRemainingMs(makeDsar({ coolingUntil: new Date(NOW + 2 * HOUR).toISOString() }), NOW),
    ).toBe(2 * HOUR);
    expect(
      coolingRemainingMs(makeDsar({ coolingUntil: new Date(NOW - HOUR).toISOString() }), NOW),
    ).toBe(0);
    expect(coolingRemainingMs(makeDsar({ coolingUntil: null }), NOW)).toBe(0);
  });
});

describe("transitionGate mirrors the backend state machine", () => {
  it("allows received → verifying only", () => {
    expect(transitionGate(makeDsar({ state: "received" }), "verifying", NOW).allowed).toBe(true);
    const illegal = transitionGate(makeDsar({ state: "received" }), "fulfilled", NOW);
    expect(illegal.allowed).toBe(false);
    expect(illegal.reason).toBe("illegal");
  });

  it("allows verifying → in_progress and rejected", () => {
    expect(transitionGate(makeDsar({ state: "verifying" }), "in_progress", NOW).allowed).toBe(true);
    expect(transitionGate(makeDsar({ state: "verifying" }), "rejected", NOW).allowed).toBe(true);
  });

  it("allows ordinary in_progress → fulfilled for non-erasure requests", () => {
    const gate = transitionGate(
      makeDsar({ state: "in_progress", requestType: "access" }),
      "fulfilled",
      NOW,
    );
    expect(gate).toEqual({ allowed: true });
  });

  it("blocks erase in_progress → fulfilled while cooling is open", () => {
    const gate = transitionGate(
      makeDsar({
        state: "in_progress",
        requestType: "erase",
        coolingUntil: new Date(NOW + 3 * DAY).toISOString(),
      }),
      "fulfilled",
      NOW,
    );
    expect(gate.allowed).toBe(false);
    expect(gate.reason).toBe("coolingOpen");
  });

  it("allows erase fulfillment once cooling has ended", () => {
    const gate = transitionGate(
      makeDsar({
        state: "in_progress",
        requestType: "erase",
        coolingUntil: new Date(NOW - HOUR).toISOString(),
      }),
      "fulfilled",
      NOW,
    );
    expect(gate.allowed).toBe(true);
  });

  it("rejects non-erasure in_progress → rejected with eraseOnly", () => {
    const gate = transitionGate(
      makeDsar({ state: "in_progress", requestType: "access" }),
      "rejected",
      NOW,
    );
    expect(gate).toEqual({ allowed: false, reason: "eraseOnly" });
  });

  it("allows erase rejection during cooling but blocks it after the window", () => {
    const open = transitionGate(
      makeDsar({
        state: "in_progress",
        requestType: "erase",
        coolingUntil: new Date(NOW + DAY).toISOString(),
      }),
      "rejected",
      NOW,
    );
    expect(open.allowed).toBe(true);

    const ended = transitionGate(
      makeDsar({
        state: "in_progress",
        requestType: "erase",
        coolingUntil: new Date(NOW - HOUR).toISOString(),
      }),
      "rejected",
      NOW,
    );
    expect(ended).toEqual({ allowed: false, reason: "coolingEnded" });
  });

  it("marks transitions out of terminal states as terminal", () => {
    for (const state of ["fulfilled", "rejected"] as const) {
      const gate = transitionGate(makeDsar({ state }), "verifying", NOW);
      expect(gate.allowed).toBe(false);
      expect(gate.reason).toBe("terminal");
    }
  });

  it("enumerates the same outgoing options as the transition table", () => {
    expect(transitionOptions(makeDsar({ state: "received" }), NOW).map((o) => o.target)).toEqual([
      "verifying",
    ]);
    expect(transitionOptions(makeDsar({ state: "verifying" }), NOW).map((o) => o.target)).toEqual([
      "in_progress",
      "rejected",
    ]);
    expect(transitionOptions(makeDsar({ state: "in_progress" }), NOW).map((o) => o.target)).toEqual(
      ["fulfilled", "rejected"],
    );
    expect(transitionOptions(makeDsar({ state: "fulfilled" }), NOW)).toEqual([]);
    expect(transitionOptions(makeDsar({ state: "rejected" }), NOW)).toEqual([]);
  });
});

describe("action preconditions", () => {
  it("requires a reason only for the rejected target", () => {
    expect(requiresRejectionReason("rejected")).toBe(true);
    expect(requiresRejectionReason("verifying")).toBe(false);
    expect(requiresRejectionReason("fulfilled")).toBe(false);
  });

  it("can export only fulfilled user access/portability requests", () => {
    expect(canExportDsar({ subjectType: "user", requestType: "access", state: "fulfilled" })).toBe(
      true,
    );
    expect(
      canExportDsar({ subjectType: "user", requestType: "portability", state: "fulfilled" }),
    ).toBe(true);
    expect(canExportDsar({ subjectType: "user", requestType: "erase", state: "fulfilled" })).toBe(
      false,
    );
    expect(
      canExportDsar({ subjectType: "contact", requestType: "access", state: "fulfilled" }),
    ).toBe(false);
    expect(
      canExportDsar({ subjectType: "user", requestType: "access", state: "in_progress" }),
    ).toBe(false);
  });

  it("offers erase review only for in-progress erase requests", () => {
    expect(canReviewErasure({ requestType: "erase", state: "in_progress" })).toBe(true);
    expect(canReviewErasure({ requestType: "erase", state: "received" })).toBe(false);
    expect(canReviewErasure({ requestType: "access", state: "in_progress" })).toBe(false);
  });

  it("detects open requests past their SLA", () => {
    expect(
      isDsarOverdue(
        makeDsar({ state: "received", slaDueAt: new Date(NOW - HOUR).toISOString() }),
        NOW,
      ),
    ).toBe(true);
    expect(
      isDsarOverdue(
        makeDsar({ state: "verifying", slaDueAt: new Date(NOW + HOUR).toISOString() }),
        NOW,
      ),
    ).toBe(false);
    expect(
      isDsarOverdue(
        makeDsar({ state: "fulfilled", slaDueAt: new Date(NOW - HOUR).toISOString() }),
        NOW,
      ),
    ).toBe(false);
    expect(
      isDsarOverdue(
        makeDsar({ state: "rejected", slaDueAt: new Date(NOW - HOUR).toISOString() }),
        NOW,
      ),
    ).toBe(false);
  });
});

describe("client-side filtering", () => {
  const rows: DsarRequest[] = [
    makeDsar({
      id: "dsar-1",
      subjectId: "alice",
      state: "received",
      requestType: "access",
      subjectType: "user",
    }),
    makeDsar({
      id: "dsar-2",
      subjectId: "bob",
      state: "in_progress",
      requestType: "erase",
      subjectType: "contact",
    }),
  ];

  it("returns all rows for empty filters", () => {
    expect(filterDsarRows(rows, {})).toHaveLength(2);
  });

  it("filters by state, type and subject", () => {
    expect(filterDsarRows(rows, { state: "received" }).map((r) => r.id)).toEqual(["dsar-1"]);
    expect(filterDsarRows(rows, { requestType: "erase" }).map((r) => r.id)).toEqual(["dsar-2"]);
    expect(filterDsarRows(rows, { subjectType: "contact" }).map((r) => r.id)).toEqual(["dsar-2"]);
  });

  it("matches a trimmed case-insensitive keyword against id and subjectId", () => {
    expect(filterDsarRows(rows, { keyword: "ALICE" }).map((r) => r.id)).toEqual(["dsar-1"]);
    expect(filterDsarRows(rows, { keyword: " dsar-2 " }).map((r) => r.id)).toEqual(["dsar-2"]);
    expect(filterDsarRows(rows, { keyword: "nobody" })).toEqual([]);
  });

  it("combines filters with AND semantics", () => {
    expect(filterDsarRows(rows, { state: "received", requestType: "erase" })).toEqual([]);
    expect(filterDsarRows(rows, { state: "received", keyword: "alice" }).map((r) => r.id)).toEqual([
      "dsar-1",
    ]);
  });
});

describe("transition body + formatting", () => {
  it("echoes the optimistic revision and attaches a trimmed reject reason", () => {
    expect(
      buildTransitionInput(makeDsar({ revision: 7 }), "rejected", "  missing identity  "),
    ).toEqual({
      target: "rejected",
      revision: 7,
      reason: "missing identity",
    });
  });

  it("omits reason for non-reject targets and blank rejection input", () => {
    expect(buildTransitionInput(makeDsar({ revision: 2 }), "verifying", "ignored")).toEqual({
      target: "verifying",
      revision: 2,
    });
    expect(buildTransitionInput(makeDsar({ revision: 2 }), "rejected", "   ")).toEqual({
      target: "rejected",
      revision: 2,
    });
  });

  it("formats dates defensively", () => {
    expect(formatDateTime(null)).toBe("-");
    expect(formatDateTime(undefined)).toBe("-");
    expect(formatDateTime("not-a-date")).toBe("not-a-date");
    expect(formatDateTime(new Date(NOW).toISOString())).toContain("2026");
  });
});
