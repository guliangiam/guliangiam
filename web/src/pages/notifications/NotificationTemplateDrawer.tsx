import { useMemo, useState } from "react";
import {
  Alert,
  App,
  Button,
  Card,
  Descriptions,
  Divider,
  Drawer,
  Form,
  Input,
  Modal,
  Popconfirm,
  Select,
  Space,
  Spin,
  Switch,
  Table,
  Tag,
  Typography,
} from "antd";
import { PlusOutlined, ReloadOutlined, SendOutlined } from "@ant-design/icons";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import {
  createNotificationTemplate,
  getNotificationTemplate,
  previewNotificationTemplate,
  transitionNotificationTemplate,
  updateNotificationTemplateDraft,
  type NotificationPreviewResult,
  type NotificationTemplate,
  type NotificationTemplateVersion,
  type TemplateContentPayload,
} from "@/shared/api/iam/notification-governance";
import { localizedError } from "@/shared/lib/server-error";
import { QueryErrorResult } from "@/shared/ui/QueryErrorResult";
import {
  TEMPLATE_FORMATS,
  TEMPLATE_VARIABLE_TYPES,
  notificationChannelLabel,
  renderTemplatePreview,
  syncTemplateVariables,
  templateContentIssue,
  templateStatusLabel,
} from "./notification-template-utils";

type TemplateFormValues = TemplateContentPayload;

type NotificationTemplateDrawerProps = {
  open: boolean;
  templateId: string | null;
  organizationId: string;
  onClose: () => void;
  onChanged: () => void;
};

function versionToContent(version: NotificationTemplateVersion): TemplateFormValues {
  return {
    subjectTemplate: version.subjectTemplate,
    bodyTemplate: version.bodyTemplate,
    format: version.format || "text",
    variables: version.variables ?? [],
    smsTemplateCode: version.smsTemplateCode,
    linkPattern: version.linkPattern,
  };
}

