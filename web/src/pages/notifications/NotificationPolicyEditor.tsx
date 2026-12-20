import { useMemo, useState } from "react";
import {
  Alert,
  Button,
  Divider,
  Drawer,
  Select,
  Space,
  Switch,
  Tag,
  Tooltip,
  Typography,
} from "antd";
import {
  ArrowDownOutlined,
  ArrowUpOutlined,
  DeleteOutlined,
  LockOutlined,
} from "@ant-design/icons";
import { useTranslation } from "react-i18next";
import type {
  NotificationCatalogEntry,
  NotificationChannel,
} from "@/shared/lib/notification-catalog";
import { platformExternalChannels } from "@/shared/lib/notification-catalog";
import {
  buildPolicyPayload,
  channelsFromPolicyItems,
  effectiveChannelPlan,
  emptyPolicyDraft,
  platformDraft,
  validatePolicyDraft,
  type NotificationPolicyDraft,
  type PolicyValidationIssue,
} from "@/shared/lib/notification-policy";
import type { NotificationChannelPolicy } from "@/shared/api/iam/notification-governance";

type NotificationPolicyEditorProps = {
  open: boolean;
  entry: NotificationCatalogEntry | null;
  policy: NotificationChannelPolicy | null;
  submitting: boolean;
  onClose: () => void;
  onSubmit: (draft: NotificationPolicyDraft) => void | Promise<void>;
};

function initialDraft(
  entry: NotificationCatalogEntry | null,
  policy: NotificationChannelPolicy | null,
): NotificationPolicyDraft {
  if (!entry) return emptyPolicyDraft();
  if (!policy) return platformDraft(entry);
  return {
    enabled: policy.enabled,
    mandatoryEscalate: policy.mandatoryEscalate,
    fallbackEligible: policy.fallbackEligible ?? null,
    channels: channelsFromPolicyItems(policy.items),
  };
}

function issueMessageKey(issue: PolicyValidationIssue) {
  switch (issue.code) {
    case "channels_required":
      return "notificationAdmin.channelRequired";
    case "channel_not_in_platform_plan":
      return "notificationAdmin.channelNotAllowed";
    case "channel_duplicated":
      return "notificationAdmin.channelDuplicated";
    default:
      return "notificationAdmin.saveFailed";
  }
}

