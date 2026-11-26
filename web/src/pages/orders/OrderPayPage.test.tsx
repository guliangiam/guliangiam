import { render, screen } from "@testing-library/react";
import { MemoryRouter, Route, Routes } from "react-router-dom";
import { beforeEach, describe, expect, it, vi } from "vitest";
import type { IamOrderDetail } from "@/shared/api/iam";
import { createTestWrapper } from "@/test-utils/render";
import OrderPayPage from "./OrderPayPage";

const mockGetIamOrder = vi.fn<() => Promise<IamOrderDetail>>();

vi.mock("@/shared/api/iam", () => ({
  getIamOrder: () => mockGetIamOrder(),
  getIamOrderIfChanged: vi.fn<(...args: unknown[]) => unknown>(),
}));

vi.mock("react-i18next", () => ({
  useTranslation: () => ({ t: (key: string) => key, i18n: { language: "en" } }),
}));

function renderPage() {
  render(
    <MemoryRouter initialEntries={["/orders/order-1"]}>
      <Routes>
        <Route path="/orders/:id" element={<OrderPayPage />} />
      </Routes>
    </MemoryRouter>,
    { wrapper: createTestWrapper() },
  );
}

describe("OrderPayPage accessibility", () => {
  beforeEach(() => {
    mockGetIamOrder.mockResolvedValue({
      id: "order-1",
      organizationId: "org-1",
      name: "order-1",
      displayName: "Pro plan",
      price: 99,
      currency: "CNY",
      state: "payment_pending",
      paymentUrl: "https://pay.test/checkout/session-secret",
      createdAt: "2026-01-01T00:00:00Z",
      updatedAt: "2026-01-01T00:00:00Z",
      couponDiscount: 0,
      revision: 1,
      terminal: false,
      awaitingPayment: true,
      pollAfterSeconds: 60,
    });
  });

  it("names the payment QR without exposing the checkout URL", async () => {
    renderPage();

    const qr = await screen.findByRole("img", { name: "order.pay.scanToPay" });
    expect(qr).not.toHaveAccessibleName(/session-secret|pay\.test/i);
  });
});
