/**
 * Pure DSAR console presentation rules.
 *
 * Every rule here mirrors the backend contract in
 * `internal/domain/privacy/dsar.go` (state machine, 7-day cooling window) and
 * the endpoint preconditions in the privacy transport/app layer. Keeping them
 * in one framework-free module makes the compliance gating unit-testable
 * without rendering React.
 */
import type {
  DsarRequest,
  DsarRequestType,
  DsarState,
  DsarSubjectType,
  TransitionDsarInput,
} from "@/shared/api/privacy";

export const DSAR_SUBJECT_TYPES: readonly DsarSubjectType[] = ["user", "contact"];

export const DSAR_REQUEST_TYPES: readonly DsarRequestType[] = [
  "access",
  "rectify",
  "freeze",
  "erase",
  "portability",
  "withdraw_consent",
];

export const DSAR_STATES: readonly DsarState[] = [
  "received",
  "verifying",
  "in_progress",
  "fulfilled",
  "rejected",
];

/** AntD Tag palette per lifecycle state. */
export const DSAR_STATE_COLORS: Record<DsarState, string> = {
  received: "default",
  verifying: "blue",
  in_progress: "gold",
  fulfilled: "green",
  rejected: "red",
};

/** Static i18n key map (the i18n gate resolves double-quoted keys in source). */
export const DSAR_STATE_LABEL_KEYS: Record<DsarState, string> = {
  received: "privacy.state.received",
  verifying: "privacy.state.verifying",
  in_progress: "privacy.state.inProgress",
  fulfilled: "privacy.state.fulfilled",
  rejected: "privacy.state.rejected",
};

export const DSAR_SUBJECT_LABEL_KEYS: Record<DsarSubjectType, string> = {
  user: "privacy.subject.user",
  contact: "privacy.subject.contact",
};

export const DSAR_TYPE_LABEL_KEYS: Record<DsarRequestType, string> = {
  access: "privacy.type.access",
  rectify: "privacy.type.rectify",
  freeze: "privacy.type.freeze",
  erase: "privacy.type.erase",
  portability: "privacy.type.portability",
  withdraw_consent: "privacy.type.withdrawConsent",
};

export function dsarStateColor(state: string): string {
  return DSAR_STATE_COLORS[state as DsarState] ?? "default";
}

export function dsarStateLabelKey(state: string): string {
  return DSAR_STATE_LABEL_KEYS[state as DsarState] ?? state;
}

export function dsarTypeLabelKey(type: string): string {
  return DSAR_TYPE_LABEL_KEYS[type as DsarRequestType] ?? type;
}

export function dsarSubjectLabelKey(subjectType: string): string {
  return DSAR_SUBJECT_LABEL_KEYS[subjectType as DsarSubjectType] ?? subjectType;
}

/**
 * The one declared state machine (domain `transitions`):
 * received→verifying; verifying→in_progress|rejected;
 * in_progress→fulfilled|rejected; terminal states have no outgoing edges.
 */
const BASE_TRANSITIONS: Record<DsarState, readonly DsarState[]> = {
  received: ["verifying"],
  verifying: ["in_progress", "rejected"],
  in_progress: ["fulfilled", "rejected"],
  fulfilled: [],
  rejected: [],
};

export type TransitionBlockReason =
  | "terminal"
  | "illegal"
  | "eraseOnly"
  | "coolingEnded"
  | "coolingOpen";

export interface TransitionGate {
  allowed: boolean;
  reason?: TransitionBlockReason;
}

/** Domain `InCooling`: true only while now is strictly before coolingUntil. */
export function isCoolingOpen(dsar: Pick<DsarRequest, "coolingUntil">, now: number = Date.now()) {
  if (!dsar.coolingUntil) return false;
  const until = Date.parse(dsar.coolingUntil);
  return Number.isFinite(until) && now < until;
}

/** Remaining cooling duration in ms (0 when absent/elapsed/unparseable). */
export function coolingRemainingMs(
  dsar: Pick<DsarRequest, "coolingUntil">,
  now: number = Date.now(),
): number {
  if (!dsar.coolingUntil) return 0;
  const until = Date.parse(dsar.coolingUntil);
  if (!Number.isFinite(until)) return 0;
  return Math.max(0, until - now);
}

/**
 * Decide whether `target` is reachable for this DSAR right now.
 * Mirrors `DsarRequest.TransitionTo` ordering in the backend:
 * cooling guards run before the generic transition-table check.
 */
