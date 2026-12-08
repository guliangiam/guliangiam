import { App } from "antd";
import { t } from "i18next";
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { useLocation, useNavigationType, useSearchParams } from "react-router-dom";
import { useDebounce } from "./useDebounce";
import { serverErrorMessage } from "@/shared/lib/server-error";
import {
  useMutation,
  useQuery,
  useQueryClient,
  type UseMutationOptions,
  type UseQueryResult,
} from "@tanstack/react-query";

// ─────────────────────────────────────────────────────────────────────
// useCrudList — CRUD 列表页 boilerplate 消除 hook
//
// 封装的职责：
//   · pagination state + search state + filter state
//   · useQuery + queryKey 构造
//   · deleteMutation + bulkDeleteMutation
//   · onSearch / onFilterChange / onPaginationChange / onSortChange handlers
//
// 留给页面 config 的部分：
//   · queryKey 构造器（依赖页面的具体业务 key）
//   · paginated API 调用（不同页面函数签名不同）
//   · delete API（不同页面 delete 的参数不同：id / name / key）
//   · 初始 filters / enabled 条件
//   · 成功消息、invalidate 键
//
// 设计原则：hook 提供默认实现，页面通过 config 覆盖。
//          hook 返回的 query/pagination/search/handlers 直接喂给 ResourceListCard。
// ─────────────────────────────────────────────────────────────────────

// Page 传入的分页查询函数签名（通用）
export type PaginatedFn<TItem, TParams> = (
  params: TParams,
) => Promise<{ items: TItem[]; total: number }>;

/**
 * 批量删除结果。默认实现逐条调用 deleteFn，用 allSettled 汇总成功/失败，
 * 单条失败不会中断其余行，也不会把成功的部分回滚成"全部失败"。
 */
export type BulkDeleteSummary = {
  total: number;
  succeeded: number;
  failed: number;
  /** 删除失败的行 key —— 保留在选中集合里，便于用户重试。 */
  failedKeys: string[];
};

export type BulkDeleteRequest<TDeleteKey> =
  | TDeleteKey[]
  | {
      keys: TDeleteKey[];
      bulkDeleteKeyToSelectionKey?: (key: TDeleteKey) => string | undefined;
    };

type BulkDeleteContext = {
  listContextKey: string;
  generation: number;
  selectionVersion: number;
  mutationVersion: number;
};

function defaultDeleteSelectionKey(key: unknown): string {
  return typeof key === "object" && key !== null && "id" in key
    ? String((key as { id: unknown }).id)
    : String(key);
}

/** 批量删除的并发批次大小：限制同时在途的 DELETE 请求数。 */
const BULK_DELETE_BATCH_SIZE = 10;

// 基础分页参数（多数页面通用）
export type BasicListParams = {
  page: number;
  pageSize: number;
  search?: string;
  filters?: Record<string, string>;
};

