import { render, screen } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import i18n, { loadLanguageResources } from "@/shared/i18n";
import { createTestWrapper } from "@/test-utils/render";
import NotificationInboxPage from "./NotificationInboxPage";

const api = vi.hoisted(() => ({
  list: vi.fn(),
  markRead: vi.fn(),
  markUnread: vi.fn(),
  delete: vi.fn(),
  batchDelete: vi.fn(),
  markAll: vi.fn(),
  replies: vi.fn(),
  reply: vi.fn(),
  preferences: vi.fn(),
  updatePreferences: vi.fn(),
  bindings: vi.fn(),
  deleteBinding: vi.fn(),
  upsertBinding: vi.fn(),
}));

vi.mock("@/features/notifications/useUnreadNotificationCount", () => ({
  useUnreadNotificationCount: () => ({ data: 1 }),
}));

vi.mock("@/shared/api/iam/user-notification", () => ({
  listMyNotifications: api.list,
  markMyNotificationRead: api.markRead,
  markMyNotificationUnread: api.markUnread,
  deleteMyNotification: api.delete,
  batchDeleteMyNotifications: api.batchDelete,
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
});
