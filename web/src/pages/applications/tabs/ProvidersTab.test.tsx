import { act, render, screen, waitFor } from "@testing-library/react";
import { Form } from "antd";
import type { FormInstance } from "antd";
import { MemoryRouter } from "react-router-dom";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { createTestWrapper } from "@/test-utils/render";
import type { ProviderSelectOption } from "@/shared/ui/ProviderItemsEditor";
import { ProvidersTab } from "./ProvidersTab";
import type { ApplicationConfigFormValues, ProviderItem } from "./types";

vi.mock("react-i18next", () => ({
  useTranslation: () => ({ t: (key: string) => key }),
}));

vi.mock("@/shared/api/iam/group", () => ({
  getGroupOptions: vi.fn<() => Promise<unknown>>(async () => []),
}));

vi.mock("@/shared/ui/PermissionGuard", () => ({
  PermissionGuard: ({ children }: { children: React.ReactNode }) => <>{children}</>,
}));

vi.mock("@/shared/ui/ProviderInlineCreateModal", () => ({
  ProviderInlineCreateModal: () => null,
}));

const PROVIDER_OPTIONS: ProviderSelectOption[] = [
  { label: "Unified OAuth", value: "provider-unified", type: "OAuth", category: "OAuth" },
];

const HISTORICAL_CAPTCHA_ITEM: ProviderItem = {
  provider: "captcha-legacy",
  canSignUp: false,
  canSignIn: true,
  canUnlink: false,
  alertType: "warning",
  prompt: "Keep the legacy CAPTCHA row",
  prompted: true,
  rule: "default",
};

function renderTab(
  providerItems: ProviderItem[],
  persistedProviderItems: ProviderItem[] = providerItems,
) {
  const onFinish = vi.fn<(values: ApplicationConfigFormValues) => void>();
  const handle: { form: FormInstance<ApplicationConfigFormValues> | null } = { form: null };

  function Harness() {
    const [form] = Form.useForm<ApplicationConfigFormValues>();
    handle.form = form;

    return (
      <MemoryRouter>
        <Form
          form={form}
          initialValues={{
            displayName: "Existing App",
            status: "active",
            tokenEndpointAuthMethod: "none",
            providerItems,
          }}
          onFinish={onFinish}
        >
          <ProvidersTab
            form={form}
            providerOptions={PROVIDER_OPTIONS}
            persistedProviderItems={persistedProviderItems}
          />
        </Form>
      </MemoryRouter>
    );
  }

  render(<Harness />, { wrapper: createTestWrapper() });

  return { form: handle.form as FormInstance<ApplicationConfigFormValues>, onFinish };
}

beforeEach(() => {
  vi.clearAllMocks();
});

describe("ProvidersTab legacy provider validation", () => {
  it("submits a historical CAPTCHA provider item unchanged when it is no longer a candidate", async () => {
    const { form, onFinish } = renderTab([HISTORICAL_CAPTCHA_ITEM]);

    act(() => form.submit());

    await waitFor(() => expect(onFinish).toHaveBeenCalledTimes(1));
    expect(onFinish.mock.calls[0][0].providerItems).toEqual([HISTORICAL_CAPTCHA_ITEM]);
    expect(screen.queryByText("application.providerEditor.unknown")).not.toBeInTheDocument();
  });

  it("still rejects an unknown provider that was not present in the persisted configuration", async () => {
    const { form, onFinish } = renderTab([HISTORICAL_CAPTCHA_ITEM]);

    act(() => {
      form.setFieldValue("providerItems", [
        HISTORICAL_CAPTCHA_ITEM,
        {
          provider: "provider-unknown",
          canSignUp: false,
          canSignIn: true,
          canUnlink: false,
        },
      ]);
      form.submit();
    });

    await screen.findByText("resource:application.providerEditor.unknown");
    expect(onFinish).not.toHaveBeenCalled();
  });
});
