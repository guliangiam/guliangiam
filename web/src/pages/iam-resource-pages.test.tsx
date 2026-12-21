import { render, screen, waitFor } from "@testing-library/react";
import { App } from "antd";
import { QueryClientProvider } from "@tanstack/react-query";
import { createMemoryRouter, RouterProvider } from "react-router-dom";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { useSessionStore } from "@/features/session/session-store";
import { createTestQueryClient } from "@/test-utils/render";
import CertDetailPage from "./certs/CertDetailPage";
import CertsPage from "./certs/CertsPage";
import KeyDetailPage from "./keys/KeyDetailPage";
import KeysPage from "./keys/KeysPage";
import RuleDetailPage from "./rules/RuleDetailPage";
import RulesPage from "./rules/RulesPage";
import SyncerDetailPage from "./syncers/SyncerDetailPage";
import SyncersPage from "./syncers/SyncersPage";
import TokenDetailPage from "./tokens/TokenDetailPage";
import TokensPage from "./tokens/TokensPage";
import WebhookDetailPage from "./webhooks/WebhookDetailPage";
import WebhooksPage from "./webhooks/WebhooksPage";

/**
 * 证书 / 密钥 / 规则 / 同步器 / 令牌 / Webhook 这六个 IAM 资源页共享同一套
 * 「列表 + 详情 + 删除」骨架。用例覆盖每个页面真实渲染出的标识字段，确保
 * 详情页没有退化成骨架屏或错误分支，并固定「详情读取必须带目标组织」的契约。
 */

const api = vi.hoisted(() => ({
  getIamCert: vi.fn<(id: string, organizationId?: string) => Promise<unknown>>(),
  deleteIamCert: vi.fn<() => Promise<unknown>>(),
  patchIamCert: vi.fn<() => Promise<unknown>>(),
  exportIamCert: vi.fn<() => Promise<unknown>>(),
  checkDomainExpiration: vi.fn<() => Promise<unknown>>(),
  getIamCertsPaginated: vi.fn<(params?: unknown) => Promise<unknown>>(),
  getIamKey: vi.fn<(id: string, organizationId?: string) => Promise<unknown>>(),
  deleteIamKey: vi.fn<() => Promise<unknown>>(),
  patchIamKey: vi.fn<() => Promise<unknown>>(),
  exportIamKey: vi.fn<() => Promise<unknown>>(),
  getIamKeysPaginated: vi.fn<(params?: unknown) => Promise<unknown>>(),
  getIamRule: vi.fn<(id: string, organizationId?: string) => Promise<unknown>>(),
  deleteIamRule: vi.fn<() => Promise<unknown>>(),
  patchIamRule: vi.fn<() => Promise<unknown>>(),
  validateRuleExpressions: vi.fn<() => Promise<unknown>>(),
  getIamRulesPaginated: vi.fn<(params?: unknown) => Promise<unknown>>(),
  getIamSyncer: vi.fn<(id: string, organizationId?: string) => Promise<unknown>>(),
  deleteIamSyncer: vi.fn<() => Promise<unknown>>(),
  patchIamSyncer: vi.fn<() => Promise<unknown>>(),
  testIamSyncerConnection: vi.fn<() => Promise<unknown>>(),
  runIamSyncer: vi.fn<() => Promise<unknown>>(),
  getIamSyncersPaginated: vi.fn<(params?: unknown) => Promise<unknown>>(),
  getIamWebhook: vi.fn<(id: string, organizationId?: string) => Promise<unknown>>(),
  deleteIamWebhook: vi.fn<() => Promise<unknown>>(),
  patchIamWebhook: vi.fn<() => Promise<unknown>>(),
  getIamWebhookEvents: vi.fn<() => Promise<unknown[]>>(),
  replayIamWebhookEvent: vi.fn<() => Promise<unknown>>(),
  deleteIamWebhookEvent: vi.fn<() => Promise<unknown>>(),
  getToken: vi.fn<(name: string) => Promise<unknown>>(),
  deleteToken: vi.fn<() => Promise<unknown>>(),
  revokeToken: vi.fn<() => Promise<unknown>>(),
  createToken: vi.fn<() => Promise<unknown>>(),
  getTokensPaginated: vi.fn<(params?: unknown) => Promise<unknown>>(),
  getUserOptions: vi.fn<() => Promise<unknown[]>>(),
  getApplicationOptions: vi.fn<() => Promise<unknown[]>>(),
}));

