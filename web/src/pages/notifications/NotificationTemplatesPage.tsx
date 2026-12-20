import { useMemo, useState } from "react";
import { App, Button, Form, Input, Modal, Select, Space, Switch, Tag, Typography } from "antd";
import { PlusOutlined, ReloadOutlined } from "@ant-design/icons";
import { useMutation, useQuery, useQueryClient, type UseQueryResult } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { useSessionStore } from "@/features/session/session-store";
import {
  createNotificationTemplate,
  listNotificationTemplates,
  type NotificationTemplate,
  type NotificationTemplateVariable,
} from "@/shared/api/iam/notification-governance";
import {
  NOTIFICATION_CHANNELS,
  NOTIFICATION_EVENT_CATALOG,
  notificationEventEntry,
  platformExternalChannels,
} from "@/shared/lib/notification-catalog";
import { localizedError } from "@/shared/lib/server-error";
import { PermissionGuard } from "@/shared/ui/PermissionGuard";
import { ResourceListCard } from "@/shared/ui/ResourceListCard";
import {
  NOTIFICATION_LOCALES,
  TEMPLATE_FORMATS,
  TEMPLATE_VARIABLE_TYPES,
  notificationChannelLabel,
  syncTemplateVariables,
  templateContentIssue,
  templateStatusLabel,
} from "./notification-template-utils";
import { NotificationTemplateDrawer } from "./NotificationTemplateDrawer";

const TEMPLATES_KEY = ["notification-templates"] as const;

type CreateTemplateFormValues = {
  eventType: string;
  channel: string;
  locale: string;
  subjectTemplate: string;
  bodyTemplate: string;
  format: string;
  smsTemplateCode: string;
  linkPattern: string;
  variables: NotificationTemplateVariable[];
};

