import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { MemoryRouter } from "react-router-dom";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { createTestWrapper } from "@/test-utils/render";
import MigrationPage from "./MigrationPage";

const mockGetIamMigrationSyncersPaginated = vi.fn<(...args: unknown[]) => unknown>();
const mockDeleteIamMigrationSyncer = vi.fn<(...args: unknown[]) => unknown>();

vi.mock("@/shared/api/iam/migration", () => ({
  getIamMigrationSyncersPaginated: (...args: unknown[]) =>
    mockGetIamMigrationSyncersPaginated(...args),
  runIamMigrationSyncer: vi.fn<(id: string) => Promise<unknown>>(),
  testIamMigrationSyncerConnection: vi.fn<(id: string) => Promise<unknown>>(),
  deleteIamMigrationSyncer: (...args: unknown[]) => mockDeleteIamMigrationSyncer(...args),
}));

vi.mock("@/features/session/session-store", () => ({
  useSessionStore: (selector: (state: unknown) => unknown) =>
    selector({ account: { username: "admin" } }),
}));

vi.mock("react-i18next", () => ({
  useTranslation: (namespace: string) => ({
    t: (key: string) => (namespace === "common" ? `common:${key}` : key),
    i18n: { language: "en" },
  }),
}));

function renderPage() {
  render(
    <MemoryRouter>
      <MigrationPage />
    </MemoryRouter>,
    { wrapper: createTestWrapper() },
  );
}

describe("MigrationPage accessibility", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    mockGetIamMigrationSyncersPaginated.mockResolvedValue({
      items: [
        {
          id: "syncer-1",
          name: "legacy-ldap",
          displayName: "Legacy directory",
          type: "ldap",
          isEnabled: true,
          lastSyncAt: null,
        },
      ],
      total: 1,
    });
    mockDeleteIamMigrationSyncer.mockResolvedValue(undefined);
  });

  it("keeps name sorting local instead of sending unsupported sort params", async () => {
    const user = userEvent.setup();
    renderPage();
    await screen.findByText("Legacy directory");

    await user.click(await screen.findByRole("columnheader", { name: /^common:name/ }));

    expect(mockGetIamMigrationSyncersPaginated).toHaveBeenCalledTimes(1);
    const params = mockGetIamMigrationSyncersPaginated.mock.calls[0][0] as {
      sortBy?: string;
      sortOrder?: string;
    };
    expect(params.sortBy).toBeUndefined();
    expect(params.sortOrder).toBeUndefined();
  });

  it("names the delete action and preserves its confirmation", async () => {
    const user = userEvent.setup();
    renderPage();
    await screen.findByText("Legacy directory");

    await user.click(screen.getByRole("button", { name: "common:delete" }));
    expect(await screen.findByText("common:confirmDelete")).toBeTruthy();
    expect(mockDeleteIamMigrationSyncer).not.toHaveBeenCalled();

    await user.click(screen.getByRole("button", { name: "OK" }));
    await waitFor(() => expect(mockDeleteIamMigrationSyncer).toHaveBeenCalledWith("syncer-1"));
  });

});
