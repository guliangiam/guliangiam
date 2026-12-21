import { renderHook, waitFor, act } from "@testing-library/react";
import { App } from "antd";
import { QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter } from "react-router-dom";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { createTestQueryClient } from "@/test-utils/render";
import { useConsentPageController } from "./useConsentPageController";

/**
 * 同意页是 OAuth 授权码流程的最后一跳：grant 必须把 code 回传 redirect_uri，
 * deny 必须带 error=access_denied。这里覆盖三个可观察结果：缺少上下文、
 * 应用加载失败、以及同意/拒绝后浏览器被重定向到哪。
 */

const mockLoadResolvedApplication = vi.fn<(args: unknown) => Promise<unknown>>();
const mockRequestDocumentJson = vi.fn<(path: string, init?: RequestInit) => Promise<unknown>>();
const mockMessageError = vi.fn<(content: unknown) => void>();
const mockMessageSuccess = vi.fn<(content: unknown) => void>();

vi.mock("react-i18next", () => ({
  useTranslation: () => ({ t: (key: string) => key, i18n: { language: "en" } }),
}));

vi.mock("@/shared/lib/auth-route-context", () => ({
  resolveAuthApplicationName: () => "console",
}));

vi.mock("@/shared/lib/auth-application-loader", () => ({
  loadResolvedApplication: (args: unknown) => mockLoadResolvedApplication(args),
  loadApplicationDetail: vi.fn<() => Promise<unknown>>(),
}));

vi.mock("@/shared/api/http", async (importOriginal) => {
  const actual = await importOriginal<typeof import("@/shared/api/http")>();
  return {
    ...actual,
    requestDocumentJson: (path: string, init?: RequestInit) => mockRequestDocumentJson(path, init),
  };
});

const app = {
  owner: "admin",
  name: "console",
  displayName: "Console",
  customScopes: [
    { scope: "profile", displayName: "Profile", description: "Basic profile" },
    { scope: "", displayName: "ignored" },
    "not-an-object",
  ],
};

const SEARCH =
  "?client_id=client-1&redirect_uri=https%3A%2F%2Fclient.example.com%2Fcb&response_type=code&scope=openid%20profile%20email&state=state-1&nonce=n-1";

function wrapper(initialEntry: string) {
  const queryClient = createTestQueryClient();
  return ({ children }: { children: React.ReactNode }) => (
    <QueryClientProvider client={queryClient}>
      <App
        component={false}
        message={{ error: mockMessageError, success: mockMessageSuccess } as never}
      >
        <MemoryRouter initialEntries={[initialEntry]}>{children}</MemoryRouter>
      </App>
    </QueryClientProvider>
  );
}

let assign: ReturnType<typeof vi.fn<(url: string) => void>>;

beforeEach(() => {
  vi.clearAllMocks();
  assign = vi.fn<(url: string) => void>();
  Object.defineProperty(window, "location", {
    configurable: true,
    value: { ...window.location, assign, search: SEARCH },
  });
  mockLoadResolvedApplication.mockResolvedValue(app);
  mockRequestDocumentJson.mockResolvedValue({ code: { code: "auth-code-1" } });
});

