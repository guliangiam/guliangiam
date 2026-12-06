export type NotificationChannel = "wecom_app" | "wechat_official" | "email" | "sms";

export type NotificationConfigFormValues = {
  nativeConfig?: Record<string, unknown>;
  corpId?: string;
  agentId?: string;
  appId?: string;
  templateId?: string;
  smtpHost?: string;
  smtpPort?: string;
  fromAddress?: string;
  smtpUsername?: string;
  accessKeyId?: string;
  signName?: string;
  templateCode?: string;
};

/**
 * Merge dedicated channel controls into the native config map.
 *
 * The map is replaced as a whole by PATCH. Keys without a dedicated control
 * (notably Push-MFA clientId/clientSecret/metadata) must be carried through;
 * masked secrets are restored server-side. Unknown channels therefore send the
 * loaded map unchanged rather than wiping it.
 */
export function buildNotificationChannelConfig(
  providerType: string,
  values: NotificationConfigFormValues,
): Record<string, unknown> {
  const config: Record<string, unknown> = { ...(values.nativeConfig ?? {}) };
  switch (providerType) {
    case "wecom_app":
      return { ...config, corp_id: values.corpId ?? "", agent_id: values.agentId ?? "" };
    case "wechat_official":
      return { ...config, app_id: values.appId ?? "", template_id: values.templateId ?? "" };
    case "email":
      return {
        ...config,
        host: values.smtpHost ?? "",
        port: values.smtpPort ?? "",
        from: values.fromAddress ?? "",
        username: values.smtpUsername ?? "",
      };
    case "sms":
      return {
        ...config,
        access_key_id: values.accessKeyId ?? "",
        sign_name: values.signName ?? "",
        template_code: values.templateCode ?? "",
      };
    default:
      return config;
  }
}
