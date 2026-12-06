import {
  iamList,
  iamGet,
  iamCreate,
  iamPatch,
  iamDelete,
  type IamListParams,
  iamListWithPagination,
  withOrgQuery,
} from "./client";
import { KEYS, KEY_BY_ID, KEY_EXPORT_BY_ID } from "@/shared/api/paths";

// ─────────────────────────────────────────────
// Keys
// ─────────────────────────────────────────────
/** 与 domain/keys.Key 一致（后端只有这一组字段，无 certId/application/user/state）。 */
export type IamKeyItem = {
  id: string;
  organizationId: string;
  name: string;
  displayName: string;
  keyType: string;
  algorithm: string;
  publicKey: string;
  // 后端读模型不回传私钥（仅创建时写入）；PATCH 留空省略 = 保持不变。
  expiresAt?: string;
  isEnabled: boolean;
  createdAt: string;
  updatedAt: string;
};
export type IamKeyDetail = IamKeyItem & {
  revision: number;
};
export type IamKeyExport = {
  name: string;
  publicKey: string;
  privateKey: string;
};
export type IamCreateKeyPayload = {
  organizationId: string;
  name: string;
  displayName: string;
  keyType: string;
  publicKey?: string;
  privateKey?: string;
  algorithm?: string;
  bitSize?: number;
  generate?: boolean;
  expiresAt?: string;
  isEnabled: boolean;
};
export type IamPatchKeyPayload = {
  displayName?: string;
  publicKey?: string;
  privateKey?: string;
  algorithm?: string;
  expiresAt?: string;
  isEnabled?: boolean;
  revision: number;
};

export const getIamKeys = (params?: IamListParams) => iamList<IamKeyItem>(KEYS, params);
export const getIamKeysPaginated = (params?: IamListParams) =>
  iamListWithPagination<IamKeyItem>(KEYS, params);
export const getIamKey = (id: string, organizationId?: string) =>
  iamGet<IamKeyDetail>(withOrgQuery(KEY_BY_ID(id), organizationId));
export const createIamKey = (p: IamCreateKeyPayload) => iamCreate(KEYS, p);
export const patchIamKey = (id: string, p: IamPatchKeyPayload, organizationId?: string) =>
  iamPatch(withOrgQuery(KEY_BY_ID(id), organizationId), p);
export const deleteIamKey = (id: string, organizationId?: string) =>
  iamDelete(withOrgQuery(KEY_BY_ID(id), organizationId));

/** Full PEM material (public + private key). Requires the key:export permission. */
export const exportIamKey = (id: string, organizationId?: string) =>
  iamGet<IamKeyExport>(withOrgQuery(KEY_EXPORT_BY_ID(id), organizationId));