export type CrudListConfig<TItem, TParams, TDeleteKey> = {
  // ── 数据源（二选一） ──
  // queryKey 构造器，接收当前 search/pagination/filters，返回 query key 数组
  buildQueryKey: (p: TParams) => readonly unknown[];
  // 分页查询 API（返回 { items, total }）—— server mode
  paginatedFn?: PaginatedFn<TItem, TParams>;
  // 非分页查询 API（返回 TItem[] 全量数组）—— client mode
  // ResourceListCard 不传 serverPagination 时自动用客户端搜索+分页+Table sort/filter
  listFn?: (params: TParams) => Promise<TItem[]>;
  // 自动刷新间隔（毫秒）。只读列表常用（如 AI-gateway health 30s 刷新）
  refetchInterval?: number;
  // 从 query 结果中取 total 的回调（有的 API 直接返回，有的要从 headers）
  extractTotal?: (result: { items: TItem[]; total: number }) => number;
  // query enabled 条件（依赖 session 是否就绪等）
  enabled?: boolean;

  // ── 参数构造 ──
  // 把 hook 维护的 state 转换成 API 参数
  buildParams: (p: {
    page: number;
    pageSize: number;
    search: string;
    filters: Record<string, string>;
    sortField?: string;
    sortOrder?: "ascend" | "descend";
  }) => TParams;
  // 初始参数（例如 organizationId 来自 session）
  extraParams?: () => Partial<TParams>;

  // ── 删除 ──
  // 单个删除 API
  deleteFn?: (key: TDeleteKey) => Promise<unknown>;
  // 删除成功后 invalidate 的 query key（数组）。
  // 内层为 readonly：TanStack Query 的 queryKey 本身就是 readonly 元组
  // （`queryKeys.*.all` 由 `as const` 产出），可变类型会把它们全部拒之门外。
  invalidateKeysOnDelete?: readonly (readonly unknown[])[];
  // 单个删除 mutation options（可覆盖 onError 等）
  deleteMutationOptions?: UseMutationOptions<unknown, Error, TDeleteKey>;
  // 批量删除是否用 Promise.all（默认 true），false 则调 deleteFn 逐个
  bulkDeleteSerial?: boolean;
  // 完全自定义批量删除实现（覆盖 bulkDeleteSerial / deleteFn 默认行为）
  // 用于需要 BATCH_SIZE + Promise.allSettled + 进度回调的场景
  bulkDeleteFn?: (keys: TDeleteKey[]) => Promise<BulkDeleteSummary>;
  // 批量删除进度回调（配合 bulkDeleteFn 自定义实现使用）
  // called with (done, total) after each batch
  onBulkDeleteProgress?: (done: number, total: number) => void;

  // ── UI 反馈 ──
  // 删除成功 toast（通常 message.success(t("deleteSuccess"))）
  onDeleteSuccess?: () => void;
  onDeleteError?: (err: Error) => void;

  // ── 初始 state ──
  initialPageSize?: number;
  /** 初始筛选值（例如从 URL ?category= 深链预置）。 */
  initialFilters?: Record<string, string>;
  defaultSortField?: string;
  defaultSortOrder?: "ascend" | "descend";
  /** API field names accepted from URL sorting; include every sortable column. */
  allowedSortFields?: readonly string[];
  /** URL filter vocabulary. Missing configuration rejects every URL filter. */
  allowedFilterValues?: Record<string, readonly string[] | true>;
  /** Cleans dependent filter combinations only when restoring list state from the URL. */
  validateUrlFilters?: (filters: Record<string, string>) => Record<string, string>;
};

export type CrudListResult<TItem, TDeleteKey> = {
  query: UseQueryResult<TItem[], Error>;
  locationKey: string;
  navigationType: "POP" | "PUSH" | "REPLACE";
  pagination: { page: number; pageSize: number; total: number };
  search: string;
  filters: Record<string, string>;
  sortField?: string;
  sortOrder?: "ascend" | "descend";
  /** Fields accepted by server-side sorting; comparator-only fields stay local. */
  allowedSortFields: readonly string[];
  selectedKeys: string[];
  setSelectedKeys: (keys: string[]) => void;
  setSearch: (v: string) => void;
  setFilters: (v: Record<string, string>) => void;
  setSortField: (v?: string) => void;
  setSortOrder: (v?: "ascend" | "descend") => void;
  deleteMutation: ReturnType<typeof useMutation<unknown, Error, TDeleteKey>>;
  bulkDeleteMutation: ReturnType<
    typeof useMutation<BulkDeleteSummary, Error, BulkDeleteRequest<TDeleteKey>, BulkDeleteContext>
  >;
  /** true 表示列表具备批量删除能力（deleteFn 或 bulkDeleteFn 至少一个）。 */
  hasBulkDelete: boolean;
  /** true 表示非分页 listFn 模式——ResourceListCard 应传 client mode（无 serverPagination） */
  isClientMode: boolean;
  // serverPagination 只在分页模式下有效
  serverPagination: {
    page: number;
    pageSize: number;
    total: number;
    onChange: (page: number, pageSize: number) => void;
  };
  onSearch: (value: string) => void;
  onFilterChange: (filters: Record<string, string>) => void;
  onSortChange: (field: string | undefined, order: "ascend" | "descend" | null) => void;
  refetch: () => void;
};

type UrlListState = {
  page: number;
  pageSize: number;
  search: string;
  filters: Record<string, string>;
  sortField?: string;
  sortOrder?: "ascend" | "descend";
};

type UrlListDefaults = {
  pageSize: number;
  filters: Record<string, string>;
  sortField?: string;
  sortOrder?: "ascend" | "descend";
  allowedSortFields?: ReadonlySet<string>;
  allowedFilterValues?: Record<string, readonly string[] | true>;
  validateUrlFilters?: (filters: Record<string, string>) => Record<string, string>;
};

