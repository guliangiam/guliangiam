import { beforeEach, describe, expect, it, vi } from "vitest";

/**
 * AI 网关管理面客户端的唯一职责是「把表单映射成稳定的 HTTP 契约」：
 * 路径、方法、body 形状、分页参数。任何一个写错都会让管理员的改动落到错误
 * 的资源上，因此逐端点断言请求本身，而不是只看返回值的形状。
 */

const mockRequestDocumentJson = vi.fn<(path: string, init?: RequestInit) => Promise<unknown>>();

vi.mock("./http", async (importOriginal) => {
  const actual = await importOriginal<typeof import("./http")>();
  return {
    ...actual,
    requestDocumentJson: (path: string, init?: RequestInit) => mockRequestDocumentJson(path, init),
  };
});

const api = await import("./aigateway");

const BASE = "/api/v1/ai";

function lastRequest() {
  const call = mockRequestDocumentJson.mock.calls.at(-1);
  if (!call) throw new Error("no request recorded");
  return { path: call[0], init: call[1] ?? {} };
}

function bodyOf(init: RequestInit) {
  return JSON.parse(String(init.body)) as Record<string, unknown>;
}

/** 记录一次调用并断言 HTTP 契约。响应形状由后端契约测试负责。 */
async function call(fn: () => Promise<unknown>) {
  mockRequestDocumentJson.mockResolvedValueOnce({ ok: true });
  await fn();
  return lastRequest();
}

beforeEach(() => {
  mockRequestDocumentJson.mockReset();
  mockRequestDocumentJson.mockResolvedValue({ ok: true });
});

describe("AI gateway list endpoints", () => {
  it.each([
    ["listProviders", () => api.listProviders()],
    ["listModels", () => api.listModels()],
    ["listAliases", () => api.listAliases()],
    ["listRoutes", () => api.listRoutes()],
    ["listAPIKeys", () => api.listAPIKeys()],
    ["listQuotas", () => api.listQuotas()],
    ["listUsageLogs", () => api.listUsageLogs()],
    ["listPrices", () => api.listPrices()],
    ["listProviderHealth", () => api.listProviderHealth()],
  ])("%s defaults to the first page with the default page size", async (_name, fn) => {
    const { path, init } = await call(fn);

    expect(init.method).toBeUndefined();
    expect(path).toContain("page=1");
    expect(path).toContain(`pageSize=${api.AI_GATEWAY_DEFAULT_PAGE_SIZE}`);
  });

  it("forwards an explicit page and page size", async () => {
    const { path } = await call(() => api.listProviders({ page: 4, pageSize: 5 }));

    expect(path).toBe(`${BASE}/providers?page=4&pageSize=5`);
  });

  it("never leaks the client-side search keyword into the request", async () => {
    const { path } = await call(() => api.listModels({ search: "gpt", page: 1 }));

    // 关键字只在浏览器里过滤：后端不接受该参数，发了会被忽略并误导排查。
    expect(path).not.toContain("search");
    expect(path).not.toContain("gpt");
  });
});

describe("AI gateway detail endpoints", () => {
  it.each([
    ["providers", "getProvider"] as const,
    ["models", "getModel"] as const,
    ["aliases", "getAlias"] as const,
    ["routes", "getRoute"] as const,
    ["api-keys", "getAPIKey"] as const,
    ["quotas", "getQuota"] as const,
    ["prices", "getPrice"] as const,
    ["health", "getProviderHealth"] as const,
  ])("GET %s/:id", async (segment, fnName) => {
    const fn = (api as unknown as Record<string, (id: string) => Promise<unknown>>)[fnName];
    const { path } = await call(() => fn("id-1"));

    expect(path).toBe(`${BASE}/${segment}/id-1`);
  });
});

