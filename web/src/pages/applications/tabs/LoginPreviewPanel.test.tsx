import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { fireEvent, render, waitFor } from "@testing-library/react";
import { createTestWrapper } from "@/test-utils/render";
import { LoginPreviewPanel, type PreviewBreakpoint } from "./LoginPreviewPanel";
import type { SigninItem } from "@/shared/api/iam/application";
import type { ApplicationItem } from "@/shared/types/domain";

const browserCaps = vi.hoisted(() => ({
  current: {
    isSecureContext: true,
    supportsWebAuthn: true,
    hasMediaDevices: true,
    supportsPlatformAuth: true,
  },
}));

vi.mock("@/shared/hooks/useBrowserCapabilities", () => ({
  useBrowserCapabilities: () => browserCaps.current,
}));

// 真实登录页的验证码 widget（LoginSigninContent 同款 lazy 引入）：预览必须走同一模块，
// 这里用带标记的替身证明「渲染的是真实组件入口」而非 preview 专用空实现。
vi.mock("@/pages/auth/CaptchaWidget", () => ({
  CaptchaWidget: () => <div className="real-captcha-widget" />,
}));

vi.mock("@/shared/lib/auth-captcha-shim", () => ({
  getCaptcha: vi.fn<(...args: unknown[]) => unknown>(async () => ({
    id: "captcha-preview-1",
    type: "tcaptcha",
    captchaImage: null,
    captchaImageSub: null,
    shape: null,
  })),
  getCaptchaStatus: vi.fn<(...args: unknown[]) => unknown>(async () => ({
    providerType: "tcaptcha",
    siteKey: "site-key-preview",
    required: true,
  })),
  getCaptchaClientSecret: () => "",
}));

function renderPanel(
  props: Partial<Parameters<typeof LoginPreviewPanel>[0]> & { breakpoint?: PreviewBreakpoint } = {},
) {
  const { breakpoint, ...rest } = props;
  return render(<LoginPreviewPanel compactBreakpoint={breakpoint} {...rest} />, {
    wrapper: createTestWrapper(),
  });
}

function shell(container: HTMLElement) {
  return container.querySelector<HTMLElement>(".login-content");
}

// FE-B-17：登录/注册两帧的默认视图与高度来源必须对称，且背景回退裁决与真实壳同一函数，
// 否则「预览里看到的」和「线上跑出来的」会出现确定性偏差。
describe("LoginPreviewPanel 与真实页的一致性", () => {
  it("defaults to the desktop view like the signup frame", () => {
    const { container } = renderPanel({
      formBackgroundUrl: "https://cdn.example.com/desktop.png",
      formBackgroundUrlMobile: "https://cdn.example.com/mobile.png",
    });
    expect(shell(container)?.style.background).toContain("desktop.png");
    expect(shell(container)?.style.background).not.toContain("mobile.png");
  });

  it("switches to the mobile view when the frame is pinned to mobile", () => {
    const { container } = renderPanel({
      breakpoint: "mobile",
      formBackgroundUrl: "https://cdn.example.com/desktop.png",
      formBackgroundUrlMobile: "https://cdn.example.com/mobile.png",
    });
    expect(shell(container)?.style.background).toContain("mobile.png");
  });

  it("fills the embedded frame instead of keeping the standalone fixed viewport", () => {
    const embedded = renderPanel({ compact: true });
    expect(shell(embedded.container)?.style.minHeight).toBe("100%");

    const standalone = renderPanel();
    expect(shell(standalone.container)?.style.minHeight).toBe("560px");
  });

  it("drops a background url that could break out of the inline url() token", () => {
    const { container } = renderPanel({
      formBackgroundUrl: 'https://a.example/1.png") , url(https://evil.example/2.png',
    });
    const background = shell(container)?.style.background ?? "";
    expect(background).not.toContain("evil.example");
    expect(background).not.toContain("a.example");
  });

  it("respects the visibility of the configured signin items", () => {
    const signinItems = [
      { name: "Username", visible: true },
      { name: "Password", visible: true },
      { name: "Login button", visible: true },
    ] as unknown as SigninItem[];
    // DES-015 §4.4：允许口令时 Password 强制可见，配置 visible:false 不会隐藏它。
    const withHiddenPassword = [
      { name: "Username", visible: true },
      { name: "Password", visible: false },
      { name: "Login button", visible: true },
    ] as unknown as SigninItem[];
    const allowed = renderPanel({ signinItems: withHiddenPassword });
    expect(allowed.container.querySelector("input#username")).toBeTruthy();
    expect(allowed.container.querySelector("input#password")).toBeTruthy();

    // 只有四态判定为 SSO-only（显式非空且不含口令）时才隐藏口令字段。
    const ssoOnly = renderPanel({ signinItems, signinMethods: ["oidc"] });
    expect(ssoOnly.container.querySelector("input#username")).toBeTruthy();
    expect(ssoOnly.container.querySelector("input#password")).toBeNull();
  });
});