function readUrlListState(
  params: URLSearchParams,
  defaults: UrlListDefaults,
  options: { filters?: Record<string, string>; validateFilters?: boolean } = {},
): UrlListState {
  const page = Number(params.get("page"));
  const pageSize = Number(params.get("pageSize"));
  const filterEntries = Array.from(params).filter(([key, value]) => {
    if (!key.startsWith("filter.") || key.length <= 7 || value === "" || value.length > 256) {
      return false;
    }
    if (!defaults.allowedFilterValues) return true;
    const filterKey = key.slice(7);
    if (!Object.prototype.hasOwnProperty.call(defaults.allowedFilterValues, filterKey))
      return false;
    const allowed = defaults.allowedFilterValues[filterKey];
    return allowed === true || allowed.includes(value);
  });
  const filters =
    options.filters ??
    Object.fromEntries([
      ...(params.has("filters") ? [] : Object.entries(defaults.filters)),
      ...filterEntries.map(([key, value]) => [key.slice(7), value]),
    ]);
  const validatedFilters =
    options.validateFilters === false || options.filters
      ? filters
      : (defaults.validateUrlFilters?.(filters) ?? filters);

  let sortField = defaults.sortField;
  let sortOrder = defaults.sortField ? defaults.sortOrder : undefined;
  if (params.has("sortBy")) {
    const field = params.get("sortBy") ?? "";
    const order = params.get("sortOrder");
    const validField =
      field.length > 0 &&
      field.length <= 128 &&
      (!defaults.allowedSortFields || defaults.allowedSortFields.has(field));
    if (field === "" && (order === null || order === "")) {
      sortField = undefined;
      sortOrder = undefined;
    } else if (validField && (order === "asc" || order === "desc")) {
      sortField = field;
      sortOrder = order === "asc" ? "ascend" : "descend";
    } else {
      sortField = defaults.sortField;
      sortOrder = defaults.sortField ? defaults.sortOrder : undefined;
    }
  }

  return {
    page: Number.isSafeInteger(page) && page > 0 && page <= 1_000_000 ? page : 1,
    pageSize:
      Number.isSafeInteger(pageSize) && pageSize > 0 && pageSize <= 100
        ? pageSize
        : defaults.pageSize,
    search: params.get("keyword") ?? "",
    filters: validatedFilters,
    sortField,
    sortOrder,
  };
}

function writeUrlListState(
  params: URLSearchParams,
  state: UrlListState,
  defaults: UrlListDefaults,
): URLSearchParams {
  const next = new URLSearchParams(params);
  for (const key of Array.from(next.keys())) {
    if (key === "filters" || key.startsWith("filter.")) next.delete(key);
  }

  if (state.page === 1) next.delete("page");
  else next.set("page", String(state.page));
  if (state.pageSize === defaults.pageSize) next.delete("pageSize");
  else next.set("pageSize", String(state.pageSize));
  if (state.search) next.set("keyword", state.search);
  else next.delete("keyword");

  const filters = Object.entries(state.filters)
    .filter(([, value]) => value !== "")
    .sort(([left], [right]) => left.localeCompare(right));
  const defaultFilters = Object.entries(defaults.filters).sort(([left], [right]) =>
    left.localeCompare(right),
  );
  if (JSON.stringify(filters) !== JSON.stringify(defaultFilters)) {
    next.set("filters", "");
    for (const [key, value] of filters) next.set(`filter.${key}`, value);
  }

  const isDefaultSort =
    state.sortField === defaults.sortField && state.sortOrder === defaults.sortOrder;
  if (isDefaultSort) {
    next.delete("sortBy");
    next.delete("sortOrder");
  } else {
    next.set("sortBy", state.sortField ?? "");
    if (state.sortField && state.sortOrder) {
      next.set("sortOrder", state.sortOrder === "ascend" ? "asc" : "desc");
    } else {
      next.delete("sortOrder");
    }
  }
  return next;
}

