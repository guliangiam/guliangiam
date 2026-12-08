import { describe, it, expect } from "vitest";
import { checkAccessUrl } from "./access-url-check";

const context = {
  origin: "https://id.example.com",
  organizationSlug: "acme",
  applicationSlug: "lims",
};

describe("checkAccessUrl", () => {
  it("accepts an empty value (default entry)", () => {
    expect(checkAccessUrl("", "signin", context)).toBeNull();
    expect(checkAccessUrl(undefined, "signup", context)).toBeNull();
  });

  it("accepts the default organization + application form", () => {
    expect(
      checkAccessUrl("https://id.example.com/login/acme?application=lims", "signin", context),
    ).toBeNull();
  });

  // `/login/{应用slug}` 是本轮扩展的入口形态：组织段由后端按 appSlug 反查。
  it("accepts an application-slug entry without an application parameter", () => {
    expect(checkAccessUrl("https://id.example.com/login/lims", "signin", context)).toBeNull();
    expect(checkAccessUrl("https://id.example.com/signup/lims", "signup", context)).toBeNull();
  });

  it("accepts a site-relative entry", () => {
    expect(checkAccessUrl("/login/acme?application=lims", "signin", context)).toBeNull();
  });

  it("rejects an unparsable address", () => {
    expect(checkAccessUrl("not a url", "signin", context)).toEqual({
      code: "invalidOrUnknownPath",
    });
  });

  it("rejects a path that is not a sign-in/sign-up entry", () => {
    expect(checkAccessUrl("https://id.example.com/portal/acme", "signin", context)).toEqual({
      code: "invalidOrUnknownPath",
    });
  });

  it("reports a segment that is neither the organization nor the application", () => {
    expect(checkAccessUrl("https://id.example.com/login/other", "signin", context)).toEqual({
      code: "orgMismatch",
      actualOrganization: "other",
    });
  });

  it("reports the organization entry without an application parameter", () => {
    expect(checkAccessUrl("https://id.example.com/login/acme", "signin", context)).toEqual({
      code: "missingApplication",
    });
  });

  it("reports an application parameter pointing at another application", () => {
    expect(
      checkAccessUrl("https://id.example.com/login/acme?application=other", "signin", context),
    ).toEqual({ code: "applicationMismatch", actualApplication: "other" });
  });

  it("reports an application parameter that conflicts with an application-slug entry", () => {
    expect(
      checkAccessUrl("https://id.example.com/login/lims?application=other", "signin", context),
    ).toEqual({ code: "applicationMismatch", actualApplication: "other" });
  });

  it("leaves protocol entries alone", () => {
    expect(
      checkAccessUrl("https://id.example.com/login/oauth/authorize?client_id=x", "signin", context),
    ).toBeNull();
    expect(
      checkAccessUrl("https://id.example.com/login/saml/authorize/acme/lims", "signin", context),
    ).toBeNull();
    expect(
      checkAccessUrl("https://id.example.com/cas/lims/acme/login", "signin", context),
    ).toBeNull();
  });

  it("does not guess when the organization slug is still unknown", () => {
    expect(
      checkAccessUrl("https://id.example.com/login/whatever", "signin", {
        ...context,
        organizationSlug: "",
        applicationSlug: "",
      }),
    ).toBeNull();
  });
});