export default function NotificationTemplatesPage() {
  const { t } = useTranslation("common");
  const { message } = App.useApp();
  const organization = useSessionStore((state) => state.organization);
  const organizationId = organization?.id ?? "";
  const queryClient = useQueryClient();

  const [filterValues, setFilterValues] = useState<Record<string, string>>({});
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(20);
  const [detailId, setDetailId] = useState<string | null>(null);
  const [createOpen, setCreateOpen] = useState(false);
  const [form] = Form.useForm<CreateTemplateFormValues>();
  const selectedEventType = Form.useWatch("eventType", form);
  const selectedChannel = Form.useWatch("channel", form);

  const query = useQuery({
    queryKey: [...TEMPLATES_KEY, organizationId, filterValues, page, pageSize],
    queryFn: () =>
      listNotificationTemplates({
        page,
        pageSize,
        organizationId: organizationId || undefined,
        filters: filterValues,
      }),
    enabled: Boolean(organizationId),
  });

  const items = query.data?.items ?? [];
  const total = query.data?.total ?? 0;
  // ResourceListCard 的 client/server 双模要求 query.data 是数组；分页元数据
  // 通过 serverPagination 单独传入，这里只把 items 投影进列表壳。
  const listQuery = { ...query, data: items } as unknown as UseQueryResult<
    NotificationTemplate[],
    Error
  >;

  const channelOptions = useMemo(() => {
    const allowed = selectedEventType
      ? platformExternalChannels(selectedEventType)
      : NOTIFICATION_CHANNELS.filter((channel) => channel !== "inapp");
    return allowed.map((channel) => ({
      value: channel,
      label: notificationChannelLabel(t, channel),
    }));
  }, [selectedEventType, t]);

  const createMutation = useMutation({
    mutationFn: async (values: CreateTemplateFormValues) => {
      const issue = templateContentIssue(values.channel, values);
      if (issue) {
        throw new Error(
          issue === "body"
            ? t("notificationAdmin.bodyRequired")
            : issue === "subject"
              ? t("notificationAdmin.subjectRequired")
              : t("notificationAdmin.linkPatternInvalid"),
        );
      }
      return createNotificationTemplate({
        organizationId,
        eventType: values.eventType,
        channel: values.channel,
        locale: values.locale,
        content: {
          subjectTemplate: values.subjectTemplate ?? "",
          bodyTemplate: values.bodyTemplate ?? "",
          format: values.format ?? "text",
          variables: values.variables ?? [],
          smsTemplateCode: values.smsTemplateCode ?? "",
          linkPattern: values.linkPattern ?? "",
        },
      });
    },
    onSuccess: (created) => {
      message.success(t("notificationAdmin.templateCreated"));
      setCreateOpen(false);
      form.resetFields();
      void queryClient.invalidateQueries({ queryKey: [...TEMPLATES_KEY, organizationId] });
      setDetailId(created.id);
    },
    onError: (error) => message.error(localizedError(error, t, "notificationAdmin.createFailed")),
  });

  if (!organizationId) {
    return (
      <div className="gl-content__inner">
        <Typography.Text type="secondary">{t("orgContextUnavailable")}</Typography.Text>
      </div>
    );
  }

  return (
    <>
      <div className="gl-content__inner">
        <ResourceListCard<NotificationTemplate>
          title={t("notificationAdmin.templatesTitle")}
          description={t("notificationAdmin.templatesDescription")}
          hideSearch
          showRefresh={false}
          query={listQuery}
          rowKey="id"
          tableScrollX={980}
          filters={[
            {
              key: "eventType",
              label: t("notificationAdmin.eventType"),
              options: NOTIFICATION_EVENT_CATALOG.map((entry) => ({
                value: entry.eventType,
                label: entry.eventType,
              })),
            },
            {
              key: "channel",
              label: t("notificationAdmin.channel"),
              options: NOTIFICATION_CHANNELS.map((channel) => ({
                value: channel,
                label: notificationChannelLabel(t, channel),
              })),
            },
            {
              key: "locale",
              label: t("notificationAdmin.locale"),
              options: NOTIFICATION_LOCALES.map((locale) => ({ value: locale, label: locale })),
            },
            {
              key: "status",
              label: t("statusLabel"),
              options: ["draft", "in_review", "published", "retired"].map((status) => ({
                value: status,
                label: templateStatusLabel(t, status),
              })),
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
              <Button
                icon={<ReloadOutlined />}
                onClick={() => void query.refetch()}
                loading={query.isFetching}
              >
                {t("refresh")}
              </Button>
              <PermissionGuard
                action="notification-template:write"
                resource="notification-templates"
                fallback={null}
              >
                <Button
                  type="primary"
                  icon={<PlusOutlined />}
                  onClick={() => {
                    form.setFieldsValue({
                      eventType: NOTIFICATION_EVENT_CATALOG[0].eventType,
                      channel: platformExternalChannels(NOTIFICATION_EVENT_CATALOG[0].eventType)[0],
                      locale: "zh-CN",
                      format: "text",
                      subjectTemplate: "",
                      bodyTemplate: "",
                      smsTemplateCode: "",
                      linkPattern: "",
                      variables: [],
                    });
                    setCreateOpen(true);
                  }}
                >
                  {t("notificationAdmin.newTemplate")}
                </Button>
              </PermissionGuard>
            </Space>
          }
          emptyContent={
            <div className="gl-stack" style={{ alignItems: "center", padding: 24 }}>
              <Typography.Text type="secondary">
                {t("notificationAdmin.noTemplates")}
              </Typography.Text>
            </div>
          }
          columns={[
            {
              title: t("notificationAdmin.eventType"),
              dataIndex: "eventType",
              key: "eventType",
              width: 280,
              fixed: "left",
              render: (value: string) => (
                <Space direction="vertical" size={2}>
                  <Typography.Text code>{value}</Typography.Text>
                  {notificationEventEntry(value) ? (
                    <Tag>
                      {t(`notificationCategory.${notificationEventEntry(value)!.category}`)}
                    </Tag>
                  ) : null}
                </Space>
              ),
            },
            {
              title: t("notificationAdmin.channel"),
              dataIndex: "channel",
              key: "channel",
              width: 140,
              render: (value: string) => notificationChannelLabel(t, value),
            },
            {
              title: t("notificationAdmin.locale"),
              dataIndex: "locale",
              key: "locale",
              width: 110,
            },
            {
              title: t("notificationAdmin.currentVersion"),
              key: "version",
              width: 170,
              render: (_, record) =>
                record.version ? (
                  <Space size={4} wrap>
                    <Tag>v{record.version.version}</Tag>
                    <Tag
                      color={
                        record.version.status === "published"
                          ? "success"
                          : record.version.status === "in_review"
                            ? "processing"
                            : record.version.status === "draft"
                              ? "default"
                              : "warning"
                      }
                    >
                      {templateStatusLabel(t, record.version.status)}
                    </Tag>
                  </Space>
                ) : (
                  "-"
                ),
            },
            {
              title: t("updatedAt"),
              dataIndex: "updatedAt",
              key: "updatedAt",
              width: 190,
              render: (value: string) => (value ? new Date(value).toLocaleString() : "-"),
            },
            {
              title: t("actions"),
              key: "actions",
              width: 120,
              fixed: "right",
              render: (_, record) => (
                <Button type="link" size="small" onClick={() => setDetailId(record.id)}>
                  {t("notificationAdmin.manage")}
                </Button>
              ),
            },
          ]}
        />
      </div>

      <Modal
        open={createOpen}
        title={t("notificationAdmin.newTemplate")}
        okText={t("notificationAdmin.createTemplate")}
        cancelText={t("cancel")}
        width={720}
        confirmLoading={createMutation.isPending}
        onCancel={() => {
          if (createMutation.isPending) return;
          setCreateOpen(false);
          form.resetFields();
        }}
        onOk={() => void form.validateFields().then((values) => createMutation.mutate(values))}
        destroyOnHidden
      >
        <Form
          form={form}
          layout="vertical"
          scrollToFirstError
          onValuesChange={(changed) => {
            if ("eventType" in changed) {
              const allowed = platformExternalChannels(changed.eventType as string);
              if (!allowed.includes(form.getFieldValue("channel"))) {
                form.setFieldValue("channel", allowed[0]);
              }
            }
          }}
        >
          <Space wrap style={{ width: "100%" }}>
            <Form.Item
              name="eventType"
              label={t("notificationAdmin.eventType")}
              rules={[{ required: true }]}
              style={{ minWidth: 300 }}
            >
              <Select
                showSearch
                options={NOTIFICATION_EVENT_CATALOG.map((entry) => ({
                  value: entry.eventType,
                  label: entry.eventType,
                }))}
              />
            </Form.Item>
            <Form.Item
              name="channel"
              label={t("notificationAdmin.channel")}
              rules={[{ required: true }]}
              style={{ minWidth: 180 }}
            >
              <Select options={channelOptions} aria-label={t("notificationAdmin.channel")} />
            </Form.Item>
            <Form.Item
              name="locale"
              label={t("notificationAdmin.locale")}
              rules={[{ required: true }]}
              style={{ minWidth: 150 }}
            >
              <Select
                options={NOTIFICATION_LOCALES.map((locale) => ({ value: locale, label: locale }))}
              />
            </Form.Item>
          </Space>

          <Form.Item
            name="subjectTemplate"
            label={t("notificationAdmin.subjectTemplate")}
            rules={[
              {
                validator: async (_, value: string) => {
                  if (
                    selectedChannel !== "sms" &&
                    selectedChannel !== "inapp" &&
                    !(value ?? "").trim()
                  ) {
                    throw new Error(t("notificationAdmin.subjectRequired"));
                  }
                },
              },
            ]}
          >
            <Input maxLength={200} />
          </Form.Item>
          <Form.Item
            name="bodyTemplate"
            label={t("notificationAdmin.bodyTemplate")}
            rules={[{ required: true, message: t("notificationAdmin.bodyRequired") }]}
          >
            <Input.TextArea rows={4} showCount maxLength={4000} />
          </Form.Item>

          <Space wrap style={{ width: "100%" }}>
            <Form.Item
              name="format"
              label={t("notificationAdmin.format")}
              style={{ minWidth: 160 }}
            >
              <Select
                options={TEMPLATE_FORMATS.map((format) => ({ value: format, label: format }))}
              />
            </Form.Item>
            <Form.Item
              name="smsTemplateCode"
              label={t("notificationAdmin.smsTemplateCode")}
              style={{ minWidth: 220 }}
            >
              <Input />
            </Form.Item>
            <Form.Item
              name="linkPattern"
              label={t("notificationAdmin.linkPattern")}
              style={{ minWidth: 260 }}
              rules={[
                {
                  validator: async (_, value: string) => {
                    const link = (value ?? "").trim();
                    if (link && (!link.startsWith("/") || link.startsWith("//"))) {
                      throw new Error(t("notificationAdmin.linkPatternInvalid"));
                    }
                  },
                },
              ]}
            >
              <Input placeholder="/tickets/{{ticketId}}" />
            </Form.Item>
          </Space>

          <Form.Item label={t("notificationAdmin.variables")} style={{ marginBottom: 0 }}>
            <Form.List name="variables">
              {(fields, { add, remove }) => (
                <Space direction="vertical" style={{ width: "100%" }} size={8}>
                  {fields.map((field) => (
                    <Space key={field.key} wrap align="baseline">
                      <Form.Item
                        name={[field.name, "name"]}
                        rules={[{ required: true, message: t("notificationAdmin.variableName") }]}
                        style={{ marginBottom: 0 }}
                      >
                        <Input
                          placeholder={t("notificationAdmin.variableName")}
                          style={{ width: 160 }}
                        />
                      </Form.Item>
                      <Form.Item name={[field.name, "type"]} style={{ marginBottom: 0 }}>
                        <Select
                          style={{ width: 130 }}
                          options={TEMPLATE_VARIABLE_TYPES.map((type) => ({
                            value: type,
                            label: type,
                          }))}
                        />
                      </Form.Item>
                      <Form.Item name={[field.name, "example"]} style={{ marginBottom: 0 }}>
                        <Input
                          placeholder={t("notificationAdmin.variableExample")}
                          style={{ width: 180 }}
                        />
                      </Form.Item>
                      <Form.Item
                        name={[field.name, "required"]}
                        valuePropName="checked"
                        style={{ marginBottom: 0 }}
                      >
                        <Switch
                          checkedChildren={t("notificationAdmin.variableRequired")}
                          unCheckedChildren={t("notificationAdmin.optional")}
                        />
                      </Form.Item>
                      <Button type="link" danger size="small" onClick={() => remove(field.name)}>
                        {t("notificationAdmin.removeVariable")}
                      </Button>
                    </Space>
                  ))}
                  <Space wrap>
                    <Button
                      type="dashed"
                      icon={<PlusOutlined />}
                      onClick={() => add({ name: "", type: "string", required: true, example: "" })}
                    >
                      {t("notificationAdmin.addVariable")}
                    </Button>
                    <Button
                      onClick={() => {
                        const values = form.getFieldsValue();
                        form.setFieldValue(
                          "variables",
                          syncTemplateVariables(
                            values.subjectTemplate ?? "",
                            values.bodyTemplate ?? "",
                            values.variables ?? [],
                          ),
                        );
                      }}
                    >
                      {t("notificationAdmin.syncVariables")}
                    </Button>
                  </Space>
                </Space>
              )}
            </Form.List>
          </Form.Item>
        </Form>
      </Modal>

      <NotificationTemplateDrawer
        key={detailId ?? "closed"}
        open={detailId !== null}
        templateId={detailId}
        organizationId={organizationId}
        onClose={() => setDetailId(null)}
        onChanged={() => void query.refetch()}
      />
    </>
  );
}