export function useCrudList<TItem, TParams, TDeleteKey>(
  config: CrudListConfig<TItem, TParams, TDeleteKey>,
): CrudListResult<TItem, TDeleteKey> {
  const queryClient = useQueryClient();
  const { message } = App.useApp();
  const initialPageSize = config.initialPageSize ?? 50;
  const defaultSortField = config.defaultSortField;
  const defaultSortOrder = config.defaultSortOrder ?? "descend";

  const [searchParams, setSearchParams] = useSearchParams();
  const location = useLocation();
  const navigationType = useNavigationType();
  const pendingSearchParams = useRef<{
    locationKey: string;
    params: URLSearchParams;
    replace: boolean;
    localFilters?: Record<string, string>;
  } | null>(null);
  // UI-authored filters stay untouched for their current history entry; the same
  // URL is combination-validated again when restored from browser history.
  const [localUrlFilterState, setLocalUrlFilterState] = useState<{
    search: string;
    locationKey?: string;
    filters: Record<string, string>;
  } | null>(null);
  const urlFlushPending = useRef(false);
  const selectionVersionRef = useRef(0);
  const bulkDeleteVersionRef = useRef(0);

  const isClientMode = !!config.listFn;
  const urlDefaults = useMemo<UrlListDefaults>(
    () => ({
      pageSize: initialPageSize,
      filters: config.initialFilters ?? {},
      sortField: defaultSortField,
      sortOrder: defaultSortField ? defaultSortOrder : undefined,
      allowedSortFields: config.allowedSortFields ? new Set(config.allowedSortFields) : new Set(),
      allowedFilterValues: config.allowedFilterValues ?? {},
      validateUrlFilters: config.validateUrlFilters,
    }),
    [
      initialPageSize,
      config.initialFilters,
      defaultSortField,
      defaultSortOrder,
      config.allowedSortFields,
      config.allowedFilterValues,
      config.validateUrlFilters,
    ],
  );
  const currentUrlSearch = searchParams.toString();
  useEffect(() => {
    const pendingUrl = pendingSearchParams.current;
    if (
      pendingUrl &&
      (pendingUrl.locationKey !== location.key || pendingUrl.params.toString() === currentUrlSearch)
    ) {
      pendingSearchParams.current = null;
    }
  }, [currentUrlSearch, location.key]);
  if (
    localUrlFilterState &&
    !localUrlFilterState.locationKey &&
    localUrlFilterState.search === currentUrlSearch
  ) {
    setLocalUrlFilterState({ ...localUrlFilterState, locationKey: location.key });
  } else if (
    localUrlFilterState?.locationKey &&
    (localUrlFilterState.locationKey !== location.key ||
      localUrlFilterState.search !== currentUrlSearch)
  ) {
    setLocalUrlFilterState(null);
  }
  const localFilterOverride =
    localUrlFilterState?.search === currentUrlSearch &&
    (!localUrlFilterState.locationKey || localUrlFilterState.locationKey === location.key)
      ? localUrlFilterState.filters
      : undefined;
  const urlState = useMemo(
    () =>
      isClientMode
        ? undefined
        : readUrlListState(searchParams, urlDefaults, {
            filters: localFilterOverride,
            validateFilters: localFilterOverride === undefined,
          }),
    [isClientMode, searchParams, urlDefaults, localFilterOverride],
  );

  const [localPagination, setLocalPagination] = useState({
    page: 1,
    pageSize: initialPageSize,
    total: 0,
  });
  const [localSearch, setLocalSearch] = useState("");
  const [localFilters, setLocalFilters] = useState<Record<string, string>>(
    config.initialFilters ?? {},
  );
  const [localSortField, setLocalSortField] = useState<string | undefined>(defaultSortField);
  const [localSortOrder, setLocalSortOrder] = useState<"ascend" | "descend" | undefined>(
    defaultSortField ? defaultSortOrder : undefined,
  );
  const pagination = isClientMode
    ? localPagination
    : { page: urlState!.page, pageSize: urlState!.pageSize };
  const search = isClientMode ? localSearch : urlState!.search;
  const filters = isClientMode ? localFilters : urlState!.filters;
  const sortField = isClientMode ? localSortField : urlState!.sortField;
  const sortOrder = isClientMode ? localSortOrder : urlState!.sortOrder;

  // Debounce only the request-side search value: the input stays instant while
  // server mode no longer fires one request per keystroke (local mode filters
  // its loaded array in ResourceListCard and is unaffected).
  const debouncedSearch = useDebounce(search, 300);

  // ── Query ──
  const params = config.buildParams({
    page: pagination.page,
    pageSize: pagination.pageSize,
    search: debouncedSearch,
    filters,
    sortField,
    sortOrder,
  });
  const queryKey = config.buildQueryKey(params);

  const listContextKey = JSON.stringify([
    location.key,
    pagination.page,
    pagination.pageSize,
    search,
    filters,
    sortField,
    sortOrder,
    config.extraParams?.(),
    params,
    queryKey,
  ]);
  const [contextGeneration, setContextGeneration] = useState({
    listContextKey,
    generation: 0,
  });
  if (contextGeneration.listContextKey !== listContextKey) {
    setContextGeneration({
      listContextKey,
      generation: contextGeneration.generation + 1,
    });
  }
  const [selection, setSelection] = useState<{
    locationKey: string;
    listContextKey: string;
    keys: string[];
  }>({
    locationKey: location.key,
    listContextKey,
    keys: [],
  });
  if (selection.locationKey !== location.key || selection.listContextKey !== listContextKey) {
    setSelection({ locationKey: location.key, listContextKey, keys: [] });
  }
  const selectedKeys =
    selection.locationKey === location.key && selection.listContextKey === listContextKey
      ? selection.keys
      : [];
  const setSelectedKeys = useCallback(
    (keys: string[]) => {
      selectionVersionRef.current += 1;
      setSelection({ locationKey: location.key, listContextKey, keys });
    },
    [location.key, listContextKey],
  );

  const updateUrlState = useCallback(
    (patch: Partial<UrlListState>, options?: { replace?: boolean }) => {
      const queuedUrl = pendingSearchParams.current;
      const base = queuedUrl?.locationKey === location.key ? queuedUrl.params : searchParams;
      const carriedFilters =
        queuedUrl?.locationKey === location.key
          ? queuedUrl.localFilters
          : localUrlFilterState?.locationKey === location.key
            ? localUrlFilterState.filters
            : undefined;
      const next = writeUrlListState(
        base,
        {
          ...readUrlListState(base, urlDefaults, {
            filters: carriedFilters,
            validateFilters: carriedFilters === undefined && patch.filters === undefined,
          }),
          ...patch,
        },
        urlDefaults,
      );
      const nextFilters = patch.filters ?? carriedFilters;
      if (nextFilters) {
        setLocalUrlFilterState({ search: next.toString(), filters: nextFilters });
      }
      const replace = options?.replace ?? queuedUrl?.replace ?? false;
      const continuesUpdate = urlFlushPending.current;
      pendingSearchParams.current = {
        locationKey: location.key,
        params: next,
        replace,
        ...(nextFilters ? { localFilters: nextFilters } : {}),
      };
      setSearchParams(next, { replace: continuesUpdate ? true : replace });
      if (!continuesUpdate) {
        urlFlushPending.current = true;
        queueMicrotask(() => {
          urlFlushPending.current = false;
        });
      }
    },
    [setSearchParams, searchParams, urlDefaults, location.key, localUrlFilterState],
  );

  const setSearch = useCallback(
    (value: string) => {
      setSelectedKeys([]);
      if (isClientMode) setLocalSearch(value);
      else updateUrlState({ search: value }, { replace: true });
    },
    [isClientMode, setSelectedKeys, updateUrlState],
  );
  const setFilters = useCallback(
    (value: Record<string, string>) => {
      setSelectedKeys([]);
      if (isClientMode) setLocalFilters(value);
      else updateUrlState({ filters: value });
    },
    [isClientMode, setSelectedKeys, updateUrlState],
  );
  const setSortField = useCallback(
    (value?: string) => {
      if (!isClientMode && value !== undefined && !urlDefaults.allowedSortFields!.has(value)) {
        return;
      }
      setSelectedKeys([]);
      const nextOrder =
        value && !sortOrder ? (defaultSortField ? defaultSortOrder : undefined) : sortOrder;
      if (isClientMode) {
        setLocalSortField(value);
        setLocalSortOrder(nextOrder);
      } else {
        updateUrlState({ sortField: value, sortOrder: nextOrder });
      }
    },
    [
      isClientMode,
      setSelectedKeys,
      updateUrlState,
      sortOrder,
      defaultSortField,
      defaultSortOrder,
      urlDefaults.allowedSortFields,
    ],
  );
  const setSortOrder = useCallback(
    (value?: "ascend" | "descend") => {
      if (
        !isClientMode &&
        value !== undefined &&
        sortField !== undefined &&
        !urlDefaults.allowedSortFields!.has(sortField)
      ) {
        return;
      }
      setSelectedKeys([]);
      if (isClientMode) {
        setLocalSortOrder(value);
        if (!value) setLocalSortField(undefined);
      } else {
        updateUrlState({ sortOrder: value, ...(!value ? { sortField: undefined } : {}) });
      }
    },
    [isClientMode, setSelectedKeys, updateUrlState, sortField, urlDefaults.allowedSortFields],
  );

  // ── Query ──
  const query = useQuery({
    queryKey,
    queryFn: async () => {
      if (isClientMode) {
        // listFn 返回全量 TItem[]，total = 数组长度
        const items = await config.listFn!(params);
        return { items, total: items.length };
      }
      if (!config.paginatedFn) throw new Error("paginatedFn or listFn must be provided");
      const result = await config.paginatedFn(params);
      const total = config.extractTotal ? config.extractTotal(result) : result.total;
      return { items: result.items, total };
    },
    enabled: config.enabled !== false,
    refetchInterval: config.refetchInterval,
  });

  // total is derived from the query result instead of mirrored into local state:
  // a setState-in-effect for pagination caused an extra render on every fetch.
  const total = query.data?.total ?? 0;

  // Shape query for ResourceListCard consumption — expects data = TItem[] not { items, total }
  const listQuery = query.data
    ? ({ ...query, data: query.data.items } as unknown as UseQueryResult<TItem[], Error>)
    : (query as unknown as UseQueryResult<TItem[], Error>);

  // ── Delete mutations ──
  const invalidateOnDelete = useCallback(() => {
    if (config.invalidateKeysOnDelete) {
      for (const key of config.invalidateKeysOnDelete) {
        queryClient.invalidateQueries({ queryKey: key });
      }
    }
  }, [config.invalidateKeysOnDelete, queryClient]);

  const defaultOnDeleteError = (err: unknown) =>
    message.error(serverErrorMessage(err, t, "common:deleteFailed"));

  const deleteMutation = useMutation({
    mutationFn: async (key: TDeleteKey) => {
      if (!config.deleteFn) throw new Error("deleteFn not provided");
      return config.deleteFn(key);
    },
    onSuccess: () => {
      invalidateOnDelete();
      config.onDeleteSuccess?.();
    },
    onError: (err) => {
      // 优先用页面传入的 onDeleteError，否则用默认兜底 toast
      if (config.onDeleteError) {
        config.onDeleteError(err);
      } else if (!config.deleteMutationOptions?.onError) {
        defaultOnDeleteError(err);
      }
    },
    ...config.deleteMutationOptions,
  });

  const bulkDeleteMutation = useMutation<
    BulkDeleteSummary,
    Error,
    BulkDeleteRequest<TDeleteKey>,
    BulkDeleteContext
  >({
    mutationFn: async (request) => {
      const keys = Array.isArray(request) ? request : request.keys;
      // 1) 完全自定义实现（覆盖一切）
      if (config.bulkDeleteFn) {
        return config.bulkDeleteFn(keys);
      }
      if (!config.deleteFn) throw new Error("deleteFn or bulkDeleteFn not provided");
      // 2) 默认：分批并发（限制在途请求数），allSettled 汇总，单条失败不阻断其余行
      let succeeded = 0;
      const failedDeleteKeys: TDeleteKey[] = [];
      for (let i = 0; i < keys.length; i += BULK_DELETE_BATCH_SIZE) {
        const batch = keys.slice(i, i + BULK_DELETE_BATCH_SIZE);
        const results = await Promise.allSettled(batch.map((key) => config.deleteFn!(key)));
        results.forEach((result, index) => {
          if (result.status === "fulfilled") {
            succeeded += 1;
          } else {
            const key = batch[index];
            failedDeleteKeys.push(key);
          }
        });
        if (config.onBulkDeleteProgress) {
          config.onBulkDeleteProgress(
            Math.min(i + BULK_DELETE_BATCH_SIZE, keys.length),
            keys.length,
          );
        }
      }
      const toSelectionKey = Array.isArray(request)
        ? undefined
        : request.bulkDeleteKeyToSelectionKey;
      const summary: BulkDeleteSummary = {
        total: keys.length,
        succeeded,
        failed: failedDeleteKeys.length,
        failedKeys: failedDeleteKeys.map(
          (key) => toSelectionKey?.(key) ?? defaultDeleteSelectionKey(key),
        ),
      };
      return summary;
    },
    onMutate: () => {
      const mutationVersion = ++bulkDeleteVersionRef.current;
      return {
        listContextKey,
        generation: contextGeneration.generation,
        selectionVersion: selectionVersionRef.current,
        mutationVersion,
      };
    },
    onSuccess: (summary, _keys, context) => {
      invalidateOnDelete();
      if (
        context.listContextKey !== contextGeneration.listContextKey ||
        context.generation !== contextGeneration.generation ||
        context.selectionVersion !== selectionVersionRef.current ||
        context.mutationVersion !== bulkDeleteVersionRef.current
      ) {
        return;
      }
      // 失败行保留选中，便于用户直接重试；全部成功才清空。
      setSelectedKeys(summary.failedKeys);
    },
    onError: (err) => {
      if (config.onDeleteError) {
        config.onDeleteError(err);
      } else {
        defaultOnDeleteError(err);
      }
    },
  });

  // ── Handlers ──
  // 选择是"当前视图内"的：换页/搜索/筛选/排序后旧 key 可能已不在结果集里，
  // 继续携带会让批量动作作用到用户看不见的行，因此统一清空。
  const handleSearch = useCallback(
    (value: string) => {
      setSelectedKeys([]);
      if (isClientMode) {
        setLocalSearch(value);
        setLocalPagination((prev) => ({ ...prev, page: 1 }));
      } else {
        updateUrlState({ search: value, page: 1 });
      }
    },
    [isClientMode, setSelectedKeys, updateUrlState],
  );

  const handleFilterChange = useCallback(
    (next: Record<string, string>) => {
      setSelectedKeys([]);
      if (isClientMode) {
        setLocalFilters(next);
        setLocalPagination((prev) => ({ ...prev, page: 1 }));
      } else {
        updateUrlState({ filters: next, page: 1 });
      }
    },
    [isClientMode, setSelectedKeys, updateUrlState],
  );

  const handlePaginationChange = useCallback(
    (page: number, pageSize: number) => {
      setSelectedKeys([]);
      if (isClientMode) setLocalPagination((prev) => ({ ...prev, page, pageSize }));
      else updateUrlState({ page, pageSize });
    },
    [isClientMode, setSelectedKeys, updateUrlState],
  );

  const handleSortChange = useCallback(
    (field: string | undefined, order: "ascend" | "descend" | null) => {
      if (!isClientMode && field !== undefined && !urlDefaults.allowedSortFields!.has(field)) {
        return;
      }
      setSelectedKeys([]);
      if (isClientMode) {
        setLocalSortField(field);
        setLocalSortOrder(order ?? undefined);
        setLocalPagination((prev) => ({ ...prev, page: 1 }));
      } else {
        updateUrlState({ sortField: field, sortOrder: order ?? undefined, page: 1 });
      }
    },
    [isClientMode, setSelectedKeys, updateUrlState, urlDefaults.allowedSortFields],
  );

  return {
    query: listQuery,
    locationKey: location.key,
    navigationType,
    pagination: { ...pagination, total },
    search,
    filters,
    sortField,
    sortOrder,
    allowedSortFields: config.allowedSortFields ?? [],
    selectedKeys,
    setSelectedKeys,
    setSearch,
    setFilters,
    setSortField,
    setSortOrder,
    deleteMutation,
    bulkDeleteMutation,
    hasBulkDelete: Boolean(config.deleteFn || config.bulkDeleteFn),
    isClientMode,
    serverPagination: {
      page: pagination.page,
      pageSize: pagination.pageSize,
      total,
      onChange: handlePaginationChange,
    },
    onSearch: handleSearch,
    onFilterChange: handleFilterChange,
    onSortChange: handleSortChange,
    // invalidateQueries 触发所有订阅同 queryKey 的 observer 重新 fetch，
    // 而 query.refetch() 只刷新当前 observer（会漏掉 ProviderDetailPage 等跨页面订阅）
    refetch: () => queryClient.invalidateQueries({ queryKey }),
  };
}
