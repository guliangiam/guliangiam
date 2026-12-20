/**
 * 通知事件目录的前端只读镜像。
 *
 * 唯一事实源是 `contracts/registries/notification-events.yaml`（运行期由
 * `internal/app/notifications/catalog_generated.go` 消费）。后端目前没有
 * “列出已登记事件”的 HTTP 端点，而渠道策略与用户订阅都需要知道 L1 平台默认
 * 渠道、必达类别和降级可用性。这里因此保留一份最小镜像，并由
 * `notification-catalog.test.ts` 直接解析注册表 YAML 做双向比对：
 * 注册表增删事件或改动字段时该测试会失败，避免镜像静默漂移。
 *
 * 后端补齐 `GET /api/v1/notification-events` 后应删除本文件并改用接口。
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

export const NOTIFICATION_EVENT_CATALOG: readonly NotificationCatalogEntry[] = [
  {
    eventType: "user.registered",
    category: "system",
    defaultChannels: ["inapp", "email"],
    mandatory: false,
    fallbackEligible: false,
    templateKey: "user.registered",
  },
  {
    eventType: "user.password.reset",
    category: "security",
    defaultChannels: ["inapp", "email", "sms"],
    mandatory: true,
    fallbackEligible: true,
    templateKey: "user.password.reset",
  },
  {
    eventType: "auth.password.changed",
    category: "security",
    defaultChannels: ["inapp", "email", "sms"],
    mandatory: true,
    fallbackEligible: true,
    templateKey: "auth.password.changed",
  },
  {
    eventType: "auth.login.failed",
    category: "security",
    defaultChannels: ["inapp", "email"],
    mandatory: true,
    fallbackEligible: true,
    templateKey: "auth.login.failed",
  },
  {
    eventType: "idv.verification.completed",
    category: "security",
    defaultChannels: ["inapp", "email"],
    mandatory: true,
    fallbackEligible: true,
    templateKey: "idv.verification.completed",
  },
  {
    eventType: "tickets.created",
    category: "feedback",
    defaultChannels: ["inapp", "email"],
    mandatory: false,
    fallbackEligible: false,
    templateKey: "tickets.created",
  },
  {
    eventType: "tickets.assigned",
    category: "feedback",
    defaultChannels: ["inapp", "email"],
    mandatory: false,
    fallbackEligible: false,
    templateKey: "tickets.assigned",
  },
  {
    eventType: "tickets.status_changed",
    category: "feedback",
    defaultChannels: ["inapp", "email"],
    mandatory: false,
    fallbackEligible: false,
    templateKey: "tickets.status_changed",
  },
  {
    eventType: "tickets.replied",
    category: "feedback",
    defaultChannels: ["inapp", "email"],
    mandatory: false,
    fallbackEligible: false,
    templateKey: "tickets.replied",
  },
  {
    eventType: "risk.critical_alert.dispatched",
    category: "security",
    defaultChannels: ["inapp", "email", "sms"],
    mandatory: true,
    fallbackEligible: true,
    templateKey: "risk.critical_alert.dispatched",
  },
  {
    eventType: "ai.quota.exceeded",
    category: "system",
    defaultChannels: ["inapp", "email"],
    mandatory: true,
    fallbackEligible: true,
    templateKey: "ai.quota.exceeded",
  },
  {
    eventType: "ai.provider.circuit_opened",
    category: "system",
    defaultChannels: ["inapp", "email"],
    mandatory: false,
    fallbackEligible: true,
    templateKey: "ai.provider.circuit_opened",
  },
  {
    eventType: "invitation.expiring",
    category: "business",
    defaultChannels: ["inapp", "email"],
    mandatory: false,
    fallbackEligible: false,
    templateKey: "invitation.expiring",
  },
  {
    eventType: "credential.expiring",
    category: "security",
    defaultChannels: ["inapp", "email"],
    mandatory: true,
    fallbackEligible: true,
    templateKey: "credential.expiring",
  },
  {
    eventType: "application.client_certificate.expiring",
    category: "business",
    defaultChannels: ["inapp", "email"],
    mandatory: false,
    fallbackEligible: false,
    templateKey: "application.client_certificate.expiring",
  },
  {
    eventType: "notifications.broadcast.sent",
    category: "announcement",
    defaultChannels: ["inapp"],
    mandatory: false,
    fallbackEligible: false,
    templateKey: "notifications.broadcast.sent",
  },
] as const;

const catalogIndex = new Map(
  NOTIFICATION_EVENT_CATALOG.map((entry) => [entry.eventType, entry] as const),
);

export function notificationEventEntry(eventType: string): NotificationCatalogEntry | undefined {
  return catalogIndex.get(eventType);
}

export function isMandatoryNotificationEvent(eventType: string): boolean {
  return notificationEventEntry(eventType)?.mandatory ?? false;
}

/**
 * 平台默认允许的外部渠道（按 L1 顺序，去掉隐式 inapp）。
 * 租户策略只能在这组渠道里收窄或重排，不能新增。
 */
export function platformExternalChannels(eventType: string): NotificationChannel[] {
  return (notificationEventEntry(eventType)?.defaultChannels ?? []).filter(
    (channel) => channel !== "inapp",
  );
}

export function notificationEventOptions() {
  return NOTIFICATION_EVENT_CATALOG.map((entry) => ({
    value: entry.eventType,
    label: entry.eventType,
  }));
}
