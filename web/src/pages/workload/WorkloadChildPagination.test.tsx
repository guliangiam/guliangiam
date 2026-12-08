import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { MemoryRouter, useLocation } from "react-router-dom";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { useSessionStore } from "@/features/session/session-store";
import { createTestWrapper } from "@/test-utils/render";
import { FederationTrustsTab } from "./FederationTrustsTab";
import { ServiceAccountsTab } from "./ServiceAccountsTab";

const mockRequestDocumentJson = vi.fn<(...args: unknown[]) => unknown>();

vi.mock("@/shared/api/http", async (importOriginal) => {
  const actual = await importOriginal<typeof import("@/shared/api/http")>();
  return {
    ...actual,
    requestDocumentJson: (...args: unknown[]) => mockRequestDocumentJson(...args),
  };
});

vi.mock("react-i18next", () => ({
  useTranslation: () => ({
    t: (key: string, options?: { defaultValue?: string; count?: number }) => {
      if (key === "total") return `Total: ${options?.count ?? 0}`;
      return options?.defaultValue ?? key;
    },
    i18n: { language: "en" },
  }),
}));

vi.mock("@/shared/hooks/usePermissions", () => ({
  usePermissions: () => ({
    isLoading: false,
    hasAction: () => true,
    hasResource: () => true,
  }),
}));

vi.mock("./TrustFormModal", () => ({ TrustFormModal: () => null }));
vi.mock("./TrustDetailDrawer", () => ({ TrustDetailDrawer: () => null }));
vi.mock("./ServiceAccountFormModal", () => ({ ServiceAccountFormModal: () => null }));
vi.mock("./ServiceAccountDetailDrawer", () => ({ ServiceAccountDetailDrawer: () => null }));
vi.mock("./SecretModal", () => ({ SecretModal: () => null }));
vi.mock("./AccountDeleteModal", () => ({ AccountDeleteModal: () => null }));

type ChildList = "trusts" | "accounts";

function LocationProbe() {
  const location = useLocation();
  return <output data-testid="location-search">{location.search}</output>;
}

function item(kind: ChildList, index: number) {
  const common = {
    id: `${kind}-${index}`,
    organizationId: "org-1",
    poolId: "pool-1",
    name: `${kind}-${index}`,
    status: "active",
    createdAt: "2026-01-01T00:00:00Z",
    updatedAt: "2026-01-01T00:00:00Z",
    revision: 1,
  };
  return kind === "trusts"
    ? {
        ...common,
        issuer: "https://issuer.example.test",
        jwksUri: "https://issuer.example.test/jwks",
        audience: ["iam"],
        subjects: ["*"],
      }
    : {
        ...common,
        description: "",
        clientId: `client-${index}`,
        scopes: ["iam:read"],
        accessTokenTtlSeconds: 3600,
        lastRotatedAt: null,
        secretSet: true,
      };
}

function requestedParams(): URLSearchParams {
  const path = String(mockRequestDocumentJson.mock.calls.at(-1)?.[0]);
  return new URL(path, "https://iam.test").searchParams;
}

function renderTab(kind: ChildList, entry = "/identity-pools?poolId=pool-1&view=full") {
  const Wrapper = createTestWrapper();
  return render(
    <MemoryRouter initialEntries={[entry]}>
      <Wrapper>
        {kind === "trusts" ? (
          <FederationTrustsTab poolId="pool-1" />
        ) : (
          <ServiceAccountsTab poolId="pool-1" />
        )}
      </Wrapper>
      <LocationProbe />
    </MemoryRouter>,
  );
}

describe.each<ChildList>(["trusts", "accounts"])("Workload %s server pagination", (kind) => {
  beforeEach(() => {
    vi.clearAllMocks();
    useSessionStore.setState({
      account: null,
      organization: {
        id: "org-1",
        name: "org-1",
        displayName: "org-1",
        navItems: [],
        userNavItems: [],
      },
      impersonatedUser: null,
    });
    mockRequestDocumentJson.mockImplementation(async (path: unknown) => {
      const params = new URL(String(path), "https://iam.test").searchParams;
      const page = Number(params.get("page"));
      const pageSize = Number(params.get("pageSize"));
      const start = (page - 1) * pageSize + 1;
      return {
        items: [item(kind, start)],
        page: { page, pageSize, total: 125 },
      };
    });
  });

  it("uses the backend total and requests records beyond the first page", async () => {
    const user = userEvent.setup();
    renderTab(kind);

    expect(await screen.findByText(`${kind}-1`)).toBeInTheDocument();
    expect(requestedParams().get("organizationId")).toBe("org-1");
    expect(requestedParams().get("page")).toBe("1");
    expect(requestedParams().get("pageSize")).toBe("20");
    expect(screen.getByText("Total: 125")).toBeInTheDocument();

    await user.click(screen.getByLabelText("Page 6"));

    expect(await screen.findByText(`${kind}-101`)).toBeInTheDocument();
    await waitFor(() => expect(requestedParams().get("page")).toBe("6"));
    expect(requestedParams().get("pageSize")).toBe("20");
    const locationParams = new URLSearchParams(
      screen.getByTestId("location-search").textContent ?? "",
    );
    expect(locationParams.get("page")).toBe("6");
    expect(locationParams.get("poolId")).toBe("pool-1");
    expect(locationParams.get("view")).toBe("full");
  });

  it("restores the requested page from a deep link", async () => {
    renderTab(kind, "/identity-pools?poolId=pool-1&view=full&page=6&pageSize=20");

    expect(await screen.findByText(`${kind}-101`)).toBeInTheDocument();
    expect(requestedParams().get("page")).toBe("6");
    expect(requestedParams().get("pageSize")).toBe("20");
    expect(screen.getByLabelText("Page 6").closest("li")).toHaveClass("ant-pagination-item-active");
  });
});
