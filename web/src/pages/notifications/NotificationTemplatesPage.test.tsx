import { ConfigProvider } from "antd";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { useSessionStore } from "@/features/session/session-store";
import i18n, { loadLanguageResources } from "@/shared/i18n";
import { createTestWrapper } from "@/test-utils/render";
import NotificationTemplatesPage from "./NotificationTemplatesPage";

const api = vi.hoisted(() => ({
  list: vi.fn<(...args: unknown[]) => Promise<unknown>>(),
  get: vi.fn<(...args: unknown[]) => Promise<unknown>>(),
  create: vi.fn<(...args: unknown[]) => Promise<unknown>>(),
  updateDraft: vi.fn<(...args: unknown[]) => Promise<unknown>>(),
  transition: vi.fn<(...args: unknown[]) => Promise<unknown>>(),
  preview: vi.fn<(...args: unknown[]) => Promise<unknown>>(),
}));

vi.mock("@/shared/api/iam/notification-governance", () => ({
  listNotificationTemplates: (...args: unknown[]) => api.list(...args),
  getNotificationTemplate: (...args: unknown[]) => api.get(...args),
  createNotificationTemplate: (...args: unknown[]) => api.create(...args),
  updateNotificationTemplateDraft: (...args: unknown[]) => api.updateDraft(...args),
  transitionNotificationTemplate: (...args: unknown[]) => api.transition(...args),
  previewNotificationTemplate: (...args: unknown[]) => api.preview(...args),
}));

vi.mock("@/shared/hooks/usePermissions", () => ({
  usePermissions: () => ({ isLoading: false, hasAction: () => true, hasResource: () => true }),
}));

vi.mock("@/shared/api/iam/notification-events", () => ({
  listNotificationEvents: vi.fn<() => Promise<unknown[]>>().mockResolvedValue([
    {
      eventKey: "user.registered",
      category: "system",
      defaultChannels: ["inapp", "email"],
      mandatory: false,
      fallbackEligible: false,
      templateKey: "user.registered",
    },
    {
      eventKey: "user.password.reset",
      category: "security",
      defaultChannels: ["inapp", "email", "sms"],
      mandatory: true,
      fallbackEligible: true,
      templateKey: "user.password.reset",
    },
  ]),
  listMyNotificationEvents: vi.fn<() => Promise<unknown[]>>().mockResolvedValue([]),
}));

const publishedVersion = {
  id: "ver-2",
  templateId: "tpl-1",
  version: 2,
  status: "published",
  subjectTemplate: "Reset your password",
  bodyTemplate: "Hi {{name}}, reset here: /reset",
  format: "text",
  variables: [{ name: "name", type: "string", required: true, example: "Ada" }],
  smsTemplateCode: "",
  linkPattern: "/reset",
  checksum: "abcdef1234567890",
  reviewedBy: "reviewer",
  publishedAt: "2026-12-18T10:00:00Z",
  retiredAt: null,
  createdAt: "2026-12-17T10:00:00Z",
  updatedAt: "2026-12-18T10:00:00Z",
};

const template = {
  id: "tpl-1",
  organizationId: "org-1",
  eventType: "user.password.reset",
  channel: "email",
  locale: "en",
  version: publishedVersion,
  versions: [
    publishedVersion,
    {
      ...publishedVersion,
      id: "ver-1",
      version: 1,
      status: "retired",
      retiredAt: "2026-12-18T09:00:00Z",
    },
  ],
  createdAt: "2026-12-17T10:00:00Z",
  updatedAt: "2026-12-18T10:00:00Z",
  revision: 2,
};

function renderPage() {
  return render(
    <ConfigProvider theme={{ token: { motion: false } }}>
      <NotificationTemplatesPage />
    </ConfigProvider>,
    { wrapper: createTestWrapper() },
  );
}

describe("notification template center", () => {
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
    api.list.mockResolvedValue({ items: [template], total: 1, page: 1, pageSize: 20 });
    api.get.mockResolvedValue(template);
    api.create.mockResolvedValue({ ...template, id: "tpl-2" });
    api.updateDraft.mockResolvedValue(undefined);
    api.transition.mockResolvedValue(undefined);
    api.preview.mockResolvedValue({
      eventKey: "user.password.reset",
      channels: [],
      suppressed: [],
    });
  });

  it("lists templates with their current version and status", async () => {
    renderPage();
    expect(await screen.findByText("user.password.reset")).toBeInTheDocument();
    expect(screen.getByText("v2")).toBeInTheDocument();
    expect(screen.getByText("Published")).toBeInTheDocument();
    expect(screen.getByText("Email")).toBeInTheDocument();
  });

  it("keeps published versions read-only and offers a new draft instead", async () => {
    const user = userEvent.setup();
    renderPage();
    await user.click(await screen.findByRole("button", { name: "Manage" }));
    const drawer = await screen.findByRole("dialog");
    expect(await within(drawer).findByText(/Published versions are read-only/)).toBeInTheDocument();
    expect(within(drawer).queryByRole("button", { name: "Save draft" })).not.toBeInTheDocument();
    expect(
      within(drawer).getAllByRole("button", { name: "New draft from this version" }).length,
    ).toBeGreaterThan(0);
    expect((await within(drawer).findAllByText(/Reset your password/)).length).toBeGreaterThan(0);
    expect(within(drawer).getByText("Hi Ada, reset here: /reset")).toBeInTheDocument();
  });

  it("publishes an in-review version with the reviewer recorded", async () => {
    api.get.mockResolvedValue({
      ...template,
      version: { ...publishedVersion, status: "in_review" },
      versions: [{ ...publishedVersion, status: "in_review" }],
    });
    const user = userEvent.setup();
    renderPage();
    await user.click(await screen.findByRole("button", { name: "Manage" }));
    const drawer = await screen.findByRole("dialog");
    await user.click(await within(drawer).findByRole("button", { name: "Publish" }));
    const reviewedBy = await screen.findByLabelText("Reviewed by");
    const modal = reviewedBy.closest(".ant-modal") as HTMLElement;
    await user.type(reviewedBy, "security-lead");
    await user.click(within(modal).getByRole("button", { name: "Publish" }));
    await waitFor(() =>
      expect(api.transition).toHaveBeenCalledWith("tpl-1", "ver-2", "publish", {
        reviewedBy: "security-lead",
        organizationId: "org-1",
      }),
    );
  });

  it("creates a draft with the entered copy and locale", async () => {
    const user = userEvent.setup();
    renderPage();
    await user.click(await screen.findByRole("button", { name: /New template/ }));
    const subjectInput = await screen.findByLabelText("Subject template");
    const dialog = subjectInput.closest(".ant-modal") as HTMLElement;
    await user.type(subjectInput, "Welcome");
    const bodyInput = within(dialog).getByLabelText("Body template");
    await user.click(bodyInput);
    await user.paste("Hi {{name}}");
    await user.click(within(dialog).getByRole("button", { name: "Create template" }));

    await waitFor(() => expect(api.create).toHaveBeenCalledTimes(1));
    expect(api.create.mock.calls[0][0]).toMatchObject({
      organizationId: "org-1",
      eventType: "user.registered",
      channel: "email",
      locale: "zh-CN",
      content: { subjectTemplate: "Welcome", bodyTemplate: "Hi {{name}}", format: "text" },
    });
  });
});
