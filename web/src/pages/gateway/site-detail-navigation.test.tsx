import { App } from "antd";
import { QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import { MemoryRouter, Route, Routes, useLocation } from "react-router-dom";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { useSessionStore } from "@/features/session/session-store";
import { createTestQueryClient } from "@/test-utils/render";
import { useSiteDetailPageController } from "./useSiteDetailPageController";

const api = vi.hoisted(() => ({
  list: vi.fn<(...args: unknown[]) => Promise<unknown>>(),
  detail: vi.fn<(...args: unknown[]) => Promise<unknown>>(),
  update: vi.fn<(...args: unknown[]) => Promise<unknown>>(),
  remove: vi.fn<(...args: unknown[]) => Promise<unknown>>(),
  provision: vi.fn<(...args: unknown[]) => Promise<unknown>>(),
  renew: vi.fn<(...args: unknown[]) => Promise<unknown>>(),
  certStatus: vi.fn<(...args: unknown[]) => Promise<unknown>>(),
  checkHealth: vi.fn<(...args: unknown[]) => Promise<unknown>>(),
  health: vi.fn<(...args: unknown[]) => Promise<unknown>>(),
}));

vi.mock("@/shared/api/iam/gateway", () => ({
  getGatewaySites: (...args: unknown[]) => api.list(...args),
  getGatewaySite: (...args: unknown[]) => api.detail(...args),
  updateGatewaySite: (...args: unknown[]) => api.update(...args),
  deleteGatewaySite: (...args: unknown[]) => api.remove(...args),
  provisionSiteCert: (...args: unknown[]) => api.provision(...args),
  renewSiteCert: (...args: unknown[]) => api.renew(...args),
  getSiteCertStatus: (...args: unknown[]) => api.certStatus(...args),
  checkSiteHealth: (...args: unknown[]) => api.checkHealth(...args),
  getSiteHealth: (...args: unknown[]) => api.health(...args),
}));

vi.mock("@/shared/hooks/useResourceNames", () => ({
  useOrganizationNames: () => ({ nameMap: new Map() }),
}));

function LocationProbe() {
  const location = useLocation();
  return <div data-testid="location">{location.pathname}</div>;
}

function ControllerHarness() {
  const ctrl = useSiteDetailPageController();
  return (
    <>
      <LocationProbe />
      <button
        type="button"
        onClick={() => {
          void ctrl.updateMutation.mutateAsync({
            name: "new-site",
            host: "new.example.com",
            status: "active",
          });
        }}
      >
        save
      </button>
      <span data-testid="loaded">{ctrl.site?.name ?? "loading"}</span>
    </>
  );
}

describe("site detail rename navigation", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    useSessionStore.setState({
      account: { owner: "org-1", name: "operator", isAdmin: false },
      organization: {
        id: "org-1",
        name: "org-1",
        displayName: "Org 1",
        navItems: [],
        userNavItems: [],
      },
    });
  });

  it("replaces the old name route after a successful rename", async () => {
    const site = {
      id: "site-1",
      organizationId: "org-1",
      name: "old-site",
      host: "old.example.com",
      status: "active",
      sslMode: "off",
      certId: "",
      forceHttps: false,
      enableHealthCheck: false,
      healthCheckInterval: 60,
      enableAlert: false,
      alertInterval: 300,
      alertTryTimes: 3,
      alertProviderIds: [],
      metadata: {},
      createdAt: "2026-01-01T00:00:00Z",
      updatedAt: "2026-01-01T00:00:00Z",
      revision: 1,
    };
    let listed = { ...site };
    api.list.mockImplementation(async () => [listed]);
    api.detail.mockImplementation(async () => listed);
    api.update.mockImplementation(async (_id: string, payload: { name: string }) => {
      listed = { ...listed, name: payload.name, revision: 2 };
    });
    api.certStatus.mockResolvedValue(undefined);
    api.health.mockResolvedValue(undefined);

    const queryClient = createTestQueryClient();
    render(
      <QueryClientProvider client={queryClient}>
        <App component={false}>
          <MemoryRouter initialEntries={["/sites/org-1/old-site"]}>
            <Routes>
              <Route path="/sites/:organizationName/:siteName" element={<ControllerHarness />} />
            </Routes>
          </MemoryRouter>
        </App>
      </QueryClientProvider>,
    );

    await screen.findByTestId("loaded");
    await waitFor(() => expect(screen.getByTestId("loaded")).toHaveTextContent("old-site"));
    screen.getByRole("button", { name: "save" }).click();

    await waitFor(() => expect(api.update).toHaveBeenCalled());
    await waitFor(() =>
      expect(screen.getByTestId("location")).toHaveTextContent("/sites/org-1/new-site"),
    );
  });
});
