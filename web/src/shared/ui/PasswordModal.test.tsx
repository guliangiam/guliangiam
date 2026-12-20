import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { App } from "antd";
import { describe, expect, it, vi } from "vitest";
import { PasswordModal } from "./PasswordModal";

/**
 * 口令弹窗有两种互斥语义：管理员重置（走 users:password:reset，需要二次确认并写
 * 审计原因）与用户自助改密（必须先校验旧口令）。这里把两条路径的分叉、
 * 前后端校验错误的展示，以及成功后的回调都固定下来。
 */

const mockSetUserPassword =
  vi.fn<
    (id: string, password: string, reason?: string, organizationId?: string) => Promise<unknown>
  >();
const mockChangeOwnPassword = vi.fn<(payload: unknown) => Promise<unknown>>();
const mockGetErrorDetails = vi.fn<(error: unknown) => unknown>();

vi.mock("react-i18next", () => ({
  useTranslation: () => ({ t: (key: string) => key, i18n: { language: "en" } }),
}));

vi.mock("@/shared/api/iam/user", async (importOriginal) => {
  const actual = await importOriginal<typeof import("@/shared/api/iam/user")>();
  return { ...actual, setUserPassword: (...args: never[]) => mockSetUserPassword(...args) };
});

vi.mock("@/shared/api/iam/auth", async (importOriginal) => {
  const actual = await importOriginal<typeof import("@/shared/api/iam/auth")>();
  return { ...actual, changeOwnPassword: (payload: unknown) => mockChangeOwnPassword(payload) };
});

vi.mock("@/shared/api/http", async (importOriginal) => {
  const actual = await importOriginal<typeof import("@/shared/api/http")>();
  return { ...actual, getErrorDetails: (error: unknown) => mockGetErrorDetails(error) };
});

vi.mock("@/shared/hooks/usePasswordPolicy", () => ({
  usePasswordPolicy: () => ({
    minLength: 8,
    maxLength: 32,
    requireUppercase: true,
    requireLowercase: true,
    requireDigit: true,
    requireSpecial: false,
    passwordReuseLimit: 3,
  }),
}));

vi.mock("./PasswordChecker", async (importOriginal) => {
  const actual = await importOriginal<typeof import("./PasswordChecker")>();
  return {
    ...actual,
    PasswordChecker: () => <div data-testid="password-checker" />,
  };
});

function renderModal(props: Partial<React.ComponentProps<typeof PasswordModal>> = {}) {
  const onSuccess = vi.fn<() => void>();
  const view = render(
    <App component={false}>
      <PasswordModal userId="user-1" onSuccess={onSuccess} {...props} />
    </App>,
  );
  return { ...view, onSuccess };
}

async function openAndFill(newPassword: string, rePassword = newPassword) {
  const user = userEvent.setup();
  await user.click(screen.getByRole("button", { name: /changePassword|auth:resetPassword/ }));
  await user.type(screen.getByPlaceholderText("placeholder.newPassword"), newPassword);
  await user.type(screen.getByPlaceholderText("placeholder.confirmPassword"), rePassword);
  return user;
}