export function NotificationPolicyEditor({
  open,
  entry,
  policy,
  submitting,
  onClose,
  onSubmit,
}: NotificationPolicyEditorProps) {
  const { t } = useTranslation("common");
  const [draft, setDraft] = useState<NotificationPolicyDraft>(() => initialDraft(entry, policy));

  const allowed = useMemo(() => (entry ? platformExternalChannels(entry.eventType) : []), [entry]);
  const issues = useMemo(() => (entry ? validatePolicyDraft(entry, draft) : []), [entry, draft]);
  const remaining = allowed.filter((channel) => !draft.channels.includes(channel));
  const plan = entry ? effectiveChannelPlan(entry, draft) : [];
  const platformMandatory = entry?.mandatory ?? false;
  const fallbackLocked = platformMandatory || (entry?.fallbackEligible ?? false);

  const move = (index: number, delta: number) => {
    const next = [...draft.channels];
    const target = index + delta;
    if (target < 0 || target >= next.length) return;
    [next[index], next[target]] = [next[target], next[index]];
    setDraft({ ...draft, channels: next });
  };

  return (
    <Drawer
      open={open}
      size="large"
      destroyOnHidden
      title={entry ? t("notificationAdmin.editPolicyFor", { event: entry.eventType }) : ""}
      onClose={onClose}
      extra={
        <Space>
          <Button onClick={onClose} disabled={submitting}>
            {t("cancel")}
          </Button>
          <Button
            type="primary"
            loading={submitting}
            disabled={!entry || issues.length > 0}
            onClick={() => {
              if (entry) void onSubmit(draft);
            }}
          >
            {t("notificationAdmin.savePolicy")}
          </Button>
        </Space>
      }
    >
      {entry && (
        <div className="gl-stack">
          <Space wrap>
            <Tag>{t(`notificationCategory.${entry.category}`)}</Tag>
            {platformMandatory ? (
              <Tag color="red">{t("notificationAdmin.mandatoryPlatform")}</Tag>
            ) : null}
            <Typography.Text type="secondary">{entry.eventType}</Typography.Text>
          </Space>

          <Alert type="info" showIcon message={t("notificationAdmin.narrowOnlyHint")} />

          <div>
            <Space align="center" size={8}>
              <Switch
                checked={draft.enabled}
                onChange={(enabled) => setDraft({ ...draft, enabled })}
                aria-label={t("notificationAdmin.enabledOverride")}
              />
              <Typography.Text strong>{t("notificationAdmin.enabledOverride")}</Typography.Text>
            </Space>
            <div>
              <Typography.Text type="secondary">
                {t("notificationAdmin.enabledOverrideHint")}
              </Typography.Text>
            </div>
          </div>

          <div>
            <Space align="center" size={8}>
              <Switch
                checked={platformMandatory || draft.mandatoryEscalate}
                disabled={platformMandatory || !draft.enabled}
                onChange={(mandatoryEscalate) => setDraft({ ...draft, mandatoryEscalate })}
                aria-label={t("notificationAdmin.mandatoryEscalate")}
              />
              <Typography.Text strong>{t("notificationAdmin.mandatoryEscalate")}</Typography.Text>
              {platformMandatory ? <Tag color="red">{t("notificationAdmin.locked")}</Tag> : null}
            </Space>
            <div>
              <Typography.Text type="secondary">
                {platformMandatory
                  ? t("notificationAdmin.mandatoryPlatformHint")
                  : t("notificationAdmin.mandatoryEscalateHint")}
              </Typography.Text>
            </div>
          </div>

          <div>
            <Space align="center" size={8}>
              <Switch
                checked={
                  fallbackLocked
                    ? (entry.fallbackEligible ?? false)
                    : (draft.fallbackEligible ?? false)
                }
                disabled={fallbackLocked || !draft.enabled}
                onChange={(checked) =>
                  setDraft({ ...draft, fallbackEligible: checked ? true : null })
                }
                aria-label={t("notificationAdmin.fallbackEligible")}
              />
              <Typography.Text strong>{t("notificationAdmin.fallbackEligible")}</Typography.Text>
              {fallbackLocked ? <Tag>{t("notificationAdmin.locked")}</Tag> : null}
            </Space>
            <div>
              <Typography.Text type="secondary">
                {fallbackLocked
                  ? t("notificationAdmin.fallbackLockedHint")
                  : t("notificationAdmin.fallbackEligibleHint")}
              </Typography.Text>
            </div>
          </div>

          <Divider style={{ margin: 0 }} />

          <div>
            <Typography.Title level={5} style={{ marginTop: 0 }}>
              {t("notificationAdmin.orderedChannels")}
            </Typography.Title>
            <Space direction="vertical" style={{ width: "100%" }} size={8}>
              {draft.channels.map((channel, index) => (
                <Space key={channel} wrap style={{ width: "100%" }}>
                  <Tag color="blue">{channel}</Tag>
                  <Tooltip title={t("notificationAdmin.moveUp")}>
                    <Button
                      size="small"
                      icon={<ArrowUpOutlined />}
                      aria-label={`${t("notificationAdmin.moveUp")} ${channel}`}
                      disabled={!draft.enabled || index === 0}
                      onClick={() => move(index, -1)}
                    />
                  </Tooltip>
                  <Tooltip title={t("notificationAdmin.moveDown")}>
                    <Button
                      size="small"
                      icon={<ArrowDownOutlined />}
                      aria-label={`${t("notificationAdmin.moveDown")} ${channel}`}
                      disabled={!draft.enabled || index === draft.channels.length - 1}
                      onClick={() => move(index, 1)}
                    />
                  </Tooltip>
                  <Button
                    size="small"
                    danger
                    icon={<DeleteOutlined />}
                    aria-label={`${t("notificationAdmin.removeChannel")} ${channel}`}
                    disabled={!draft.enabled}
                    onClick={() =>
                      setDraft({
                        ...draft,
                        channels: draft.channels.filter((item) => item !== channel),
                      })
                    }
                  />
                </Space>
              ))}
              <Space wrap>
                <Tag icon={<LockOutlined />} color="green">
                  inapp
                </Tag>
                <Typography.Text type="secondary">
                  {t("notificationAdmin.inappLockedHint")}
                </Typography.Text>
              </Space>
              <Select
                style={{ minWidth: 240 }}
                placeholder={t("notificationAdmin.addChannel")}
                value={null}
                disabled={!draft.enabled || remaining.length === 0}
                aria-label={t("notificationAdmin.addChannel")}
                options={remaining.map((channel) => ({ value: channel, label: channel }))}
                onChange={(channel: NotificationChannel) =>
                  setDraft({ ...draft, channels: [...draft.channels, channel] })
                }
              />
            </Space>
          </div>

          <div>
            <Typography.Text strong>{t("notificationAdmin.effectivePlan")}</Typography.Text>
            <div style={{ marginTop: 6 }}>
              <Space wrap>
                {plan.map((channel) => (
                  <Tag key={channel} color={channel === "inapp" ? "green" : "default"}>
                    {channel}
                  </Tag>
                ))}
              </Space>
            </div>
          </div>

          {issues.length > 0 && (
            <Alert
              type="warning"
              showIcon
              message={t("notificationAdmin.policyInvalid")}
              description={issues.map((issue) => t(issueMessageKey(issue))).join(" ")}
            />
          )}
        </div>
      )}
    </Drawer>
  );
}

export { buildPolicyPayload };