describe("AI gateway create endpoints", () => {
  it("posts a provider with its api key only in the body", async () => {
    const payload = {
      name: "openai",
      providerType: "openai",
      baseUrl: "https://api.openai.com",
      apiKey: "sk-live-1",
    };

    const { path, init } = await call(() => api.createProvider(payload));

    expect(path).toBe(`${BASE}/providers`);
    expect(init.method).toBe("POST");
    expect(bodyOf(init)).toEqual(payload);
  });

  it.each([
    ["models", "createModel", { name: "gpt-4o", providerId: "p-1" }] as const,
    ["aliases", "createAlias", { name: "gpt", modelId: "m-1" }] as const,
    ["routes", "createRoute", { name: "default", modelId: "m-1" }] as const,
    ["api-keys", "createAPIKey", { name: "svc", quotaId: "q-1" }] as const,
    ["quotas", "createQuota", { name: "free", rpmLimit: 60 }] as const,
    ["prices", "createPrice", { modelId: "m-1", inputPricePer1M: 1 }] as const,
  ])("POST %s", async (segment, fnName, payload) => {
    const fn = (api as unknown as Record<string, (body: unknown) => Promise<unknown>>)[fnName];
    const { path, init } = await call(() => fn(payload));

    expect(path).toBe(`${BASE}/${segment}`);
    expect(init.method).toBe("POST");
    expect(bodyOf(init)).toEqual(payload);
  });
});

describe("AI gateway update endpoints", () => {
  it.each([
    ["providers", "updateProvider"] as const,
    ["models", "updateModel"] as const,
    ["aliases", "updateAlias"] as const,
    ["routes", "updateRoute"] as const,
    ["api-keys", "updateAPIKey"] as const,
    ["quotas", "updateQuota"] as const,
    ["prices", "updatePrice"] as const,
  ])("PATCH %s/:id", async (segment, fnName) => {
    const fn = (api as unknown as Record<string, (id: string, body: unknown) => Promise<unknown>>)[
      fnName
    ];
    const { path, init } = await call(() => fn("id-1", { displayName: "renamed" }));

    expect(path).toBe(`${BASE}/${segment}/id-1`);
    expect(init.method).toBe("PATCH");
    expect(bodyOf(init)).toEqual({ displayName: "renamed" });
  });
});

describe("AI gateway delete endpoints", () => {
  it.each([
    ["providers", "deleteProvider"] as const,
    ["models", "deleteModel"] as const,
    ["aliases", "deleteAlias"] as const,
    ["routes", "deleteRoute"] as const,
    ["api-keys", "deleteAPIKey"] as const,
    ["quotas", "deleteQuota"] as const,
    ["prices", "deletePrice"] as const,
  ])("DELETE %s/:id", async (segment, fnName) => {
    const fn = (api as unknown as Record<string, (id: string) => Promise<unknown>>)[fnName];
    const { path, init } = await call(() => fn("id-1"));

    expect(path).toBe(`${BASE}/${segment}/id-1`);
    expect(init.method).toBe("DELETE");
  });
});

describe("AI gateway special actions", () => {
  it("tests a provider without changing its persisted config", async () => {
    const { path, init } = await call(() => api.testProvider("p-1"));

    expect(path).toBe(`${BASE}/providers/p-1/test`);
    expect(init.method).toBe("POST");
    expect(init.body).toBeUndefined();
  });

  it("revokes an API key through its own action instead of deleting it", async () => {
    const { path, init } = await call(() => api.revokeAPIKey("k-1"));

    expect(path).toBe(`${BASE}/api-keys/k-1/revoke`);
    expect(init.method).toBe("POST");
  });

  it("omits the days window when no range is requested", async () => {
    expect((await call(() => api.fetchUsageStats())).path).toBe(`${BASE}/usage/stats`);
    expect((await call(() => api.fetchUsageStats(0))).path).toBe(`${BASE}/usage/stats`);
  });

  it("forwards a positive days window", async () => {
    expect((await call(() => api.fetchUsageStats(30))).path).toBe(`${BASE}/usage/stats?days=30`);
  });
});

