import { ConfigProvider } from "antd";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { useSessionStore } from "@/features/session/session-store";
import i18n, { loadLanguageResources } from "@/shared/i18n";
import { createTestWrapper } from "@/test-utils/render";
import NotificationPoliciesPage from "./NotificationPoliciesPage";

const api = vi.hoisted(() => ({
  list: vi.fn<(...args: unknown[]) => Promise<unknown>>(),
  upsert: vi.fn<(...args: unknown[]) => Promise<unknown>>(),
  remove: vi.fn<(...args: unknown[]) => Promise<unknown>>(),
}));

vi.mock("@/shared/api/iam/notification-governance", () => ({
  listNotificationChannelPolicies: (...args: unknown[]) => api.list(...args),
  upsertNotificationChannelPolicy: (...args: unknown[]) => api.upsert(...args),
  deleteNotificationChannelPolicy: (...args: unknown[]) => api.remove(...args),
}));

vi.mock("@/shared/hooks/usePermissions", () => ({
  usePermissions: () => ({ isLoading: false, hasAction: () => true, hasResource: () => true }),
}));

vi.mock("@/shared/api/iam/notification-events", () => ({
  listNotificationEvents: vi.fn<() => Promise<unknown[]>>().mockResolvedValue([
    {
      eventKey: "auth.password.changed",
      category: "security",
      defaultChannels: ["inapp", "email", "sms"],
      mandatory: true,
      fallbackEligible: true,
      templateKey: "auth.password.changed",
    },
    {
      eventKey: "user.registered",
      category: "system",
      defaultChannels: ["inapp", "email"],
      mandatory: false,
      fallbackEligible: false,
      templateKey: "user.registered",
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
  listMyNotificationEvents: vi.fn<() => Promise<unknown[]>>().mockResolvedValue([]),
}));

function renderPage() {
  return render(
    <ConfigProvider theme={{ token: { motion: false } }}>
      <NotificationPoliciesPage />
    </ConfigProvider>,
    { wrapper: createTestWrapper() },
  );
}

async function openEditor(eventType: string) {
  const user = userEvent.setup();
  const cell = await screen.findByText(eventType);
  const row = cell.closest("tr")!;
  await user.click(within(row).getByRole("button", { name: "Edit" }));
  return { user, drawer: await screen.findByRole("dialog") };
}

describe("notification channel policies", () => {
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
    api.list.mockResolvedValue([]);
    api.upsert.mockImplementation((_eventType: string, payload: unknown) => ({
      organizationId: "org-1",
      eventType: _eventType,
      ...(payload as object),
      updatedAt: "2026-12-19T10:00:00Z",
      revision: 1,
    }));
    api.remove.mockResolvedValue(undefined);
  });

  it("renders the platform plan and the non-removable in-app fallback", async () => {
    renderPage();
    expect(await screen.findByText("auth.password.changed")).toBeInTheDocument();
    expect(screen.getAllByText("Platform mandatory").length).toBeGreaterThan(0);

    const { drawer } = await openEditor("auth.password.changed");
    expect(within(drawer).getByText("Platform mandatory")).toBeInTheDocument();
    expect(within(drawer).getByText(/Always enabled and delivered last/)).toBeInTheDocument();
    expect(within(drawer).getByRole("switch", { name: "Escalate to mandatory" })).toBeDisabled();
  });

  it("saves a reordered plan and renumbers positions", async () => {
    renderPage();
    const { user, drawer } = await openEditor("auth.password.changed");
    await user.click(within(drawer).getByRole("button", { name: "Move down email" }));
    await user.click(within(drawer).getByRole("button", { name: "Save policy" }));

    await waitFor(() => expect(api.upsert).toHaveBeenCalledTimes(1));
    const [eventType, payload, organizationId] = api.upsert.mock.calls[0];
    expect(eventType).toBe("auth.password.changed");
    expect(organizationId).toBe("org-1");
    expect(payload).toMatchObject({
      items: [
        { channel: "sms", position: 0 },
        { channel: "email", position: 1 },
      ],
    });
  });

  it("blocks saving when the tenant removes every external channel", async () => {
    renderPage();
    const { user, drawer } = await openEditor("user.registered");
    await user.click(within(drawer).getByRole("button", { name: "Remove channel email" }));
    expect(within(drawer).getByText(/Keep at least one external channel/)).toBeInTheDocument();
    expect(within(drawer).getByRole("button", { name: "Save policy" })).toBeDisabled();
  });

  it("removes a tenant override through the reset action", async () => {
    api.list.mockResolvedValue([
      {
        organizationId: "org-1",
        eventType: "tickets.created",
        enabled: true,
        mandatoryEscalate: false,
        fallbackEligible: null,
        items: [{ channel: "email", position: 0, priority: 0, weight: 0, providerGroup: "" }],
        updatedAt: "2026-12-19T10:00:00Z",
        revision: 1,
      },
    ]);
    const user = userEvent.setup();
    renderPage();
    const cell = await screen.findByText("tickets.created");
    const row = cell.closest("tr")!;
    await waitFor(() => expect(within(row).getByText("Overridden")).toBeInTheDocument());
    await user.click(within(row).getByRole("button", { name: "Reset to default" }));
    await user.click(await screen.findByRole("button", { name: "OK" }));
    await waitFor(() => expect(api.remove).toHaveBeenCalledWith("tickets.created", "org-1"));
  });
});
