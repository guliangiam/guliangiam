import { afterEach, describe, expect, it } from "vitest";
import { renderHook } from "@testing-library/react";
import { useBrandedDocument } from "./useBrandedDocument";

const HEAD_MARKER = "[data-application-head]";

function faviconLink() {
  return document.querySelector<HTMLLinkElement>('link[rel~="icon"]');
}

afterEach(() => {
  document.head.querySelectorAll(HEAD_MARKER).forEach((node) => node.remove());
  faviconLink()?.remove();
  document.title = "";
});

// FE-B-17：匿名登录页/注册页不挂 AppShell，品牌图标、标题、自定义页头过去没有任何消费点。
// 该 hook 是两页唯一的接线处，卸载必须回退，避免把应用品牌带进控制台。
describe("useBrandedDocument", () => {
  it("applies the branded tab title and restores it on unmount", () => {
    document.title = "GuliangIAM";
    const { unmount } = renderHook(() => useBrandedDocument({ title: "LIMS 工作台" }));
    expect(document.title).toBe("LIMS 工作台");
    unmount();
    expect(document.title).toBe("GuliangIAM");
  });

  it("falls back to displayName when no title is configured", () => {
    renderHook(() => useBrandedDocument({ displayName: "LIMS" }));
    expect(document.title).toBe("LIMS");
  });

  it("leaves the document alone for an unbranded application", () => {
    document.title = "GuliangIAM";
    renderHook(() => useBrandedDocument({ title: "  ", favicon: "", customHeader: "" }));
    expect(document.title).toBe("GuliangIAM");
    expect(faviconLink()).toBeNull();
    expect(document.head.querySelector(HEAD_MARKER)).toBeNull();
  });

  it("creates the favicon link when none exists and removes it on unmount", () => {
    const { unmount } = renderHook(() =>
      useBrandedDocument({ favicon: "https://cdn.example.com/app.png" }),
    );
    expect(faviconLink()?.href).toBe("https://cdn.example.com/app.png");
    unmount();
    expect(faviconLink()).toBeNull();
  });

  it("restores the previous favicon href instead of deleting the platform icon", () => {
    const platform = document.createElement("link");
    platform.rel = "icon";
    platform.href = "https://platform.example.com/favicon.ico";
    document.head.appendChild(platform);

    const { unmount } = renderHook(() =>
      useBrandedDocument({ favicon: "https://cdn.example.com/app.png" }),
    );
    expect(faviconLink()?.href).toBe("https://cdn.example.com/app.png");
    unmount();
    expect(faviconLink()?.href).toContain("platform.example.com");
  });

  it("injects only safe head nodes and retracts them on unmount", () => {
    const { unmount } = renderHook(() =>
      useBrandedDocument({
        customHeader:
          '<meta name="theme-color" content="#1677ff">' +
          '<link rel="stylesheet" href="https://cdn.example.com/brand.css">' +
          '<script src="https://evil.example.com/x.js"></script>',
      }),
    );
    expect(document.head.querySelector('meta[name="theme-color"]')?.getAttribute("content")).toBe(
      "#1677ff",
    );
    expect(document.head.querySelector('link[rel="stylesheet"]')?.href).toContain("brand.css");
    expect(document.head.querySelector("script")).toBeNull();
    unmount();
    expect(document.head.querySelector('meta[name="theme-color"]')).toBeNull();
    expect(document.head.querySelector('link[rel="stylesheet"]')).toBeNull();
  });

  it("keeps the head nodes stable across re-renders of the same branding", () => {
    const customHeader = '<meta name="application-name" content="LIMS">';
    const { rerender } = renderHook(
      (props: { customHeader: string }) => useBrandedDocument(props),
      {
        initialProps: { customHeader },
      },
    );
    rerender({ customHeader });
    expect(document.head.querySelectorAll(HEAD_MARKER)).toHaveLength(1);
  });
});
