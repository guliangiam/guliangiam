import { Space, Typography } from "antd";
import { useTranslation } from "react-i18next";
import { getErrorTrace } from "./error-trace";

type TraceRow = {
  key: "code" | "requestId" | "traceId";
  label: string;
  value: string;
};

/**
 * Copyable technical details for a failed query/mutation.
 *
 * P0-3 (AC-PDX-004): friendly copy must never swallow the stable error code or
 * the server correlation ids support needs. Rows whose value is absent are not
 * rendered, so gateway/network errors degrade cleanly.
 */
export function ErrorTraceDetails({ error }: { error: unknown }) {
  const { t } = useTranslation("common");
  const trace = getErrorTrace(error);

  const allRows: TraceRow[] = [
    { key: "code", label: t("stateView.errorCode"), value: trace.code ?? "" },
    { key: "requestId", label: t("stateView.requestId"), value: trace.requestId ?? "" },
    { key: "traceId", label: t("stateView.traceId"), value: trace.traceId ?? "" },
  ];
  const rows = allRows.filter((row) => row.value !== "");

  if (rows.length === 0) return null;

  return (
    <Space
      orientation="vertical"
      size={4}
      data-testid="error-trace"
      style={{ marginTop: 8, alignItems: "flex-start", width: "100%" }}
    >
      {rows.map((row) => (
        <div key={row.key} data-testid={`error-trace-${row.key}`}>
          <Typography.Text type="secondary" style={{ fontSize: 12 }}>
            {row.label}:
          </Typography.Text>{" "}
          <Typography.Text code copyable={{ text: row.value }} style={{ fontSize: 12 }}>
            {row.value}
          </Typography.Text>
        </div>
      ))}
    </Space>
  );
}