describe("useConsentPageController", () => {
  it("reports a missing OAuth context when client_id or redirect_uri is absent", () => {
    const { result } = renderHook(() => useConsentPageController(), {
      wrapper: wrapper("/consent/console"),
    });

    expect(result.current).toMatchObject({
      status: "context-error",
      applicationName: "console",
      errorTitle: "consent.missingOAuthContext",
    });
  });

  it("reports a loading state while the application is being resolved", () => {
    mockLoadResolvedApplication.mockReturnValue(new Promise(() => undefined));

    const { result } = renderHook(() => useConsentPageController(), {
      wrapper: wrapper(`/consent/console${SEARCH}`),
    });

    expect(result.current.status).toBe("loading");
  });

  it("reports an invalid application when the lookup fails", async () => {
    mockLoadResolvedApplication.mockRejectedValue(new Error("404"));

    const { result } = renderHook(() => useConsentPageController(), {
      wrapper: wrapper(`/consent/console${SEARCH}`),
    });

    await waitFor(() =>
      expect(result.current).toMatchObject({
        status: "application-error",
        errorTitle: "consent.invalidApplication",
      }),
    );
  });

  it("maps each requested scope onto its declared display name and description", async () => {
    const { result } = renderHook(() => useConsentPageController(), {
      wrapper: wrapper(`/consent/console${SEARCH}`),
    });

    await waitFor(() => expect(result.current.status).toBe("ready"));

    const ready = result.current as Extract<typeof result.current, { status: "ready" }>;
    expect(ready.consentScopes).toEqual([
      { scope: "openid", displayName: "openid", description: "auth:consentNoScopeDesc" },
      { scope: "profile", displayName: "Profile", description: "Basic profile" },
      { scope: "email", displayName: "email", description: "auth:consentNoScopeDesc" },
    ]);
    expect(ready.canGrant).toBe(true);
  });

  it("cannot grant when the client requested no scopes", async () => {
    const { result } = renderHook(() => useConsentPageController(), {
      wrapper: wrapper(
        "/consent/console?client_id=client-1&redirect_uri=https%3A%2F%2Fclient.example.com%2Fcb",
      ),
    });

    await waitFor(() => expect(result.current.status).toBe("ready"));
    expect((result.current as { canGrant: boolean }).canGrant).toBe(false);
  });

  it("grants the consent and redirects to the client with the returned code", async () => {
    const { result } = renderHook(() => useConsentPageController(), {
      wrapper: wrapper(`/consent/console${SEARCH}`),
    });
    await waitFor(() => expect(result.current.status).toBe("ready"));

    await act(async () => {
      await (result.current as { handleGrant: () => Promise<void> }).handleGrant();
    });

    expect(mockRequestDocumentJson).toHaveBeenCalledTimes(1);
    const [path, init] = mockRequestDocumentJson.mock.calls[0];
    expect(path).toBe("/api/v1/auth/consents/grant");
    expect(init?.method).toBe("POST");
    expect(JSON.parse(String(init?.body))).toEqual({
      applicationId: "admin/console",
      grantedScopes: ["openid", "profile", "email"],
    });

    expect(assign).toHaveBeenCalledTimes(1);
    const target = new URL(assign.mock.calls[0][0]);
    expect(target.origin).toBe("https://client.example.com");
    expect(target.pathname).toBe("/cb");
    expect(target.searchParams.get("code")).toBe("auth-code-1");
    expect(target.searchParams.get("state")).toBe("state-1");
  });

  it("surfaces a missing authorization code instead of redirecting", async () => {
    mockRequestDocumentJson.mockResolvedValue({});
    const { result } = renderHook(() => useConsentPageController(), {
      wrapper: wrapper(`/consent/console${SEARCH}`),
    });
    await waitFor(() => expect(result.current.status).toBe("ready"));

    await act(async () => {
      await (result.current as { handleGrant: () => Promise<void> }).handleGrant();
    });

    expect(assign).not.toHaveBeenCalled();
    await waitFor(() => expect(document.body.textContent).toContain("consent.grantedButNoCode"));
  });

  it("reports a localized failure when the grant call rejects", async () => {
    mockRequestDocumentJson.mockRejectedValue(new Error("network"));
    const { result } = renderHook(() => useConsentPageController(), {
      wrapper: wrapper(`/consent/console${SEARCH}`),
    });
    await waitFor(() => expect(result.current.status).toBe("ready"));

    await act(async () => {
      await (result.current as { handleGrant: () => Promise<void> }).handleGrant();
    });

    await waitFor(() => expect(document.body.textContent).not.toBe(""));
    expect(assign).not.toHaveBeenCalled();
  });

  it("denies by redirecting with access_denied and keeps the state", async () => {
    const { result } = renderHook(() => useConsentPageController(), {
      wrapper: wrapper(`/consent/console${SEARCH}`),
    });
    await waitFor(() => expect(result.current.status).toBe("ready"));

    act(() => {
      (result.current as { handleDeny: () => void }).handleDeny();
    });

    expect(assign).toHaveBeenCalledTimes(1);
    const target = new URL(assign.mock.calls[0][0]);
    expect(target.searchParams.get("error")).toBe("access_denied");
    expect(target.searchParams.get("error_description")).toBe("User denied consent");
    expect(target.searchParams.get("state")).toBe("state-1");
    expect(target.searchParams.get("code")).toBeNull();
  });

  it("does nothing when denying without an OAuth context", () => {
    const { result } = renderHook(() => useConsentPageController(), {
      wrapper: wrapper("/consent/console"),
    });

    act(() => {
      (result.current as unknown as { handleDeny?: () => void }).handleDeny?.();
    });

    expect(assign).not.toHaveBeenCalled();
  });
});
