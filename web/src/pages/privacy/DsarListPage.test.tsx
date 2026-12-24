import { beforeEach, describe, expect, it, vi } from "vitest";
import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { createTestWrapper } from "@/test-utils/render";
import type {
  DsarRequest,
  createDsarRequest,
  downloadDsarExport,
  getDsarRequest,
  listDsarRequests,
  listOverdueDsarRequests,
  reviewDsarErasure,
  transitionDsarRequest,
} from "@/shared/api/privacy";
import DsarListPage from "./DsarListPage";

const mocks = vi.hoisted(() => ({
  list: vi.fn<typeof listDsarRequests>(),
  overdue: vi.fn<typeof listOverdueDsarRequests>(),
  get: vi.fn<typeof getDsarRequest>(),
  create: vi.fn<typeof createDsarRequest>(),
  transition: vi.fn<typeof transitionDsarRequest>(),
  review: vi.fn<typeof reviewDsarErasure>(),
  download: vi.fn<typeof downloadDsarExport>(),
}));

const permState = vi.hoisted(() => ({ canWrite: true }));

vi.mock("@/shared/api/privacy", () => ({
  listDsarRequests: mocks.list,
  listOverdueDsarRequests: mocks.overdue,
  getDsarRequest: mocks.get,
  createDsarRequest: mocks.create,
  transitionDsarRequest: mocks.transition,
  reviewDsarErasure: mocks.review,
  downloadDsarExport: mocks.download,
}));

vi.mock("@/shared/hooks/usePermissions", () => ({
  usePermissions: () => ({
    isLoading: false,
    hasAction: (action: string) => (action === "privacy:write" ? permState.canWrite : true),
    hasResource: () => true,
  }),
}));

vi.mock("react-i18next", () => ({
  useTranslation: () => ({ t: (key: string) => key }),
}));

const HOUR = 60 * 60 * 1000;
const DAY = 24 * HOUR;
// Build timestamps relative to the real clock: the controller invokes the
// model rules without an injected `now`, so fixed future dates would be flaky.
const NOW = Date.now();

function dsar(overrides: Partial<DsarRequest>): DsarRequest {
  return {
    id: "dsar-1",
    organizationId: "org-1",
    subjectType: "user",
    subjectId: "user-1",
    requestType: "access",
    state: "received",
    slaDueAt: new Date(NOW + 3 * DAY).toISOString(),
    closedAt: null,
    coolingUntil: null,
    rejectionReason: null,
    createdBy: "admin",
    createdAt: new Date(NOW - DAY).toISOString(),
    updatedAt: new Date(NOW - HOUR).toISOString(),
    revision: 3,
    ...overrides,
  };
}

const dsarReceived = dsar({
  id: "dsar-1",
  subjectId: "alice",
  state: "received",
  slaDueAt: new Date(NOW - HOUR).toISOString(), // overdue
  revision: 3,
});
const dsarErase = dsar({
  id: "dsar-2",
  subjectType: "contact",
  subjectId: "bob-contact",
  requestType: "erase",
  state: "in_progress",
  coolingUntil: new Date(NOW + 5 * DAY).toISOString(),
  revision: 5,
});
const dsarFulfilled = dsar({
  id: "dsar-3",
  subjectId: "carol",
  requestType: "access",
  state: "fulfilled",
  revision: 2,
});

const FIXTURES: Record<string, DsarRequest> = {
  "dsar-1": dsarReceived,
  "dsar-2": dsarErase,
  "dsar-3": dsarFulfilled,
};

function renderPage() {
  return render(<DsarListPage />, { wrapper: createTestWrapper() });
}

