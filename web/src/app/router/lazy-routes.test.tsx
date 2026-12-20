import type { ReactElement } from "react";
import type { RouteObject } from "react-router-dom";
import { describe, expect, it } from "vitest";
import { accessControlRoutes } from "./access-control-routes";
import { aiRoutes } from "./ai-routes";
import { authRoutes } from "./auth-routes";
import { commerceRoutes } from "./commerce-routes";
import { dashboardRoutes } from "./dashboard-routes";
import { identityRoutes } from "./identity-routes";
import { infraRoutes } from "./infra-routes";
import { securityRoutes } from "./security-routes";
import { supportRoutes } from "./support-routes";
import { systemRoutes } from "./system-routes";

/**
 * 每个页面都是用 `lazy(() => import(...))` 声明的。这条断言存在的理由：
 * 导入路径写错在构建期不会报错，只有用户第一次点进该页面时才 404/白屏。
 * 这里把每条路由的懒加载 chunk 真正解析一次，确保模块存在且带默认导出。
 */

type LazyLike = {
  _payload: { _status: number; _result: unknown };
  _init: (payload: unknown) => void;
};

type LazyEntry = { path: string; lazy: LazyLike };

function isReactElement(value: unknown): value is ReactElement<{ children?: unknown }> {
  return typeof value === "object" && value !== null && "type" in value && "props" in value;
}

/** 在 element 树里找出 react.lazy 组件（路由用 withSuspense 包了一层）。 */
function findLazyType(element: unknown, trail: string[] = []): LazyLike[] {
  if (!isReactElement(element)) return [];

  const found: LazyLike[] = [];
  const type = element.type as LazyLike & { displayName?: string };
  if (type && typeof type === "object" && "_payload" in type && typeof type._init === "function") {
    found.push(type);
  }
  const children = element.props.children;
  if (Array.isArray(children)) {
    for (const child of children) found.push(...findLazyType(child, trail));
  } else if (children !== undefined) {
    found.push(...findLazyType(children, trail));
  }
  return found;
}

function collectLazyEntries(routes: readonly RouteObject[], prefix = ""): LazyEntry[] {
  const entries: LazyEntry[] = [];
  for (const route of routes) {
    const path = `${prefix}/${route.path ?? ""}`.replace(/\/+/g, "/");
    for (const lazyType of findLazyType(route.element)) {
      entries.push({ path, lazy: lazyType });
    }
    if (route.children) entries.push(...collectLazyEntries(route.children, path));
  }
  return entries;
}

/** 触发懒加载工厂，并等待 chunk 真正加载完成。 */
async function loadChunk(entry: LazyEntry) {
  try {
    entry.lazy._init(entry.lazy._payload);
  } catch {
    // lazy 初始化时会抛出 thenable 让 Suspense 接管，这是预期行为。
  }
  const result = entry.lazy._payload._result as Promise<{ default?: unknown }> | undefined;
  expect(result, `${entry.path}: chunk was not started`).toBeDefined();
  return (await result) ?? {};
}

const MODULES = [
  { name: "access-control", routes: accessControlRoutes },
  { name: "ai", routes: aiRoutes },
  { name: "auth", routes: authRoutes },
  { name: "commerce", routes: commerceRoutes },
  { name: "dashboard", routes: dashboardRoutes },
  { name: "identity", routes: identityRoutes },
  { name: "infra", routes: infraRoutes },
  { name: "security", routes: securityRoutes },
  { name: "support", routes: supportRoutes },
  { name: "system", routes: systemRoutes },
] as const;

describe("lazy route chunks", () => {
  it("declares lazy-loaded pages for every module", () => {
    const total = MODULES.reduce((sum, m) => sum + collectLazyEntries(m.routes).length, 0);

    expect(total).toBeGreaterThan(120);
  });

  it.each(MODULES)("$name resolves every lazy page to a React component", async ({ routes }) => {
    const entries = collectLazyEntries(routes);
    expect(entries.length).toBeGreaterThan(0);

    for (const entry of entries) {
      const chunk = await loadChunk(entry);
      expect(chunk.default, `${entry.path} has no default export`).toBeDefined();
      expect(
        ["function", "object"].includes(typeof chunk.default),
        `${entry.path} default export is not a component`,
      ).toBe(true);
    }
  });
});
