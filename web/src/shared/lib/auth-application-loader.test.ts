import { describe, it, expect, vi, beforeEach } from "vitest";
import { HttpError } from "@/shared/api/http";
import { loadApplicationDetail, loadEntryApplicationDetail } from "./auth-application-loader";

const requestDocumentJsonMock = vi.fn<(url: string) => Promise<unknown>>();

vi.mock("@/shared/api/http", async (importOriginal) => {
  const actual = await importOriginal<typeof import("@/shared/api/http")>();
  return {
    ...actual,
    requestDocumentJson: (url: string) => requestDocumentJsonMock(url),
  };
});

function applicationPayload(slug: string, organizationSlug: string) {
  return { id: `id-${slug}`, name: slug, organizationSlug };
}

describe("loadEntryApplicationDetail", () => {
  beforeEach(() => {
    requestDocumentJsonMock.mockReset();
  });

  it("resolves through the organization segment when it exists", async () => {
    requestDocumentJsonMock.mockResolvedValue(applicationPayload("my-app", "my-org"));

    const detail = await loadEntryApplicationDetail({
      pathSegment: "my-org",
      applicationName: "my-app",
      allowApplicationSlugEntry: true,
    });

    expect(detail.name).toBe("my-app");
    expect(requestDocumentJsonMock).toHaveBeenCalledTimes(1);
    expect(requestDocumentJsonMock.mock.calls[0]?.[0]).toContain("ownerSlug=my-org");
    expect(requestDocumentJsonMock.mock.calls[0]?.[0]).toContain("appSlug=my-app");
  });

  // `/login/{应用slug}` 形态：组织段查不到才把路径段当应用 slug 反查。
  it("falls back to the application-slug entry on 404", async () => {
    requestDocumentJsonMock
      .mockRejectedValueOnce(new HttpError(404, { error: { code: "not_found" } }))
      .mockResolvedValueOnce(applicationPayload("lims", "ccbupt"));

    const detail = await loadEntryApplicationDetail({
      pathSegment: "lims",
      applicationName: "app-built-in",
      allowApplicationSlugEntry: true,
    });

    expect(detail.organizationSlug).toBe("ccbupt");
    const secondCall = requestDocumentJsonMock.mock.calls[1]?.[0] ?? "";
    expect(secondCall).toContain("appSlug=lims");
    expect(secondCall).not.toContain("ownerSlug=");
  });

  it("does not hide a real misconfiguration when the URL names the application", async () => {
    requestDocumentJsonMock.mockRejectedValue(new HttpError(404, { error: { code: "not_found" } }));

    await expect(
      loadEntryApplicationDetail({
        pathSegment: "my-org",
        applicationName: "typo-app",
        allowApplicationSlugEntry: false,
      }),
    ).rejects.toBeInstanceOf(HttpError);
    expect(requestDocumentJsonMock).toHaveBeenCalledTimes(1);
  });

  it("propagates non-404 failures without a second lookup", async () => {
    requestDocumentJsonMock.mockRejectedValue(
      new HttpError(503, { error: { code: "unavailable" } }),
    );

    await expect(
      loadEntryApplicationDetail({
        pathSegment: "lims",
        applicationName: "app-built-in",
        allowApplicationSlugEntry: true,
      }),
    ).rejects.toBeInstanceOf(HttpError);
    expect(requestDocumentJsonMock).toHaveBeenCalledTimes(1);
  });

  // 内置组织是 built-in；legacy 的 owner=admin 会让默认应用解析必然 404。
  it("uses the built-in organization as the owner segment", async () => {
    requestDocumentJsonMock.mockResolvedValue(applicationPayload("app-built-in", "built-in"));

    await loadApplicationDetail("app-built-in");

    expect(requestDocumentJsonMock.mock.calls[0]?.[0]).toContain("ownerSlug=built-in");
  });
});
