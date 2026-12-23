// @vitest-environment jsdom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

vi.mock("@/shared/api/http", () => ({
  requestDocumentJson: vi.fn<(...args: unknown[]) => Promise<unknown>>(),
  requestBlob: vi.fn<(...args: unknown[]) => Promise<Response>>(),
}));

import { requestBlob, requestDocumentJson } from "@/shared/api/http";
import {
  createDsarRequest,
  downloadDsarExport,
  getDsarRequest,
  listDsarRequests,
  listOverdueDsarRequests,
  parseExportFilename,
  reviewDsarErasure,
  transitionDsarRequest,
} from "./privacy";

const mockJson = vi.mocked(requestDocumentJson);
const mockBlob = vi.mocked(requestBlob);

const dsar = {
  id: "dsar-1",
  organizationId: "org-1",
  subjectType: "user",
  subjectId: "user-1",
  requestType: "access",
  state: "received",
  slaDueAt: "2026-12-30T00:00:00Z",
  revision: 3,
  createdAt: "2026-12-20T00:00:00Z",
  updatedAt: "2026-12-20T00:00:00Z",
};

describe("privacy DSAR API client", () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it("lists DSARs with default paging query", async () => {
    mockJson.mockResolvedValueOnce({ items: [dsar], page: { page: 1, pageSize: 10, total: 1 } });
    const result = await listDsarRequests();
    expect(mockJson).toHaveBeenCalledWith("/api/v1/privacy/dsar?page=1&pageSize=10");
    expect(result.items).toHaveLength(1);
    expect(result.page.total).toBe(1);
  });

  it("passes explicit page/pageSize", async () => {
    mockJson.mockResolvedValueOnce({ items: [], page: { page: 3, pageSize: 20, total: 0 } });
    await listDsarRequests({ page: 3, pageSize: 20 });
    expect(mockJson).toHaveBeenCalledWith("/api/v1/privacy/dsar?page=3&pageSize=20");
  });

  it("falls back to an empty envelope when the body is empty", async () => {
    mockJson.mockResolvedValueOnce(undefined);
    const result = await listDsarRequests({ page: 2, pageSize: 50 });
    expect(result.items).toEqual([]);
    expect(result.page).toMatchObject({ page: 2, pageSize: 50, total: 0 });
  });

  it("fetches the overdue sweep as a bare JSON array", async () => {
    mockJson.mockResolvedValueOnce([dsar]);
    const result = await listOverdueDsarRequests(50);
    expect(mockJson).toHaveBeenCalledWith("/api/v1/privacy/dsar/overdue?limit=50");
    expect(Array.isArray(result)).toBe(true);
    expect(result[0].id).toBe("dsar-1");
  });

  it("normalizes a non-array overdue payload to an empty list", async () => {
    mockJson.mockResolvedValueOnce({ items: [] });
    expect(await listOverdueDsarRequests()).toEqual([]);
  });

  it("fetches one DSAR by encoded id", async () => {
    mockJson.mockResolvedValueOnce(dsar);
    await getDsarRequest("dsar a/1");
    expect(mockJson).toHaveBeenCalledWith("/api/v1/privacy/dsar/dsar%20a%2F1");
  });

  it("throws when detail body is empty", async () => {
    mockJson.mockResolvedValueOnce(undefined);
    await expect(getDsarRequest("missing")).rejects.toThrow(/empty response/);
  });

  it("creates a DSAR via POST JSON", async () => {
    mockJson.mockResolvedValueOnce({ ...dsar, id: "dsar-new" });
    const input = { subjectType: "user" as const, subjectId: "u-9", requestType: "erase" as const };
    const result = await createDsarRequest(input);
    expect(mockJson).toHaveBeenCalledWith(
      "/api/v1/privacy/dsar",
      expect.objectContaining({ method: "POST" }),
    );
    const body = JSON.parse(mockJson.mock.calls[0][1]!.body as string);
    expect(body).toEqual(input);
    expect(result.id).toBe("dsar-new");
  });

  it("throws when create returns empty body", async () => {
    mockJson.mockResolvedValueOnce(undefined);
    await expect(
      createDsarRequest({ subjectType: "user", subjectId: "u", requestType: "access" }),
    ).rejects.toThrow(/empty response/);
  });

  it("transitions a DSAR with target/reason/revision", async () => {
    mockJson.mockResolvedValueOnce({ ...dsar, state: "rejected", revision: 4 });
    await transitionDsarRequest("dsar-1", { target: "rejected", reason: "bad data", revision: 3 });
    const [url, init] = mockJson.mock.calls[0];
    expect(url).toBe("/api/v1/privacy/dsar/dsar-1/transition");
    expect(init?.method).toBe("POST");
    expect(JSON.parse(init!.body as string)).toEqual({
      target: "rejected",
      reason: "bad data",
      revision: 3,
    });
  });

  it("submits the erase dual-track review and returns the scope", async () => {
    const scope = {
      erase: [{ category: "profile", targetId: "u-1" }],
      retain: [{ category: "billing", legalBasis: "legal obligation", blocks: true }],
    };
    mockJson.mockResolvedValueOnce(scope);
    const input = { targets: scope.erase, retentions: scope.retain };
    const result = await reviewDsarErasure("dsar-1", input);
    const [url, init] = mockJson.mock.calls[0];
    expect(url).toBe("/api/v1/privacy/dsar/dsar-1/erase-review");
    expect(init?.method).toBe("POST");
    expect(JSON.parse(init!.body as string)).toEqual(input);
    expect(result).toEqual(scope);
  });

  it("falls back to empty tracks when review response is empty", async () => {
    mockJson.mockResolvedValueOnce(undefined);
    expect(await reviewDsarErasure("dsar-1", { targets: [], retentions: [] })).toEqual({
      erase: [],
      retain: [],
    });
  });

  it("parses the export filename from Content-Disposition", () => {
    expect(parseExportFilename('attachment; filename="privacy-export-d1.jsonl"', "d1")).toBe(
      "privacy-export-d1.jsonl",
    );
    expect(parseExportFilename("attachment; filename=export.jsonl", "d1")).toBe("export.jsonl");
    expect(parseExportFilename(null, "d 1")).toBe("privacy-export-d 1.jsonl");
  });

  describe("NDJSON download", () => {
    const createObjectURL = vi.fn<() => string>(() => "blob:mock-url");
    const revokeObjectURL = vi.fn<() => void>();
    const clickSpy = vi.spyOn(HTMLAnchorElement.prototype, "click").mockImplementation(() => {});

    beforeEach(() => {
      vi.stubGlobal("URL", { ...URL, createObjectURL, revokeObjectURL });
      createObjectURL.mockClear();
      revokeObjectURL.mockClear();
      clickSpy.mockClear();
    });

    afterEach(() => {
      vi.unstubAllGlobals();
    });

    it("triggers a browser download and reads evidence headers", async () => {
      const blob = new Blob(["{}\n"], { type: "application/x-ndjson" });
      mockBlob.mockResolvedValueOnce({
        blob: () => Promise.resolve(blob),
        headers: new Headers({
          "Content-Disposition": 'attachment; filename="privacy-export-dsar-1.jsonl"',
          "X-Record-Count": "42",
          "X-Checksum-Sha256": "abc123",
          "X-Region": "cn-north",
        }),
      } as unknown as Response);

      const receipt = await downloadDsarExport("dsar-1");

      expect(mockBlob).toHaveBeenCalledWith("/api/v1/privacy/exports/dsar-1");
      expect(createObjectURL).toHaveBeenCalledWith(blob);
      expect(revokeObjectURL).toHaveBeenCalledWith("blob:mock-url");
      expect(clickSpy).toHaveBeenCalledTimes(1);
      expect(receipt).toEqual({
        filename: "privacy-export-dsar-1.jsonl",
        recordCount: 42,
        checksum: "abc123",
        region: "cn-north",
      });
    });

    it("uses the fallback filename and null count for missing/invalid headers", async () => {
      mockBlob.mockResolvedValueOnce({
        blob: () => Promise.resolve(new Blob()),
        headers: new Headers({ "X-Record-Count": "n/a" }),
      } as unknown as Response);

      const receipt = await downloadDsarExport("dsar-2");
      expect(receipt.filename).toBe("privacy-export-dsar-2.jsonl");
      expect(receipt.recordCount).toBeNull();
      expect(receipt.checksum).toBeNull();
    });
  });
});
