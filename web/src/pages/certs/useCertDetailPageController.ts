import { useEffect } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useNavigate, useParams } from "react-router-dom";
import { useTargetOrganizationId } from "@/shared/hooks/useTargetOrganizationId";
import { useTranslation } from "react-i18next";
import { App, Form } from "antd";
import {
  deleteIamCert,
  exportIamCert,
  getIamCert,
  patchIamCert,
  checkDomainExpiration,
  type IamCertDetail,
} from "@/shared/api/iam";
import { queryKeys } from "@/shared/api/query-keys";
import { useOrganizationNames } from "@/shared/hooks/useResourceNames";
import { usePermissions } from "@/shared/hooks/usePermissions";
import { copyWithFeedback } from "@/shared/lib/copy-feedback";
import { downloadTextFile } from "@/shared/lib/download";
import { localizedError } from "@/shared/lib/server-error";
import { buildCertPatchPayload, type CertPatchFormValues } from "./cert-patch-payload";

export type CertFormValues = CertPatchFormValues;

export function useCertDetailPageController() {
  const { id } = useParams<{ id: string }>();
  const { message } = App.useApp();
  const { t: tc } = useTranslation("common");
  const { t: tr } = useTranslation("resource");
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const organizationId = useTargetOrganizationId();
  const [form] = Form.useForm<CertFormValues>();
  const { nameMap: orgNameMap } = useOrganizationNames();
  const { hasAction } = usePermissions();

  const certType = Form.useWatch("type", form) ?? "JWT";
  const algorithm = Form.useWatch("algorithm", form) ?? "RS256";
  const isSSL = certType === "SSL";
  const isES = algorithm.startsWith("ES");

  const detailQuery = useQuery({
    queryKey: [...queryKeys.certs.detail(id!), organizationId],
    queryFn: () => getIamCert(id!, organizationId),
    enabled: !!id,
  });

  useEffect(() => {
    if (detailQuery.data) {
      const detail = detailQuery.data as IamCertDetail;
      form.setFieldsValue({
        displayName: detail.displayName,
        scope: detail.scope || "JWT",
        type: detail.type || "JWT",
        algorithm: detail.cryptoAlgorithm || "RS256",
        bitSize: detail.bitSize || 2048,
        expireInYears: detail.expireInYears || 1,
        certificate: detail.certificate ?? "",
        // 详情接口不回传私钥原文（只有 privateKeyMasked）：留空 = 保持不变，
        // 提交时空字段省略（后端 *string nil 才不覆盖，空串会清空存量）。
        privateKey: "",
        authorityPublicKey: detail.authorityPublicKey ?? "",
        authorityRootPublicKey: detail.authorityRootPublicKey ?? "",
        acmeIssuer: detail.acmeIssuer ?? "",
        acmeEndpoint: detail.acmeEndpoint ?? "",
        provider: detail.provider ?? "",
        account: detail.account ?? "",
        accessKey: detail.accessKey ?? "",
        accessSecret: "",
      });
    }
  }, [detailQuery.data, form]);

  const updateMutation = useMutation({
    mutationFn: async (values: CertFormValues) => {
      if (!detailQuery.data) throw new Error(tc("detailNotLoaded"));
      const patch = buildCertPatchPayload(values, detailQuery.data.revision);
      return patchIamCert(detailQuery.data.id, patch, detailQuery.data.organizationId);
    },
    onSuccess: () => {
      message.success(tc("updateSuccess"));
      void queryClient.invalidateQueries({ queryKey: ["certs"] });
    },
    onError: (error) => {
      message.error(localizedError(error, tc, "error"));
    },
  });

  const deleteMutation = useMutation({
    mutationFn: async () => {
      if (!detailQuery.data) throw new Error(tc("detailNotLoaded"));
      return deleteIamCert(detailQuery.data.id, detailQuery.data.organizationId);
    },
    onSuccess: () => {
      message.success(tc("deleteSuccess"));
      void queryClient.invalidateQueries({ queryKey: ["certs"] });
      navigate("/certs");
    },
    onError: (error) => {
      message.error(localizedError(error, tc, "error"));
    },
  });

  const checkDomainMutation = useMutation({
    mutationFn: async () => {
      if (!detailQuery.data) throw new Error(tc("detailNotLoaded"));
      return checkDomainExpiration(detailQuery.data.id, detailQuery.data.organizationId);
    },
    onSuccess: () => {
      message.success(tc("domainExpireChecked"));
      void queryClient.invalidateQueries({ queryKey: ["certs"] });
    },
    onError: (error) => {
      message.error(localizedError(error, tc, "error"));
    },
  });

  // 私钥原文只经 certs:export 权限点的导出端点获取（列表/详情读模型永不含私钥）。
  const exportMutation = useMutation({
    mutationFn: async () => {
      if (!detailQuery.data) throw new Error(tc("detailNotLoaded"));
      return exportIamCert(detailQuery.data.id, detailQuery.data.organizationId);
    },
    onError: (error) => {
      message.error(localizedError(error, tc, "exportFailed"));
    },
  });

  const handleCopy = (text: string) => {
    void copyWithFeedback(text);
  };

  const handleCopyPrivateKey = async () => {
    const exported = await exportMutation.mutateAsync();
    await copyWithFeedback(exported.privateKey);
  };

  const handleDownloadPrivateKey = async () => {
    const exported = await exportMutation.mutateAsync();
    downloadTextFile(
      `${exported.name || detailQuery.data?.name || "cert"}.key`,
      exported.privateKey,
    );
  };

  const detail = detailQuery.data as IamCertDetail;
  const certValue = form.getFieldValue("certificate") ?? detail?.certificate ?? "";

  return {
    id,
    tc,
    tr,
    navigate,
    form,
    orgNameMap,
    isSSL,
    isES,
    detail,
    certValue,
    canExport: hasAction("cert:export"),
    // Queries
    detailQuery,
    // Mutations
    updateMutation,
    deleteMutation,
    checkDomainMutation,
    exportMutation,
    // Handlers
    handleCopy,
    handleCopyPrivateKey,
    handleDownloadPrivateKey,
  };
}
