import { describe, expect, it } from "vitest";

import { HttpError } from "@/shared/api/http";
import { buildDedicatedCreateRequest, DEDICATED_CHANNEL_FIELDS } from "./provider-create-adapters";
import {
  buildProviderCategoryReset,
  CATEGORY_CONFIG_FIELDS,
  countClearedCredentials,
  managedKindErrorInfo,
  providerCreateDraftScope,
  providerCreateTitleKey,
} from "./provider-create-state";

describe("buildProviderCategoryReset", () => {
  it.each(CATEGORY_CONFIG_FIELDS)("clears shared stale field %s", (field) => {
    const reset = buildProviderCategoryReset("Captcha", {
      isNew: true,
      canUseDedicatedNotification: true,
    });
    expect(reset[field]).toBe("");
  });

  it.each(DEDICATED_CHANNEL_FIELDS)("clears dedicated stale field %s", (field) => {
    const reset = buildProviderCategoryReset("Captcha", {
      isNew: true,
      canUseDedicatedNotification: true,
    });
    expect(reset[field]).toBe("");
  });

  it("resets collection values and selects the FaceId dedicated type", () => {
    const reset = buildProviderCategoryReset("FaceId", {
      isNew: true,
      canUseDedicatedNotification: true,
    });
    expect(reset.scopes).toEqual([]);
    expect(reset.port).toBe(0);
    expect(reset.providerType).toBe("aliyun");
  });

  it("selects the Captcha default UI kind on create", () => {
    const reset = buildProviderCategoryReset("Captcha", {
      isNew: true,
      canUseDedicatedNotification: true,
    });
    expect(reset.providerType).toBe("Default");
  });

  it("selects dedicated Notification defaults when permitted", () => {
    const reset = buildProviderCategoryReset("Notification", {
      isNew: true,
      canUseDedicatedNotification: true,
    });
    expect(reset.notificationSource).toBe("dedicated");
    expect(reset.providerType).toBe("email");
  });

  it("falls back to unified Push MFA defaults without dedicated permission", () => {
    const reset = buildProviderCategoryReset("Notification", {
      isNew: true,
      canUseDedicatedNotification: false,
    });
    expect(reset.notificationSource).toBe("unified");
    expect(reset.providerType).toBe("DingTalk");
  });

  it("does not assign create-only source/type defaults while editing", () => {
    const reset = buildProviderCategoryReset("OAuth", {
      isNew: false,
      canUseDedicatedNotification: true,
    });
    expect(reset.notificationSource).toBeUndefined();
    expect(reset.providerType).toBeUndefined();
  });

  it.each(["OAuth", "Captcha", "Notification", "FaceId", "IDVerification"] as const)(
    "removes every previous credential when switching to %s",
    (category) => {
      const stale = Object.fromEntries(
        [...CATEGORY_CONFIG_FIELDS, ...DEDICATED_CHANNEL_FIELDS].map((field) => [
          field,
          `stale-${field}`,
        ]),
      );
      const reset = buildProviderCategoryReset(category, {
        isNew: true,
        canUseDedicatedNotification: true,
      });
      const next = { ...stale, ...reset };
      for (const field of CATEGORY_CONFIG_FIELDS) expect(next[field]).toBe("");
      for (const field of DEDICATED_CHANNEL_FIELDS) expect(next[field]).toBe("");
      expect(next.scopes).toEqual([]);
      expect(next.port).toBe(0);
      expect(next.providerType).toBe(
        category === "FaceId"
          ? "aliyun"
          : category === "Notification"
            ? "email"
            : category === "Captcha"
              ? "Default"
              : undefined,
      );
    },
  );
});

describe("dedicated create request source isolation", () => {
  const identity = {
    organizationId: "org-1",
    name: "demo",
    displayName: "Demo",
    isEnabled: true,
  };

  it("does not send OAuth, SMTP or FaceId fields to Captcha", () => {
    const request = buildDedicatedCreateRequest({
      ...identity,
      category: "Captcha",
      providerType: "recaptcha",
      clientId: "site",
      clientSecret: "secret",
      smtpHost: "smtp.example.com",
      accessToken: "smtp-password",
      accessKeyId: "face-id",
      endpoint: "face.example.com",
    });
    expect(request?.source).toBe("captcha");
    expect(request?.payload).toMatchObject({ siteKey: "site", secretKey: "secret" });
    for (const field of ["smtpHost", "accessToken", "accessKeyId", "endpoint", "clientId"]) {
      expect(request?.payload[field]).toBeUndefined();
    }
  });

  it("maps only the selected email channel config for Notification", () => {
    const request = buildDedicatedCreateRequest({
      ...identity,
      category: "Notification",
      notificationSource: "dedicated",
      providerType: "email",
      smtpHost: "smtp.example.com",
      smtpPort: "587",
      fromAddress: "noreply@example.com",
      corpId: "stale-corp",
      agentId: "stale-agent",
      accessKeyId: "stale-sms-key",
      signName: "stale-sign",
      templateCode: "stale-template",
      clientId: "stale-oauth-client",
    });
    expect(request?.source).toBe("notification");
    expect(request?.payload).toMatchObject({
      providerType: "email",
      config: {
        host: "smtp.example.com",
        port: "587",
        from: "noreply@example.com",
        username: "",
      },
    });
    expect(request?.payload).not.toHaveProperty("corpId");
    expect(request?.payload).not.toHaveProperty("accessKeyId");
    expect(request?.payload).not.toHaveProperty("clientId");
    expect(JSON.stringify(request?.payload.config)).not.toContain("stale-");
  });

  it("does not send SMTP or OAuth fields to FaceId", () => {
    const request = buildDedicatedCreateRequest({
      ...identity,
      category: "FaceId",
      providerType: "aliyun",
      accessKeyId: "face-key",
      accessKeySecret: "face-secret",
      endpoint: "face.example.com",
      smtpHost: "smtp.example.com",
      clientId: "oauth-client",
    });
    expect(request?.source).toBe("face-id");
    expect(request?.payload).toMatchObject({
      accessKeyId: "face-key",
      accessKeySecret: "face-secret",
      endpoint: "face.example.com",
    });
    expect(request?.payload).not.toHaveProperty("smtpHost");
    expect(request?.payload).not.toHaveProperty("clientId");
  });
});

