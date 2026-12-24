import { useCallback, useMemo, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { App } from "antd";
import { useTranslation } from "react-i18next";
import {
  createDsarRequest,
  downloadDsarExport,
  getDsarRequest,
  listDsarRequests,
  listOverdueDsarRequests,
  reviewDsarErasure,
  transitionDsarRequest,
  type CreateDsarInput,
  type DsarRequest,
  type DsarState,
  type EraseScope,
  type ReviewErasureInput,
} from "@/shared/api/privacy";
import { buildTransitionInput, filterDsarRows, type DsarClientFilters } from "./dsar-model";

const DSAR_QUERY_ROOT = ["privacy", "dsar"] as const;
const DEFAULT_PAGE_SIZE = 10;

export type DsarConsoleMode = "paged" | "overdue";

/**
 * Controller for the single-route DSAR console: list/filter/pagination,
 * create modal, detail drawer, state transitions + rejection, cooling-aware
 * actions, NDJSON export and the erase double-track review.
 *
 * The view (`DsarListPage.tsx` + modal/drawer components) stays declarative;
 * all server state and mutation orchestration lives here.
 */
export function useDsarConsoleController() {
  const { t } = useTranslation("common");
  const { message } = App.useApp();
  const queryClient = useQueryClient();

  const [mode, setMode] = useState<DsarConsoleMode>("paged");
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(DEFAULT_PAGE_SIZE);
  const [filters, setFilters] = useState<DsarClientFilters>({});

  const [createOpen, setCreateOpen] = useState(false);
  const [detailOpen, setDetailOpen] = useState(false);
  const [selectedId, setSelectedId] = useState<string | null>(null);
  const [rejectOpen, setRejectOpen] = useState(false);
  const [eraseOpen, setEraseOpen] = useState(false);
  const [eraseResult, setEraseResult] = useState<EraseScope | null>(null);

  const listQuery = useQuery({
    queryKey: [...DSAR_QUERY_ROOT, "list", page, pageSize],
    queryFn: () => listDsarRequests({ page, pageSize }),
    enabled: mode === "paged",
  });

  const overdueQuery = useQuery({
    queryKey: [...DSAR_QUERY_ROOT, "overdue", 100],
    queryFn: () => listOverdueDsarRequests(100),
    enabled: mode === "overdue",
  });

  const detailQuery = useQuery({
    queryKey: [...DSAR_QUERY_ROOT, "detail", selectedId],
    queryFn: () => getDsarRequest(selectedId as string),
    enabled: detailOpen && selectedId !== null,
  });

  const invalidateDsar = useCallback(() => {
    void queryClient.invalidateQueries({ queryKey: [...DSAR_QUERY_ROOT] });
  }, [queryClient]);

  const reportError = useCallback(
    (error: unknown) => {
      message.error(error instanceof Error ? error.message : t("privacy.message.actionFailed"));
    },
    [message, t],
  );

  const createMutation = useMutation({
    mutationFn: (input: CreateDsarInput) => createDsarRequest(input),
    onSuccess: (created) => {
      message.success(t("privacy.message.createSuccess"));
      setCreateOpen(false);
      invalidateDsar();
      setSelectedId(created.id);
      setDetailOpen(true);
    },
    onError: reportError,
  });

  const transitionMutation = useMutation({
    mutationFn: (vars: { dsar: DsarRequest; target: DsarState; reason?: string }) =>
      transitionDsarRequest(
        vars.dsar.id,
        buildTransitionInput(vars.dsar, vars.target, vars.reason),
      ),
    onSuccess: (_updated, vars) => {
      message.success(t("privacy.message.transitionSuccess"));
      if (vars.target === "rejected") setRejectOpen(false);
      invalidateDsar();
    },
    onError: reportError,
  });

  const eraseMutation = useMutation({
    mutationFn: (vars: { id: string; input: ReviewErasureInput }) =>
      reviewDsarErasure(vars.id, vars.input),
    onSuccess: (scope) => {
      setEraseResult(scope);
      message.success(t("privacy.message.eraseReviewSuccess"));
      invalidateDsar();
    },
    onError: reportError,
  });

  const exportMutation = useMutation({
    mutationFn: (dsar: DsarRequest) => downloadDsarExport(dsar.id),
    onSuccess: (receipt) => {
      message.success(
        t("privacy.message.exportSuccess", {
          filename: receipt.filename,
          count: receipt.recordCount ?? 0,
        }),
      );
    },
    onError: reportError,
  });

  const rows = useMemo(() => {
    const source = mode === "paged" ? (listQuery.data?.items ?? []) : (overdueQuery.data ?? []);
    return filterDsarRows(source, filters);
  }, [mode, listQuery.data, overdueQuery.data, filters]);

  const total = mode === "paged" ? (listQuery.data?.page.total ?? 0) : rows.length;
  const loading = mode === "paged" ? listQuery.isFetching : overdueQuery.isFetching;
  // GAP-PE-06/J-24：列表查询失败必须呈现可重试的错误状态，而不是让 Table
  // 静默落入空态（空态只代表“确实没有数据”）。
  const activeError = mode === "paged" ? listQuery.error : overdueQuery.error;
  const refetchActive = useCallback(() => {
    if (mode === "paged") void listQuery.refetch();
    else void overdueQuery.refetch();
  }, [mode, listQuery, overdueQuery]);

  const openDetail = useCallback((id: string) => {
    setSelectedId(id);
    setDetailOpen(true);
  }, []);

  const closeDetail = useCallback(() => {
    setDetailOpen(false);
    setRejectOpen(false);
    setEraseOpen(false);
    setEraseResult(null);
  }, []);

  const submitTransition = useCallback(
    (dsar: DsarRequest, target: DsarState, reason?: string) => {
      transitionMutation.mutate({ dsar, target, reason });
    },
    [transitionMutation],
  );

  const submitReject = useCallback(
    (reason: string) => {
      const dsar = detailQuery.data;
      if (!dsar) return;
      transitionMutation.mutate({ dsar, target: "rejected", reason });
    },
    [detailQuery.data, transitionMutation],
  );

  const openEraseReview = useCallback(() => {
    setEraseResult(null);
    setEraseOpen(true);
  }, []);

  const closeEraseReview = useCallback(() => {
    setEraseOpen(false);
    setEraseResult(null);
  }, []);

  const submitEraseReview = useCallback(
    (input: ReviewErasureInput) => {
      const dsar = detailQuery.data;
      if (!dsar) return;
      eraseMutation.mutate({ id: dsar.id, input });
    },
    [detailQuery.data, eraseMutation],
  );

  const exportDsar = useCallback(
    (dsar: DsarRequest) => {
      exportMutation.mutate(dsar);
    },
    [exportMutation],
  );

  const resetFilters = useCallback(() => setFilters({}), []);

  return {
    // data
    rows,
    total,
    loading,
    activeError,
    refetchActive,
    mode,
    page,
    pageSize,
    filters,
    detail: detailQuery.data,
    detailLoading: detailQuery.isFetching,
    // ui state
    createOpen,
    detailOpen,
    selectedId,
    rejectOpen,
    eraseOpen,
    eraseResult,
    // mutations
    createMutation,
    transitionMutation,
    eraseMutation,
    exportMutation,
    // actions
    setMode,
    setPage,
    setPageSize,
    setFilters,
    resetFilters,
    setCreateOpen,
    openDetail,
    closeDetail,
    setRejectOpen,
    submitTransition,
    submitReject,
    openEraseReview,
    closeEraseReview,
    submitEraseReview,
    exportDsar,
  };
}

export type DsarConsoleController = ReturnType<typeof useDsarConsoleController>;
