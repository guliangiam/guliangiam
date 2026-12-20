import { ConfigProvider } from "antd";
import { act, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { createMemoryRouter, RouterProvider } from "react-router-dom";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { useSessionStore } from "@/features/session/session-store";
import { HttpError } from "@/shared/api/http";
import i18n, { loadLanguageResources } from "@/shared/i18n";
import { createTestWrapper } from "@/test-utils/render";
import NotificationListPage from "./NotificationListPage";

const api = vi.hoisted(() => ({
  list: vi.fn<(...args: unknown[]) => Promise<unknown>>(),
  attempts: vi.fn<(...args: unknown[]) => Promise<unknown>>(),
  retry: vi.fn<(...args: unknown[]) => Promise<unknown>>(),
  getUsers: vi.fn<(...args: unknown[]) => Promise<unknown>>(),
  broadcast: vi.fn<(...args: unknown[]) => Promise<unknown>>(),
}));

vi.mock("@/shared/api/iam/client", () => ({
  iamListWithPagination: (...args: unknown[]) => api.list(...args),
}));
vi.mock("@/shared/api/iam/user", () => ({
  getUserOptions: (...args: unknown[]) => api.getUsers(...args),
}));
vi.mock("@/shared/api/iam/user-notification", () => ({
  broadcastNotification: (...args: unknown[]) => api.broadcast(...args),
}));
vi.mock("@/shared/api/iam/notification", () => ({
  listNotificationDeliveries: (...args: unknown[]) => api.list(...args),
  listNotificationAttempts: (...args: unknown[]) => api.attempts(...args),
  retryNotificationDelivery: (...args: unknown[]) => api.retry(...args),
  markNotificationRead: vi.fn<(id: string) => Promise<void>>(),
  markAllNotificationsRead: vi.fn<(organizationId: string) => Promise<void>>(),
}));
vi.mock("@/shared/api/iam/notification-events", () => ({
  listNotificationEvents: vi.fn<() => Promise<unknown[]>>().mockResolvedValue([]),
  listMyNotificationEvents: vi.fn<() => Promise<unknown[]>>().mockResolvedValue([]),
}));
vi.mock("@/shared/hooks/useResourceNames", () => ({
  useProviderNames: () => ({ nameMap: new Map() }),
}));

function renderPage() {
  const router = createMemoryRouter(
    [{ path: "/notifications", element: <NotificationListPage /> }],
    { initialEntries: ["/notifications"] },
  );
  return render(
    <ConfigProvider select={{ showSearch: true }} theme={{ token: { motion: false } }}>
      <RouterProvider router={router} />
    </ConfigProvider>,
    { wrapper: createTestWrapper() },
  );
}

async function openBroadcast(user: ReturnType<typeof userEvent.setup>) {
  await user.click(
    await screen.findByRole("button", {
      name: /发送通知|Send Notification|Benachrichtigung senden/,
    }),
  );
  return screen.findByRole("dialog");
}

async function fillBroadcast(
  user: ReturnType<typeof userEvent.setup>,
  existingDialog?: HTMLElement,
) {
  const dialog = existingDialog ?? (await openBroadcast(user));
  await waitFor(() => expect(api.getUsers).toHaveBeenCalledWith("org-1"));
  await act(async () => {
    await api.getUsers.mock.results[0].value;
  });
  const recipients = within(dialog).getByRole("combobox", { name: /接收人|Recipients|Empfänger/ });
  await user.type(recipients, "Demo");
  await user.click(await screen.findByText("Demo User (demo)"));
  await waitFor(() => expect(within(dialog).getByText(/Demo User/)).toBeInTheDocument());
  await user.type(within(dialog).getByLabelText(/标题|Title|Titel/), "Maintenance notice");
  await user.type(
    within(dialog).getByLabelText(/内容|Content|Inhalt/),
    "Scheduled maintenance tonight.",
  );
  return dialog;
}

function submitButton(dialog: HTMLElement) {
  return within(dialog).getByRole("button", { name: /^(发\s*送|Send|Senden)$/ });
}

describe("notification broadcast submission", () => {
  beforeEach(async () => {
    vi.clearAllMocks();
    await loadLanguageResources("en");
    await i18n.changeLanguage("en");
    useSessionStore.setState({
      account: { id: "admin-1", owner: "built-in", name: "admin", isAdmin: true },
      organization: {
        id: "org-1",
        name: "Demo",
        navItems: [],
        userNavItems: [],
        navGroupOrder: [],
      },
    });
    api.list.mockResolvedValue({ items: [], total: 0, page: 1, pageSize: 10 });
    api.getUsers.mockResolvedValue([{ id: "user-1", username: "demo", displayName: "Demo User" }]);
    api.broadcast.mockResolvedValue({ delivered: 1, failed: 0 });
  });

  it("localizes every visible broadcast label, option, placeholder and success summary", async () => {
    expect.hasAssertions();
    const user = userEvent.setup();
    api.broadcast.mockResolvedValue({ delivered: 1, failed: 1 });
    renderPage();
    const initialDialog = await openBroadcast(user);
    expect(within(initialDialog).getByText("Select users", { exact: true })).toBeInTheDocument();
    const dialog = await fillBroadcast(user, initialDialog);

    for (const text of [
      "Recipients",
      "Category",
      "Title",
      "Content",
      "Jump Link",
      "Allow Replies",
      "Cancel",
      "Send",
    ]) {
      expect(within(dialog).getByText(text, { exact: true })).toBeInTheDocument();
    }
    expect(dialog.textContent).not.toMatch(
      /发送通知|接收人|分类|标题|内容|跳转链接|允许回复|公告|系统|业务|安全|取消|选择用户/,
    );

    const category = within(dialog).getByRole("combobox", { name: "Category" });
    await user.click(category);
    for (const text of ["Announcement", "System", "Business", "Security"]) {
      await user.type(category, text);
      expect(await screen.findByRole("option", { name: text, exact: true })).toBeInTheDocument();
      await user.clear(category);
    }

    await user.click(submitButton(dialog));
    expect(await screen.findByText("Delivered: 1; failed: 1.")).toBeInTheDocument();
    await waitFor(() => expect(screen.queryByRole("dialog")).not.toBeInTheDocument());
  });

  it("keeps the modal pending and prevents concurrent submissions until the promise settles", async () => {
    expect.hasAssertions();
    let resolveBroadcast!: (value: { delivered: number; failed: number }) => void;
    api.broadcast.mockReturnValue(
      new Promise((resolve) => {
        resolveBroadcast = resolve;
      }),
    );
    const user = userEvent.setup();
    renderPage();
    const dialog = await fillBroadcast(user);
    const button = submitButton(dialog);

    fireEvent.click(button);
    fireEvent.click(button);
    await waitFor(() => expect(api.broadcast).toHaveBeenCalledTimes(1));
    expect(button).toBeDisabled();
    expect(dialog).toBeInTheDocument();
    expect(within(dialog).getByRole("button", { name: "Cancel" })).toBeDisabled();
    expect(within(dialog).queryByRole("button", { name: "Close" })).not.toBeInTheDocument();

    await act(async () => resolveBroadcast({ delivered: 1, failed: 0 }));
    await waitFor(() => expect(screen.queryByRole("dialog")).not.toBeInTheDocument());
    expect(api.broadcast).toHaveBeenCalledWith({
      userIds: ["user-1"],
      category: "announcement",
      title: "Maintenance notice",
      content: "Scheduled maintenance tonight.",
      link: undefined,
      allowReply: false,
    });
  });

  it("writes a structured 422 rejection onto the matching form field", async () => {
    expect.hasAssertions();
    const error = new HttpError(422, {});
    error.details = { field: "title" };
    api.broadcast.mockRejectedValue(error);
    const user = userEvent.setup();
    renderPage();
    const dialog = await fillBroadcast(user);

    await user.click(submitButton(dialog));
    expect(await screen.findByText("Please check the value of Title.")).toBeInTheDocument();
    expect(within(dialog).getByLabelText("Title").closest(".ant-form-item")).toHaveClass(
      "ant-form-item-has-error",
    );
    expect(dialog).toBeInTheDocument();
    await waitFor(() => expect(submitButton(dialog)).not.toBeDisabled());
  });

  it("localizes a network failure in a non-English locale and allows a successful retry", async () => {
    expect.hasAssertions();
    await loadLanguageResources("de");
    await i18n.changeLanguage("de");
    api.broadcast.mockRejectedValueOnce(new TypeError("Failed to fetch"));
    const user = userEvent.setup();
    renderPage();
    const dialog = await fillBroadcast(user);

    await user.click(submitButton(dialog));
    expect(
      await screen.findByText("Die Benachrichtigung konnte nicht gesendet werden."),
    ).toBeInTheDocument();
    expect(screen.queryByText("Failed to fetch")).not.toBeInTheDocument();
    expect(dialog).toBeInTheDocument();
    expect(within(dialog).getByLabelText("Titel")).toHaveValue("Maintenance notice");
    expect(within(dialog).getByLabelText("Inhalt")).toHaveValue("Scheduled maintenance tonight.");
    await waitFor(() => expect(submitButton(dialog)).not.toBeDisabled());

    await user.click(submitButton(dialog));
    await waitFor(() => expect(api.broadcast).toHaveBeenCalledTimes(2));
    await waitFor(() => expect(screen.queryByRole("dialog")).not.toBeInTheDocument());
  });

  it("localizes an unmapped HTTP rejection in a non-English locale", async () => {
    expect.hasAssertions();
    await loadLanguageResources("de");
    await i18n.changeLanguage("de");
    api.broadcast.mockRejectedValue(new HttpError(400, { code: "invalid_argument" }));
    const user = userEvent.setup();
    renderPage();
    const dialog = await fillBroadcast(user);

    await user.click(submitButton(dialog));
    expect(
      await screen.findByText("Die Benachrichtigung konnte nicht gesendet werden."),
    ).toBeInTheDocument();
    expect(screen.queryByText("Operation failed")).not.toBeInTheDocument();
    expect(dialog).toBeInTheDocument();
    expect(within(dialog).getByLabelText("Titel")).toHaveValue("Maintenance notice");
    expect(within(dialog).getByLabelText("Inhalt")).toHaveValue("Scheduled maintenance tonight.");
    await waitFor(() => expect(submitButton(dialog)).not.toBeDisabled());
  });
});

describe("notification delivery ledger", () => {
  const delivery = {
    id: "dlv-1",
    organizationId: "org-1",
    eventId: "evt-1",
    eventType: "user.password.reset",
    userId: "user-1",
    channel: "email",
    providerId: "smtp",
    providerKind: "smtp",
    templateVersionId: "ver-1",
    templateLocale: "en",
    renderSource: "template",
    subject: "Reset",
    content: "Body",
    recipientMasked: "a***@example.com",
    recipientSet: true,
    status: "dead",
    attempts: 3,
    maxAttempts: 3,
    lastErrorCode: "smtp_rejected",
    lastError: "mailbox unavailable",
    deadAt: "2026-12-19T10:00:00Z",
    sentAt: null,
    createdAt: "2026-12-19T09:55:00Z",
    updatedAt: "2026-12-19T10:00:00Z",
    revision: 3,
  };

  beforeEach(async () => {
    vi.clearAllMocks();
    await loadLanguageResources("en");
    await i18n.changeLanguage("en");
    useSessionStore.setState({
      account: { id: "admin-1", owner: "built-in", name: "admin", isAdmin: true },
      organization: {
        id: "org-1",
        name: "Demo",
        navItems: [],
        userNavItems: [],
        navGroupOrder: [],
      },
    });
    api.list.mockResolvedValue({ items: [delivery], total: 1, page: 1, pageSize: 20 });
    api.attempts.mockResolvedValue([
      {
        id: "att-1",
        deliveryId: "dlv-1",
        attemptNo: 1,
        providerId: "smtp",
        providerKind: "smtp",
        status: "failed",
        errorClass: "permanent",
        providerMessageId: "smtp-msg-1",
        latencyMs: 120,
        createdAt: "2026-12-19T09:56:00Z",
      },
    ]);
    api.retry.mockResolvedValue({
      requested: 1,
      enqueued: ["dlv-1"],
      failed: [],
      errors: [],
    });
  });

  it("shows only the masked recipient and the failure summary", async () => {
    renderPage();
    expect(await screen.findByText("a***@example.com")).toBeInTheDocument();
    expect(screen.queryByText("alice@example.com")).not.toBeInTheDocument();
    expect(screen.getByText(/smtp_rejected: mailbox unavailable/)).toBeInTheDocument();
    expect(screen.getByText("3/3")).toBeInTheDocument();
  });

  it("loads attempt details on demand", async () => {
    const user = userEvent.setup();
    renderPage();
    await user.click(await screen.findByRole("button", { name: "Attempts" }));
    expect(await screen.findByText("smtp-msg-1")).toBeInTheDocument();
    expect(api.attempts).toHaveBeenCalledWith("dlv-1");
    expect(screen.getByText("Permanent")).toBeInTheDocument();
  });

  it("requires an audited reason before replaying a dead delivery", async () => {
    const user = userEvent.setup();
    renderPage();
    await user.click(await screen.findByRole("button", { name: "Replay" }));
    const dialog = await screen.findByRole("dialog");
    const confirm = within(dialog).getByRole("button", { name: "Replay" });
    expect(confirm).toBeDisabled();
    await user.type(within(dialog).getByLabelText("Reason"), "provider incident resolved");
    await waitFor(() => expect(confirm).not.toBeDisabled());
    await user.click(confirm);
    await waitFor(() =>
      expect(api.retry).toHaveBeenCalledWith("dlv-1", "provider incident resolved"),
    );
    expect(await screen.findByText("Re-enqueued 1 delivery(ies)")).toBeInTheDocument();
  });

  it("disables replay for deliveries that are already sent", async () => {
    api.list.mockResolvedValue({
      items: [{ ...delivery, status: "sent", sentAt: "2026-12-19T10:00:00Z", lastError: "" }],
      total: 1,
      page: 1,
      pageSize: 20,
    });
    renderPage();
    const replay = await screen.findByRole("button", { name: "Replay" });
    expect(replay).toBeDisabled();
  });
});
