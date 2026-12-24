import { ClockCircleOutlined } from "@ant-design/icons";
import { Tag, Tooltip } from "antd";
import { memo } from "react";
import { useTranslation } from "react-i18next";

/**
 * Unified capability-maturity vocabulary from the launch design plan
 * (`06-unified-design-plan.md` §12.2; GAP-N-07 / J-32):
 *
 * - `supported`: implemented and verified against the current backend.
 * - `ready_unverified`: configuration/structure exists, live verification pending.
 * - `planning`: target-only; structure or placeholder reserved, not a delivery promise.
 * - `not_integrated`: enum/UI surface exists but no runtime integration backs it.
 *
 * Target-only capabilities (e.g. IM two-step binding) must never be tagged as
 * `supported`. The planning tag carries an explanatory tooltip so the placeholder
 * reads as an explicit status rather than a dead control.
 */
export type CapabilityStatus = "supported" | "ready_unverified" | "planning" | "not_integrated";

const STATUS_COLOR: Record<CapabilityStatus, string> = {
  supported: "success",
  ready_unverified: "warning",
  planning: "default",
  not_integrated: "error",
};

export type CapabilityStatusTagProps = {
  status: CapabilityStatus;
  /** Override the localized status label (rare; prefer i18n resources). */
  label?: string;
  /**
   * Wrap the tag in the explanatory tooltip. Defaults to `true` for
   * {@link CapabilityStatus} `planning`, `false` otherwise.
   */
  showTooltip?: boolean;
};

export const CapabilityStatusTag = memo(function CapabilityStatusTag({
  status,
  label,
  showTooltip,
}: CapabilityStatusTagProps) {
  const { t } = useTranslation("common");
  const text = label ?? t(`capabilityStatus.${status}`);
  const tooltipEnabled = showTooltip ?? status === "planning";

  const tag = (
    <Tag
      color={STATUS_COLOR[status]}
      icon={status === "planning" ? <ClockCircleOutlined /> : undefined}
      data-capability-status={status}
      style={{ marginInlineEnd: 0 }}
    >
      {text}
    </Tag>
  );

  if (!tooltipEnabled) return tag;

  return <Tooltip title={t("capabilityStatus.planningHint")}>{tag}</Tooltip>;
});
