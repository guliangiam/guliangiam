import { Result, Skeleton } from "antd";
import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { QueryErrorResult } from "@/shared/ui/QueryErrorResult";
import { PermissionDeniedResult } from "@/shared/ui/PermissionGuard";
import { EmptyState, type EmptyStateProps } from "./EmptyState";

/**
 * The six cross-cutting UI states defined by P0-3 (design §2.3).
 *
 * - loading: first-load skeleton (refreshes keep the previous data + spinner).
 * - empty: a real EmptyState with a permission-aware next action.
 * - error: QueryErrorResult (403/404 specialized) with copyable error trace.
 * - forbidden: standalone 403 region without the query retry affordance.
 * - conflict: optimistic-lock / state conflict summary.
 * - success: confirmation result, or `children` when content replaces the result.
 */
export type StateViewStatus = "loading" | "empty" | "error" | "forbidden" | "conflict" | "success";

export type StateViewProps = {
  state: StateViewStatus;
  children?: ReactNode;
  /** Skeleton paragraph rows for the loading state. */
  loadingRows?: number;
  /** Required content for the empty state; falls back to neutral copy. */
  empty?: EmptyStateProps;
  error?: unknown;
  onRetry?: () => void;
  title?: ReactNode;
  description?: ReactNode;
  extra?: ReactNode;
};

export function StateView({
  state,
  children,
  loadingRows = 6,
  empty,
  error,
  onRetry,
  title,
  description,
  extra,
}: StateViewProps) {
  const { t } = useTranslation("common");

  if (state === "loading") {
    return (
      <div data-testid="state-loading" aria-busy="true" aria-live="polite">
        <Skeleton active paragraph={{ rows: loadingRows }} title={false} />
      </div>
    );
  }

  if (state === "empty") {
    return (
      <EmptyState
        title={empty?.title ?? t("stateView.emptyDefaultTitle")}
        description={empty?.description ?? t("stateView.emptyDefaultDescription")}
        primaryAction={empty?.primaryAction}
        secondaryAction={empty?.secondaryAction}
        docLink={empty?.docLink}
        testId={empty?.testId}
      />
    );
  }

  if (state === "error") {
    return <QueryErrorResult error={error ?? new Error("Unknown error")} onRetry={onRetry} />;
  }

  if (state === "forbidden") {
    if (title || description) {
      return (
        <Result
          role="alert"
          status="403"
          title={title ?? "403"}
          subTitle={description ?? t("common:forbidden")}
          extra={extra}
        />
      );
    }
    return <PermissionDeniedResult />;
  }

  if (state === "conflict") {
    return (
      <Result
        role="alert"
        status="warning"
        title={title ?? t("stateView.conflictTitle")}
        subTitle={description}
        extra={extra}
      />
    );
  }

  // success
  if (children) return <>{children}</>;
  return (
    <Result
      status="success"
      title={title ?? t("stateView.successTitle")}
      subTitle={description}
      extra={extra}
    />
  );
}
