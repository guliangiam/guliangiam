import {
  iamList,
  iamGet,
  iamCreate,
  iamPatch,
  iamDelete,
  iamUpdate,
  iamPostRaw,
  type IamListParams,
  iamListWithPagination,
  withOrgQuery,
} from "./client";
import {
  ENFORCERS,
  ENFORCER_ACTIONS,
  ENFORCER_BATCH_ENFORCE,
  ENFORCER_BY_ID,
  ENFORCER_ENFORCE,
  ENFORCER_IMPORT_POLICIES,
  ENFORCER_OBJECTS,
  ENFORCER_POLICIES,
  ENFORCER_REFRESH_ENGINES,
  ENFORCER_RELOAD,
  ENFORCER_ROLES,
  ENFORCER_SUBJECTS,
} from "@/shared/api/paths";

// ─────────────────────────────────────────────
// Enforcers (Casbin)
// ─────────────────────────────────────────────
export type IamEnforcerItem = {
  id: string;
  organizationId: string;
  name: string;
  displayName: string;
  modelId: string;
  adapterId: string;
  isEnabled: boolean;
  owner?: string;
  createdAt: string;
  updatedAt: string;
};
export type IamEnforcerDetail = IamEnforcerItem & {
  description?: string;
  revision: number;
};
export type IamCreateEnforcerPayload = {
  organizationId: string;
  name: string;
  displayName: string;
  description?: string;
  modelId?: string;
  adapterId?: string;
  isEnabled?: boolean;
};
export type IamPatchEnforcerPayload = {
  owner?: string;
  displayName?: string;
  description?: string;
  modelId?: string;
  adapterId?: string;
  isEnabled?: boolean;
  revision: number;
};
export type IamPolicyRule = string[];

export const getIamEnforcers = (params?: IamListParams) =>
  iamList<IamEnforcerItem>(ENFORCERS, params);
export const getIamEnforcersPaginated = (params?: IamListParams) =>
  iamListWithPagination<IamEnforcerItem>(ENFORCERS, params);
export const getIamEnforcer = (id: string, organizationId?: string) =>
  iamGet<IamEnforcerDetail>(withOrgQuery(ENFORCER_BY_ID(id), organizationId));
export const createIamEnforcer = (p: IamCreateEnforcerPayload) => iamCreate(ENFORCERS, p);
export const patchIamEnforcer = (id: string, p: IamPatchEnforcerPayload, organizationId?: string) =>
  iamPatch(withOrgQuery(ENFORCER_BY_ID(id), organizationId), p);
export const deleteIamEnforcer = (id: string, organizationId?: string) =>
  iamDelete(withOrgQuery(ENFORCER_BY_ID(id), organizationId));

// Policy management
function unwrapList<T>(res: unknown, key = "data"): T[] {
  if (Array.isArray(res)) return res as T[];
  if (res && typeof res === "object") {
    const value = (res as Record<string, unknown>)[key];
    if (Array.isArray(value)) return value as T[];
  }
  return [];
}

export const getIamEnforcerPolicies = async (
  id: string,
  organizationId?: string,
): Promise<IamPolicyRule[]> => {
  const res = await iamGet<unknown>(withOrgQuery(ENFORCER_POLICIES(id), organizationId));
  // chi writes [][]string directly; the {data} branch keeps older fixtures/
  // gateways compatible.
  return unwrapList<IamPolicyRule>(res);
};

export const addIamEnforcerPolicy = (
  id: string,
  pType: string,
  rules: string[],
  organizationId?: string,
) => iamCreate(withOrgQuery(ENFORCER_POLICIES(id), organizationId), { pType, rules });

export const removeIamEnforcerPolicy = (
  id: string,
  pType: string,
  rules: string[],
  organizationId?: string,
) => iamDelete(withOrgQuery(ENFORCER_POLICIES(id), organizationId), { pType, rules });

export const updateIamEnforcerPolicy = (
  id: string,
  oldPolicy: string[],
  newPolicy: string[],
  organizationId?: string,
) =>
  iamUpdate(withOrgQuery(ENFORCER_POLICIES(id), organizationId), {
    oldPolicy,
    newPolicy,
  });

export const refreshIamEnforcerEngines = () => iamPostRaw(ENFORCER_REFRESH_ENGINES);

export const reloadIamEnforcerPolicy = (id: string, organizationId?: string) =>
  iamPostRaw(withOrgQuery(ENFORCER_RELOAD(id), organizationId));

// ─────────────────────────────────────────────
// Structured Policy API (Policy type)
// ─────────────────────────────────────────────
export type Policy = {
  ptype: string;
  subject: string;
  object: string;
  action: string;
};

export const getEnforcerPolicies = async (
  enforcerId: string,
  organizationId?: string,
): Promise<Policy[]> => {
  const raw = await getIamEnforcerPolicies(enforcerId, organizationId);
  return raw.map((row) => ({
    ptype: row[0] ?? "p",
    subject: row[1] ?? "",
    object: row[2] ?? "",
    action: row[3] ?? "",
  }));
};