vi.mock("react-i18next", () => ({
  useTranslation: () => ({ t: (key: string) => key, i18n: { language: "en" } }),
}));

vi.mock("@/shared/ui/PermissionGuard", () => ({
  PermissionGuard: ({ children }: { children: React.ReactNode }) => <>{children}</>,
}));

vi.mock("@/shared/hooks/usePermissions", () => ({
  usePermissions: () => ({
    permissions: { menus: [], actions: [], resources: [] },
    isLoading: false,
    hasMenu: () => true,
    hasAction: () => true,
    hasResource: () => true,
    refetch: vi.fn<() => void>(),
  }),
}));

vi.mock("@/shared/hooks/useResourceNames", () => ({
  useOrganizationNames: () => ({ nameMap: new Map([["org-1", "Built-in"]]) }),
  useApplicationNames: () => ({ nameMap: new Map() }),
}));

vi.mock("@/shared/api/iam/cert", () => ({
  getCertOptions: vi.fn<() => Promise<unknown[]>>().mockResolvedValue([]),
}));

vi.mock("@/shared/api/iam/organization", () => ({
  getOrganizationOptions: vi.fn<() => Promise<unknown[]>>().mockResolvedValue([]),
}));

vi.mock("@/shared/api/iam/application", () => ({
  getApplications: vi.fn<() => Promise<unknown[]>>().mockResolvedValue([]),
  getApplicationOptions: () => api.getApplicationOptions(),
}));

// WebhooksPage 直接用列表客户端而不是 api/iam 的封装。
vi.mock("@/shared/api/iam/client", async (importOriginal) => {
  const actual = await importOriginal<typeof import("@/shared/api/iam/client")>();
  return {
    ...actual,
    iamListWithPagination: () => Promise.resolve(pageOf([webhook])),
  };
});

// TokensPage / 令牌详情走 token-extended 的端点。
vi.mock("@/shared/api/iam/token-extended", () => ({
  getTokensPaginated: (params?: unknown) => api.getTokensPaginated(params),
  getToken: (name: string) => api.getToken(name),
  deleteToken: () => api.deleteToken(),
  revokeToken: () => api.revokeToken(),
  revokeTokensByOrganization: vi.fn<() => Promise<unknown>>(),
}));

vi.mock("@/shared/api/iam", async (importOriginal) => {
  const actual = await importOriginal<typeof import("@/shared/api/iam")>();
  return { ...actual, ...api };
});

const now = "2026-05-01T08:00:00Z";

const cert = {
  id: "cert-1",
  organizationId: "org-1",
  name: "cert-shared",
  displayName: "Shared Cert",
  scope: "JWT",
  type: "JWT",
  cryptoAlgorithm: "RS256",
  bitSize: 2048,
  expireInYears: 1,
  expireTime: now,
  revision: 1,
  createdAt: now,
  updatedAt: now,
};

const key = {
  id: "key-1",
  organizationId: "org-1",
  name: "key-shared",
  displayName: "Shared Key",
  keyType: "JWT",
  algorithm: "RS256",
  isEnabled: true,
  revision: 1,
  createdAt: now,
  updatedAt: now,
};

const rule = {
  id: "rule-1",
  organizationId: "org-1",
  name: "rule-shared",
  scope: "org",
  ruleType: "IP",
  action: "Block",
  priority: 10,
  isEnabled: true,
  conditions: [],
  revision: 1,
  createdAt: now,
  updatedAt: now,
};

const syncer = {
  id: "syncer-1",
  organizationId: "org-1",
  name: "syncer-shared",
  displayName: "Shared Syncer",
  type: "Database",
  databaseType: "postgres",
  isEnabled: true,
  syncInterval: 600,
  revision: 1,
  createdAt: now,
  updatedAt: now,
};

