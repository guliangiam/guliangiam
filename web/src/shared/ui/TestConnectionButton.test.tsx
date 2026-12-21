import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { HttpError } from "@/shared/api/http";
import type { TestConnectionResult } from "@/shared/api/iam/provider-extended";
import { createTestWrapper } from "@/test-utils/render";
import { TestConnectionButton } from "./TestConnectionButton";

const mockTestProviderConnection = vi.fn<(...args: unknown[]) => Promise<unknown>>();

vi.mock("@/shared/api/iam/provider-extended", () => ({
  testProviderConnection: (...args: unknown[]) => mockTestProviderConnection(...args),
}));

function renderButton(ui: React.ReactElement) {
  return render(ui, { wrapper: createTestWrapper() });
}

beforeEach(() => {
  vi.clearAllMocks();
});

describe("TestConnectionButton — graded probe results (AC-PDX-005)", () => {
  it("renders the idle hint, then the ok result with request id and latency", async () => {
    const user = userEvent.setup();
    mockTestProviderConnection.mockResolvedValue({
      connected: true,
      category: "ok",
      requestId: "req-42",
      latencyMs: 12,
    });

    renderButton(<TestConnectionButton providerId="p1" organizationId="org-1" inlineResult />);

    expect(screen.getByText("Not tested yet")).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: /Test Connection/ }));

    expect(await screen.findByText("Connection successful")).toBeInTheDocument();
    expect(screen.getByText(/Request ID: req-42/)).toBeInTheDocument();
    expect(screen.getByText(/Latency: 12 ms/)).toBeInTheDocument();
    await waitFor(() => expect(mockTestProviderConnection).toHaveBeenCalledWith("p1", "org-1"));
  });

  it("renders the SSRF-specific copy for field_validation_failed + ssrf_blocked", async () => {
    const user = userEvent.setup();
    mockTestProviderConnection.mockResolvedValue({
      connected: false,
      category: "field_validation_failed",
      reasonCode: "ssrf_blocked",
    });

    renderButton(<TestConnectionButton providerId="p1" inlineResult />);
    await user.click(screen.getByRole("button", { name: /Test Connection/ }));

    // 同名标题同时出现在 toast 与内联 Alert 中，至少一处即说明分级生效。
    const matches = await screen.findAllByText("Blocked by SSRF / private-network policy");
    expect(matches.length).toBeGreaterThan(0);
  });

  it("renders the rate-limit copy with Retry-After seconds", async () => {
    const user = userEvent.setup();
    mockTestProviderConnection.mockResolvedValue({
      connected: false,
      category: "rate_limited",
      retryAfterSeconds: 7,
    });

    renderButton(<TestConnectionButton providerId="p1" inlineResult />);
    await user.click(screen.getByRole("button", { name: /Test Connection/ }));

    const titles = await screen.findAllByText("Rate limited by upstream or probe policy");
    expect(titles.length).toBeGreaterThan(0);
    expect(screen.getByText(/Wait 7 second/)).toBeInTheDocument();
  });

  it("uses the injected probe runner for unsaved form values", async () => {
    const user = userEvent.setup();
    const probe = vi
      .fn<() => Promise<TestConnectionResult>>()
      .mockResolvedValue({ connected: true, category: "ok" });

    renderButton(
      <TestConnectionButton
        inlineResult
        buttonLabel="Test current form configuration"
        probe={probe}
      />,
    );

    await user.click(screen.getByRole("button", { name: /Test current form configuration/ }));
    expect(await screen.findByText("Connection successful")).toBeInTheDocument();
    expect(probe).toHaveBeenCalledTimes(1);
    expect(mockTestProviderConnection).not.toHaveBeenCalled();
  });

  it("renders the error state when the request itself is rejected (guard 429)", async () => {
    const user = userEvent.setup();
    const error = new HttpError(429, { error: { code: "too_many_requests" } }, "rate limited");
    error.retryAfterSeconds = 5;
    mockTestProviderConnection.mockRejectedValue(error);

    renderButton(<TestConnectionButton providerId="p1" inlineResult />);
    await user.click(screen.getByRole("button", { name: /Test Connection/ }));

    expect(await screen.findByText("Connection test failed")).toBeInTheDocument();
  });

  it("autoStart fires exactly one probe on mount (list modal open-and-test)", async () => {
    mockTestProviderConnection.mockResolvedValue({ connected: true, category: "ok" });

    renderButton(<TestConnectionButton providerId="p1" inlineResult autoStart />);

    expect(await screen.findByText("Connection successful")).toBeInTheDocument();
    expect(mockTestProviderConnection).toHaveBeenCalledTimes(1);
    expect(mockTestProviderConnection).toHaveBeenCalledWith("p1", undefined);
  });

  it("ignores repeat clicks while a probe is in flight (no duplicate submit)", async () => {
    let resolveProbe: (value: unknown) => void = () => {};
    mockTestProviderConnection.mockReturnValue(
      new Promise((resolve) => {
        resolveProbe = resolve;
      }),
    );

    renderButton(<TestConnectionButton providerId="p1" inlineResult />);
    const button = screen.getByRole("button", { name: /Test Connection/ });
    // 同步连发两次：in-flight ref 在第一次调用时立即置位，第二次必须被吞掉。
    fireEvent.click(button);
    fireEvent.click(button);

    expect(mockTestProviderConnection).toHaveBeenCalledTimes(1);

    resolveProbe({ connected: true, category: "ok" });
    expect(await screen.findByText("Connection successful")).toBeInTheDocument();
  });
});
