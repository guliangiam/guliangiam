import { render, screen, waitFor } from "@testing-library/react";
import { App } from "antd";
import { QueryClientProvider } from "@tanstack/react-query";
import { createMemoryRouter, RouterProvider } from "react-router-dom";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { useSessionStore } from "@/features/session/session-store";
import { createTestQueryClient } from "@/test-utils/render";
import RoleDetailPage from "./RoleDetailPage";

vi.mock("react-i18next", () => ({
  useTranslation: () => ({ t: (key: string) => key }),
}));

// owner 是组织 UUID；roleIds 是角色 UUID，需分别解析为组织名/角色名展示。
vi.mock("@/shared/api/iam/role", () => ({
  getRoles: vi.fn<() => Promise<unknown[]>>().mockResolvedValue([
    {
      id: "role-uuid-1",
      name: "built-in-admin",
      displayName: "Built-in Admin",
      owner: "org-uuid-1",
      isEnabled: true,
    },
    {
      id: "role-uuid-2",
      name: "dev",
      displayName: "Dev",
      owner: "org-uuid-1",
      isEnabled: true,
    },
  ]),
  getRole: vi.fn<() => Promise<unknown>>().mockResolvedValue({
    id: "role-uuid-1",
    displayName: "Built-in Admin",
    description: "",
    users: [],
    groups: [],
    roleIds: ["role-uuid-2"],
    domains: [],
    isEnabled: true,
    revision: 1,
  }),
  updateRole: vi.fn<() => Promise<unknown>>(),
  deleteRole: vi.fn<() => Promise<unknown>>(),
}));

vi.mock("@/shared/api/iam", () => ({
  getUserOptions: vi.fn<() => Promise<unknown[]>>().mockResolvedValue([]),
  getGroups: vi.fn<() => Promise<unknown[]>>().mockResolvedValue([]),
  getRoleOptions: vi.fn<() => Promise<unknown[]>>().mockResolvedValue([]),
  getEnforcerPolicies: vi.fn<() => Promise<unknown[]>>().mockResolvedValue([]),
  replaceEnforcerPolicies: vi.fn<() => Promise<unknown>>(),
  reloadIamEnforcerPolicy: vi.fn<() => Promise<unknown>>(),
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

// 叶子选择器不渲染选中值，避免 UUID 文本干扰「不应显示 UUID」断言。
vi.mock("@/shared/ui/UserPaginateSelect", () => ({
  UserPaginateSelect: () => <select aria-label="users-select" />,
}));
vi.mock("@/shared/ui/GroupPaginateSelect", () => ({
  GroupPaginateSelect: () => <select aria-label="groups-select" />,
}));
vi.mock("@/shared/ui/RolePaginateSelect", () => ({
  RolePaginateSelect: () => <select aria-label="roles-select" />,
}));

function renderPage() {
  const queryClient = createTestQueryClient();
  const router = createMemoryRouter(
    [
      {
        path: "/roles/:organizationName/:roleName",
        element: (
          <QueryClientProvider client={queryClient}>
            <App component={false}>
              <RoleDetailPage />
            </App>
          </QueryClientProvider>
        ),
      },
    ],
    { initialEntries: ["/roles/org-uuid-1/built-in-admin"] },
  );
  return render(<RouterProvider router={router} />);
}

describe("RoleDetailPage UUID 显示名", () => {
  beforeEach(() => {
    useSessionStore.setState({
      account: { owner: "built-in", name: "admin", isAdmin: true },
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

  it("组织字段显示组织名而不是 UUID", async () => {
    renderPage();
    await waitFor(() => expect(screen.getByText("built-in-admin")).toBeInTheDocument());
    await waitFor(() => expect(screen.getByText("Built-in Organization")).toBeInTheDocument());
    expect(screen.queryByText("org-uuid-1")).not.toBeInTheDocument();
  });

  it("嵌套角色子表显示角色名而不是角色 UUID", async () => {
    renderPage();
    await waitFor(() => expect(screen.getAllByText("role.nestedRoles").length).toBeGreaterThan(0));
    await waitFor(() => expect(screen.getByText("Dev")).toBeInTheDocument());
    expect(screen.queryByText("role-uuid-2")).not.toBeInTheDocument();
  });
});
