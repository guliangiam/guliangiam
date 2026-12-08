import { App, Button, Form, Input, Modal, Select, Space, Tag, Switch } from "antd";
import { useMutation } from "@tanstack/react-query";
import { useEffect, useMemo, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { useSessionStore } from "@/features/session/session-store";
import {
  markNotificationRead,
  markAllNotificationsRead,
  type NotificationItem,
} from "@/shared/api/iam/notification";
import {
  broadcastNotification,
  type BroadcastNotificationPayload,
} from "@/shared/api/iam/user-notification";
import { isHttpError } from "@/shared/api/http";
import { getUserOptions } from "@/shared/api/iam/user";
import { iamListWithPagination, type IamListParams } from "@/shared/api/iam/client";
import { NOTIFICATIONS } from "@/shared/api/paths";
import { useCrudList } from "@/shared/hooks/useCrudList";
import { renderCrudListView } from "@/shared/ui/CrudListPage";
import { useProviderNames } from "@/shared/hooks/useResourceNames";
import {
  applyServerFieldErrors,
  buildServerFieldResolver,
  localizedError,
} from "@/shared/lib/server-error";

const STATUS_COLORS: Record<string, string> = {
  pending: "processing",
  sent: "success",
  failed: "error",
};

function formatDateTime(value?: string | null) {
  if (!value) return "-";
  return new Date(value).toLocaleString();
}

export default function NotificationListPage() {
  const { t } = useTranslation("common");
  const { message } = App.useApp();
  const account = useSessionStore((state) => state.account);
  const organization = useSessionStore((state) => state.organization);

  const { nameMap: providerNameMap } = useProviderNames();

  // ── 分页模式（原版 getNotifications 支持 page/pageSize params） ──
  const list = useCrudList<
    NotificationItem,
    { page: number; pageSize: number; search?: string },
    string
  >({
    buildQueryKey: (p) =>
      ["notifications", p.page, p.pageSize, p.search, organization?.id] as const,
    buildParams: ({ page, pageSize, search }) => ({
      page,
      pageSize,
      search: search || undefined,
      // organizationId 在 paginatedFn 内从 session 注入
    }),
    paginatedFn: (p) => {
      const params: IamListParams = {
        page: p.page,
        pageSize: p.pageSize,
      };
      if (organization?.id) params.organizationId = organization.id;
      if (p.search) params.search = p.search;
      // 服务端分页：total 取响应 page.total，而不是当前页数组长度（否则永远只有一页）。
      return iamListWithPagination<NotificationItem>(NOTIFICATIONS, params);
    },
    deleteFn: markNotificationRead,
    invalidateKeysOnDelete: [["notifications"]],
    onDeleteSuccess: () => message.success(t("success")),
    enabled: account !== null,
    allowedSortFields: [],
    allowedFilterValues: {},
  });

  // ── pendingCount：status === "pending" 的数量 ──
  const pendingCount = useMemo(
    () => (list.query.data ?? []).filter((n) => n.status === "pending").length,
    [list.query.data],
  );

  const markAllReadMutation = useMutation({
    mutationFn: () => {
      if (!organization?.id) return Promise.reject(new Error(t("operationFailed")));
      return markAllNotificationsRead(organization.id);
    },
    onSuccess: () => {
      message.success(t("success"));
      list.refetch();
    },
    onError: (error) => {
      message.error(localizedError(error, t, "operationFailed"));
    },
  });

  // ── 管理员群发：写入每个用户的收件箱，并按偏好扇出外部渠道 ──
  const [broadcastOpen, setBroadcastOpen] = useState(false);
  const [broadcastForm] = Form.useForm<BroadcastNotificationPayload>();
  const [broadcastSubmitting, setBroadcastSubmitting] = useState(false);
  const broadcastSubmittingRef = useRef(false);
  const [userOptions, setUserOptions] = useState<{ label: string; value: string }[]>([]);
  useEffect(() => {
    if (!broadcastOpen) return;
    void getUserOptions(organization?.id ?? undefined).then((users) =>
      setUserOptions(
        users.map((u) => ({
          label:
            u.displayName && u.displayName !== u.username
              ? `${u.displayName} (${u.username})`
              : u.username || u.displayName || u.id,
          value: u.id,
        })),
      ),
    );
  }, [broadcastOpen, organization?.id]);

  const broadcastMutation = useMutation({
    mutationFn: (values: BroadcastNotificationPayload) => broadcastNotification(values),
    onSuccess: (result) => {
      message.success(
        t("broadcast.result", { delivered: result.delivered, failed: result.failed }),
      );
      setBroadcastOpen(false);
      broadcastForm.resetFields();
      list.refetch();
    },
  });

  const submitBroadcast = async (values?: BroadcastNotificationPayload) => {
    if (broadcastSubmittingRef.current) return;
    broadcastSubmittingRef.current = true;
    setBroadcastSubmitting(true);
    broadcastForm.setFields(
      (
        ["userIds", "category", "title", "content", "link", "allowReply"] satisfies Array<
          keyof BroadcastNotificationPayload
        >
      ).map((name) => ({
        name,
        errors: [],
      })),
    );
    try {
      const submittedValues = values ?? (await broadcastForm.validateFields());
      await broadcastMutation.mutateAsync(submittedValues);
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
      }
      if (isHttpError(error)) {
        message.error(localizedError(error, t, "broadcast.submitFailed"));
      } else if (error instanceof Error) {
        message.error(t("broadcast.submitFailed"));
      }
    } finally {
      broadcastSubmittingRef.current = false;
      setBroadcastSubmitting(false);
    }
  };

  const closeBroadcast = () => {
    if (broadcastSubmittingRef.current) return;
    setBroadcastOpen(false);
  };

  return (
    <>
      {renderCrudListView(
        {
          title: (
            <Space>
              {t("nav.notificationDeliveries", "Notifications")}
              {pendingCount > 0 && (
                <Tag color="processing">{t("pendingCount", { count: pendingCount })}</Tag>
              )}
            </Space>
          ),
          searchPlaceholder: t("placeholder.searchByName", "Search..."),
          rowKey: "id",
          // 行删除实为"标记已读"，批量动作按真实语义命名
          enableBulkDelete: true,
          bulkDeleteLabel: t("markRead", "Mark read"),
          bulkDeleteConfirmTitle: (count: number) => `${t("markRead", "Mark read")} (${count})`,
          toolbar: (
            <Space size={8}>
              <Button
                size="small"
                disabled={pendingCount === 0}
                onClick={() => markAllReadMutation.mutate()}
                loading={markAllReadMutation.isPending}
              >
                {t("markAllRead", "Mark all as read")}
              </Button>
              <Button size="small" type="primary" onClick={() => setBroadcastOpen(true)}>
                {t("broadcast.sendNotification")}
              </Button>
            </Space>
          ),
          columns: [
            {
              title: t("notification.subject", "Subject"),
              dataIndex: "subject",
              key: "subject",
              width: 200,
              fixed: "left",
              ellipsis: true,
              render: (v: string) => v || "-",
            },
            {
              title: t("notification.provider", "Provider"),
              dataIndex: "providerId",
              key: "providerId",
              render: (id: string) => providerNameMap.get(id) ?? id,
            },
            {
              title: t("notification.recipient", "Recipient"),
              dataIndex: "recipient",
              key: "recipient",
            },
            {
              title: t("statusLabel"),
              dataIndex: "status",
              key: "status",
              render: (v: string) => <Tag color={STATUS_COLORS[v] ?? "default"}>{v}</Tag>,
            },
            {
              title: t("sentAt", "Sent At"),
              dataIndex: "sentAt",
              key: "sentAt",
              render: (v: string | null) => formatDateTime(v),
            },
            {
              title: t("createdAt"),
              dataIndex: "createdAt",
              key: "createdAt",
              render: (v: string) => formatDateTime(v),
            },
            {
              title: t("actions"),
              width: 160,
              key: "actions",
              fixed: "right",
              render: (_, record) => (
                <Space size={4}>
                  <Button
                    type="link"
                    size="small"
                    disabled={record.status !== "pending"}
                    onClick={() => list.deleteMutation.mutate(record.id)}
                  >
                    {t("markRead", "Mark read")}
                  </Button>
                </Space>
              ),
            },
          ],
        },
        list,
      )}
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
        onCancel={closeBroadcast}
        onOk={() => void submitBroadcast()}
      >
        <Form
          form={broadcastForm}
          layout="vertical"
          initialValues={{ category: "announcement", allowReply: false }}
          onFinish={submitBroadcast}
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
                {
                  value: "announcement",
                  label: t("notificationCategory.announcement"),
                },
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
