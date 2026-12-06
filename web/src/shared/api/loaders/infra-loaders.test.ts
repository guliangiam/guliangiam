import { beforeEach, describe, expect, it, vi } from "vitest";
import type { LoaderFunctionArgs } from "react-router-dom";

const requestJson = vi.fn<(...args: unknown[]) => Promise<unknown>>();
const getProvider = vi.fn<(...args: unknown[]) => Promise<unknown>>();

vi.mock("@/shared/api/http", async (importOriginal) => {
  const actual = await importOriginal<typeof import("@/shared/api/http")>();
  return { ...actual, requestDocumentJson: (...args: unknown[]) => requestJson(...args) };
});
vi.mock("@/shared/api/iam/provider-extended", () => ({
  getProvider: (...args: unknown[]) => getProvider(...args),
}));

import {
  certDetailLoader,
  ldapDetailLoader,
  resourceDetailLoader,
  syncerDetailLoader,
  webhookDetailLoader,
} from "./infra-loaders";
import { keyDetailLoader } from "./commerce-loaders";
import { providerDetailLoader } from "./access-control-loaders";

function args(search: string): LoaderFunctionArgs {
  return {
    request: new Request(`http://localhost/rows/row-1${search}`),
    params: { id: "row-1", providerId: "row-1" },
    context: undefined,
  };
}

const ORG = "22222222-2222-7000-8000-000000000002";

beforeEach(() => {
  vi.clearAllMocks();
  requestJson.mockResolvedValue({});
  getProvider.mockResolvedValue({});
});

describe("detail loaders preserve cross-tenant organizationId", () => {
  it.each([
    ["resource", resourceDetailLoader],
    ["cert", certDetailLoader],
    ["ldap", ldapDetailLoader],
    ["syncer", syncerDetailLoader],
    ["webhook", webhookDetailLoader],
    ["key", keyDetailLoader],
  ] as const)("%s forwards the query target to its detail GET", async (_name, loader) => {
    await loader(args(`?organizationId=${ORG}`));
    const url = new URL(requestJson.mock.calls.at(-1)?.[0] as string, "https://iam.test");
    expect(url.searchParams.get("organizationId")).toBe(ORG);
  });

  it("provider loader forwards the query target", async () => {
    await providerDetailLoader(args(`?organizationId=${ORG}`));
    expect(getProvider).toHaveBeenCalledWith("row-1", ORG);
  });

  it("omits organizationId for ordinary same-tenant deep links", async () => {
    await resourceDetailLoader(args(""));
    const url = new URL(requestJson.mock.calls.at(-1)?.[0] as string, "https://iam.test");
    expect(url.searchParams.has("organizationId")).toBe(false);
  });
});
