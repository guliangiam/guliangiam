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
 * 路由表是「页面能不能被访问」的唯一事实源：路径拼错或重复会让页面彻底不可达，
 * 而这类错误在构建期不会报。这里把每个模块都实例化并校验路由树的形状。
 */

const MODULES = [
  { name: "access-control", routes: accessControlRoutes, prefix: "/" },
  { name: "ai", routes: aiRoutes, prefix: "/ai" },
  { name: "auth", routes: authRoutes, prefix: "/" },
  { name: "commerce", routes: commerceRoutes, prefix: "/" },
  { name: "dashboard", routes: dashboardRoutes, prefix: "/" },
  { name: "identity", routes: identityRoutes, prefix: "/" },
  { name: "infra", routes: infraRoutes, prefix: "/" },
  { name: "security", routes: securityRoutes, prefix: "/" },
  { name: "support", routes: supportRoutes, prefix: "/" },
  { name: "system", routes: systemRoutes, prefix: "/" },
] as const;

describe("route modules", () => {
  it.each(MODULES)("$name declares a non-empty route table", ({ routes }) => {
    expect(Array.isArray(routes)).toBe(true);
    expect(routes.length).toBeGreaterThan(0);
  });

  it.each(MODULES)(
    "$name routes are either index routes or named, and always renderable",
    ({ routes }) => {
      const offenders: string[] = [];

      const visit = (list: readonly RouteObject[]) => {
        for (const route of list) {
          const hasPath = typeof route.path === "string" && route.path !== "";
          if (!hasPath && route.index !== true) {
            offenders.push(`no path and not index: ${JSON.stringify(Object.keys(route))}`);
          }
          // 无 element 的父路由必须至少有一个子路由承载内容。
          if (!route.element && !route.loader && !route.action && !route.children) {
            offenders.push(`${route.path}: nothing to render`);
          }
          if (route.children) visit(route.children);
        }
      };

      visit(routes);
      expect(offenders).toEqual([]);
    },
  );

  it.each(MODULES)("$name declares no duplicate sibling path", ({ routes }) => {
    for (const route of routes) {
      if (!route.children) continue;
      const paths = route.children
        .map((child) => child.path)
        .filter((path): path is string => typeof path === "string");
      expect(new Set(paths).size).toBe(paths.length);
    }
  });

  it("exposes a route for every module's top-level entry", () => {
    const entryPaths = MODULES.map(({ routes }) => routes[0]?.path ?? routes[0]?.index);

    expect(entryPaths.every((entry) => entry !== undefined)).toBe(true);
  });

  it("keeps the ai module nested under a single /ai scope", () => {
    // 子路由的 path 是相对的（providers/models/...），因此只校验顶层挂载点。
    expect(aiRoutes).toHaveLength(1);
    expect(aiRoutes[0].path).toBe("/ai");
    expect(aiRoutes[0].children?.length ?? 0).toBeGreaterThan(10);
  });
});
