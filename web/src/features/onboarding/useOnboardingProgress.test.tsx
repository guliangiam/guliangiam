import { renderHook, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { useSessionStore } from "@/features/session/session-store";
import { usePermissions } from "@/shared/hooks/usePermissions";
import { getOrganization } from "@/shared/api/iam";
import { getProvidersPaginated } from "@/shared/api/iam/provider-extended";
import { getInvitationsPaginated } from "@/shared/api/iam/invitation";
import { getIamNotificationProvidersPaginated } from "@/shared/api/iam/notification-provider";
import { createTestWrapper } from "@/test-utils/render";

import { useOnboardingProgress } from "./useOnboardingProgress";

vi.mock("@/shared/hooks/usePermissions", () => ({
  usePermissions: vi.fn<() => unknown>(),
}));

vi.mock("@/shared/api/iam", () => ({
  getOrganization: vi.fn<(id: string) => Promise<unknown>>(),
}));

vi.mock("@/shared/api/iam/provider-extended", () => ({
  getProvidersPaginated: vi.fn<(params: unknown) => Promise<unknown>>(),
}));

vi.mock("@/shared/api/iam/invitation", () => ({
  getInvitationsPaginated: vi.fn<(params: unknown) => Promise<unknown>>(),
}));

vi.mock("@/shared/api/iam/notification-provider", () => ({
  getIamNotificationProvidersPaginated: vi.fn<(params: unknown) => Promise<unknown>>(),
}));

const adminAccount = {
  id: "u-admin",
  owner: "built-in",
  name: "admin",
  displayName: "Admin User",
  isAdmin: true,
  organization: { id: "org-1", name: "built-in", displayName: "Acme" },
};

const org = { id: "org-1", name: "built-in", displayName: "Acme" };

function mockPermissions(actions: string[]) {
  const allowed = new Set(actions);
  vi.mocked(usePermissions).mockReturnValue({
    hasAction: (action: string) => allowed.has(action),
  } as ReturnType<typeof usePermissions>);
}

function seedSession() {
  useSessionStore.setState({
    account: adminAccount as never,
    organization: org as never,
  });
}

const ALL_READ_ACTIONS = [
  "organizations:read",
  "provider:read",
  "invitation:read",
  "notification-provider:read",
];

describe("useOnboardingProgress", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    seedSession();
  });

  it("derives done/todo chips from real list totals and organization detail", async () => {
    mockPermissions(ALL_READ_ACTIONS);
    vi.mocked(getOrganization).mockResolvedValue({ displayName: "Acme" } as never);
    vi.mocked(getProvidersPaginated).mockResolvedValue({ total: 2 } as never);
    vi.mocked(getInvitationsPaginated).mockResolvedValue({ total: 0 } as never);
    vi.mocked(getIamNotificationProvidersPaginated).mockResolvedValue({ total: 1 } as never);

    const { result } = renderHook(() => useOnboardingProgress(), {
      wrapper: createTestWrapper(),
    });

    await waitFor(() => expect(result.current.providerStatus).toBe("done"));
    expect(result.current.organizationStatus).toBe("done");
    expect(result.current.invitationStatus).toBe("todo");
    expect(result.current.notificationStatus).toBe("done");
    expect(result.current.profileStatus).toBe("done");
    expect(result.current.isAdmin).toBe(true);
    expect(result.current.isLoading).toBe(false);

    // 计数请求只取 1 条与 total，不拉大列表。
    expect(getProvidersPaginated).toHaveBeenCalledWith(
      expect.objectContaining({ page: 1, pageSize: 1 }),
    );
  });

  it("marks every permission-gated step forbidden and disables its query", () => {
    mockPermissions([]);

    const { result } = renderHook(() => useOnboardingProgress(), {
      wrapper: createTestWrapper(),
    });

    expect(result.current.organizationStatus).toBe("forbidden");
    expect(result.current.providerStatus).toBe("forbidden");
    expect(result.current.invitationStatus).toBe("forbidden");
    expect(result.current.notificationStatus).toBe("forbidden");
    // 个人资料不依赖管理面读权限。
    expect(result.current.profileStatus).toBe("done");

    expect(getOrganization).not.toHaveBeenCalled();
    expect(getProvidersPaginated).not.toHaveBeenCalled();
    expect(getInvitationsPaginated).not.toHaveBeenCalled();
    expect(getIamNotificationProvidersPaginated).not.toHaveBeenCalled();
  });

  it("reports loading (undefined) statuses while the first reads are pending", () => {
    mockPermissions(ALL_READ_ACTIONS);
    vi.mocked(getOrganization).mockReturnValue(new Promise(() => {}));
    vi.mocked(getProvidersPaginated).mockReturnValue(new Promise(() => {}));
    vi.mocked(getInvitationsPaginated).mockReturnValue(new Promise(() => {}));
    vi.mocked(getIamNotificationProvidersPaginated).mockReturnValue(new Promise(() => {}));

    const { result } = renderHook(() => useOnboardingProgress(), {
      wrapper: createTestWrapper(),
    });

    expect(result.current.organizationStatus).toBeUndefined();
    expect(result.current.providerStatus).toBeUndefined();
    expect(result.current.invitationStatus).toBeUndefined();
    expect(result.current.notificationStatus).toBeUndefined();
  });

  it("marks organization todo when display name is missing", async () => {
    mockPermissions(["organizations:read"]);
    vi.mocked(getOrganization).mockResolvedValue({ displayName: "  " } as never);

    const { result } = renderHook(() => useOnboardingProgress(), {
      wrapper: createTestWrapper(),
    });

    await waitFor(() => expect(result.current.organizationStatus).toBe("todo"));
  });
});
