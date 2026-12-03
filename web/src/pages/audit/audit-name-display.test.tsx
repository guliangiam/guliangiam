import { render, screen } from "@testing-library/react";
import { QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter } from "react-router-dom";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { createTestQueryClient } from "@/test-utils/render";
import { getAuditLogs } from "@/shared/api/iam/audit-log";
import { getRecordsPaginated } from "@/shared/api/iam/record";
import OperationLogsPage from "./OperationLogsPage";
import ErrorLogsPage from "./ErrorLogsPage";
import LoginLogsPage from "./LoginLogsPage";
import RecordsPage from "@/pages/records/RecordsPage";

vi.mock("react-i18next", () => ({
  useTranslation: () => ({ t: (key: string) => key }),
}));

vi.mock("@/features/navigation/AuditSectionNav", () => ({
  AuditSectionNav: () => null,
}));

vi.mock("./AuditFilterBar", () => ({
  AuditFilterBar: () => null,
}));

vi.mock("@/features/session/session-store", () => ({
  useSessionStore: (selector: (state: unknown) => unknown) =>
    selector({
      account: { owner: "built-in", name: "admin", isAdmin: false },
      organization: { id: "org-1" },
    }),
}));

vi.mock("@/shared/hooks/useResourceNames", () => ({
  useUserNames: () => ({ nameMap: new Map([["actor-1", "Mapped Actor"]]) }),
  useOrganizationNames: () => ({ nameMap: new Map([["org-1", "Mapped Organization"]]) }),
  useApplicationNames: () => ({ nameMap: new Map([["app-1", "Mapped Application"]]) }),
}));

const { record } = vi.hoisted(() => ({
  record: {
    id: "record-1",
    organizationId: "org-1",
    actorId: "actor-1",
    actorName: null,
    action: "role.updated",
    resourceType: "role",
    resourceId: "role-1",
    resourceName: "Auditor",
    ip: "127.0.0.1",
    createdAt: "2026-11-30T00:00:00Z",
    metadata: {},
  },
}));

vi.mock("@/shared/api/iam/audit-log", () => ({
  getAuditLogs: vi.fn<() => Promise<unknown>>().mockResolvedValue({
    items: [record],
    page: 1,
    pageSize: 50,
    total: 1,
  }),
  getLoginLogs: vi.fn<() => Promise<unknown>>().mockResolvedValue({
    items: [
      {
        id: "login-1",
        username: "admin",
        result: "failure",
        organizationId: "org-1",
        organizationName: null,
        applicationId: "app-1",
        applicationName: null,
        ip: "127.0.0.1",
        reason: "bad credentials",
        createdAt: "2026-11-30T00:00:00Z",
      },
    ],
    page: 1,
    pageSize: 50,
    total: 1,
  }),
}));

vi.mock("@/shared/api/iam/record", () => ({
  getRecordsPaginated: vi.fn<() => Promise<unknown>>().mockResolvedValue({
    items: [record],
    page: 1,
    pageSize: 50,
    total: 1,
  }),
}));

function renderPage(page: React.ReactNode) {
  return render(
    <QueryClientProvider client={createTestQueryClient()}>
      <MemoryRouter>{page}</MemoryRouter>
    </QueryClientProvider>,
  );
}

describe("audit name display", () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it.each([
    ["operation logs", OperationLogsPage],
    ["error logs", ErrorLogsPage],
    ["raw records", RecordsPage],
  ])("%s prefer server names and fall back to mapped actor names", async (_name, Page) => {
    renderPage(<Page />);

    expect(await screen.findByText("Auditor")).toBeInTheDocument();
    expect(screen.getByText("Mapped Actor")).toHaveAttribute("title", "actor-1");
    expect(screen.getByText("Auditor")).toHaveAttribute("title", "role-1");
    expect(screen.queryByText("actor-1")).not.toBeInTheDocument();
    expect(screen.queryByText("role-1")).not.toBeInTheDocument();
  });

  it.each([
    ["operation logs", OperationLogsPage],
    ["error logs", ErrorLogsPage],
    ["raw records", RecordsPage],
  ])("%s display application resource names", async (_name, Page) => {
    const result = {
      items: [
        {
          ...record,
          id: "record-application",
          resourceType: "Application",
          resourceId: "app-1",
          applicationId: "app-1",
          applicationName: "Audit Portal",
          resourceName: null,
        },
      ],
      page: 1,
      pageSize: 50,
      total: 1,
    };
    if (Page === RecordsPage) {
      vi.mocked(getRecordsPaginated).mockResolvedValueOnce(result);
    } else {
      vi.mocked(getAuditLogs).mockResolvedValueOnce(result);
    }

    renderPage(<Page />);

    expect(await screen.findByText("Audit Portal")).toHaveAttribute("title", "app-1");
    expect(screen.queryByText("app-1")).not.toBeInTheDocument();
  });

  it.each([
    ["operation logs", OperationLogsPage],
    ["error logs", ErrorLogsPage],
    ["raw records", RecordsPage],
  ])("%s resolve metadata-only application names", async (_name, Page) => {
    const result = {
      items: [
        {
          ...record,
          id: "record-metadata-application",
          resourceType: "session",
          resourceId: "",
          applicationId: "app-1",
          applicationName: "Audit Portal",
          resourceName: null,
        },
      ],
      page: 1,
      pageSize: 50,
      total: 1,
    };
    if (Page === RecordsPage) {
      vi.mocked(getRecordsPaginated).mockResolvedValueOnce(result);
    } else {
      vi.mocked(getAuditLogs).mockResolvedValueOnce(result);
    }

    renderPage(<Page />);

    expect(await screen.findByText("Audit Portal")).toHaveAttribute("title", "app-1");
  });

  it("login logs prefer mapped organization and application names", async () => {
    renderPage(<LoginLogsPage />);

    expect(await screen.findByText("Mapped Organization")).toHaveAttribute("title", "org-1");
    expect(screen.getByText("Mapped Application")).toHaveAttribute("title", "app-1");
    expect(screen.queryByText("org-1")).not.toBeInTheDocument();
    expect(screen.queryByText("app-1")).not.toBeInTheDocument();
  });
});
