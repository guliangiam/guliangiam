import { useEffect, useRef, useState } from "react";
import { Alert, App, Button, Space } from "antd";
import {
  ApiOutlined,
  CheckCircleOutlined,
  CloseCircleOutlined,
  MinusCircleOutlined,
} from "@ant-design/icons";
import { useTranslation } from "react-i18next";
import {
  testProviderConnection,
  type TestConnectionResult,
} from "@/shared/api/iam/provider-extended";
import { localizedError } from "@/shared/lib/server-error";
import { ProviderProbeAlert } from "@/shared/ui/ProviderProbeAlert";
import { probeResultTitle, type ProbeAlertState } from "@/shared/ui/provider-probe-presentation";

type TestConnectionButtonProps = {
  /** 已保存 Provider ID；使用默认探针时必填。自定义 `probe`（未保存表单）可省略。 */
  providerId?: string;
  /** 提供商所属组织：详情级端点要求可信租户，平台管理员必须显式携带。 */
  organizationId?: string;
  disabled?: boolean;
  /**
   * DES-016 §6.4：连接测试分区的状态需要就地呈现，而不是只弹一次 toast。
   * 开启后在按钮下方渲染分级结果条（六态）。
   */
  inlineResult?: boolean;
  /** 该类型无连接探针时置灰按钮并给出说明，而不是伪装成功。 */
  unsupportedReason?: string;
  /**
   * 自定义探针（DES-016 §14.1 集合级临时端点）：表单在保存前用当前 store
   * 构造请求体。省略时调用已保存 Provider 的 `/{id}/test-connection`。
   */
  probe?: () => Promise<TestConnectionResult>;
  /** 覆盖按钮文案（例如未保存表单的「测试当前表单配置」）。 */
  buttonLabel?: string;
  /** 覆盖按钮 hover 提示。 */
  buttonTitle?: string;
  /**
   * 挂载后自动发起一次探测（列表行「测试连接」弹窗打开即测）。
   * 配合 `destroyOnHidden` 可保证每次打开都是全新探测。
   */
  autoStart?: boolean;
};

export function TestConnectionButton({
  providerId,
  organizationId,
  disabled,
  inlineResult = false,
  unsupportedReason,
  probe,
  buttonLabel,
  buttonTitle,
  autoStart = false,
}: TestConnectionButtonProps) {
  const { t } = useTranslation("common");
  const { t: tr } = useTranslation("resource");
  const { message } = App.useApp();
  const [loading, setLoading] = useState(false);
  const [view, setView] = useState<ProbeAlertState>({ phase: "idle" });
  // 卸载后不再写入状态；序列号让旧请求的迟到响应不能覆盖新结果。
  const mountedRef = useRef(true);
  const sequenceRef = useRef(0);
  const inFlightRef = useRef(false);

  useEffect(
    () => () => {
      mountedRef.current = false;
      sequenceRef.current += 1;
    },
    [],
  );

  const handleTest = async () => {
    if (inFlightRef.current) return;
    if (!probe && !providerId) return;
    inFlightRef.current = true;
    const sequence = ++sequenceRef.current;
    setLoading(true);
    setView({ phase: "loading" });
    try {
      const result = probe
        ? await probe()
        : await testProviderConnection(providerId as string, organizationId);
      if (!mountedRef.current || sequence !== sequenceRef.current) return;
      setView({ phase: "result", result });
      if (result.connected) {
        message.success({
          content: t("provider.testConnectionSuccess"),
          icon: <CheckCircleOutlined />,
        });
      } else {
        message.error({
          content: probeResultTitle(result, t),
          icon: <CloseCircleOutlined />,
          duration: 6,
        });
      }
    } catch (err) {
      if (!mountedRef.current || sequence !== sequenceRef.current) return;
      const detail = localizedError(err, tr, "provider.testConnectionFailed");
      setView({ phase: "error", description: detail });
      message.error({
        content: detail,
        icon: <CloseCircleOutlined />,
        duration: 6,
      });
    } finally {
      inFlightRef.current = false;
      if (mountedRef.current && sequence === sequenceRef.current) setLoading(false);
    }
  };

  // 列表弹窗打开即测：仅在挂载时触发一次；in-flight 守卫同时防止重复请求。
  // 用 macrotask 延迟，避免在 effect 内同步 setState（react-hooks/set-state-in-effect）。
  useEffect(() => {
    if (!autoStart) return undefined;
    const timer = window.setTimeout(() => void handleTest(), 0);
    return () => window.clearTimeout(timer);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  if (unsupportedReason) {
    return (
      <Space orientation="vertical" size={8} style={{ width: "100%" }}>
        <Button icon={<MinusCircleOutlined />} disabled title={unsupportedReason}>
          {buttonLabel ?? t("provider.testConnection")}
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
        disabled={disabled || (!probe && !providerId)}
        title={buttonTitle ?? t("providerTestConnectionProbeNote")}
      >
        {buttonLabel ?? t("provider.testConnection")}
      </Button>
      {inlineResult ? <ProviderProbeAlert state={view} /> : null}
    </Space>
  );
}
