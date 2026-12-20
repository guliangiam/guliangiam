import { z } from "zod";
import { requestDocumentJson } from "@/shared/api/http";
import { MY_NOTIFICATION_EVENTS, NOTIFICATION_EVENTS } from "@/shared/api/paths";

// ─────────────────────────────────────────────
// 通知事件目录
//
// 契约来源：internal/app/notifications/catalog_api.go（EventCatalogEntryDTO）
//   GET /api/v1/notification-events     管理面（notifications:read）
//   GET /api/v1/me/notification-events  会话主体
//
// 目录的唯一事实源是 contracts/registries/notification-events.yaml，
// 经 scripts/gen_notification_catalog.py 生成到后端；前端不再保留镜像。
// ─────────────────────────────────────────────

const eventCatalogItemSchema = z.object({
  eventKey: z.string(),
  category: z.string(),
  defaultChannels: z.array(z.string()).default([]),
  mandatory: z.boolean().default(false),
  fallbackEligible: z.boolean().default(false),
  templateKey: z.string().default(""),
});

const eventCatalogResponseSchema = z.object({
  items: z.array(eventCatalogItemSchema).default([]),
});

export type NotificationEventCatalogEntry = z.infer<typeof eventCatalogItemSchema>;

export async function listNotificationEvents(): Promise<NotificationEventCatalogEntry[]> {
  const response = await requestDocumentJson<unknown>(NOTIFICATION_EVENTS);
  return eventCatalogResponseSchema.parse(response ?? { items: [] }).items;
}

export async function listMyNotificationEvents(): Promise<NotificationEventCatalogEntry[]> {
  const response = await requestDocumentJson<unknown>(MY_NOTIFICATION_EVENTS);
  return eventCatalogResponseSchema.parse(response ?? { items: [] }).items;
}
