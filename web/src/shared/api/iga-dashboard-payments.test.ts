import { beforeEach, describe, expect, it, vi } from "vitest";

/**
 * IGA / 仪表盘 / 支付运营这几组只读或低副作用客户端，最容易出现的回归是
 * 「列表包装层数不一致」（`{items}` vs 裸数组）与「查询参数丢失」。
 * 这里直接断言返回投影与请求 URL。
 */

const mockRequestDocumentJson = vi.fn<(path: string, init?: RequestInit) => Promise<unknown>>();

vi.mock("./http", async (importOriginal) => {
  const actual = await importOriginal<typeof import("./http")>();
  return {
    ...actual,
    requestDocumentJson: (path: string, init?: RequestInit) => mockRequestDocumentJson(path, init),
  };
});

const iga = await import("./iam/iga");
const dashboard = await import("./iam/dashboard");
const paymentsAdmin = await import("./payments-admin");

function lastRequest() {
  const call = mockRequestDocumentJson.mock.calls.at(-1);
  if (!call) throw new Error("no request recorded");
  return { path: call[0], init: call[1] ?? {} };
}

function bodyOf(init: RequestInit) {
  return JSON.parse(String(init.body)) as Record<string, unknown>;
}

function listWrapper<T>(items: T[]) {
  return { items, page: { page: 1, pageSize: 20, total: items.length } };
}

beforeEach(() => {
  mockRequestDocumentJson.mockReset();
  mockRequestDocumentJson.mockResolvedValue({});
});

describe("IGA list endpoints unwrap `items`", () => {
  it("returns the campaign rows rather than the envelope", async () => {
    mockRequestDocumentJson.mockResolvedValueOnce(listWrapper([{ id: "camp-1" }]));

    await expect(iga.listAccessCampaigns()).resolves.toMatchObject({
      items: [{ id: "camp-1" }],
    });
    expect(lastRequest().path).toBe("/api/v1/iga/access-campaigns");
  });

  it("returns the SOD rule rows", async () => {
    mockRequestDocumentJson.mockResolvedValueOnce(listWrapper([{ id: "sod-1" }]));

    await expect(iga.listSODRules()).resolves.toMatchObject({ items: [{ id: "sod-1" }] });
    expect(lastRequest().path).toBe("/api/v1/iga/sod-rules");
  });

  it("returns the lifecycle rows", async () => {
    mockRequestDocumentJson.mockResolvedValueOnce(listWrapper([{ id: "life-1" }]));

    await expect(iga.listAccessLifecycle()).resolves.toMatchObject({ items: [{ id: "life-1" }] });
    expect(lastRequest().path).toBe("/api/v1/iga/access-lifecycle");
  });

  it("returns the detail row as-is for a campaign lookup", async () => {
    mockRequestDocumentJson.mockResolvedValueOnce({ id: "camp-1", status: "active" });

    await expect(iga.getAccessCampaign("camp-1")).resolves.toMatchObject({ id: "camp-1" });
    expect(lastRequest().path).toBe("/api/v1/iga/access-campaigns/camp-1");
  });

  it("returns SOD rules and access request details unchanged", async () => {
    mockRequestDocumentJson.mockResolvedValueOnce({ id: "sod-1", name: "no-conflict-pair" });
    await expect(iga.getSODRule("sod-1")).resolves.toMatchObject({ id: "sod-1" });

    mockRequestDocumentJson.mockResolvedValueOnce({ id: "req-1", approvals: [] });
    await expect(iga.getAccessRequest("req-1")).resolves.toMatchObject({ id: "req-1" });
  });
});

