import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { App } from "antd";
import { QueryClientProvider } from "@tanstack/react-query";
import { createMemoryRouter, RouterProvider } from "react-router-dom";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { useSessionStore } from "@/features/session/session-store";
import { createTestQueryClient } from "@/test-utils/render";
import TicketsPage from "./TicketsPage";

/**
 * 工单列表把「行所属组织」编进删除 key（`id|orgId`）：平台管理员跨组织删除时，
 * 服务端可信租户裁决依赖这个显式 organizationId，漏掉会删到会话组织同 id 的行。
 */

const mockGetIamTicketsPaginated = vi.fn<(params?: unknown) => Promise<unknown>>();
const mockDeleteIamTicket = vi.fn<(id: string, organizationId?: string) => Promise<unknown>>();

vi.mock("react-i18next", () => ({
  useTranslation: () => ({ t: (key: string) => key, i18n: { language: "en" } }),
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

vi.mock("@/shared/ui/PermissionGuard", () => ({
  PermissionGuard: ({ children }: { children: React.ReactNode }) => <>{children}</>,
}));

vi.mock("@/shared/hooks/useResourceNames", () => ({
  useOrganizationNames: () => ({ nameMap: new Map([["org-2", "Acme"]]) }),
}));

vi.mock("@/shared/api/iam", async (importOriginal) => {
  const actual = await importOriginal<typeof import("@/shared/api/iam")>();
  return {
    ...actual,
    getIamTicketsPaginated: (params?: unknown) => mockGetIamTicketsPaginated(params),
    deleteIamTicket: (id: string, organizationId?: string) =>
      mockDeleteIamTicket(id, organizationId),
  };
});

const ticket = {
  id: "ticket-1",
  organizationId: "org-2",
  name: "printer-broken",
  displayName: "Printer broken",
  type: "vendor_feedback",
  status: "open",
  priority: "High",
  assignee: "alice",
  creator: "bob",
  createdAt: "2026-05-01T08:00:00Z",
};

function renderList() {
  const queryClient = createTestQueryClient();
  const invalidateSpy = vi.spyOn(queryClient, "invalidateQueries");
  const router = createMemoryRouter(
    [
      {
        path: "/tickets",
        element: (
          <QueryClientProvider client={queryClient}>
            <App component={false}>
              <TicketsPage />
            </App>
          </QueryClientProvider>
        ),
      },
      { path: "/tickets/new", element: <div>create ticket</div> },
      { path: "/tickets/:id", element: <div>ticket detail</div> },
    ],
    { initialEntries: ["/tickets"] },
  );
  return { ...render(<RouterProvider router={router} />), invalidateSpy };
}

beforeEach(() => {
  vi.clearAllMocks();
  mockGetIamTicketsPaginated.mockResolvedValue({
    items: [ticket],
    page: 1,
    pageSize: 20,
    total: 1,
  });
  mockDeleteIamTicket.mockResolvedValue(undefined);
  useSessionStore.setState({
    account: { owner: "built-in", name: "admin", displayName: "Admin", isAdmin: true } as never,
    organization: {
      id: "org-1",
      name: "built-in",
      displayName: "Built-in",
      navItems: [],
      userNavItems: [],
    },
    impersonatedUser: null,
  });
});

describe("TicketsPage", () => {
  it("renders the ticket with its display name, type and priority", async () => {
    renderList();

    expect(await screen.findByText("Printer broken")).toBeInTheDocument();
    expect(screen.getByText("printer-broken")).toBeInTheDocument();
    expect(mockGetIamTicketsPaginated).toHaveBeenCalled();
  });

  it("links each row to the detail route carrying its organization", async () => {
    renderList();

    const link = await screen.findByRole("link", { name: "printer-broken" });
    expect(link).toHaveAttribute("href", "/tickets/ticket-1?organizationId=org-2");
  });

  it("shows the organization column for a platform admin and resolves its name", async () => {
    renderList();

    await screen.findByText("Printer broken");
    // 行里的 organizationId 必须解析成组织显示名，而不是裸露 UUID。
    expect(await screen.findByText("Acme")).toBeInTheDocument();
    expect(screen.queryByText("org-2")).not.toBeInTheDocument();
  });

  it("deletes with the row's organization instead of the session organization", async () => {
    const user = userEvent.setup();
    const { invalidateSpy } = renderList();
    await screen.findByText("Printer broken");

    const deleteButtons = screen.getAllByRole("button", { name: "delete" });
    await user.click(deleteButtons[deleteButtons.length - 1]);
    const confirm = await waitFor(() => {
      const button = document.querySelector<HTMLElement>(".ant-popconfirm .ant-btn-primary");
      if (!button) throw new Error("delete confirmation did not open");
      return button;
    });
    await user.click(confirm);

    await waitFor(() => expect(mockDeleteIamTicket).toHaveBeenCalledWith("ticket-1", "org-2"));
    await waitFor(() => expect(invalidateSpy).toHaveBeenCalled());
  });

  it("renders the empty state when no ticket matches", async () => {
    mockGetIamTicketsPaginated.mockResolvedValue({ items: [], page: 1, pageSize: 20, total: 0 });
    const { container } = renderList();

    await waitFor(() => expect(container.querySelector(".ant-empty")).not.toBeNull());
    expect(screen.queryByText("Printer broken")).not.toBeInTheDocument();
  });
});
