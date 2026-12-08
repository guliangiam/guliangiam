import { beforeEach, describe, expect, it, vi } from "vitest";
import { render, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { createTestWrapper } from "@/test-utils/render";

const mocks = vi.hoisted(() => ({
  listEvents: vi.fn<(...args: unknown[]) => Promise<unknown>>(),
  listAggregates: vi.fn<(...args: unknown[]) => Promise<unknown>>(),
  refreshAggregate: vi.fn<(...args: unknown[]) => Promise<unknown>>(),
  ingestEvents: vi.fn<(...args: unknown[]) => Promise<unknown>>(),
}));

vi.mock("@/shared/api/iam/metering", () => ({
  listMeteringEvents: mocks.listEvents,
  listMeteringAggregates: mocks.listAggregates,
  refreshMeteringAggregate: mocks.refreshAggregate,
  ingestMeteringEvents: mocks.ingestEvents,
}));

vi.mock("@/shared/hooks/usePermissions", () => ({
  usePermissions: () => ({ isLoading: false, hasAction: () => true, hasResource: () => true }),
}));

vi.mock("react-i18next", () => ({
  useTranslation: () => ({
    t: (key: string, fallback?: unknown) => (typeof fallback === "string" ? fallback : key),
    i18n: { language: "en" },
  }),
}));

import MeteringEventsTab from "./MeteringEventsTab";
import MeteringAggregatesTab from "./MeteringAggregatesTab";

function eventRow(id: string) {
  return {
    id,
    eventType: "ai.usage.tokens",
    subject: "key-1",
    quantity: 1,
    unit: "token",
    occurredAt: "2026-12-01T00:00:00Z",
    createdAt: "2026-12-01T00:00:00Z",
    metadata: {},
  };
}

function aggregateRow(id: string) {
  return {
    id,
    period: "2026-12-01",
    metric: "ai.usage.tokens",
    subject: "key-1",
    quantity: 1,
    unit: "token",
    calculatedAt: "2026-12-01T00:00:00Z",
    createdAt: "2026-12-01T00:00:00Z",
  };
}

describe("metering server pagination", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    mocks.listEvents.mockImplementation((params: { page?: number; pageSize?: number }) => {
      const page = params.page ?? 1;
      return Promise.resolve({
        items: [eventRow(`event-page-${page}`)],
        page: { page, pageSize: params.pageSize ?? 50, total: 120 },
      });
    });
    mocks.listAggregates.mockImplementation((params: { page?: number; pageSize?: number }) => {
      const page = params.page ?? 1;
      return Promise.resolve({
        items: [aggregateRow(`aggregate-page-${page}`)],
        page: { page, pageSize: params.pageSize ?? 50, total: 120 },
      });
    });
  });

  it("requests the next events page", async () => {
    const user = userEvent.setup();
    const { container } = render(<MeteringEventsTab />, {
      wrapper: createTestWrapper(),
    });
    await waitFor(() => expect(mocks.listEvents).toHaveBeenCalled());
    await waitFor(() => expect(container.querySelector(".ant-pagination-item-2 a")).not.toBeNull());
    const next = container.querySelector(".ant-pagination-item-2 a");
    await user.click(next!);
    await waitFor(
      () => expect(mocks.listEvents.mock.calls.some(([params]) => params?.page === 2)).toBe(true),
      { timeout: 3000 },
    );
  });

  it("requests the next aggregates page", async () => {
    const user = userEvent.setup();
    const { container } = render(<MeteringAggregatesTab />, {
      wrapper: createTestWrapper(),
    });
    await waitFor(() => expect(mocks.listAggregates).toHaveBeenCalled());
    await waitFor(() => expect(container.querySelector(".ant-pagination-item-2 a")).not.toBeNull());
    const next = container.querySelector(".ant-pagination-item-2 a");
    await user.click(next!);
    await waitFor(
      () =>
        expect(mocks.listAggregates.mock.calls.some(([params]) => params?.page === 2)).toBe(true),
      { timeout: 3000 },
    );
  });
});
