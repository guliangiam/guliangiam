import { describe, expect, it } from "vitest";
import { render } from "@testing-library/react";
import { BrandLogoHeader } from "./BrandLogoHeader";

// FE-B-17：注册页此前完全不渲染应用 Logo，「界面定制 → 登录项 → Logo」只对登录页生效。
// 这里锁定的正是两页共用同一 Logo 分支后的可见性语义。
describe("BrandLogoHeader", () => {
  it("renders the branded logo image", () => {
    const { container } = render(
      <BrandLogoHeader logoAlt="LIMS" logoUrl="https://cdn.example.com/logo.png" />,
    );
    const img = container.querySelector<HTMLImageElement>("img.panel-logo");
    expect(img?.getAttribute("src")).toBe("https://cdn.example.com/logo.png");
    expect(img?.getAttribute("alt")).toBe("LIMS");
  });

  it("follows the Logo signin item's visibility", () => {
    const { container } = render(
      <BrandLogoHeader
        logoAlt="LIMS"
        logoUrl="https://cdn.example.com/logo.png"
        signinItems={[{ name: "Logo", visible: false }]}
      />,
    );
    expect(container.querySelector("img.panel-logo")).toBeNull();
  });

  it("keeps the default Logo item visible when only other items are configured", () => {
    const { container } = render(
      <BrandLogoHeader
        logoAlt="LIMS"
        logoUrl="https://cdn.example.com/logo.png"
        signinItems={[{ name: "Username", visible: true }]}
      />,
    );
    expect(container.querySelector("img.panel-logo")).toBeTruthy();
  });

  it("renders nothing without a logo url", () => {
    const { container } = render(<BrandLogoHeader logoAlt="LIMS" />);
    expect(container.firstChild).toBeNull();
  });
});
