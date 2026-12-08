import { beforeEach, describe, expect, it, vi } from "vitest";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { MemoryRouter } from "react-router-dom";
import { createTestQueryClient, createTestWrapper } from "@/test-utils/render";

const mocks = vi.hoisted(() => ({
  listPayments: vi.fn<(...args: unknown[]) => Promise<unknown>>(),
  deletePayment: vi.fn<(...args: unknown[]) => Promise<unknown>>(),
  listPricings: vi.fn<(...args: unknown[]) => Promise<unknown>>(),
  deletePricing: vi.fn<(...args: unknown[]) => Promise<unknown>>(),
  listSubscriptions: vi.fn<(...args: unknown[]) => Promise<unknown>>(),
  deleteSubscription: vi.fn<(...args: unknown[]) => Promise<unknown>>(),
}));

vi.mock("@/shared/api/iam", () => ({
  getIamPaymentsPaginated: mocks.listPayments,
  deleteIamPayment: mocks.deletePayment,
  getIamPricingsPaginated: mocks.listPricings,
  deleteIamPricing: mocks.deletePricing,
  getIamSubscriptionsPaginated: mocks.listSubscriptions,
  deleteIamSubscription: mocks.deleteSubscription,
}));

vi.mock("@/shared/hooks/usePermissions", () => ({
  usePermissions: () => ({ isLoading: false, hasAction: () => true, hasResource: () => true }),
}));

vi.mock("@/shared/ui/PermissionGuard", () => ({
  PermissionGuard: ({ children }: { children: React.ReactNode }) => <>{children}</>,
}));

vi.mock("@/features/session/session-store", () => ({
  useSessionStore: (selector: (state: unknown) => unknown) =>
    selector({ account: { id: "u1", isAdmin: false }, organization: { id: "org-1" } }),
}));

vi.mock("react-i18next", () => ({
  useTranslation: () => ({
    t: (key: string, fallback?: unknown) => (typeof fallback === "string" ? fallback : key),
    i18n: { language: "en" },
  }),
}));

import PaymentsPage from "./payments/PaymentsPage";
import PricingsPage from "./pricings/PricingsPage";
import SubscriptionsPage from "./subscriptions/SubscriptionsPage";

function page(id: string, name: string) {
  return { id, name, displayName: name, state: "created", isEnabled: true, revision: 1 };
}

function renderPage(element: React.ReactNode) {
  return render(<MemoryRouter initialEntries={["/"]}>{element}</MemoryRouter>, {
    wrapper: createTestWrapper(),
  });
}

async function selectFirstRow(user: ReturnType<typeof userEvent.setup>, name: string) {
  await screen.findByText(name, { selector: "a" });
  const checkboxes = screen.getAllByRole("checkbox");
  await user.click(checkboxes[1]);
}

async function confirmBulkDelete(user: ReturnType<typeof userEvent.setup>) {
  await user.click(screen.getByRole("button", { name: "batchDelete" }));
  await user.click(await screen.findByRole("button", { name: "ok" }));
}

describe.each([
  {
    label: "payments",
    Page: PaymentsPage,
    list: mocks.listPayments,
    remove: mocks.deletePayment,
  },
  {
    label: "pricings",
    Page: PricingsPage,
    list: mocks.listPricings,
    remove: mocks.deletePricing,
  },
  {
    label: "subscriptions",
    Page: SubscriptionsPage,
    list: mocks.listSubscriptions,
    remove: mocks.deleteSubscription,
  },
])("$label bulk delete", ({ Page, list, remove }) => {
  beforeEach(() => {
    vi.clearAllMocks();
    list.mockResolvedValue({
      items: [page("uuid-1", "business-key")],
      page: { page: 1, pageSize: 50, total: 1 },
    });
    remove.mockResolvedValue(undefined);
  });

  it("maps the visible name selection to the UUID delete API", async () => {
    const user = userEvent.setup();
    renderPage(<Page />);
    await selectFirstRow(user, "business-key");
    await confirmBulkDelete(user);
    await waitFor(() => expect(remove).toHaveBeenCalledWith("uuid-1"));
    expect(remove).not.toHaveBeenCalledWith("business-key");
  });

  it("invalidates list queries after a row delete", async () => {
    const queryClient = createTestQueryClient();
    const invalidate = vi.spyOn(queryClient, "invalidateQueries");
    const user = userEvent.setup();
    render(
      <MemoryRouter>
        <Page />
      </MemoryRouter>,
      { wrapper: createTestWrapper({ queryClient }) },
    );
    await screen.findByText("business-key", { selector: "a" });
    await user.click(screen.getByRole("button", { name: "delete" }));
    const title = await screen.findByText("confirmDelete");
    const popover = title.closest(".ant-popover");
    const confirmButton = popover?.querySelector(".ant-btn-primary") as HTMLButtonElement;
    await user.click(confirmButton);
    await waitFor(() => expect(remove).toHaveBeenCalledWith("uuid-1"));
    await waitFor(() => expect(invalidate).toHaveBeenCalled());
  });
});
