import { beforeEach, describe, expect, it, vi } from "vitest";
import { act, renderHook, waitFor } from "@testing-library/react";
import { MemoryRouter, Route, Routes } from "react-router-dom";
import { createTestWrapper } from "@/test-utils/render";

const mocks = vi.hoisted(() => ({
  getOrder: vi.fn<(...args: unknown[]) => Promise<unknown>>(),
  patchOrder: vi.fn<(...args: unknown[]) => Promise<unknown>>(),
  deleteOrder: vi.fn<(...args: unknown[]) => Promise<unknown>>(),
  cancelOrder: vi.fn<(...args: unknown[]) => Promise<unknown>>(),
  payOrder: vi.fn<(...args: unknown[]) => Promise<unknown>>(),
  message: {
    success: vi.fn<(...args: unknown[]) => void>(),
    error: vi.fn<(...args: unknown[]) => void>(),
    info: vi.fn<(...args: unknown[]) => void>(),
    warning: vi.fn<(...args: unknown[]) => void>(),
  },
}));

vi.mock("antd", async (importOriginal) => {
  const actual = await importOriginal<typeof import("antd")>();
  return {
    ...actual,
    App: {
      ...actual.App,
      useApp: () => ({ message: mocks.message }),
    },
  };
});

vi.mock("@/shared/api/iam", () => ({
  getIamOrder: mocks.getOrder,
  patchIamOrder: mocks.patchOrder,
  deleteIamOrder: mocks.deleteOrder,
  cancelExistingOrder: mocks.cancelOrder,
  payExistingOrder: mocks.payOrder,
}));

vi.mock("@/shared/hooks/useResourceNames", () => ({
  useOrganizationNames: () => ({ nameMap: new Map() }),
}));

vi.mock("react-i18next", () => ({
  useTranslation: () => ({
    t: (key: string, fallback?: unknown) => (typeof fallback === "string" ? fallback : key),
    i18n: { language: "en" },
  }),
}));

import { useOrderDetailPageController } from "./useOrderDetailPageController";

function renderController() {
  const Providers = createTestWrapper();
  return renderHook(() => useOrderDetailPageController(), {
    wrapper: ({ children }) => (
      <Providers>
        <MemoryRouter initialEntries={["/orders/order-1"]}>
          <Routes>
            <Route path="/orders/:id" element={children} />
          </Routes>
        </MemoryRouter>
      </Providers>
    ),
  });
}

describe("order payment action feedback", () => {
  let state = "payment_pending";

  beforeEach(() => {
    vi.clearAllMocks();
    state = "payment_pending";
    mocks.getOrder.mockImplementation(async () => ({
      id: "order-1",
      organizationId: "org-1",
      name: "order-1",
      displayName: "Order",
      state,
      revision: 1,
    }));
    mocks.payOrder.mockImplementation(async () => {
      state = "failed";
      return { status: "paid" };
    });
  });

  it("does not report payment success when the gateway reports failure", async () => {
    const { result } = renderController();
    await waitFor(() => expect(result.current.detailQuery.data).toBeDefined());

    await act(async () => {
      await result.current.payMutation.mutateAsync();
    });

    await waitFor(() => expect(mocks.getOrder.mock.calls.length).toBeGreaterThan(1));
    expect(mocks.message.error).toHaveBeenCalledWith("order.paymentFailed");
    expect(mocks.message.success).not.toHaveBeenCalledWith("order.paymentSuccess");
  });
});
