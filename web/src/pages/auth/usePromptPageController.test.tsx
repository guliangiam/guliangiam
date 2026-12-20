import { act, renderHook, waitFor } from "@testing-library/react";
import { App } from "antd";
import { QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter } from "react-router-dom";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { createTestQueryClient } from "@/test-utils/render";
import { usePromptPageController } from "./usePromptPageController";

/**
 * Prompt 控制器的状态机只有五个出口：loading / session-error / application-error /
 * user-error / ready。错判任何一个出口，用户要么看到空白页，要么在不需要补资料时
 * 被拦住。这里逐个驱动这些出口，并验证提交与绑定第三方账号的分支。
 */

const state = {
  session: vi.fn<() => Promise<unknown>>(),
  application: vi.fn<(name: string) => Promise<unknown>>(),
  promptState: vi.fn<(args: unknown) => Promise<unknown>>(),
  addressOptions: vi.fn<(app: unknown) => Promise<unknown[]>>(),
  affiliationOptions: vi.fn<(args: unknown) => Promise<unknown[]>>(),
  submitPromptResponse: vi.fn<(args: unknown) => Promise<unknown>>(),
  startDirectProviderSignin: vi.fn<(args: unknown) => Promise<unknown>>(),
  /** 只允许服务端草稿覆盖一次，之后的本地编辑必须保留。 */
  applyIncoming: true,
};

vi.mock("react-i18next", () => ({
  useTranslation: () => ({ t: (key: string) => key, i18n: { language: "en" } }),
}));

vi.mock("@/shared/lib/auth-route-context", () => ({
  resolveAuthApplicationName: () => "console",
}));

vi.mock("@/shared/lib/auth-prompt-data", () => ({
  loadPromptSession: () => state.session(),
  loadPromptApplication: (name: string) => state.application(name),
  loadPromptAddressOptions: (app: unknown) => state.addressOptions(app),
  loadPromptAffiliationOptions: (args: unknown) => state.affiliationOptions(args),
}));

vi.mock("@/shared/lib/auth-prompt-state", () => ({
  loadPromptUserStateDetails: (args: unknown) => state.promptState(args),
}));

vi.mock("@/shared/lib/auth-prompt-submit", () => ({
  getPromptUserSignature: (user: unknown) => JSON.stringify(user),
  shouldApplyIncomingPromptUser: () => state.applyIncoming,
  submitPromptResponse: (args: unknown) => state.submitPromptResponse(args),
}));

vi.mock("@/shared/lib/auth-provider-signin", () => ({
  startDirectProviderSignin: (args: unknown) => state.startDirectProviderSignin(args),
}));

function wrapper() {
  const queryClient = createTestQueryClient();
  return ({ children }: { children: React.ReactNode }) => (
    <QueryClientProvider client={queryClient}>
      <App component={false}>
        <MemoryRouter initialEntries={["/prompt/console?client_id=c1"]}>{children}</MemoryRouter>
      </App>
    </QueryClientProvider>
  );
}

const session = {
  account: { owner: "admin", name: "bob", displayName: "Bob" },
  organization: { name: "built-in", displayName: "Built-in" },
};

const promptApplication = {
  owner: "admin",
  name: "console",
  displayName: "Console",
  affiliationUrl: "https://addr.example.com|https://aff.example.com",
  providers: [
    {
      name: "github-main",
      provider: { name: "github-main", type: "GitHub", category: "OAuth" },
      prompted: true,
    },
  ],
  signupItems: [
    { name: "Affiliation", visible: true, prompted: true },
    { name: "Country/Region", visible: true, prompted: true },
  ],
};

const promptUser = {
  owner: "admin",
  name: "bob",
  countryCode: "US",
  region: "",
  affiliation: "Acme",
  address: ["US", "CA"],
  github: "octocat",
  score: 3,
};

beforeEach(() => {
  vi.clearAllMocks();
  state.applyIncoming = true;
  state.session.mockResolvedValue(session);
  state.application.mockResolvedValue(promptApplication);
  state.promptState.mockResolvedValue({ promptUser, user: { id: "user-1" } });
  state.addressOptions.mockResolvedValue([{ label: "US", value: "US" }]);
  state.affiliationOptions.mockResolvedValue([{ id: 1, name: "Acme" }]);
  state.submitPromptResponse.mockResolvedValue(undefined);
  state.startDirectProviderSignin.mockResolvedValue(undefined);
});

