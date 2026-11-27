import { act, renderHook, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { MemoryRouter } from "react-router-dom";
import type { ReactNode } from "react";
import { createTestWrapper } from "@/test-utils/render";
import { useMfaSetupPageController } from "./useMfaSetupPageController";

const mocks = vi.hoisted(() => ({
  getOrganizationIdentityBySlug: vi.fn<(...args: unknown[]) => unknown>(),
  getUserOptions: vi.fn<(...args: unknown[]) => unknown>(),
  getUser: vi.fn<(...args: unknown[]) => unknown>(),
  initiateUserMfaSetup: vi.fn<(...args: unknown[]) => unknown>(),
  verifyUserMfaSetup: vi.fn<(...args: unknown[]) => unknown>(),
  enableUserMfaSetup: vi.fn<(...args: unknown[]) => unknown>(),
  getProvidersPaginated: vi.fn<(...args: unknown[]) => unknown>(),
  storePendingMfaSetup: vi.fn<(...args: unknown[]) => unknown>(),
  consumePendingMfaSetup: vi.fn<(...args: unknown[]) => unknown>(),
}));

vi.mock("@/shared/api/iam/organization", () => ({
  getOrganizationIdentityBySlug: mocks.getOrganizationIdentityBySlug,
}));

vi.mock("@/shared/api/iam/user", () => ({
  getUserOptions: mocks.getUserOptions,
  getUser: mocks.getUser,
  initiateUserMfaSetup: mocks.initiateUserMfaSetup,
  verifyUserMfaSetup: mocks.verifyUserMfaSetup,
  enableUserMfaSetup: mocks.enableUserMfaSetup,
}));

vi.mock("@/shared/api/iam/provider-extended", () => ({
  getProvidersPaginated: mocks.getProvidersPaginated,
}));

vi.mock("@/shared/lib/auth-mfa-setup", () => ({
  buildCompletedMfaSetupLoginUrl: vi.fn<(...args: unknown[]) => unknown>(),
  consumePendingMfaSetup: mocks.consumePendingMfaSetup,
  storePendingMfaSetup: mocks.storePendingMfaSetup,
}));

vi.mock("react-i18next", () => ({
  useTranslation: () => ({ t: (key: string) => key }),
}));

const TestProvider = createTestWrapper();

function Wrapper({ children }: { children: ReactNode }) {
  return (
    <MemoryRouter initialEntries={["/mfa/setup?owner=example&name=alice&mfaType=radius"]}>
      <TestProvider>{children}</TestProvider>
    </MemoryRouter>
  );
}

describe("useMfaSetupPageController RADIUS provider selection", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    mocks.getOrganizationIdentityBySlug.mockResolvedValue({ id: "org-1", slug: "example" });
    mocks.getUserOptions.mockResolvedValue([{ id: "user-1", username: "alice" }]);
    mocks.getUser.mockResolvedValue({
      id: "user-1",
      organizationId: "org-1",
      username: "alice",
      profile: { countryCode: "CN" },
      mfaSetupSummary: [],
    });
    mocks.getProvidersPaginated.mockResolvedValue({
      items: [
        { id: "provider-1", displayName: "Primary RADIUS", enabled: true },
        { id: "provider-2", displayName: "Disabled RADIUS", enabled: false },
      ],
      page: 1,
      pageSize: 100,
      total: 2,
    });
    mocks.initiateUserMfaSetup.mockResolvedValue({
      secret: "provider-1",
      recoveryCodes: ["synthetic-recovery-code"],
    });
  });

  it("loads enabled tenant RADIUS providers and sends the selected provider", async () => {
    const { result } = renderHook(() => useMfaSetupPageController(), { wrapper: Wrapper });

    await waitFor(() => expect(result.current.detailQuery.isSuccess).toBe(true));
    await waitFor(() => expect(result.current.radiusProvidersQuery.isSuccess).toBe(true));

    expect(mocks.getProvidersPaginated).toHaveBeenCalledWith({
      organizationId: "org-1",
      category: "MFA",
      providerType: "radius",
      pageSize: 100,
    });
    expect(result.current.radiusProviderOptions).toEqual([
      { id: "provider-1", displayName: "Primary RADIUS" },
    ]);

    act(() => {
      result.current.form.setFieldsValue({ mfaType: "radius", providerId: "provider-1" });
    });
    await act(async () => {
      await result.current.initiateMutation.mutateAsync({
        owner: "example",
        name: "alice",
        mfaType: "radius",
        providerId: "provider-1",
      });
    });

    expect(mocks.initiateUserMfaSetup).toHaveBeenCalledWith(
      "user-1",
      { mfaType: "radius", providerId: "provider-1" },
      "org-1",
    );
  });
});