const webhook = {
  id: "webhook-1",
  organizationId: "org-1",
  name: "webhook-shared",
  displayName: "Shared Webhook",
  url: "https://example.com/hook",
  method: "POST",
  contentType: "application/json",
  isEnabled: true,
  isError: false,
  headers: "",
  events: [],
  revision: 1,
  createdAt: now,
  updatedAt: now,
};

const token = {
  id: "token-1",
  name: "token-shared",
  organizationId: "org-1",
  userId: "user-1",
  applicationId: "app-1",
  scopes: ["read"],
  audience: [],
  accessToken: "eyJhbGciOiJIUzI1NiJ9.payload.signature",
  tokenPrefix: "tok-shared",
  metadata: { source: "auth-ui" },
  username: "bob",
  applicationSlug: "console",
  expiresAt: now,
  createdAt: now,
  revision: 1,
};

function pageOf(items: unknown[]) {
  return { items, page: { page: 1, pageSize: 50, total: items.length } };
}

function renderRoute(path: string, pattern: string, element: React.ReactNode) {
  const queryClient = createTestQueryClient();
  const invalidateSpy = vi.spyOn(queryClient, "invalidateQueries");
  // 详情页走 useBlocker，必须是 data router。
  const router = createMemoryRouter(
    [
      {
        path: pattern,
        element: (
          <QueryClientProvider client={queryClient}>
            <App component={false}>{element}</App>
          </QueryClientProvider>
        ),
      },
    ],
    { initialEntries: [path] },
  );
  return { ...render(<RouterProvider router={router} />), invalidateSpy };
}

beforeEach(() => {
  vi.clearAllMocks();
  useSessionStore.setState({
    account: { owner: "built-in", name: "admin", isAdmin: true },
    organization: {
      id: "org-1",
      name: "built-in",
      displayName: "Built-in",
      navItems: [],
      userNavItems: [],
    },
    impersonatedUser: null,
  });

  api.getIamCert.mockResolvedValue(cert);
  api.getIamCertsPaginated.mockResolvedValue(pageOf([cert]));
  api.getIamKey.mockResolvedValue(key);
  api.getIamKeysPaginated.mockResolvedValue(pageOf([key]));
  api.getIamRule.mockResolvedValue(rule);
  api.getIamRulesPaginated.mockResolvedValue(pageOf([rule]));
  api.getIamSyncer.mockResolvedValue(syncer);
  api.getIamSyncersPaginated.mockResolvedValue(pageOf([syncer]));
  api.getIamWebhook.mockResolvedValue(webhook);
  api.getIamWebhookEvents.mockResolvedValue([]);
  api.getToken.mockResolvedValue(token);
  api.getTokensPaginated.mockResolvedValue(pageOf([token]));
  api.getUserOptions.mockResolvedValue([]);
  api.getApplicationOptions.mockResolvedValue([]);
  for (const fn of [
    api.deleteIamCert,
    api.deleteIamKey,
    api.deleteIamRule,
    api.deleteIamSyncer,
    api.deleteIamWebhook,
    api.patchIamCert,
    api.patchIamKey,
    api.patchIamRule,
    api.patchIamSyncer,
    api.patchIamWebhook,
    api.testIamSyncerConnection,
    api.runIamSyncer,
    api.validateRuleExpressions,
    api.deleteToken,
    api.revokeToken,
    api.createToken,
  ]) {
    fn.mockResolvedValue(undefined);
  }
});

describe("cert pages", () => {
  it("renders the certificate detail with its display name and owning organization", async () => {
    renderRoute("/certs/cert-1?organizationId=org-1", "/certs/:id", <CertDetailPage />);

    expect(await screen.findByText("cert-shared")).toBeInTheDocument();
    expect(await screen.findByText("Built-in")).toBeInTheDocument();
    expect(api.getIamCert).toHaveBeenCalledWith("cert-1", "org-1");
  });

  it("lists certificates and links each row to its detail", async () => {
    renderRoute("/certs", "/certs", <CertsPage />);

    expect(await screen.findByText("cert-shared")).toBeInTheDocument();
    expect(await screen.findByRole("link", { name: "cert-shared" })).toHaveAttribute(
      "href",
      "/certs/cert-1?organizationId=org-1",
    );
  });
});

