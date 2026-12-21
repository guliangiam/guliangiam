import { useState } from "react";
import { Alert, App, Button, Space } from "antd";
import {
  ApiOutlined,
  CheckCircleOutlined,
  CloseCircleOutlined,
  MinusCircleOutlined,
} from "@ant-design/icons";
import { useTranslation } from "react-i18next";
import { testProviderConnection } from "@/shared/api/iam/provider-extended";
import { localizedError } from "@/shared/lib/server-error";

type ProbeOutcome = { status: "success" | "failed"; detail?: string };

type TestConnectionButtonProps = {
  providerId: string;
  /** 提供商所属组织：详情级端点要求可信租户，平台管理员必须显式携带。 */
  organizationId?: string;
  disabled?: boolean;
  /**
   * DES-016 §6.4：连接测试分区的四态（未测/测试中/成功/失败）需要就地呈现，
   * 而不是只弹一次 toast。开启后在按钮下方渲染结果条。
   */
  inlineResult?: boolean;
  /** 该类型无连接探针时置灰按钮并给出说明，而不是伪装成功。 */
  unsupportedReason?: string;
};

export function TestConnectionButton({
  providerId,
  organizationId,
  disabled,
  inlineResult = false,
  unsupportedReason,
}: TestConnectionButtonProps) {
  const { t } = useTranslation("common");
  const { t: tr } = useTranslation("resource");
  const { message } = App.useApp();
  const [loading, setLoading] = useState(false);
  const [outcome, setOutcome] = useState<ProbeOutcome | null>(null);

  const handleTest = async () => {
    setLoading(true);
    try {
      const result = await testProviderConnection(providerId, organizationId);
      setOutcome(
        result.connected
          ? { status: "success", detail: result.error }
          : { status: "failed", detail: result.error },
      );
      if (result.connected) {
        message.success({
          content: t("provider.testConnectionSuccess"),
          icon: <CheckCircleOutlined />,
        });
      } else {
        message.error({
          content: result.error || t("provider.testConnectionFailed"),
          icon: <CloseCircleOutlined />,
          duration: 6,
        });
      }
    } catch (err) {
      const detail = localizedError(err, tr, "provider.testConnectionFailed");
      setOutcome({ status: "failed", detail });
      message.error({
        content: detail,
        icon: <CloseCircleOutlined />,
        duration: 6,
      });
    } finally {
      setLoading(false);
    }
  };

  if (unsupportedReason) {
    return (
      <Space orientation="vertical" size={8} style={{ width: "100%" }}>
        <Button icon={<MinusCircleOutlined />} disabled title={unsupportedReason}>
          {t("provider.testConnection")}
        </Button>
        <Alert type="info" showIcon title={unsupportedReason} />
      </Space>
    );
  }

  return (
    <Space orientation="vertical" size={8} style={{ width: "100%" }}>
      <Button
        icon={<ApiOutlined />}
        loading={loading}
        onClick={handleTest}
        disabled={disabled || !providerId}
        title={t("providerTestConnectionProbeNote")}
      >
        {t("provider.testConnection")}
      </Button>
      {inlineResult ? (
        outcome ? (
          <Alert
            showIcon
            type={outcome.status === "success" ? "success" : "error"}
            title={
              outcome.status === "success"
                ? t("provider.testConnectionSuccess")
                : t("provider.testConnectionFailed")
            }
            description={outcome.detail}
          />
        ) : (
          <Alert
            type="info"
            showIcon
            title={tr("provider.testResultEmpty")}
            description={tr("provider.testResultEmptyHint")}
          />
        )
      ) : null}
    </Space>
  );
}
