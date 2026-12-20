import { useMemo, useState } from "react";
import { App, Button, Card, Empty, Input, Popconfirm, Space, Table, Tag, Typography } from "antd";
import { ReloadOutlined } from "@ant-design/icons";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { useSessionStore } from "@/features/session/session-store";
import {
  deleteNotificationChannelPolicy,
  listNotificationChannelPolicies,
  upsertNotificationChannelPolicy,
  type NotificationChannelPolicy,
} from "@/shared/api/iam/notification-governance";
import {
  useNotificationEventCatalog,
  type NotificationCatalogEntry,
} from "@/shared/lib/notification-catalog";
import { buildPolicyPayload, type NotificationPolicyDraft } from "@/shared/lib/notification-policy";
import { localizedError } from "@/shared/lib/server-error";
import { PermissionGuard } from "@/shared/ui/PermissionGuard";
import { QueryErrorResult } from "@/shared/ui/QueryErrorResult";
import { NotificationPolicyEditor } from "./NotificationPolicyEditor";

const POLICIES_KEY = ["notification-channel-policies"] as const;

type PolicyRow = {
  entry: NotificationCatalogEntry;
  policy: NotificationChannelPolicy | null;
};

function planTags(entry: NotificationCatalogEntry) {
  return entry.defaultChannels.map((channel) => (
    <Tag key={channel} color={channel === "inapp" ? "green" : "default"}>
      {channel}
    </Tag>
  ));
}