describe("IGA access requests", () => {
  it("sends only the filters that were supplied", async () => {
    mockRequestDocumentJson.mockResolvedValueOnce(listWrapper([]));

    await iga.listAccessRequests({
      page: 2,
      pageSize: 10,
      status: "submitted",
      requesterId: "user-1",
    });

    const { path } = lastRequest();
    expect(path).toContain("page=2");
    expect(path).toContain("pageSize=10");
    expect(path).toContain("status=submitted");
    expect(path).toContain("requesterId=user-1");
    expect(path).not.toMatch(/search=|keyword=/);
  });

  it("omits empty filters instead of sending blank values", async () => {
    mockRequestDocumentJson.mockResolvedValueOnce(listWrapper([]));

    await iga.listAccessRequests();

    const { path } = lastRequest();
    expect(path).not.toContain("status=");
    expect(path).not.toMatch(/search=|keyword=/);
    expect(path).not.toContain("requesterId=");
  });

  it("walks the request through submit → approve → withdraw → provision", async () => {
    mockRequestDocumentJson.mockResolvedValue({ id: "req-1", status: "submitted" });

    await iga.submitAccessRequest("req-1", { comment: "please" });
    expect(lastRequest().path).toBe("/api/v1/iga/access-requests/req-1/submit");
    expect(lastRequest().init.method).toBe("POST");

    await iga.approveAccessRequest("req-1", { comment: "ok", revision: 2 });
    expect(lastRequest().path).toBe("/api/v1/iga/access-requests/req-1/approve");
    expect(bodyOf(lastRequest().init)).toMatchObject({ comment: "ok" });

    await iga.withdrawAccessRequest("req-1", { comment: "changed my mind" });
    expect(lastRequest().path).toBe("/api/v1/iga/access-requests/req-1/withdraw");

    await iga.provisionAccessRequest("req-1", { comment: "done" });
    expect(lastRequest().path).toBe("/api/v1/iga/access-requests/req-1/provision");
  });

  it("creates an access request with its role, resource and window", async () => {
    mockRequestDocumentJson.mockResolvedValueOnce({ id: "req-1" });

    await iga.createAccessRequest({
      roleId: "role-1",
      applicationId: "app-1",
      enforcerId: "enf-1",
      resource: "ledger",
      action: "read",
      reason: "quarterly close",
      startsAt: "2026-01-01T00:00:00Z",
      expiresAt: "2026-01-02T00:00:00Z",
    } as never);

    expect(lastRequest().path).toBe("/api/v1/iga/access-requests");
    expect(lastRequest().init.method).toBe("POST");
    expect(bodyOf(lastRequest().init)).toMatchObject({ roleId: "role-1", resource: "ledger" });
  });

  it("advances a campaign status with PATCH and returns the updated row", async () => {
    mockRequestDocumentJson.mockResolvedValueOnce({ id: "camp-1", status: "active" });

    const updated = await iga.setAccessCampaignStatus("camp-1", "active");

    expect(updated).toMatchObject({ status: "active" });
    expect(lastRequest().path).toBe("/api/v1/iga/access-campaigns/camp-1/status");
    expect(lastRequest().init.method).toBe("PATCH");
  });

  it("deletes campaigns and SOD rules by id", async () => {
    await iga.deleteAccessCampaign("camp-1");
    expect(lastRequest().path).toBe("/api/v1/iga/access-campaigns/camp-1");
    expect(lastRequest().init.method).toBe("DELETE");

    await iga.deleteSODRule("sod-1");
    expect(lastRequest().path).toBe("/api/v1/iga/sod-rules/sod-1");
    expect(lastRequest().init.method).toBe("DELETE");
  });

  it("starts a privileged session from an approved request", async () => {
    mockRequestDocumentJson.mockResolvedValueOnce({ sessionId: "sess-1" });

    await iga.startPrivilegedSession({ requestId: "req-1", revision: 3 });

    expect(lastRequest().path).toBe("/api/v1/iga/privileged-sessions");
    expect(bodyOf(lastRequest().init)).toEqual({ requestId: "req-1", revision: 3 });
  });
});

