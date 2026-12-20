import { describe, expect, it } from "vitest";
import { cacheStrategyByPrefix, queryKeys, resolveCacheStrategy } from "./query-keys";

/**
 * queryKeys 的每个成员都是 invalidation 的锚点：`X.all` 必须是被更细粒度 key
 * 拥有的前缀，否则 `invalidateQueries({ queryKey: X.all })` 会静默漏掉写入后的
 * 刷新。这里遍历整个工厂，保证每个生成器都被实际调用且保持该层级关系。
 */

const SEGMENT = "seg-1";
const PARAMS = { page: 1 };

type Group = Record<string, unknown>;

const groups = Object.entries(queryKeys) as Array<[string, Group]>;

function callFactory(factory: (...args: unknown[]) => unknown) {
  return factory(PARAMS, SEGMENT, SEGMENT);
}

describe("queryKeys factory coverage", () => {
  it("declares a root array for every group", () => {
    const missing = groups
      .filter(([, group]) => !Array.isArray(group.all) || (group.all as unknown[]).length === 0)
      .map(([name]) => name);

    expect(missing).toEqual([]);
  });

  it("keeps every generated key rooted at its group's `all` prefix", () => {
    const offenders: string[] = [];

    for (const [, group] of groups) {
      const root = group.all as readonly unknown[];
      for (const [, value] of Object.entries(group)) {
        if (typeof value !== "function") continue;
        const key = callFactory(value as (...args: unknown[]) => unknown);
        if (!Array.isArray(key)) {
          offenders.push(`${groupName}.${member}: not an array`);
          continue;
        }
        const head = key.slice(0, root.length);
        if (JSON.stringify(head) !== JSON.stringify(root)) {
          offenders.push(`${groupName}.${member}: ${JSON.stringify(key)}`);
        }
      }
    }

    expect(offenders).toEqual([]);
  });

  it("namespaces every generated key by its group's wire prefix", () => {
    const offenders: string[] = [];

    for (const [, group] of groups) {
      const prefix = (group.all as readonly unknown[])[0];
      for (const [, value] of Object.entries(group)) {
        if (typeof value !== "function") continue;
        const key = callFactory(value as (...args: unknown[]) => unknown) as unknown[];
        if (key[0] !== prefix) offenders.push(`${groupName}.${member}`);
      }
    }

    expect(offenders).toEqual([]);
  });

  it("produces distinct keys for distinct segments so cache entries cannot collide", () => {
    for (const [, group] of groups) {
      for (const [, value] of Object.entries(group)) {
        if (typeof value !== "function") continue;
        const factory = value as (...args: unknown[]) => unknown;
        // 无参工厂（如 `auth.permissions()`）天然与入参无关，不适用此断言。
        if (factory.length === 0) continue;
        const first = factory(SEGMENT, SEGMENT, SEGMENT);
        const second = factory(`${SEGMENT}-b`, `${SEGMENT}-b`, `${SEGMENT}-b`);
        expect(JSON.stringify(first)).not.toBe(JSON.stringify(second));
        // 缓存策略按首个前缀解析，不同段的 key 必须落到同一层级。
        expect(resolveCacheStrategy(first as unknown[])).toEqual(
          resolveCacheStrategy(second as unknown[]),
        );
      }
    }
  });

  it("resolves every group to a declared cache preset", () => {
    for (const [, group] of groups) {
      const prefix = String((group.all as readonly unknown[])[0]);
      expect(cacheStrategyByPrefix[prefix]).toBeDefined();
      expect(resolveCacheStrategy([prefix])).toEqual(cacheStrategyByPrefix[prefix]);
    }
  });
});