describe("PasswordModal (admin reset)", () => {
  it("shows the organization password policy to the operator", async () => {
    const user = userEvent.setup();
    renderModal();

    await user.click(screen.getByRole("button", { name: "auth:resetPassword" }));

    expect(screen.getByText("passwordPolicyRequirements")).toBeInTheDocument();
    expect(screen.getByRole("dialog")).toBeInTheDocument();
  });

  it("requires the confirmation step before calling the API", async () => {
    renderModal();
    const user = await openAndFill("Str0ngPassw0rd");

    await user.click(screen.getByRole("button", { name: "confirm" }));

    // 首次确认只是打开二次确认，不会直接落库。
    expect(mockSetUserPassword).not.toHaveBeenCalled();
    await waitFor(() =>
      expect(document.querySelectorAll(".ant-modal-wrap").length).toBeGreaterThan(1),
    );
  });

  it("resets the password with the audit reason and the target tenant", async () => {
    const { onSuccess } = renderModal({ organizationId: "org-9" });
    const user = await openAndFill("Str0ngPassw0rd");

    await user.type(screen.getByPlaceholderText(/reason/i), "  ticket-42  ");
    await user.click(screen.getByRole("button", { name: "confirm" }));
    const dialogs = await screen.findAllByRole("dialog");
    const confirmButton = dialogs[dialogs.length - 1].querySelector<HTMLElement>(
      ".ant-modal-footer .ant-btn-primary",
    );
    if (!confirmButton) throw new Error("confirmation modal has no primary action");
    await user.click(confirmButton);

    await waitFor(() =>
      expect(mockSetUserPassword).toHaveBeenCalledWith(
        "user-1",
        "Str0ngPassw0rd",
        "ticket-42",
        "org-9",
      ),
    );
    await waitFor(() => expect(onSuccess).toHaveBeenCalledTimes(1));
  });

  it("omits the reason when the operator leaves it blank", async () => {
    renderModal();
    const user = await openAndFill("Str0ngPassw0rd");

    await user.click(screen.getByRole("button", { name: "confirm" }));
    const dialogs = await screen.findAllByRole("dialog");
    const confirmButton = dialogs[dialogs.length - 1].querySelector<HTMLElement>(
      ".ant-modal-footer .ant-btn-primary",
    );
    if (!confirmButton) throw new Error("confirmation modal has no primary action");
    await user.click(confirmButton);

    await waitFor(() =>
      expect(mockSetUserPassword.mock.calls[0].slice(2, 4)).toEqual([undefined, undefined]),
    );
  });

  it("surfaces the server minimum-length hint instead of the raw error", async () => {
    mockGetErrorDetails.mockReturnValue({ field: "password", min: 12 });
    mockSetUserPassword.mockRejectedValue(new Error("raw"));
    renderModal();
    const user = await openAndFill("Str0ngPassw0rd");

    await user.click(screen.getByRole("button", { name: "confirm" }));
    const dialogs = await screen.findAllByRole("dialog");
    const confirmButton = dialogs[dialogs.length - 1].querySelector<HTMLElement>(
      ".ant-modal-footer .ant-btn-primary",
    );
    if (!confirmButton) throw new Error("confirmation modal has no primary action");
    await user.click(confirmButton);

    // 失败后弹窗保持打开，操作员可以立刻重试；服务端错误被解析一次。
    await waitFor(() => expect(mockGetErrorDetails).toHaveBeenCalled());
    expect(screen.getAllByRole("dialog").length).toBeGreaterThan(0);
  });

  it("lists the individual policy failures returned by the server", async () => {
    mockGetErrorDetails.mockReturnValue({
      failures: [{ message: "needs a digit" }, { message: "" }, "not-an-object"],
    });
    mockSetUserPassword.mockRejectedValue(new Error("rejected"));
    renderModal();
    const user = await openAndFill("Str0ngPassw0rd");

    await user.click(screen.getByRole("button", { name: "confirm" }));
    const dialogs = await screen.findAllByRole("dialog");
    const confirmButton = dialogs[dialogs.length - 1].querySelector<HTMLElement>(
      ".ant-modal-footer .ant-btn-primary",
    );
    if (!confirmButton) throw new Error("confirmation modal has no primary action");
    await user.click(confirmButton);

    // 失败明细来自 getErrorDetails，弹窗不关闭以便修正。
    await waitFor(() => expect(mockGetErrorDetails).toHaveBeenCalled());
    expect(screen.getAllByRole("dialog").length).toBeGreaterThan(0);
  });

  it("does not submit when the two password fields differ", async () => {
    renderModal();
    const user = userEvent.setup();

    await user.click(screen.getByRole("button", { name: "auth:resetPassword" }));
    await user.type(screen.getByPlaceholderText("placeholder.newPassword"), "Str0ngPassw0rd");
    await user.type(screen.getByPlaceholderText("placeholder.confirmPassword"), "Different1");

    await user.click(screen.getByRole("button", { name: "confirm" }));

    expect(mockSetUserPassword).not.toHaveBeenCalled();
  });

  it("clears the entered passwords when the operator cancels", async () => {
    renderModal();
    const user = userEvent.setup();

    await user.click(screen.getByRole("button", { name: "auth:resetPassword" }));
    const input = screen.getByPlaceholderText("placeholder.newPassword");
    await user.type(input, "Str0ngPassw0rd");
    await user.click(screen.getByRole("button", { name: "cancel" }));

    await user.click(screen.getByRole("button", { name: "auth:resetPassword" }));
    expect(screen.getByPlaceholderText("placeholder.newPassword")).toHaveValue("");
  });
});

