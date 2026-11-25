import { describe, it, expect, vi, beforeEach } from "vitest";
import { renderHook, waitFor } from "@testing-library/react";
import { MemoryRouter, Route, Routes } from "react-router-dom";
import { QueryClientProvider } from "@tanstack/react-query";
import type { ReactNode } from "react";
import { createTestQueryClient } from "@/test-utils/render";
import { useSignupPageController } from "./useSignupPageController";
import type { ApplicationPublicDetail } from "@/shared/api/iam/application";

const resolveApplicationMock =
  vi.fn<(ownerSlug: string, appSlug: string) => Promise<ApplicationPublicDetail | null>>();

type EntryResolutionValues = {
  pathSegment: string;
  applicationName: string;
  allowApplicationSlugEntry: boolean;
};

// 入口解析默认按组织段查询，既有断言仍可从 resolveApplicationMock 读参数。
const resolveEntryApplicationMock = vi.fn<
  (values: EntryResolutionValues) => Promise<ApplicationPublicDetail | null>
>((values) => resolveApplicationMock(values.pathSegment, values.applicationName));

vi.mock("react-i18next", () => ({
  useTranslation: () => ({ t: (key: string) => key, i18n: { language: "en" } }),
}));

vi.mock("antd", async (importOriginal) => {
  const actual = await importOriginal<typeof import("antd")>();
  return {
    ...actual,
    App: {
      ...actual.App,
      useApp: () => ({
        message: { success: vi.fn<() => void>(), error: vi.fn<() => void>() },
      }),
    },
  };
});

vi.mock("@/shared/api/iam/application", () => ({
  resolveApplication: (ownerSlug: string, appSlug: string) =>
    resolveApplicationMock(ownerSlug, appSlug),
  resolveEntryApplication: (values: EntryResolutionValues) => resolveEntryApplicationMock(values),
  resolveApplicationBySlugOnly: (appSlug: string) => resolveApplicationMock("", appSlug),
}));

vi.mock("@/shared/api/iam/auth-signup", () => ({
  signup: vi.fn<(...args: unknown[]) => unknown>(),
}));

vi.mock("@/shared/api/iam/invitation", () => ({
  verifyInvitation: vi.fn<(...args: unknown[]) => unknown>(),
}));

let captchaProviderRequired = false;

vi.mock("@/shared/hooks/useCaptchaChallenge", () => ({
  useCaptchaChallenge: () => ({
    required: captchaProviderRequired,
    state: "idle",
    seed: 0,
    token: "",
    captchaId: "",
    setToken: vi.fn<(token: string) => void>(),
    reload: vi.fn<() => void>(),
  }),
}));

function publicApplication(
  overrides: Partial<ApplicationPublicDetail> = {},
): ApplicationPublicDetail {
  return {
    id: "app-1",
    organizationId: "org-1",
    organizationSlug: "my-org",
    slug: "my-app",
    name: "my-app",
    displayName: "My App",
    description: "",
    homepageUrl: "",
    clientId: "client-1",
    logo: "",
    title: "",
    favicon: "",
    isShared: false,
    enableAutoSignin: false,
    enableSignup: true,
    forcedRedirectOrigin: "",
    signupUrl: "",
    forgetUrl: "",
    termsOfUse: "",
    privacyPolicy: "",
    orgChoiceMode: "",
    signinHtml: "",
    signupHtml: "",
    headerHtml: "",
    footerHtml: "",
    customCss: "",
    customHeader: "",
    formCss: "",
    formCssMobile: "",
    formSideHtml: "",
    formBackgroundUrl: "",
    formBackgroundUrlMobile: "",
    formOffset: "2",
    signinMethods: [],
    signinItems: [],
    signupItems: [],
    ...overrides,
  };
}

function renderController(entry: string) {
  const queryClient = createTestQueryClient();
  const wrapper = ({ children }: { children: ReactNode }) => (
    <QueryClientProvider client={queryClient}>
      <MemoryRouter initialEntries={[entry]}>
        <Routes>
          <Route path="/signup/:organizationName" element={children} />
          <Route path="/signup" element={children} />
        </Routes>
      </MemoryRouter>
    </QueryClientProvider>
  );
  return renderHook(() => useSignupPageController(), { wrapper });
}

