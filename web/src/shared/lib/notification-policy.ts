import type {
  NotificationCatalogEntry,
  NotificationChannel,
} from "@/shared/lib/notification-catalog";
import { platformExternalChannels } from "@/shared/lib/notification-catalog";

/**
 * 租户渠道策略的纯校验/构造逻辑（DES-010 §4.1）。
 *
 * 后端 `ComposeChannelPlan`（internal/app/notifications/policy.go）的语义：
 *   - 租户只能使用 L1 平台默认渠道，不能凭空新增；
 *   - items 是“完整计划”，未列出的平台渠道视为被收窄掉；
 *   - 站内信始终由后端追加在末尾，任何一层都不能关闭；
 *   - `mandatoryEscalate` 只能把事件升级为必达，不能关闭平台必达；
 *   - `fallbackEligible` 传 false 对平台必达事件无效（后端保持平台值）。
 *
 * 页面只允许收窄或重排，因此校验也按同一组不变量实现。
 */

export type NotificationPolicyDraft = {
  enabled: boolean;
  mandatoryEscalate: boolean;
  fallbackEligible: boolean | null;
  /** 外部渠道的有序列表；inapp 不在其中，由页面固定展示为兜底。 */
  channels: NotificationChannel[];
};

export type PolicyValidationCode =
  | "channels_required"
  | "channel_not_in_platform_plan"
  | "channel_duplicated";

export type PolicyValidationIssue = {
  code: PolicyValidationCode;
  channel?: string;
};

export function emptyPolicyDraft(): NotificationPolicyDraft {
  return {
    enabled: true,
    mandatoryEscalate: false,
    fallbackEligible: null,
    channels: [],
  };
}

/** 平台默认的外部渠道顺序（inapp 单独作为兜底展示）。 */
export function platformDraft(entry: NotificationCatalogEntry): NotificationPolicyDraft {
  return {
    enabled: true,
    mandatoryEscalate: false,
    fallbackEligible: null,
    channels: platformExternalChannels(entry.eventType),
  };
}

export function channelsFromPolicyItems(
  items: Array<{ channel: string; position?: number }>,
): NotificationChannel[] {
  return [...items]
    .sort((left, right) => (left.position ?? 0) - (right.position ?? 0))
    .map((item) => item.channel)
    .filter((channel): channel is NotificationChannel => channel !== "inapp");
}

/**
 * 校验租户草稿。只返回真实违反后端不变量的项，不做风格检查。
 *
 * `channels_required` 的原因不是“空数组非法”，而是后端把 `len(reordered)==0`
 * 解释为“没有覆盖”，于是空列表保存后仍然走完整平台计划，与操作者看到的
 * “只保留站内信”不一致。页面必须阻止这种静默无效的保存。
 */
export function validatePolicyDraft(
  entry: NotificationCatalogEntry,
  draft: NotificationPolicyDraft,
): PolicyValidationIssue[] {
  const issues: PolicyValidationIssue[] = [];
  if (!draft.enabled) return issues;

  const allowed = new Set(platformExternalChannels(entry.eventType));
  const seen = new Set<string>();

  for (const channel of draft.channels) {
    if (!allowed.has(channel)) {
      issues.push({ code: "channel_not_in_platform_plan", channel });
    }
    if (seen.has(channel)) {
      issues.push({ code: "channel_duplicated", channel });
    }
    seen.add(channel);
  }

  if (allowed.size > 0 && draft.channels.length === 0) {
    issues.push({ code: "channels_required" });
  }

  return issues;
}

/**
 * 组装 PUT 请求体。位置按当前顺序重新编号，inapp 不进入 items（后端只接受
 * 外部渠道并自行追加兜底）；`fallbackEligible` 为 null 表示不覆盖。
 */
export function buildPolicyPayload(draft: NotificationPolicyDraft) {
  return {
    enabled: draft.enabled,
    mandatoryEscalate: draft.mandatoryEscalate,
    fallbackEligible: draft.fallbackEligible,
    items: draft.channels.map((channel, index) => ({
      channel,
      position: index,
      priority: 0,
      weight: 0,
      providerGroup: "",
    })),
  };
}

/**
 * 预览最终计划：租户渠道顺序 + 站内信兜底。
 * 与后端一致：enabled=false 或空列表时回到平台默认。
 */
export function effectiveChannelPlan(
  entry: NotificationCatalogEntry,
  draft: NotificationPolicyDraft,
): NotificationChannel[] {
  const channels =
    draft.enabled && draft.channels.length > 0
      ? draft.channels.filter((channel) =>
          platformExternalChannels(entry.eventType).includes(channel),
        )
      : platformExternalChannels(entry.eventType);
  return [...channels, "inapp"];
}