describe("usePromptPageController", () => {
  it("stays in loading until the session, application and profile are all resolved", () => {
    state.session.mockReturnValue(new Promise(() => undefined));

    const { result } = renderHook(() => usePromptPageController(), { wrapper: wrapper() });

    expect(result.current).toMatchObject({ status: "loading", applicationName: "console" });
  });

  it("reports a session error when the account context cannot be loaded", async () => {
    state.session.mockRejectedValue(new Error("401"));

    const { result } = renderHook(() => usePromptPageController(), { wrapper: wrapper() });

    await waitFor(() =>
      expect(result.current).toMatchObject({
        status: "session-error",
        errorTitle: "prompt.sessionInvalid",
      }),
    );
  });

  it("reports an application error when the app does not need a prompt page", async () => {
    state.application.mockResolvedValue({ owner: "admin", name: "console", providers: [] });

    const { result } = renderHook(() => usePromptPageController(), { wrapper: wrapper() });

    await waitFor(() =>
      expect(result.current).toMatchObject({
        status: "application-error",
        errorTitle: "prompt.applicationNotPromptable",
      }),
    );
  });

  it("reports a user error when no profile draft can be built", async () => {
    state.promptState.mockResolvedValue({ promptUser: null, user: null });

    const { result } = renderHook(() => usePromptPageController(), { wrapper: wrapper() });

    await waitFor(() =>
      expect(result.current).toMatchObject({
        status: "user-error",
        errorTitle: "prompt.userProfileNotLoaded",
      }),
    );
  });

  it("exposes the prompted providers, affiliation and region flags when ready", async () => {
    const { result } = renderHook(() => usePromptPageController(), { wrapper: wrapper() });

    await waitFor(() => expect(result.current.status).toBe("ready"));

    const ready = result.current as Extract<typeof result.current, { status: "ready" }>;
    expect(ready.applicationName).toBe("console");
    expect(ready.promptedProviderItems).toHaveLength(1);
    expect(ready.shouldPromptAffiliation).toBe(true);
    expect(ready.shouldPromptRegion).toBe(true);
    expect(ready.shouldUseStructuredAffiliationInputs).toBe(true);
    expect(ready.draftUser.github).toBe("octocat");
    // region 为空 => country/region 项未完成。
    expect(ready.canSubmit).toBe(false);
  });

  it("loads address and affiliation options for the structured affiliation input", async () => {
    const { result } = renderHook(() => usePromptPageController(), { wrapper: wrapper() });

    await waitFor(() =>
      expect(
        (result.current as { addressOptions?: unknown[] }).addressOptions?.length,
      ).toBeGreaterThan(0),
    );
    expect(state.addressOptions).toHaveBeenCalled();
  });

  it("falls back to free-form affiliation input when the options fail to load", async () => {
    state.addressOptions.mockRejectedValue(new Error("offline"));

    const { result } = renderHook(() => usePromptPageController(), { wrapper: wrapper() });
    await waitFor(() => expect(result.current.status).toBe("ready"));

    const ready = result.current as Extract<typeof result.current, { status: "ready" }>;
    expect(ready.hasAffiliationOptionsError).toBe(true);
    expect(ready.shouldUseStructuredAffiliationInputs).toBe(false);
  });

  it("merges updated fields into the draft without dropping the others", async () => {
    const { result } = renderHook(() => usePromptPageController(), { wrapper: wrapper() });
    await waitFor(() => expect(result.current.status).toBe("ready"));

    // 服务端草稿已经应用过一次，后续编辑不应再被覆盖。
    state.applyIncoming = false;
    act(() => {
      (result.current as { updateDraftUser: (fields: object) => void }).updateDraftUser({
        region: "CA",
      });
    });

    const ready = result.current as Extract<typeof result.current, { status: "ready" }>;
    expect(ready.draftUser.region).toBe("CA");
    expect(ready.draftUser.github).toBe("octocat");
    expect(ready.canSubmit).toBe(true);
  });

  it("never mutates the draft when it is still null", async () => {
    state.promptState.mockResolvedValue({ promptUser: null, user: null });
    const { result } = renderHook(() => usePromptPageController(), { wrapper: wrapper() });
    await waitFor(() => expect(result.current.status).toBe("user-error"));

    const controller = result.current as unknown as {
      updateDraftUser?: (fields: object) => void;
    };
    expect(controller.updateDraftUser).toBeUndefined();
  });

  it("submits the answered draft with the resolved region user id", async () => {
    const { result } = renderHook(() => usePromptPageController(), { wrapper: wrapper() });
    await waitFor(() => expect(result.current.status).toBe("ready"));

    await act(async () => {
      await (result.current as { handleSubmit: () => Promise<void> }).handleSubmit();
    });

    expect(state.submitPromptResponse).toHaveBeenCalledTimes(1);
    expect(state.submitPromptResponse.mock.calls[0][0]).toMatchObject({
      shouldPromptRegion: true,
      regionUserId: "user-1",
      fallbackOwner: "admin",
    });
  });

  it("reports a localized failure when saving the profile rejects", async () => {
    state.submitPromptResponse.mockRejectedValue(new Error("conflict"));
    const { result } = renderHook(() => usePromptPageController(), { wrapper: wrapper() });
    await waitFor(() => expect(result.current.status).toBe("ready"));

    await act(async () => {
      await (result.current as { handleSubmit: () => Promise<void> }).handleSubmit();
    });

    const ready = result.current as Extract<typeof result.current, { status: "ready" }>;
    expect(ready.isSubmitting).toBe(false);
  });

  it("links a prompted provider through the shared signin starter", async () => {
    const { result } = renderHook(() => usePromptPageController(), { wrapper: wrapper() });
    await waitFor(() => expect(result.current.status).toBe("ready"));

    const ready = result.current as Extract<typeof result.current, { status: "ready" }>;
    await act(async () => {
      await ready.handleLinkProvider(ready.promptedProviderItems[0]);
    });

    expect(state.startDirectProviderSignin).toHaveBeenCalledTimes(1);
    expect(state.startDirectProviderSignin.mock.calls[0][0]).toMatchObject({
      method: "link",
      provider: { type: "GitHub" },
    });
  });

  it("clears the linking state and reports when the provider cannot be started", async () => {
    state.startDirectProviderSignin.mockRejectedValue(new Error("unsupported"));
    const { result } = renderHook(() => usePromptPageController(), { wrapper: wrapper() });
    await waitFor(() => expect(result.current.status).toBe("ready"));

    const ready = result.current as Extract<typeof result.current, { status: "ready" }>;
    await act(async () => {
      await ready.handleLinkProvider(ready.promptedProviderItems[0]);
    });

    const after = result.current as Extract<typeof result.current, { status: "ready" }>;
    expect(after.isLinkingProvider).toBeNull();
  });
});
