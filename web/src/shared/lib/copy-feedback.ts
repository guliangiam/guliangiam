import { message } from "antd";
import i18n from "@/shared/i18n";
import { copyText } from "./clipboard";

/**
 * 复制并给出结果反馈的统一入口。
 *
 * 非安全上下文（如 http 内网 IP）下 navigator.clipboard 为 undefined，
 * 直接取属性会在点击瞬间同步抛 TypeError，现象是「点了复制没反应」；
 * 这里把失败收敛成一条手动复制提示，成功文案允许调用方按页面语境覆盖。
 */
export async function copyWithFeedback(text: string, successText?: string): Promise<boolean> {
  if (await copyText(text)) {
    message.success(successText ?? i18n.t("common:copySuccess"));
    return true;
  }
  message.warning(i18n.t("common:clipboardUnavailable"));
  return false;
}
