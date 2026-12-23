import { describe, it, expect, vi } from "vitest";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { StateView } from "./StateView";
import { EmptyState } from "./EmptyState";
import { ErrorTraceDetails } from "./ErrorTraceDetails";
import { getErrorTrace } from "./error-trace";
import { HttpError } from "@/shared/api/http";
import { createTestWrapper } from "@/test-utils/render";

vi.mock("react-i18next", () => ({
  useTranslation: () => ({ t: (key: string) => key }),
}));

describe("getErrorTrace", () => {
  it("returns an empty trace for non-HTTP values", () => {
    expect(getErrorTrace(new Error("boom"))).toEqual({});
    expect(getErrorTrace(undefined)).toEqual({});
    expect(getErrorTrace("string failure")).toEqual({});
  });

  it("reads code, root requestId/traceId and Retry-After seconds", () => {
    const error = new HttpError(429, {
      requestId: "req-root-1",
      traceId: "trace-root-1",
    });
    // The HTTP layer backfills the stable code from the response envelope.
    error.code = "quota_exceeded";
    error.retryAfterSeconds = 30;

    expect(getErrorTrace(error)).toEqual({
      code: "quota_exceeded",
      requestId: "req-root-1",
      traceId: "trace-root-1",
      retryAfterSeconds: 30,
    });
  });

  it("falls back to nested error envelope ids and code", () => {
    const error = new HttpError(500, {
      error: { code: "internal", request_id: "req-nested", trace_id: "trace-nested" },
    });

    expect(getErrorTrace(error)).toMatchObject({
      code: "internal",
      requestId: "req-nested",
      traceId: "trace-nested",
    });
  });

  it("ignores blank identifier strings", () => {
    const error = new HttpError(500, { requestId: "  ", traceId: null });
    const trace = getErrorTrace(error);
    expect(trace.requestId).toBeUndefined();
    expect(trace.traceId).toBeUndefined();
    expect(trace.code).toBe("internal");
  });
});

describe("ErrorTraceDetails", () => {
  it("renders nothing when the error carries no trace fields", () => {
    const { container } = render(<ErrorTraceDetails error={new Error("plain")} />);
    expect(container.innerHTML).toBe("");
  });

  it("renders copyable code and correlation ids", () => {
    const error = new HttpError(500, {
      code: "internal",
      requestId: "req-123",
      traceId: "trace-456",
    });
    render(<ErrorTraceDetails error={error} />);

    expect(screen.getByTestId("error-trace-code")).toBeInTheDocument();
    expect(screen.getByText("internal")).toBeInTheDocument();
    expect(screen.getByText("req-123")).toBeInTheDocument();
    expect(screen.getByText("trace-456")).toBeInTheDocument();
  });
});

describe("EmptyState", () => {
  it("renders title, description and permission-aware actions", () => {
    render(
      <EmptyState
        title="No providers"
        description="Add your first identity provider"
        primaryAction={<button type="button">Add provider</button>}
        secondaryAction={<a href="/docs">Read docs</a>}
      />,
    );

    expect(screen.getByText("No providers")).toBeInTheDocument();
    expect(screen.getByText("Add your first identity provider")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Add provider" })).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Read docs" })).toBeInTheDocument();
  });

  it("hides the action row when no actions are supplied", () => {
    render(<EmptyState title="Nothing here" />);
    expect(screen.queryByRole("button")).not.toBeInTheDocument();
    expect(screen.queryByRole("link")).not.toBeInTheDocument();
  });
});

describe("StateView", () => {
  const wrapper = createTestWrapper();

  it("renders an accessible loading region", () => {
    render(<StateView state="loading" />, { wrapper });
    const region = screen.getByTestId("state-loading");
    expect(region).toHaveAttribute("aria-busy", "true");
  });

  it("renders the empty state with provided content", () => {
    render(
      <StateView
        state="empty"
        empty={{ title: "No invitations", description: "Invite a teammate" }}
      />,
      { wrapper },
    );
    expect(screen.getByText("No invitations")).toBeInTheDocument();
    expect(screen.getByText("Invite a teammate")).toBeInTheDocument();
  });

  it("falls back to neutral empty copy", () => {
    render(<StateView state="empty" />, { wrapper });
    expect(screen.getByText("stateView.emptyDefaultTitle")).toBeInTheDocument();
  });

  it("renders the query error and wires retry", async () => {
    const user = userEvent.setup();
    const onRetry = vi.fn<() => void>();
    render(
      <StateView state="error" error={new Error("temporarily unavailable")} onRetry={onRetry} />,
      {
        wrapper,
      },
    );

    expect(screen.getByText("loadFailed")).toBeInTheDocument();
    expect(screen.getByText("Error: temporarily unavailable")).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "retry" }));
    expect(onRetry).toHaveBeenCalledOnce();
  });

  it("renders custom forbidden content without invoking the permissions hook", () => {
    render(<StateView state="forbidden" title="No access" description="Ask your administrator" />, {
      wrapper,
    });
    expect(screen.getByText("No access")).toBeInTheDocument();
    expect(screen.getByText("Ask your administrator")).toBeInTheDocument();
  });

  it("renders the conflict state with default title", () => {
    render(<StateView state="conflict" description="Revision changed" />, { wrapper });
    expect(screen.getByText("stateView.conflictTitle")).toBeInTheDocument();
    expect(screen.getByText("Revision changed")).toBeInTheDocument();
  });

  it("renders success children instead of the default result", () => {
    render(
      <StateView state="success">
        <div data-testid="saved">Saved</div>
      </StateView>,
      { wrapper },
    );
    expect(screen.getByTestId("saved")).toBeInTheDocument();
  });
});
