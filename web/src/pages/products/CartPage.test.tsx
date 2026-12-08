import { beforeEach, describe, expect, it, vi } from "vitest";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { MemoryRouter } from "react-router-dom";
import { createTestWrapper } from "@/test-utils/render";
import { useSessionStore } from "@/features/session/session-store";

const mocks = vi.hoisted(() => ({ placeOrder: vi.fn<(...args: unknown[]) => Promise<unknown>>() }));

vi.mock("@/shared/api/iam/order", () => ({ placeOrder: mocks.placeOrder }));
vi.mock("react-i18next", () => ({
  useTranslation: () => ({ t: (key: string) => key, i18n: { language: "en" } }),
}));

import CartPage from "./CartPage";

const CART_KEY = "guliangiam-cart";
const items = [
  {
    productId: "product-paid",
    name: "paid",
    displayName: "Paid product",
    price: 10,
    currency: "CNY",
    quantity: 1,
  },
  {
    productId: "product-failed",
    name: "failed",
    displayName: "Failed product",
    price: 20,
    currency: "CNY",
    quantity: 1,
  },
];

describe("CartPage partial checkout", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    localStorage.setItem(CART_KEY, JSON.stringify(items));
    useSessionStore.setState({
      organization: {
        id: "org-1",
        name: "org",
        displayName: "Org",
        navItems: [],
        userNavItems: [],
      },
    });
    mocks.placeOrder.mockImplementation(async (payload: { products: string[] }) => {
      if (payload.products.includes("product-failed")) throw new Error("gateway down");
      return { id: "order-paid", state: "created" };
    });
  });

  it("removes only successfully ordered items so retry cannot duplicate them", async () => {
    const user = userEvent.setup();
    render(
      <MemoryRouter>
        <CartPage />
      </MemoryRouter>,
      { wrapper: createTestWrapper() },
    );

    await user.click(screen.getByRole("button", { name: "cart.checkout" }));

    await waitFor(() => expect(mocks.placeOrder).toHaveBeenCalledTimes(2));
    await waitFor(() => {
      const stored = JSON.parse(localStorage.getItem(CART_KEY) ?? "[]");
      expect(stored.map((item: { productId: string }) => item.productId)).toEqual([
        "product-failed",
      ]);
    });
  });
});
