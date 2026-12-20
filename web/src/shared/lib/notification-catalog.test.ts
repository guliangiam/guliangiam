import { readFileSync } from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";
import {
  NOTIFICATION_EVENT_CATALOG,
  isMandatoryNotificationEvent,
  platformExternalChannels,
} from "./notification-catalog";

/**
 * 事件目录镜像的唯一事实源是 contracts/registries/notification-events.yaml。
 * 后端暂无“列出事件”的接口，前端只能镜像；该测试把镜像钉在注册表上，任何
 * 增删事件或改动 default_channels/mandatory/fallback_eligible 都会让它失败。
 */
const REPO_ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "../../../..");
const REGISTRY_PATH = path.join(REPO_ROOT, "contracts/registries/notification-events.yaml");

type RegistryEvent = {
  eventType: string;
  category: string;
  defaultChannels: string[];
  mandatory: boolean;
  fallbackEligible: boolean;
  templateKey: string;
};

function parseRegistry(source: string): RegistryEvent[] {
  const blocks = source.split(/^  - event_type: /m).slice(1);
  return blocks.map((block) => {
    const lines = block.split(/\r?\n/);
    const read = (prefix: string) => {
      const line = lines.find((item) => item.trimStart().startsWith(prefix));
      return line ? line.trim().slice(prefix.length).trim() : "";
    };
    const eventType = lines[0].trim();
    const channels = read("default_channels:").replace(/[[\]]/g, "");
    return {
      eventType,
      category: read("category:"),
      defaultChannels: channels
        .split(",")
        .map((channel) => channel.trim())
        .filter(Boolean),
      mandatory: read("mandatory:") === "true",
      fallbackEligible: read("fallback_eligible:") === "true",
      templateKey: read("template_key:") || eventType,
    };
  });
}

describe("notification event catalog mirror", () => {
  it("matches the registry event set and every mirrored field", () => {
    const registry = parseRegistry(readFileSync(REGISTRY_PATH, "utf8"));
    expect(registry.length).toBeGreaterThan(0);
    expect(NOTIFICATION_EVENT_CATALOG).toHaveLength(registry.length);

    for (const expected of registry) {
      const actual = NOTIFICATION_EVENT_CATALOG.find(
        (entry) => entry.eventType === expected.eventType,
      );
      expect(actual, `${expected.eventType} is missing from the mirror`).toBeDefined();
      expect(actual).toMatchObject({
        category: expected.category,
        defaultChannels: expected.defaultChannels,
        mandatory: expected.mandatory,
        fallbackEligible: expected.fallbackEligible,
        templateKey: expected.templateKey,
      });
    }
  });

  it("never exposes inapp as a tenant-selectable external channel", () => {
    for (const entry of NOTIFICATION_EVENT_CATALOG) {
      expect(platformExternalChannels(entry.eventType)).not.toContain("inapp");
    }
  });

  it("derives mandatory from the same entry the registry uses", () => {
    expect(isMandatoryNotificationEvent("auth.password.changed")).toBe(true);
    expect(isMandatoryNotificationEvent("tickets.created")).toBe(false);
    expect(isMandatoryNotificationEvent("unknown.event")).toBe(false);
  });
});
