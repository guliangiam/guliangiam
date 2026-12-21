import { describe, expect, it } from "vitest";
import * as paths from "./paths";

/**
 * paths.ts 是 URL 事实源：每个导出要么是根路径常量，要么是「按段拼装」的生成器。
 * 生成器只有被调用才会执行到模板拼接那一行，因此这里遍历整个模块命名空间，
 * 逐个调用并把结果与常量一起校验，避免新增的生成器长期没有被任何用例执行。
 */

type PathEntry = [name: string, value: unknown];

const entries = Object.entries(paths) as PathEntry[];

/** 生成器统一用 `string` 作参数占位；未使用的多余实参在 JS 中被忽略。 */
const SEGMENT = "seg-1";

function resolve(value: unknown): string | undefined {
  if (typeof value === "string") return value;
  if (typeof value === "function") {
    const produced = (value as (...args: string[]) => unknown)(SEGMENT, SEGMENT, SEGMENT);
    return typeof produced === "string" ? produced : undefined;
  }
  return undefined;
}

describe("paths module", () => {
  it("exports a non-trivial number of path constants and generators", () => {
    expect(entries.length).toBeGreaterThan(300);
    expect(entries.filter(([, value]) => typeof value === "function").length).toBeGreaterThan(150);
  });

  it("resolves every export to an absolute /api/v1 path", () => {
    const invalid: string[] = [];

    for (const [name, value] of entries) {
      const resolved = resolve(value);
      if (resolved === undefined) {
        invalid.push(`${name}: not a string or string-producing function`);
        continue;
      }
      if (!resolved.startsWith("/api/v1")) {
        invalid.push(`${name}: ${resolved}`);
      }
    }

    expect(invalid).toEqual([]);
  });

  it("interpolates every declared segment instead of leaving `undefined` in the URL", () => {
    const withUndefined = entries
      .filter(([, value]) => typeof value === "function")
      .map(([name, value]) => [name, resolve(value)] as const)
      .filter(([, produced]) => produced?.includes("undefined"));

    expect(withUndefined).toEqual([]);
  });

  it("is deterministic: two calls with the same segment return the same path", () => {
    for (const [, value] of entries) {
      if (typeof value !== "function") continue;
      const factory = value as (...args: string[]) => string;
      expect(factory("seg-1", "seg-1", "seg-1")).toBe(factory("seg-1", "seg-1", "seg-1"));
      // 段与段之间必须用 `/` 分隔，而不是把多个段拼成一个。
      expect(factory("seg-1", "seg-1", "seg-1")).not.toContain("seg-1seg-1");
    }
  });

  it("keeps static root constants free of query strings", () => {
    const withQuery = entries
      .filter(([, value]) => typeof value === "string")
      .map(([name, value]) => [name, value as string] as const)
      .filter(([, value]) => value.includes("?"));

    expect(withQuery).toEqual([]);
  });
});
