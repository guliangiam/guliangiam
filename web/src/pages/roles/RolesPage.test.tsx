import { render, screen, waitFor } from "@testing-library/react";
import { App } from "antd";
import { QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter } from "react-router-dom";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { useSessionStore } from "@/features/session/session-store";
import { createTestQueryClient } from "@/test-utils/render";
import RolesPage from "./RolesPage";

vi.mock("react-i18next", () => ({
  useTranslation: () => ({ t: (key: string) => key }),
}));

// 列表行 owner 是组织 UUID（toRoleItem: owner = organizationId）。
vi.mock("@/shared/api/iam/role", () => ({
  getRolesPaginated: vi.fn<() => Promise<unknown>>().mockResolvedValue({
    items: [
      {
        id: "role-uuid-1",
        name: "built-in-admin",
        displayName: "Built-in Admin",
        owner: "org-uuid-1",
        isEnabled: true,
      },
    ],
    page: 1,
    pageSize: 50,
    total: 1,
  }),
  deleteRole: vi.fn<() => Promise<unknown>>(),
  importRolesFromExcel: vi.fn<() => Promise<unknown>>(),
}));

vi.mock("@/shared/api/iam/organization", () => ({
  getOrganizationOptions: vi.fn<() => Promise<unknown[]>>().mockResolvedValue([
    {
      id: "org-uuid-1",
      parentId: "",
      name: "built-in",
      slug: "built-in",
      displayName: "Built-in Organization",
      label: "Built-in Organization (built-in)",
      value: "org-uuid-1",
    },
  ]),
}));

vi.mock("@/shared/ui/PermissionGuard", () => ({
  PermissionGuard: ({ children }: { children: React.ReactNode }) => <>{children}</>,
}));

vi.mock("@/shared/hooks/usePermissions", () => ({
  usePermissions: () => ({
    hasAction: () => true,
    hasResource: () => true,
    isLoading: false,
  }),
}));

describe("RolesPage 组织列", () => {
  beforeEach(() => {
    useSessionStore.setState({
      account: { owner: "built-in", name: "admin", isAdmin: false },
      organization: {
        id: "org-uuid-1",
        name: "built-in",
        displayName: "Built-in Organization",
        navItems: [],
        userNavItems: [],
      },
      impersonatedUser: null,
    });
  });

  it("显示组织名而不是组织 UUID", async () => {
    const queryClient = createTestQueryClient();
    render(
      <QueryClientProvider client={queryClient}>
        <MemoryRouter>
          <App component={false}>
            <RolesPage />
          </App>
        </MemoryRouter>
      </QueryClientProvider>,
    );

    await waitFor(() => expect(screen.getByText("built-in-admin")).toBeInTheDocument());
    await waitFor(() => expect(screen.getByText("Built-in Organization")).toBeInTheDocument());
    expect(screen.queryByText("org-uuid-1")).not.toBeInTheDocument();
  });
});
