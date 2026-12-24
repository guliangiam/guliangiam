import { Button, Card, Input, Segmented, Select, Space, Table, Tag, Typography } from "antd";
import { DownloadOutlined, PlusOutlined, ReloadOutlined } from "@ant-design/icons";
import type { ColumnsType } from "antd/es/table";
import { useTranslation } from "react-i18next";
import { PermissionGuard } from "@/shared/ui/PermissionGuard";
import { QueryErrorResult } from "@/shared/ui/QueryErrorResult";
import type { DsarRequest } from "@/shared/api/privacy";
import { useDsarConsoleController } from "./useDsarConsoleController";
import { DsarStatusTag } from "./DsarStatusTag";
import { DsarCreateModal } from "./DsarCreateModal";
import { DsarRejectModal } from "./DsarRejectModal";
import { EraseReviewModal } from "./EraseReviewModal";
import { DsarDetailDrawer } from "./DsarDetailDrawer";
import {
  DSAR_REQUEST_TYPES,
  DSAR_STATES,
  DSAR_SUBJECT_TYPES,
  canExportDsar,
  dsarStateLabelKey,
  dsarSubjectLabelKey,
  dsarTypeLabelKey,
  formatDateTime,
  isDsarOverdue,
} from "./dsar-model";

/**
 * DSAR console — single route `/privacy/dsar`.
 *
 * The seven privacy endpoints are orchestrated by
 * {@link useDsarConsoleController}; this file only renders the list, filters,
 * pagination and composes the create/detail/reject/erase-review overlays.
 * Server-side querying is limited to page/pageSize (plus the overdue sweep);
 * state/type/subject/keyword filters therefore narrow the loaded page on the
 * client, which the toolbar hint states explicitly.
 */
