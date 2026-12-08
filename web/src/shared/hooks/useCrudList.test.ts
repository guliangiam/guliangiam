import { afterEach, describe, expect, it, vi } from "vitest";
import { act, fireEvent, render, renderHook, screen, waitFor } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { createElement, type ReactNode } from "react";
import {
  createMemoryRouter,
  MemoryRouter,
  RouterProvider,
  useNavigate,
  useLocation,
} from "react-router-dom";
import { HttpError } from "@/shared/api/http";
import { useCrudList, type BulkDeleteSummary } from "./useCrudList";

const messageError = vi.hoisted(() => vi.fn<(...args: unknown[]) => unknown>());

vi.mock("antd", () => ({
  App: { useApp: () => ({ message: { error: messageError } }) },
  message: { error: messageError },
}));

vi.mock("i18next", () => ({
  t: (key: string) => key,
}));

afterEach(() => {
  messageError.mockReset();
});

function makeWrapper(initialEntry = "/") {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  const navigation: { navigate?: (delta: number) => void; search?: string; keys: string[] } = {
    keys: [],
  };
  const RouterState = ({ children }: { children: ReactNode }) => {
    const navigate = useNavigate();
    const location = useLocation();
    navigation.navigate = (delta) => {
      void navigate(delta);
    };
    navigation.search = location.search;
    if (!navigation.keys.includes(location.key)) navigation.keys.push(location.key);
    return children;
  };
  const Wrapper = ({ children }: { children: ReactNode }) =>
    createElement(
      QueryClientProvider,
      { client },
      createElement(
        MemoryRouter,
        { initialEntries: [initialEntry] },
        createElement(RouterState, null, children),
      ),
    );
  return { Wrapper, navigation };
}

const BASE_CONFIG = {
  buildQueryKey: () => ["test", "list"] as const,
  buildParams: () => ({}),
  listFn: async () => [] as Array<{ id: string }>,
  enabled: false,
};

function renderList<TDeleteKey = string>(config: Record<string, unknown>, initialEntry = "/") {
  const { Wrapper, navigation } = makeWrapper(initialEntry);
  const hook = renderHook(() => useCrudList<{ id: string }, unknown, TDeleteKey>(config as never), {
    wrapper: Wrapper,
  });
  return { ...hook, navigation };
}

