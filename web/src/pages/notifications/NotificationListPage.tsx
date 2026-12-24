import { useRef, useState } from "react";
import {
  App,
  Button,
  DatePicker,
  Drawer,
  Form,
  Input,
  Modal,
  Select,
  Space,
  Switch,
  Table,
  Tag,
  Tooltip,
  Typography,
} from "antd";
import { ReloadOutlined, SendOutlined } from "@ant-design/icons";
import { useMutation, useQuery, useQueryClient, type UseQueryResult } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { useSessionStore } from "@/features/session/session-store";
import {
  listNotificationAttempts,
  listNotificationDeliveries,
  retryNotificationDelivery,
  type NotificationDeliveryAttempt,
  type NotificationItem,
} from "@/shared/api/iam/notification";
import {
  broadcastNotification,
  type BroadcastNotificationPayload,
} from "@/shared/api/iam/user-notification";
import { getUserOptions } from "@/shared/api/iam/user";
import { isHttpError } from "@/shared/api/http";
import { useNotificationEventCatalog } from "@/shared/lib/notification-catalog";
import {
  applyServerFieldErrors,
  buildServerFieldResolver,
  localizedError,
} from "@/shared/lib/server-error";
import { PermissionGuard } from "@/shared/ui/PermissionGuard";
import { QueryErrorResult } from "@/shared/ui/QueryErrorResult";
import { ResourceListCard } from "@/shared/ui/ResourceListCard";
import {
  deliveryStatusColor,
  deliveryStatusLabel,
  notificationChannelLabel,
} from "./notification-template-utils";

/**
 * TanStack Query cache-key root for the notification delivery ledger.
 *
 * GAP-N-05: this is a cache identifier, not an HTTP path nor the console
 * route (`/notification-deliveries`). It follows the `/notifications` API
 * resource naming so devtools and prefix invalidation stay consistent with
 * sibling keys (`notification-templates`, `notification-providers`). The
 * route/IA rename to `/notifications/deliveries` is a separate,
 * authorization-gated change and is intentionally not done here.
 */
const LEDGER_KEY = ["notifications", "deliveries"] as const;

function formatDateTime(value?: string | null) {
  if (!value) return "-";
  const parsed = new Date(value);
  return Number.isNaN(parsed.getTime()) ? value : parsed.toLocaleString();
}

const REPLAYABLE = new Set(["failed", "dead"]);

