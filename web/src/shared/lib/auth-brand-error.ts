import { isHttpError } from "@/shared/api/http";

/**
 * 登录页品牌配置（`GET /api/v1/applications/resolve`）的失败归因。
 *
 * 访问入口地址写错（组织段填成应用名、缺 `?application=`）时，这条请求返回 404。
 * 把它和网络中断、5xx 混成一句「品牌配置加载失败」，管理员就看不出真正原因，
 * 因此按 HTTP 语义分开：404 说明定位失败并给出正确地址形态，5xx/无响应说明服务不可达。
 */
export type BrandLoadAlertKey =
  | "appBrandLoadFailed"
  | "appBrandNotFound"
  | "appBrandServiceError"
  | "appBrandUnreachable";

export type BrandLoadAlert = {
  key: BrandLoadAlertKey;
  params?: Record<string, string | number>;
};

export function resolveBrandLoadAlert(values: {
  error: unknown;
  organization: string;
  application: string;
}): BrandLoadAlert {
  const { application, error, organization } = values;

  if (!isHttpError(error)) {
    return { key: "appBrandUnreachable" };
  }

  if (error.status === 404) {
    return {
      key: "appBrandNotFound",
      params: { application: application || "-", organization: organization || "-" },
    };
  }

  if (error.status >= 500) {
    return { key: "appBrandServiceError", params: { status: error.status } };
  }

  return { key: "appBrandLoadFailed" };
}