describe("useCrudList bulk delete", () => {
  it("reports hasBulkDelete=false when no delete function is configured", () => {
    const { result } = renderList(BASE_CONFIG);
    expect(result.current.hasBulkDelete).toBe(false);
  });

  it("reports hasBulkDelete=true when deleteFn is configured", () => {
    const { result } = renderList({ ...BASE_CONFIG, deleteFn: async () => undefined });
    expect(result.current.hasBulkDelete).toBe(true);
  });

  it("aggregates per-row failures instead of aborting the whole batch", async () => {
    const deleteFn = vi.fn<(key: string) => Promise<unknown>>(async (key: string) => {
      if (key === "b") throw new Error("conflict");
      return undefined;
    });
    const { result } = renderList({ ...BASE_CONFIG, deleteFn });

    act(() => result.current.setSelectedKeys(["a", "b", "c"]));

    let summary: unknown;
    await act(async () => {
      summary = await result.current.bulkDeleteMutation.mutateAsync(["a", "b", "c"]);
    });

    expect(deleteFn).toHaveBeenCalledTimes(3);
    expect(summary).toEqual({ total: 3, succeeded: 2, failed: 1, failedKeys: ["b"] });
    // 失败行保留选中，供用户直接重试
    await waitFor(() => expect(result.current.selectedKeys).toEqual(["b"]));
  });

  it("maps failed composite delete keys back to their selection keys", async () => {
    const deleteFn = vi.fn<(key: { id: string; organizationId: string }) => Promise<unknown>>(
      async (key) => {
        if (key.id === "group-2") throw new Error("conflict");
      },
    );
    const { result } = renderList<{ id: string; organizationId: string }>({
      ...BASE_CONFIG,
      deleteFn,
    });
    const keys = [
      { id: "group-1", organizationId: "org-1" },
      { id: "group-2", organizationId: "org-2" },
    ];
    act(() => result.current.setSelectedKeys(["org-1/eng", "org-2/ops"]));

    let summary: BulkDeleteSummary | undefined;
    await act(async () => {
      summary = (await result.current.bulkDeleteMutation.mutateAsync({
        keys,
        bulkDeleteKeyToSelectionKey: (key: { id: string; organizationId: string }) =>
          `${key.organizationId}/${key.id === "group-1" ? "eng" : "ops"}`,
      })) as BulkDeleteSummary;
    });

    expect(summary).toEqual({ total: 2, succeeded: 1, failed: 1, failedKeys: ["org-2/ops"] });
    expect(result.current.selectedKeys).toEqual(["org-2/ops"]);
  });

  it("keeps all rows when every delete succeeds and clears the selection", async () => {
    const deleteFn = vi.fn<(key: string) => Promise<unknown>>(async () => undefined);
    const { result } = renderList({ ...BASE_CONFIG, deleteFn });

    act(() => result.current.setSelectedKeys(["a", "b"]));

    await act(async () => {
      await result.current.bulkDeleteMutation.mutateAsync(["a", "b"]);
    });

    await waitFor(() => expect(result.current.selectedKeys).toEqual([]));
  });

  it("caps concurrent deletes by processing selections in batches", async () => {
    let inFlight = 0;
    let peak = 0;
    const deleteFn = vi.fn<(key: string) => Promise<unknown>>(async () => {
      inFlight += 1;
      peak = Math.max(peak, inFlight);
      await new Promise((resolve) => setTimeout(resolve, 1));
      inFlight -= 1;
      return undefined;
    });
    const keys = Array.from({ length: 12 }, (_, index) => `k${index}`);
    const { result } = renderList({ ...BASE_CONFIG, deleteFn });

    await act(async () => {
      await result.current.bulkDeleteMutation.mutateAsync(keys);
    });

    expect(deleteFn).toHaveBeenCalledTimes(12);
    expect(peak).toBeLessThanOrEqual(10);
  });

  it("clears selection when organization identity changes without URL list state", () => {
    const { Wrapper } = makeWrapper("/?organizationId=org-a");
    const { result, rerender } = renderHook(
      ({ organizationId }: { organizationId: string }) =>
        useCrudList<{ id: string }, { organizationId: string }, string>({
          buildQueryKey: (params) => ["test", "organization", params.organizationId],
          buildParams: ({ page, pageSize }) => ({ organizationId, page, pageSize }),
          listFn: async () => [],
          enabled: false,
        }),
      { wrapper: Wrapper, initialProps: { organizationId: "org-a" } },
    );

    act(() => result.current.setSelectedKeys(["row-from-org-a"]));
    rerender({ organizationId: "org-b" });

    expect(result.current.selectedKeys).toEqual([]);
  });

  it("clears selection when extra params or query identity changes", () => {
    const { Wrapper } = makeWrapper();
    const { result, rerender } = renderHook(
      ({ tenantId }: { tenantId: string }) =>
        useCrudList<{ id: string }, Record<string, unknown>, string>({
          buildQueryKey: (params) => ["test", "identity", params.tenantId],
          buildParams: () => ({}),
          extraParams: () => ({ tenantId }),
          listFn: async () => [],
          enabled: false,
        }),
      { wrapper: Wrapper, initialProps: { tenantId: "tenant-a" } },
    );

    act(() => result.current.setSelectedKeys(["row-from-tenant-a"]));
    rerender({ tenantId: "tenant-b" });

    expect(result.current.selectedKeys).toEqual([]);
  });

  it("does not revive an old failed selection after an A to B to A context switch", async () => {
    let finishDelete: ((error: Error) => void) | undefined;
    const deleteFn = vi.fn<(key: string) => Promise<unknown>>((key) =>
      key === "old-a"
        ? new Promise<void>((_resolve, reject) => {
            finishDelete = reject;
          })
        : Promise.resolve(undefined),
    );
    const { Wrapper } = makeWrapper();
    const { result, rerender } = renderHook(
      ({ organizationId }: { organizationId: string }) =>
        useCrudList<{ id: string }, { organizationId: string }, string>({
          buildQueryKey: (params) => ["test", "race", params.organizationId],
          buildParams: () => ({ organizationId }),
          listFn: async () => [],
          deleteFn,
          enabled: false,
        }),
      { wrapper: Wrapper, initialProps: { organizationId: "org-a" } },
    );

    act(() => result.current.setSelectedKeys(["old-a"]));
    let pending: Promise<unknown> | undefined;
    act(() => {
      pending = result.current.bulkDeleteMutation.mutateAsync(["old-a"]);
    });
    await waitFor(() => expect(deleteFn).toHaveBeenCalledWith("old-a"));

    rerender({ organizationId: "org-b" });
    expect(result.current.selectedKeys).toEqual([]);
    rerender({ organizationId: "org-a" });
    act(() => result.current.setSelectedKeys(["current-a"]));

    await act(async () => {
      finishDelete?.(new Error("conflict"));
      await pending;
    });

    expect(result.current.selectedKeys).toEqual(["current-a"]);
  });

  it("does not restore failed selections after the list context changes", async () => {
    let finishDelete: (() => void) | undefined;
    const deleteFn = vi.fn<(key: string) => Promise<unknown>>((key) =>
      key === "a"
        ? new Promise<void>((resolve) => {
            finishDelete = resolve;
          })
        : Promise.reject(new Error("conflict")),
    );
    const { result } = renderList({ ...BASE_CONFIG, deleteFn });

    act(() => result.current.setSelectedKeys(["a", "b"]));
    let pending: Promise<unknown> | undefined;
    act(() => {
      pending = result.current.bulkDeleteMutation.mutateAsync(["a", "b"]);
    });
    await waitFor(() => expect(deleteFn).toHaveBeenCalledTimes(2));
    act(() => result.current.serverPagination.onChange(2, 10));
    expect(result.current.selectedKeys).toEqual([]);

    await act(async () => {
      finishDelete?.();
      await pending;
    });

    expect(result.current.selectedKeys).toEqual([]);
  });

  it("does not overwrite a newer selection when an earlier delete finishes", async () => {
    let finishDelete: (() => void) | undefined;
    const deleteFn = vi.fn<(key: string) => Promise<unknown>>((key) =>
      key === "a"
        ? new Promise<void>((resolve) => {
            finishDelete = resolve;
          })
        : Promise.reject(new Error("conflict")),
    );
    const { result } = renderList({ ...BASE_CONFIG, deleteFn });

    act(() => result.current.setSelectedKeys(["a", "b"]));
    let pending: Promise<unknown> | undefined;
    act(() => {
      pending = result.current.bulkDeleteMutation.mutateAsync(["a", "b"]);
    });
    await waitFor(() => expect(deleteFn).toHaveBeenCalledTimes(2));

    act(() => result.current.setSelectedKeys(["new-selection"]));
    await act(async () => {
      finishDelete?.();
      await pending;
    });

    expect(result.current.selectedKeys).toEqual(["new-selection"]);
  });

  it("keeps only the latest concurrent bulk-delete result", async () => {
    let finishFirst: (() => void) | undefined;
    let calls = 0;
    const deleteFn = vi.fn<(key: string) => Promise<unknown>>(() => {
      calls += 1;
      return calls === 1
        ? new Promise<void>((resolve) => {
            finishFirst = resolve;
          })
        : Promise.reject(new Error("conflict"));
    });
    const { result } = renderList({ ...BASE_CONFIG, deleteFn });

    act(() => result.current.setSelectedKeys(["a"]));
    act(() => {
      result.current.bulkDeleteMutation.mutate(["a"]);
    });
    await waitFor(() => expect(deleteFn).toHaveBeenCalledTimes(1));
    act(() => {
      result.current.bulkDeleteMutation.mutate(["b"]);
    });
    await waitFor(() => expect(result.current.selectedKeys).toEqual(["b"]));

    act(() => finishFirst?.());
    await waitFor(() => expect(result.current.bulkDeleteMutation.isPending).toBe(false));
    expect(result.current.selectedKeys).toEqual(["b"]);
  });

  it("clears the selection when the page or search changes", () => {
    const { result } = renderList({ ...BASE_CONFIG, deleteFn: async () => undefined });

    act(() => result.current.setSelectedKeys(["a", "b"]));
    act(() => result.current.serverPagination.onChange(2, 10));
    expect(result.current.selectedKeys).toEqual([]);

    act(() => result.current.setSelectedKeys(["c"]));
    act(() => result.current.onSearch("alice"));
    expect(result.current.selectedKeys).toEqual([]);
  });
});

