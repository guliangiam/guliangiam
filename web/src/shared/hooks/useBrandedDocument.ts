import { useEffect } from "react";
import { sanitizeHeadHtml } from "@/shared/lib/dom-purify";

export type BrandedDocumentInput = {
  /** 应用图标；空值表示沿用组织/内置图标，不做覆盖。 */
  favicon?: string | null;
  /** 标签页标题，优先于 displayName。 */
  title?: string | null;
  displayName?: string | null;
  /** 自定义页头（meta/link 片段），净化后注入真实 head。 */
  customHeader?: string | null;
};

const HEAD_MARKER = "data-application-head";

/**
 * 应用品牌 → 浏览器标签页与文档 head。
 *
 * 登录/注册是匿名页，不挂载 AppShell，因此 AppShell 里那条
 * 「按 organization 写 favicon/document.title」的链路不会执行；
 * 不在此接线，应用的 favicon/title/customHeader 三项配置就没有消费点。
 * 卸载时还原进入前的值，避免品牌泄漏回管理台或上一个应用。
 */
export function useBrandedDocument(branding?: BrandedDocumentInput | null) {
  const favicon = (branding?.favicon ?? "").trim();
  const title = (branding?.title ?? "").trim() || (branding?.displayName ?? "").trim();
  // 净化结果参与依赖：同一份非法输入在多次渲染下得到同一字符串，effect 不会反复重挂载。
  const headHtml = branding?.customHeader ? sanitizeHeadHtml(branding.customHeader) : "";

  useEffect(() => {
    if (!title) return;
    const previous = document.title;
    document.title = title;
    return () => {
      // 只在自己仍是最后写入者时还原，避免覆盖并发设置的新标题。
      if (document.title === title) document.title = previous;
    };
  }, [title]);

  useEffect(() => {
    if (!favicon) return;
    const link = document.querySelector<HTMLLinkElement>('link[rel~="icon"]');
    const created = !link;
    const target = link ?? document.createElement("link");
    const previous = target.href;
    target.rel = "icon";
    target.href = favicon;
    if (created) document.head.appendChild(target);
    return () => {
      if (created) target.remove();
      else if (target.href === new URL(favicon, document.baseURI).href) target.href = previous;
    };
  }, [favicon]);

  useEffect(() => {
    if (!headHtml) return;
    const holder = document.createElement("template");
    holder.innerHTML = headHtml;
    const nodes = Array.from(holder.content.children);
    for (const node of nodes) {
      node.setAttribute(HEAD_MARKER, "");
      document.head.appendChild(node);
    }
    return () => {
      for (const node of nodes) node.remove();
    };
  }, [headHtml]);
}
