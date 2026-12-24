import { Tag } from "antd";
import { useTranslation } from "react-i18next";
import { dsarStateColor, dsarStateLabelKey } from "./dsar-model";

/** Coloured lifecycle tag for the five DSAR states. */
export function DsarStatusTag({ state }: { state: string }) {
  const { t } = useTranslation("common");
  return <Tag color={dsarStateColor(state)}>{t(dsarStateLabelKey(state))}</Tag>;
}
