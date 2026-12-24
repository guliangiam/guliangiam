import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import { CapabilityStatusTag, type CapabilityStatus } from "./CapabilityStatusTag";

vi.mock("react-i18next", () => ({
  useTranslation: () => ({ t: (key: string) => key }),
}));

const STATUSES: CapabilityStatus[] = [
  "supported",
  "ready_unverified",
  "planning",
  "not_integrated",
];

describe("CapabilityStatusTag", () => {
  it.each(STATUSES)("renders the unified %s status with a stable data attribute", (status) => {
    const { container } = render(<CapabilityStatusTag status={status} />);
    const tag = container.querySelector(`[data-capability-status="${status}"]`);
    expect(tag).not.toBeNull();
    expect(tag?.textContent).toContain(`capabilityStatus.${status}`);
  });

  it("marks planning as a neutral placeholder with a clock icon", () => {
    const { container } = render(<CapabilityStatusTag status="planning" />);
    const tag = container.querySelector('[data-capability-status="planning"]') as HTMLElement;
    expect(tag.className).toContain("ant-tag-default");
    expect(tag.querySelector(".anticon-clock-circle")).not.toBeNull();
  });

  it("explains the planning semantics in a tooltip on hover", async () => {
    const user = userEvent.setup();
    render(<CapabilityStatusTag status="planning" />);

    await user.hover(screen.getByText("capabilityStatus.planning"));
    expect(await screen.findByRole("tooltip")).toHaveTextContent("capabilityStatus.planningHint");
  });

  it("does not wrap non-planning statuses in a tooltip by default", () => {
    render(<CapabilityStatusTag status="supported" />);
    expect(screen.queryByRole("tooltip")).not.toBeInTheDocument();
  });

  it("honors an explicit label override", () => {
    render(<CapabilityStatusTag status="planning" label="规划中（仅结构）" showTooltip={false} />);
    expect(screen.getByText("规划中（仅结构）")).toBeInTheDocument();
    expect(screen.queryByText("capabilityStatus.planning")).not.toBeInTheDocument();
  });
});
