import { createEvent, fireEvent, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { MemoryRouter, Route, Routes, useParams } from "react-router-dom";
import { beforeEach, describe, expect, it, vi } from "vitest";
import type { ApplicationOption } from "@/shared/api/iam";
import { createTestWrapper } from "@/test-utils/render";
import AppsPage from "./AppsPage";

const mockGetApplicationOptions = vi.fn<() => Promise<ApplicationOption[]>>();

vi.mock("@/shared/api/iam", () => ({
  getApplicationOptions: () => mockGetApplicationOptions(),
}));

vi.mock("react-i18next", () => ({
  useTranslation: () => ({ t: (key: string) => key, i18n: { language: "en" } }),
}));

function ApplicationDestination() {
  const { id } = useParams();
  return <div>Application detail: {id}</div>;
}

function renderPage() {
  return render(
    <MemoryRouter initialEntries={["/apps"]}>
      <Routes>
        <Route path="/apps" element={<AppsPage />} />
        <Route path="/applications/:id" element={<ApplicationDestination />} />
      </Routes>
    </MemoryRouter>,
    { wrapper: createTestWrapper() },
  );
}

describe("AppsPage accessibility", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    mockGetApplicationOptions.mockResolvedValue([
      { id: "app-1", slug: "analytics", displayName: "Analytics" },
    ]);
  });

  it("exposes each application card as a named native link", async () => {
    renderPage();

    const card = await screen.findByRole("link", { name: "Analytics" });
    expect(card.tagName).toBe("A");
    expect(card).toHaveAttribute("href", "/applications/app-1");
  });

  it("keeps click activation", async () => {
    const user = userEvent.setup();
    renderPage();

    await user.click(await screen.findByRole("link", { name: "Analytics" }));
    expect(await screen.findByText("Application detail: app-1")).toBeInTheDocument();
  });

  it("activates the focused card with Enter", async () => {
    const user = userEvent.setup();
    renderPage();
    const card = await screen.findByRole("link", { name: "Analytics" });

    card.focus();
    await user.keyboard("{Enter}");

    expect(await screen.findByText("Application detail: app-1")).toBeInTheDocument();
  });

  it("activates with Space and prevents page scrolling", async () => {
    renderPage();
    const card = await screen.findByRole("link", { name: "Analytics" });
    const event = createEvent.keyDown(card, { key: " ", code: "Space", cancelable: true });

    fireEvent(card, event);

    expect(event.defaultPrevented).toBe(true);
    expect(await screen.findByText("Application detail: app-1")).toBeInTheDocument();
  });
});