describe("useCrudList delete errors", () => {
  it("maps a failing delete to a localized status message instead of backend prose", async () => {
    const deleteFn = vi.fn<(key: string) => Promise<unknown>>(async () => {
      throw new HttpError(503, undefined, "backend prose");
    });
    const { result } = renderList({ ...BASE_CONFIG, deleteFn });

    await act(async () => {
      await result.current.deleteMutation.mutateAsync("a").catch(() => undefined);
    });

    expect(messageError).toHaveBeenCalledTimes(1);
    expect(messageError).toHaveBeenCalledWith("common:serverError.unavailable");
  });
});

describe("useCrudList server pagination", () => {
  it("refetches with the next page when page changes", async () => {
    const paginatedFn = vi.fn<
      (params: { page: number; pageSize: number }) => Promise<{
        items: Array<{ id: string }>;
        total: number;
      }>
    >(async () => ({ items: [], total: 41 }));

    const { result } = renderList({
      buildQueryKey: (params: { page: number; pageSize: number }) =>
        ["test", "list", params.page, params.pageSize] as const,
      buildParams: ({ page, pageSize }: { page: number; pageSize: number }) => ({ page, pageSize }),
      paginatedFn,
      initialPageSize: 20,
      enabled: true,
    });

    await waitFor(() => expect(paginatedFn).toHaveBeenCalledWith({ page: 1, pageSize: 20 }));

    act(() => result.current.serverPagination.onChange(2, 20));

    await waitFor(() => expect(paginatedFn).toHaveBeenCalledWith({ page: 2, pageSize: 20 }));
  });
});

