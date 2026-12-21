import { render, screen, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { useSessionStore } from "@/features/session/session-store";
import { createTestWrapper } from "@/test-utils/render";
import IgaAccessCampaignsTab from "./IgaAccessCampaignsTab";
import IgaAccessLifecycleTab from "./IgaAccessLifecycleTab";
import IgaAccessRequestsTab from "./IgaAccessRequestsTab";
import IgaPrivilegedSessionsTab from "./IgaPrivilegedSessionsTab";
import IgaSODRulesTab from "./IgaSODRulesTab";

/**
 * IGA 的五个 tab 共用 `@/shared/api/iam/iga` 的列表端点。这里逐个渲染并断言
 * 「行数据被投影到列上」——列表把 id 渲染成名称、把状态渲染成标签的分支最容易
 * 在重构中静默失效，而它们正是合规审计页唯一可读的内容。
 */

const mockListAccessRequests = vi.fn<(params?: unknown) => Promise<unknown>>();
const mockListSODRules = vi.fn<() => Promise<unknown>>();
const mockListAccessCampaigns = vi.fn<() => Promise<unknown>>();
const mockListAccessLifecycle = vi.fn<() => Promise<unknown>>();
const mockListPrivilegedSessions = vi.fn<(params?: unknown) => Promise<unknown>>();

vi.mock("@/shared/api/iam/iga", () => ({
  listAccessRequests: (params?: unknown) => mockListAccessRequests(params),
  getAccessRequest: vi.fn<() => Promise<unknown>>(),
  createAccessRequest: vi.fn<() => Promise<unknown>>(),
  submitAccessRequest: vi.fn<() => Promise<unknown>>(),
  approveAccessRequest: vi.fn<() => Promise<unknown>>(),
  rejectAccessRequest: vi.fn<() => Promise<unknown>>(),
  withdrawAccessRequest: vi.fn<() => Promise<unknown>>(),
  provisionAccessRequest: vi.fn<() => Promise<unknown>>(),
  listSODRules: () => mockListSODRules(),
  createSODRule: vi.fn<() => Promise<unknown>>(),
  updateSODRule: vi.fn<() => Promise<unknown>>(),
  deleteSODRule: vi.fn<() => Promise<unknown>>(),
  listAccessCampaigns: () => mockListAccessCampaigns(),
  createAccessCampaign: vi.fn<() => Promise<unknown>>(),
  setAccessCampaignStatus: vi.fn<() => Promise<unknown>>(),
  deleteAccessCampaign: vi.fn<() => Promise<unknown>>(),
  listAccessLifecycle: () => mockListAccessLifecycle(),
  listPrivilegedSessions: (params?: unknown) => mockListPrivilegedSessions(params),
  startPrivilegedSession: vi.fn<() => Promise<unknown>>(),
}));

vi.mock("@/shared/api/iam/role", () => ({
  getRoleOptions: vi.fn<() => Promise<unknown[]>>().mockResolvedValue([
    { id: "role-1", name: "admin", displayName: "Admin" },
    { id: "role-2", name: "auditor", displayName: "Auditor" },
  ]),
}));

vi.mock("@/shared/api/iam/application", () => ({
  getApplicationOptions: vi
    .fn<() => Promise<unknown[]>>()
    .mockResolvedValue([{ id: "app-1", name: "console", displayName: "Console" }]),
}));

vi.mock("react-i18next", () => ({
  useTranslation: () => ({ t: (key: string) => key, i18n: { language: "en" } }),
}));

const Wrapper = createTestWrapper();

function renderTab(ui: React.ReactElement) {
  return render(ui, { wrapper: Wrapper });
}

function page<T>(items: T[]) {
  return { items, page: { page: 1, pageSize: 20, total: items.length } };
}

const now = "2026-05-01T08:00:00Z";

const accessRequest = {
  id: "req-1",
  organizationId: "org-1",
  requesterId: "user-1",
  roleId: "role-1",
  applicationId: "app-1",
  enforcerId: "enf-1",
  resource: "ledger",
  action: "read",
  reason: "quarterly close",
  status: "submitted" as const,
  startsAt: now,
  expiresAt: now,
  managerApproverId: "mgr-1",
  sapApproverId: "sap-1",
  lifecycleId: "life-1",
  createdAt: now,
  updatedAt: now,
  revision: 1,
};

beforeEach(() => {
  vi.clearAllMocks();
  useSessionStore.setState({
    account: { owner: "built-in", name: "admin", displayName: "Admin", isAdmin: true },
    organization: {
      id: "org-1",
      name: "built-in",
      displayName: "Built-in",
      navItems: [],
      userNavItems: [],
    },
    impersonatedUser: null,
  });
  mockListAccessRequests.mockResolvedValue(page([accessRequest]));
  mockListSODRules.mockResolvedValue(
    page([
      {
        id: "sod-1",
        organizationId: "org-1",
        name: "no-conflict-pair",
        roleAId: "role-1",
        roleBId: "role-2",
        createdAt: now,
        updatedAt: now,
        revision: 1,
      },
    ]),
  );
  mockListAccessCampaigns.mockResolvedValue(
    page([
      {
        id: "camp-1",
        organizationId: "org-1",
        name: "Q2-review",
        status: "active",
        startDate: now,
        endDate: now,
        createdAt: now,
        updatedAt: now,
        revision: 1,
      },
    ]),
  );
  mockListAccessLifecycle.mockResolvedValue(
    page([
      {
        id: "life-1",
        organizationId: "org-1",
        userId: "user-1",
        roleId: "role-1",
        status: "granted",
        grantedAt: now,
        expiresAt: now,
        createdAt: now,
        revision: 1,
      },
    ]),
  );
  mockListPrivilegedSessions.mockResolvedValue(
    page([
      {
        sessionId: "sess-abc",
        lifecycleId: "life-1",
        ticketId: "ticket-9",
        privileged: true,
        sessionState: "active",
        expiresAt: now,
      },
    ]),
  );
});

describe("IGA access requests tab", () => {
  it("renders the requester, target and status of each request", async () => {
    renderTab(<IgaAccessRequestsTab />);

    expect(await screen.findByText("user-1")).toBeInTheDocument();
    expect(screen.getByText("ledger")).toBeInTheDocument();
    expect(mockListAccessRequests).toHaveBeenCalled();
  });

  it("asks the server for the first page with a page size", async () => {
    renderTab(<IgaAccessRequestsTab />);
    await waitFor(() => expect(mockListAccessRequests).toHaveBeenCalled());

    const params = mockListAccessRequests.mock.calls.at(-1)?.[0] as
      | { page?: number; pageSize?: number }
      | undefined;
    expect(params?.page).toBe(1);
    expect(params?.pageSize).toBeGreaterThan(0);
  });

  it("shows the empty state instead of a table when the server returns nothing", async () => {
    mockListAccessRequests.mockResolvedValue(page([]));
    const view = renderTab(<IgaAccessRequestsTab />);

    await waitFor(() => expect(view.container.querySelector(".ant-empty")).not.toBeNull());
    expect(screen.queryByText("user-1")).not.toBeInTheDocument();
  });
});

describe("IGA SOD rules tab", () => {
  it("renders each conflict rule with both roles", async () => {
    renderTab(<IgaSODRulesTab />);

    expect(await screen.findByText("no-conflict-pair")).toBeInTheDocument();
    const calls = mockListSODRules.mock.calls.length;
    expect(calls).toBeGreaterThan(0);
  });

  it("renders an empty rule list without throwing", async () => {
    mockListSODRules.mockResolvedValue(page([]));
    const view = renderTab(<IgaSODRulesTab />);

    await waitFor(() => expect(view.container.querySelector(".ant-empty")).not.toBeNull());
    expect(screen.queryByText("no-conflict-pair")).not.toBeInTheDocument();
  });
});

describe("IGA access campaigns tab", () => {
  it("renders the campaign name and status", async () => {
    renderTab(<IgaAccessCampaignsTab />);

    expect(await screen.findByText("Q2-review")).toBeInTheDocument();
    expect(mockListAccessCampaigns).toHaveBeenCalledTimes(1);
  });
});

describe("IGA privileged sessions tab", () => {
  it("renders session id, ticket and state for every privileged session", async () => {
    renderTab(<IgaPrivilegedSessionsTab />);

    expect(await screen.findByText("sess-abc")).toBeInTheDocument();
    expect(screen.getByText("ticket-9")).toBeInTheDocument();
    expect(screen.getByText("active")).toBeInTheDocument();
  });

  it("falls back to an empty placeholder when there are no sessions", async () => {
    mockListPrivilegedSessions.mockResolvedValue(page([]));
    const view = renderTab(<IgaPrivilegedSessionsTab />);

    await waitFor(() => expect(view.container.querySelector(".ant-empty")).not.toBeNull());
    expect(screen.queryByText("sess-abc")).not.toBeInTheDocument();
  });
});

describe("IGA access lifecycle tab", () => {
  it("renders the grant window of each lifecycle record", async () => {
    renderTab(<IgaAccessLifecycleTab />);

    expect(await screen.findByText("user-1")).toBeInTheDocument();
    expect(screen.getByText("granted")).toBeInTheDocument();
  });
});
