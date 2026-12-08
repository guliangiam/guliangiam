import { describe, expect, it, vi } from "vitest";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { App } from "antd";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  createMemoryRouter,
  MemoryRouter,
  RouterProvider,
  useLocation,
  useNavigate,
} from "react-router-dom";
import type { UseQueryResult } from "@tanstack/react-query";
import type { ReactNode } from "react";
import { renderCrudListPage, renderCrudListView, type CrudListViewConfig } from "./CrudListPage";
import type { CrudListResult } from "../hooks/useCrudList";

vi.mock("react-i18next", () => ({
  useTranslation: () => ({
    t: (key: string, opts?: Record<string, unknown>) =>
      key === "selected" ? `Selected: ${opts?.count ?? 0}` : key,
  }),
}));

const permissionState = vi.hoisted(() => ({ allowed: false }));

vi.mock("@/shared/hooks/usePermissions", () => ({
  usePermissions: () => ({
    permissions: { menus: [], actions: [], resources: [] },
    isLoading: false,
    hasMenu: () => false,
    hasAction: () => permissionState.allowed,
    hasResource: () => permissionState.allowed,
    refetch: vi.fn<(...args: unknown[]) => unknown>(),
  }),
}));

type Item = { id: string; name: string };

const COLUMNS = [{ title: "Name", dataIndex: "name", key: "name" }];

function makeList(overrides: Partial<CrudListResult<Item, string>> = {}) {
  const query = {
    data: [
      { id: "1", name: "Alice" },
      { id: "2", name: "Bob" },
    ],
    isLoading: false,
    isFetching: false,
    isError: false,
    error: null,
    refetch: vi.fn<(...args: unknown[]) => unknown>(),
    isSuccess: true,
    isPending: false,
    status: "success",
    fetchStatus: "idle",
  } as unknown as UseQueryResult<Item[], Error>;

  const list = {
    query,
    pagination: { page: 1, pageSize: 50, total: 2 },
    search: "",
    filters: {},
    sortField: undefined,
    sortOrder: undefined,
    allowedSortFields: [],
    selectedKeys: [],
    setSelectedKeys: vi.fn<(...args: unknown[]) => unknown>(),
    setSearch: vi.fn<(...args: unknown[]) => unknown>(),
    setFilters: vi.fn<(...args: unknown[]) => unknown>(),
    setSortField: vi.fn<(...args: unknown[]) => unknown>(),
    setSortOrder: vi.fn<(...args: unknown[]) => unknown>(),
    deleteMutation: { isPending: false },
    bulkDeleteMutation: {
      isPending: false,
      mutateAsync: vi.fn<(...args: unknown[]) => Promise<unknown>>(async () => ({
        total: 1,
        succeeded: 1,
        failed: 0,
        failedKeys: [],
      })),
    },
    hasBulkDelete: true,
    isClientMode: false,
    serverPagination: {
      page: 1,
      pageSize: 50,
      total: 2,
      onChange: vi.fn<(...args: unknown[]) => unknown>(),
    },
    onSearch: vi.fn<(...args: unknown[]) => unknown>(),
    onFilterChange: vi.fn<(...args: unknown[]) => unknown>(),
    onSortChange: vi.fn<(...args: unknown[]) => unknown>(),
    refetch: vi.fn<(...args: unknown[]) => unknown>(),
  } as unknown as CrudListResult<Item, string>;

  return Object.assign(list, overrides);
}

/** renderCrudListView 是"在渲染期直接调用"的函数组件，必须由一个组件承载才能触发 hooks。 */
function Harness({
  config,
  list,
}: {
  config: CrudListViewConfig<Item, unknown, string>;
  list: CrudListResult<Item, string>;
}): ReactNode {
  return <App>{renderCrudListView<Item, unknown, string>(config, list)}</App>;
}

function renderList(config: CrudListViewConfig<Item, unknown, string>, list = makeList()) {
  return render(<Harness config={config} list={list} />);
}

