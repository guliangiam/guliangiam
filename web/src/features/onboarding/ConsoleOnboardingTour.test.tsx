import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { MemoryRouter } from "react-router-dom";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { useSessionStore } from "@/features/session/session-store";
import { createTestWrapper } from "@/test-utils/render";

import { ConsoleOnboardingTour } from "./ConsoleOnboardingTour";
import { useOnboardingProgress } from "./useOnboardingProgress";

vi.mock("react-i18next", () => ({
  useTranslation: () => ({ t: (key: string) => key }),
}));

vi.mock("./useOnboardingProgress", () => ({
  useOnboardingProgress: vi.fn<() => unknown>(),
}));

const progressMock = {
  isAdmin: true,
  isLoading: false,
  organizationStatus: "done",
  providerStatus: "todo",
  invitationStatus: "todo",
  notificationStatus: "todo",
  profileStatus: "done",
  refetchAll: vi.fn<() => void>(),
};

function renderEntry() {
  return render(
    <MemoryRouter>
      <ConsoleOnboardingTour />
    </MemoryRouter>,
    { wrapper: createTestWrapper() },
  );
}

describe("ConsoleOnboardingTour", () => {
  beforeEach(() => {
    localStorage.clear();
    vi.clearAllMocks();
    vi.mocked(useOnboardingProgress).mockReturnValue(progressMock as never);
    useSessionStore.setState({
      account: { id: "u1", isAdmin: true } as never,
      organization: { id: "org-1" } as never,
    });
  });

  it("auto-opens the admin tour on first visit and persists completion on close", async () => {
    const user = userEvent.setup();
    renderEntry();

    expect(await screen.findByText("onboarding.admin.welcomeBody")).toBeInTheDocument();

    const closeButton = document.querySelector(".ant-tour-close");
    expect(closeButton).not.toBeNull();
    await user.click(closeButton as HTMLElement);

    await waitFor(() =>
      expect(JSON.parse(localStorage.getItem("guliangiam-tour-completed") ?? "[]")).toContain(
        "console-admin-v1",
      ),
    );
    await waitFor(() =>
      expect(screen.queryByText("onboarding.admin.welcomeBody")).not.toBeInTheDocument(),
    );
  });

  it("does not auto-open when the tour was already completed", () => {
    localStorage.setItem("guliangiam-tour-completed", JSON.stringify(["console-admin-v1"]));
    renderEntry();

    expect(screen.queryByText("onboarding.admin.welcomeBody")).not.toBeInTheDocument();
  });

  it("replays the tour from the header help menu after completion", async () => {
    const user = userEvent.setup();
    localStorage.setItem("guliangiam-tour-completed", JSON.stringify(["console-admin-v1"]));
    renderEntry();

    await user.click(screen.getByTestId("onboarding-help"));
    const replayItem = await screen.findByText("onboarding.replay");
    await user.click(replayItem);

    expect(await screen.findByText("onboarding.admin.welcomeBody")).toBeInTheDocument();
    // Replay clears the stored flag until the tour is closed again.
    expect(localStorage.getItem("guliangiam-tour-completed")).not.toContain("console-admin-v1");
  });

  it("uses the member tour for non-admin accounts", async () => {
    useSessionStore.setState({
      account: { id: "u2", isAdmin: false } as never,
      organization: { id: "org-1" } as never,
    });
    renderEntry();

    expect(await screen.findByText("onboarding.member.welcomeBody")).toBeInTheDocument();
  });
});
