import { describe, expect, it, vi } from "vitest";
import type { LoaderFunctionArgs } from "react-router-dom";
import { createListLoader, type ListLoaderParams } from "./factory";
import type { LoaderContext } from "./types";

function loaderArgs(search: string): LoaderFunctionArgs {
  return {
    request: new Request(`http://localhost/lists${search}`),
    params: {},
    context: undefined,
  };
}

describe("createListLoader URL parameters", () => {
  it("keeps the loader default page size when the URL omits it", async () => {
    const fetch = vi.fn<
      (ctx: LoaderContext, params: ListLoaderParams) => Promise<{ items: never[] }>
    >(async (_ctx, _params) => ({ items: [] }));
    const loader = createListLoader({ fetch });

    await loader(loaderArgs(""));

    expect(fetch).toHaveBeenCalledWith(
      expect.objectContaining({ orgId: null, userId: null }),
      expect.objectContaining({ page: 1, pageSize: 10 }),
    );
  });

  it("rejects malformed numbers and invalid sort values", async () => {
    const fetch = vi.fn<
      (ctx: LoaderContext, params: ListLoaderParams) => Promise<{ items: never[] }>
    >(async (_ctx, _params) => ({ items: [] }));
    const loader = createListLoader({ fetch, defaultPageSize: 20 });

    await loader(loaderArgs("?page=3junk&pageSize=101&sortBy=name&sortOrder=sideways"));

    expect(fetch).toHaveBeenCalledWith(
      expect.anything(),
      expect.objectContaining({ page: 1, pageSize: 20 }),
    );
    expect(fetch.mock.calls[0][1].sortBy).toBeUndefined();
    expect(fetch.mock.calls[0][1].sortOrder).toBeUndefined();

    await loader(loaderArgs("?sortBy=name"));
    expect(fetch.mock.calls[1][1].sortBy).toBeUndefined();
    expect(fetch.mock.calls[1][1].sortOrder).toBeUndefined();
  });

  it("rejects sort fields unless the loader explicitly allows them", async () => {
    const fetch = vi.fn<
      (ctx: LoaderContext, params: ListLoaderParams) => Promise<{ items: never[] }>
    >(async (_ctx, _params) => ({ items: [] }));
    const loader = createListLoader({ fetch, allowedSortFields: ["name", "createdAt"] });

    await loader(loaderArgs("?sortBy=secret&sortOrder=desc"));
    expect(fetch.mock.calls[0][1].sortBy).toBeUndefined();
    expect(fetch.mock.calls[0][1].sortOrder).toBeUndefined();

    await loader(loaderArgs("?sortBy=name&sortOrder=desc"));
    expect(fetch.mock.calls[1][1].sortBy).toBe("name");
    expect(fetch.mock.calls[1][1].sortOrder).toBe("desc");
  });

  it("rejects all sorting when no sort vocabulary is configured", async () => {
    const fetch = vi.fn<
      (ctx: LoaderContext, params: ListLoaderParams) => Promise<{ items: never[] }>
    >(async (_ctx, _params) => ({ items: [] }));
    const loader = createListLoader({ fetch });

    await loader(loaderArgs("?sortBy=name&sortOrder=asc"));

    expect(fetch.mock.calls[0][1].sortBy).toBeUndefined();
    expect(fetch.mock.calls[0][1].sortOrder).toBeUndefined();
  });

  it("rejects page values above the backend maximum", async () => {
    const fetch = vi.fn<
      (ctx: LoaderContext, params: ListLoaderParams) => Promise<{ items: never[] }>
    >(async (_ctx, _params) => ({ items: [] }));
    const loader = createListLoader({ fetch });

    await loader(loaderArgs("?page=1000001"));

    expect(fetch.mock.calls[0][1].page).toBe(1);
  });
});
