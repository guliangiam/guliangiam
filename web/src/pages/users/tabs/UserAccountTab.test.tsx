import { render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import type { ReactNode } from "react";
import { createTestWrapper } from "@/test-utils/render";
import UserAccountTab from "./UserAccountTab";
import type { UserDetail } from "./types";

vi.mock("react-i18next", () => ({
  useTranslation: () => ({ t: (key: string) => key }),
}));

vi.mock("@/shared/ui/PermissionGuard", () => ({
  PermissionGuard: ({ children }: { children: ReactNode }) => children,
}));

const roleId = "6f1c0d2e-0000-4000-8000-000000000001";
const groupId = "6f1c0d2e-0000-4000-8000-000000000002";

const user = {
  id: "u1",
  username: "alice",
  roleBindings: [{ roleId }],
  groupMemberships: [{ groupId }],
} as unknown as UserDetail;

function bindingHandlers() {
  return {
    onRemoveRole: vi.fn<(roleId: string) => void>(),
    onAddRole: vi.fn<() => void>(),
    onRemoveGroup: vi.fn<(groupId: string) => void>(),
    onAddGroup: vi.fn<() => void>(),
  };
}

describe("UserAccountTab 权限分区", () => {
  // 后端只回 roleId/groupId，名称由页面已加载的角色与用户组目录在前端关联。
  it("renders bound role and group names instead of raw ids", () => {
    render(
      <UserAccountTab
        user={user}
        effectivePermissions={[]}
        roleNameById={new Map([[roleId, "运维管理员"]])}
        groupNameById={new Map([[groupId, "研发组"]])}
        {...bindingHandlers()}
      />,
      { wrapper: createTestWrapper() },
    );

    expect(screen.getByText("运维管理员")).toBeInTheDocument();
    expect(screen.getByText("研发组")).toBeInTheDocument();
    expect(screen.queryByText(roleId)).not.toBeInTheDocument();
    expect(screen.queryByText(groupId)).not.toBeInTheDocument();
  });

  it("keeps the id visible when the catalogue has no match", () => {
    render(
      <UserAccountTab
        user={user}
        effectivePermissions={[]}
        roleNameById={new Map()}
        groupNameById={new Map()}
        {...bindingHandlers()}
      />,
      { wrapper: createTestWrapper() },
    );

    expect(screen.getByText(roleId)).toBeInTheDocument();
    expect(screen.getByText(groupId)).toBeInTheDocument();
  });
});