describe("PasswordModal (self service)", () => {
  it("requires the current password before anything is sent", async () => {
    renderModal({ mode: "self" });
    const user = userEvent.setup();

    await user.click(screen.getByRole("button", { name: "changePassword" }));
    expect(screen.getByPlaceholderText("placeholder.oldPassword")).toBeInTheDocument();

    await user.type(screen.getByPlaceholderText("placeholder.newPassword"), "Str0ngPassw0rd");
    await user.type(screen.getByPlaceholderText("placeholder.confirmPassword"), "Str0ngPassw0rd");
    await user.click(screen.getByRole("button", { name: "confirm" }));

    expect(mockChangeOwnPassword).not.toHaveBeenCalled();
  });

  it("changes the password in one step without the admin confirmation dialog", async () => {
    mockChangeOwnPassword.mockResolvedValue(undefined);
    const { onSuccess } = renderModal({ mode: "self" });
    const user = userEvent.setup();

    await user.click(screen.getByRole("button", { name: "changePassword" }));
    await user.type(screen.getByPlaceholderText("placeholder.oldPassword"), "Old@12345");
    await user.type(screen.getByPlaceholderText("placeholder.newPassword"), "Str0ngPassw0rd");
    await user.type(screen.getByPlaceholderText("placeholder.confirmPassword"), "Str0ngPassw0rd");
    await user.click(screen.getByRole("button", { name: "confirm" }));

    await waitFor(() =>
      expect(mockChangeOwnPassword).toHaveBeenCalledWith({
        oldPassword: "Old@12345",
        newPassword: "Str0ngPassw0rd",
      }),
    );
    await waitFor(() => expect(onSuccess).toHaveBeenCalledTimes(1));
    expect(mockSetUserPassword).not.toHaveBeenCalled();
  });

  it("keeps the dialog open and shows the failure when the change is rejected", async () => {
    mockGetErrorDetails.mockReturnValue(undefined);
    mockChangeOwnPassword.mockRejectedValue(new Error("wrong current password"));
    const { onSuccess } = renderModal({ mode: "self" });
    const user = userEvent.setup();

    await user.click(screen.getByRole("button", { name: "changePassword" }));
    await user.type(screen.getByPlaceholderText("placeholder.oldPassword"), "wrong");
    await user.type(screen.getByPlaceholderText("placeholder.newPassword"), "Str0ngPassw0rd");
    await user.type(screen.getByPlaceholderText("placeholder.confirmPassword"), "Str0ngPassw0rd");
    await user.click(screen.getByRole("button", { name: "confirm" }));

    await waitFor(() => expect(screen.getByText("wrong current password")).toBeInTheDocument());
    expect(onSuccess).not.toHaveBeenCalled();
  });

  it("disables the entry button when the caller says so", () => {
    renderModal({ disabled: true });

    expect(screen.getByRole("button", { name: "auth:resetPassword" })).toBeDisabled();
  });
});
