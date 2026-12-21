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
// 安全约束（DES-017 §12.3）：收件人只有掩码，列表/详情都不返回变量快照。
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

const replayResultSchema = z.object({
  requested: z.number().default(0),
  enqueued: z.array(z.string()).default([]),
  failed: z.array(z.string()).default([]),
  errors: z
    .array(z.object({ deliveryId: z.string(), message: z.string().optional().default("") }))
    .default([]),
});

export type NotificationReplayResult = z.infer<typeof replayResultSchema>;

export type NotificationLedgerParams = Omit<IamListParams, "filters"> & {
  /** status / channel / eventType / userId；由 buildQueryString 原样发送。 */
  filters?: Record<string, string>;
  /** RFC3339 闭区间，服务端按 created_at 过滤。 */
  createdFrom?: string;
  createdTo?: string;
};

/**
 * 分页读取投递台账。
 *
 * 时间范围走服务端 createdFrom/createdTo（RFC3339），handler 解析失败会返回
 * 400；状态/渠道/事件/用户仍是普通过滤键。收件人永远只有掩码。
 */
export function listNotificationDeliveries(params: NotificationLedgerParams) {
  const filters = {
    ...(params.filters ?? {}),
    ...(params.createdFrom ? { createdFrom: params.createdFrom } : {}),
    ...(params.createdTo ? { createdTo: params.createdTo } : {}),
  };
  return iamListWithPagination<NotificationItem>(
    NOTIFICATIONS,
    { ...params, filters },
    notificationItemSchema,
  );
}

export async function listNotificationAttempts(id: string): Promise<NotificationDeliveryAttempt[]> {
  const response = await requestDocumentJson<unknown[]>(NOTIFICATION_DELIVERY_ATTEMPTS(id));
  return z.array(deliveryAttemptSchema).parse(response ?? []);
}

/**
 * 重放死信/失败投递；reason 必填，后端会写审计。
 *
 * 返回实际入队结果：requested/enqueued/failed/errors。调用方必须按
 * enqueued 判断"已入队"，不能把 200 当成已重新投递。
 */
export async function retryNotificationDelivery(
  id: string,
  reason: string,
): Promise<NotificationReplayResult> {
  const response = await iamPost<unknown>(NOTIFICATION_DELIVERY_RETRY(id), { reason });
  return replayResultSchema.parse(response ?? {});
}

// ─────────────────────────────────────────────
// 管理面遗留动作（旧 notifications 表 / 投递台账 ack）
// ─────────────────────────────────────────────

export const markNotificationRead = (id: string) =>
  iamPost<unknown>(NOTIFICATION_MARK_READ(id), {});

export const markAllNotificationsRead = (organizationId: string) =>
  iamPost<unknown>(NOTIFICATIONS_MARK_ALL_READ, { organizationId });