describe("renderCrudListPage URL vocabulary", () => {
  it("rejects server sorting when columns do not explicitly declare the capability", async () => {
    const paginatedFn = vi.fn<
      (params: Record<string, unknown>) => Promise<{ items: Item[]; total: number }>
    >(async () => ({ items: [] as Item[], total: 0 }));
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    const Page = () =>
      renderCrudListPage<Item, Record<string, unknown>, string>({
        title: "Items",
        rowKey: "id",
        columns: [{ title: "Name", dataIndex: "name", key: "name", sorter: true }],
        filters: [
          {
            key: "status",
            label: "Status",
            options: [
              { label: "Active", value: "active" },
              { label: "Disabled", value: "disabled" },
            ],
          },
        ],
        buildQueryKey: (params) => ["items", params],
        buildParams: (params) => params,
        paginatedFn,
      });

    render(
      <QueryClientProvider client={client}>
        <MemoryRouter
          initialEntries={["/?sortBy=name&sortOrder=desc&filter.status=unknown&filter.type=secret"]}
        >
          <App>
            <Page />
          </App>
        </MemoryRouter>
      </QueryClientProvider>,
    );

    await waitFor(() =>
      expect(paginatedFn).toHaveBeenCalledWith({
        page: 1,
        pageSize: 50,
        search: "",
        filters: {},
        sortField: undefined,
        sortOrder: undefined,
      }),
    );
  });

  it("rejects an undeclared default server sort", async () => {
    const paginatedFn = vi.fn<
      (params: Record<string, unknown>) => Promise<{ items: Item[]; total: number }>
    >(async () => ({ items: [] as Item[], total: 0 }));
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    const Page = () =>
      renderCrudListPage<Item, Record<string, unknown>, string>({
        title: "Items",
        rowKey: "id",
        defaultSortField: "name",
        defaultSortOrder: "ascend",
        columns: [{ title: "Name", dataIndex: "name", key: "name", sorter: true }],
        buildQueryKey: (params) => ["items", params],
        buildParams: (params) => params,
        paginatedFn,
      });

    render(
      <QueryClientProvider client={client}>
        <MemoryRouter>
          <App>
            <Page />
          </App>
        </MemoryRouter>
      </QueryClientProvider>,
    );

    await waitFor(() =>
      expect(paginatedFn).toHaveBeenCalledWith(
        expect.objectContaining({ sortField: undefined, sortOrder: undefined }),
      ),
    );
  });

  it("accepts explicitly declared server sorting for function-form columns", async () => {
    const paginatedFn = vi.fn<
      (params: Record<string, unknown>) => Promise<{ items: Item[]; total: number }>
    >(async () => ({ items: [] as Item[], total: 0 }));
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    const Page = () =>
      renderCrudListPage<Item, Record<string, unknown>, string>({
        title: "Items",
        rowKey: "id",
        allowedSortFields: ["name"],
        columns: () => [{ title: "Name", dataIndex: "name", key: "name", sorter: true }],
        buildQueryKey: (params) => ["items", params],
        buildParams: (params) => params,
        paginatedFn,
      });

    render(
      <QueryClientProvider client={client}>
        <MemoryRouter initialEntries={["/?sortBy=name&sortOrder=desc"]}>
          <App>
            <Page />
          </App>
        </MemoryRouter>
      </QueryClientProvider>,
    );

    await waitFor(() =>
      expect(paginatedFn).toHaveBeenCalledWith(
        expect.objectContaining({ sortField: "name", sortOrder: "descend" }),
      ),
    );
  });

  it("keeps comparator clicks local without changing the URL or request", async () => {
    const paginatedFn = vi.fn<
      (params: Record<string, unknown>) => Promise<{ items: Item[]; total: number }>
    >(async () => ({
      items: [
        { id: "2", name: "Zoe" },
        { id: "1", name: "Alice" },
      ],
      total: 2,
    }));
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    const Page = () =>
      renderCrudListPage<Item, Record<string, unknown>, string>({
        title: "Items",
        rowKey: "id",
        columns: [
          {
            title: "Name",
            dataIndex: "name",
            key: "name",
            sorter: (a, b) => a.name.localeCompare(b.name),
          },
        ],
        buildQueryKey: (params) => ["items", params],
        buildParams: (params) => params,
        paginatedFn,
      });
    function LocationProbe() {
      const location = useLocation();
      return <output data-testid="location-search">{location.search}</output>;
    }

    render(
      <QueryClientProvider client={client}>
        <MemoryRouter initialEntries={["/?keyword=keep"]}>
          <App>
            <LocationProbe />
            <Page />
          </App>
        </MemoryRouter>
      </QueryClientProvider>,
    );

    await screen.findByText("Zoe");
    await userEvent.click(screen.getByRole("columnheader", { name: /^Name/ }));

    expect(screen.getByTestId("location-search")).toHaveTextContent("?keyword=keep");
    expect(paginatedFn).toHaveBeenCalledTimes(1);
    expect(paginatedFn).toHaveBeenCalledWith(
      expect.objectContaining({ sortField: undefined, sortOrder: undefined }),
    );
    await waitFor(() => {
      const names = screen
        .getAllByRole("row")
        .slice(1)
        .map((row) => row.textContent);
      expect(names).toEqual(["Alice", "Zoe"]);
    });
  });

  it("preserves a search draft on pagination but restores it on history navigation", async () => {
    const paginatedFn = vi.fn<
      (params: Record<string, unknown>) => Promise<{ items: Item[]; total: number }>
    >(async () => ({
      items: [
        { id: "1", name: "Alice" },
        { id: "2", name: "Zoe" },
      ],
      total: 2,
    }));
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    const Page = () =>
      renderCrudListPage<Item, Record<string, unknown>, string>({
        title: "Items",
        rowKey: "id",
        columns: COLUMNS,
        initialPageSize: 1,
        buildQueryKey: (params) => ["items", params],
        buildParams: (params) => params,
        paginatedFn,
      });
    function HistoryControls() {
      const navigate = useNavigate();
      return (
        <>
          <button type="button" onClick={() => navigate(-1)}>
            Back
          </button>
          <button type="button" onClick={() => navigate(1)}>
            Forward
          </button>
        </>
      );
    }

    render(
      <QueryClientProvider client={client}>
        <MemoryRouter initialEntries={["/?keyword=alice&page=1&pageSize=1"]}>
          <App>
            <HistoryControls />
            <Page />
          </App>
        </MemoryRouter>
      </QueryClientProvider>,
    );

    const search = await screen.findByRole("searchbox");
    expect(search).toHaveValue("alice");
    await userEvent.type(search, " draft");
    await userEvent.click(screen.getByLabelText("Page 2"));

    await waitFor(() =>
      expect(paginatedFn).toHaveBeenCalledWith(
        expect.objectContaining({ page: 2, pageSize: 1, search: "alice" }),
      ),
    );
    expect(search).toHaveValue("alice draft");

    await userEvent.click(screen.getByRole("button", { name: "Back" }));
    await waitFor(() =>
      expect(paginatedFn).toHaveBeenCalledWith(
        expect.objectContaining({ page: 1, pageSize: 1, search: "alice" }),
      ),
    );
    expect(search).toHaveValue("alice");

    await userEvent.click(screen.getByRole("button", { name: "Forward" }));
    await waitFor(() =>
      expect(paginatedFn).toHaveBeenCalledWith(
        expect.objectContaining({ page: 2, pageSize: 1, search: "alice" }),
      ),
    );
    expect(search).toHaveValue("alice");
  });

  it("discards a draft after submitting the first search and going back in a data router", async () => {
    const paginatedFn = vi.fn<
      (params: Record<string, unknown>) => Promise<{ items: Item[]; total: number }>
    >(async () => ({ items: [], total: 0 }));
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    const Page = () =>
      renderCrudListPage<Item, Record<string, unknown>, string>({
        title: "Items",
        searchPlaceholder: "Search items",
        rowKey: "id",
        columns: COLUMNS,
        buildQueryKey: (params) => ["items", params],
        buildParams: (params) => params,
        paginatedFn,
      });
    const ListRoute = () => {
      const navigate = useNavigate();
      return (
        <>
          <button type="button" onClick={() => navigate(-1)}>
            Back
          </button>
          <Page />
        </>
      );
    };
    const router = createMemoryRouter([{ path: "/", element: <ListRoute /> }], {
      initialEntries: ["/"],
    });
    const view = render(
      <QueryClientProvider client={client}>
        <App>
          <RouterProvider router={router} />
        </App>
      </QueryClientProvider>,
    );

    const search = await screen.findByRole("searchbox");
    await userEvent.type(search, "alice");
    await userEvent.type(search, "{Enter}");
    await waitFor(() => expect(router.state.location.search).toBe("?keyword=alice"));
    await userEvent.type(search, " draft");
    expect(search).toHaveValue("alice draft");

    await userEvent.click(screen.getByRole("button", { name: "Back" }));
    await waitFor(() => expect(router.state.location.search).toBe(""));
    expect(search).toHaveValue("");

    await userEvent.click(screen.getByRole("button", { name: "Back" }));
    view.unmount();
    router.dispose();
  });

  it("rejects URL sorting declared only by a local column comparator", async () => {
    const paginatedFn = vi.fn<
      (params: Record<string, unknown>) => Promise<{ items: Item[]; total: number }>
    >(async () => ({ items: [] as Item[], total: 0 }));
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    const Page = () =>
      renderCrudListPage<Item, Record<string, unknown>, string>({
        title: "Items",
        rowKey: "id",
        columns: [
          {
            title: "Name",
            dataIndex: "name",
            key: "name",
            sorter: (a, b) => a.name.localeCompare(b.name),
          },
        ],
        buildQueryKey: (params) => ["items", params],
        buildParams: (params) => params,
        paginatedFn,
      });

    render(
      <QueryClientProvider client={client}>
        <MemoryRouter initialEntries={["/?sortBy=name&sortOrder=desc"]}>
          <App>
            <Page />
          </App>
        </MemoryRouter>
      </QueryClientProvider>,
    );

    await waitFor(() =>
      expect(paginatedFn).toHaveBeenCalledWith(
        expect.objectContaining({ sortField: undefined, sortOrder: undefined }),
      ),
    );
  });
});

