import { describe, expect, it } from "vitest";
import { render } from "@testing-library/react";
import { createTestWrapper } from "@/test-utils/render";
import { LoginPreviewPanel, type PreviewBreakpoint } from "./LoginPreviewPanel";
import type { SigninItem } from "@/shared/api/iam/application";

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
      { name: "Password", visible: false },
      { name: "Login button", visible: true },
    ] as unknown as SigninItem[];
    const { container } = renderPanel({ signinItems });
    expect(container.querySelector("input#username")).toBeTruthy();
    expect(container.querySelector("input#password")).toBeNull();
  });
});