const URL_STATE_CONFIG = {
  buildQueryKey: (params: Record<string, unknown>) => ["test", "url-state", params],
  buildParams: (params: Record<string, unknown>) => params,
  paginatedFn: async () => ({ items: [], total: 41 }),
  initialPageSize: 20,
  defaultSortField: "createdAt",
  defaultSortOrder: "descend",
  allowedSortFields: ["createdAt", "name"],
  allowedFilterValues: {
    status: ["active"],
    userType: ["employee"],
    role: ["admin"],
    category: ["identity"],
  },
  enabled: true,
};

describe("useCrudList URL state", () => {
  it("restores pagination, search, filters and sort from a deep link", async () => {
    const paginatedFn = vi.fn<
      (params: Record<string, unknown>) => Promise<{ items: never[]; total: number }>
    >(async () => ({ items: [], total: 41 }));
    const { result } = renderList(
      { ...URL_STATE_CONFIG, paginatedFn },
      "/?organizationId=built-in&page=3&pageSize=50&keyword=Alice+Smith&sortBy=name&sortOrder=asc&filter.status=active&filter.userType=employee",
    );

    expect(result.current.pagination).toMatchObject({ page: 3, pageSize: 50 });
    expect(result.current.search).toBe("Alice Smith");
    expect(result.current.filters).toEqual({ status: "active", userType: "employee" });
    expect(result.current.sortField).toBe("name");
    expect(result.current.sortOrder).toBe("ascend");

    await waitFor(() =>
      expect(paginatedFn).toHaveBeenCalledWith({
        page: 3,
        pageSize: 50,
        search: "Alice Smith",
        filters: { status: "active", userType: "employee" },
        sortField: "name",
        sortOrder: "ascend",
      }),
    );
  });

  it("merges list state into the URL without dropping unrelated parameters", async () => {
    const { result, navigation } = renderList(URL_STATE_CONFIG, "/?organizationId=built-in");

    await act(async () => result.current.onSearch("Alice & Bob"));
    expect(new URLSearchParams(navigation.search ?? "").get("keyword")).toBe("Alice & Bob");
    expect(new URLSearchParams(navigation.search ?? "").get("organizationId")).toBe("built-in");

    await act(async () => result.current.onFilterChange({ status: "active" }));
    await act(async () => result.current.onSortChange("name", "ascend"));
    expect(new URLSearchParams(navigation.search ?? "").has("page")).toBe(false);
    await act(async () => result.current.serverPagination.onChange(3, 20));

    const params = new URLSearchParams(navigation.search ?? "");
    expect(Object.fromEntries(params)).toEqual({
      organizationId: "built-in",
      keyword: "Alice & Bob",
      filters: "",
      "filter.status": "active",
      page: "3",
      sortBy: "name",
      sortOrder: "asc",
    });
  });

  it("restores list state on browser back and forward", async () => {
    const { result, navigation } = renderList(URL_STATE_CONFIG);

    act(() => result.current.serverPagination.onChange(2, 20));
    await waitFor(() => expect(result.current.pagination.page).toBe(2));
    act(() => result.current.onFilterChange({ status: "active" }));
    await waitFor(() => expect(result.current.filters).toEqual({ status: "active" }));

    await act(async () => navigation.navigate?.(-1));
    expect(result.current.pagination.page).toBe(2);
    expect(result.current.filters).toEqual({});

    await act(async () => navigation.navigate?.(-1));
    expect(result.current.pagination.page).toBe(1);
    expect(result.current.filters).toEqual({});

    await act(async () => navigation.navigate?.(1));
    expect(result.current.pagination.page).toBe(2);
  });

  it("falls back to safe defaults for malformed URL values", () => {
    const { result } = renderList(
      URL_STATE_CONFIG,
      "/?page=3&pageSize=101&sortBy=name&sortOrder=sideways&filter.=invalid",
    );

    expect(result.current.pagination).toMatchObject({ page: 3, pageSize: 20 });
    expect(result.current.filters).toEqual({});
    expect(result.current.sortField).toBe("createdAt");
    expect(result.current.sortOrder).toBe("descend");
  });

  it("rejects sort fields and filter values outside the configured URL vocabulary", () => {
    const { result } = renderList(
      {
        ...URL_STATE_CONFIG,
        allowedSortFields: ["createdAt", "username"],
        allowedFilterValues: {
          status: ["active", "disabled"],
          userType: ["normal", "manager", "service"],
        },
      },
      "/?sortBy=password_hash&sortOrder=desc&filter.status=unknown&filter.userType=service&filter.password_hash=secret",
    );

    expect(result.current.sortField).toBe("createdAt");
    expect(result.current.sortOrder).toBe("descend");
    expect(result.current.filters).toEqual({ userType: "service" });
  });

  it("cleans dependent URL filter combinations before building list params", async () => {
    const paginatedFn = vi.fn<
      (params: Record<string, unknown>) => Promise<{ items: never[]; total: number }>
    >(async () => ({ items: [], total: 0 }));
    const { result } = renderList(
      {
        ...URL_STATE_CONFIG,
        paginatedFn,
        allowedFilterValues: {
          category: ["Captcha", "Notification"],
          type: ["reCAPTCHA", "Google", "dingtalk"],
        },
        validateUrlFilters: (filters: Record<string, string>) => {
          const allowedTypes =
            filters.category === "Captcha"
              ? ["reCAPTCHA"]
              : filters.category === "Notification"
                ? ["dingtalk"]
                : [];
          return filters.type && !allowedTypes.includes(filters.type)
            ? { category: filters.category }
            : filters;
        },
      },
      "/?filter.category=Captcha&filter.type=Google",
    );

    expect(result.current.filters).toEqual({ category: "Captcha" });
    await waitFor(() =>
      expect(paginatedFn).toHaveBeenCalledWith(
        expect.objectContaining({ filters: { category: "Captcha" } }),
      ),
    );
  });

  it("does not apply URL combination validation to client-mode filter changes", () => {
    const validateUrlFilters = vi.fn<(filters: Record<string, string>) => Record<string, string>>(
      (filters) => filters,
    );
    const { result } = renderList({ ...BASE_CONFIG, validateUrlFilters }, "/?filter.status=active");

    act(() => result.current.onFilterChange({ category: "Captcha", type: "Google" }));

    expect(result.current.filters).toEqual({ category: "Captcha", type: "Google" });
    expect(validateUrlFilters).not.toHaveBeenCalled();
  });

  it("does not apply URL combination validation to server-mode UI filter changes", async () => {
    const paginatedFn = vi.fn<
      (params: Record<string, unknown>) => Promise<{ items: never[]; total: number }>
    >(async () => ({ items: [], total: 0 }));
    const validateUrlFilters = vi.fn<(filters: Record<string, string>) => Record<string, string>>(
      (filters) => (filters.type === "Google" ? { category: filters.category } : filters),
    );
    const { result } = renderList(
      {
        ...URL_STATE_CONFIG,
        paginatedFn,
        allowedFilterValues: {
          category: ["Captcha", "Notification"],
          type: ["reCAPTCHA", "Google", "dingtalk"],
        },
        validateUrlFilters,
      },
      "/",
    );

    await waitFor(() => expect(paginatedFn).toHaveBeenCalled());
    validateUrlFilters.mockClear();
    await act(async () => result.current.onFilterChange({ category: "Captcha", type: "Google" }));

    expect(result.current.filters).toEqual({ category: "Captcha", type: "Google" });
    expect(validateUrlFilters).not.toHaveBeenCalled();
    await waitFor(() =>
      expect(paginatedFn).toHaveBeenLastCalledWith(
        expect.objectContaining({ filters: { category: "Captcha", type: "Google" } }),
      ),
    );
  });

  it("revalidates UI-written filter combinations when restoring the URL from history", async () => {
    const validateUrlFilters = (filters: Record<string, string>) =>
      filters.type === "Google" ? { category: filters.category } : filters;
    const { result, navigation } = renderList(
      {
        ...URL_STATE_CONFIG,
        allowedFilterValues: {
          category: ["Captcha", "Notification"],
          type: ["reCAPTCHA", "Google", "dingtalk"],
        },
        validateUrlFilters,
      },
      "/",
    );

    await act(async () => result.current.onFilterChange({ category: "Captcha", type: "Google" }));
    expect(result.current.filters).toEqual({ category: "Captcha", type: "Google" });

    await act(async () => navigation.navigate?.(-1));
    expect(result.current.filters).toEqual({});
    await act(async () => navigation.navigate?.(1));
    expect(result.current.filters).toEqual({ category: "Captcha" });
  });

  it("rejects URL sorting and filters when a server list declares no vocabulary", () => {
    const { result } = renderList(
      {
        ...URL_STATE_CONFIG,
        allowedSortFields: undefined,
        allowedFilterValues: undefined,
      },
      "/?sortBy=name&sortOrder=asc&filter.status=active",
    );

    expect(result.current.sortField).toBe("createdAt");
    expect(result.current.sortOrder).toBe("descend");
    expect(result.current.filters).toEqual({});
  });

  it("keeps initial filters until an explicit empty filter state is stored", async () => {
    const { result, navigation } = renderList({
      ...URL_STATE_CONFIG,
      initialFilters: { category: "identity" },
    });

    expect(result.current.filters).toEqual({ category: "identity" });
    await act(async () => result.current.setFilters({}));

    const params = new URLSearchParams(navigation.search ?? "");
    expect(params.has("filters")).toBe(true);
    expect(params.has("filter.category")).toBe(false);
    expect(result.current.filters).toEqual({});
  });

  it("rejects outgoing server sorting outside the declared vocabulary", async () => {
    const paginatedFn = vi.fn<
      (params: Record<string, unknown>) => Promise<{ items: never[]; total: number }>
    >(async () => ({ items: [], total: 0 }));
    const { result, navigation } = renderList(
      { ...URL_STATE_CONFIG, paginatedFn },
      "/?sortBy=name&sortOrder=asc",
    );

    await waitFor(() =>
      expect(paginatedFn).toHaveBeenCalledWith(
        expect.objectContaining({ sortField: "name", sortOrder: "ascend" }),
      ),
    );
    act(() => result.current.setSelectedKeys(["hidden-row"]));

    await act(async () => result.current.onSortChange("password", "descend"));
    expect(navigation.search).toBe("?sortBy=name&sortOrder=asc");
    expect(result.current.sortField).toBe("name");
    expect(result.current.sortOrder).toBe("ascend");
    expect(result.current.selectedKeys).toEqual(["hidden-row"]);

    await act(async () => result.current.setSortField("password"));
    await act(async () => result.current.setSortOrder("descend"));

    expect(navigation.search).toBe("?sortBy=name&sortOrder=desc");
    expect(result.current.sortField).toBe("name");
    expect(result.current.sortOrder).toBe("descend");
    expect(paginatedFn).toHaveBeenCalledTimes(2);
    expect(paginatedFn).toHaveBeenLastCalledWith(
      expect.objectContaining({ sortField: "name", sortOrder: "descend" }),
    );

    await act(async () => result.current.onSortChange(undefined, null));
    await act(async () => result.current.setSortOrder("ascend"));

    expect(new URLSearchParams(navigation.search ?? "").get("sortBy")).toBe("");
    expect(new URLSearchParams(navigation.search ?? "").has("sortOrder")).toBe(false);
    expect(result.current.sortField).toBeUndefined();
    expect(result.current.sortOrder).toBeUndefined();
    expect(paginatedFn).toHaveBeenCalledTimes(3);
  });

  it("keeps client-mode sorting local even without a server vocabulary", () => {
    const { result, navigation } = renderList(BASE_CONFIG, "/?sortBy=unchanged&sortOrder=asc");

    act(() => result.current.onSortChange("name", "descend"));
    act(() => result.current.setSortField("id"));
    act(() => result.current.setSortOrder("ascend"));

    expect(result.current.sortField).toBe("id");
    expect(result.current.sortOrder).toBe("ascend");
    expect(navigation.search).toBe("?sortBy=unchanged&sortOrder=asc");
  });

  it("persists direct setters and an explicitly cleared sort", async () => {
    const { result, navigation } = renderList(URL_STATE_CONFIG);

    await act(async () => {
      result.current.setSearch("direct");
      result.current.setFilters({ role: "admin" });
      result.current.setSortField("name");
      result.current.setSortOrder("ascend");
    });

    const params = new URLSearchParams(navigation.search ?? "");
    expect(params.get("keyword")).toBe("direct");
    expect(params.get("filter.role")).toBe("admin");
    expect(params.get("sortBy")).toBe("name");
    expect(params.get("sortOrder")).toBe("asc");

    await act(async () => result.current.onSortChange(undefined, null));
    expect(new URLSearchParams(navigation.search ?? "").get("sortBy")).toBe("");
    expect(result.current.sortField).toBeUndefined();
    expect(result.current.sortOrder).toBeUndefined();
  });

  it("clears both sort parameters when the direct order setter is cleared", async () => {
    const { result, navigation } = renderList(URL_STATE_CONFIG, "/?sortBy=name&sortOrder=asc");

    await act(async () => result.current.setSortOrder(undefined));

    const params = new URLSearchParams(navigation.search ?? "");
    expect(params.get("sortBy")).toBe("");
    expect(params.has("sortOrder")).toBe(false);
    expect(result.current.sortField).toBeUndefined();
    expect(result.current.sortOrder).toBeUndefined();
  });

  it("uses the default order when a sort field is set after sorting was cleared", async () => {
    const { result, navigation } = renderList(URL_STATE_CONFIG, "/?sortBy=");

    await act(async () => result.current.setSortField("name"));

    expect(new URLSearchParams(navigation.search ?? "").get("sortOrder")).toBe("desc");
    expect(result.current.sortField).toBe("name");
    expect(result.current.sortOrder).toBe("descend");
  });

  it("rejects page values above the backend maximum", () => {
    const { result } = renderList(URL_STATE_CONFIG, "/?page=1000001&pageSize=20");

    expect(result.current.pagination).toMatchObject({ page: 1, pageSize: 20 });
  });

  it("keeps submitted searches in browser history", async () => {
    const { result, navigation } = renderList(URL_STATE_CONFIG);

    act(() => result.current.onSearch("first"));
    await waitFor(() => expect(result.current.search).toBe("first"));
    act(() => result.current.onSearch("second"));
    await waitFor(() => expect(result.current.search).toBe("second"));

    await act(async () => navigation.navigate?.(-1));
    expect(result.current.search).toBe("first");
    await act(async () => navigation.navigate?.(1));
    expect(result.current.search).toBe("second");
  });

  it("coalesces direct setters into one navigation and clears selection", async () => {
    const { result, navigation } = renderList(URL_STATE_CONFIG);
    act(() => result.current.setSelectedKeys(["hidden-row"]));

    await act(async () => {
      result.current.setSearch("direct");
      result.current.setFilters({ role: "admin" });
      result.current.setSortField("name");
      result.current.setSortOrder("ascend");
    });

    expect(navigation.keys).toHaveLength(2);
    expect(result.current.selectedKeys).toEqual([]);
    expect(result.current.search).toBe("direct");
    expect(result.current.filters).toEqual({ role: "admin" });
    expect(result.current.sortField).toBe("name");
    expect(result.current.sortOrder).toBe("ascend");

    await act(async () => navigation.navigate?.(-1));
    expect(result.current.search).toBe("direct");
    expect(result.current.filters).toEqual({ role: "admin" });
    expect(result.current.sortField).toBe("name");
    expect(result.current.sortOrder).toBe("ascend");
    expect(result.current.selectedKeys).toEqual([]);
  });

  it("does not revive a cleared selection after forward navigation", async () => {
    const { result, navigation } = renderList(URL_STATE_CONFIG);

    await act(async () => result.current.serverPagination.onChange(2, 20));
    expect(result.current.pagination.page).toBe(2);
    act(() => result.current.setSelectedKeys(["hidden-row"]));
    expect(result.current.selectedKeys).toEqual(["hidden-row"]);
    await act(async () => navigation.navigate?.(-1));
    expect(result.current.selectedKeys).toEqual([]);
    await act(async () => navigation.navigate?.(1));

    expect(result.current.pagination.page).toBe(2);
    expect(result.current.selectedKeys).toEqual([]);
  });

  it("keeps client-mode state out of the URL", async () => {
    const { result, navigation } = renderList(BASE_CONFIG, "/?page=9&keyword=unchanged");

    act(() => result.current.onSearch("local"));
    act(() => result.current.onFilterChange({ status: "active" }));
    act(() => result.current.serverPagination.onChange(3, 10));

    expect(navigation.search).toBe("?page=9&keyword=unchanged");
    expect(result.current.search).toBe("local");
    expect(result.current.filters).toEqual({ status: "active" });
  });
  function renderDeferredNavigationHarness(destination: string) {
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    const ListRoute = () => {
      const list = useCrudList<{ id: string }, unknown, string>(URL_STATE_CONFIG as never);
      const navigate = useNavigate();
      return createElement(
        "button",
        {
          type: "button",
          onClick: () => {
            list.serverPagination.onChange(2, 20);
            navigate(destination);
          },
        },
        "Change organization",
      );
    };
    const Destination = () => {
      const location = useLocation();
      return createElement(
        "div",
        { "data-testid": "destination" },
        location.pathname + location.search,
      );
    };
    const delayLoader = async () => {
      await new Promise((resolve) => setTimeout(resolve, 50));
      return null;
    };
    const router = createMemoryRouter(
      [
        {
          path: "/",
          element: createElement(ListRoute),
          loader: delayLoader,
          HydrateFallback: () => null,
        },
        {
          path: "/users",
          element: createElement(Destination),
          loader: delayLoader,
          HydrateFallback: () => null,
        },
      ],
      { initialEntries: ["/?organizationId=org-b"] },
    );
    const view = render(
      createElement(QueryClientProvider, { client }, createElement(RouterProvider, { router })),
    );
    return { router, view };
  }

  it("merges separate list updates while an earlier data-router navigation is loading", async () => {
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    const ListRoute = () => {
      const list = useCrudList<{ id: string }, unknown, string>(URL_STATE_CONFIG as never);
      return createElement(
        "div",
        null,
        createElement(
          "button",
          { type: "button", onClick: () => list.onFilterChange({ status: "active" }) },
          "Filter",
        ),
        createElement(
          "button",
          { type: "button", onClick: () => list.serverPagination.onChange(2, 20) },
          "Next page",
        ),
      );
    };
    const delayLoader = async () => {
      await new Promise((resolve) => setTimeout(resolve, 100));
      return null;
    };
    const router = createMemoryRouter(
      [
        {
          path: "/",
          element: createElement(ListRoute),
          loader: delayLoader,
          HydrateFallback: () => null,
        },
      ],
      { initialEntries: ["/?organizationId=org-a"] },
    );
    const view = render(
      createElement(QueryClientProvider, { client }, createElement(RouterProvider, { router })),
    );

    fireEvent.click(await screen.findByRole("button", { name: "Filter" }));
    expect(router.state.navigation.state).toBe("loading");
    await Promise.resolve();
    fireEvent.click(screen.getByRole("button", { name: "Next page" }));

    await waitFor(() => expect(router.state.navigation.state).toBe("idle"));
    const params = new URLSearchParams(router.state.location.search);
    expect(params.get("organizationId")).toBe("org-a");
    expect(params.get("filter.status")).toBe("active");
    expect(params.get("page")).toBe("2");
    view.unmount();
    router.dispose();
  });

  it("cancels a pending list update when another route wins the same event", async () => {
    const { router, view } = renderDeferredNavigationHarness("/users?organizationId=org-c");

    fireEvent.click(await screen.findByRole("button", { name: "Change organization" }));

    await waitFor(() =>
      expect(screen.getByTestId("destination")).toHaveTextContent("/users?organizationId=org-c"),
    );
    view.unmount();
    router.dispose();
  });

  it("does not overwrite a later same-route organization navigation", async () => {
    const { router, view } = renderDeferredNavigationHarness("/?organizationId=org-c");

    fireEvent.click(await screen.findByRole("button", { name: "Change organization" }));

    await waitFor(() => expect(router.state.location.search).toBe("?organizationId=org-c"));
    expect(router.state.location.pathname).toBe("/");
    expect(new URLSearchParams(router.state.location.search).has("page")).toBe(false);
    view.unmount();
    router.dispose();
  });
});

describe("useCrudList search debounce", () => {
  it("does not refetch on every keystroke in server mode", async () => {
    const paginatedFn = vi.fn<
      (params: { search?: string }) => Promise<{ items: Array<{ id: string }>; total: number }>
    >(async () => ({ items: [], total: 0 }));
    const { result } = renderList({
      buildQueryKey: (params: { search?: string }) => ["test", "list", params.search ?? ""],
      buildParams: ({ search }: { search?: string }) => ({ search }),
      paginatedFn,
      enabled: true,
    });

    await waitFor(() => expect(paginatedFn).toHaveBeenCalledTimes(1));

    await act(async () => {
      result.current.onSearch("ali");
      result.current.onSearch("alice");
    });

    await new Promise((resolve) => setTimeout(resolve, 100));
    expect(paginatedFn).toHaveBeenCalledTimes(1);

    await waitFor(() => expect(paginatedFn).toHaveBeenCalledTimes(2), { timeout: 2000 });
  });
});
