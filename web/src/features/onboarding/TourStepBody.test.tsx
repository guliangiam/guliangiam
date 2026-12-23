import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { MemoryRouter } from "react-router-dom";
import { describe, expect, it, vi } from "vitest";

import { TourStepBody } from "./TourStepBody";

vi.mock("react-i18next", () => ({
  useTranslation: () => ({ t: (key: string) => key }),
}));

function renderBody(ui: React.ReactElement) {
  return render(<MemoryRouter>{ui}</MemoryRouter>);
}

describe("TourStepBody", () => {
  it("renders the body copy and a done status chip", () => {
    renderBody(<TourStepBody body="Step body" status="done" />);

    expect(screen.getByText("Step body")).toBeInTheDocument();
    expect(screen.getByTestId("tour-step-status")).toBeInTheDocument();
    expect(screen.getByText("onboarding.statusDone")).toBeInTheDocument();
  });

  it("renders a spinner while the real status is still loading", () => {
    renderBody(<TourStepBody body="Step body" status={undefined} />);

    expect(screen.getByTestId("tour-step-loading")).toBeInTheDocument();
  });

  it("renders the todo chip for unresolved steps", () => {
    renderBody(<TourStepBody body="Step body" status="todo" />);

    expect(screen.getByText("onboarding.statusTodo")).toBeInTheDocument();
  });

  it("hides the status row entirely when showStatus is false", () => {
    renderBody(<TourStepBody body="Plain step" showStatus={false} />);

    expect(screen.queryByTestId("tour-step-status")).not.toBeInTheDocument();
  });

  it("shows the forbidden note and never renders a CTA for forbidden steps", () => {
    renderBody(
      <TourStepBody
        body="Step body"
        status="forbidden"
        ctaTo="/providers"
        ctaLabel="Go"
        forbiddenNote="emptyState.contactAdmin"
      />,
    );

    expect(screen.getByText("onboarding.statusForbidden")).toBeInTheDocument();
    expect(screen.getByText("emptyState.contactAdmin")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /Go/ })).not.toBeInTheDocument();
  });

  it("calls onNavigate with the deep link when the CTA is clicked", async () => {
    const user = userEvent.setup();
    const onNavigate = vi.fn<(to: string) => void>();
    renderBody(
      <TourStepBody
        body="Step body"
        status="todo"
        ctaTo="/invitations/new"
        ctaLabel="Invite"
        onNavigate={onNavigate}
      />,
    );

    await user.click(screen.getByRole("button", { name: /Invite/ }));
    expect(onNavigate).toHaveBeenCalledWith("/invitations/new");
  });

  it("renders the optional footnote", () => {
    renderBody(<TourStepBody body="Step body" showStatus={false} footnote="browser note" />);

    expect(screen.getByText("browser note")).toBeInTheDocument();
  });
});
