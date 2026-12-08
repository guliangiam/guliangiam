import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { MemoryRouter, Route, Routes } from "react-router-dom";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { useSessionStore } from "@/features/session/session-store";
import type { ProviderListParams } from "@/shared/api/iam/provider-extended";
import { deleteIamCaptchaProvider } from "@/shared/api/iam";
import { createTestWrapper } from "@/test-utils/render";
import ProvidersPage from "./ProvidersPage";

const mockGetUnifiedProviders = vi.fn<(...args: unknown[]) => Promise<unknown>>();

vi.mock("@/shared/api/iam/provider-extended", () => ({
  getUnifiedProvidersPaginated: (...args: unknown[]) => mockGetUnifiedProviders(...args),
  deleteProvider: vi.fn<(...args: unknown[]) => Promise<unknown>>(),
}));

vi.mock("@/shared/api/iam", () => ({
  deleteIamCaptchaProvider: vi.fn<(...args: unknown[]) => Promise<unknown>>(),
  deleteIamNotificationProvider: vi.fn<(...args: unknown[]) => Promise<unknown>>(),
  deleteIamFaceIdProvider: vi.fn<(...args: unknown[]) => Promise<unknown>>(),
  getIamNotificationProvider: vi.fn<(...args: unknown[]) => Promise<unknown>>(),
  patchIamNotificationProvider: vi.fn<(...args: unknown[]) => Promise<unknown>>(),
}));

vi.mock("@/shared/hooks/useResourceNames", () => ({
  useOrganizationNames: () => ({ nameMap: new Map() }),
}));

vi.mock("@/shared/hooks/usePermissions", () => ({
  usePermissions: () => ({ hasAction: () => false }),
}));

vi.mock("@/shared/ui/PermissionGuard", () => ({
  PermissionGuard: ({ children }: { children: React.ReactNode }) => <>{children}</>,
}));

function renderPage(entry: string) {
  return render(
    <MemoryRouter initialEntries={[entry]}>
      <Routes>
        <Route path="/providers" element={<ProvidersPage />} />
      </Routes>
    </MemoryRouter>,
    { wrapper: createTestWrapper() },
  );
}

function lastListParams(): ProviderListParams {
  return mockGetUnifiedProviders.mock.calls.at(-1)?.[0] as ProviderListParams;
}

beforeEach(() => {
  vi.clearAllMocks();
  useSessionStore.setState({
    account: { owner: "org-1", name: "operator", isAdmin: false },
    organization: {
      id: "org-1",
      name: "built-in",
      displayName: "Built-in",
      navItems: [],
      userNavItems: [],
    },
    impersonatedUser: null,
  });
  mockGetUnifiedProviders.mockResolvedValue({ items: [], page: 1, pageSize: 50, total: 0 });
  vi.mocked(deleteIamCaptchaProvider).mockResolvedValue(undefined);
});

describe("ProvidersPage bulk delete selection", () => {
  it("reselects only the failed source:id row after a partial bulk delete", async () => {
    const user = userEvent.setup();
    mockGetUnifiedProviders.mockResolvedValue({
      items: [
        {
          id: "shared-id",
          organizationId: "org-1",
          source: "unified",
          name: "Unified Provider",
          displayName: "Unified Provider",
          category: "Captcha",
          type: "reCAPTCHA",
          enabled: true,
        },
        {
          id: "shared-id",
          organizationId: "org-1",
          source: "captcha",
          name: "Captcha Provider",
          displayName: "Captcha Provider",
          category: "Captcha",
          type: "reCAPTCHA",
          enabled: true,
        },
      ],
      page: 1,
      pageSize: 50,
      total: 2,
    });
    vi.mocked(deleteIamCaptchaProvider).mockRejectedValue(new Error("conflict"));
    renderPage("/providers");

    await screen.findByRole("link", { name: "Unified Provider" });
    await screen.findByRole("link", { name: "Captcha Provider" });
    const unifiedRow = screen
      .getByRole("link", { name: "Unified Provider" })
      .closest("tr") as HTMLElement;
    const captchaRow = screen
      .getByRole("link", { name: "Captcha Provider" })
      .closest("tr") as HTMLElement;
    await user.click(within(unifiedRow).getByRole("checkbox"));
    await user.click(within(captchaRow).getByRole("checkbox"));
    await user.click(await screen.findByRole("button", { name: /batch delete|批量删除/i }));
    const confirm = await waitFor(() => {
      const button = document.querySelector<HTMLElement>(".ant-popconfirm .ant-btn-primary");
      if (!button) throw new Error("bulk delete confirmation did not open");
      return button;
    });
    fireEvent.click(confirm);

    await waitFor(() =>
      expect(deleteIamCaptchaProvider).toHaveBeenCalledWith("shared-id", "org-1"),
    );
    await waitFor(() => expect(within(captchaRow).getByRole("checkbox")).toBeChecked());
    expect(within(unifiedRow).getByRole("checkbox")).not.toBeChecked();
  });
});

