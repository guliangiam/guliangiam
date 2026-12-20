import { z } from "zod";
import { iamCreate, iamGet, iamPatch, iamPost, iamUpdate } from "./client";
import { requestDocumentJson } from "@/shared/api/http";
import { withOrgQuery } from "./client";
import {
  MY_NOTIFICATION_SUBSCRIPTIONS,
  NOTIFICATION_CHANNEL_POLICIES,
  NOTIFICATION_CHANNEL_POLICY,
  NOTIFICATION_TEMPLATE_ACTION,
  NOTIFICATION_TEMPLATE_BY_ID,
  NOTIFICATION_TEMPLATE_PREVIEW,
  NOTIFICATION_TEMPLATES,
} from "@/shared/api/paths";

// ─────────────────────────────────────────────
// 通知治理面（模板中心 / 渠道策略 / 事件订阅）
//
// 契约来源：
//   internal/app/notifications/governance.go（DTO）
//   internal/transport/http/api/v1/notifications/{request,response}.go（请求体）
//   internal/transport/http/api/v1/notifications/chi.go（路径与查询参数）
//
// 已知契约缺口（前端只能按实际响应适配，不能改后端）：
//   1. PATCH /notification-templates/{id} 与 {id}/submit|publish|retire 的 {id}
//      携带的是 **版本 ID**，而 GET /notification-templates/{id} 是模板 ID。
//   2. PreviewResult / DirectSendResult 没有 json tag，响应是 PascalCase。
//   3. OpenAPI 未声明这些端点的请求体与具体响应模型（只有通用信封）。
// ─────────────────────────────────────────────

const templateVariableSchema = z.object({
  name: z.string(),
  type: z.string().optional().default("string"),
  required: z.boolean().optional().default(false),
  example: z.string().optional().default(""),
});

const templateVersionSchema = z.object({
  id: z.string(),
  templateId: z.string(),
  version: z.number(),
  status: z.string(),
  subjectTemplate: z.string().optional().default(""),
  bodyTemplate: z.string().optional().default(""),
  format: z.string().optional().default("text"),
  variables: z.array(templateVariableSchema).optional().default([]),
  smsTemplateCode: z.string().optional().default(""),
  linkPattern: z.string().optional().default(""),
  checksum: z.string().optional().default(""),
  reviewedBy: z.string().optional().default(""),
  publishedAt: z.string().nullable().optional(),
  retiredAt: z.string().nullable().optional(),
  createdAt: z.string().optional().default(""),
  updatedAt: z.string().optional().default(""),
});

const templateSchema = z.object({
  id: z.string(),
  organizationId: z.string().optional().default(""),
  eventType: z.string(),
  channel: z.string(),
  locale: z.string(),
  version: templateVersionSchema.nullable().optional(),
  versions: z.array(templateVersionSchema).optional(),
  createdAt: z.string().optional().default(""),
  updatedAt: z.string().optional().default(""),
  revision: z.number().optional().default(0),
});

const templateListSchema = z.object({
  items: z.array(templateSchema),
  total: z.number().optional().default(0),
  page: z.number().optional().default(1),
  pageSize: z.number().optional().default(20),
});

const channelPolicyItemSchema = z.object({
  channel: z.string(),
  position: z.number().optional().default(0),
  priority: z.number().optional().default(0),
  weight: z.number().optional().default(0),
  providerGroup: z.string().optional().default(""),
});

const channelPolicySchema = z.object({
  organizationId: z.string(),
  eventType: z.string(),
  enabled: z.boolean(),
  mandatoryEscalate: z.boolean().optional().default(false),
  fallbackEligible: z.boolean().nullable().optional(),
  items: z.array(channelPolicyItemSchema).optional().default([]),
  updatedAt: z.string().optional().default(""),
  revision: z.number().optional().default(0),
});

const eventPreferenceSchema = z.object({
  eventType: z.string(),
  channel: z.string(),
  enabled: z.boolean(),
});

