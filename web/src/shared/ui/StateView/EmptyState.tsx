import { Empty, Space, Typography } from "antd";
import type { ReactNode } from "react";

export type EmptyStateProps = {
  /** Short outcome-oriented title (required by P0-3). */
  title: ReactNode;
  /** One or two sentences explaining why the list is empty and what to do next. */
  description?: ReactNode;
  /** Main call to action. Callers MUST NOT render an action the user lacks permission for. */
  primaryAction?: ReactNode;
  /** Less prominent alternative action (e.g. "view documentation"). */
  secondaryAction?: ReactNode;
  /** Optional documentation link node. */
  docLink?: ReactNode;
  testId?: string;
};

/**
 * Unified empty state for first-batch core lists (P0-3 / AC-PDX-003).
 *
 * Presentational only: permission-aware action rendering is the caller's
 * responsibility. Use inside a card/region body; it intentionally has no page
 * chrome.
 */
export function EmptyState({
  title,
  description,
  primaryAction,
  secondaryAction,
  docLink,
  testId = "state-empty",
}: EmptyStateProps) {
  const hasActions = Boolean(primaryAction || secondaryAction || docLink);

  return (
    <div
      data-testid={testId}
      style={{
        display: "flex",
        justifyContent: "center",
        padding: "32px 16px",
        width: "100%",
      }}
    >
      <Empty
        image={Empty.PRESENTED_IMAGE_SIMPLE}
        description={
          <Space orientation="vertical" size={4} align="center" style={{ maxWidth: 480 }}>
            <Typography.Text strong>{title}</Typography.Text>
            {description ? (
              <Typography.Text type="secondary" style={{ textAlign: "center" }}>
                {description}
              </Typography.Text>
            ) : null}
          </Space>
        }
      >
        {hasActions ? (
          <Space wrap style={{ justifyContent: "center" }}>
            {primaryAction}
            {secondaryAction}
            {docLink}
          </Space>
        ) : null}
      </Empty>
    </div>
  );
}