describe("ProvidersPage URL filter validation", () => {
  it("does not send a Captcha type that is absent from the selected category options", async () => {
    renderPage("/providers?category=Captcha&filter.type=Google");

    await waitFor(() => expect(mockGetUnifiedProviders).toHaveBeenCalled());
    expect(lastListParams()).toMatchObject({ category: "Captcha", providerType: undefined });
    expect(
      mockGetUnifiedProviders.mock.calls.every(
        ([params]) => (params as ProviderListParams).providerType !== "Google",
      ),
    ).toBe(true);
  });

  it.each([
    ["Captcha", "reCAPTCHA"],
    ["Notification", "dingtalk"],
    ["IDVerification", "Jumio"],
  ])("restores the valid %s/%s filter combination", async (category, type) => {
    renderPage(`/providers?category=${category}&filter.type=${type}`);

    await waitFor(() => expect(lastListParams()).toMatchObject({ category, providerType: type }));
  });

  it("clears a Captcha type when the UI category changes to Notification", async () => {
    renderPage("/providers?category=Captcha&filter.type=reCAPTCHA");

    await waitFor(() =>
      expect(lastListParams()).toMatchObject({
        category: "Captcha",
        providerType: "reCAPTCHA",
      }),
    );
    const category = screen.getByRole("combobox", { name: "Category" });
    fireEvent.mouseDown(category);
    await screen.findByRole("option", { name: "Notification" });
    fireEvent.keyDown(category, { key: "ArrowUp", keyCode: 38 });
    fireEvent.keyDown(category, { key: "Enter", keyCode: 13 });

    await waitFor(() =>
      expect(lastListParams()).toMatchObject({
        category: "Notification",
        providerType: undefined,
      }),
    );
  });

  it("preserves the existing Captcha category deep link", async () => {
    renderPage("/providers?category=Captcha");

    await waitFor(() =>
      expect(lastListParams()).toMatchObject({ category: "Captcha", providerType: undefined }),
    );
  });

  it("offers reCAPTCHA but not social types in the Captcha subtype dropdown", async () => {
    renderPage("/providers?category=Captcha");

    await waitFor(() => expect(mockGetUnifiedProviders).toHaveBeenCalled());
    const subtype = screen.getByRole("combobox", { name: "Provider Type" });
    fireEvent.mouseDown(subtype);

    expect(await screen.findByRole("option", { name: "reCAPTCHA" })).toBeInTheDocument();
    expect(screen.queryByRole("option", { name: "Google" })).not.toBeInTheDocument();
  });

  it("rejects every type for FaceId because that category has no type options", async () => {
    renderPage("/providers?category=FaceId&filter.type=Custom");

    await waitFor(() =>
      expect(lastListParams()).toMatchObject({ category: "FaceId", providerType: undefined }),
    );

    const category = screen.getByRole("combobox", { name: "Category" });
    fireEvent.mouseDown(category);
    await screen.findByRole("option", { name: "Captcha" });
    fireEvent.keyDown(category, { key: "ArrowUp", keyCode: 38 });
    fireEvent.keyDown(category, { key: "Enter", keyCode: 13 });

    await waitFor(() =>
      expect(lastListParams()).toMatchObject({ category: "Captcha", providerType: undefined }),
    );
  });

  it("falls back when the URL contains an unknown category and type", async () => {
    renderPage("/providers?filter.category=Unknown&filter.type=Unknown");

    await waitFor(() => expect(mockGetUnifiedProviders).toHaveBeenCalled());
    expect(lastListParams()).toMatchObject({ category: undefined, providerType: undefined });
  });

  it("keeps a valid category but drops a type outside its options", async () => {
    renderPage("/providers?category=Captcha&filter.type=Unknown");

    await waitFor(() =>
      expect(lastListParams()).toMatchObject({ category: "Captcha", providerType: undefined }),
    );
  });
});
