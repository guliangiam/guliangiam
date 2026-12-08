import { describe, expect, it } from "vitest";
import { render } from "@testing-library/react";
import { createTestWrapper } from "@/test-utils/render";
import { SignupPreviewFrame } from "./SignupPreviewFrame";

function renderFrame(props: Partial<Parameters<typeof SignupPreviewFrame>[0]> = {}) {
  return render(<SignupPreviewFrame {...props} />, { wrapper: createTestWrapper() });
}

describe("SignupPreviewFrame shell parity", () => {
  // 回归：注册预览曾只渲染 gl-auth-panel + signupItems，背景/CSS/位置等壳定制
  // 完全不反映，与真实注册页（LoginShellLayout）漂移。现与登录预览同一壳渲染链。
  it("injects scoped customCss through the shared shell", () => {
    const { container } = renderFrame({ customCss: ".gl-panel { border-radius: 4px; }" });
    const styles = Array.from(container.querySelectorAll("style"));
    expect(styles.some((s) => s.textContent?.includes(".login-content .gl-panel"))).toBe(true);
  });

  it("reflects the desktop background image on the shell", () => {
    const { container } = renderFrame({ formBackgroundUrl: "https://cdn.example.com/bg.png" });
    const shell = container.querySelector<HTMLElement>(".login-content");
    expect(shell?.style.background).toContain("cdn.example.com");
  });

  it("uses the mobile background image at the mobile breakpoint", () => {
    const { container } = renderFrame({
      compactBreakpoint: "mobile",
      formBackgroundUrl: "https://cdn.example.com/desktop.png",
      formBackgroundUrlMobile: "https://cdn.example.com/mobile.png",
    });
    const shell = container.querySelector<HTMLElement>(".login-content");
    expect(shell?.style.background).toContain("mobile.png");
    expect(shell?.style.background).not.toContain("desktop.png");
  });

  it("renders the full-page signupHtml override instead of the shell", () => {
    const { container } = renderFrame({ signupHtml: "<div>custom signup page</div>" });
    expect(container.querySelector(".login-signin-html-page")?.textContent).toContain(
      "custom signup page",
    );
    expect(container.querySelector(".login-content")).toBeNull();
  });

  it("renders the signup form heading and submit action", () => {
    const { container } = renderFrame();
    expect(container.querySelector(".gl-auth-form__title")).toBeTruthy();
    // 预览帧嵌在详情页外层 Form 内：不得产生嵌套 <form>（浏览器会丢弃内层表单，
    // 提交按钮失效）；提交按钮为 type=button 经 form store 触发。
    expect(container.querySelector("form")).toBeNull();
    const submit = container.querySelector<HTMLButtonElement>("button.ant-btn-primary");
    expect(submit).toBeTruthy();
    expect(submit?.type).toBe("button");
  });

  // 回归：副标题曾把 <strong> React 元素传给返回字符串的 t()，org 插值被
  // 字符串化为 "[object Object]"。现经 Trans components 渲染加粗组织名。
  it("renders the org name bold in the subtitle, never [object Object]", () => {
    const { container } = renderFrame();
    const subtitle = container.querySelector(".gl-auth-form__subtitle");
    expect(subtitle?.textContent).not.toContain("[object Object]");
    expect(subtitle?.textContent).toContain("built-in");
    const strong = subtitle?.querySelector("strong");
    expect(strong?.textContent).toBe("built-in");
  });

  // FE-B-17：注册预览与真实注册页共用品牌头 BrandLogoHeader —— 登录项里的 Logo 配置管两页。
  it("renders the brand logo through the same header as the real signup page", () => {
    const { container } = renderFrame({ logoUrl: "https://cdn.example.com/logo.png" });
    expect(container.querySelector("img.panel-logo")?.getAttribute("src")).toBe(
      "https://cdn.example.com/logo.png",
    );
  });

  it("hides the brand logo when the Logo signin item is switched off", () => {
    const { container } = renderFrame({
      logoUrl: "https://cdn.example.com/logo.png",
      signinItems: [{ name: "Logo", visible: false }],
    });
    expect(container.querySelector("img.panel-logo")).toBeNull();
  });

  // FE-B-17：注册项以管理员配置为权威，预览不补默认项，否则预览出现真实页没有的字段。
  // verificationCode 不是注册项，而是采集到 Email/Phone 时由共享渲染派生出的输入框
  // （真实页与预览同一规则），因此出现在列表里不算偏差。
  it("renders exactly the configured signup fields in the configured order", () => {
    const { container } = renderFrame({
      signupItems: [
        { name: "Email", visible: true },
        { name: "Username", visible: true },
        { name: "Phone", visible: false },
      ] as never,
    });
    const ids = Array.from(container.querySelectorAll("input[id], textarea[id], select[id]")).map(
      (node) => node.id,
    );
    expect(ids).toEqual(["email", "username", "verificationCode"]);
  });
});