/**
 * PreviewResult 的字段没有 json tag，Go 默认输出 PascalCase；这里同时接受
 * camelCase，避免后端将来补 tag 时前端立刻失效。
 */
const previewChannelSchema = z
  .object({
    channel: z.string().optional(),
    Channel: z.string().optional(),
    subject: z.string().optional(),
    Subject: z.string().optional(),
    content: z.string().optional(),
    Content: z.string().optional(),
    renderSource: z.string().optional(),
    RenderSource: z.string().optional(),
    locale: z.string().optional(),
    Locale: z.string().optional(),
    truncated: z.boolean().optional(),
    Truncated: z.boolean().optional(),
  })
  .transform((value) => ({
    channel: value.channel ?? value.Channel ?? "",
    subject: value.subject ?? value.Subject ?? "",
    content: value.content ?? value.Content ?? "",
    renderSource: value.renderSource ?? value.RenderSource ?? "",
    locale: value.locale ?? value.Locale ?? "",
    truncated: value.truncated ?? value.Truncated ?? false,
  }));

const suppressedChannelSchema = z
  .object({
    channel: z.string().optional(),
    Channel: z.string().optional(),
    reason: z.string().optional(),
    Reason: z.string().optional(),
    detail: z.string().optional(),
    Detail: z.string().optional(),
  })
  .transform((value) => ({
    channel: value.channel ?? value.Channel ?? "",
    reason: value.reason ?? value.Reason ?? "",
    detail: value.detail ?? value.Detail ?? "",
  }));

const previewResultSchema = z
  .object({
    eventKey: z.string().optional(),
    EventKey: z.string().optional(),
    channels: z.array(previewChannelSchema).optional(),
    Channels: z.array(previewChannelSchema).optional(),
    mandatory: z.boolean().optional(),
    Mandatory: z.boolean().optional(),
    suppressed: z.array(suppressedChannelSchema).optional(),
    Suppressed: z.array(suppressedChannelSchema).optional(),
  })
  .transform((value) => ({
    eventKey: value.eventKey ?? value.EventKey ?? "",
    channels: value.channels ?? value.Channels ?? [],
    mandatory: value.mandatory ?? value.Mandatory ?? false,
    suppressed: value.suppressed ?? value.Suppressed ?? [],
  }));

export type NotificationTemplateVariable = z.infer<typeof templateVariableSchema>;
export type NotificationTemplateVersion = z.infer<typeof templateVersionSchema>;
export type NotificationTemplate = z.infer<typeof templateSchema>;
export type NotificationChannelPolicyItem = z.infer<typeof channelPolicyItemSchema>;
export type NotificationChannelPolicy = z.infer<typeof channelPolicySchema>;
export type NotificationEventPreference = z.infer<typeof eventPreferenceSchema>;
export type NotificationPreviewResult = z.infer<typeof previewResultSchema>;
export type NotificationPreviewChannel = NotificationPreviewResult["channels"][number];

export type TemplateContentPayload = {
  subjectTemplate: string;
  bodyTemplate: string;
  format: string;
  variables: NotificationTemplateVariable[];
  smsTemplateCode: string;
  linkPattern: string;
};

export type TemplateListParams = {
  page?: number;
  pageSize?: number;
  eventType?: string;
  channel?: string;
  locale?: string;
  status?: string;
  organizationId?: string;
  /** ResourceListCard 的筛选状态原样透传；只取后端声明支持的键。 */
  filters?: Record<string, string>;
};

function templateListQuery(params: TemplateListParams): string {
  const query = new URLSearchParams();
  query.set("page", String(params.page ?? 1));
  query.set("pageSize", String(params.pageSize ?? 20));
  const merged = {
    eventType: params.eventType ?? params.filters?.eventType,
    channel: params.channel ?? params.filters?.channel,
    locale: params.locale ?? params.filters?.locale,
    status: params.status ?? params.filters?.status,
    organizationId: params.organizationId,
  };
  for (const key of ["eventType", "channel", "locale", "status", "organizationId"] as const) {
    const value = merged[key];
    if (value) query.set(key, value);
  }
  return query.toString();
}

