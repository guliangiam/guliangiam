/**
 * 访问入口自定义地址的可解析性检查。
 *
 * 登录/注册页有两种可解析的入口形态：
 *   1. `/login/{组织slug}?application={应用slug}` —— 组织段 + 应用参数（默认地址形态）；
 *   2. `/login/{应用slug}` —— 只写应用 slug，由 `/applications/resolve?appSlug=`
 *      反查所属组织（地址更短，应用 slug 与其他组织重名时后端会要求补 ownerSlug）。
 * 路径段两者都不是时，页面会退化成「组织不存在 / 回落内置应用」，表现为品牌加载
 * 失败且无法提交登录。保存前把形态问题标出来，管理员才有机会改对。
 */

export type AccessUrlKind = "signin" | "signup";

export type AccessUrlCheckContext = {
  origin: string;
  organizationSlug: string;
  applicationSlug: string;
};

export type AccessUrlIssue =
  | { code: "invalidOrUnknownPath" }
  | { code: "orgMismatch"; actualOrganization: string }
  | { code: "missingApplication" }
  | { code: "applicationMismatch"; actualApplication: string };

/** 协议入口（OAuth 授权页、CAS、SAML）自带协议参数，不按组织/应用段校验。 */
const PROTOCOL_PATH_PATTERNS = [
  /^\/login\/oauth\//,
  /^\/login\/saml\//,
  /^\/signup\/oauth\//,
  /^\/cas\/[^/]+\/[^/]+\/(login|logout)/,
];

/** 登录页的路由段是 `login`，与 kind 名不同（`signin`），别拿 kind 直接拼路径。 */
const ENTRY_PATH_SEGMENT: Record<AccessUrlKind, string> = {
  signin: "login",
  signup: "signup",
};

function parseAccessUrl(value: string, origin: string): URL | null {
  const trimmed = value.trim();
  if (!trimmed) {
    return null;
  }

  try {
    // 允许站内相对路径（/login/acme?application=app），按当前站点补全后校验。
    return trimmed.startsWith("/") && !trimmed.startsWith("//")
      ? new URL(trimmed, origin || "http://localhost")
      : new URL(trimmed);
  } catch {
    return null;
  }
}

export function checkAccessUrl(
  value: string | undefined,
  kind: AccessUrlKind,
  context: AccessUrlCheckContext,
): AccessUrlIssue | null {
  const url = parseAccessUrl(value ?? "", context.origin);
  if (!url) {
    return (value ?? "").trim() ? { code: "invalidOrUnknownPath" } : null;
  }

  const pathname = url.pathname;
  if (PROTOCOL_PATH_PATTERNS.some((pattern) => pattern.test(pathname))) {
    return null;
  }

  const segment = new RegExp(`^/${ENTRY_PATH_SEGMENT[kind]}/([^/]+)/?$`).exec(pathname)?.[1];
  if (!segment) {
    return { code: "invalidOrUnknownPath" };
  }

  const organization = decodeURIComponent(segment);
  const expectedOrganization = context.organizationSlug.trim();
  const expectedApplication = context.applicationSlug.trim();
  const application =
    url.searchParams.get("application") ?? url.searchParams.get("applicationName");
  const applicationParam = application?.trim() ?? "";

  // 新建未落库的应用两个 slug 都还是空，此时无从判断，不作提示。
  if (!expectedOrganization && !expectedApplication) {
    return null;
  }

  // 形态 2：路径段直接是应用 slug，组织段由后端按 appSlug 反查。
  if (expectedApplication && organization === expectedApplication) {
    if (!applicationParam || applicationParam === expectedApplication) {
      return null;
    }

    return { code: "applicationMismatch", actualApplication: applicationParam };
  }

  if (expectedOrganization && organization !== expectedOrganization) {
    return { code: "orgMismatch", actualOrganization: organization };
  }

  if (!applicationParam) {
    return { code: "missingApplication" };
  }

  if (expectedApplication && applicationParam !== expectedApplication) {
    return { code: "applicationMismatch", actualApplication: applicationParam };
  }

  return null;
}