export default function DsarListPage() {
  const { t } = useTranslation("common");
  const c = useDsarConsoleController();

  const columns: ColumnsType<DsarRequest> = [
    {
      title: t("privacy.column.id"),
      dataIndex: "id",
      key: "id",
      width: 220,
      fixed: "left",
      render: (id: string) => (
        <Button
          type="link"
          size="small"
          className="privacy-id-link"
          onClick={() => c.openDetail(id)}
        >
          {id}
        </Button>
      ),
    },
    {
      title: t("privacy.column.subject"),
      key: "subject",
      width: 200,
      render: (_, record) => (
        <Space size={6}>
          <Tag>{t(dsarSubjectLabelKey(record.subjectType))}</Tag>
          <span>{record.subjectId}</span>
        </Space>
      ),
    },
    {
      title: t("privacy.column.requestType"),
      dataIndex: "requestType",
      key: "requestType",
      width: 150,
      render: (value: string) => <Tag color="geekblue">{t(dsarTypeLabelKey(value))}</Tag>,
    },
    {
      title: t("privacy.column.state"),
      dataIndex: "state",
      key: "state",
      width: 150,
      render: (value: string, record) => (
        <Space size={4}>
          <DsarStatusTag state={value} />
          {isDsarOverdue(record) ? <Tag color="red">{t("privacy.list.overdueBadge")}</Tag> : null}
        </Space>
      ),
    },
    {
      title: t("privacy.column.slaDueAt"),
      dataIndex: "slaDueAt",
      key: "slaDueAt",
      width: 180,
      render: (value: string, record) => (
        <span className={isDsarOverdue(record) ? "privacy-overdue-text" : undefined}>
          {formatDateTime(value)}
        </span>
      ),
    },
    {
      title: t("privacy.column.coolingUntil"),
      dataIndex: "coolingUntil",
      key: "coolingUntil",
      width: 180,
      render: (value?: string | null) => formatDateTime(value),
    },
    {
      title: t("privacy.column.revision"),
      dataIndex: "revision",
      key: "revision",
      width: 90,
    },
    {
      title: t("privacy.column.updatedAt"),
      dataIndex: "updatedAt",
      key: "updatedAt",
      width: 180,
      render: (value: string) => formatDateTime(value),
    },
    {
      title: t("privacy.column.actions"),
      key: "actions",
      width: 150,
      fixed: "right",
      render: (_, record) => (
        <Space size={4}>
          <Button type="link" size="small" onClick={() => c.openDetail(record.id)}>
            {t("privacy.actions.detail")}
          </Button>
          {canExportDsar(record) ? (
            <PermissionGuard action="privacy:read" resource="privacy" fallback={null}>
              <Button
                type="text"
                size="small"
                aria-label={t("privacy.detail.export")}
                icon={<DownloadOutlined />}
                loading={c.exportMutation.isPending && c.exportMutation.variables?.id === record.id}
                onClick={() => c.exportDsar(record)}
              />
            </PermissionGuard>
          ) : null}
        </Space>
      ),
    },
  ];

  return (
    <div className="gl-resource-page privacy-dsar-page">
      <Card className="gl-panel gl-resource-card" variant="borderless">
        <div className="gl-resource-card__header">
          <div>
            <Typography.Title level={2}>{t("privacy.title")}</Typography.Title>
            <Typography.Paragraph type="secondary">{t("privacy.subtitle")}</Typography.Paragraph>
          </div>
          <PermissionGuard action="privacy:write" resource="privacy" fallback={null}>
            <Button type="primary" icon={<PlusOutlined />} onClick={() => c.setCreateOpen(true)}>
              {t("privacy.create.button")}
            </Button>
          </PermissionGuard>
        </div>

        <Space wrap className="privacy-toolbar" size={[8, 12]}>
          <Segmented
            value={c.mode}
            onChange={(value) => {
              c.setMode(value as "paged" | "overdue");
              c.setPage(1);
            }}
            options={[
              { label: t("privacy.mode.paged"), value: "paged" },
              { label: t("privacy.mode.overdue"), value: "overdue" },
            ]}
          />
          <Select
            allowClear
            style={{ width: 160 }}
            placeholder={t("privacy.filter.state")}
            value={c.filters.state}
            onChange={(value) => c.setFilters({ ...c.filters, state: value })}
            options={DSAR_STATES.map((value) => ({ value, label: t(dsarStateLabelKey(value)) }))}
          />
          <Select
            allowClear
            style={{ width: 170 }}
            placeholder={t("privacy.filter.requestType")}
            value={c.filters.requestType}
            onChange={(value) => c.setFilters({ ...c.filters, requestType: value })}
            options={DSAR_REQUEST_TYPES.map((value) => ({
              value,
              label: t(dsarTypeLabelKey(value)),
            }))}
          />
          <Select
            allowClear
            style={{ width: 150 }}
            placeholder={t("privacy.filter.subjectType")}
            value={c.filters.subjectType}
            onChange={(value) => c.setFilters({ ...c.filters, subjectType: value })}
            options={DSAR_SUBJECT_TYPES.map((value) => ({
              value,
              label: t(dsarSubjectLabelKey(value)),
            }))}
          />
          <Input.Search
            allowClear
            style={{ width: 240 }}
            placeholder={t("privacy.filter.keywordPlaceholder")}
            value={c.filters.keyword}
            onChange={(event) => c.setFilters({ ...c.filters, keyword: event.target.value })}
          />
          <Button icon={<ReloadOutlined />} onClick={c.resetFilters}>
            {t("privacy.filter.reset")}
          </Button>
        </Space>

        <Typography.Paragraph type="secondary" className="privacy-filter-hint">
          {t("privacy.filter.clientHint")}
        </Typography.Paragraph>

        {c.activeError ? (
          <QueryErrorResult error={c.activeError} onRetry={c.refetchActive} />
        ) : (
          <Table<DsarRequest>
            rowKey="id"
            size="middle"
            loading={c.loading}
            columns={columns}
            dataSource={c.rows}
            scroll={{ x: 1450 }}
            pagination={
              c.mode === "paged"
                ? {
                    current: c.page,
                    pageSize: c.pageSize,
                    total: c.total,
                    showSizeChanger: true,
                    pageSizeOptions: [10, 20, 50],
                    showTotal: (count) => t("privacy.list.total", { total: count }),
                    onChange: (nextPage, nextPageSize) => {
                      c.setPage(nextPage);
                      c.setPageSize(nextPageSize);
                    },
                  }
                : false
            }
          />
        )}
      </Card>

      <DsarDetailDrawer controller={c} />

      <DsarCreateModal
        open={c.createOpen}
        submitting={c.createMutation.isPending}
        onCancel={() => c.setCreateOpen(false)}
        onSubmit={(input) => c.createMutation.mutateAsync(input)}
      />

      <DsarRejectModal
        open={c.rejectOpen}
        submitting={c.transitionMutation.isPending}
        onCancel={() => c.setRejectOpen(false)}
        onSubmit={c.submitReject}
      />

      <EraseReviewModal
        open={c.eraseOpen}
        submitting={c.eraseMutation.isPending}
        result={c.eraseResult}
        onCancel={c.closeEraseReview}
        onSubmit={c.submitEraseReview}
      />
    </div>
  );
}
