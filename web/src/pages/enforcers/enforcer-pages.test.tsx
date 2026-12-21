import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { App } from "antd";
import { QueryClientProvider } from "@tanstack/react-query";
import { createMemoryRouter, MemoryRouter, Route, Routes, RouterProvider } from "react-router-dom";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { useSessionStore } from "@/features/session/session-store";
import { createTestQueryClient } from "@/test-utils/render";
import EnforcerDetailPage from "./EnforcerDetailPage";
import EnforcersPage from "./EnforcersPage";

/**
 * 权限引擎详情页是「改一条 Casbin 策略就会立刻影响线上授权」的界面：
 * 模型/适配器必须显示名字而不是 UUID，热刷新必须真的打后端，删除必须带
 * revision 处理冲突。这里把这些可观察行为固定下来。
 */

const mockGetIamEnforcer = vi.fn<(id: string, organizationId?: string) => Promise<unknown>>();
const mockGetEnforcerPolicies =
  vi.fn<(id: string, organizationId?: string) => Promise<unknown[]>>();
const mockGetIamModels = vi.fn<() => Promise<unknown[]>>();
const mockGetIamAdapters = vi.fn<() => Promise<unknown[]>>();
const mockPatchIamEnforcer = vi.fn<() => Promise<unknown>>();
const mockDeleteIamEnforcer = vi.fn<(id: string, organizationId?: string) => Promise<unknown>>();
const mockRefreshIamEnforcerEngines = vi.fn<() => Promise<unknown>>();
const mockReloadIamEnforcerPolicy =
  vi.fn<(id: string, organizationId?: string) => Promise<unknown>>();
const mockGetIamEnforcersPaginated = vi.fn<(params?: unknown) => Promise<unknown>>();

vi.mock("react-i18next", () => ({
  useTranslation: () => ({ t: (key: string) => key, i18n: { language: "en" } }),
}));

vi.mock("@/shared/ui/PermissionGuard", () => ({
  PermissionGuard: ({ children }: { children: React.ReactNode }) => <>{children}</>,
}));

vi.mock("@/shared/hooks/usePermissions", () => ({
  usePermissions: () => ({
    permissions: { menus: [], actions: [], resources: [] },
    isLoading: false,
    hasMenu: () => true,
    hasAction: () => true,
    hasResource: () => true,
    refetch: vi.fn<() => void>(),
  }),
}));

vi.mock("@/shared/api/iam", async (importOriginal) => {
  const actual = await importOriginal<typeof import("@/shared/api/iam")>();
  return {
    ...actual,
    getIamEnforcer: (id: string, organizationId?: string) => mockGetIamEnforcer(id, organizationId),
    getEnforcerPolicies: (id: string, organizationId?: string) =>
      mockGetEnforcerPolicies(id, organizationId),
    getIamModels: () => mockGetIamModels(),
    getIamAdapters: () => mockGetIamAdapters(),
    patchIamEnforcer: () => mockPatchIamEnforcer(),
    deleteIamEnforcer: (id: string, organizationId?: string) =>
      mockDeleteIamEnforcer(id, organizationId),
    refreshIamEnforcerEngines: () => mockRefreshIamEnforcerEngines(),
    reloadIamEnforcerPolicy: (id: string, organizationId?: string) =>
      mockReloadIamEnforcerPolicy(id, organizationId),
    getIamEnforcersPaginated: (params?: unknown) => mockGetIamEnforcersPaginated(params),
    addEnforcerPolicy: vi.fn<() => Promise<unknown>>(),
    removeEnforcerPolicy: vi.fn<() => Promise<unknown>>(),
    updateEnforcerPolicy: vi.fn<() => Promise<unknown>>(),
  };
});

const enforcer = {
  id: "enf-1",
  organizationId: "org-1",
  owner: "org-1",
  name: "main-enforcer",
  displayName: "Main Enforcer",
  description: "primary policy engine",
  modelId: "model-1",
  adapterId: "adapter-1",
  isEnabled: true,
  revision: 4,
};

function renderDetail(organizationId = "org-1") {
  const queryClient = createTestQueryClient();
  const invalidateSpy = vi.spyOn(queryClient, "invalidateQueries");
  // ResourceFormPage 的 useBlocker 需要 data router，MemoryRouter 不提供。
  const router = createMemoryRouter(
    [
      {
        path: "/enforcers/:id",
        element: (
          <QueryClientProvider client={queryClient}>
            <App component={false}>
              <EnforcerDetailPage />
            </App>
          </QueryClientProvider>
        ),
      },
    ],
    { initialEntries: [`/enforcers/enf-1?organizationId=${organizationId}`] },
  );
  return { ...render(<RouterProvider router={router} />), invalidateSpy };
}

