import { ConfigProvider } from "antd";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { MemoryRouter } from "react-router-dom";
import { beforeEach, describe, expect, it, vi } from "vitest";
import i18n, { loadLanguageResources } from "@/shared/i18n";
import { createTestWrapper } from "@/test-utils/render";
import { NotificationSubscriptionsPanel } from "./NotificationSubscriptionsPanel";

const api = vi.hoisted(() => ({
  list: vi.fn<(...args: unknown[]) => Promise<unknown>>(),
  update: vi.fn<(...args: unknown[]) => Promise<unknown>>(),
  profile: vi.fn<(...args: unknown[]) => Promise<unknown>>(),
  bindings: vi.fn<(...args: unknown[]) => Promise<unknown>>(),
}));

vi.mock("@/shared/api/iam/notification-governance", () => ({
  listMyNotificationSubscriptions: (...args: unknown[]) => api.list(...args),
  updateMyNotificationSubscriptions: (...args: unknown[]) => api.update(...args),
}));
vi.mock("@/shared/api/iam/auth-selfprofile", () => ({
  getOwnProfile: (...args: unknown[]) => api.profile(...args),
}));
vi.mock("@/shared/api/iam/user-notification", () => ({
  listMyNotificationChannelBindings: (...args: unknown[]) => api.bindings(...args),
}));
vi.mock("@/shared/api/iam/notification-events", () => ({
  listNotificationEvents: vi.fn<() => Promise<unknown[]>>().mockResolvedValue([]),
  listMyNotificationEvents: vi.fn<() => Promise<unknown[]>>().mockResolvedValue([
    {
      eventKey: "auth.password.changed",
      category: "security",
      defaultChannels: ["inapp", "email"],
      mandatory: true,
      fallbackEligible: true,
      templateKey: "auth.password.changed",
    },
    {
      eventKey: "tickets.created",
      category: "feedback",
      defaultChannels: ["inapp", "email"],
      mandatory: false,
      fallbackEligible: false,
      templateKey: "tickets.created",
    },
  ]),
}));

function renderPanel() {
  return render(
    <MemoryRouter>
      <ConfigProvider theme={{ token: { motion: false } }}>
        <NotificationSubscriptionsPanel />
      </ConfigProvider>
    </MemoryRouter>,
    { wrapper: createTestWrapper() },
  );
}

describe("event notification subscriptions", () => {
  beforeEach(async () => {
    vi.clearAllMocks();
    await loadLanguageResources("en");
    await i18n.changeLanguage("en");
    api.list.mockResolvedValue([
      { eventType: "auth.password.changed", channel: "inapp", enabled: true },
      { eventType: "auth.password.changed", channel: "email", enabled: true },
      { eventType: "tickets.created", channel: "inapp", enabled: true },
      { eventType: "tickets.created", channel: "email", enabled: true },
    ]);
    api.profile.mockResolvedValue({
      id: "user-1",
      username: "demo",
      email: "demo@example.com",
      phone: "+8613800000000",
      emailVerified: true,
      phoneVerified: true,
      profile: {},
    });
    api.bindings.mockResolvedValue([]);
    api.update.mockResolvedValue(undefined);
  });

  it("keeps mandatory events read-only and in-app always on", async () => {
    renderPanel();
    expect(await screen.findByText("auth.password.changed")).toBeInTheDocument();
    // 必达类别与站内信用只读标签说明，不渲染不可操作的禁用开关。
    expect(screen.queryByRole("switch", { name: "auth.password.changed email" })).toBeNull();
    expect(screen.queryByRole("switch", { name: "tickets.created inapp" })).toBeNull();
    expect(screen.getByRole("switch", { name: "tickets.created email" })).toBeEnabled();
  });

  it("saves only non-mandatory event switches and skips in-app", async () => {
    const user = userEvent.setup();
    renderPanel();
    const emailSwitch = await screen.findByRole("switch", {
      name: "tickets.created email",
    });
    await user.click(emailSwitch);
    await user.click(screen.getByRole("button", { name: "Save subscriptions" }));

    await waitFor(() => expect(api.update).toHaveBeenCalledTimes(1));
    expect(api.update.mock.calls[0][0]).toEqual([
      { eventType: "tickets.created", channel: "email", enabled: false },
    ]);
    expect(await screen.findByText("Subscriptions saved")).toBeInTheDocument();
  });

  it("offers an actionable verify link instead of a dead disabled switch when email is unverified", async () => {
    api.profile.mockResolvedValue({
      id: "user-1",
      username: "demo",
      email: "demo@example.com",
      emailVerified: false,
      profile: {},
    });
    renderPanel();
    expect(await screen.findByText(/Email is missing or not verified/)).toBeInTheDocument();
    expect(screen.queryByRole("switch", { name: "tickets.created email" })).toBeNull();
    expect(screen.getAllByRole("link", { name: "Verify now" }).length).toBeGreaterThan(0);
  });
});
