/**
 * Privacy DSAR console API client.
 *
 * Contract source (read-only):
 *  - internal/transport/http/api/v1/privacy/chi.go     routes + wire rules
 *  - internal/transport/http/api/v1/privacy/handler.go DTO JSON shapes
 *  - internal/domain/privacy/dsar.go                   state machine / cooling window
 *
 * Seven DSAR endpoints are covered:
 *  1. GET  /api/v1/privacy/dsar                 paged envelope {items, page:{...}}
 *  2. POST /api/v1/privacy/dsar                 create (201)
 *  3. GET  /api/v1/privacy/dsar/overdue         bare JSON array (NOT an envelope)
 *  4. GET  /api/v1/privacy/dsar/{id}            detail
 *  5. POST /api/v1/privacy/dsar/{id}/transition state transition / rejection reason
 *  6. GET  /api/v1/privacy/exports/{id}         NDJSON evidence file download
 *  7. POST /api/v1/privacy/dsar/{id}/erase-review two-track erasure adjudication
 */
import { requestBlob, requestDocumentJson } from "./http";
import {
  PRIVACY_DSAR,
  PRIVACY_DSAR_BY_ID,
  PRIVACY_DSAR_ERASE_REVIEW,
  PRIVACY_DSAR_OVERDUE,
  PRIVACY_DSAR_TRANSITION,
  PRIVACY_EXPORT_BY_ID,
} from "./paths";

export type DsarSubjectType = "user" | "contact";
export type DsarRequestType =
  | "access"
  | "rectify"
  | "freeze"
  | "erase"
  | "portability"
  | "withdraw_consent";
export type DsarState = "received" | "verifying" | "in_progress" | "fulfilled" | "rejected";

/** Wire DTO — field names must stay identical to `DsarResponse` in handler.go. */
export interface DsarRequest {
  id: string;
  organizationId: string;
  subjectType: DsarSubjectType | string;
  subjectId: string;
  requestType: DsarRequestType | string;
  state: DsarState | string;
  slaDueAt: string;
  closedAt?: string | null;
  coolingUntil?: string | null;
  rejectionReason?: string | null;
  createdBy?: string | null;
  createdAt: string;
  updatedAt: string;
  revision: number;
}

export interface DsarPageMeta {
  page: number;
  pageSize: number;
  total: number;
}

/** `presenter.NewListResponse` shape: `{items, page:{page,pageSize,total}}`. */
export interface DsarListEnvelope {
  items: DsarRequest[];
  page: DsarPageMeta;
}

export interface ListDsarParams {
  page?: number;
  pageSize?: number;
}

export interface CreateDsarInput {
  subjectType: DsarSubjectType;
  subjectId: string;
  requestType: DsarRequestType;
}

export interface TransitionDsarInput {
  target: DsarState;
  /** Required by the backend when `target === "rejected"` (422 otherwise). */
  reason?: string;
  /** Optimistic-lock revision; echoed from the loaded detail. */
  revision?: number;
}

export interface EraseTargetInput {
  category: string;
  targetId: string;
}

export interface RetentionInput {
  category: string;
  legalBasis: string;
  blocks: boolean;
}

export interface ReviewErasureInput {
  targets: EraseTargetInput[];
  retentions: RetentionInput[];
}

/** `EraseScopeView` — the adjudication result (erase track + retain track). */
export interface EraseScope {
  erase: EraseTargetInput[];
  retain: RetentionInput[];
}

export interface DsarExportReceipt {
  filename: string;
  recordCount: number | null;
  checksum: string | null;
  region: string | null;
}

function toQuery(params: Record<string, string | number | undefined>): string {
  const search = new URLSearchParams();
  for (const [key, value] of Object.entries(params)) {
    if (value !== undefined && value !== "") search.set(key, String(value));
  }
  const query = search.toString();
  return query ? `?${query}` : "";
}

