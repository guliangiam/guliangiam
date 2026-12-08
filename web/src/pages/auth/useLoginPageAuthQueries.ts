import { useQuery } from "@tanstack/react-query";
import { getOrganizationOptions } from "@/shared/api/iam/organization";
import { useLoginPageViewModel } from "@/shared/hooks/useLoginPageViewModel";
import {
  loadCasApplication,
  loadEntryApplicationDetail,
  loadOAuthApplication,
} from "@/shared/lib/auth-application-loader";
import type { LoginMethodKey } from "@/shared/lib/auth-signin-items";
import type { LoginPageRouteContextState } from "./useLoginPageRouteContext";

type SessionAccountLike = {
  owner?: string | null;
} | null;

type UseLoginPageAuthQueriesValues = {
  routeContext: LoginPageRouteContextState;
  pathname: string;
  search: string;
  loginMethod: LoginMethodKey;
  watchedOrganization: string;
  watchedApplication: string;
  /** 路由 `/login/:organizationName` 的路径段，未写在该形态（如裸 `/login`）时为空。 */
  entryPathSegment?: string;
  sessionAccount: SessionAccountLike;
};

export function useLoginPageAuthQueries(values: UseLoginPageAuthQueriesValues) {
  const {
    entryPathSegment,
    loginMethod,
    pathname,
    routeContext,
    search,
    sessionAccount,
    watchedApplication,
    watchedOrganization,
  } = values;
  const { casContext, isCasLogin, isOauthAuthorize, oauthContext, providerHint } = routeContext;

  const authApplicationQuery = useQuery({
    queryKey: [
      "auth",
      "application",
      oauthContext?.clientId,
      oauthContext?.redirectUri,
      casContext?.applicationId,
      casContext?.service,
    ],
    enabled: isOauthAuthorize || isCasLogin,
    queryFn: async () => {
      if (casContext) {
        return loadCasApplication({
          applicationId: casContext.applicationId,
          redirectUri: casContext.service,
        });
      }

      return loadOAuthApplication(oauthContext!);
    },
  });

  const explicitApplicationParam =
    new URLSearchParams(search).get("application") ||
    new URLSearchParams(search).get("applicationName");

  const brandedApplicationQuery = useQuery({
    queryKey: ["auth", "branding", watchedOrganization, watchedApplication],
    enabled: Boolean(watchedOrganization && watchedApplication) && !isOauthAuthorize && !isCasLogin,
    queryFn: async () => {
      const detail = await loadEntryApplicationDetail({
        pathSegment: watchedOrganization,
        applicationName: watchedApplication,
        // 路径段是唯一入口选择器时才允许按应用 slug 反查（`/login/{应用slug}`）。
        allowApplicationSlugEntry: Boolean(entryPathSegment) && !explicitApplicationParam,
      });

      // 只凭应用 slug 解析出的入口要把组织段补回去，否则表单仍按路径段提交登录。
      const organizationSlug = detail.organizationSlug?.trim() || watchedOrganization;
      return { ...detail, organization: detail.organization ?? organizationSlug };
    },
  });

  const viewModel = useLoginPageViewModel({
    authApplication: authApplicationQuery.data,
    brandedApplication: brandedApplicationQuery.data,
    pathname,
    search,
    oauthContext,
    providerHint,
    loginMethod,
    watchedOrganization,
    watchedApplication,
    sessionAccount,
  });

  const organizationOptionsQuery = useQuery({
    queryKey: ["auth", "organization-options"],
    enabled: viewModel.showSelectOrganization,
    queryFn: async () => getOrganizationOptions(),
  });

  return {
    ...viewModel,
    authApplicationQuery,
    brandedApplicationQuery,
    organizationOptionsQuery,
  };
}
