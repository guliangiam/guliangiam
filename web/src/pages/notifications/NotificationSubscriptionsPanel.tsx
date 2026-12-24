import { useMemo, useState } from "react";
import {
  Alert,
  App,
  Button,
  Empty,
  Space,
  Spin,
  Switch,
  Table,
  Tag,
  Tooltip,
  Typography,
} from "antd";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { Link } from "react-router-dom";
import { getOwnProfile } from "@/shared/api/iam/auth-selfprofile";
import {
  listMyNotificationChannelBindings,
  type UserNotificationChannelBinding,
} from "@/shared/api/iam/user-notification";
import {
  listMyNotificationSubscriptions,
  updateMyNotificationSubscriptions,
  type NotificationEventPreference,
} from "@/shared/api/iam/notification-governance";
import { useNotificationEventCatalog } from "@/shared/lib/notification-catalog";
import { localizedError } from "@/shared/lib/server-error";
import { CapabilityStatusTag } from "@/shared/ui/CapabilityStatusTag";
import { QueryErrorResult } from "@/shared/ui/QueryErrorResult";

const SUBSCRIPTIONS_KEY = ["my-notification-subscriptions"] as const;

type BindingState = "verified" | "unverified" | "missing";

function bindingState(
  channel: string,
  profile:
    | {
        email?: string;
        phone?: string;
        emailVerified?: boolean;
        phoneVerified?: boolean;
      }
    | undefined,
  bindings: UserNotificationChannelBinding[],
): BindingState {
  if (channel === "email") {
    if (!profile?.email) return "missing";
    return profile.emailVerified ? "verified" : "unverified";
  }
  if (channel === "sms") {
    if (!profile?.phone) return "missing";
    return profile.phoneVerified ? "verified" : "unverified";
  }
  if (channel === "inapp") return "verified";
  return bindings.some((binding) => binding.channel === channel && binding.verified)
    ? "verified"
    : "missing";
}

function stateColor(state: BindingState) {
  return state === "verified" ? "success" : state === "unverified" ? "warning" : "default";
}