describe("matchSearch", () => {
  const row = { name: "GPT-4o", providerType: "OpenAI", priority: 3 };

  it("matches everything when the keyword is empty", () => {
    expect(api.matchSearch(row, undefined, ["name"])).toBe(true);
    expect(api.matchSearch(row, "   ", ["name"])).toBe(true);
  });

  it("matches case-insensitively across the given fields only", () => {
    expect(api.matchSearch(row, "gpt", ["name"])).toBe(true);
    expect(api.matchSearch(row, "openai", ["name", "providerType"])).toBe(true);
    expect(api.matchSearch(row, "openai", ["name"])).toBe(false);
  });

  it("coerces non-string field values before comparing", () => {
    expect(api.matchSearch(row, "3", ["priority"])).toBe(true);
  });
});

describe("collectAllPages", () => {
  it("stops at the total reported by the server", async () => {
    const fetchPage = vi
      .fn<(params: { page?: number }) => Promise<unknown>>()
      .mockImplementation(async ({ page }) => ({
        items: [{ id: `p${page}` }],
        page: { page: page ?? 1, pageSize: 1, total: 2 },
      }));

    const all = await api.collectAllPages(fetchPage as never);

    expect(all).toEqual([{ id: "p1" }, { id: "p2" }]);
    expect(fetchPage).toHaveBeenCalledTimes(2);
  });

  it("stops when a page comes back empty even if total is larger", async () => {
    const fetchPage = vi
      .fn<(params: { page?: number }) => Promise<unknown>>()
      .mockImplementation(async ({ page }) => ({
        items: page === 1 ? [{ id: "p1" }] : [],
        page: { page: page ?? 1, pageSize: 1, total: 10 },
      }));

    expect(await api.collectAllPages(fetchPage as never)).toEqual([{ id: "p1" }]);
    expect(fetchPage).toHaveBeenCalledTimes(2);
  });

  it("returns an empty list when the first page is missing", async () => {
    const fetchPage = vi.fn<() => Promise<undefined>>().mockResolvedValue(undefined);

    expect(await api.collectAllPages(fetchPage as never)).toEqual([]);
  });
});

describe("paginateClientFiltered", () => {
  const fetchPage = vi.fn<() => Promise<unknown>>();

  beforeEach(() => {
    fetchPage.mockReset();
  });

  it("keeps server pagination untouched when there is no keyword", async () => {
    fetchPage.mockResolvedValue({
      items: [{ name: "a" }, { name: "b" }],
      page: { page: 2, pageSize: 2, total: 9 },
    });

    const result = await api.paginateClientFiltered(
      { page: 2, pageSize: 2 },
      fetchPage as never,
      () => true,
    );

    expect(result).toEqual({ items: [{ name: "a" }, { name: "b" }], total: 9 });
    expect(fetchPage).toHaveBeenCalledTimes(1);
  });

  it("collects every page, filters, and slices the requested window", async () => {
    fetchPage.mockImplementation(async ({ page }: { page?: number }) => ({
      items: [{ name: `match-${page}` }, { name: `other-${page}` }],
      page: { page: page ?? 1, pageSize: 2, total: 4 },
    }));

    const result = await api.paginateClientFiltered(
      { page: 2, pageSize: 1, search: "match" },
      fetchPage as never,
      (item, search) => (item as { name: string }).name.includes(String(search)),
    );

    expect(result.total).toBe(2);
    expect(result.items).toEqual([{ name: "match-2" }]);
  });

  it("returns an empty window when nothing matches", async () => {
    fetchPage.mockResolvedValue({
      items: [{ name: "a" }],
      page: { page: 1, pageSize: 1, total: 1 },
    });

    const result = await api.paginateClientFiltered(
      { search: "zzz" },
      fetchPage as never,
      () => false,
    );

    expect(result).toEqual({ items: [], total: 0 });
  });
});
