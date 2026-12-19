import { Button, Form } from "antd";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import UserBasicTab from "./UserBasicTab";

vi.mock("react-i18next", () => ({
  useTranslation: () => ({
    t: (
      key: string,
      fallback?: string | { defaultValue?: string },
      options?: { value?: string },
    ) => {
      const template = typeof fallback === "string" ? fallback : (fallback?.defaultValue ?? key);
      return options?.value ? template.replace("{{value}}", options.value) : template;
    },
    i18n: { language: "en", resolvedLanguage: "en" },
  }),
}));

// 头像与联系方式重置是独立子模块，本测试只验证分区版式与必填校验。
vi.mock("@/shared/ui/ImageCropUpload", () => ({
  ImageCropUpload: () => <span>avatar-upload</span>,
}));
vi.mock("@/shared/ui/ResetContactModal", () => ({
  ResetContactModal: () => <span>reset-contact</span>,
}));

type HarnessProps = {
  initialValues?: Record<string, unknown>;
  onFinish?: (values: Record<string, unknown>) => void;
  fieldPermissions?: Record<string, { visible: boolean; disabled: boolean; regex?: string }>;
};

function Harness({
  initialValues = {},
  onFinish = () => undefined,
  fieldPermissions,
}: HarnessProps) {
  const [form] = Form.useForm();
  return (
    <Form form={form} initialValues={initialValues} onFinish={onFinish}>
      <UserBasicTab form={form} fieldPermissions={fieldPermissions} />
      <Button htmlType="submit">submit-basic</Button>
    </Form>
  );
}

describe("UserBasicTab DES-014 §5.4 layout", () => {
  it("renders displayName, first/last name, gender, birthday and language in one basic section", () => {
    render(<Harness initialValues={{ displayName: "Demo User" }} />);

    expect(screen.getByLabelText("displayName")).toHaveValue("Demo User");
    expect(screen.getByLabelText("user.firstName")).toBeInTheDocument();
    expect(screen.getByLabelText("user.lastName")).toBeInTheDocument();
    expect(screen.getByLabelText("user.gender")).toBeInTheDocument();
    expect(screen.getByLabelText("user.birthday")).toBeInTheDocument();
    expect(screen.getByLabelText("language")).toBeInTheDocument();
  });

  it("keeps the avatar in the identity overview only", () => {
    render(<Harness />);
    expect(screen.getAllByText("avatar-upload")).toHaveLength(1);
    expect(screen.getByText("resource:user.identityOverviewSection")).toBeInTheDocument();
  });

  it("blocks submission when displayName is empty", async () => {
    const user = userEvent.setup();
    const onFinish = vi.fn<(values: Record<string, unknown>) => void>();
    render(<Harness onFinish={onFinish} />);

    await user.click(screen.getByRole("button", { name: "submit-basic" }));

    expect(await screen.findByText("user.validation.displayNameRequired")).toBeInTheDocument();
    await waitFor(() => expect(onFinish).not.toHaveBeenCalled());
  });

  it("submits when displayName has content", async () => {
    const user = userEvent.setup();
    const onFinish = vi.fn<(values: Record<string, unknown>) => void>();
    render(<Harness initialValues={{ displayName: "Demo User" }} onFinish={onFinish} />);

    await user.click(screen.getByRole("button", { name: "submit-basic" }));

    await waitFor(() => expect(onFinish).toHaveBeenCalledTimes(1));
    expect(onFinish.mock.calls[0][0].displayName).toBe("Demo User");
  });

  it("keeps an unparseable legacy birthday visible and warns in place", () => {
    render(<Harness initialValues={{ displayName: "Demo", birthday: "not-a-date" }} />);
    expect(screen.getByText(/Unrecognized date value: not-a-date/)).toBeInTheDocument();
  });

  it("applies organization account-item rules to the shared basic fields", () => {
    render(
      <Harness
        initialValues={{ displayName: "Demo" }}
        fieldPermissions={{ Gender: { visible: false, disabled: false, regex: "" } }}
      />,
    );
    expect(screen.queryByLabelText("user.gender")).not.toBeInTheDocument();
  });
});