export function NotificationSubscriptionsPanel() {
  const { t } = useTranslation("common");
  const { message } = App.useApp();
  const queryClient = useQueryClient();
  const catalog = useNotificationEventCatalog({ scope: "me" });
  const [draft, setDraft] = useState<Record<string, boolean>>({});

  const subscriptions = useQuery({
    queryKey: SUBSCRIPTIONS_KEY,
    queryFn: listMyNotificationSubscriptions,
  });
  const profile = useQuery({ queryKey: ["user", "own-profile"], queryFn: getOwnProfile });
  const bindings = useQuery({
    queryKey: ["my-notifications", "bindings"],
    queryFn: listMyNotificationChannelBindings,
  });

  const rows = useMemo(() => {
    const grouped = new Map<string, Record<string, boolean>>();
    for (const item of subscriptions.data ?? []) {
      const row = grouped.get(item.eventType) ?? {};
      row[item.channel] = item.enabled;
      grouped.set(item.eventType, row);
    }
    return [...grouped.entries()].map(([eventType, channels]) => ({ eventType, channels }));
  }, [subscriptions.data]);

  const channels = useMemo(() => {
    const seen = new Set<string>();
    const order: string[] = [];
    for (const item of subscriptions.data ?? []) {
      if (!seen.has(item.channel)) {
        seen.add(item.channel);
        order.push(item.channel);
      }
    }
    return order;
  }, [subscriptions.data]);

  const stateOf = (channel: string) => bindingState(channel, profile.data, bindings.data ?? []);

  const isEnabled = (eventType: string, channel: string) => {
    const key = `${eventType}:${channel}`;
    if (key in draft) return draft[key];
    return rows.find((row) => row.eventType === eventType)?.channels[channel] ?? true;
  };

  const saveMutation = useMutation({
    mutationFn: () => {
      const items: NotificationEventPreference[] = [];
      for (const row of rows) {
        // 必达事件由平台跳过用户退订，写入 false 只会制造“已关闭”的错觉，
        // 因此只提交非必达事件的实际开关。
        if (catalog.isMandatory(row.eventType)) continue;
        for (const channel of channels) {
          if (channel === "inapp") continue;
          items.push({
            eventType: row.eventType,
            channel,
            enabled: isEnabled(row.eventType, channel),
          });
        }
      }
      return updateMyNotificationSubscriptions(items);
    },
    onSuccess: () => {
      setDraft({});
      message.success(t("notificationAdmin.subscriptionsSaved"));
      void queryClient.invalidateQueries({ queryKey: SUBSCRIPTIONS_KEY });
    },
    onError: (error) =>
      message.error(localizedError(error, t, "notificationAdmin.saveSubscriptionsFailed")),
  });

  if (subscriptions.isError) {
    return (
      <QueryErrorResult error={subscriptions.error} onRetry={() => void subscriptions.refetch()} />
    );
  }

  const emailState = stateOf("email");
  const phoneState = stateOf("sms");

  return (
    <div className="gl-stack">
      <Typography.Paragraph type="secondary" style={{ marginBottom: 0 }}>
        {t("notificationAdmin.subscriptionsHint")}
      </Typography.Paragraph>

      <Space direction="vertical" style={{ width: "100%" }}>
        {profile.data ? (
          <>
            {emailState !== "verified" ? (
              <Alert
                type="warning"
                showIcon
                message={t("notificationAdmin.emailBindingWarning")}
                description={
                  <Link to="/account#account-section-profile">
                    {t("notificationAdmin.manageBindings")}
                  </Link>
                }
              />
            ) : null}
            {phoneState !== "verified" ? (
              <Alert
                type="warning"
                showIcon
                message={t("notificationAdmin.phoneBindingWarning")}
                description={
                  <Link to="/account#account-section-profile">
                    {t("notificationAdmin.manageBindings")}
                  </Link>
                }
              />
            ) : null}
            <Space wrap>
              <Tag color={stateColor(emailState)}>
                {t("notificationAdmin.emailBinding")}:{" "}
                {t(`notificationAdmin.bindingState.${emailState}`)}
              </Tag>
              <Tag color={stateColor(phoneState)}>
                {t("notificationAdmin.phoneBinding")}:{" "}
                {t(`notificationAdmin.bindingState.${phoneState}`)}
              </Tag>
            </Space>
          </>
        ) : null}
      </Space>

      <Spin spinning={subscriptions.isLoading || profile.isLoading || bindings.isLoading}>
        {rows.length === 0 ? (
          <Empty description={t("notificationAdmin.noSubscriptions")} />
        ) : (
          <Table
            rowKey="eventType"
            size="small"
            pagination={false}
            dataSource={rows}
            scroll={{ x: 720 }}
            columns={[
              {
                title: t("notificationAdmin.eventType"),
                dataIndex: "eventType",
                key: "eventType",
                width: 320,
                render: (value: string) => (
                  <Space direction="vertical" size={2}>
                    <Typography.Text code>{value}</Typography.Text>
                    {catalog.isMandatory(value) ? (
                      <Typography.Text type="secondary">
                        {t("notificationAdmin.mandatoryReadonlyHint")}
                      </Typography.Text>
                    ) : null}
                  </Space>
                ),
              },
              {
                title: t("notificationAdmin.mandatory"),
                key: "mandatory",
                width: 120,
                render: (_, row) =>
                  catalog.isMandatory(row.eventType) ? (
                    <Tag color="red">{t("notificationAdmin.mandatoryReadonly")}</Tag>
                  ) : (
                    <Tag>{t("notificationAdmin.optional")}</Tag>
                  ),
              },
              ...channels.map((channel) => {
                const state = stateOf(channel);
                return {
                  title: (
                    <Tooltip
                      title={
                        channel === "inapp"
                          ? t("notificationAdmin.inappLockedHint")
                          : state === "verified"
                            ? undefined
                            : t("notificationAdmin.channelUnavailable")
                      }
                    >
                      <Space size={4}>
                        <span>{t(`notificationChannel.${channel}`, channel)}</span>
                        {channel !== "inapp" ? (
                          <Tag color={stateColor(state)} style={{ marginInlineEnd: 0 }}>
                            {t(`notificationAdmin.bindingState.${state}`)}
                          </Tag>
                        ) : null}
                      </Space>
                    </Tooltip>
                  ),
                  key: channel,
                  width: 150,
                  render: (_: unknown, row: { eventType: string }) => {
                    const mandatory = catalog.isMandatory(row.eventType);
                    // 必达类别与站内信是平台强制项，用标签说明而不是留一个
                    // 永远点不动的开关。
                    if (mandatory || channel === "inapp") {
                      return <Tag>{t("notificationAdmin.mandatoryReadonly")}</Tag>;
                    }
                    if (state === "verified") {
                      return (
                        <Switch
                          size="small"
                          checked={isEnabled(row.eventType, channel)}
                          aria-label={`${row.eventType} ${channel}`}
                          onChange={(enabled) =>
                            setDraft((prev) => ({
                              ...prev,
                              [`${row.eventType}:${channel}`]: enabled,
                            }))
                          }
                        />
                      );
                    }
                    // IM 厂商绑定验证在二期，一期不提供不可操作的禁用开关；
                    // GAP-N-07/J-32：统一“规划中（仅结构）”状态词与徽标。
                    if (channel !== "email" && channel !== "sms") {
                      return <CapabilityStatusTag status="planning" />;
                    }
                    // 邮箱/手机来自个人资料且未验证：给出可操作的验证入口。
                    return (
                      <Link to="/account#account-section-profile">
                        {t("notificationAdmin.verifyNow")}
                      </Link>
                    );
                  },
                };
              }),
            ]}
          />
        )}
      </Spin>

      <Button
        type="primary"
        loading={saveMutation.isPending}
        disabled={rows.length === 0}
        onClick={() => saveMutation.mutate()}
      >
        {t("notificationAdmin.saveSubscriptions")}
      </Button>
    </div>
  );
}
