import type { ReactNode } from "react";
import { Alert, Space, Typography } from "antd";
import { LoadingOutlined } from "@ant-design/icons";
import { useTranslation } from "react-i18next";
import type { TestConnectionResult } from "@/shared/api/iam/provider-extended";
import {
  resolveProbePresentation,
  type ProbeAlertState,
} from "@/shared/ui/provider-probe-presentation";

/**
 * DES-016 §14.4 分级结果条。错误文案来自 14 语言 i18n 键；后端 `error`
 * 仅作为脱敏诊断片段以次要样式展示，绝不替代分级文案。状态机与文案映射在
 * `provider-probe-presentation.ts`，便于单测与非组件复用。
 */
export type { ProbeAlertState } from "@/shared/ui/provider-probe-presentation";

function ProbeMeta({ result }: { result: TestConnectionResult }) {
  const { t } = useTranslation("common");
  const parts: ReactNode[] = [];
  if (result.requestId) {
    parts.push(
      <Typography.Text key="request-id" type="secondary" style={{ fontSize: 12 }}>
        {t("provider.probe.requestId", { id: result.requestId })}
      </Typography.Text>,
    );
  }
  if (typeof result.latencyMs === "number" && result.latencyMs > 0) {
    parts.push(
      <Typography.Text key="latency" type="secondary" style={{ fontSize: 12 }}>
        {t("provider.probe.latencyMs", { ms: result.latencyMs })}
      </Typography.Text>,
    );
  }
  if (parts.length === 0) return null;
  return (
    <Space size={8} wrap>
      {parts}
    </Space>
  );
}

export function ProviderProbeAlert({ state }: { state: ProbeAlertState }) {
  const { t } = useTranslation("common");
  const { t: tr } = useTranslation("resource");

  if (state.phase === "idle") {
    return (
      <Alert
        type="info"
        showIcon
        title={tr("provider.testResultEmpty")}
        description={tr("provider.testResultEmptyHint")}
      />
    );
  }

  if (state.phase === "loading") {
    return (
      <Alert
        type="info"
        showIcon
        icon={<LoadingOutlined spin />}
        title={t("provider.probe.testing")}
      />
    );
  }

  if (state.phase === "error") {
    return (
      <Alert
        type="error"
        showIcon
        title={t("provider.testConnectionFailed")}
        description={state.description}
      />
    );
  }

  const { result } = state;
  const presentation = resolveProbePresentation(result, t);
  // 分级描述已说明语义；后端诊断片段只作为次要补充，避免把上游英文 prose
  // 当成主文案（与 server-error 策略一致）。
  const diagnostic =
    result.error && result.error !== presentation.description ? result.error : undefined;

  return (
    <Alert
      type={presentation.tone}
      showIcon
      title={presentation.title}
      description={
        <Space orientation="vertical" size={6} style={{ width: "100%" }}>
          {presentation.description ? <div>{presentation.description}</div> : null}
          {diagnostic ? (
            <Typography.Paragraph
              type="secondary"
              style={{ marginBottom: 0, fontSize: 12, whiteSpace: "pre-wrap" }}
            >
              {diagnostic}
            </Typography.Paragraph>
          ) : null}
          <ProbeMeta result={result} />
        </Space>
      }
    />
  );
}
