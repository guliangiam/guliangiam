import { useMemo } from "react";
import { useQuery } from "@tanstack/react-query";
import {
  listMyNotificationEvents,
  listNotificationEvents,
  type NotificationEventCatalogEntry as NotificationEventCatalogDTO,
} from "@/shared/api/iam/notification-events";

/**
 * 通知事件目录的前端访问层。
 *
 * 目录唯一事实源是 `contracts/registries/notification-events.yaml`，后端经
 * `scripts/gen_notification_catalog.py` 生成并暴露为 HTTP 接口。这里只做
 * react-query 缓存与派生查询，不再保留任何事件镜像：注册表变更后前端
 * 下一次请求即得到新目录，不会出现镜像静默漂移。
 *
 * 管理面（模板中心 / 渠道策略 / 投递台账）使用 `scope: "management"`，
 * 个人订阅页使用 `scope: "me"`（只要求会话主体）。
 */

export const NOTIFICATION_CHANNELS = [
  "inapp",
  "email",
  "sms",
  "wechat_official",
  "wecom_app",
  "dingtalk",
  "lark",
  "qq",
] as const;

export type NotificationChannel = (typeof NOTIFICATION_CHANNELS)[number];

export type NotificationEventCategory =
  | "system"
  | "security"
  | "business"
  | "feedback"
  | "announcement";

/** 页面消费的目录项；eventType 是后端 eventKey 的前端命名。 */
export type NotificationCatalogEntry = {
  eventType: string;
  category: NotificationEventCategory;
  /** L1 平台默认有序渠道；inapp 永远存在且是最终兜底。 */
  defaultChannels: NotificationChannel[];
  /** 必达类别：用户退订不生效，但频控与渠道侧抑制仍然生效。 */
  mandatory: boolean;
  /** 终态失败后是否允许跨渠道降级。 */
  fallbackEligible: boolean;
  templateKey: string;
};

const CATALOG_KEY = ["notification-events"] as const;

function toCatalogEntry(item: NotificationEventCatalogDTO): NotificationCatalogEntry {
  return {
    eventType: item.eventKey,
    category: item.category as NotificationEventCategory,
    defaultChannels: item.defaultChannels.filter((channel): channel is NotificationChannel =>
      (NOTIFICATION_CHANNELS as readonly string[]).includes(channel),
    ),
    mandatory: item.mandatory,
    fallbackEligible: item.fallbackEligible,
    templateKey: item.templateKey || item.eventKey,
  };
}

/** 平台默认允许的外部渠道（按 L1 顺序，去掉隐式 inapp）。 */
export function externalChannelsOf(entry: NotificationCatalogEntry): NotificationChannel[] {
  return entry.defaultChannels.filter((channel) => channel !== "inapp");
}

export function useNotificationEventCatalog(options: { scope?: "management" | "me" } = {}) {
  const scope = options.scope ?? "management";
  const query = useQuery({
    queryKey: [...CATALOG_KEY, scope],
    queryFn: scope === "me" ? listMyNotificationEvents : listNotificationEvents,
    staleTime: 5 * 60_000,
  });

  const entries = useMemo(() => (query.data ?? []).map(toCatalogEntry), [query.data]);
  const index = useMemo(
    () => new Map(entries.map((entry) => [entry.eventType, entry] as const)),
    [entries],
  );

  return {
    entries,
    loading: query.isLoading,
    error: query.error,
    entry: (eventType: string) => index.get(eventType),
    externalChannels: (eventType: string) => {
      const entry = index.get(eventType);
      return entry ? externalChannelsOf(entry) : [];
    },
    isMandatory: (eventType: string) => index.get(eventType)?.mandatory ?? false,
    options: entries.map((entry) => ({ value: entry.eventType, label: entry.eventType })),
  };
}