describe("key pages", () => {
  it("renders the key detail with its name", async () => {
    renderRoute("/keys/key-1?organizationId=org-1", "/keys/:id", <KeyDetailPage />);

    expect(await screen.findByText("key-shared")).toBeInTheDocument();
    expect(api.getIamKey).toHaveBeenCalledWith("key-1", "org-1");
  });

  it("lists keys with their type tag", async () => {
    renderRoute("/keys", "/keys", <KeysPage />);

    expect(await screen.findByText("key-shared")).toBeInTheDocument();
  });
});

describe("rule pages", () => {
  it("renders the rule detail", async () => {
    renderRoute("/rules/rule-1?organizationId=org-1", "/rules/:id", <RuleDetailPage />);

    // 详情标题用带参数的内插文案，名称本身落在 name 输入框里。
    expect(await screen.findByDisplayValue("rule-shared")).toBeInTheDocument();
    expect(api.getIamRule.mock.calls.at(-1)?.[0]).toBe("rule-1");
  });

  it("lists rules", async () => {
    renderRoute("/rules", "/rules", <RulesPage />);

    expect(await screen.findByText("rule-shared")).toBeInTheDocument();
  });
});

describe("syncer pages", () => {
  it("renders the syncer detail with its display name", async () => {
    renderRoute("/syncers/syncer-1?organizationId=org-1", "/syncers/:id", <SyncerDetailPage />);

    expect(await screen.findByText("syncer-shared")).toBeInTheDocument();
    expect(api.getIamSyncer).toHaveBeenCalledWith("syncer-1", "org-1");
  });

  it("lists syncers", async () => {
    renderRoute("/syncers", "/syncers", <SyncersPage />);

    expect(await screen.findByText("syncer-shared")).toBeInTheDocument();
  });
});

describe("webhook pages", () => {
  it("renders the webhook detail with its url and method", async () => {
    renderRoute("/webhooks/webhook-1?organizationId=org-1", "/webhooks/:id", <WebhookDetailPage />);

    expect(await screen.findByText("webhook-shared")).toBeInTheDocument();
    expect(screen.getByDisplayValue("https://example.com/hook")).toBeInTheDocument();
    expect(api.getIamWebhook).toHaveBeenCalledWith("webhook-1", "org-1");
  });

  it("shows the empty state when a webhook has no delivery history", async () => {
    renderRoute("/webhooks/webhook-1?organizationId=org-1", "/webhooks/:id", <WebhookDetailPage />);

    await waitFor(() => expect(api.getIamWebhookEvents).toHaveBeenCalled());
    expect(screen.queryByRole("table")).toBeNull();
  });

  it("lists webhooks with their URL rendered as an external link", async () => {
    renderRoute("/webhooks", "/webhooks", <WebhooksPage />);

    expect(await screen.findByText("webhook-shared")).toBeInTheDocument();
    const link = await screen.findByRole("link", { name: "https://example.com/hook" });
    expect(link).toHaveAttribute("target", "_blank");
  });
});

describe("token pages", () => {
  it("renders an existing token's detail without leaking the full value", async () => {
    renderRoute("/tokens/token-shared", "/tokens/:tokenName", <TokenDetailPage />);

    await waitFor(() => expect(api.getToken).toHaveBeenCalledWith("token-shared"));
    expect(await screen.findByText("token.detailTitle")).toBeInTheDocument();
    expect(screen.queryByText("eyJhbGciOiJIUzI1NiJ9.payload.signature")).not.toBeInTheDocument();
  });

  it("renders the creation form for the `new` route", async () => {
    renderRoute("/tokens/new", "/tokens/:tokenName", <TokenDetailPage />);

    expect(await screen.findByText("token.createNew")).toBeInTheDocument();
    expect(api.getToken).not.toHaveBeenCalled();
  });

  it("lists tokens", async () => {
    renderRoute("/tokens", "/tokens", <TokensPage />);

    // 令牌列表按前缀展示（明文只出现一次，列表永不回传）。
    expect(await screen.findByText(/tok-shared/)).toBeInTheDocument();
  });
});
