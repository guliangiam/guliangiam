import { isHttpError } from "@/shared/api/http";

/**
 * Server-side correlation identifiers extracted from the unified error
 * envelope. The wire contract (see contracts/registries/errors.yaml) places
 * `requestId`/`traceId` at the response root; some handlers additionally nest
 * them under `error`. This reader is intentionally defensive and never invents
 * values: absent fields stay `undefined` so the UI can hide the row.
 */
export type ErrorTrace = {
  /** Backend application error code (e.g. `too_many_requests`). */
  code?: string;
  requestId?: string;
  traceId?: string;
  /** Seconds from the `Retry-After` header, only set when the server sent one. */
  retryAfterSeconds?: number;
};

function asRecord(value: unknown): Record<string, unknown> | null {
  return typeof value === "object" && value !== null ? (value as Record<string, unknown>) : null;
}

function readString(record: Record<string, unknown>, ...keys: string[]): string | undefined {
  for (const key of keys) {
    const value = record[key];
    if (typeof value === "string" && value.trim() !== "") return value;
  }
  return undefined;
}

/** Extract a displayable, copyable error trace from an arbitrary caught value. */
export function getErrorTrace(error: unknown): ErrorTrace {
  if (!isHttpError(error)) return {};

  const trace: ErrorTrace = { code: error.code };
  if (typeof error.retryAfterSeconds === "number") {
    trace.retryAfterSeconds = error.retryAfterSeconds;
  }

  const body = asRecord(error.body);
  if (body) {
    trace.requestId = readString(body, "requestId", "request_id");
    trace.traceId = readString(body, "traceId", "trace_id");

    const nestedError = asRecord(body.error);
    if (nestedError) {
      trace.requestId ??= readString(nestedError, "requestId", "request_id");
      trace.traceId ??= readString(nestedError, "traceId", "trace_id");
      const nestedCode = readString(nestedError, "code");
      if (nestedCode) trace.code = nestedCode;
    }
  }

  return trace;
}
