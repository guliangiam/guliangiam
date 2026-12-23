import { Alert, Button, Descriptions, Drawer, Space, Spin, Tag, Tooltip } from "antd";
import { DownloadOutlined, SafetyOutlined } from "@ant-design/icons";
import { useTranslation } from "react-i18next";
import { PermissionGuard } from "@/shared/ui/PermissionGuard";
import type { DsarState } from "@/shared/api/privacy";
import type { DsarConsoleController } from "./useDsarConsoleController";
import { DsarStatusTag } from "./DsarStatusTag";
import {
  canExportDsar,
  canReviewErasure,
  coolingRemainingMs,
  dsarSubjectLabelKey,
  dsarTypeLabelKey,
  formatDateTime,
  isCoolingOpen,
  isDsarOverdue,
  transitionOptions,
  type TransitionBlockReason,
} from "./dsar-model";

const TARGET_LABEL_KEYS: Record<DsarState, string> = {
  received: "privacy.transition.toReceived",
  verifying: "privacy.transition.toVerifying",
  in_progress: "privacy.transition.toInProgress",
  fulfilled: "privacy.transition.fulfill",
  rejected: "privacy.transition.reject",
};

const BLOCK_REASON_KEYS: Record<TransitionBlockReason, string> = {
  terminal: "privacy.transition.block.terminal",
  illegal: "privacy.transition.block.illegal",
  eraseOnly: "privacy.transition.block.eraseOnly",
  coolingEnded: "privacy.transition.block.coolingEnded",
  coolingOpen: "privacy.transition.block.coolingOpen",
};

function formatRemaining(ms: number): string {
  const days = Math.floor(ms / (24 * 60 * 60 * 1000));
  const hours = Math.floor((ms % (24 * 60 * 60 * 1000)) / (60 * 60 * 1000));
  return `${days}d ${hours}h`;
}

export function DsarDetailDrawer({ controller }: { controller: DsarConsoleController }) {
  const { t } = useTranslation("common");
  const dsar = controller.detail;
  const coolingOpen = dsar ? isCoolingOpen(dsar) : false;
  const remainingMs = dsar ? coolingRemainingMs(dsar) : 0;
  const overdue = dsar ? isDsarOverdue(dsar) : false;

  return (
    <Drawer
      title={t("privacy.detail.title")}
      size="min(600px, 100vw)"
      open={controller.detailOpen}
      onClose={controller.closeDetail}
      destroyOnHidden
    >
      <Spin spinning={controller.detailLoading}>
        {dsar ? (
          <div className="privacy-detail">
            {dsar.state === "rejected" && dsar.rejectionReason ? (
              <Alert
                type="error"
                showIcon
                className="privacy-detail-alert"
                title={t("privacy.detail.rejectionReason")}
                description={dsar.rejectionReason}
              />
            ) : null}

            {dsar.requestType === "erase" && dsar.state === "in_progress" && dsar.coolingUntil ? (
              <Alert
                type={coolingOpen ? "info" : "warning"}
                showIcon
                className="privacy-detail-alert"
                title={
                  coolingOpen
                    ? t("privacy.detail.coolingOpenHint", {
                        until: formatDateTime(dsar.coolingUntil),
                        remaining: formatRemaining(remainingMs),
                      })
                    : t("privacy.detail.coolingEndedHint", {
                        until: formatDateTime(dsar.coolingUntil),
                      })
                }
              />
            ) : null}

            <Descriptions bordered size="small" column={1} className="privacy-detail-descriptions">
              <Descriptions.Item label={t("privacy.detail.id")}>{dsar.id}</Descriptions.Item>
              <Descriptions.Item label={t("privacy.detail.subject")}>
                <Space size={8}>
                  <Tag>{t(dsarSubjectLabelKey(dsar.subjectType))}</Tag>
                  <span>{dsar.subjectId}</span>
                </Space>
              </Descriptions.Item>
              <Descriptions.Item label={t("privacy.detail.requestType")}>
                {t(dsarTypeLabelKey(dsar.requestType))}
              </Descriptions.Item>
              <Descriptions.Item label={t("privacy.detail.state")}>
                <Space size={8}>
                  <DsarStatusTag state={dsar.state} />
                  {overdue ? <Tag color="red">{t("privacy.detail.overdue")}</Tag> : null}
                </Space>
              </Descriptions.Item>
              <Descriptions.Item label={t("privacy.detail.slaDueAt")}>
                {formatDateTime(dsar.slaDueAt)}
              </Descriptions.Item>
              <Descriptions.Item label={t("privacy.detail.coolingUntil")}>
                {formatDateTime(dsar.coolingUntil)}
              </Descriptions.Item>
              <Descriptions.Item label={t("privacy.detail.revision")}>
                {dsar.revision}
              </Descriptions.Item>
              <Descriptions.Item label={t("privacy.detail.createdBy")}>
                {dsar.createdBy || "-"}
              </Descriptions.Item>
              <Descriptions.Item label={t("privacy.detail.createdAt")}>
                {formatDateTime(dsar.createdAt)}
              </Descriptions.Item>
              <Descriptions.Item label={t("privacy.detail.updatedAt")}>
                {formatDateTime(dsar.updatedAt)}
              </Descriptions.Item>
              <Descriptions.Item label={t("privacy.detail.closedAt")}>
                {formatDateTime(dsar.closedAt)}
              </Descriptions.Item>
              <Descriptions.Item label={t("privacy.detail.organizationId")}>
                {dsar.organizationId}
              </Descriptions.Item>
            </Descriptions>

            <div className="privacy-detail-actions">
              <PermissionGuard action="privacy:write" resource="privacy" fallback={null}>
                <Space wrap>
                  {transitionOptions(dsar).map((option) => {
                    const isReject = option.target === "rejected";
                    const button = (
                      <Button
                        type={isReject ? "default" : "primary"}
                        danger={isReject}
                        disabled={!option.gate.allowed || controller.transitionMutation.isPending}
                        onClick={() => {
                          if (isReject) {
                            controller.setRejectOpen(true);
                          } else {
                            controller.submitTransition(dsar, option.target);
                          }
                        }}
                      >
                        {t(TARGET_LABEL_KEYS[option.target])}
                      </Button>
                    );
                    return option.gate.allowed ? (
                      <span key={option.target}>{button}</span>
                    ) : (
                      <Tooltip
                        key={option.target}
                        title={
                          option.gate.reason ? t(BLOCK_REASON_KEYS[option.gate.reason]) : undefined
                        }
                      >
                        <span>{button}</span>
                      </Tooltip>
                    );
                  })}
                </Space>
              </PermissionGuard>

              {canExportDsar(dsar) ? (
                <PermissionGuard action="privacy:read" resource="privacy" fallback={null}>
                  <Button
                    icon={<DownloadOutlined />}
                    loading={controller.exportMutation.isPending}
                    onClick={() => controller.exportDsar(dsar)}
                  >
                    {t("privacy.detail.export")}
                  </Button>
                </PermissionGuard>
              ) : null}

              {canReviewErasure(dsar) ? (
                <PermissionGuard action="privacy:erase" resource="privacy" fallback={null}>
                  <Button
                    type="dashed"
                    icon={<SafetyOutlined />}
                    onClick={controller.openEraseReview}
                  >
                    {t("privacy.detail.eraseReview")}
                  </Button>
                </PermissionGuard>
              ) : null}
            </div>
          </div>
        ) : (
          !controller.detailLoading && <span>{t("privacy.detail.notFound")}</span>
        )}
      </Spin>
    </Drawer>
  );
}
