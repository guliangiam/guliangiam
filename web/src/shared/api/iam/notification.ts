import { z } from "zod";
import { iamListWithPagination, iamPost, type IamListParams } from "./client";
import { requestDocumentJson } from "@/shared/api/http";
import {
  NOTIFICATIONS,
  NOTIFICATIONS_MARK_ALL_READ,
  NOTIFICATION_DELIVERY_ATTEMPTS,
  NOTIFICATION_DELIVERY_RETRY,
  NOTIFICATION_MARK_READ,
} from "@/shared/api/paths";

// ─────────────────────────────────────────────
// 投递台账（notification_deliveries）
//
// 契约来源：internal/app/notifications/dto.go 的 NotificationDTO。
// 安全约束（DES-010 §12.3）：收件人只有掩码，列表/详情都不返回变量快照。
// ─────────────────────────────────────────────

const notificationItemSchema = z.object({
  id: z.string(),
  organizationId: z.string(),
  eventId: z.string().optional().default(""),
  eventType: z.string().optional().default(""),
  userId: z.string().optional().default(""),
  channel: z.string().optional().default(""),
  providerId: z.string().optional().default(""),
  providerKind: z.string().optional().default(""),
  templateVersionId: z.string().optional().default(""),
  templateLocale: z.string().optional().default(""),
  renderSource: z.string().optional().default(""),
  subject: z.string().optional().default(""),
  content: z.string().optional().default(""),
  recipientMasked: z.string().optional().default(""),
  recipientSet: z.boolean().optional().default(false),
  status: z.string(),
  attempts: z.number().optional().default(0),
  maxAttempts: z.number().optional().default(0),
  availableAt: z.string().optional(),
  providerMessageId: z.string().optional().default(""),
  lastErrorCode: z.string().optional().default(""),
  lastError: z.string().optional().default(""),
  deadAt: z.string().nullable().optional(),
  sentAt: z.string().nullable().optional(),
  createdAt: z.string(),
  updatedAt: z.string().optional(),
  revision: z.number().optional().default(0),
});

const deliveryAttemptSchema = z.object({
  id: z.string(),
  deliveryId: z.string(),
  attemptNo: z.number(),
  providerId: z.string().optional().default(""),
  providerKind: z.string().optional().default(""),
  status: z.string(),
  errorClass: z.string().optional().default(""),
  providerMessageId: z.string().optional().default(""),
  latencyMs: z.number().optional().default(0),
  createdAt: z.string(),
});

export type NotificationItem = z.infer<typeof notificationItemSchema>;
export type NotificationDeliveryAttempt = z.infer<typeof deliveryAttemptSchema>;

export type NotificationLedgerParams = Omit<IamListParams, "filters"> & {
  /** status / channel / eventType / userId；由 buildQueryString 原样发送。 */
  filters?: Record<string, string>;
};

/**
 * 分页读取投递台账。
 *
 * handler 只读 status/channel/eventType/userId（internal/transport/http/api/v1/
 * notifications/chi.go），因此 UI 上的时间范围等其它条件不能在服务端生效，
 * 页面必须显式说明而不是静默发送无效参数。
 */
export function listNotificationDeliveries(params: NotificationLedgerParams) {
  return iamListWithPagination<NotificationItem>(NOTIFICATIONS, params, notificationItemSchema);
}

export async function listNotificationAttempts(id: string): Promise<NotificationDeliveryAttempt[]> {
  const response = await requestDocumentJson<unknown[]>(NOTIFICATION_DELIVERY_ATTEMPTS(id));
  return z.array(deliveryAttemptSchema).parse(response ?? []);
}

/** 重放死信/失败投递；reason 必填，后端会写审计。 */
export async function retryNotificationDelivery(id: string, reason: string) {
  const response = await iamPost<unknown>(NOTIFICATION_DELIVERY_RETRY(id), { reason });
  return notificationItemSchema.parse(response);
}

// ─────────────────────────────────────────────
// 管理面遗留动作（旧 notifications 表 / 投递台账 ack）
// ─────────────────────────────────────────────

export const markNotificationRead = (id: string) =>
  iamPost<unknown>(NOTIFICATION_MARK_READ(id), {});

export const markAllNotificationsRead = (organizationId: string) =>
  iamPost<unknown>(NOTIFICATIONS_MARK_ALL_READ, { organizationId });
