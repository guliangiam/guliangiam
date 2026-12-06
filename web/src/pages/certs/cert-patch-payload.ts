import type { IamPatchCertPayload } from "@/shared/api/iam";

/** Editable certificate fields; privateKey/accessSecret are write-only credentials. */
export type CertPatchFormValues = {
  displayName: string;
  scope: string;
  type: string;
  algorithm: string;
  bitSize: number;
  expireInYears: number;
  certificate: string;
  privateKey: string;
  authorityPublicKey: string;
  authorityRootPublicKey: string;
  acmeIssuer: string;
  acmeEndpoint: string;
  provider: string;
  account: string;
  accessKey: string;
  accessSecret: string;
};

/**
 * Build a PATCH that distinguishes credentials from ordinary nullable text.
 *
 * `privateKey` and `accessSecret` are omitted when blank because their read
 * models only expose masked projections; empty string would clear the stored
 * secret. Every other string is sent as-is (including ""), because PATCH uses
 * non-nil pointers as replacement values and the form must be able to clear
 * optional ACME/provider/authority fields.
 */
export function buildCertPatchPayload(
  values: CertPatchFormValues,
  revision: number,
): IamPatchCertPayload {
  const payload: IamPatchCertPayload = {
    revision,
    displayName: values.displayName,
    scope: values.scope,
    type: values.type,
    cryptoAlgorithm: values.algorithm,
    bitSize: values.bitSize,
    expireInYears: values.expireInYears,
    certificate: values.certificate,
    authorityPublicKey: values.authorityPublicKey,
    authorityRootPublicKey: values.authorityRootPublicKey,
    acmeIssuer: values.acmeIssuer,
    acmeEndpoint: values.acmeEndpoint,
    provider: values.provider,
    account: values.account,
    accessKey: values.accessKey,
  };
  if (values.privateKey?.trim()) payload.privateKey = values.privateKey;
  if (values.accessSecret?.trim()) payload.accessSecret = values.accessSecret;
  return payload;
}