describe("providerCreateDraftScope", () => {
  it("isolates the unified entry under a stable scope", () => {
    expect(providerCreateDraftScope(new URLSearchParams(""))).toBe("new:unified");
  });

  it("keys explicit category deep links by category", () => {
    expect(providerCreateDraftScope(new URLSearchParams("category=FaceId"))).toBe("new:FaceId");
    expect(providerCreateDraftScope(new URLSearchParams("category=Captcha"))).toBe("new:Captcha");
  });

  it("separates dedicated and unified Notification drafts", () => {
    expect(
      providerCreateDraftScope(new URLSearchParams("category=Notification&source=dedicated")),
    ).toBe("new:Notification:dedicated");
    expect(
      providerCreateDraftScope(new URLSearchParams("category=Notification&source=unified")),
    ).toBe("new:Notification:unified");
  });

  it("does not collapse unrelated categories onto one shared key", () => {
    const faceId = providerCreateDraftScope(new URLSearchParams("category=FaceId"));
    const notification = providerCreateDraftScope(
      new URLSearchParams("category=Notification&source=dedicated"),
    );
    expect(faceId).not.toBe(notification);
    expect(faceId).not.toBe("new");
  });
});

describe("providerCreateTitleKey", () => {
  it("uses the matching dedicated category title key", () => {
    expect(providerCreateTitleKey("FaceId")).toBe("faceId.newProvider");
    expect(providerCreateTitleKey("Captcha")).toBe("captcha.newProvider");
    expect(providerCreateTitleKey("Notification")).toBe("notification.newProvider");
  });

  it("falls back to the generic provider title for other/empty categories", () => {
    expect(providerCreateTitleKey("OAuth")).toBe("provider.newProvider");
    expect(providerCreateTitleKey("SAML")).toBe("provider.newProvider");
    expect(providerCreateTitleKey(undefined)).toBe("provider.newProvider");
    expect(providerCreateTitleKey(null)).toBe("provider.newProvider");
    expect(providerCreateTitleKey("")).toBe("provider.newProvider");
  });
});

describe("countClearedCredentials", () => {
  it("counts only filled credential fields declared by the registry", () => {
    const values = {
      organizationId: "org-1",
      name: "demo",
      clientId: "client-id",
      clientSecret: "",
      cert: "-----BEGIN CERTIFICATE-----",
    };
    expect(countClearedCredentials(values, "OAuth")).toBe(2);
    // FaceId 只声明 AccessKey 两项，身份类凭据不计入。
    expect(countClearedCredentials(values, "FaceId")).toBe(0);
    expect(countClearedCredentials(null, "OAuth")).toBe(0);
  });

  it("treats whitespace-only values as empty", () => {
    expect(countClearedCredentials({ clientId: "   " }, "OAuth")).toBe(0);
  });
});

describe("managedKindErrorInfo", () => {
  function managedError(managedBy: string, value?: string) {
    const error = new HttpError(422, {}, "managed");
    error.details = { field: "kind", value, managedBy };
    return error;
  }

  it("maps a managed-kind 422 to its dedicated console path", () => {
    expect(managedKindErrorInfo(managedError("/api/v1/captcha-providers", "recaptcha"))).toEqual({
      kind: "recaptcha",
      managedBy: "/api/v1/captcha-providers",
      consolePath: "/providers?category=Captcha",
    });
    expect(managedKindErrorInfo(managedError("/api/v1/face-id-providers"))?.consolePath).toBe(
      "/providers?category=FaceId",
    );
    expect(managedKindErrorInfo(managedError("/api/v1/ldaps"))?.consolePath).toBe("/ldaps");
  });

  it("falls back to the provider list for unknown management endpoints", () => {
    expect(managedKindErrorInfo(managedError("/api/v1/unknown"))?.consolePath).toBe("/providers");
  });

  it("ignores non-422 and unmanaged errors", () => {
    const conflict = new HttpError(409, {}, "conflict");
    expect(managedKindErrorInfo(conflict)).toBeNull();
    const plain = new HttpError(422, {}, "validation");
    plain.details = { field: "name" };
    expect(managedKindErrorInfo(plain)).toBeNull();
    expect(managedKindErrorInfo(new Error("boom"))).toBeNull();
  });
});