export function NotificationTemplateDrawer({
  open,
  templateId,
  organizationId,
  onClose,
  onChanged,
}: NotificationTemplateDrawerProps) {
  const { t } = useTranslation("common");
  const { message } = App.useApp();
  const queryClient = useQueryClient();
  const [form] = Form.useForm<TemplateFormValues>();
  const [selectedVersionId, setSelectedVersionId] = useState<string | null>(null);
  const [publishTarget, setPublishTarget] = useState<NotificationTemplateVersion | null>(null);
  const [reviewedBy, setReviewedBy] = useState("");
  const [preview, setPreview] = useState<NotificationPreviewResult | null>(null);
  const [liveValues, setLiveValues] = useState<TemplateFormValues | null>(null);

  const query = useQuery({
    queryKey: ["notification-template", organizationId, templateId],
    queryFn: () => getNotificationTemplate(templateId!, organizationId || undefined),
    enabled: open && Boolean(templateId && organizationId),
  });

  const template: NotificationTemplate | undefined = query.data;
  const versions = template?.versions ?? [];
  // 未手动选择时优先草稿（可继续编辑），其次服务端代表版本（published）。
  // 纯派生值，避免用 effect 同步 state 造成级联渲染。
  const preferredVersion =
    template?.versions?.find((version) => version.status === "draft") ??
    template?.version ??
    template?.versions?.[0] ??
    null;
  const selectedVersion =
    versions.find((version) => version.id === selectedVersionId) ?? preferredVersion;

  const selectVersion = (version: NotificationTemplateVersion) => {
    setSelectedVersionId(version.id);
    setLiveValues(null);
    setPreview(null);
  };

  const invalidate = () => {
    void queryClient.invalidateQueries({ queryKey: ["notification-templates", organizationId] });
    void queryClient.invalidateQueries({
      queryKey: ["notification-template", organizationId, templateId],
    });
    onChanged();
  };

  const saveDraftMutation = useMutation({
    mutationFn: (values: TemplateFormValues) =>
      updateNotificationTemplateDraft(
        templateId!,
        selectedVersion!.id,
        {
          subjectTemplate: values.subjectTemplate ?? "",
          bodyTemplate: values.bodyTemplate ?? "",
          format: values.format ?? "text",
          variables: values.variables ?? [],
          smsTemplateCode: values.smsTemplateCode ?? "",
          linkPattern: values.linkPattern ?? "",
        },
        organizationId || undefined,
      ),
    onSuccess: () => {
      message.success(t("notificationAdmin.draftSaved"));
      invalidate();
    },
    onError: (error) => message.error(localizedError(error, t, "notificationAdmin.saveFailed")),
  });

  const transitionMutation = useMutation({
    mutationFn: (input: {
      versionId: string;
      action: "submit" | "publish" | "retire";
      reviewedBy?: string;
    }) =>
      transitionNotificationTemplate(templateId!, input.versionId, input.action, {
        reviewedBy: input.reviewedBy,
        organizationId: organizationId || undefined,
      }),
    onSuccess: (_result, input) => {
      const key =
        input.action === "submit"
          ? "notificationAdmin.templateSubmitted"
          : input.action === "publish"
            ? "notificationAdmin.templatePublished"
            : "notificationAdmin.templateRetired";
      message.success(t(key));
      setPublishTarget(null);
      setReviewedBy("");
      invalidate();
    },
    onError: (error) =>
      message.error(localizedError(error, t, "notificationAdmin.transitionFailed")),
  });

  const cloneMutation = useMutation({
    mutationFn: (version: NotificationTemplateVersion) =>
      createNotificationTemplate({
        organizationId,
        eventType: template!.eventType,
        channel: template!.channel,
        locale: template!.locale,
        content: versionToContent(version),
      }),
    onSuccess: (created) => {
      message.success(t("notificationAdmin.templateCreated"));
      setSelectedVersionId(created.version?.id ?? null);
      setLiveValues(null);
      setPreview(null);
      invalidate();
    },
    onError: (error) => message.error(localizedError(error, t, "notificationAdmin.createFailed")),
  });

  const previewMutation = useMutation({
    mutationFn: async (values: TemplateFormValues) => {
      if (!template) throw new Error("template is not loaded");
      const variables = Object.fromEntries(
        (values.variables ?? [])
          .filter((variable) => variable.name)
          .map((variable) => [variable.name, variable.example || ""]),
      );
      return previewNotificationTemplate({
        organizationId,
        eventKey: template.eventType,
        locale: template.locale,
        variables,
      });
    },
    onSuccess: (result) => setPreview(result),
    onError: (error) => message.error(localizedError(error, t, "notificationAdmin.previewFailed")),
  });

  const editable = selectedVersion?.status === "draft";
  const localPreview = editable
    ? (liveValues ?? versionToContent(selectedVersion!))
    : selectedVersion
      ? versionToContent(selectedVersion)
      : undefined;
  const renderedSubject = useMemo(
    () =>
      renderTemplatePreview(
        localPreview?.subjectTemplate ?? selectedVersion?.subjectTemplate ?? "",
        localPreview?.variables ?? selectedVersion?.variables ?? [],
      ),
    [localPreview, selectedVersion],
  );
  const renderedBody = useMemo(
    () =>
      renderTemplatePreview(
        localPreview?.bodyTemplate ?? selectedVersion?.bodyTemplate ?? "",
        localPreview?.variables ?? selectedVersion?.variables ?? [],
      ),
    [localPreview, selectedVersion],
  );

  const submitDraft = async () => {
    if (!selectedVersion) return;
    const values = await form.validateFields();
    const issue = templateContentIssue(template?.channel ?? "", values);
    if (issue) {
      message.error(
        issue === "body"
          ? t("notificationAdmin.bodyRequired")
          : issue === "subject"
            ? t("notificationAdmin.subjectRequired")
            : t("notificationAdmin.linkPatternInvalid"),
      );
      return;
    }
    saveDraftMutation.mutate(values);
  };

  return (
    <>
      <Drawer
        open={open}
        size="large"
        destroyOnHidden
        title={template ? `${template.eventType} · ${template.locale}` : ""}
        onClose={onClose}
        extra={
          <Space wrap>
            <Button icon={<ReloadOutlined />} onClick={() => void query.refetch()}>
              {t("refresh")}
            </Button>
            {editable ? (
              <>
                <Button onClick={() => void submitDraft()} loading={saveDraftMutation.isPending}>
                  {t("notificationAdmin.saveDraft")}
                </Button>
                <Popconfirm
                  title={t("notificationAdmin.submitConfirm")}
                  onConfirm={() =>
                    transitionMutation.mutate({ versionId: selectedVersion.id, action: "submit" })
                  }
                >
                  <Button type="primary" loading={transitionMutation.isPending}>
                    {t("notificationAdmin.submitForReview")}
                  </Button>
                </Popconfirm>
              </>
            ) : null}
            {selectedVersion?.status === "in_review" ? (
              <Button
                type="primary"
                onClick={() => {
                  setReviewedBy("");
                  setPublishTarget(selectedVersion);
                }}
              >
                {t("notificationAdmin.publish")}
              </Button>
            ) : null}
            {selectedVersion?.status === "published" ? (
              <Popconfirm
                title={t("notificationAdmin.retireConfirm")}
                onConfirm={() =>
                  transitionMutation.mutate({ versionId: selectedVersion.id, action: "retire" })
                }
              >
                <Button danger loading={transitionMutation.isPending}>
                  {t("notificationAdmin.retire")}
                </Button>
              </Popconfirm>
            ) : null}
          </Space>
        }
      >
        {query.isError ? (
          <QueryErrorResult error={query.error} onRetry={() => void query.refetch()} />
        ) : (
          <Spin spinning={query.isLoading}>
            <div className="gl-stack">
              {template ? (
                <Space wrap>
                  <Tag>{notificationChannelLabel(t, template.channel)}</Tag>
                  <Tag>{template.locale}</Tag>
                  <Tag>
                    {template.organizationId
                      ? t("notificationAdmin.tenantTemplate")
                      : t("notificationAdmin.platformTemplate")}
                  </Tag>
                </Space>
              ) : null}

              <div>
                <Typography.Title level={5} style={{ marginTop: 0 }}>
                  {t("notificationAdmin.versions")}
                </Typography.Title>
                <Table<NotificationTemplateVersion>
                  rowKey="id"
                  size="small"
                  pagination={false}
                  dataSource={versions}
                  scroll={{ x: 720 }}
                  rowClassName={(version) =>
                    version.id === selectedVersion?.id ? "ant-table-row-selected" : ""
                  }
                  onRow={(version) => ({ onClick: () => selectVersion(version) })}
                  columns={[
                    {
                      title: t("notificationAdmin.version"),
                      dataIndex: "version",
                      width: 90,
                      render: (value: number) => `v${value}`,
                    },
                    {
                      title: t("statusLabel"),
                      dataIndex: "status",
                      width: 130,
                      render: (value: string) => (
                        <Tag
                          color={
                            value === "published"
                              ? "success"
                              : value === "draft"
                                ? "default"
                                : value === "in_review"
                                  ? "processing"
                                  : "warning"
                          }
                        >
                          {templateStatusLabel(t, value)}
                        </Tag>
                      ),
                    },
                    {
                      title: t("notificationAdmin.checksum"),
                      dataIndex: "checksum",
                      width: 140,
                      render: (value: string) => (
                        <Typography.Text code>{value ? value.slice(0, 12) : "-"}</Typography.Text>
                      ),
                    },
                    {
                      title: t("notificationAdmin.reviewedBy"),
                      dataIndex: "reviewedBy",
                      width: 140,
                      render: (value: string) => value || "-",
                    },
                    {
                      title: t("updatedAt"),
                      dataIndex: "updatedAt",
                      width: 180,
                      render: (value: string) => (value ? new Date(value).toLocaleString() : "-"),
                    },
                    {
                      title: t("actions"),
                      key: "actions",
                      width: 300,
                      render: (_, version) => (
                        <Space size={0} wrap>
                          {version.status === "published" || version.status === "retired" ? (
                            <Button
                              type="link"
                              size="small"
                              loading={cloneMutation.isPending}
                              onClick={(event) => {
                                event.stopPropagation();
                                cloneMutation.mutate(version);
                              }}
                            >
                              {t("notificationAdmin.newDraftFromVersion")}
                            </Button>
                          ) : null}
                        </Space>
                      ),
                    },
                  ]}
                />
              </div>

              <Divider style={{ margin: 0 }} />

              {selectedVersion ? (
                <div>
                  <Space wrap>
                    <Typography.Title level={5} style={{ margin: 0 }}>
                      {t("notificationAdmin.versionContent", { version: selectedVersion.version })}
                    </Typography.Title>
                    {!editable ? <Tag>{t("notificationAdmin.publishedImmutable")}</Tag> : null}
                  </Space>

                  {editable ? (
                    <Form
                      key={selectedVersion.id}
                      form={form}
                      layout="vertical"
                      style={{ marginTop: 12 }}
                      initialValues={versionToContent(selectedVersion)}
                      onValuesChange={(_changed, all) => setLiveValues(all)}
                    >
                      <Space wrap style={{ width: "100%" }}>
                        <Form.Item
                          label={t("notificationAdmin.format")}
                          name="format"
                          style={{ minWidth: 180 }}
                        >
                          <Select
                            options={TEMPLATE_FORMATS.map((format) => ({
                              value: format,
                              label: format,
                            }))}
                          />
                        </Form.Item>
                        <Form.Item
                          label={t("notificationAdmin.smsTemplateCode")}
                          name="smsTemplateCode"
                          style={{ minWidth: 220 }}
                        >
                          <Input />
                        </Form.Item>
                        <Form.Item
                          label={t("notificationAdmin.linkPattern")}
                          name="linkPattern"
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

                      <Form.Item
                        label={t("notificationAdmin.subjectTemplate")}
                        name="subjectTemplate"
                        rules={[
                          {
                            validator: async (_, value: string) => {
                              if (
                                template?.channel !== "sms" &&
                                template?.channel !== "inapp" &&
                                !(value ?? "").trim()
                              ) {
                                throw new Error(t("notificationAdmin.subjectRequired"));
                              }
                            },
                          },
                        ]}
                      >
                        <Input />
                      </Form.Item>
                      <Form.Item
                        label={t("notificationAdmin.bodyTemplate")}
                        name="bodyTemplate"
                        rules={[{ required: true, message: t("notificationAdmin.bodyRequired") }]}
                      >
                        <Input.TextArea rows={4} showCount maxLength={4000} />
                      </Form.Item>

                      <Form.Item
                        label={t("notificationAdmin.variables")}
                        style={{ marginBottom: 0 }}
                      >
                        <Form.List name="variables">
                          {(fields, { add, remove }) => (
                            <Space direction="vertical" style={{ width: "100%" }} size={8}>
                              {fields.map((field) => (
                                <Space key={field.key} wrap align="baseline">
                                  <Form.Item
                                    name={[field.name, "name"]}
                                    rules={[
                                      {
                                        required: true,
                                        message: t("notificationAdmin.variableName"),
                                      },
                                    ]}
                                    style={{ marginBottom: 0 }}
                                  >
                                    <Input
                                      placeholder={t("notificationAdmin.variableName")}
                                      style={{ width: 160 }}
                                    />
                                  </Form.Item>
                                  <Form.Item
                                    name={[field.name, "type"]}
                                    style={{ marginBottom: 0 }}
                                  >
                                    <Select
                                      style={{ width: 130 }}
                                      options={TEMPLATE_VARIABLE_TYPES.map((type) => ({
                                        value: type,
                                        label: type,
                                      }))}
                                    />
                                  </Form.Item>
                                  <Form.Item
                                    name={[field.name, "example"]}
                                    style={{ marginBottom: 0 }}
                                  >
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
                                  <Button
                                    type="link"
                                    danger
                                    size="small"
                                    onClick={() => remove(field.name)}
                                  >
                                    {t("notificationAdmin.removeVariable")}
                                  </Button>
                                </Space>
                              ))}
                              <Space wrap>
                                <Button
                                  type="dashed"
                                  icon={<PlusOutlined />}
                                  onClick={() =>
                                    add({ name: "", type: "string", required: true, example: "" })
                                  }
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
                  ) : (
                    <Descriptions
                      column={1}
                      size="small"
                      style={{ marginTop: 12 }}
                      items={[
                        {
                          key: "subject",
                          label: t("notificationAdmin.subjectTemplate"),
                          children: selectedVersion.subjectTemplate || "-",
                        },
                        {
                          key: "body",
                          label: t("notificationAdmin.bodyTemplate"),
                          children: (
                            <Typography.Paragraph
                              style={{ whiteSpace: "pre-wrap", marginBottom: 0 }}
                            >
                              {selectedVersion.bodyTemplate}
                            </Typography.Paragraph>
                          ),
                        },
                        {
                          key: "format",
                          label: t("notificationAdmin.format"),
                          children: selectedVersion.format,
                        },
                        {
                          key: "checksum",
                          label: t("notificationAdmin.checksum"),
                          children: (
                            <Typography.Text code>{selectedVersion.checksum}</Typography.Text>
                          ),
                        },
                      ]}
                    />
                  )}
                </div>
              ) : (
                <Alert type="info" showIcon message={t("notificationAdmin.noVersions")} />
              )}

              <Divider style={{ margin: 0 }} />

              <Card
                size="small"
                title={t("notificationAdmin.previewTitle")}
                extra={
                  <Button
                    icon={<SendOutlined />}
                    loading={previewMutation.isPending}
                    disabled={!editable && !selectedVersion}
                    onClick={() =>
                      void (
                        editable
                          ? form.validateFields()
                          : Promise.resolve(
                              selectedVersion ? versionToContent(selectedVersion) : null,
                            )
                      ).then((values) => values && previewMutation.mutate(values))
                    }
                  >
                    {t("notificationAdmin.previewChannels")}
                  </Button>
                }
              >
                <Typography.Paragraph type="secondary" style={{ marginTop: 0 }}>
                  {t("notificationAdmin.previewHint")}
                </Typography.Paragraph>
                <Typography.Text strong>{t("notificationAdmin.previewSubject")}</Typography.Text>
                <Typography.Paragraph>{renderedSubject || "-"}</Typography.Paragraph>
                <Typography.Text strong>{t("notificationAdmin.previewBody")}</Typography.Text>
                <Typography.Paragraph style={{ whiteSpace: "pre-wrap" }}>
                  {renderedBody || "-"}
                </Typography.Paragraph>

                {preview ? (
                  <Space direction="vertical" style={{ width: "100%" }}>
                    <Space wrap>
                      {preview.mandatory ? (
                        <Tag color="red">{t("notificationAdmin.mandatoryPlatform")}</Tag>
                      ) : null}
                      {preview.channels.map((channel) => (
                        <Tag key={channel.channel}>
                          {notificationChannelLabel(t, channel.channel)} ·{" "}
                          {channel.renderSource || "-"}
                          {channel.locale ? ` · ${channel.locale}` : ""}
                        </Tag>
                      ))}
                    </Space>
                    {preview.suppressed.length > 0 ? (
                      <Typography.Text type="secondary">
                        {t("notificationAdmin.suppressedChannels")}:{" "}
                        {preview.suppressed
                          .map((item) => `${item.channel} (${item.reason})`)
                          .join(", ")}
                      </Typography.Text>
                    ) : null}
                    {preview.channels.map((channel) => (
                      <Card
                        key={channel.channel}
                        size="small"
                        title={notificationChannelLabel(t, channel.channel)}
                      >
                        <Typography.Text strong>{channel.subject}</Typography.Text>
                        <Typography.Paragraph style={{ whiteSpace: "pre-wrap", marginBottom: 0 }}>
                          {channel.content}
                        </Typography.Paragraph>
                      </Card>
                    ))}
                  </Space>
                ) : null}
              </Card>
            </div>
          </Spin>
        )}
      </Drawer>

      <Modal
        open={publishTarget !== null}
        title={t("notificationAdmin.publishConfirm")}
        okText={t("notificationAdmin.publish")}
        cancelText={t("cancel")}
        confirmLoading={transitionMutation.isPending}
        onCancel={() => setPublishTarget(null)}
        onOk={() => {
          if (!publishTarget) return;
          transitionMutation.mutate({
            versionId: publishTarget.id,
            action: "publish",
            reviewedBy: reviewedBy.trim(),
          });
        }}
      >
        <Typography.Paragraph>{t("notificationAdmin.publishHint")}</Typography.Paragraph>
        <Input
          value={reviewedBy}
          onChange={(event) => setReviewedBy(event.target.value)}
          placeholder={t("notificationAdmin.reviewedBy")}
          aria-label={t("notificationAdmin.reviewedBy")}
        />
      </Modal>
    </>
  );
}
