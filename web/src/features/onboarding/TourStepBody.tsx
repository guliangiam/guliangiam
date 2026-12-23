import { ArrowRightOutlined } from "@ant-design/icons";
import { Button, Space, Spin, Tag, Typography } from "antd";
import { useTranslation } from "react-i18next";
import { useNavigate } from "react-router-dom";

import type { OnboardingStepStatus } from "./useOnboardingProgress";

export interface TourStepBodyProps {
  /** 步骤说明（已翻译的静态键文案）。 */
  body: string;
  /** 真实数据判定的完成状态；不传表示该步骤不展示状态芯片。 */
  status?: OnboardingStepStatus;
  /** 状态芯片开关；无真实判定端点的步骤显式传 false。 */
  showStatus?: boolean;
  /** 深链目标；不传 CTA 时通常表示该步为纯说明或无权限。 */
  ctaTo?: string;
  ctaLabel?: string;
  /** 无权限时的降级说明（如“请联系管理员”），替代可能导向 403 的 CTA。 */
  forbiddenNote?: string;
  footnote?: string;
  onNavigate?: (to: string) => void;
}

function StatusChip({ status }: { status: OnboardingStepStatus | undefined }) {
  const { t } = useTranslation("common");
  if (status === undefined) {
    return <Spin size="small" data-testid="tour-step-loading" aria-label={t("loading")} />;
  }
  if (status === "done") {
    return <Tag color="success">{t("onboarding.statusDone")}</Tag>;
  }
  if (status === "forbidden") {
    return <Tag>{t("onboarding.statusForbidden")}</Tag>;
  }
  return <Tag color="processing">{t("onboarding.statusTodo")}</Tag>;
}

/**
 * 引导步骤内容：说明 + 真实状态芯片 + 深链 CTA + 权限降级。
 * 纯展示/导航组件，数据来自 useOnboardingProgress。
 */
export function TourStepBody({
  body,
  status,
  showStatus = true,
  ctaTo,
  ctaLabel,
  forbiddenNote,
  footnote,
  onNavigate,
}: TourStepBodyProps) {
  const navigate = useNavigate();

  const handleCta = () => {
    if (!ctaTo) return;
    if (onNavigate) onNavigate(ctaTo);
    else navigate(ctaTo);
  };

  const forbidden = status === "forbidden";

  return (
    <Space orientation="vertical" size={12} style={{ width: "100%" }}>
      <Typography.Paragraph style={{ marginBottom: 0 }}>{body}</Typography.Paragraph>
      {showStatus ? (
        <div data-testid="tour-step-status">
          <StatusChip status={status} />
        </div>
      ) : null}
      {forbidden && forbiddenNote ? (
        <Typography.Paragraph type="warning" style={{ marginBottom: 0 }}>
          {forbiddenNote}
        </Typography.Paragraph>
      ) : null}
      {ctaTo && ctaLabel && !forbidden ? (
        <Button type="link" size="small" style={{ paddingInline: 0 }} onClick={handleCta}>
          {ctaLabel}
          <ArrowRightOutlined />
        </Button>
      ) : null}
      {footnote ? (
        <Typography.Paragraph type="secondary" style={{ fontSize: 12, marginBottom: 0 }}>
          {footnote}
        </Typography.Paragraph>
      ) : null}
    </Space>
  );
}