export default function NotificationListPage() {
  const { t } = useTranslation("common");
  const { message } = App.useApp();
  const account = useSessionStore((state) => state.account);
  const organization = useSessionStore((state) => state.organization);
  const organizationId = organization?.id ?? "";
  const queryClient = useQueryClient();
  const catalog = useNotificationEventCatalog();

  const [filterValues, setFilterValues] = useState<Record<string, string>>({});
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(20);
  // RFC3339 闭区间；由服务端 createdFrom/createdTo 生效，不做本地二次过滤。
  const [timeRange, setTimeRange] = useState<[string, string] | null>(null);
  const [attemptsFor, setAttemptsFor] = useState<NotificationItem | null>(null);
  const [replayFor, setReplayFor] = useState<NotificationItem | null>(null);
  const [replayReason, setReplayReason] = useState("");

  const query = useQuery({
    queryKey: [...LEDGER_KEY, organizationId, filterValues, timeRange, page, pageSize],
    queryFn: () =>
      listNotificationDeliveries({
        page,
        pageSize,
        organizationId: organizationId || undefined,
        filters: filterValues,
        createdFrom: timeRange?.[0],
        createdTo: timeRange?.[1],
      }),
    enabled: Boolean(organizationId) && account !== null,
  });

  const rows = query.data?.items ?? [];

  const attemptsQuery = useQuery({
    queryKey: [...LEDGER_KEY, "attempts", attemptsFor?.id],
    queryFn: () => listNotificationAttempts(attemptsFor!.id),
    enabled: Boolean(attemptsFor?.id),
  });

  const replayMutation = useMutation({
    mutationFn: (input: { id: string; reason: string }) =>
      retryNotificationDelivery(input.id, input.reason),
    onSuccess: (result) => {
      if (result.enqueued.length > 0) {
        message.success(t("notificationAdmin.replayEnqueued", { count: result.enqueued.length }));
      } else {
        const reason = result.errors[0]?.message;
        message.warning(
          reason
            ? t("notificationAdmin.replayNotEnqueuedReason", { reason })
            : t("notificationAdmin.replayNotEnqueued"),
        );
      }
      setReplayFor(null);
      setReplayReason("");
      void queryClient.invalidateQueries({ queryKey: LEDGER_KEY });
    },
    onError: (error) => message.error(localizedError(error, t, "notificationAdmin.replayFailed")),
  });

  // ── 管理员群发：保留既有能力，写收件箱并按偏好扇出外部渠道 ──
  const [broadcastOpen, setBroadcastOpen] = useState(false);
  const [broadcastForm] = Form.useForm<BroadcastNotificationPayload>();
  const [broadcastSubmitting, setBroadcastSubmitting] = useState(false);
  const broadcastSubmittingRef = useRef(false);
  const [userOptions, setUserOptions] = useState<{ label: string; value: string }[]>([]);

  const openBroadcast = () => {
    setBroadcastOpen(true);
    void getUserOptions(organizationId || undefined).then((users) =>
      setUserOptions(
        users.map((user) => ({
          label:
            user.displayName && user.displayName !== user.username
              ? `${user.displayName} (${user.username})`
              : user.username || user.displayName || user.id,
          value: user.id,
        })),
      ),
    );
  };

  const broadcastMutation = useMutation({
    mutationFn: (values: BroadcastNotificationPayload) => broadcastNotification(values),
    onSuccess: (result) => {
      message.success(
        t("broadcast.result", { delivered: result.delivered, failed: result.failed }),
      );
      setBroadcastOpen(false);
      broadcastForm.resetFields();
      void queryClient.invalidateQueries({ queryKey: LEDGER_KEY });
    },
  });

  const submitBroadcast = async () => {
    if (broadcastSubmittingRef.current) return;
    broadcastSubmittingRef.current = true;
    setBroadcastSubmitting(true);
    try {
      const values = await broadcastForm.validateFields();
      await broadcastMutation.mutateAsync(values);
    } catch (error) {
      if (isHttpError(error)) {
        applyServerFieldErrors(
          broadcastForm,
          error,
          buildServerFieldResolver(broadcastForm, {
            labels: {
              userIds: t("broadcast.recipients"),
              category: t("category"),
              title: t("broadcast.title"),
              content: t("broadcast.content"),
              link: t("broadcast.link"),
              allowReply: t("broadcast.allowReply"),
            },
          }),
          t,
        );
        message.error(localizedError(error, t, "broadcast.submitFailed"));
      } else if (error instanceof Error && error.message) {
        message.error(t("broadcast.submitFailed"));
      }
    } finally {
      broadcastSubmittingRef.current = false;
      setBroadcastSubmitting(false);
    }
  };

  if (!organizationId) {
    return (
      <div className="gl-content__inner">
        <Typography.Text type="secondary">{t("orgContextUnavailable")}</Typography.Text>
      </div>
    );
  }

  const total = query.data?.total ?? 0;
  const listQuery = { ...query, data: rows } as unknown as UseQueryResult<
    NotificationItem[],
    Error
  >;

  return (
    <>
      <div className="gl-content__inner">
        <ResourceListCard<NotificationItem>
          title={t("notificationAdmin.ledgerTitle")}
          description={t("notificationAdmin.ledgerDescription")}
          hideSearch
          showRefresh={false}
          query={listQuery}
          rowKey="id"
          tableScrollX={1280}
          filters={[
            {
              key: "status",
              label: t("statusLabel"),
              options: [
                "pending",
                "processing",
                "retry_wait",
                "sent",
                "unknown",
                "failed",
                "dead",
                "suppressed",
              ].map((status) => ({ value: status, label: deliveryStatusLabel(t, status) })),
            },
            {
              key: "channel",
              label: t("notificationAdmin.channel"),
              options: [
                "inapp",
                "email",
                "sms",
                "wechat_official",
                "wecom_app",
                "dingtalk",
                "lark",
                "qq",
              ].map((channel) => ({ value: channel, label: notificationChannelLabel(t, channel) })),
            },
            {
              key: "eventType",
              label: t("notificationAdmin.eventType"),
              options: catalog.options,
            },
          ]}
          filterValues={filterValues}
          onFilterChange={(next) => {
            setFilterValues(next);
            setPage(1);
          }}
          serverPagination={{
            page,
            pageSize,
            total,
            onChange: (nextPage, nextSize) => {
              setPage(nextPage);
              setPageSize(nextSize);
            },
          }}
          toolbar={
            <Space wrap>
              <DatePicker.RangePicker
                allowEmpty={[false, false]}
                onChange={(dates) => {
                  setPage(1);
                  setTimeRange(
                    dates && dates[0] && dates[1]
                      ? [dates[0].startOf("day").toISOString(), dates[1].endOf("day").toISOString()]
                      : null,
                  );
                }}
                aria-label={t("notificationAdmin.timeRange")}
              />
              <Button
                icon={<ReloadOutlined />}
                onClick={() => void query.refetch()}
                loading={query.isFetching}
              >
                {t("refresh")}
              </Button>
              <PermissionGuard action="notification:write" resource="notifications" fallback={null}>
                <Button type="primary" icon={<SendOutlined />} onClick={openBroadcast}>
                  {t("broadcast.sendNotification")}
                </Button>
              </PermissionGuard>
            </Space>
          }
          emptyContent={
            <div className="gl-stack" style={{ alignItems: "center", padding: 24 }}>
              <Typography.Text type="secondary">
                {t("notificationAdmin.noDeliveries")}
              </Typography.Text>
            </div>
          }
          columns={[
            {
              title: t("createdAt"),
              dataIndex: "createdAt",
              key: "createdAt",
              width: 190,
              fixed: "left",
              render: (value: string) => formatDateTime(value),
            },
            {
              title: t("notificationAdmin.eventType"),
              dataIndex: "eventType",
              key: "eventType",
              width: 240,
              render: (value: string) => <Typography.Text code>{value || "-"}</Typography.Text>,
            },
            {
              title: t("notificationAdmin.channel"),
              dataIndex: "channel",
              key: "channel",
              width: 130,
              render: (value: string) => notificationChannelLabel(t, value),
            },
            {
              title: t("notificationAdmin.recipient"),
              dataIndex: "recipientMasked",
              key: "recipientMasked",
              width: 190,
              render: (value: string, record) =>
                record.recipientSet && value ? (
                  <Typography.Text>{value}</Typography.Text>
                ) : (
                  <Tag>{t("notificationAdmin.recipientEmpty")}</Tag>
                ),
            },
            {
              title: t("statusLabel"),
              dataIndex: "status",
              key: "status",
              width: 130,
              render: (value: string) => (
                <Tag color={deliveryStatusColor(value)}>{deliveryStatusLabel(t, value)}</Tag>
              ),
            },
            {
              title: t("notificationAdmin.attempts"),
              key: "attempts",
              width: 110,
              render: (_, record) => `${record.attempts}/${record.maxAttempts || "-"}`,
            },
            {
              title: t("notificationAdmin.lastError"),
              dataIndex: "lastError",
              key: "lastError",
              width: 260,
              ellipsis: true,
              render: (value: string, record) =>
                value ? (
                  <Tooltip
                    title={`${record.lastErrorCode ? `${record.lastErrorCode}: ` : ""}${value}`}
                  >
                    <span>
                      {record.lastErrorCode ? `${record.lastErrorCode}: ` : ""}
                      {value}
                    </span>
                  </Tooltip>
                ) : (
                  "-"
                ),
            },
            {
              title: t("notificationAdmin.sentAt"),
              dataIndex: "sentAt",
              key: "sentAt",
              width: 190,
              render: (value?: string | null) => formatDateTime(value),
            },
            {
              title: t("actions"),
              key: "actions",
              width: 200,
              fixed: "right",
              render: (_, record) => (
                <Space size={4} wrap>
                  <Button type="link" size="small" onClick={() => setAttemptsFor(record)}>
                    {t("notificationAdmin.viewAttempts")}
                  </Button>
                  <PermissionGuard
                    action="notification:write"
                    resource="notifications"
                    fallback={null}
                  >
                    <Tooltip
                      title={
                        REPLAYABLE.has(record.status)
                          ? undefined
                          : t("notificationAdmin.replayOnlyFailed")
                      }
                    >
                      <span>
                        <Button
                          type="link"
                          size="small"
                          disabled={!REPLAYABLE.has(record.status)}
                          onClick={() => {
                            setReplayReason("");
                            setReplayFor(record);
                          }}
                        >
                          {t("notificationAdmin.replay")}
                        </Button>
                      </span>
                    </Tooltip>
                  </PermissionGuard>
                </Space>
              ),
            },
          ]}
        />
      </div>

      <Drawer
        open={attemptsFor !== null}
        size="large"
        title={t("notificationAdmin.attemptsTitle")}
        onClose={() => setAttemptsFor(null)}
        destroyOnHidden
      >
        {attemptsQuery.isError ? (
          <QueryErrorResult
            error={attemptsQuery.error}
            onRetry={() => void attemptsQuery.refetch()}
          />
        ) : (
          <Table<NotificationDeliveryAttempt>
            rowKey="id"
            size="small"
            loading={attemptsQuery.isLoading}
            pagination={false}
            dataSource={attemptsQuery.data ?? []}
            scroll={{ x: 760 }}
            locale={{ emptyText: t("notificationAdmin.noAttempts") }}
            columns={[
              {
                title: t("notificationAdmin.attemptNo"),
                dataIndex: "attemptNo",
                width: 90,
              },
              {
                title: t("notificationAdmin.channel"),
                dataIndex: "providerKind",
                width: 130,
                render: (value: string) => value || "-",
              },
              {
                title: t("statusLabel"),
                dataIndex: "status",
                width: 120,
                render: (value: string) => <Tag>{value}</Tag>,
              },
              {
                title: t("notificationAdmin.errorClassLabel"),
                dataIndex: "errorClass",
                width: 150,
                render: (value: string) =>
                  value ? t(`notificationAdmin.errorClass.${value}`, { defaultValue: value }) : "-",
              },
              {
                title: t("notificationAdmin.latencyMs"),
                dataIndex: "latencyMs",
                width: 120,
              },
              {
                title: t("notificationAdmin.providerMessageId"),
                dataIndex: "providerMessageId",
                ellipsis: true,
                render: (value: string) => value || "-",
              },
              {
                title: t("createdAt"),
                dataIndex: "createdAt",
                width: 190,
                render: (value: string) => formatDateTime(value),
              },
            ]}
          />
        )}
      </Drawer>

      <Modal
        open={replayFor !== null}
        title={t("notificationAdmin.replayTitle")}
        okText={t("notificationAdmin.replay")}
        cancelText={t("cancel")}
        confirmLoading={replayMutation.isPending}
        okButtonProps={{ disabled: !replayReason.trim() }}
        onCancel={() => setReplayFor(null)}
        onOk={() =>
          replayFor && replayMutation.mutate({ id: replayFor.id, reason: replayReason.trim() })
        }
        destroyOnHidden
      >
        <Typography.Paragraph type="secondary">
          {t("notificationAdmin.replayHint")}
        </Typography.Paragraph>
        <Input.TextArea
          rows={3}
          value={replayReason}
          onChange={(event) => setReplayReason(event.target.value)}
          placeholder={t("notificationAdmin.replayReason")}
          aria-label={t("notificationAdmin.replayReason")}
          status={replayReason.trim() ? undefined : "error"}
        />
        {!replayReason.trim() ? (
          <Typography.Text type="danger">
            {t("notificationAdmin.replayReasonRequired")}
          </Typography.Text>
        ) : null}
      </Modal>

      <Modal
        open={broadcastOpen}
        title={t("broadcast.sendNotification")}
        okText={t("broadcast.send")}
        cancelText={t("cancel")}
        confirmLoading={broadcastSubmitting}
        okButtonProps={{ disabled: broadcastSubmitting, "aria-label": t("broadcast.send") }}
        cancelButtonProps={{ disabled: broadcastSubmitting }}
        mask={{ closable: !broadcastSubmitting }}
        closable={!broadcastSubmitting}
        keyboard={!broadcastSubmitting}
        onCancel={() => {
          if (!broadcastSubmittingRef.current) setBroadcastOpen(false);
        }}
        onOk={() => void submitBroadcast()}
        destroyOnHidden
      >
        <Form
          form={broadcastForm}
          layout="vertical"
          initialValues={{ category: "announcement", allowReply: false }}
          onFinish={() => void submitBroadcast()}
        >
          <Form.Item
            name="userIds"
            label={t("broadcast.recipients")}
            rules={[{ required: true, message: t("broadcast.recipientsRequired") }]}
          >
            <Select
              mode="multiple"
              showSearch
              optionFilterProp="label"
              options={userOptions}
              placeholder={t("broadcast.selectUsers")}
            />
          </Form.Item>
          <Form.Item name="category" label={t("category")} rules={[{ required: true }]}>
            <Select
              options={[
                { value: "announcement", label: t("notificationCategory.announcement") },
                { value: "system", label: t("notificationCategory.system") },
                { value: "business", label: t("notificationCategory.business") },
                { value: "security", label: t("notificationCategory.security") },
              ]}
            />
          </Form.Item>
          <Form.Item name="title" label={t("broadcast.title")} rules={[{ required: true }]}>
            <Input maxLength={120} />
          </Form.Item>
          <Form.Item name="content" label={t("broadcast.content")} rules={[{ required: true }]}>
            <Input.TextArea rows={4} maxLength={2000} showCount />
          </Form.Item>
          <Form.Item name="link" label={t("broadcast.link")}>
            <Input placeholder={t("broadcast.linkPlaceholder")} />
          </Form.Item>
          <Form.Item name="allowReply" label={t("broadcast.allowReply")} valuePropName="checked">
            <Switch />
          </Form.Item>
        </Form>
      </Modal>
    </>
  );
}
