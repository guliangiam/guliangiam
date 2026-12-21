import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { App } from "antd";
import { QueryClientProvider } from "@tanstack/react-query";
import { createMemoryRouter, RouterProvider } from "react-router-dom";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { useSessionStore } from "@/features/session/session-store";
import { createTestQueryClient } from "@/test-utils/render";
import TicketCreatePage from "./TicketCreatePage";

/**
 * 工单创建页把「反馈悬浮按钮」和「手工提单」合并成同一个表单：
 * displayName 必须联动生成 name、平台管理员必须带上所选租户、普通成员不得
 * 自带 organizationId（否则等于自选租户）。这些都是安全相关行为。
 */

const mockCreateIamTicket = vi.fn<(payload: unknown) => Promise<unknown>>();
const mockNormalizeSlug = vi.fn<(value?: string) => string>((value) =>
  String(value ?? "")
    .trim()
    .toLowerCase()
    .replace(/\s+/g, "-"),
);

vi.mock("react-i18next", () => ({
  useTranslation: () => ({ t: (key: string) => key, i18n: { language: "en" } }),
}));

vi.mock("@/shared/api/iam", async (importOriginal) => {
  const actual = await importOriginal<typeof import("@/shared/api/iam")>();
  return {
    ...actual,
    createIamTicket: (payload: unknown) => mockCreateIamTicket(payload),
  };
});

vi.mock("@/shared/api/http", async (importOriginal) => {
  const actual = await importOriginal<typeof import("@/shared/api/http")>();
  return {
    ...actual,
    requestBlob: vi.fn<() => Promise<unknown>>(),
  };
});

vi.mock("@/pages/applications/application-helpers", () => ({
  normalizeSlug: (value?: string) => mockNormalizeSlug(value),
}));

vi.mock("@/shared/ui/OrganizationSelect", () => ({
  // Form.Item 会把 value/onChange 注入子控件，受控 mock 才能通过必填校验。
  OrganizationSelect: ({
    value,
    onChange,
  }: {
    value?: string;
    onChange?: (next: string) => void;
  }) => (
    <input
      aria-label="organization-select"
      value={value ?? ""}
      onChange={(event) => onChange?.(event.target.value)}
    />
  ),
}));

function renderPage(search = "") {
  const queryClient = createTestQueryClient();
  const invalidateSpy = vi.spyOn(queryClient, "invalidateQueries");
  const router = createMemoryRouter(
    [
      {
        path: "/tickets/new",
        element: (
          <QueryClientProvider client={queryClient}>
            <App component={false}>
              <TicketCreatePage />
            </App>
          </QueryClientProvider>
        ),
      },
      { path: "/tickets", element: <div>ticket list</div> },
    ],
    { initialEntries: [`/tickets/new${search}`] },
  );
  return { ...render(<RouterProvider router={router} />), invalidateSpy };
}

function signedInAs(owner: string, name: string, organizationId = "org-1") {
  useSessionStore.setState({
    account: { owner, name, displayName: name, isAdmin: owner === "built-in" } as never,
    organization: {
      id: organizationId,
      name: organizationId,
      displayName: organizationId,
      navItems: [],
      userNavItems: [],
    },
    impersonatedUser: null,
  });
}

async function fillRequiredFields() {
  const user = userEvent.setup();
  const orgSelect = screen.queryByLabelText("organization-select");
  if (orgSelect) await user.type(orgSelect, "org-9");
  await user.type(screen.getByPlaceholderText("e.g. ticket-1"), "ticket-9");
  await user.type(screen.getByPlaceholderText("ticket.displayNamePlaceholder"), "Printer broken");
  return user;
}

beforeEach(() => {
  vi.clearAllMocks();
  mockCreateIamTicket.mockResolvedValue({ id: "ticket-9" });
  signedInAs("built-in", "admin");
});

describe("TicketCreatePage", () => {
  it("renders the create form with the org-request type preselected", async () => {
    renderPage();

    expect(await screen.findByText("ticket.createTitle")).toBeInTheDocument();
    expect(screen.getByDisplayValue("org_request")).toBeInTheDocument();
  });

  it("preselects the vendor feedback type from the ?type= query", async () => {
    renderPage("?type=vendor_feedback");

    await waitFor(() => expect(screen.getByDisplayValue("vendor_feedback")).toBeInTheDocument());
  });

  it("autofills the slug name from the display name", async () => {
    const user = userEvent.setup();
    renderPage();

    await user.type(
      await screen.findByPlaceholderText("ticket.displayNamePlaceholder"),
      "Printer Broken",
    );

    await waitFor(() =>
      expect(screen.getByPlaceholderText("e.g. ticket-1")).toHaveValue("printer-broken"),
    );
  });

  it("keeps a hand-edited name instead of overwriting it with the slug", async () => {
    const user = userEvent.setup();
    renderPage();

    const nameInput = await screen.findByPlaceholderText("e.g. ticket-1");
    await user.type(nameInput, "custom-name");
    await user.type(screen.getByPlaceholderText("ticket.displayNamePlaceholder"), "Printer Broken");

    await waitFor(() => expect(nameInput).toHaveValue("custom-name"));
  });

  it("submits with the selected tenant for a platform admin", async () => {
    renderPage();
    const user = await fillRequiredFields();

    await user.click(screen.getByRole("button", { name: "save" }));

    await waitFor(() => expect(mockCreateIamTicket).toHaveBeenCalledTimes(1));
    expect(mockCreateIamTicket.mock.calls[0][0]).toMatchObject({
      name: "ticket-9",
      displayName: "Printer broken",
      organizationId: "org-9",
      type: "org_request",
    });
  });

  it("never sends a tenant chosen by a non-platform member", async () => {
    signedInAs("acme", "bob", "org-7");
    renderPage();
    const user = await fillRequiredFields();

    await user.click(screen.getByRole("button", { name: "save" }));

    await waitFor(() => expect(mockCreateIamTicket).toHaveBeenCalledTimes(1));
    expect(mockCreateIamTicket.mock.calls[0][0]).toMatchObject({ organizationId: undefined });
  });

  it("navigates back to the list and refreshes it after a successful create", async () => {
    const { invalidateSpy } = renderPage();
    const user = await fillRequiredFields();

    await user.click(screen.getByRole("button", { name: "save" }));

    expect(await screen.findByText("ticket list")).toBeInTheDocument();
    expect(invalidateSpy).toHaveBeenCalledWith({ queryKey: ["tickets"] });
  });

  it("stays on the form and reports the failure when the create call rejects", async () => {
    mockCreateIamTicket.mockRejectedValue(new Error("409"));
    renderPage();
    const user = await fillRequiredFields();

    await user.click(screen.getByRole("button", { name: "save" }));

    await waitFor(() => expect(mockCreateIamTicket).toHaveBeenCalled());
    expect(screen.queryByText("ticket list")).not.toBeInTheDocument();
    expect(screen.getByText("ticket.createTitle")).toBeInTheDocument();
  });

  it("does not submit while the required fields are empty", async () => {
    renderPage();
    const user = userEvent.setup();

    await user.click(screen.getByRole("button", { name: "save" }));

    expect(mockCreateIamTicket).not.toHaveBeenCalled();
  });

  it("returns to the list when the operator cancels", async () => {
    renderPage();
    const user = userEvent.setup();

    await user.click(screen.getByRole("button", { name: "backToList" }));

    expect(await screen.findByText("ticket list")).toBeInTheDocument();
  });
});