describe("renderCrudListView bulk selection", () => {
  it("renders the selection column before anything is selected", () => {
    renderList({ title: "Items", rowKey: "id", columns: COLUMNS, enableBulkDelete: true });

    // header select-all + one checkbox per row
    expect(screen.getAllByRole("checkbox")).toHaveLength(3);
    expect(screen.queryByRole("toolbar")).not.toBeInTheDocument();
  });

  it("does not render a selection column when bulk actions are disabled", () => {
    renderList({ title: "Items", rowKey: "id", columns: COLUMNS });

    expect(screen.queryAllByRole("checkbox")).toHaveLength(0);
  });

  it("disables the checkbox of protected rows via rowSelectable", () => {
    renderList({
      title: "Items",
      rowKey: "id",
      columns: COLUMNS,
      enableBulkDelete: true,
      rowSelectable: (record) => record.name !== "Bob",
    });

    const bobRow = screen.getByText("Bob").closest("tr");
    expect(bobRow).not.toBeNull();
    expect(within(bobRow as HTMLElement).getByRole("checkbox")).toBeDisabled();

    const aliceRow = screen.getByText("Alice").closest("tr");
    expect(within(aliceRow as HTMLElement).getByRole("checkbox")).not.toBeDisabled();
  });

  it("shows the bulk bar and deletes the selected rows through the shared action", async () => {
    const list = makeList({ selectedKeys: ["1"] });
    renderList({ title: "Items", rowKey: "id", columns: COLUMNS, enableBulkDelete: true }, list);

    expect(screen.getByRole("toolbar")).toBeInTheDocument();
    expect(screen.getByText("Selected: 1")).toBeInTheDocument();

    await userEvent.click(screen.getByRole("button", { name: "batchDelete" }));
    await userEvent.click(screen.getByRole("button", { name: "ok" }));

    expect(list.bulkDeleteMutation.mutateAsync).toHaveBeenCalledWith(["1"]);
  });

  it("renders extra management actions next to the default delete", () => {
    renderList(
      {
        title: "Items",
        rowKey: "id",
        columns: COLUMNS,
        enableBulkDelete: true,
        bulkActions: () => <button type="button">Bulk Enable</button>,
      },
      makeList({ selectedKeys: ["1"] }),
    );

    expect(screen.getByRole("button", { name: "batchDelete" })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Bulk Enable" })).toBeInTheDocument();
  });
});

describe("renderCrudListView bulkDeletePermission", () => {
  it("hides the bulk delete action but keeps the selection column when denied", () => {
    permissionState.allowed = false;

    renderList(
      {
        title: "Items",
        rowKey: "id",
        columns: COLUMNS,
        enableBulkDelete: true,
        bulkDeletePermission: { permission: "item:delete", resource: "items" },
        bulkActions: () => <button type="button">Bulk Enable</button>,
      },
      makeList({ selectedKeys: ["1"] }),
    );

    expect(screen.queryByRole("button", { name: "batchDelete" })).not.toBeInTheDocument();
    // Selection column stays: header select-all + one checkbox per row.
    expect(screen.getAllByRole("checkbox")).toHaveLength(3);
    expect(screen.getByRole("button", { name: "Bulk Enable" })).toBeInTheDocument();
  });

  it("renders the bulk delete action when the prop is omitted", () => {
    permissionState.allowed = false;

    renderList(
      { title: "Items", rowKey: "id", columns: COLUMNS, enableBulkDelete: true },
      makeList({ selectedKeys: ["1"] }),
    );

    expect(screen.getByRole("button", { name: "batchDelete" })).toBeInTheDocument();
  });
});
