import type { TFunction } from "i18next";
import type { NotificationTemplateVariable } from "@/shared/api/iam/notification-governance";
import type { NotificationChannel } from "@/shared/lib/notification-catalog";

/** 平台支持的 14 个 locale（与 internal/platform/i18n 和语言包目录一致）。 */
export const NOTIFICATION_LOCALES = [
  "zh-CN",
  "zh-TW",
  "en",
  "ja",
  "ko",
  "de",
  "fr",
  "es",
  "pt",
  "vi",
  "pl",
  "tr",
  "uk",
  "ru",
] as const;

export const TEMPLATE_FORMATS = ["text", "markdown", "html"] as const;
export const TEMPLATE_VARIABLE_TYPES = ["string", "number", "url", "datetime"] as const;

export function notificationChannelLabel(t: TFunction, channel: string): string {
  return t(`notificationAdmin.channels.${channel}`, { defaultValue: channel });
}

export function templateStatusLabel(t: TFunction, status: string): string {
  return t(`notificationAdmin.templateStatus.${status}`, { defaultValue: status });
}

export function deliveryStatusLabel(t: TFunction, status: string): string {
  return t(`notificationAdmin.deliveryStatus.${status}`, { defaultValue: status });
}

export function deliveryStatusColor(status: string): string {
  switch (status) {
    case "sent":
      return "success";
    case "processing":
      return "processing";
    case "pending":
    case "retry_wait":
      return "warning";
    case "failed":
    case "dead":
      return "error";
    case "suppressed":
      return "default";
    default:
      return "default";
  }
}

const VARIABLE_PATTERN = /\{\{\s*([a-zA-Z][a-zA-Z0-9_]*)\s*\}\}/g;

/** 提取模板正文里的变量名（去重、保持出现顺序）。 */
export function extractTemplateVariables(text: string): string[] {
  const seen = new Set<string>();
  const names: string[] = [];
  for (const match of text.matchAll(VARIABLE_PATTERN)) {
    const name = match[1];
    if (!seen.has(name)) {
      seen.add(name);
      names.push(name);
    }
  }
  return names;
}

/** 把已知变量 schema 合并进正文里出现但尚未登记的名字。 */
export function syncTemplateVariables(
  subject: string,
  body: string,
  variables: NotificationTemplateVariable[],
): NotificationTemplateVariable[] {
  const existing = new Set(variables.map((variable) => variable.name));
  const missing = extractTemplateVariables(`${subject} ${body}`).filter(
    (name) => !existing.has(name),
  );
  return [
    ...variables,
    ...missing.map((name) => ({ name, type: "string", required: true, example: "" })),
  ];
}

/** 用示例值替换 {{variable}}；未知变量保留原占位，避免预览掩盖缺失。 */
export function renderTemplatePreview(
  text: string,
  variables: NotificationTemplateVariable[],
): string {
  const examples = new Map(
    variables.filter((variable) => variable.name).map((variable) => [variable.name, variable]),
  );
  return text.replace(VARIABLE_PATTERN, (placeholder, name: string) => {
    const variable = examples.get(name);
    if (!variable || !variable.example) return placeholder;
    return variable.example;
  });
}

/** 与后端 validateTemplateContent 对齐的最小前端校验。 */
export function templateContentIssue(
  channel: string,
  content: { subjectTemplate: string; bodyTemplate: string; linkPattern: string },
): "body" | "subject" | "link" | null {
  if (!content.bodyTemplate.trim()) return "body";
  if (channel !== "sms" && channel !== "inapp" && !content.subjectTemplate.trim()) return "subject";
  const link = content.linkPattern.trim();
  if (link && (!link.startsWith("/") || link.startsWith("//"))) return "link";
  return null;
}

export function isKnownUsageChannel(channel: string): channel is NotificationChannel {
  return [
    "inapp",
    "email",
    "sms",
    "wechat_official",
    "wecom_app",
    "dingtalk",
    "lark",
    "qq",
  ].includes(channel);
}
