import { isHttpError, requestDocumentJson } from "@/shared/api/http";
import { DEFAULT_ORGANIZATION_NAME } from "@/shared/lib/auth-signin-items";
import { applicationSchema } from "@/shared/types/domain";

import {
  APPLICATIONS_RESOLVE,
  APPLICATION_BY_CLIENT_ID,
  APPLICATION_BY_ID,
} from "@/shared/api/paths";

export type OAuthApplicationContext = {
  clientId: string;
  redirectUri: string;
  responseType: string;
  scope: string;
  state: string;
};

async function getApplicationDetail(owner: string, name: string) {
  const response = await requestDocumentJson(
    `${APPLICATIONS_RESOLVE}?ownerSlug=${encodeURIComponent(owner)}&appSlug=${encodeURIComponent(name)}`,
  );
  return applicationSchema.parse(response);
}

/** 只凭应用 slug 解析（`/login/{应用slug}`）：组织段与所属组织 ID 由后端反查回传。 */
async function getApplicationDetailBySlugOnly(name: string) {
  const response = await requestDocumentJson(
    `${APPLICATIONS_RESOLVE}?appSlug=${encodeURIComponent(name)}`,
  );
  return applicationSchema.parse(response);
}

async function getApplicationLogin(values: {
  clientId?: string;
  responseType?: string;
  redirectUri?: string;
  scope?: string;
  state?: string;
  id?: string;
  type: "code" | "cas";
}) {
  if (values.type === "code" && values.clientId) {
    const response = await requestDocumentJson(`${APPLICATION_BY_CLIENT_ID(values.clientId)}`);
    return applicationSchema.parse(response);
  }

  // CAS or fallback: resolve by id (owner/name)
  if (values.id) {
    const parts = values.id.split("/");
    if (parts.length === 2) {
      return getApplicationDetail(parts[0], parts[1]);
    }
    // Try as UUID
    const response = await requestDocumentJson(`${APPLICATION_BY_ID(values.id)}`);
    return applicationSchema.parse(response);
  }

  throw new Error("Either clientId or id must be provided for application lookup");
}

export async function loadApplicationDetail(applicationName: string) {
  // owner 是组织 slug；本系统内置组织是 built-in，写成 legacy 的 "admin" 必然 404。
  return getApplicationDetail(DEFAULT_ORGANIZATION_NAME, applicationName);
}

/**
 * 登录/注册入口的应用解析。
 *
 * 地址段既可能是组织 slug（默认形态 `/login/{org}?application={app}`），也可能是
 * 应用 slug（`/login/{app}`）。先按组织段解析；只有路径段是唯一入口选择器
 * （URL 没写 `?application=`）且组织段解析不到时，才把路径段当应用 slug 再解析
 * 一次——显式写了应用参数说明管理员用的是组织段形态，此时 404 是真配置错误，
 * 不该被同名应用 slug 悄悄掩盖成另一个租户的应用。
 */
export async function loadEntryApplicationDetail(values: {
  pathSegment: string;
  applicationName: string;
  allowApplicationSlugEntry: boolean;
}) {
  try {
    return await getApplicationDetail(values.pathSegment, values.applicationName);
  } catch (error) {
    const unresolvedEntry = isHttpError(error) && error.status === 404;
    if (!unresolvedEntry || !values.allowApplicationSlugEntry) {
      throw error;
    }

    return getApplicationDetailBySlugOnly(values.pathSegment);
  }
}

export async function loadOwnedApplicationDetail(owner: string, applicationName: string) {
  return getApplicationDetail(owner, applicationName);
}

export async function loadCasApplication(values: { applicationId: string; redirectUri: string }) {
  return getApplicationLogin({
    id: values.applicationId,
    redirectUri: values.redirectUri,
    type: "cas",
  });
}

export async function loadOAuthApplication(oauthContext: OAuthApplicationContext) {
  return getApplicationLogin({
    clientId: oauthContext.clientId,
    redirectUri: oauthContext.redirectUri,
    responseType: oauthContext.responseType,
    scope: oauthContext.scope,
    state: oauthContext.state,
    type: "code",
  });
}

export async function loadResolvedApplication(values: {
  applicationName: string;
  oauthContext?: OAuthApplicationContext | null;
}) {
  if (values.oauthContext) {
    try {
      return await loadOAuthApplication(values.oauthContext);
    } catch {
      return loadApplicationDetail(values.applicationName);
    }
  }

  return loadApplicationDetail(values.applicationName);
}
