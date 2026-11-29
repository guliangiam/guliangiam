import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { MemoryRouter, useLocation } from "react-router-dom";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { useSessionStore } from "@/features/session/session-store";
import { createTestWrapper } from "@/test-utils/render";
import type { IdentityPoolItem } from "@/shared/api/iam/identity-pools";
import { IdentityPoolsTab } from "./IdentityPoolsTab";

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

vi.mock("./PoolFormModal", () => ({
  PoolFormModal: () => null,
}));

function LocationProbe() {
  const location = useLocation();
  return <output data-testid="location-search">{location.search}</output>;
}

function pool(id: string): IdentityPoolItem {
  return {
    id,
    organizationId: "org-1",
    name: id,
    displayName: `Display ${id}`,
    description: "",
    createdAt: "2026-01-01T00:00:00Z",
    updatedAt: "2026-01-01T00:00:00Z",
    revision: 1,
  };
}

function firstPage() {
  return {
    items: Array.from({ length: 20 }, (_, index) => pool(`pool-${index + 1}`)),
    page: { page: 1, pageSize: 20, total: 45 },
  };
}

function requestedParams(): URLSearchParams {
  const path = String(mockRequestDocumentJson.mock.calls.at(-1)?.[0]);
  return new URL(path, "https://iam.test").searchParams;
}

function renderTab(entry: string) {
  const Wrapper = createTestWrapper();
  return render(
    <MemoryRouter initialEntries={[entry]}>
      <Wrapper>
        <IdentityPoolsTab onSelectPool={vi.fn<(id: string) => void>()} />
      </Wrapper>
      <LocationProbe />
    </MemoryRouter>,
  );
}

describe("IdentityPoolsTab server pagination", () => {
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
  });

  it("uses the backend total to reach records beyond the first twenty", async () => {
    const user = userEvent.setup();
    mockRequestDocumentJson.mockImplementation(async (path: unknown) => {
      const params = new URL(String(path), "https://iam.test").searchParams;
      if (params.get("page") === "2") {
        return { items: [pool("pool-21")], page: { page: 2, pageSize: 20, total: 45 } };
      }
      return firstPage();
    });

    renderTab("/identity-pools?poolId=pool-1&view=full");

    expect(await screen.findByText("pool-1")).toBeInTheDocument();
    expect(requestedParams().get("organizationId")).toBe("org-1");
    expect(requestedParams().get("page")).toBe("1");
    expect(requestedParams().get("pageSize")).toBe("20");
    expect(screen.getByText("Total: 45")).toBeInTheDocument();
    expect(screen.getByText("pool-20")).toBeInTheDocument();

    await user.click(screen.getByLabelText("Page 2"));

    expect(await screen.findByText("pool-21")).toBeInTheDocument();
    await waitFor(() => expect(requestedParams().get("page")).toBe("2"));
    const locationParams = new URLSearchParams(
      screen.getByTestId("location-search").textContent ?? "",
    );
    expect(locationParams.get("page")).toBe("2");
    expect(locationParams.get("poolId")).toBe("pool-1");
    expect(locationParams.get("view")).toBe("full");
  });

  it("restores page and pageSize from a deep link", async () => {
    mockRequestDocumentJson.mockResolvedValue({
      items: [pool("pool-51")],
      page: { page: 2, pageSize: 50, total: 95 },
    });

    renderTab("/identity-pools?page=2&pageSize=50&poolId=pool-9&view=full");

    expect(await screen.findByText("pool-51")).toBeInTheDocument();
    expect(requestedParams().get("page")).toBe("2");
    expect(requestedParams().get("pageSize")).toBe("50");
    expect(screen.getByText("Total: 95")).toBeInTheDocument();
    expect(screen.getByLabelText("Page 2").closest("li")).toHaveClass("ant-pagination-item-active");
    const locationParams = new URLSearchParams(
      screen.getByTestId("location-search").textContent ?? "",
    );
    expect(locationParams.get("poolId")).toBe("pool-9");
    expect(locationParams.get("view")).toBe("full");
  });
});