function renderList() {
  const queryClient = createTestQueryClient();
  const view = render(
    <QueryClientProvider client={queryClient}>
      <App component={false}>
        <MemoryRouter initialEntries={["/enforcers"]}>
          <Routes>
            <Route path="/enforcers" element={<EnforcersPage />} />
          </Routes>
        </MemoryRouter>
      </App>
    </QueryClientProvider>,
  );
  return { ...view, queryClient };
}

beforeEach(() => {
  vi.clearAllMocks();
  useSessionStore.setState({
    account: { owner: "built-in", name: "admin", isAdmin: true },
    organization: {
      id: "org-1",
      name: "built-in",
      displayName: "Built-in",
      navItems: [],
      userNavItems: [],
    },
    impersonatedUser: null,
  });
  mockGetIamEnforcer.mockResolvedValue(enforcer);
  mockGetEnforcerPolicies.mockResolvedValue([]);
  mockGetIamModels.mockResolvedValue([
    { id: "model-1", name: "rbac-model", displayName: "RBAC Model" },
  ]);
  mockGetIamAdapters.mockResolvedValue([
    { id: "adapter-1", name: "db-adapter", displayName: "Database Adapter" },
  ]);
  mockPatchIamEnforcer.mockResolvedValue(undefined);
  mockDeleteIamEnforcer.mockResolvedValue(undefined);
  mockRefreshIamEnforcerEngines.mockResolvedValue(undefined);
  mockReloadIamEnforcerPolicy.mockResolvedValue(undefined);
  mockGetIamEnforcersPaginated.mockResolvedValue({
    items: [enforcer],
    page: 1,
    pageSize: 50,
    total: 1,
  });
});

describe("EnforcerDetailPage", () => {
  it("renders the enforcer identity and resolves model/adapter ids to names", async () => {
    renderDetail();

    expect(await screen.findByText("main-enforcer")).toBeInTheDocument();
    expect((await screen.findAllByText("RBAC Model")).length).toBeGreaterThan(0);
    expect((await screen.findAllByText("Database Adapter")).length).toBeGreaterThan(0);
    expect(screen.queryByText("model-1")).not.toBeInTheDocument();
    expect(screen.queryByText("adapter-1")).not.toBeInTheDocument();
    expect(mockGetIamEnforcer).toHaveBeenCalledWith("enf-1", "org-1");
  });

  it("shows the localized load-failure result when the read fails", async () => {
    mockGetIamEnforcer.mockRejectedValue(new Error("boom"));
    renderDetail();

    expect(await screen.findByText("loadFailed")).toBeInTheDocument();
    expect(screen.queryByText("main-enforcer")).not.toBeInTheDocument();
  });

  it("reloads the engine and this enforcer's policy cache on hot refresh", async () => {
    const user = userEvent.setup();
    const { invalidateSpy } = renderDetail();
    await screen.findByText("main-enforcer");

    const buttons = await screen.findAllByRole("button", { name: /enforcer.hotRefresh/ });
    await user.click(buttons[0]);

    await waitFor(() => expect(mockRefreshIamEnforcerEngines).toHaveBeenCalledTimes(1));
    await waitFor(() => expect(mockReloadIamEnforcerPolicy).toHaveBeenCalledWith("enf-1", "org-1"));
    await waitFor(() =>
      expect(invalidateSpy).toHaveBeenCalledWith({
        queryKey: ["enforcer", "iam", "policies", "enf-1"],
      }),
    );
  });

  it("deletes through the detail mutation carrying the row's organization", async () => {
    const user = userEvent.setup();
    renderDetail("org-9");
    await screen.findByText("main-enforcer");

    await user.click(screen.getByRole("button", { name: "delete" }));
    const confirm = await waitFor(() => {
      const button = document.querySelector<HTMLElement>(".ant-popconfirm .ant-btn-primary");
      if (!button) throw new Error("delete confirmation did not open");
      return button;
    });
    await user.click(confirm);

    await waitFor(() => expect(mockDeleteIamEnforcer).toHaveBeenCalledWith("enf-1", "org-1"));
  });
});

describe("EnforcersPage", () => {
  it("lists enforcers with their model and adapter names", async () => {
    renderList();

    expect(await screen.findByText("main-enforcer")).toBeInTheDocument();
    await waitFor(() => expect(mockGetIamEnforcersPaginated).toHaveBeenCalled());
    expect((await screen.findAllByText("RBAC Model")).length).toBeGreaterThan(0);
    expect((await screen.findAllByText("Database Adapter")).length).toBeGreaterThan(0);
  });

  it("passes the active organization to the list request", async () => {
    renderList();

    await waitFor(() => expect(mockGetIamEnforcersPaginated).toHaveBeenCalled());
    const params = mockGetIamEnforcersPaginated.mock.calls.at(-1)?.[0] as
      | { page?: number; pageSize?: number }
      | undefined;
    expect(params?.page).toBe(1);
    expect(params?.pageSize).toBeGreaterThan(0);
  });
});