describe("dashboard endpoints", () => {
  it.each([
    ["getDashboardStats", "/api/v1/dashboard/stats"] as const,
    ["getDashboardUsers", "/api/v1/dashboard/users"] as const,
    ["getAuthStats", "/api/v1/dashboard/auth"] as const,
    ["getResourceStats", "/api/v1/dashboard/resources"] as const,
    ["getMfaCoverage", "/api/v1/dashboard/mfa-coverage"] as const,
  ])("%s passes the payload straight through", async (fnName, path) => {
    mockRequestDocumentJson.mockResolvedValueOnce({ total: 1 });

    const fn = (dashboard as unknown as Record<string, () => Promise<unknown>>)[fnName];

    await expect(fn()).resolves.toEqual({ total: 1 });
    expect(lastRequest().path).toBe(path);
  });

  it("unwraps distribution series that arrive inside `data`", async () => {
    mockRequestDocumentJson.mockResolvedValue({ data: [{ label: "google", value: 2 }] });

    await expect(dashboard.getProviderDistribution()).resolves.toEqual([
      { label: "google", value: 2 },
    ]);
    await expect(dashboard.getLoginHeatmap()).resolves.toEqual([{ label: "google", value: 2 }]);
    await expect(dashboard.getTrends()).resolves.toEqual([{ label: "google", value: 2 }]);
  });

  it("falls back to the raw payload when it is already the series", async () => {
    mockRequestDocumentJson.mockResolvedValue([{ label: "github", value: 1 }]);

    await expect(dashboard.getOrgUserDistribution()).resolves.toEqual([
      { label: "github", value: 1 },
    ]);
    await expect(dashboard.getActivityHeatmap()).resolves.toEqual([{ label: "github", value: 1 }]);
  });
});

describe("payments admin endpoints", () => {
  it("lists channel configs with paging", async () => {
    mockRequestDocumentJson.mockResolvedValueOnce(listWrapper([{ id: "cfg-1" }]));

    await paymentsAdmin.listChannelConfigs({ page: 2, pageSize: 5 });

    expect(lastRequest().path).toContain("page=2");
    expect(lastRequest().path).toContain("pageSize=5");
  });

  it("creates a channel config", async () => {
    await paymentsAdmin.createChannelConfig({ provider: "stripe" } as never);

    expect(lastRequest().init.method).toBe("POST");
    expect(bodyOf(lastRequest().init)).toEqual({ provider: "stripe" });
  });

  it("moves a channel config through a lifecycle transition", async () => {
    await paymentsAdmin.transitionChannelConfig("cfg-1", { action: "enable" } as never);

    expect(lastRequest().path).toContain("cfg-1");
    expect(lastRequest().init.method).toBe("POST");
  });

  it("resolves a recon item with the operator's note", async () => {
    await paymentsAdmin.resolveReconItem("item-1", { resolution: "matched" } as never);

    expect(lastRequest().path).toContain("item-1:resolve");
    expect(bodyOf(lastRequest().init)).toEqual({ resolution: "matched" });
  });

  it("lists attempts and refunds for one payment", async () => {
    mockRequestDocumentJson.mockResolvedValue(listWrapper([]));

    await paymentsAdmin.listAttemptsByPayment("pay-1");
    expect(lastRequest().path).toContain("pay-1");

    await paymentsAdmin.listRefundsByPayment("pay-1");
    expect(lastRequest().path).toContain("pay-1");
    expect(lastRequest().path).not.toBe(mockRequestDocumentJson.mock.calls[0][0]);
  });

  it("runs a reconciliation batch", async () => {
    await paymentsAdmin.runRecon({ provider: "stripe", date: "2026-05-01" } as never);

    expect(lastRequest().init.method).toBe("POST");
    expect(lastRequest().path).toContain(":run");
  });

  it("lists callback receipts", async () => {
    mockRequestDocumentJson.mockResolvedValueOnce(listWrapper([]));

    await paymentsAdmin.listCallbackReceipts({ page: 1 });

    expect(lastRequest().path).toContain("callback");
  });
});
