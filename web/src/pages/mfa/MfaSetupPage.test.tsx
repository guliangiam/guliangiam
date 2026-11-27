import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { MemoryRouter } from "react-router-dom";
import MfaSetupPage from "./MfaSetupPage";
import { createTestWrapper } from "@/test-utils/render";

const mocks = vi.hoisted(() => ({
  getOrganizationIdentityBySlug: vi.fn<(...args: unknown[]) => unknown>(),
  getUserOptions: vi.fn<(...args: unknown[]) => unknown>(),
  getUser: vi.fn<(...args: unknown[]) => unknown>(),
  initiateUserMfaSetup: vi.fn<(...args: unknown[]) => unknown>(),
  verifyUserMfaSetup: vi.fn<(...args: unknown[]) => unknown>(),
  enableUserMfaSetup: vi.fn<(...args: unknown[]) => unknown>(),
  getProvidersPaginated: vi.fn<(...args: unknown[]) => unknown>(),
  consumePendingMfaSetup: vi.fn<(...args: unknown[]) => unknown>(),
}));

vi.mock("@/shared/api/iam/organization", () => ({
  getOrganizationIdentityBySlug: mocks.getOrganizationIdentityBySlug,
}));

vi.mock("@/shared/api/iam/user", () => ({
  getUserOptions: mocks.getUserOptions,
  getUser: mocks.getUser,
  initiateUserMfaSetup: mocks.initiateUserMfaSetup,
  verifyUserMfaSetup: mocks.verifyUserMfaSetup,
  enableUserMfaSetup: mocks.enableUserMfaSetup,
}));

vi.mock("@/shared/api/iam/provider-extended", () => ({
  getProvidersPaginated: mocks.getProvidersPaginated,
}));

vi.mock("@/shared/lib/auth-mfa-setup", () => ({
  buildCompletedMfaSetupLoginUrl: vi.fn<(...args: unknown[]) => unknown>(),
  consumePendingMfaSetup: mocks.consumePendingMfaSetup,
  storePendingMfaSetup: vi.fn<(...args: unknown[]) => unknown>(),
}));

vi.mock("@/shared/i18n", () => ({
  default: { getFixedT: () => (key: string) => key },
}));

vi.mock("react-i18next", () => ({
  useTranslation: () => ({
    t: (key: string) => key,
    i18n: { language: "en" },
  }),
}));

const TestProvider = createTestWrapper();

function renderPage() {
  return render(
    <MemoryRouter initialEntries={["/mfa/setup?owner=example&name=alice&mfaType=radius"]}>
      <TestProvider>
        <MfaSetupPage />
      </TestProvider>
    </MemoryRouter>,
  );
}