export async function listNotificationTemplates(params: TemplateListParams = {}) {
  const response = await requestDocumentJson(
    `${NOTIFICATION_TEMPLATES}?${templateListQuery(params)}`,
  );
  const parsed = templateListSchema.parse(response ?? { items: [] });
  return {
    items: parsed.items,
    total: parsed.total,
    page: parsed.page,
    pageSize: parsed.pageSize,
  };
}

export function getNotificationTemplate(id: string, organizationId?: string) {
  return iamGet(withOrgQuery(NOTIFICATION_TEMPLATE_BY_ID(id), organizationId), templateSchema);
}

export function createNotificationTemplate(payload: {
  organizationId: string;
  eventType: string;
  channel: string;
  locale: string;
  content: TemplateContentPayload;
}) {
  return iamCreate(NOTIFICATION_TEMPLATES, payload).then((response) =>
    templateSchema.parse(response),
  );
}

/** versionId 是版本 ID，不是模板 ID（后端路由参数口径，见文件头缺口 1）。 */
export function updateNotificationTemplateDraft(
  versionId: string,
  content: TemplateContentPayload,
  organizationId?: string,
) {
  return iamPatch(withOrgQuery(NOTIFICATION_TEMPLATE_BY_ID(versionId), organizationId), {
    content,
  });
}

export function transitionNotificationTemplate(
  versionId: string,
  action: "submit" | "publish" | "retire",
  options: { reviewedBy?: string; organizationId?: string } = {},
) {
  const path = withOrgQuery(
    NOTIFICATION_TEMPLATE_ACTION(versionId, action),
    options.organizationId,
  );
  return iamPost<unknown>(
    path,
    action === "publish" ? { reviewedBy: options.reviewedBy ?? "" } : {},
  );
}

export function previewNotificationTemplate(payload: {
  organizationId: string;
  eventKey: string;
  userId?: string;
  locale?: string;
  variables?: Record<string, unknown>;
  title?: string;
  content?: string;
  link?: string;
}) {
  return iamPost<unknown>(NOTIFICATION_TEMPLATE_PREVIEW, payload).then((response) =>
    previewResultSchema.parse(response),
  );
}

export function listNotificationChannelPolicies(organizationId?: string) {
  return iamGet<unknown>(withOrgQuery(NOTIFICATION_CHANNEL_POLICIES, organizationId)).then(
    (response) => z.array(channelPolicySchema).parse(response ?? []),
  );
}

export function upsertNotificationChannelPolicy(
  eventKey: string,
  payload: {
    enabled: boolean;
    mandatoryEscalate: boolean;
    fallbackEligible: boolean | null;
    items: NotificationChannelPolicyItem[];
  },
  organizationId?: string,
) {
  const path = withOrgQuery(NOTIFICATION_CHANNEL_POLICY(eventKey), organizationId);
  return iamUpdate(path, payload).then((response) => channelPolicySchema.parse(response));
}

export function deleteNotificationChannelPolicy(eventKey: string, organizationId?: string) {
  const path = withOrgQuery(NOTIFICATION_CHANNEL_POLICY(eventKey), organizationId);
  return requestDocumentJson(path, { method: "DELETE" });
}

// ─────────────────────────────────────────────
// 个人事件级订阅（会话主体，无需管理权限）
// ─────────────────────────────────────────────

export function listMyNotificationSubscriptions() {
  return iamGet<unknown>(MY_NOTIFICATION_SUBSCRIPTIONS).then((response) =>
    z.array(eventPreferenceSchema).parse(response ?? []),
  );
}

export function updateMyNotificationSubscriptions(preferences: NotificationEventPreference[]) {
  return iamUpdate(MY_NOTIFICATION_SUBSCRIPTIONS, { items: preferences });
}