/** 1. Paged DSAR list. Server only supports page/pageSize (no state/type filter). */
export async function listDsarRequests(params: ListDsarParams = {}): Promise<DsarListEnvelope> {
  const query = toQuery({ page: params.page ?? 1, pageSize: params.pageSize ?? 10 });
  const response = await requestDocumentJson<DsarListEnvelope>(`${PRIVACY_DSAR}${query}`);
  return (
    response ?? {
      items: [],
      page: { page: params.page ?? 1, pageSize: params.pageSize ?? 10, total: 0 },
    }
  );
}

/**
 * 3. Overdue sweep. Unlike the collection endpoint this route answers a BARE
 * JSON array (`route.WriteJSON(w, 200, responses)`), not `{items,page}`.
 */
export async function listOverdueDsarRequests(limit = 100): Promise<DsarRequest[]> {
  const query = toQuery({ limit });
  const response = await requestDocumentJson<DsarRequest[]>(`${PRIVACY_DSAR_OVERDUE}${query}`);
  return Array.isArray(response) ? response : [];
}

/** 4. Single DSAR detail. */
export async function getDsarRequest(id: string): Promise<DsarRequest> {
  const response = await requestDocumentJson<DsarRequest>(`${PRIVACY_DSAR_BY_ID(id)}`);
  if (!response) throw new Error(`DSAR ${id} returned an empty response`);
  return response;
}

/** 2. Create a DSAR (201 Created). */
export async function createDsarRequest(input: CreateDsarInput): Promise<DsarRequest> {
  const response = await requestDocumentJson<DsarRequest>(`${PRIVACY_DSAR}`, {
    method: "POST",
    body: JSON.stringify(input),
  });
  if (!response) throw new Error("create DSAR returned an empty response");
  return response;
}

/** 5. Transition a DSAR through its state machine (reason mandatory for reject). */
export async function transitionDsarRequest(
  id: string,
  input: TransitionDsarInput,
): Promise<DsarRequest> {
  const response = await requestDocumentJson<DsarRequest>(`${PRIVACY_DSAR_TRANSITION(id)}`, {
    method: "POST",
    body: JSON.stringify(input),
  });
  if (!response) throw new Error("transition DSAR returned an empty response");
  return response;
}

/** 7. Run the erase / retain two-track compliance adjudication. */
export async function reviewDsarErasure(
  id: string,
  input: ReviewErasureInput,
): Promise<EraseScope> {
  const response = await requestDocumentJson<EraseScope>(`${PRIVACY_DSAR_ERASE_REVIEW(id)}`, {
    method: "POST",
    body: JSON.stringify(input),
  });
  return response ?? { erase: [], retain: [] };
}

/** Extract the filename from a `Content-Disposition: attachment; filename=...` header. */
export function parseExportFilename(disposition: string | null, id: string): string {
  const match = disposition?.match(/filename="?([^";\n]+)"?/i);
  return match?.[1] || `privacy-export-${id}.jsonl`;
}

/**
 * 6. Download the NDJSON evidence package. The backend streams
 * `application/x-ndjson` with checksum / record-count / region headers; the
 * browser save dialog is triggered via a temporary object URL.
 */
export async function downloadDsarExport(id: string): Promise<DsarExportReceipt> {
  const response = await requestBlob(`${PRIVACY_EXPORT_BY_ID(id)}`);
  const blob = await response.blob();
  const filename = parseExportFilename(response.headers.get("Content-Disposition"), id);

  const objectUrl = URL.createObjectURL(blob);
  const anchor = document.createElement("a");
  anchor.href = objectUrl;
  anchor.download = filename;
  document.body.appendChild(anchor);
  anchor.click();
  document.body.removeChild(anchor);
  URL.revokeObjectURL(objectUrl);

  const recordCountHeader = response.headers.get("X-Record-Count");
  const recordCount =
    recordCountHeader !== null && /^\d+$/.test(recordCountHeader)
      ? Number.parseInt(recordCountHeader, 10)
      : null;

  return {
    filename,
    recordCount,
    checksum: response.headers.get("X-Checksum-Sha256"),
    region: response.headers.get("X-Region"),
  };
}
