import { App, Form } from "antd";
import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import { useNavigate, useParams } from "react-router-dom";
import { useTranslation } from "react-i18next";
import { useSessionStore } from "@/features/session/session-store";
import {
  getGatewaySites,
  getGatewaySite,
  updateGatewaySite,
  deleteGatewaySite,
  provisionSiteCert,
  renewSiteCert,
  getSiteCertStatus,
  checkSiteHealth,
  getSiteHealth,
} from "@/shared/api/iam/gateway";
import { useOrganizationNames } from "@/shared/hooks/useResourceNames";
import { useTargetOrganizationId } from "@/shared/hooks/useTargetOrganizationId";
import { localizedError } from "@/shared/lib/server-error";
import type { GatewaySiteDetail } from "@/shared/api/iam/gateway";

export type SiteFormValues = {
  name: string;
  host: string;
  status: string;
  sslMode?: string;
  forceHttps?: boolean;
  enableHealthCheck?: boolean;
  healthCheckInterval?: number;
  enableAlert?: boolean;
  alertInterval?: number;
  alertTryTimes?: number;
};

export function useSiteDetailPageController() {
  const { organizationName, siteName } = useParams();
  const account = useSessionStore((state) => state.account);
  const { message } = App.useApp();
  const { t: tc } = useTranslation("common");
  const { t: tr } = useTranslation("resource");
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const [form] = Form.useForm<SiteFormValues>();
  const { nameMap: orgNameMap } = useOrganizationNames();
  const orgIdFromQuery = useTargetOrganizationId();
  // Name routes carry the organization id as `organizationName`; the query
  // parameter is retained for links generated outside the list page.
  const targetOrganizationId = orgIdFromQuery ?? organizationName;

  const listQuery = useQuery({
    queryKey: ["gateway-sites", "auth", targetOrganizationId],
    queryFn: () => getGatewaySites(targetOrganizationId),
    enabled: account !== null && !!targetOrganizationId,
  });

  const matchedSite = listQuery.data?.find(
    (s) => s.organizationId === organizationName && s.name === siteName,
  );

  const detailQuery = useQuery({
    queryKey: ["gateway-site", "auth", "detail", matchedSite?.id],
    queryFn: () => getGatewaySite(matchedSite!.id, matchedSite!.organizationId),
    enabled: !!matchedSite?.id,
  });

  const site = detailQuery.data;
  const siteId = matchedSite?.id ?? "";

  const certQuery = useQuery({
    queryKey: ["site-cert", siteId, matchedSite?.organizationId],
    queryFn: () => getSiteCertStatus(siteId, matchedSite?.organizationId),
    enabled: !!siteId,
  });

  const healthQuery = useQuery({
    queryKey: ["site-health", siteId, matchedSite?.organizationId],
    queryFn: () => getSiteHealth(siteId, matchedSite?.organizationId),
    enabled: !!siteId,
  });

  const updateMutation = useMutation({
    mutationFn: async (values: SiteFormValues) => {
      const current = site!;
      // 后端 UpdateSite 为全量替换：未随表单提交的字段（证书绑定、告警渠道、
      // metadata）必须回传当前值，否则任意保存都会清空它们。
      return updateGatewaySite(
        matchedSite!.id,
        {
          name: values.name,
          host: values.host,
          status: values.status,
          sslMode: values.sslMode ?? current.sslMode,
          certId: current.certId,
          forceHttps: values.forceHttps ?? current.forceHttps,
          enableHealthCheck: values.enableHealthCheck ?? current.enableHealthCheck,
          healthCheckInterval: values.healthCheckInterval ?? current.healthCheckInterval,
          enableAlert: values.enableAlert ?? current.enableAlert,
          alertInterval: values.alertInterval ?? current.alertInterval,
          alertTryTimes: values.alertTryTimes ?? current.alertTryTimes,
          alertProviderIds: current.alertProviderIds,
          metadata: current.metadata ?? undefined,
          revision: current.revision,
        },
        current.organizationId,
      );
    },
    onSuccess: (_result, values) => {
      message.success(tc("updateSuccess"));
      const renamed = values.name !== siteName;
      if (renamed) {
        // Name-addressed route: seed the new name before invalidation refetches
        // the list, otherwise the old URL cannot resolve while the query is stale.
        queryClient.setQueryData<GatewaySiteDetail[]>(
          ["gateway-sites", "auth", targetOrganizationId],
          (prev) => prev?.map((s) => (s.id === siteId ? { ...s, name: values.name } : s)),
        );
      }
      queryClient.invalidateQueries({ queryKey: ["gateway-sites"] });
      // 详情键是单数 ["gateway-site",…]，不失效它 revision 陈旧 → 二次保存 409。
      queryClient.invalidateQueries({ queryKey: ["gateway-site"] });
      if (renamed) {
        navigate(`/sites/${organizationName}/${encodeURIComponent(values.name)}`, {
          replace: true,
        });
      }
    },
  });

  const deleteMutation = useMutation({
    mutationFn: () => deleteGatewaySite(matchedSite!.id, matchedSite!.organizationId),
    onSuccess: () => {
      message.success(tc("deleteSuccess"));
      queryClient.invalidateQueries({ queryKey: ["gateway-sites"] });
      navigate("/sites");
    },
    onError: (error) => {
      message.error(localizedError(error, tc, "error"));
    },
  });

  const provisionCertMutation = useMutation({
    mutationFn: () => provisionSiteCert(siteId, matchedSite?.organizationId),
    onSuccess: () => {
      message.success(tr("site.certProvisioned", "Certificate provisioned"));
      queryClient.invalidateQueries({ queryKey: ["site-cert", siteId] });
    },
    onError: (error) => {
      message.error(localizedError(error, tc, "error"));
    },
  });

  const renewCertMutation = useMutation({
    mutationFn: () => renewSiteCert(siteId, matchedSite?.organizationId),
    onSuccess: () => {
      message.success(tr("site.certRenewed", "Certificate renewed"));
      queryClient.invalidateQueries({ queryKey: ["site-cert", siteId] });
    },
    onError: (error) => {
      message.error(localizedError(error, tc, "error"));
    },
  });

  const checkHealthMutation = useMutation({
    mutationFn: () => checkSiteHealth(siteId, matchedSite?.organizationId),
    onSuccess: () => {
      message.success(tr("site.healthChecked", "Health check completed"));
      queryClient.invalidateQueries({ queryKey: ["site-health", siteId] });
    },
    onError: (error) => {
      message.error(localizedError(error, tc, "error"));
    },
  });

  return {
    tc,
    tr,
    navigate,
    form,
    orgNameMap,
    listQuery,
    detailQuery,
    certQuery,
    healthQuery,
    site,
    siteId,
    matchedSite,
    updateMutation,
    deleteMutation,
    provisionCertMutation,
    renewCertMutation,
    checkHealthMutation,
  };
}