describe("DsarListPage console", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    permState.canWrite = true;
    mocks.list.mockResolvedValue({
      items: [dsarReceived, dsarErase, dsarFulfilled],
      page: { page: 1, pageSize: 10, total: 23 },
    });
    mocks.overdue.mockResolvedValue([dsarErase]);
    mocks.get.mockImplementation(async (id: string) => FIXTURES[id] ?? dsarReceived);
    mocks.create.mockImplementation(async (input) => dsar({ id: "dsar-new", ...input }));
    mocks.transition.mockImplementation(async (id: string, input) =>
      dsar({ ...(FIXTURES[id] ?? dsarReceived), ...input }),
    );
    mocks.review.mockResolvedValue({
      erase: [{ category: "profile", targetId: "u-1" }],
      retain: [{ category: "billing", legalBasis: "GDPR 6(1)(c)", blocks: true }],
    });
    mocks.download.mockResolvedValue({
      filename: "privacy-export-dsar-3.jsonl",
      recordCount: 7,
      checksum: "sha",
      region: "cn",
    });
  });

  it("renders header, create action and the loaded rows", async () => {
    renderPage();
    expect(screen.getByText("privacy.title")).toBeInTheDocument();
    expect(screen.getByText("privacy.subtitle")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: /privacy\.create\.button/ })).toBeInTheDocument();

    expect(await screen.findByRole("button", { name: "dsar-1" })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "dsar-2" })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "dsar-3" })).toBeInTheDocument();
    // overdue badge for dsar-1 (past SLA, still open)
    expect(screen.getAllByText("privacy.list.overdueBadge").length).toBeGreaterThan(0);
  });

  it("states that state/type/keyword filters narrow only the loaded page", async () => {
    renderPage();
    expect(await screen.findByRole("button", { name: "dsar-1" })).toBeInTheDocument();
    // GAP-D-05 short term: the client-side filtering scope must be explicit.
    expect(screen.getByText("privacy.filter.clientHint")).toBeInTheDocument();
  });

  it("renders a retryable error state instead of a silent empty table when loading fails", async () => {
    const user = userEvent.setup();
    mocks.list.mockRejectedValueOnce(new Error("network down"));
    renderPage();

    const alert = await screen.findByRole("alert");
    expect(within(alert).getByText("loadFailed")).toBeInTheDocument();
    expect(within(alert).getByText("Error: network down")).toBeInTheDocument();
    expect(screen.queryByRole("table")).not.toBeInTheDocument();

    mocks.list.mockResolvedValueOnce({
      items: [dsarReceived],
      page: { page: 1, pageSize: 10, total: 1 },
    });
    await user.click(within(alert).getByRole("button", { name: "retry" }));

    await waitFor(() => expect(mocks.list).toHaveBeenCalledTimes(2));
    expect(await screen.findByRole("button", { name: "dsar-1" })).toBeInTheDocument();
  });

  it("requests the first paged slice on mount", async () => {
    renderPage();
    await waitFor(() => expect(mocks.list).toHaveBeenCalledWith({ page: 1, pageSize: 10 }));
  });

  it("narrows rows with the client-side keyword filter and resets", async () => {
    renderPage();
    await screen.findByRole("button", { name: "dsar-1" });

    fireEvent.change(screen.getByPlaceholderText("privacy.filter.keywordPlaceholder"), {
      target: { value: "dsar-2" },
    });
    expect(screen.getByRole("button", { name: "dsar-2" })).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "dsar-1" })).not.toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: /privacy\.filter\.reset/ }));
    expect(await screen.findByRole("button", { name: "dsar-1" })).toBeInTheDocument();
  });

  it("switches to the overdue sweep mode and calls the bare-array endpoint", async () => {
    renderPage();
    await screen.findByRole("button", { name: "dsar-1" });

    fireEvent.click(screen.getByText("privacy.mode.overdue"));
    await waitFor(() => expect(mocks.overdue).toHaveBeenCalledWith(100));
    expect(await screen.findByRole("button", { name: "dsar-2" })).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "dsar-3" })).not.toBeInTheDocument();
  });

  it("drives server pagination from the table pager", async () => {
    const user = userEvent.setup();
    const { container } = renderPage();
    await screen.findByRole("button", { name: "dsar-1" });

    const nextButton = container.querySelector(".ant-pagination-next button") as HTMLElement;
    await user.click(nextButton);
    await waitFor(() => expect(mocks.list).toHaveBeenLastCalledWith({ page: 2, pageSize: 10 }));
  });

  it("validates the create form before submission", async () => {
    renderPage();
    await screen.findByRole("button", { name: "dsar-1" });

    fireEvent.click(screen.getByRole("button", { name: /privacy\.create\.button/ }));
    expect(await screen.findByText("privacy.create.title")).toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "privacy.create.submit" }));
    expect(await screen.findByText("privacy.validation.subjectIdRequired")).toBeInTheDocument();
    expect(mocks.create).not.toHaveBeenCalled();
  });

  it("creates a DSAR with defaults, then opens its detail drawer", async () => {
    renderPage();
    await screen.findByRole("button", { name: "dsar-1" });

    fireEvent.click(screen.getByRole("button", { name: /privacy\.create\.button/ }));
    await screen.findByText("privacy.create.title");

    fireEvent.change(screen.getByPlaceholderText("privacy.create.subjectIdPlaceholder"), {
      target: { value: "user-9" },
    });
    fireEvent.click(screen.getByRole("button", { name: "privacy.create.submit" }));

    await waitFor(() =>
      expect(mocks.create).toHaveBeenCalledWith({
        subjectType: "user",
        subjectId: "user-9",
        requestType: "access",
      }),
    );
    expect(await screen.findByText("privacy.detail.title")).toBeInTheDocument();
    await waitFor(() => expect(mocks.get).toHaveBeenCalledWith("dsar-new"));
  });

  it("opens the detail drawer and shows revision / fields", async () => {
    renderPage();
    await screen.findByRole("button", { name: "dsar-1" });

    fireEvent.click(screen.getByRole("button", { name: "dsar-1" }));
    const drawer = await screen.findByRole("dialog");
    expect(within(drawer).getByText("privacy.detail.title")).toBeInTheDocument();
    await waitFor(() => expect(mocks.get).toHaveBeenCalledWith("dsar-1"));
    expect(within(drawer).getByText("alice")).toBeInTheDocument();
    expect(within(drawer).getByText("3")).toBeInTheDocument(); // revision
  });

  it("starts verification with the optimistic revision", async () => {
    renderPage();
    await screen.findByRole("button", { name: "dsar-1" });

    fireEvent.click(screen.getByRole("button", { name: "dsar-1" }));
    const action = await screen.findByRole("button", { name: "privacy.transition.toVerifying" });
    fireEvent.click(action);

    await waitFor(() =>
      expect(mocks.transition).toHaveBeenCalledWith(
        "dsar-1",
        expect.objectContaining({ target: "verifying", revision: 3 }),
      ),
    );
  });

  it("disables erase fulfillment during the cooling window and opens reject", async () => {
    renderPage();
    await screen.findByRole("button", { name: "dsar-2" });

    fireEvent.click(screen.getByRole("button", { name: "dsar-2" }));
    await screen.findByText("privacy.detail.title");

    const fulfill = await screen.findByRole("button", { name: "privacy.transition.fulfill" });
    expect(fulfill).toBeDisabled();

    fireEvent.click(screen.getByRole("button", { name: "privacy.transition.reject" }));
    expect(await screen.findByText("privacy.reject.title")).toBeInTheDocument();
    expect(screen.getByText("privacy.detail.coolingOpenHint")).toBeInTheDocument();
  });

  it("requires a rejection reason and submits the rejected transition", async () => {
    renderPage();
    await screen.findByRole("button", { name: "dsar-2" });

    fireEvent.click(screen.getByRole("button", { name: "dsar-2" }));
    await screen.findByText("privacy.detail.title");
    fireEvent.click(await screen.findByRole("button", { name: "privacy.transition.reject" }));

    const rejectTitle = await screen.findByText("privacy.reject.title");
    const rejectModal = rejectTitle.closest(".ant-modal") as HTMLElement;
    fireEvent.click(within(rejectModal).getByRole("button", { name: "privacy.reject.confirm" }));
    expect(await screen.findByText("privacy.validation.reasonRequired")).toBeInTheDocument();

    fireEvent.change(within(rejectModal).getByPlaceholderText("privacy.reject.reasonPlaceholder"), {
      target: { value: "identity could not be verified" },
    });
    fireEvent.click(within(rejectModal).getByRole("button", { name: "privacy.reject.confirm" }));

    await waitFor(() =>
      expect(mocks.transition).toHaveBeenCalledWith(
        "dsar-2",
        expect.objectContaining({
          target: "rejected",
          reason: "identity could not be verified",
          revision: 5,
        }),
      ),
    );
  });

  it("downloads the NDJSON export from an exportable row", async () => {
    renderPage();
    const exportButton = await screen.findByRole("button", { name: "privacy.detail.export" });
    fireEvent.click(exportButton);
    await waitFor(() => expect(mocks.download).toHaveBeenCalledWith("dsar-3"));
  });

  it("submits the erase dual-track review and renders the adjudicated scope", async () => {
    renderPage();
    await screen.findByRole("button", { name: "dsar-2" });

    fireEvent.click(screen.getByRole("button", { name: "dsar-2" }));
    await screen.findByText("privacy.detail.title");
    fireEvent.click(await screen.findByRole("button", { name: /privacy\.detail\.eraseReview/ }));

    const eraseTitle = await screen.findByText("privacy.eraseReview.title");
    const modal = eraseTitle.closest(".ant-modal") as HTMLElement;
    const categories = within(modal).getAllByPlaceholderText("privacy.eraseReview.category");
    fireEvent.change(categories[0], { target: { value: "profile" } });
    fireEvent.change(within(modal).getByPlaceholderText("privacy.eraseReview.targetId"), {
      target: { value: "u-1" },
    });
    fireEvent.change(categories[1], { target: { value: "billing" } });
    fireEvent.change(within(modal).getByPlaceholderText("privacy.eraseReview.legalBasis"), {
      target: { value: "GDPR 6(1)(c)" },
    });

    fireEvent.click(within(modal).getByRole("button", { name: "privacy.eraseReview.submit" }));

    await waitFor(() =>
      expect(mocks.review).toHaveBeenCalledWith("dsar-2", {
        targets: [{ category: "profile", targetId: "u-1" }],
        retentions: [{ category: "billing", legalBasis: "GDPR 6(1)(c)", blocks: false }],
      }),
    );
    // Result view replaces the form and offers a close action.
    expect(
      await screen.findByRole("button", { name: "privacy.actions.close" }),
    ).toBeInTheDocument();
  });

  it("hides write actions when the privacy:write permission is absent", async () => {
    permState.canWrite = false;
    renderPage();
    await screen.findByRole("button", { name: "dsar-1" });
    expect(screen.queryByRole("button", { name: "privacy.create.button" })).not.toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "dsar-1" }));
    await screen.findByText("privacy.detail.title");
    expect(
      screen.queryByRole("button", { name: "privacy.transition.toVerifying" }),
    ).not.toBeInTheDocument();
  });
});
