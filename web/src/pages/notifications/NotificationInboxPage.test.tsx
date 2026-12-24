import type * as NotificationApi from "@/shared/api/iam/user-notification";
import type { getOwnProfile } from "@/shared/api/iam/auth-selfprofile";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import i18n, { loadLanguageResources } from "@/shared/i18n";
import { createTestWrapper } from "@/test-utils/render";
import { MemoryRouter } from "react-router-dom";
import NotificationInboxPage from "./NotificationInboxPage";

const api = vi.hoisted(() => ({
  list: vi.fn<typeof NotificationApi.listMyNotifications>(),
  markRead: vi.fn<typeof NotificationApi.markMyNotificationRead>(),
  markUnread: vi.fn<typeof NotificationApi.markMyNotificationUnread>(),
  delete: vi.fn<typeof NotificationApi.deleteMyNotification>(),
  batchDelete: vi.fn<typeof NotificationApi.batchDeleteMyNotifications>(),
  batchRead: vi.fn<typeof NotificationApi.batchMarkMyNotificationsRead>(),
  markAll: vi.fn<typeof NotificationApi.markAllMyNotificationsRead>(),
  replies: vi.fn<typeof NotificationApi.listMyNotificationReplies>(),
  reply: vi.fn<typeof NotificationApi.replyToMyNotification>(),
  preferences: vi.fn<typeof NotificationApi.listMyNotificationPreferences>(),
  updatePreferences: vi.fn<typeof NotificationApi.updateMyNotificationPreferences>(),
  bindings: vi.fn<typeof NotificationApi.listMyNotificationChannelBindings>(),
  deleteBinding: vi.fn<typeof NotificationApi.deleteMyNotificationChannelBinding>(),
  upsertBinding: vi.fn<typeof NotificationApi.upsertMyNotificationChannelBinding>(),
}));

const authApi = vi.hoisted(() => ({
  getOwnProfile: vi.fn<typeof getOwnProfile>(),
}));

vi.mock("@/features/notifications/useUnreadNotificationCount", () => ({
  useUnreadNotificationCount: () => ({ data: 1 }),
}));

vi.mock("@/shared/api/iam/auth-selfprofile", () => ({
  getOwnProfile: authApi.getOwnProfile,
}));

vi.mock("@/shared/api/iam/user-notification", () => ({
  listMyNotifications: api.list,
  markMyNotificationRead: api.markRead,
  markMyNotificationUnread: api.markUnread,
  deleteMyNotification: api.delete,
  batchDeleteMyNotifications: api.batchDelete,
  batchMarkMyNotificationsRead: api.batchRead,
  markAllMyNotificationsRead: api.markAll,
  listMyNotificationReplies: api.replies,
  replyToMyNotification: api.reply,
  listMyNotificationPreferences: api.preferences,
  updateMyNotificationPreferences: api.updatePreferences,
  listMyNotificationChannelBindings: api.bindings,
  deleteMyNotificationChannelBinding: api.deleteBinding,
  upsertMyNotificationChannelBinding: api.upsertBinding,
}));

describe("NotificationInboxPage list rendering", () => {
  beforeEach(async () => {
    vi.clearAllMocks();
    await loadLanguageResources("zh-CN");
    await i18n.changeLanguage("zh-CN");
    api.list.mockResolvedValue({
      items: [
        {
          id: "notification-1",
          category: "system",
          title: "维护通知",
          content: "今晚进行计划维护。",
          isRead: false,
          createdAt: "2026-11-29T01:00:00.000Z",
          allowReply: false,
        },
      ],
      total: 1,
      page: 1,
      pageSize: 20,
    });
    api.preferences.mockResolvedValue([]);
    api.bindings.mockResolvedValue([]);
    api.replies.mockResolvedValue([]);
    authApi.getOwnProfile.mockResolvedValue({
      email: "admin@example.com",
      emailVerified: true,
      phone: "",
      phoneVerified: false,
    });
  });

  it("renders notification actions without the deprecated List warning", async () => {
    const consoleErrors = vi.spyOn(console, "error").mockImplementation(() => undefined);
    try {
      render(<NotificationInboxPage />, { wrapper: createTestWrapper() });

      expect(await screen.findByText("维护通知")).toBeInTheDocument();
      expect(screen.getByRole("button", { name: "标记为已读" })).toBeInTheDocument();
      expect(screen.getByRole("button", { name: "详情" })).toBeInTheDocument();
      expect(screen.getByRole("button", { name: "删除" })).toBeInTheDocument();
      expect(consoleErrors.mock.calls.flat().join("\n")).not.toContain("[antd: List]");
    } finally {
      consoleErrors.mockRestore();
    }
  });

  it("clears selected notifications when the unread filter changes", async () => {
    const user = userEvent.setup();
    render(<NotificationInboxPage />, { wrapper: createTestWrapper() });
    expect(await screen.findByText("维护通知")).toBeInTheDocument();

    await user.click(screen.getAllByRole("checkbox")[1]);
    expect(await screen.findByRole("button", { name: /批量删除/ })).toBeInTheDocument();

    await user.click(screen.getByRole("switch"));
    await waitFor(() =>
      expect(screen.queryByRole("button", { name: /批量删除/ })).not.toBeInTheDocument(),
    );
  });

  it("marks the selected notifications read in one action", async () => {
    const user = userEvent.setup();
    api.batchRead.mockResolvedValue(1);
    render(<NotificationInboxPage />, { wrapper: createTestWrapper() });
    expect(await screen.findByText("维护通知")).toBeInTheDocument();

    await user.click(screen.getAllByRole("checkbox")[1]);
    const bulk = screen.getByRole("button", { name: /标记所选已读 \(1\)/ });
    await user.click(bulk);

    await waitFor(() => expect(api.batchRead).toHaveBeenCalledWith(["notification-1"]));
    expect(await screen.findByText("已将 1 条通知标记为已读")).toBeInTheDocument();
  });

  it("marks the IM channel binding placeholder as a planned, non-operational capability", async () => {
    const user = userEvent.setup();
    const Providers = createTestWrapper();
    render(<NotificationInboxPage />, {
      wrapper: ({ children }) => (
        <MemoryRouter>
          <Providers>{children}</Providers>
        </MemoryRouter>
      ),
    });
    expect(await screen.findByText("维护通知")).toBeInTheDocument();

    await user.click(screen.getByRole("tab", { name: "渠道绑定" }));

    const alert = await screen.findByRole("alert");
    // GAP-N-07/J-32: unified status vocabulary instead of an unbadged alert.
    expect(within(alert).getByText("规划中（仅结构）")).toBeInTheDocument();
    expect(within(alert).getByText(/IM 渠道绑定验证将在二期开放/)).toBeInTheDocument();
    expect(
      within(alert).getByText("规划中（仅结构）").closest("[data-capability-status]"),
    ).toHaveAttribute("data-capability-status", "planning");
  });
});
