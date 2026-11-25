import { describe, it, expect } from "vitest";
import { HttpError } from "@/shared/api/http";
import { resolveBrandLoadAlert } from "./auth-brand-error";

const context = { organization: "acme", application: "lims" };

describe("resolveBrandLoadAlert", () => {
  it("calls a missing response a connectivity problem", () => {
    expect(resolveBrandLoadAlert({ ...context, error: new TypeError("Failed to fetch") })).toEqual({
      key: "appBrandUnreachable",
    });
  });

  // 404 是地址形态问题（组织段写成了应用名、缺 ?application=），不是服务故障。
  it("attributes a 404 to the entry address and echoes both segments", () => {
    expect(
      resolveBrandLoadAlert({ ...context, error: new HttpError(404, { error: "not found" }) }),
    ).toEqual({
      key: "appBrandNotFound",
      params: { application: "lims", organization: "acme" },
    });
  });

  it("keeps the 404 message readable when a segment is unknown", () => {
    expect(
      resolveBrandLoadAlert({
        error: new HttpError(404, {}),
        organization: "",
        application: "",
      }),
    ).toEqual({ key: "appBrandNotFound", params: { application: "-", organization: "-" } });
  });

  it("reports the status for a server failure", () => {
    expect(resolveBrandLoadAlert({ ...context, error: new HttpError(503, {}) })).toEqual({
      key: "appBrandServiceError",
      params: { status: 503 },
    });
  });

  it("falls back to the generic failure for other statuses", () => {
    expect(resolveBrandLoadAlert({ ...context, error: new HttpError(400, {}) })).toEqual({
      key: "appBrandLoadFailed",
    });
  });
});