export default function NotificationPoliciesPage() {
  const { t } = useTranslation("common");
  const { message } = App.useApp();
  const organization = useSessionStore((state) => state.organization);
  const organizationId = organization?.id ?? "";
  const queryClient = useQueryClient();
  const catalog = useNotificationEventCatalog();

  const [eventScope, setEventScope] = useState("");
  const [editing, setEditing] = useState<{
    entry: NotificationCatalogEntry;
    policy: NotificationChannelPolicy | null;
  } | null>(null);

  const query = useQuery({
    queryKey: [...POLICIES_KEY, organizationId],
    queryFn: () => listNotificationChannelPolicies(organizationId || undefined),
    enabled: Boolean(organizationId),
  });

  const policyByEvent = useMemo(() => {
    const map = new Map<string, NotificationChannelPolicy>();
    for (const policy of query.data ?? []) map.set(policy.eventType, policy);
    return map;
  }, [query.data]);

  const rows = useMemo(() => {
    const scope = eventScope.trim().toLowerCase();
    return catalog.entries
      .filter((entry) => !scope || entry.eventType.toLowerCase().includes(scope))
      .map((entry) => ({ entry, policy: policyByEvent.get(entry.eventType) ?? null }));
  }, [catalog.entries, eventScope, policyByEvent]);

  const saveMutation = useMutation({
    mutationFn: (input: { eventType: string; draft: NotificationPolicyDraft }) =>
      upsertNotificationChannelPolicy(
        input.eventType,
        buildPolicyPayload(input.draft),
        organizationId || undefined,
      ),
    onSuccess: () => {
      message.success(t("notificationAdmin.policySaved"));
      setEditing(null);
      void queryClient.invalidateQueries({ queryKey: [...POLICIES_KEY, organizationId] });
    },
    onError: (error) => message.error(localizedError(error, t, "notificationAdmin.saveFailed")),
  });

  const deleteMutation = useMutation({
    mutationFn: (eventType: string) =>
      deleteNotificationChannelPolicy(eventType, organizationId || undefined),
    onSuccess: () => {
      message.success(t("notificationAdmin.policyReset"));
      void queryClient.invalidateQueries({ queryKey: [...POLICIES_KEY, organizationId] });
    },
    onError: (error) => message.error(localizedError(error, t, "notificationAdmin.saveFailed")),
  });

  if (!organizationId) {
    return (
      <div className="gl-content__inner">
        <Empty description={t("orgContextUnavailable")} />
      </div>
    );
  }

  return (
    <div className="gl-content__inner">
      <Card className="gl-panel gl-resource-card" variant="borderless">
        <div className="gl-stack">
          <div>
            <Typography.Title level={4} style={{ margin: 0 }}>
              {t("notificationAdmin.policiesTitle")}
            </Typography.Title>
            <Typography.Paragraph type="secondary" style={{ marginBottom: 0 }}>
              {t("notificationAdmin.policiesDescription")}
            </Typography.Paragraph>
          </div>

          <Space wrap>
            <Input.Search
              allowClear
              style={{ width: 260 }}
              placeholder={t("notificationAdmin.filterEvent")}
              value={eventScope}
              onChange={(event) => setEventScope(event.target.value)}
              aria-label={t("notificationAdmin.filterEvent")}
            />
            <Button
              icon={<ReloadOutlined />}
              onClick={() => void query.refetch()}
              loading={query.isFetching}
            >
              {t("refresh")}
            </Button>
          </Space>

          {query.isError ? (
            <QueryErrorResult
              error={query.error}
              onRetry={() => void query.refetch()}
              notFoundTitle={t("notificationAdmin.loadFailed")}
            />
          ) : (
            <Table<PolicyRow>
              rowKey={(row) => row.entry.eventType}
              loading={query.isLoading}
              dataSource={rows}
              pagination={false}
              scroll={{ x: 960 }}
              locale={{ emptyText: <Empty description={t("notificationAdmin.noPolicies")} /> }}
              columns={[
                {
                  title: t("notificationAdmin.eventType"),
                  key: "eventType",
                  width: 260,
                  render: (_, row) => (
                    <Space direction="vertical" size={2}>
                      <Typography.Text code>{row.entry.eventType}</Typography.Text>
                      <Space size={4} wrap>
                        <Tag>{t(`notificationCategory.${row.entry.category}`)}</Tag>
                        {row.entry.mandatory ? (
                          <Tag color="red">{t("notificationAdmin.mandatoryPlatform")}</Tag>
                        ) : null}
                      </Space>
                    </Space>
                  ),
                },
                {
                  title: t("notificationAdmin.platformPlan"),
                  key: "platformPlan",
                  render: (_, row) => <Space wrap>{planTags(row.entry)}</Space>,
                },
                {
                  title: t("notificationAdmin.tenantOverride"),
                  key: "override",
                  width: 200,
                  render: (_, row) =>
                    row.policy?.enabled ? (
                      <Tag color="blue">{t("notificationAdmin.configured")}</Tag>
                    ) : (
                      <Tag>{t("notificationAdmin.notOverridden")}</Tag>
                    ),
                },
                {
                  title: t("notificationAdmin.effectivePlan"),
                  key: "effective",
                  render: (_, row) =>
                    row.policy?.enabled ? (
                      <Space wrap>
                        {[...row.policy.items]
                          .sort((left, right) => left.position - right.position)
                          .map((item) => (
                            <Tag key={item.channel}>{item.channel}</Tag>
                          ))}
                        <Tag color="green">inapp</Tag>
                      </Space>
                    ) : (
                      <Space wrap>{planTags(row.entry)}</Space>
                    ),
                },
                {
                  title: t("updatedAt"),
                  dataIndex: ["policy", "updatedAt"],
                  key: "updatedAt",
                  width: 180,
                  render: (value?: string) => (value ? new Date(value).toLocaleString() : "-"),
                },
                {
                  title: t("actions"),
                  key: "actions",
                  width: 220,
                  fixed: "right",
                  render: (_, row) => (
                    <Space size={4} wrap>
                      <PermissionGuard
                        action="notification-policy:write"
                        resource="notification-policies"
                        fallback={null}
                      >
                        <Button
                          type="link"
                          size="small"
                          onClick={() => setEditing({ entry: row.entry, policy: row.policy })}
                        >
                          {t("edit")}
                        </Button>
                        {row.policy ? (
                          <Popconfirm
                            title={t("notificationAdmin.resetConfirm")}
                            onConfirm={() => deleteMutation.mutate(row.entry.eventType)}
                          >
                            <Button type="link" size="small" danger>
                              {t("notificationAdmin.resetPolicy")}
                            </Button>
                          </Popconfirm>
                        ) : null}
                      </PermissionGuard>
                    </Space>
                  ),
                },
              ]}
            />
          )}
        </div>
      </Card>

      <NotificationPolicyEditor
        key={
          editing ? `${editing.entry.eventType}:${editing.policy?.updatedAt ?? "new"}` : "closed"
        }
        open={editing !== null}
        entry={editing?.entry ?? null}
        policy={editing?.policy ?? null}
        submitting={saveMutation.isPending}
        onClose={() => setEditing(null)}
        onSubmit={(draft) => {
          if (!editing) return Promise.resolve();
          return saveMutation
            .mutateAsync({ eventType: editing.entry.eventType, draft })
            .then(() => undefined)
            .catch(() => undefined);
        }}
      />
    </div>
  );
}
