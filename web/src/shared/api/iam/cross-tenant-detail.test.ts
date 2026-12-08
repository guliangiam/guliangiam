import { beforeEach, describe, expect, it, vi } from "vitest";
import { getIamResource, patchIamResource, deleteIamResource } from "./resource";
import { getIamKey, patchIamKey, deleteIamKey, exportIamKey } from "./key";
import { getIamCert, patchIamCert, deleteIamCert, exportIamCert } from "./cert";
import { getIamLdap, patchIamLdap, deleteIamLdap } from "./ldap";
import { getIamRadiusConfig, patchIamRadiusConfig, deleteIamRadiusConfig } from "./radius-config";
import { getIamWebhook, patchIamWebhook, deleteIamWebhook } from "./webhook";
import { getIamSyncer, patchIamSyncer, deleteIamSyncer } from "./syncer";
import { getIamEnforcer, patchIamEnforcer, deleteIamEnforcer } from "./enforcer";

const ORG = "22222222-2222-7000-8000-000000000002";

const mocks = vi.hoisted(() => ({
  get: vi.fn<(...args: unknown[]) => unknown>(),
  create: vi.fn<(...args: unknown[]) => unknown>(),
  patch: vi.fn<(...args: unknown[]) => unknown>(),
  update: vi.fn<(...args: unknown[]) => unknown>(),
  delete: vi.fn<(...args: unknown[]) => unknown>(),
  postRaw: vi.fn<(...args: unknown[]) => unknown>(),
}));

vi.mock("./client", async (importOriginal) => {
  const actual = await importOriginal<typeof import("./client")>();
  return {
    ...actual,
    iamList: vi.fn<(...args: unknown[]) => unknown>(),
    iamListWithPagination: vi.fn<(...args: unknown[]) => unknown>(),
    iamGet: (...args: unknown[]) => mocks.get(...args),
    iamCreate: (...args: unknown[]) => mocks.create(...args),
    iamPatch: (...args: unknown[]) => mocks.patch(...args),
    iamUpdate: (...args: unknown[]) => mocks.update(...args),
    iamDelete: (...args: unknown[]) => mocks.delete(...args),
    iamPostRaw: (...args: unknown[]) => mocks.postRaw(...args),
  };
});

function expectOrgQuery(path: string) {
  const url = new URL(path, "https://iam.test");
  expect(url.searchParams.get("organizationId")).toBe(ORG);
}

beforeEach(() => {
  vi.clearAllMocks();
});

describe("platform-admin organizationId propagation for detail mutations", () => {
  it.each([
    ["resource", getIamResource, patchIamResource, deleteIamResource],
    ["key", getIamKey, patchIamKey, deleteIamKey],
    ["cert", getIamCert, patchIamCert, deleteIamCert],
    ["ldap", getIamLdap, patchIamLdap, deleteIamLdap],
    ["radius", getIamRadiusConfig, patchIamRadiusConfig, deleteIamRadiusConfig],
    ["webhook", getIamWebhook, patchIamWebhook, deleteIamWebhook],
    ["syncer", getIamSyncer, patchIamSyncer, deleteIamSyncer],
    ["enforcer", getIamEnforcer, patchIamEnforcer, deleteIamEnforcer],
  ] as const)(
    "%s read/patch/delete carries the target organization",
    async (_name, get, patch, del) => {
      await get("row-1", ORG);
      expect(mocks.get).toHaveBeenCalledTimes(1);
      expectOrgQuery(mocks.get.mock.calls.at(-1)?.[0] as string);

      await patch("row-1", { revision: 1 }, ORG);
      expect(mocks.patch).toHaveBeenCalledTimes(1);
      expectOrgQuery(mocks.patch.mock.calls.at(-1)?.[0] as string);

      await del("row-1", ORG);
      expect(mocks.delete).toHaveBeenCalledTimes(1);
      expectOrgQuery(mocks.delete.mock.calls.at(-1)?.[0] as string);
    },
  );

  it.each([
    ["key export", exportIamKey],
    ["cert export", exportIamCert],
  ] as const)("%s carries the target organization", async (_name, exportFn) => {
    await exportFn("row-1", ORG);
    expect(mocks.get).toHaveBeenCalledTimes(1);
    expectOrgQuery(mocks.get.mock.calls.at(-1)?.[0] as string);
  });
});
