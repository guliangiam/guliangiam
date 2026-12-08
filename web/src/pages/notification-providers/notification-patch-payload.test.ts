import { describe, expect, it } from "vitest";
import { buildNotificationChannelConfig } from "./notification-patch-payload";

describe("buildNotificationChannelConfig", () => {
  it("preserves Push MFA native keys when a channel form saves", () => {
    const nativeConfig = {
      clientId: "push-client",
      clientSecret: "pu***ue",
      clientSecret2: "se***ue",
      metadata: "https://example.com/metadata",
    };
    const config = buildNotificationChannelConfig("slack", { nativeConfig });
    expect(config).toEqual(nativeConfig);
  });

  it("merges dedicated email fields without dropping unknown keys", () => {
    const config = buildNotificationChannelConfig("email", {
      nativeConfig: { clientSecret: "masked", regionId: "cn" },
      smtpHost: "smtp.example.com",
      smtpPort: "587",
      fromAddress: "noreply@example.com",
      smtpUsername: "user",
    });
    expect(config).toMatchObject({
      clientSecret: "masked",
      regionId: "cn",
      host: "smtp.example.com",
      port: "587",
      from: "noreply@example.com",
      username: "user",
    });
  });
});