export const addEnforcerPolicy = (enforcerId: string, policy: Policy, organizationId?: string) =>
  addIamEnforcerPolicy(
    enforcerId,
    policy.ptype,
    [policy.subject, policy.object, policy.action],
    organizationId,
  );

export const removeEnforcerPolicy = (enforcerId: string, policy: Policy, organizationId?: string) =>
  // The rule is identified in the body (`PolicyRequest`), matching
  // addEnforcerPolicy. There is no per-index endpoint.
  removeIamEnforcerPolicy(
    enforcerId,
    policy.ptype,
    [policy.subject, policy.object, policy.action],
    organizationId,
  );

export const updateEnforcerPolicy = (
  enforcerId: string,
  oldPolicy: Policy,
  newPolicy: Policy,
  organizationId?: string,
) =>
  // `oldPolicy`/`newPolicy` are the full Casbin rows, ptype included: the
  // handler passes them straight to Enforcer.UpdatePolicy, which matches on the
  // whole rule. Sending only [subject, object, action] would match nothing.
  updateIamEnforcerPolicy(
    enforcerId,
    [oldPolicy.ptype, oldPolicy.subject, oldPolicy.object, oldPolicy.action],
    [newPolicy.ptype, newPolicy.subject, newPolicy.object, newPolicy.action],
    organizationId,
  );

/**
 * Atomically replace all policies of an enforcer with the given list.
 *
 * Backed by `POST /api/v1/enforcers/{id}/import-policies`, which is the only
 * endpoint with replace-all semantics. Rows are the full Casbin rules (ptype
 * first) because the service hands each row straight to Casbin.AddPolicy.
 * `PUT /api/v1/enforcers/{id}/policies` is *not* replace-all: it decodes
 * `{oldPolicy, newPolicy}` and renames a single rule.
 */
export const replaceEnforcerPolicies = (enforcerId: string, policies: Policy[]) =>
  iamCreate(ENFORCER_IMPORT_POLICIES(enforcerId), {
    policies: policies.map((p) => [p.ptype, p.subject, p.object, p.action]),
  });

// ─────────────────────────────────────────────
// Enforce & Batch Enforce
// ─────────────────────────────────────────────

export type EnforceRequest = {
  pType?: string;
  v0: string;
  v1: string;
  v2?: string;
  v3?: string;
  v4?: string;
  v5?: string;
};

export type BatchEnforceRequest = {
  requests: EnforceRequest[];
};

export const enforceIamEnforcer = async (id: string, req: EnforceRequest): Promise<boolean> => {
  const res = await iamPostRaw(ENFORCER_ENFORCE(id), req);
  if (res === true) return true;
  if (!res || typeof res !== "object") return false;
  const body = res as Record<string, unknown>;
  // app/enforcers.EnforceResult serializes {allow}; data/raw boolean are legacy.
  return body.allow === true || body.data === true;
};

export const batchEnforceIamEnforcer = async (
  id: string,
  req: BatchEnforceRequest,
): Promise<boolean[]> => {
  const res = await iamPostRaw(ENFORCER_BATCH_ENFORCE(id), req);
  if (Array.isArray(res)) return res as boolean[];
  if (!res || typeof res !== "object") return [];
  const body = res as Record<string, unknown>;
  // app/enforcers.BatchEnforceResult serializes {results}.
  if (Array.isArray(body.results)) return body.results as boolean[];
  if (Array.isArray(body.data)) return body.data as boolean[];
  return [];
};

// ─────────────────────────────────────────────
// Enforcer metadata (subjects, objects, actions, roles)
// ─────────────────────────────────────────────

export const getIamEnforcerSubjects = async (
  id: string,
  organizationId?: string,
): Promise<string[]> => {
  const res = await iamGet<unknown>(withOrgQuery(ENFORCER_SUBJECTS(id), organizationId));
  return unwrapList<string>(res);
};

export const getIamEnforcerObjects = async (
  id: string,
  organizationId?: string,
): Promise<string[]> => {
  const res = await iamGet<unknown>(withOrgQuery(ENFORCER_OBJECTS(id), organizationId));
  return unwrapList<string>(res);
};

export const getIamEnforcerActions = async (
  id: string,
  organizationId?: string,
): Promise<string[]> => {
  const res = await iamGet<unknown>(withOrgQuery(ENFORCER_ACTIONS(id), organizationId));
  return unwrapList<string>(res);
};

export const getIamEnforcerRoles = async (
  id: string,
  organizationId?: string,
): Promise<string[]> => {
  const res = await iamGet<unknown>(withOrgQuery(ENFORCER_ROLES(id), organizationId));
  return unwrapList<string>(res);
};
