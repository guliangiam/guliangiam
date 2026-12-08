import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { act, fireEvent, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { Form, type FormInstance } from "antd";
import { useLayoutEffect } from "react";
import { createMemoryRouter, RouterProvider, useParams } from "react-router-dom";

import { createTestWrapper } from "@/test-utils/render";
import { HttpError } from "@/shared/api/http";
import PaymentDetailPage from "./PaymentDetailPage";

const permissionState = vi.hoisted(() => ({
  allowed: true,
  actionAllowed: true,
  resourceAllowed: true,
  loading: false,
}));

const {
  mockGetPayment,
  mockPatchPayment,
  mockDeletePayment,
  mockInvoicePayment,
  mockListAttempts,
  mockListRefunds,
} = vi.hoisted(() => ({
  mockGetPayment: vi.fn<(...args: unknown[]) => Promise<unknown>>(),
  mockPatchPayment: vi.fn<(...args: unknown[]) => Promise<unknown>>(),
  mockDeletePayment: vi.fn<(...args: unknown[]) => Promise<unknown>>(),
  mockInvoicePayment: vi.fn<(...args: unknown[]) => Promise<unknown>>(),
  mockListAttempts: vi.fn<(...args: unknown[]) => Promise<unknown>>(),
  mockListRefunds: vi.fn<(...args: unknown[]) => Promise<unknown>>(),
}));

vi.mock("@/shared/api/iam", async (importOriginal) => {
  const actual = await importOriginal<typeof import("@/shared/api/iam")>();
  return {
    ...actual,
    getIamPayment: (...args: unknown[]) => mockGetPayment(...args),
    patchIamPayment: (...args: unknown[]) => mockPatchPayment(...args),
    deleteIamPayment: (...args: unknown[]) => mockDeletePayment(...args),
    invoicePayment: (...args: unknown[]) => mockInvoicePayment(...args),
  };
});

vi.mock("@/shared/api/payments-admin", async (importOriginal) => {
  const actual = await importOriginal<typeof import("@/shared/api/payments-admin")>();
  return {
    ...actual,
    listAttemptsByPayment: (...args: unknown[]) => mockListAttempts(...args),
    listRefundsByPayment: (...args: unknown[]) => mockListRefunds(...args),
  };
});

vi.mock("@/shared/hooks/usePermissions", () => ({
  usePermissions: () => ({
    hasAction: () => permissionState.actionAllowed,
    hasResource: () => permissionState.resourceAllowed,
    isLoading: permissionState.loading,
  }),
}));

vi.mock("@/shared/hooks/useResourceNames", () => ({
  useOrganizationNames: () => ({ nameMap: new Map([["org-1", "Built-in"]]) }),
}));

vi.mock("react-i18next", () => ({
  useTranslation: () => {
    const t = (key: string) => key;
    const i18n = { language: "en" };
    return Object.assign([t, i18n], { t, i18n });
  },
}));

const payment = {
  id: "payment-1",
  organizationId: "org-1",
  name: "payment",
  displayName: "Original payment",
  provider: "manual",
  providerName: "Manual",
  type: "one_time",
  user: "user-1",
  product: "product-1",
  productName: "Product",
  productDisplayName: "Product",
  detail: "",
  price: 12.34,
  currency: "CNY",
  state: "created",
  personName: "Original person",
  personIdCard: "",
  personEmail: "",
  personPhone: "",
  invoiceType: "Individual",
  invoiceTitle: "",
  invoiceTaxId: "",
  invoiceRemark: "",
  invoiceUrl: "",
  payUrl: "",
  successUrl: "",
  outOrderNo: "out-1",
  order: "order-1",
  message: "",
  revision: 3,
  createdAt: "2026-11-25T00:00:00Z",
  updatedAt: "2026-11-25T00:00:00Z",
};

async function renderPage(onSecondRouteCommit?: () => void) {
  const user = userEvent.setup({ pointerEventsCheck: 0 });
  function PaymentRoute() {
    const { id } = useParams<{ id: string }>();
    useLayoutEffect(() => {
      if (id === "payment-2") onSecondRouteCommit?.();
    }, [id]);
    return <PaymentDetailPage />;
  }
  const router = createMemoryRouter(
    [
      { path: "/payments/:id", element: <PaymentRoute /> },
      { path: "/payments", element: <div>payments list</div> },
    ],
    { initialEntries: ["/payments/payment-1"] },
  );
  const view = render(<RouterProvider router={router} />, { wrapper: createTestWrapper() });
  await screen.findByDisplayValue("Original payment");
  return { ...view, user, router };
}

function deferFormValidation(formIndex: number) {
  const originalUseForm = Form.useForm;
  const wrapped = new WeakSet<FormInstance>();
  let index = 0;
  let finish: (() => void) | undefined;

  vi.spyOn(Form, "useForm").mockImplementation(() => {
    const result = originalUseForm();
    const form = result[0];
    if (form && index++ === formIndex && !wrapped.has(form)) {
      wrapped.add(form);
      const validateFields = form.validateFields.bind(form);
      form.validateFields = ((...args: Parameters<typeof validateFields>) =>
        new Promise((resolve, reject) => {
          finish = () => void validateFields(...args).then(resolve, reject);
        })) as typeof form.validateFields;
    }
    return result;
  });

  return {
    get finish() {
      return finish;
    },
  };
}

describe("PaymentDetailPage form boundaries", () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });

  beforeEach(() => {
    vi.clearAllMocks();
    permissionState.allowed = true;
    permissionState.actionAllowed = true;
    permissionState.resourceAllowed = true;
    permissionState.loading = false;
    mockGetPayment.mockResolvedValue(payment);
    mockPatchPayment.mockResolvedValue(payment);
    mockDeletePayment.mockResolvedValue(undefined);
    mockInvoicePayment.mockResolvedValue(payment);
    mockListAttempts.mockResolvedValue({ items: [], page: { page: 1, pageSize: 20, total: 0 } });
    mockListRefunds.mockResolvedValue({ items: [], page: { page: 1, pageSize: 20, total: 0 } });
  });

  it("renders payment and invoice forms as siblings without nested form DOM", async () => {
    const { user } = await renderPage();
    await user.click(screen.getByRole("button", { name: "invoiceInfo" }));

    const forms = document.querySelectorAll("form");
    expect(forms).toHaveLength(2);
    expect(document.querySelector("form form")).toBeNull();

    const paymentForm = screen.getByLabelText("displayName").closest("form");
    const invoiceForm = screen.getByLabelText("personName").closest("form");
    expect(paymentForm).not.toBeNull();
    expect(invoiceForm).not.toBeNull();
    expect(paymentForm).not.toBe(invoiceForm);
    expect(screen.getByRole("button", { name: /issueInvoice/ }).closest("form")).toBe(invoiceForm);

    const layout = screen.getByLabelText("displayName").closest(".gl-form-grid");
    expect(layout?.tagName).toBe("DIV");
    expect(layout).toContainElement(invoiceForm);
  });

  it("guards navigation after payment fields change", async () => {
    const confirm = vi.spyOn(window, "confirm").mockReturnValue(false);
    const { user, router } = await renderPage();
    const displayName = screen.getByLabelText("displayName");
    await user.clear(displayName);
    await user.type(displayName, "Unsaved payment");

    await act(async () => {
      await router.navigate("/payments");
    });

    expect(confirm).toHaveBeenCalledWith("unsavedChanges.defaultMessage");
    expect(router.state.location.pathname).toBe("/payments/payment-1");
  });

  it("guards navigation after invoice fields change", async () => {
    const confirm = vi.spyOn(window, "confirm").mockReturnValue(false);
    const { user, router } = await renderPage();
    await user.click(screen.getByRole("button", { name: "invoiceInfo", exact: true }));
    const personName = screen.getByLabelText("personName");
    await user.clear(personName);
    await user.type(personName, "Unsaved invoice person");

    await act(async () => {
      await router.navigate("/payments");
    });

    expect(confirm).toHaveBeenCalledWith("unsavedChanges.defaultMessage");
    expect(router.state.location.pathname).toBe("/payments/payment-1");
  });

  it.each(["cancel", "navigate"])(
    "keeps sibling invoice changes guarded during pending payment %s",
    async (action) => {
      let finishSave!: () => void;
      mockPatchPayment.mockImplementationOnce(
        () =>
          new Promise((resolve) => {
            finishSave = () => resolve(payment);
          }),
      );
      const confirm = vi.spyOn(window, "confirm").mockReturnValue(false);
      const { user, router } = await renderPage();
      await user.click(screen.getByRole("button", { name: "invoiceInfo", exact: true }));
      const personName = screen.getByLabelText("personName");
      await user.clear(personName);
      await user.type(personName, "Keep invoice while payment saves");
      const saveButton = screen.getByRole("button", { name: "save", exact: true });
      await user.click(saveButton);
      await waitFor(() => expect(mockPatchPayment).toHaveBeenCalledOnce());
      expect(personName).toBeDisabled();
      await act(async () => {
        fireEvent.submit(personName.closest("form")!);
      });
      expect(mockInvoicePayment).not.toHaveBeenCalled();

      if (action === "cancel") {
        await user.click(screen.getByRole("button", { name: "backToList", exact: true }));
      } else {
        await act(async () => {
          await router.navigate("/payments");
        });
      }
      await act(async () => finishSave());

      expect(confirm).toHaveBeenCalledWith("unsavedChanges.defaultMessage");
      expect(router.state.location.pathname).toBe("/payments/payment-1");
      expect(personName).toHaveValue("Keep invoice while payment saves");
    },
  );

  it.each(["reset", "save"])("releases the unsaved-changes guard after %s", async (action) => {
    const confirm = vi.spyOn(window, "confirm").mockReturnValue(false);
    const { user, router } = await renderPage();
    const displayName = screen.getByLabelText("displayName");
    await user.clear(displayName);
    await user.type(displayName, "Changed payment");
    await user.click(screen.getByRole("button", { name: action, exact: true }));
    const expectedSaves = action === "save" ? 1 : 0;
    await waitFor(() => expect(mockPatchPayment).toHaveBeenCalledTimes(expectedSaves));

    await act(async () => {
      await router.navigate("/payments");
    });

    expect(confirm).not.toHaveBeenCalled();
    expect(router.state.location.pathname).toBe("/payments");
  });

  it("submits only invoice fields when issuing an invoice", async () => {
    const { user } = await renderPage();
    await user.click(screen.getByRole("button", { name: "invoiceInfo" }));
    const personName = screen.getByLabelText("personName");
    await user.clear(personName);
    await user.type(personName, "Invoice person");
    await user.click(screen.getByRole("button", { name: /issueInvoice/ }));

    await waitFor(() => expect(mockInvoicePayment).toHaveBeenCalledTimes(1));
    expect(mockInvoicePayment).toHaveBeenCalledWith("payment-1", {
      personName: "Invoice person",
      personIdCard: "",
      personEmail: "",
      personPhone: "",
      invoiceType: "Individual",
      invoiceTitle: "",
      invoiceTaxId: "",
      invoiceRemark: "",
      revision: 3,
    });
    expect(mockPatchPayment).not.toHaveBeenCalled();
  });

  it("releases the invoice unsaved-changes guard after a successful submission", async () => {
    const confirm = vi.spyOn(window, "confirm").mockReturnValue(false);
    const { user, router } = await renderPage();
    await user.click(screen.getByRole("button", { name: "invoiceInfo", exact: true }));
    const personName = screen.getByLabelText("personName");
    await user.clear(personName);
    await user.type(personName, "Submitted invoice person");
    await user.click(screen.getByRole("button", { name: /issueInvoice/ }));
    await waitFor(() => expect(mockInvoicePayment).toHaveBeenCalledOnce());

    await act(async () => {
      await router.navigate("/payments");
    });

    expect(confirm).not.toHaveBeenCalled();
    expect(router.state.location.pathname).toBe("/payments");
  });

  it("keeps the invoice unsaved-changes guard after a failed submission", async () => {
    mockInvoicePayment.mockRejectedValueOnce(new HttpError(500, {}, "upstream unavailable"));
    const confirm = vi.spyOn(window, "confirm").mockReturnValue(false);
    const { user, router } = await renderPage();
    await user.click(screen.getByRole("button", { name: "invoiceInfo", exact: true }));
    const personName = screen.getByLabelText("personName");
    await user.clear(personName);
    await user.type(personName, "Keep this invoice edit");
    const issueButton = screen.getByRole("button", { name: /issueInvoice/ });
    await user.click(issueButton);

    await waitFor(() => expect(mockInvoicePayment).toHaveBeenCalledOnce());
    await waitFor(() => expect(issueButton).toBeEnabled());
    await act(async () => {
      await router.navigate("/payments");
    });

    expect(confirm).toHaveBeenCalledWith("unsavedChanges.defaultMessage");
    expect(router.state.location.pathname).toBe("/payments/payment-1");
    expect(personName).toHaveValue("Keep this invoice edit");
  });

  it("asks for confirmation before manually recording a succeeded payment", async () => {
    const { user } = await renderPage();
    const stateSelect = screen.getByRole("combobox", { name: "statusLabel" });
    await user.click(stateSelect);
    await user.click(await screen.findByText("enumValues.succeeded"));
    await user.click(screen.getByRole("button", { name: "save", exact: true }));

    expect(await screen.findByText("paymentSettlementConfirmTitle")).toBeInTheDocument();
    expect(mockPatchPayment).not.toHaveBeenCalled();
    await user.click(screen.getByRole("button", { name: "cancel" }));
    expect(mockPatchPayment).not.toHaveBeenCalled();
  });

  it("submits only payment fields when saving payment details", async () => {
    const { user } = await renderPage();
    const displayName = screen.getByLabelText("displayName");
    await user.clear(displayName);
    await user.type(displayName, "Updated payment");
    await user.click(screen.getByRole("button", { name: "save" }));

    await waitFor(() => expect(mockPatchPayment).toHaveBeenCalledTimes(1));
    expect(mockPatchPayment).toHaveBeenCalledWith("payment-1", {
      displayName: "Updated payment",
      state: "created",
      revision: 3,
    });
    expect(mockInvoicePayment).not.toHaveBeenCalled();
  });

  it("restores server values and clears validation when resetting payment details", async () => {
    const { user } = await renderPage();
    const displayName = screen.getByLabelText("displayName");
    await user.clear(displayName);
    await user.click(screen.getByRole("button", { name: "save", exact: true }));
    expect(await screen.findByText("validation.displayNameRequired")).toBeTruthy();

    await user.click(screen.getByRole("button", { name: "reset", exact: true }));
    expect(displayName).toHaveValue("Original payment");
    await waitFor(() => expect(screen.queryByText("validation.displayNameRequired")).toBeNull());
    expect(mockPatchPayment).not.toHaveBeenCalled();
  });

  it("keeps duplicate payment saves locked until the request settles", async () => {
    let finishSave!: () => void;
    mockPatchPayment.mockImplementationOnce(
      () =>
        new Promise((resolve) => {
          finishSave = () => resolve(payment);
        }),
    );
    const { user } = await renderPage();
    const saveButton = screen.getByRole("button", { name: "save", exact: true });
    await user.click(saveButton);
    await waitFor(() => expect(mockPatchPayment).toHaveBeenCalledOnce());
    expect(screen.getByLabelText("displayName")).toBeDisabled();
    await user.click(saveButton);
    expect(mockPatchPayment).toHaveBeenCalledOnce();

    await act(async () => finishSave());
    await waitFor(() => expect(saveButton).toBeEnabled());
    expect(screen.getByLabelText("displayName")).toBeEnabled();
  });

  it("keeps payment edits and dirty protection while a failed save is pending", async () => {
    let rejectSave!: (reason: unknown) => void;
    mockPatchPayment.mockImplementationOnce(
      () =>
        new Promise((_resolve, reject) => {
          rejectSave = reject;
        }),
    );
    const confirm = vi.spyOn(window, "confirm").mockReturnValue(false);
    const { user, router } = await renderPage();
    const displayName = screen.getByLabelText("displayName");
    await user.clear(displayName);
    await user.type(displayName, "Keep while save is pending");
    await user.click(screen.getByRole("button", { name: "save", exact: true }));
    await waitFor(() => expect(mockPatchPayment).toHaveBeenCalledOnce());

    const resetButton = screen.getByRole("button", { name: "reset", exact: true });
    expect(resetButton).toBeDisabled();
    fireEvent.click(resetButton);
    expect(displayName).toHaveValue("Keep while save is pending");

    await act(async () => rejectSave(new HttpError(500, {}, "upstream unavailable")));
    await waitFor(() => expect(resetButton).toBeEnabled());
    expect(displayName).toHaveValue("Keep while save is pending");
    await act(async () => {
      await router.navigate("/payments");
    });
    expect(confirm).toHaveBeenCalledWith("unsavedChanges.defaultMessage");
    expect(router.state.location.pathname).toBe("/payments/payment-1");

    await user.click(resetButton);
    expect(displayName).toHaveValue("Original payment");
  });

  it("surfaces payment save failures without losing the edited value", async () => {
    mockPatchPayment.mockRejectedValueOnce(new HttpError(500, {}, "upstream unavailable"));
    const { user } = await renderPage();
    const displayName = screen.getByLabelText("displayName");
    await user.clear(displayName);
    await user.type(displayName, "Keep this edit");
    await user.click(screen.getByRole("button", { name: "save", exact: true }));

    await waitFor(() => {
      const submitAlert = screen
        .getAllByRole("alert")
        .find((element) => element.classList.contains("ant-alert"));
      expect(submitAlert).toHaveTextContent("common:serverError.unavailable");
    });
    expect(displayName).toHaveValue("Keep this edit");
    expect(mockInvoicePayment).not.toHaveBeenCalled();
  });

  it("clears the submit error when resetting after a failed payment save", async () => {
    mockPatchPayment.mockRejectedValueOnce(new HttpError(500, {}, "upstream unavailable"));
    const { user } = await renderPage();
    const displayName = screen.getByLabelText("displayName");
    await user.clear(displayName);
    await user.type(displayName, "Keep this edit");
    await user.click(screen.getByRole("button", { name: "save", exact: true }));

    await waitFor(() => {
      expect(document.querySelector(".ant-alert")).toHaveTextContent(
        "common:serverError.unavailable",
      );
    });
    await user.click(screen.getByRole("button", { name: "reset", exact: true }));

    await waitFor(() => expect(document.querySelector(".ant-alert")).toBeNull());
    expect(displayName).toHaveValue("Original payment");
  });

  it("hides payment and invoice submit actions when write permission is denied", async () => {
    permissionState.allowed = false;
    permissionState.actionAllowed = false;
    permissionState.resourceAllowed = false;
    const { user } = await renderPage();
    expect(screen.queryByRole("button", { name: "save", exact: true })).toBeNull();
    await user.click(screen.getByRole("button", { name: "invoiceInfo", exact: true }));
    expect(screen.queryByRole("button", { name: /issueInvoice/ })).toBeNull();
  });

  it("submits payment fields when Enter is pressed", async () => {
    const { user } = await renderPage();
    const displayName = screen.getByLabelText("displayName");
    await user.clear(displayName);
    await user.type(displayName, "Enter saves payment{Enter}");

    await waitFor(() => expect(mockPatchPayment).toHaveBeenCalledOnce());
    expect(mockPatchPayment).toHaveBeenCalledWith("payment-1", {
      displayName: "Enter saves payment",
      state: "created",
      revision: 3,
    });
    expect(mockInvoicePayment).not.toHaveBeenCalled();
  });

  it("routes native payment submission through the shared submit guard", async () => {
    let finishSave!: () => void;
    mockPatchPayment.mockImplementationOnce(
      () =>
        new Promise((resolve) => {
          finishSave = () => resolve(payment);
        }),
    );
    const { user } = await renderPage();
    const paymentForm = screen.getByLabelText("displayName").closest("form");
    const saveButton = screen.getByRole("button", { name: "save", exact: true });
    expect(paymentForm).not.toBeNull();

    await user.clear(screen.getByLabelText("displayName"));
    await user.type(screen.getByLabelText("displayName"), "Native submit uses shared guard");
    await act(async () => {
      fireEvent.submit(paymentForm!);
    });
    await waitFor(() => expect(mockPatchPayment).toHaveBeenCalledOnce());
    expect(mockPatchPayment).toHaveBeenCalledWith("payment-1", {
      displayName: "Native submit uses shared guard",
      state: "created",
      revision: 3,
    });

    await act(async () => {
      fireEvent.submit(paymentForm!);
    });
    expect(mockPatchPayment).toHaveBeenCalledOnce();
    expect(saveButton).toBeDisabled();

    await act(async () => finishSave());
    await waitFor(() => expect(saveButton).toBeEnabled());
  });

  it("validates native payment submission without bypassing field errors", async () => {
    const { user } = await renderPage();
    const paymentForm = screen.getByLabelText("displayName").closest("form");
    expect(paymentForm).not.toBeNull();

    await user.clear(screen.getByLabelText("displayName"));
    await act(async () => {
      fireEvent.submit(paymentForm!);
    });

    expect(await screen.findByText("validation.displayNameRequired")).toBeTruthy();
    expect(mockPatchPayment).not.toHaveBeenCalled();
  });

  it("preserves unsaved payment edits when invoice success refreshes detail data", async () => {
    mockGetPayment
      .mockResolvedValueOnce(payment)
      .mockResolvedValue({ ...payment, displayName: "Refreshed from server" });
    const { user } = await renderPage();
    const displayName = screen.getByLabelText("displayName");
    await user.clear(displayName);
    await user.type(displayName, "Keep this unsaved edit");

    await user.click(screen.getByRole("button", { name: "invoiceInfo", exact: true }));
    await user.click(screen.getByRole("button", { name: /issueInvoice/ }));

    await waitFor(() => expect(mockGetPayment).toHaveBeenCalledTimes(2));
    expect(displayName).toHaveValue("Keep this unsaved edit");
  });

  it("preserves unsaved invoice edits when payment fields change", async () => {
    const { user } = await renderPage();
    await user.click(screen.getByRole("button", { name: "invoiceInfo", exact: true }));
    const personName = screen.getByLabelText("personName");
    await user.clear(personName);
    await user.type(personName, "Keep this unsaved invoice person");

    const displayName = screen.getByLabelText("displayName");
    await user.clear(displayName);
    await user.type(displayName, "Changed payment");

    expect(personName).toHaveValue("Keep this unsaved invoice person");
  });

  it.each(["enter", "native"])(
    "blocks %s payment submission without write permission",
    async (mode) => {
      permissionState.allowed = false;
      permissionState.actionAllowed = false;
      permissionState.resourceAllowed = false;
      const { user } = await renderPage();
      const displayName = screen.getByLabelText("displayName");
      await user.clear(displayName);
      await user.type(displayName, "Unauthorized edit");
      if (mode === "enter") {
        await user.type(displayName, "{Enter}");
      } else {
        await act(async () => {
          fireEvent.submit(displayName.closest("form")!);
        });
      }

      expect(mockPatchPayment).not.toHaveBeenCalled();
      expect(displayName).toHaveValue("Unauthorized edit");
    },
  );

  it("locks invoice fields and native submissions until the request settles", async () => {
    let finishInvoice!: () => void;
    mockInvoicePayment.mockImplementationOnce(
      () =>
        new Promise((resolve) => {
          finishInvoice = () => resolve(payment);
        }),
    );
    const { user } = await renderPage();
    await user.click(screen.getByRole("button", { name: "invoiceInfo", exact: true }));
    const personName = screen.getByLabelText("personName");
    const invoiceForm = personName.closest("form");
    expect(invoiceForm).not.toBeNull();

    await act(async () => {
      fireEvent.submit(invoiceForm!);
    });
    await waitFor(() => expect(mockInvoicePayment).toHaveBeenCalledOnce());
    expect(personName).toBeDisabled();
    await act(async () => {
      fireEvent.submit(invoiceForm!);
    });
    expect(mockInvoicePayment).toHaveBeenCalledOnce();

    await act(async () => finishInvoice());
    await waitFor(() => expect(personName).toBeEnabled());
  });

  it("reloads server values when returning to a previously edited payment", async () => {
    const confirm = vi.spyOn(window, "confirm").mockReturnValue(true);
    mockGetPayment.mockImplementation((id: unknown) =>
      Promise.resolve(
        id === "payment-2"
          ? { ...payment, id: "payment-2", displayName: "Second payment", revision: 4 }
          : payment,
      ),
    );
    const { user, router } = await renderPage();
    const displayName = screen.getByLabelText("displayName");
    await user.clear(displayName);
    await user.type(displayName, "Old unsaved payment");

    await act(async () => {
      await router.navigate("/payments/payment-2");
    });
    await screen.findByDisplayValue("Second payment");
    await act(async () => {
      await router.navigate("/payments/payment-1");
    });
    const restored = await screen.findByDisplayValue("Original payment");
    await user.click(screen.getByRole("button", { name: "save", exact: true }));

    await waitFor(() => expect(mockPatchPayment).toHaveBeenCalledOnce());
    expect(confirm).toHaveBeenCalled();
    expect(mockPatchPayment).toHaveBeenCalledWith("payment-1", {
      displayName: "Original payment",
      state: "created",
      revision: 3,
    });
    expect(restored).toHaveValue("Original payment");
  });

  it("loads the new payment values when the route id changes with unsaved edits", async () => {
    const confirm = vi.spyOn(window, "confirm").mockReturnValue(true);
    const secondPayment = {
      ...payment,
      id: "payment-2",
      displayName: "Second payment",
      personName: "Second person",
      revision: 4,
    };
    mockGetPayment.mockImplementation((id: unknown) =>
      Promise.resolve(id === "payment-2" ? secondPayment : payment),
    );
    const { user, router } = await renderPage();
    const displayName = screen.getByLabelText("displayName");
    await user.clear(displayName);
    await user.type(displayName, "Old unsaved payment");

    await act(async () => {
      await router.navigate("/payments/payment-2");
    });

    expect(confirm).toHaveBeenCalled();
    const nextDisplayName = await screen.findByDisplayValue("Second payment");
    await user.click(screen.getByRole("button", { name: "save", exact: true }));
    await waitFor(() => expect(mockPatchPayment).toHaveBeenCalledOnce());
    expect(mockPatchPayment).toHaveBeenCalledWith("payment-2", {
      displayName: "Second payment",
      state: "created",
      revision: 4,
    });
    expect(nextDisplayName).toHaveValue("Second payment");
  });

  it.each(["resource", "loading"])(
    "blocks native invoice submission when %s permission is not ready",
    async (mode) => {
      if (mode === "resource") permissionState.resourceAllowed = false;
      else permissionState.loading = true;
      const { user } = await renderPage();
      await user.click(screen.getByRole("button", { name: "invoiceInfo", exact: true }));
      const invoiceForm = screen.getByLabelText("personName").closest("form");
      expect(invoiceForm).not.toBeNull();

      await act(async () => {
        fireEvent.submit(invoiceForm!);
      });

      expect(mockInvoicePayment).not.toHaveBeenCalled();
    },
  );

  it("keeps the shared write lock until payment detail refetch settles", async () => {
    let finishRefetch!: (value: unknown) => void;
    mockGetPayment.mockResolvedValueOnce(payment).mockImplementationOnce(
      () =>
        new Promise((resolve) => {
          finishRefetch = resolve;
        }),
    );
    mockPatchPayment.mockResolvedValueOnce({ ...payment, revision: 4 });
    const { user } = await renderPage();
    await user.clear(screen.getByLabelText("displayName"));
    await user.type(screen.getByLabelText("displayName"), "Save before invoice");
    await user.click(screen.getByRole("button", { name: "save", exact: true }));
    await waitFor(() => expect(mockGetPayment).toHaveBeenCalledTimes(2));
    await user.click(screen.getByRole("button", { name: "invoiceInfo", exact: true }));
    const personName = screen.getByLabelText("personName");
    expect(personName).toBeDisabled();
    await act(async () => {
      fireEvent.submit(personName.closest("form")!);
    });
    expect(mockInvoicePayment).not.toHaveBeenCalled();

    await act(async () => finishRefetch({ ...payment, revision: 4 }));
    await waitFor(() => expect(personName).toBeEnabled());
    await user.click(screen.getByRole("button", { name: /issueInvoice/ }));
    await waitFor(() => expect(mockInvoicePayment).toHaveBeenCalledOnce());
    expect(mockInvoicePayment.mock.calls[0][1]).toMatchObject({ revision: 4 });
  });

  it("does not navigate from a stale delete success after the route changes", async () => {
    let finishDelete!: () => void;
    mockDeletePayment.mockImplementationOnce(
      () =>
        new Promise((resolve) => {
          finishDelete = () => resolve(undefined);
        }),
    );
    mockGetPayment.mockImplementation((id: unknown) =>
      Promise.resolve(
        id === "payment-2"
          ? { ...payment, id: "payment-2", displayName: "Second payment" }
          : payment,
      ),
    );
    const { user, router } = await renderPage();
    await user.click(screen.getByRole("button", { name: "delete", exact: true }));
    const confirmDelete = await waitFor(() => {
      const candidate = screen
        .queryAllByRole("button", { name: "delete", exact: true })
        .find((element) => element.closest(".ant-popover"));
      if (!candidate) throw new Error("delete confirmation not found");
      return candidate;
    });
    await user.click(confirmDelete);
    await waitFor(() => expect(mockDeletePayment).toHaveBeenCalledOnce());

    await act(async () => {
      await router.navigate("/payments/payment-2");
    });
    await screen.findByDisplayValue("Second payment");
    await act(async () => finishDelete());

    expect(router.state.location.pathname).toBe("/payments/payment-2");
    expect(screen.getByDisplayValue("Second payment")).toBeTruthy();
  });

  it("does not start a stale payment write when navigation wins submission validation", async () => {
    mockGetPayment.mockImplementation((id: unknown) =>
      Promise.resolve(
        id === "payment-2"
          ? { ...payment, id: "payment-2", displayName: "Second payment" }
          : payment,
      ),
    );
    const { router } = await renderPage();
    const paymentForm = screen.getByLabelText("displayName").closest("form");
    expect(paymentForm).not.toBeNull();

    await act(async () => {
      fireEvent.submit(paymentForm!);
      void router.navigate("/payments/payment-2");
    });
    await screen.findByDisplayValue("Second payment");

    expect(router.state.location.pathname).toBe("/payments/payment-2");
    expect(mockPatchPayment).not.toHaveBeenCalled();
    expect(mockInvoicePayment).not.toHaveBeenCalled();
  });

  it.each(["save", "enter"])(
    "does not start a stale payment write when %s validation outlives the route",
    async (action) => {
      const validation = deferFormValidation(0);
      mockGetPayment.mockImplementation((id: unknown) =>
        Promise.resolve(
          id === "payment-2"
            ? { ...payment, id: "payment-2", displayName: "Second payment" }
            : payment,
        ),
      );
      const { router } = await renderPage();
      const displayName = screen.getByLabelText("displayName");
      if (action === "save") {
        fireEvent.click(screen.getByRole("button", { name: "save", exact: true }));
      } else {
        fireEvent.keyDown(displayName, { key: "Enter", code: "Enter", keyCode: 13 });
      }
      await waitFor(() => expect(validation.finish).toBeTypeOf("function"));

      await act(async () => {
        await router.navigate("/payments/payment-2");
      });
      await screen.findByDisplayValue("Second payment");
      await act(async () => {
        validation.finish?.();
        await Promise.resolve();
      });

      expect(router.state.location.pathname).toBe("/payments/payment-2");
      expect(mockPatchPayment).not.toHaveBeenCalled();
    },
  );

  it("does not start a stale payment write before passive cleanup after route commit", async () => {
    const validation = deferFormValidation(0);
    mockGetPayment.mockImplementation((id: unknown) =>
      Promise.resolve(
        id === "payment-2"
          ? { ...payment, id: "payment-2", displayName: "Second payment" }
          : payment,
      ),
    );
    const { router } = await renderPage(() => validation.finish?.());
    fireEvent.click(screen.getByRole("button", { name: "save", exact: true }));
    await waitFor(() => expect(validation.finish).toBeTypeOf("function"));

    await act(async () => {
      await router.navigate("/payments/payment-2");
    });

    expect(router.state.location.pathname).toBe("/payments/payment-2");
    expect(mockPatchPayment).not.toHaveBeenCalled();
  });

  it("does not start a stale payment write when validation resumes at router state commit", async () => {
    const validation = deferFormValidation(0);
    mockGetPayment.mockImplementation((id: unknown) =>
      Promise.resolve(
        id === "payment-2"
          ? { ...payment, id: "payment-2", displayName: "Second payment" }
          : payment,
      ),
    );
    const { router } = await renderPage();
    fireEvent.click(screen.getByRole("button", { name: "save", exact: true }));
    await waitFor(() => expect(validation.finish).toBeTypeOf("function"));

    const unsubscribe = router.subscribe((state) => {
      if (state.location.pathname !== "/payments/payment-2") return;
      unsubscribe();
      validation.finish?.();
    });
    await act(async () => {
      await router.navigate("/payments/payment-2");
    });

    expect(router.state.location.pathname).toBe("/payments/payment-2");
    expect(mockPatchPayment).not.toHaveBeenCalled();
  });

  it("does not start a stale invoice write when Enter validation outlives the route", async () => {
    const validation = deferFormValidation(1);
    mockGetPayment.mockImplementation((id: unknown) =>
      Promise.resolve(
        id === "payment-2"
          ? { ...payment, id: "payment-2", displayName: "Second payment" }
          : payment,
      ),
    );
    const { user, router } = await renderPage();
    await user.click(screen.getByRole("button", { name: "invoiceInfo", exact: true }));
    fireEvent.keyDown(screen.getByLabelText("personName"), {
      key: "Enter",
      code: "Enter",
      keyCode: 13,
    });
    await waitFor(() => expect(validation.finish).toBeTypeOf("function"));

    await act(async () => {
      await router.navigate("/payments/payment-2");
    });
    await screen.findByDisplayValue("Second payment");
    await act(async () => {
      validation.finish?.();
      await Promise.resolve();
    });

    expect(router.state.location.pathname).toBe("/payments/payment-2");
    expect(mockInvoicePayment).not.toHaveBeenCalled();
  });

  it("deletes dirty details without a stale unsaved-changes prompt", async () => {
    let finishDelete!: () => void;
    mockDeletePayment.mockImplementationOnce(
      () =>
        new Promise((resolve) => {
          finishDelete = () => resolve(undefined);
        }),
    );
    const confirm = vi.spyOn(window, "confirm").mockReturnValue(false);
    const { user, router } = await renderPage();
    await user.clear(screen.getByLabelText("displayName"));
    await user.type(screen.getByLabelText("displayName"), "Discard on confirmed delete");
    await user.click(screen.getByRole("button", { name: "delete", exact: true }));
    const confirmDelete = await waitFor(() => {
      const candidate = screen
        .queryAllByRole("button", { name: "delete", exact: true })
        .find((element) => element.closest(".ant-popover"));
      if (!candidate) throw new Error("delete confirmation not found");
      return candidate;
    });
    await user.click(confirmDelete);
    await waitFor(() => expect(mockDeletePayment).toHaveBeenCalledOnce());
    expect(screen.getByLabelText("displayName")).toBeDisabled();

    await act(async () => finishDelete());
    expect(await screen.findByText("payments list")).toBeTruthy();
    expect(router.state.location.pathname).toBe("/payments");
    expect(confirm).not.toHaveBeenCalled();
  });

  it("retries a failed payment save from the shared alert", async () => {
    mockPatchPayment
      .mockRejectedValueOnce(new HttpError(500, {}, "upstream unavailable"))
      .mockResolvedValueOnce(payment);
    const { user } = await renderPage();
    await user.clear(screen.getByLabelText("displayName"));
    await user.type(screen.getByLabelText("displayName"), "Retry this payment");
    await user.click(screen.getByRole("button", { name: "save", exact: true }));
    const retry = await screen.findByRole("button", { name: "retry", exact: true });
    await user.click(retry);

    await waitFor(() => expect(mockPatchPayment).toHaveBeenCalledTimes(2));
    expect(mockPatchPayment.mock.calls[1][1]).toMatchObject({ displayName: "Retry this payment" });
  });

  it("shows an alert and retries a failed invoice without losing edits", async () => {
    mockInvoicePayment
      .mockRejectedValueOnce(new HttpError(500, {}, "upstream unavailable"))
      .mockResolvedValueOnce(payment);
    const { user } = await renderPage();
    await user.click(screen.getByRole("button", { name: "invoiceInfo", exact: true }));
    const personName = screen.getByLabelText("personName");
    await user.clear(personName);
    await user.type(personName, "Retry invoice person");
    await user.click(screen.getByRole("button", { name: /issueInvoice/ }));

    await waitFor(() => {
      expect(document.querySelector(".ant-alert")).toHaveTextContent(
        "common:serverError.unavailable",
      );
    });
    expect(personName).toHaveValue("Retry invoice person");
    await user.click(screen.getByRole("button", { name: "retry", exact: true }));
    await waitFor(() => expect(mockInvoicePayment).toHaveBeenCalledTimes(2));
    expect(mockInvoicePayment.mock.calls[1][1]).toMatchObject({
      personName: "Retry invoice person",
    });
  });

  it("retries a failed invoice after a network error without losing edits", async () => {
    mockInvoicePayment
      .mockRejectedValueOnce(new TypeError("Failed to fetch"))
      .mockResolvedValueOnce(payment);
    const { user } = await renderPage();
    await user.click(screen.getByRole("button", { name: "invoiceInfo", exact: true }));
    const personName = screen.getByLabelText("personName");
    await user.clear(personName);
    await user.type(personName, "Network retry person");
    await user.click(screen.getByRole("button", { name: /issueInvoice/ }));

    await waitFor(() => {
      expect(document.querySelector(".ant-alert")).toHaveTextContent("Failed to fetch");
    });
    expect(personName).toHaveValue("Network retry person");
    await user.click(screen.getByRole("button", { name: "retry", exact: true }));
    await waitFor(() => expect(mockInvoicePayment).toHaveBeenCalledTimes(2));
    expect(mockInvoicePayment.mock.calls[1][1]).toMatchObject({
      personName: "Network retry person",
    });
  });

  it("resets invoice fields and releases their dirty guard", async () => {
    const confirm = vi.spyOn(window, "confirm").mockReturnValue(false);
    const { user, router } = await renderPage();
    await user.click(screen.getByRole("button", { name: "invoiceInfo", exact: true }));
    const personName = screen.getByLabelText("personName");
    await user.clear(personName);
    await user.type(personName, "Discard invoice edit");
    await user.click(screen.getByRole("button", { name: "reset", exact: true }));

    expect(personName).toHaveValue("Original person");
    await act(async () => {
      await router.navigate("/payments");
    });
    expect(confirm).not.toHaveBeenCalled();
    expect(router.state.location.pathname).toBe("/payments");
  });
});