export function transitionGate(
  dsar: Pick<DsarRequest, "state" | "requestType" | "coolingUntil">,
  target: DsarState,
  now: number = Date.now(),
): TransitionGate {
  const state = dsar.state as DsarState;

  // in_progress → rejected is the cooling-period withdrawal path, and the
  // backend only accepts it for erase requests still inside the window.
  if (state === "in_progress" && target === "rejected") {
    if (dsar.requestType !== "erase") return { allowed: false, reason: "eraseOnly" };
    if (!isCoolingOpen(dsar, now)) return { allowed: false, reason: "coolingEnded" };
  }

  // erase in_progress → fulfilled stays blocked until the cooling window ends,
  // because erasure disposal is irreversible (AC-PRIV-002).
  if (state === "in_progress" && target === "fulfilled" && dsar.requestType === "erase") {
    if (isCoolingOpen(dsar, now)) return { allowed: false, reason: "coolingOpen" };
  }

  const base = BASE_TRANSITIONS[state] ?? [];
  if (!base.includes(target)) {
    return {
      allowed: false,
      reason: state === "fulfilled" || state === "rejected" ? "terminal" : "illegal",
    };
  }
  return { allowed: true };
}

export interface TransitionOption {
  target: DsarState;
  gate: TransitionGate;
}

/** Buttons to render for the current state, each annotated with its gate. */
export function transitionOptions(dsar: DsarRequest, now: number = Date.now()): TransitionOption[] {
  const state = dsar.state as DsarState;
  return (BASE_TRANSITIONS[state] ?? []).map((target) => ({
    target,
    gate: transitionGate(dsar, target, now),
  }));
}

/** Only rejection carries a mandatory reason (domain Validate + service 422). */
export function requiresRejectionReason(target: DsarState): boolean {
  return target === "rejected";
}

/**
 * Export precondition (app privacy service): the evidence package exists only
 * for fulfilled access/portability requests of human subjects.
 */
export function canExportDsar(
  dsar: Pick<DsarRequest, "requestType" | "state" | "subjectType">,
): boolean {
  return (
    dsar.subjectType === "user" &&
    (dsar.requestType === "access" || dsar.requestType === "portability") &&
    dsar.state === "fulfilled"
  );
}

/** Erase double-track review is only meaningful for an in-progress erase DSAR. */
export function canReviewErasure(dsar: Pick<DsarRequest, "requestType" | "state">): boolean {
  return dsar.requestType === "erase" && dsar.state === "in_progress";
}

/** Domain `IsOverdue`: past SLA and still open. */
export function isDsarOverdue(
  dsar: Pick<DsarRequest, "state" | "slaDueAt">,
  now: number = Date.now(),
): boolean {
  if (dsar.state === "fulfilled" || dsar.state === "rejected") return false;
  const due = Date.parse(dsar.slaDueAt);
  return Number.isFinite(due) && now > due;
}

/** Client-side filters — the list endpoint itself only accepts page/pageSize. */
export interface DsarClientFilters {
  state?: string;
  requestType?: string;
  subjectType?: string;
  keyword?: string;
}

export function filterDsarRows(rows: DsarRequest[], filters: DsarClientFilters): DsarRequest[] {
  const keyword = filters.keyword?.trim().toLowerCase();
  return rows.filter((row) => {
    if (filters.state && row.state !== filters.state) return false;
    if (filters.requestType && row.requestType !== filters.requestType) return false;
    if (filters.subjectType && row.subjectType !== filters.subjectType) return false;
    if (keyword) {
      const haystack = `${row.id} ${row.subjectId}`.toLowerCase();
      if (!haystack.includes(keyword)) return false;
    }
    return true;
  });
}

/** Build the transition wire body: optimistic revision + reject-only reason. */
export function buildTransitionInput(
  dsar: Pick<DsarRequest, "revision">,
  target: DsarState,
  reason?: string,
): TransitionDsarInput {
  const trimmed = reason?.trim();
  return {
    target,
    revision: dsar.revision,
    ...(target === "rejected" && trimmed ? { reason: trimmed } : {}),
  };
}

/** Safe date-time formatter for table cells / descriptions. */
export function formatDateTime(value?: string | null): string {
  if (!value) return "-";
  const parsed = new Date(value);
  if (Number.isNaN(parsed.getTime())) return value;
  return parsed.toLocaleString();
}
