import { useEffect } from "react";
import dayjs from "dayjs";
import { App, Form } from "antd";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useNavigate, useParams } from "react-router-dom";
import { useTargetOrganizationId } from "@/shared/hooks/useTargetOrganizationId";
import { useTranslation } from "react-i18next";
import { deleteIamKey, exportIamKey, getIamKey, patchIamKey } from "@/shared/api/iam";
import { useOrganizationNames } from "@/shared/hooks/useResourceNames";
import { usePermissions } from "@/shared/hooks/usePermissions";
import { queryKeys } from "@/shared/api/query-keys";
import { copyWithFeedback } from "@/shared/lib/copy-feedback";
import { downloadTextFile } from "@/shared/lib/download";
import { localizedError } from "@/shared/lib/server-error";
import { buildKeyPatchPayload, type KeyFormValues } from "./key-patch-payload";

export type { KeyFormValues };

export const KEY_TYPE_OPTIONS = [
  { label: "Organization", value: "Organization" },
  { label: "Application", value: "Application" },
  { label: "User", value: "User" },
  { label: "General", value: "General" },
  { label: "Prometheus", value: "Prometheus" },
];

/** 与后端生成器/校验接受的算法标识集合一致（internal/platform/crypto/keygen.go SigningAlgorithmVocabulary）；
 *  AES 等对称名不在其中：keys 记录只承载签名密钥对，algorithm 决定 JWKS 发布口径。 */
export const KEY_ALGORITHM_OPTIONS = [
  { label: "RS256", value: "RS256" },
  { label: "RS384", value: "RS384" },
  { label: "RS512", value: "RS512" },
  { label: "PS256", value: "PS256" },
  { label: "PS384", value: "PS384" },
  { label: "PS512", value: "PS512" },
  { label: "ES256", value: "ES256" },
  { label: "ES384", value: "ES384" },
  { label: "ES512", value: "ES512" },
  { label: "RSA", value: "RSA" },
  { label: "ECDSA", value: "ECDSA" },
];

/** 与后端 PatchKeyRequest 完全一致的字段集合（定义见 key-patch-payload.ts）。 */

export function useKeyDetailPageController() {
  const { id } = useParams<{ id: string }>();
  const { message } = App.useApp();
  const { t: tc } = useTranslation("common");
  const { t: tr } = useTranslation("resource");
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const organizationId = useTargetOrganizationId();
  const [form] = Form.useForm<KeyFormValues>();
  const { nameMap: orgNameMap } = useOrganizationNames();
  const { hasAction } = usePermissions();

  const detailQuery = useQuery({
    queryKey: [...queryKeys.keys.detail(id!), organizationId],
    queryFn: () => getIamKey(id!, organizationId),
    enabled: !!id,
  });

  useEffect(() => {
    if (detailQuery.data) {
      const detail = detailQuery.data;
      form.setFieldsValue({
        keyType: detail.keyType,
        algorithm: detail.algorithm ?? "",
        publicKey: detail.publicKey ?? "",
        // 详情接口不回传私钥：留空表示“保持不变”，提交时省略该字段（BE-B-6）。
        privateKey: "",
        displayName: detail.displayName,
        expiresAt: detail.expiresAt ? dayjs(detail.expiresAt) : null,
        isEnabled: detail.isEnabled,
      });
    }
  }, [detailQuery.data, form]);

  const updateMutation = useMutation({
    mutationFn: async (values: KeyFormValues) => {
      if (!detailQuery.data) throw new Error(tc("detailNotLoaded"));
      return patchIamKey(
        detailQuery.data.id,
        buildKeyPatchPayload(values, detailQuery.data.revision),
        detailQuery.data.organizationId,
      );
    },
    onSuccess: () => {
      message.success(tc("updateSuccess"));
      void queryClient.invalidateQueries({ queryKey: ["keys"] });
    },
  });

  const deleteMutation = useMutation({
    mutationFn: async () => {
      if (!detailQuery.data) throw new Error(tc("detailNotLoaded"));
      return deleteIamKey(detailQuery.data.id, detailQuery.data.organizationId);
    },
    onSuccess: () => {
      message.success(tc("deleteSuccess"));
      void queryClient.invalidateQueries({ queryKey: ["keys"] });
      navigate("/keys");
    },
    onError: (error) => {
      message.error(localizedError(error, tc, "error"));
    },
  });

  // 私钥原文只存在于导出端点（keys:export）：详情读模型不回传私钥。
  const exportMutation = useMutation({
    mutationFn: async () => {
      if (!detailQuery.data) throw new Error(tc("detailNotLoaded"));
      return exportIamKey(detailQuery.data.id, detailQuery.data.organizationId);
    },
    onError: (error) => {
      message.error(localizedError(error, tc, "exportFailed"));
    },
  });

  const handleCopyPrivateKey = async () => {
    const exported = await exportMutation.mutateAsync();
    await copyWithFeedback(exported.privateKey);
  };

  const handleDownloadPrivateKey = async () => {
    const exported = await exportMutation.mutateAsync();
    downloadTextFile(
      `${exported.name || detailQuery.data?.name || "key"}.key`,
      exported.privateKey,
    );
  };

  return {
    id,
    tc,
    tr,
    navigate,
    form,
    orgNameMap,
    detailQuery,
    updateMutation,
    deleteMutation,
    exportMutation,
    canExport: hasAction("key:export"),
    handleCopyPrivateKey,
    handleDownloadPrivateKey,
  };
}
