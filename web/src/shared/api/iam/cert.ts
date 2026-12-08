import {
  iamList,
  iamGet,
  iamCreate,
  iamPatch,
  iamDelete,
  iamPostRaw,
  type IamListParams,
  iamListWithPagination,
  withOrgQuery,
} from "./client";
import {
  CERTS,
  CERT_BY_ID,
  CERT_EXPORT_BY_ID,
  CERT_CHECK_DOMAIN_EXPIRATION,
  CERT_UPDATE_DOMAIN_EXPIRE,
} from "@/shared/api/paths";
import { captureError } from "@/shared/lib/sentry";

// ─────────────────────────────────────────────
// Certs
// ─────────────────────────────────────────────
// Mirrors `appcerts.CertListItem`. The console used to declare `issuer`,
// `algorithm`, `isEnabled` and `expiresAt` — none of which the server sends. A
// column bound to a field the server never sends renders blank, or worse, a
// fallback that reads as real data (`isEnabled` undefined rendered every
// certificate as "disabled").
export type IamCertItem = {
  id: string;
  organizationId: string;
  name: string;
  displayName: string;
  scope: string;
  type: string;
  cryptoAlgorithm: string;
  bitSize: number;
  expireInYears: number;
  expireTime?: string;
  provider?: string;
  createdAt: string;
  updatedAt: string;
  revision: number;
};
export type IamCertDetail = IamCertItem & {
  certificate?: string;
  // 后端读模型只回 privateKeySet/privateKeyMasked，永不回私钥原文；
  // 完整 PEM 仅经 certs:export 权限点的导出端点获取（BE 镜像 dto.go CertDetail）。
  privateKeySet: boolean;
  privateKeyMasked?: string;
  accessSecretSet: boolean;
  accessSecretMasked?: string;
  account?: string;
  accessKey?: string;
  authorityPublicKey?: string;
  authorityRootPublicKey?: string;
  acmeIssuer?: string;
  acmeEndpoint?: string;
  domain?: string[];
  domainExpireTime?: string;
  revision: number;
};
export type IamCertExport = {
  name: string;
  certificate: string;
  privateKey: string;
};
export type IamCreateCertPayload = {
  organizationId: string;
  name: string;
  displayName: string;
  type: string;
  cryptoAlgorithm: string;
  certificate?: string;
  privateKey?: string;
  scope?: string;
  bitSize?: number;
  expireInYears?: number;
  generate?: boolean;
  authorityPublicKey?: string;
  authorityRootPublicKey?: string;
  acmeIssuer?: string;
  acmeEndpoint?: string;
  provider?: string;
  account?: string;
  accessKey?: string;
  accessSecret?: string;
  domain?: string[];
};
export type IamPatchCertPayload = {
  type?: string;
  cryptoAlgorithm?: string;
  displayName?: string;
  certificate?: string;
  privateKey?: string;
  scope?: string;
  bitSize?: number;
  expireInYears?: number;
  authorityPublicKey?: string;
  authorityRootPublicKey?: string;
  acmeIssuer?: string;
  acmeEndpoint?: string;
  provider?: string;
  account?: string;
  accessKey?: string;
  accessSecret?: string;
  revision: number;
};

export const getIamCerts = (params?: IamListParams) => iamList<IamCertItem>(CERTS, params);
export const getIamCertsPaginated = (params?: IamListParams) =>
  iamListWithPagination<IamCertItem>(CERTS, params);
export const getIamCert = (id: string, organizationId?: string) =>
  iamGet<IamCertDetail>(withOrgQuery(CERT_BY_ID(id), organizationId));
export const createIamCert = (p: IamCreateCertPayload) => iamCreate(CERTS, p);
export const patchIamCert = (id: string, p: IamPatchCertPayload, organizationId?: string) =>
  iamPatch(withOrgQuery(CERT_BY_ID(id), organizationId), p);
export const deleteIamCert = (id: string, organizationId?: string) =>
  iamDelete(withOrgQuery(CERT_BY_ID(id), organizationId));

/** Full PEM material (certificate + private key). Requires the cert:export permission. */
export const exportIamCert = (id: string, organizationId?: string) =>
  iamGet<IamCertExport>(withOrgQuery(CERT_EXPORT_BY_ID(id), organizationId));

/** Check and update domain expiration time for an SSL certificate. */
export const checkDomainExpire = (id: string, domainExpireTime: string) =>
  iamPostRaw(`${CERT_UPDATE_DOMAIN_EXPIRE(id)}`, { domainExpireTime });

/** Check domain expiration for a certificate by parsing its NotAfter. */
export const checkDomainExpiration = (id: string, organizationId?: string) =>
  iamPostRaw(withOrgQuery(CERT_CHECK_DOMAIN_EXPIRATION(id), organizationId));

export async function getCertOptions(): Promise<{ label: string; value: string }[]> {
  try {
    // Must stay <= platformpagination.MaxPageSize (100); a larger pageSize is
    // rejected with 422 rather than truncated.
    const certs = await getIamCerts({ pageSize: 100 });
    return (certs ?? []).map((c) => ({
      label: c.displayName || c.name,
      value: c.id,
    }));
  } catch (error) {
    captureError(error, { context: "getCertOptions" });
    return [];
  }
}