describe("useSignupPageController application discovery", () => {
  beforeEach(() => {
    resolveApplicationMock.mockReset();
    resolveEntryApplicationMock.mockReset();
    resolveEntryApplicationMock.mockImplementation((values) =>
      resolveApplicationMock(values.pathSegment, values.applicationName),
    );
    captchaProviderRequired = false;
  });

  it("resolves the application through the anonymous public projection", async () => {
    resolveApplicationMock.mockResolvedValue(
      publicApplication({ signupItems: [{ name: "Email", visible: true, required: true }] }),
    );
    const { result } = renderController("/signup/my-org?application=my-app");

    await waitFor(() => {
      expect(result.current.application?.name).toBe("my-app");
    });
    expect(resolveApplicationMock).toHaveBeenCalledWith("my-org", "my-app");
    expect(result.current.signupItems.map((item) => item.name)).toEqual(["Email"]);
  });

  it("falls back to the organization default application without ?application=", async () => {
    resolveApplicationMock.mockResolvedValue(
      publicApplication({ slug: "app-built-in", name: "app-built-in" }),
    );
    renderController("/signup/my-org");

    await waitFor(() => {
      expect(resolveApplicationMock).toHaveBeenCalledWith("my-org", "app-built-in");
    });
  });

  // `/signup/{应用slug}`：路径段是应用 slug，注册归属组织要靠入口解析回传值回填。
  it("backfills the organization from an application-slug entry", async () => {
    resolveApplicationMock.mockResolvedValue(
      publicApplication({ slug: "lims", name: "lims", organizationSlug: "ccbupt" }),
    );
    const { result } = renderController("/signup/lims");

    await waitFor(() => {
      expect(result.current.organizationSlug).toBe("ccbupt");
    });
    expect(resolveEntryApplicationMock).toHaveBeenCalledWith({
      pathSegment: "lims",
      applicationName: "app-built-in",
      allowApplicationSlugEntry: true,
    });
  });

  it("does not treat a query-selected organization as an application-slug entry", async () => {
    resolveApplicationMock.mockResolvedValue(publicApplication());
    renderController("/signup?organization=my-org&application=my-app");

    await waitFor(() => {
      expect(resolveApplicationMock).toHaveBeenCalledWith("my-org", "my-app");
    });
    expect(resolveEntryApplicationMock.mock.calls[0]?.[0].allowApplicationSlugEntry).toBe(false);
  });

  it("keeps platform defaults when the application cannot be resolved", async () => {
    resolveApplicationMock.mockResolvedValue(null);
    const { result } = renderController("/signup/my-org?application=missing");

    await waitFor(() => {
      expect(result.current.application).toBeNull();
    });
    expect(result.current.signupDisabled).toBe(false);
    expect(result.current.signupItems.length).toBeGreaterThan(0);
    expect(result.current.outerBackground).toContain("var(--gl-color-bg)");
  });

  it("disables signup when the application turns enableSignup off", async () => {
    resolveApplicationMock.mockResolvedValue(publicApplication({ enableSignup: false }));
    const { result } = renderController("/signup/my-org?application=my-app");

    await waitFor(() => {
      expect(result.current.signupDisabled).toBe(true);
    });
  });

  it("derives shell presentation from the same rules as the login page", async () => {
    resolveApplicationMock.mockResolvedValue(
      publicApplication({
        formBackgroundUrl: "https://cdn.example.com/bg.png",
        formOffset: "4",
        signupHtml: "<div>full page</div>",
      }),
    );
    const { result } = renderController("/signup/my-org?application=my-app");

    await waitFor(() => {
      expect(result.current.outerBackground).toContain("url(https://cdn.example.com/bg.png)");
    });
    expect(result.current.isSplitLayout).toBe(true);
    expect(result.current.formPositionStyles).toEqual({
      justifyContent: "center",
      alignItems: "stretch",
    });
    expect(result.current.customSignupHtml).toBe("<div>full page</div>");
  });
});

describe("useSignupPageController captcha gating", () => {
  beforeEach(() => {
    resolveApplicationMock.mockReset();
    resolveEntryApplicationMock.mockReset();
    resolveEntryApplicationMock.mockImplementation((values) =>
      resolveApplicationMock(values.pathSegment, values.applicationName),
    );
    captchaProviderRequired = false;
  });

  it("follows the organization captcha provider when the app has no Captcha signup item", async () => {
    captchaProviderRequired = true;
    resolveApplicationMock.mockResolvedValue(
      publicApplication({ signupItems: [{ name: "Email", visible: true, required: false }] }),
    );
    const { result } = renderController("/signup/my-org?application=my-app");

    await waitFor(() => {
      expect(result.current.application?.name).toBe("my-app");
    });
    expect(result.current.captchaRequired).toBe(true);
  });

  it("turns the challenge off when the app hides its Captcha signup item", async () => {
    captchaProviderRequired = true;
    resolveApplicationMock.mockResolvedValue(
      publicApplication({
        signupItems: [{ name: "Captcha", visible: false, required: false }],
      }),
    );
    const { result } = renderController("/signup/my-org?application=my-app");

    await waitFor(() => {
      expect(result.current.application?.name).toBe("my-app");
    });
    expect(result.current.captchaRequired).toBe(false);
  });

  it("never demands a challenge when the organization has no captcha provider", async () => {
    captchaProviderRequired = false;
    resolveApplicationMock.mockResolvedValue(
      publicApplication({
        signupItems: [{ name: "Captcha", visible: true, required: true }],
      }),
    );
    const { result } = renderController("/signup/my-org?application=my-app");

    await waitFor(() => {
      expect(result.current.application?.name).toBe("my-app");
    });
    expect(result.current.captchaRequired).toBe(false);
  });
});