describe("MfaSetupPage RADIUS setup", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    mocks.getOrganizationIdentityBySlug.mockResolvedValue({ id: "org-1", slug: "example" });
    mocks.getUserOptions.mockResolvedValue([{ id: "user-1", username: "alice" }]);
    mocks.getUser.mockResolvedValue({
      id: "user-1",
      organizationId: "org-1",
      username: "alice",
      profile: { countryCode: "CN" },
      mfaSetupSummary: [],
    });
    mocks.getProvidersPaginated.mockResolvedValue({
      items: [
        { id: "provider-1", displayName: "Primary RADIUS", enabled: true },
        { id: "provider-2", displayName: "Disabled RADIUS", enabled: false },
      ],
      page: 1,
      pageSize: 100,
      total: 2,
    });
    mocks.initiateUserMfaSetup.mockResolvedValue({
      secret: "provider-1",
      recoveryCodes: ["synthetic-recovery-code"],
    });
    mocks.verifyUserMfaSetup.mockResolvedValue(undefined);
    mocks.enableUserMfaSetup.mockResolvedValue(undefined);
    mocks.consumePendingMfaSetup.mockReturnValue(null);
  });

  it("completes setup with the selected provider and initiated provider secret", async () => {
    renderPage();

    const providerField = await screen.findByLabelText("mfa.provider");
    fireEvent.keyDown(providerField, { key: "ArrowDown", keyCode: 40 });
    expect(await screen.findByRole("option", { name: "Primary RADIUS" })).toBeInTheDocument();
    expect(screen.queryByRole("option", { name: "Disabled RADIUS" })).not.toBeInTheDocument();
    fireEvent.keyDown(providerField, { key: "ArrowDown", keyCode: 40 });
    fireEvent.keyDown(providerField, { key: "Enter", keyCode: 13 });
    await waitFor(() =>
      expect(providerField.closest(".ant-select")).toHaveTextContent("Primary RADIUS"),
    );

    fireEvent.change(screen.getByLabelText("mfa.targetAccount"), {
      target: { value: "radius-user" },
    });
    fireEvent.change(screen.getByLabelText("mfaSetup.passcode"), {
      target: { value: "123456" },
    });
    fireEvent.click(screen.getByRole("button", { name: "mfa.generateConfig" }));

    await waitFor(() =>
      expect(mocks.initiateUserMfaSetup).toHaveBeenCalledWith(
        "user-1",
        { mfaType: "radius", providerId: "provider-1" },
        "org-1",
      ),
    );
    expect(providerField).toBeDisabled();

    fireEvent.click(screen.getByRole("button", { name: "mfa.verifyCode" }));
    await waitFor(() =>
      expect(mocks.verifyUserMfaSetup).toHaveBeenCalledWith(
        "user-1",
        expect.objectContaining({
          mfaType: "radius",
          secret: "provider-1",
          dest: "radius-user",
          passcode: "123456",
        }),
        "org-1",
      ),
    );

    const enableButton = screen.getByRole("button", { name: "mfa.enable" });
    await waitFor(() => expect(enableButton).toBeEnabled());
    fireEvent.click(enableButton);
    await waitFor(() =>
      expect(mocks.enableUserMfaSetup).toHaveBeenCalledWith(
        "user-1",
        expect.objectContaining({
          mfaType: "radius",
          secret: "provider-1",
          dest: "radius-user",
          recoveryCodes: ["synthetic-recovery-code"],
        }),
        "org-1",
      ),
    );
  });

  it("clears the selected provider when the MFA type changes", async () => {
    renderPage();

    const providerField = await screen.findByLabelText("mfa.provider");
    fireEvent.keyDown(providerField, { key: "ArrowDown", keyCode: 40 });
    expect(await screen.findByRole("option", { name: "Primary RADIUS" })).toBeInTheDocument();
    fireEvent.keyDown(providerField, { key: "ArrowDown", keyCode: 40 });
    fireEvent.keyDown(providerField, { key: "Enter", keyCode: 13 });
    await waitFor(() =>
      expect(providerField.closest(".ant-select")).toHaveTextContent("Primary RADIUS"),
    );

    const typeField = screen.getByRole("combobox", { name: "mfa.type" });
    fireEvent.mouseDown(typeField);
    fireEvent.keyDown(typeField, { key: "ArrowDown", keyCode: 40 });
    fireEvent.keyDown(typeField, { key: "Enter", keyCode: 13 });

    await waitFor(() => expect(screen.queryByLabelText("mfa.provider")).not.toBeInTheDocument());
    fireEvent.click(screen.getByRole("button", { name: "mfa.generateConfig" }));
    await waitFor(() =>
      expect(mocks.initiateUserMfaSetup).toHaveBeenCalledWith(
        "user-1",
        { mfaType: "push" },
        "org-1",
      ),
    );
  });

  it("requires a provider before initiating RADIUS setup", async () => {
    renderPage();
    await screen.findByLabelText("mfa.provider");

    fireEvent.click(screen.getByRole("button", { name: "mfa.generateConfig" }));

    expect(await screen.findByText("required")).toBeInTheDocument();
    expect(mocks.initiateUserMfaSetup).not.toHaveBeenCalled();
  });
});
