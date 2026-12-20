import { describe, expect, it } from "vitest";
import type { NotificationCatalogEntry } from "./notification-catalog";
import {
  buildPolicyPayload,
  channelsFromPolicyItems,
  effectiveChannelPlan,
  platformDraft,
  validatePolicyDraft,
} from "./notification-policy";

const event: NotificationCatalogEntry = {
  eventType: "user.password.reset",
  category: "security",
  defaultChannels: ["inapp", "email", "sms"],
  mandatory: true,
  fallbackEligible: true,
  templateKey: "user.password.reset",
};

const optionalEvent: NotificationCatalogEntry = {
  eventType: "tickets.created",
  category: "feedback",
  defaultChannels: ["inapp", "email"],
  mandatory: false,
  fallbackEligible: false,
  templateKey: "tickets.created",
};

describe("notification channel policy rules", () => {
  it("starts from the platform plan and never includes inapp in tenant items", () => {
    const draft = platformDraft(event);
    expect(draft.channels).toEqual(["email", "sms"]);
    expect(buildPolicyPayload(draft).items.map((item) => item.channel)).toEqual(["email", "sms"]);
    expect(effectiveChannelPlan(event, draft)).toEqual(["email", "sms", "inapp"]);
  });

  it("allows narrowing and reordering but rejects channels outside the platform plan", () => {
    const narrowed = {
      enabled: true,
      mandatoryEscalate: false,
      fallbackEligible: null,
      channels: ["sms" as const],
    };
    expect(validatePolicyDraft(event, narrowed)).toEqual([]);
    expect(effectiveChannelPlan(event, narrowed)).toEqual(["sms", "inapp"]);

    const widened = {
      enabled: true,
      mandatoryEscalate: false,
      fallbackEligible: null,
      channels: ["email" as const, "wecom_app" as const],
    };
    expect(validatePolicyDraft(event, widened)).toEqual([
      { code: "channel_not_in_platform_plan", channel: "wecom_app" },
    ]);
  });

  it("rejects an empty tenant plan because the backend would silently keep the platform plan", () => {
    const empty = {
      enabled: true,
      mandatoryEscalate: false,
      fallbackEligible: null,
      channels: [],
    };
    expect(validatePolicyDraft(event, empty)).toEqual([{ code: "channels_required" }]);
  });

  it("rejects duplicate channels and ignores validation while the override is disabled", () => {
    const duplicated = {
      enabled: true,
      mandatoryEscalate: false,
      fallbackEligible: null,
      channels: ["email" as const, "email" as const],
    };
    expect(validatePolicyDraft(optionalEvent, duplicated)).toEqual([
      { code: "channel_duplicated", channel: "email" },
    ]);
    expect(validatePolicyDraft(optionalEvent, { ...duplicated, enabled: false })).toEqual([]);
  });

  it("keeps inapp as the last step even when the tenant narrows to one external channel", () => {
    const plan = effectiveChannelPlan(event, {
      enabled: true,
      mandatoryEscalate: true,
      fallbackEligible: true,
      channels: ["email"],
    });
    expect(plan.at(-1)).toBe("inapp");
    expect(plan).toEqual(["email", "inapp"]);
  });

  it("renumbers positions from the displayed order", () => {
    const payload = buildPolicyPayload({
      enabled: true,
      mandatoryEscalate: false,
      fallbackEligible: null,
      channels: ["sms", "email"],
    });
    expect(payload.items).toEqual([
      { channel: "sms", position: 0, priority: 0, weight: 0, providerGroup: "" },
      { channel: "email", position: 1, priority: 0, weight: 0, providerGroup: "" },
    ]);
  });

  it("maps persisted items back to an ordered channel list and drops inapp", () => {
    expect(
      channelsFromPolicyItems([
        { channel: "sms", position: 1 },
        { channel: "inapp", position: 2 },
        { channel: "email", position: 0 },
      ]),
    ).toEqual(["email", "sms"]);
  });
});
