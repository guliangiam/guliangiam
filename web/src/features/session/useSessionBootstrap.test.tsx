import { act, renderHook, waitFor } from "@testing-library/react";
import { QueryClientProvider } from "@tanstack/react-query";
import type { ReactNode } from "react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { getAuthAccountContext } from "@/shared/api/iam/auth";
import { HttpError } from "@/shared/api/http";
import { useSessionBootstrap } from "./useSessionBootstrap";
import { useSessionStore } from "./session-store";
import { createTestQueryClient } from "@/test-utils/render";

vi.mock("@/shared/api/iam/auth", () => ({
  getAuthAccountContext: vi.fn<typeof getAuthAccountContext>(),
}));

const mockedGetAuthAccountContext = vi.mocked(getAuthAccountContext);

function createWrapper() {
  const queryClient = createTestQueryClient();
  return function Wrapper({ children }: { children: ReactNode }) {
    return <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>;
  };
}

function accountContext() {
  return {
    account: {
      id: "user-1",
      owner: "org-1",
      name: "admin",
      displayName: "Admin",
      avatar: null,
      isAdmin: true,
    },
    organization: {
      id: "org-1",
      name: "org-1",
      displayName: "Org One",
      logoUrl: null,
      faviconUrl: null,
      navItems: [],
      userNavItems: [],
      navGroupOrder: [],
    },
    passwordPolicy: null,
    sessionPolicy: null,
    needUpdatePassword: false,
  };
}

beforeEach(() => {
  mockedGetAuthAccountContext.mockReset();
  useSessionStore.setState({
    account: null,
    organization: null,
    passwordPolicy: null,
    sessionPolicy: null,
    needUpdatePassword: null,
  });
});

describe("useSessionBootstrap", () => {
  it("keeps the shell loading until the account context is synchronized", async () => {
    let resolveRequest: (value: ReturnType<typeof accountContext>) => void = () => undefined;
    mockedGetAuthAccountContext.mockReturnValue(
      new Promise((resolve) => {
        resolveRequest = resolve;
      }),
    );
    const renders: Array<{ isLoading: boolean; account: unknown; organization: unknown }> = [];
    const { result } = renderHook(
      () => {
        const session = useSessionBootstrap();
        renders.push({
          isLoading: session.isLoading,
          account: session.account,
          organization: session.organization,
        });
        return session;
      },
      { wrapper: createWrapper() },
    );

    expect(result.current.isLoading).toBe(true);
    await act(async () => {
      resolveRequest(accountContext());
    });

    await waitFor(() => expect(result.current.account?.name).toBe("admin"));
    expect(result.current.isLoading).toBe(false);
    expect(
      renders.filter((render) => !render.isLoading && (!render.account || !render.organization)),
    ).toEqual([]);
  });

  it.each([401, 503])(
    "keeps the selected organization when a session refetch fails with %i",
    async (status) => {
      mockedGetAuthAccountContext.mockResolvedValueOnce(accountContext());
      const queryClient = createTestQueryClient();
      const wrapper = ({ children }: { children: ReactNode }) => (
        <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>
      );
      const renders: string[] = [];
      const { result } = renderHook(
        () => {
          const session = useSessionBootstrap();
          renders.push(session.organization?.id ?? "none");
          return session;
        },
        { wrapper },
      );
      await waitFor(() => expect(result.current.account?.name).toBe("admin"));

      act(() => {
        useSessionStore.setState({
          organization: {
            id: "org-2",
            name: "org-2",
            displayName: "Org Two",
            navItems: [],
            userNavItems: [],
            navGroupOrder: [],
          },
        });
      });
      mockedGetAuthAccountContext.mockRejectedValue(new HttpError(status, {}));
      await act(async () => {
        await result.current.refetch();
      });
      const renderCount = renders.length;
      await waitFor(() => expect(renders.length).toBeGreaterThan(renderCount));

      expect(queryClient.getQueryState(["session"])?.status).toBe("error");
      expect(queryClient.getQueryState(["session"])?.data).toEqual(accountContext());
      expect(result.current.isBackendUnavailable).toBe(status === 503);
      expect(mockedGetAuthAccountContext).toHaveBeenCalledTimes(status === 503 ? 4 : 2);
      expect(result.current.organization?.id).toBe("org-2");
      expect(renders.slice(renders.lastIndexOf("org-2") + 1)).not.toContain("org-1");
      expect(result.current.account?.name).toBe("admin");
    },
  );

  it.each([401, 503])("recovers when a refetch succeeds after %i", async (status) => {
    mockedGetAuthAccountContext.mockRejectedValueOnce(new HttpError(status, {}));
    const queryClient = createTestQueryClient();
    const wrapper = ({ children }: { children: ReactNode }) => (
      <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>
    );
    const { result } = renderHook(() => useSessionBootstrap(), { wrapper });
    await waitFor(() => expect(result.current.isBackendUnavailable).toBe(status === 503), {
      timeout: 10_000,
    });

    mockedGetAuthAccountContext.mockResolvedValue(accountContext());
    await act(async () => {
      await result.current.refetch();
    });

    await waitFor(() => expect(result.current.account?.name).toBe("admin"));
    expect(result.current.organization?.id).toBe("org-1");
    expect(result.current.isLoading).toBe(false);
    expect(result.current.isBackendUnavailable).toBe(false);
    expect(queryClient.getQueryState(["session"])?.status).toBe("success");
  });

  it("finishes loading and clears an unauthenticated session on 401", async () => {
    mockedGetAuthAccountContext.mockRejectedValue(new HttpError(401, {}));
    const { result } = renderHook(() => useSessionBootstrap(), { wrapper: createWrapper() });

    await waitFor(() => expect(result.current.isLoading).toBe(false));
    expect(result.current.account).toBeNull();
    expect(result.current.organization).toBeNull();
    expect(result.current.isBackendUnavailable).toBe(false);
  });

  it("finishes loading and reports backend unavailability on 503", async () => {
    mockedGetAuthAccountContext.mockRejectedValue(new HttpError(503, {}));
    const { result } = renderHook(() => useSessionBootstrap(), { wrapper: createWrapper() });

    await waitFor(() => expect(result.current.isBackendUnavailable).toBe(true), {
      timeout: 10_000,
    });
    expect(result.current.isLoading).toBe(false);
    expect(result.current.account).toBeNull();
  });
});