// 与 getSigninMethodTabs 的固定 tab 顺序一致（password/ldap/verificationCode/webauthn/faceId/qrcode），
// 用下标取状态可避免断言绑定 i18n 文案。
function tabDisabledStates(container: HTMLElement): boolean[] {
  return Array.from(container.querySelectorAll<HTMLElement>(".ant-tabs-tab")).map((tab) =>
    tab.classList.contains("ant-tabs-tab-disabled"),
  );
}

const FORM_ITEMS = [
  { name: "Signin methods", visible: true },
  { name: "Username", visible: true },
  { name: "Password", visible: true },
  { name: "Login button", visible: true },
] as unknown as SigninItem[];

function savedAppProps() {
  return { applicationId: "app-1", organizationId: "org-1", clientId: "client-1" };
}

describe("LoginPreviewPanel 复用真实登录页的派生输入（OPEN-FE-12）", () => {
  beforeEach(() => {
    browserCaps.current = {
      isSecureContext: true,
      supportsWebAuthn: true,
      hasMediaDevices: true,
      supportsPlatformAuth: true,
    };
  });

  afterEach(() => {
    vi.clearAllMocks();
  });

  it("keeps the WebAuthn tab enabled in a capable secure browser, like the real page", () => {
    const { container } = renderPanel({ signinItems: FORM_ITEMS, ...savedAppProps() });
    const states = tabDisabledStates(container);
    expect(states).toHaveLength(6);
    expect(states[3]).toBe(false);
  });

  it("disables the WebAuthn tab when the browser probe reports no support", () => {
    browserCaps.current = { ...browserCaps.current, supportsWebAuthn: false };
    const { container } = renderPanel({ signinItems: FORM_ITEMS, ...savedAppProps() });
    expect(tabDisabledStates(container)[3]).toBe(true);
  });

  it("enables Face ID only when the application binds a FaceId provider", () => {
    const bound = renderPanel({
      signinItems: FORM_ITEMS,
      ...savedAppProps(),
      providers: [
        { provider: { name: "face-1", displayName: "Face", category: "FaceId" } },
      ] as unknown as ApplicationItem["providers"],
    });
    expect(tabDisabledStates(bound.container)[4]).toBe(false);

    const unbound = renderPanel({ signinItems: FORM_ITEMS, ...savedAppProps() });
    expect(tabDisabledStates(unbound.container)[4]).toBe(true);
  });

  it("enables the QR tab once the saved application carries id and organizationId", () => {
    const saved = renderPanel({ signinItems: FORM_ITEMS, ...savedAppProps() });
    expect(tabDisabledStates(saved.container)[5]).toBe(false);

    const unsaved = renderPanel({ signinItems: FORM_ITEMS });
    expect(tabDisabledStates(unsaved.container)[5]).toBe(true);
  });

  it("renders the application's own bound providers instead of a fixed sample trio", () => {
    const { container, queryByText } = renderPanel({
      signinItems: [
        ...FORM_ITEMS,
        { name: "Providers", visible: true, rule: "small" },
      ] as unknown as SigninItem[],
      providers: [
        {
          provider: { name: "okta", displayName: "Okta", category: "OAuth", type: "OAuth" },
          canSignIn: true,
          rule: "small",
        },
      ] as unknown as ApplicationItem["providers"],
      ...savedAppProps(),
    });
    expect(container.textContent).toContain("Okta");
    expect(queryByText("Google")).toBeNull();
    expect(queryByText("WeChat")).toBeNull();
    expect(queryByText("Apple")).toBeNull();
  });

  it("renders no provider entry when the application binds no visible provider", () => {
    const { queryByText } = renderPanel({
      signinItems: [...FORM_ITEMS, { name: "Providers", visible: true }] as unknown as SigninItem[],
    });
    expect(queryByText("Google")).toBeNull();
    expect(queryByText("WeChat")).toBeNull();
  });

  it("drives the Captcha item through the real captcha flow and widget", async () => {
    const { container } = renderPanel({
      signinItems: [...FORM_ITEMS, { name: "Captcha", visible: true }] as unknown as SigninItem[],
      providers: [
        {
          provider: { name: "cap-1", displayName: "Cap", category: "Captcha" },
          rule: "Always",
        },
      ] as unknown as ApplicationItem["providers"],
      ...savedAppProps(),
    });
    // 真实链路在拿到用户名后才做风险查询（useCaptchaFlow 的 enabled 条件），
    // 预览与真实页同一门控，因此测试先输入用户名再等 widget。
    const username = container.querySelector<HTMLInputElement>("input#username");
    expect(username).toBeTruthy();
    fireEvent.change(username, { target: { value: "alice" } });
    await waitFor(() => {
      expect(container.querySelector(".real-captcha-widget")).toBeTruthy();
    });
  });

  it("hides the header language switch when the organization offers a single language", () => {
    const { container } = renderPanel({
      compact: true,
      signinItems: [...FORM_ITEMS, { name: "Languages", visible: true }] as unknown as SigninItem[],
      organizationLanguages: ["zh-CN"],
    });
    expect(container.querySelectorAll(".ant-select").length).toBe(0);
  });

  it("shows the header language switch with the organization's own language list", () => {
    const { container } = renderPanel({
      compact: true,
      signinItems: [...FORM_ITEMS, { name: "Languages", visible: true }] as unknown as SigninItem[],
      organizationLanguages: ["zh-CN", "en", "ja"],
    });
    expect(container.querySelectorAll(".ant-select").length).toBe(1);
  });

  it("renders custom signin HTML through the real shell without an extra notice", () => {
    const { container } = renderPanel({
      signinHtml: '<p class="preview-signin-marker">custom page</p>',
    });
    expect(container.querySelector(".preview-signin-marker")).toBeTruthy();
    expect(container.querySelector(".ant-alert")).toBeNull();
  });

  // OPEN-FE-12：注册/找回密码入口的 URL 与开关同样来自应用配置（真实页 getSignupUrl /
  // getForgetPasswordUrl），预览不得再造固定值。
  it("uses the application's own signup and forgot-password sources", () => {
    const configured = renderPanel({
      signinItems: [
        ...FORM_ITEMS,
        { name: "Signup link", visible: true },
        { name: "Forgot password?", visible: true },
      ] as unknown as SigninItem[],
      signupUrl: "/signup/acme",
      forgetUrl: "https://help.example.com/reset",
      enableSignUp: true,
      ...savedAppProps(),
    });
    const hrefs = Array.from(configured.container.querySelectorAll("a")).map((a) =>
      a.getAttribute("href"),
    );
    expect(hrefs.some((href) => href === "https://help.example.com/reset")).toBe(true);
    expect(hrefs.some((href) => (href ?? "").startsWith("/signup/acme"))).toBe(true);

    const disabled = renderPanel({
      signinItems: [
        ...FORM_ITEMS,
        { name: "Signup link", visible: true },
        { name: "Forgot password?", visible: true },
      ] as unknown as SigninItem[],
      signupUrl: "/signup/acme",
      enableSignUp: false,
      ...savedAppProps(),
    });
    expect(
      Array.from(disabled.container.querySelectorAll("a")).some((a) =>
        (a.getAttribute("href") ?? "").startsWith("/signup/"),
      ),
    ).toBe(false);
  });
});
