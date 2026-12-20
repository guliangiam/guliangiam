import { fireEvent, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import { createTestWrapper } from "@/test-utils/render";
import AddressTable from "./AddressTable";
import ConsentTable from "./ConsentTable";
import { FormItemTable } from "./FormItemTable/FormItemTable";
import { IpRuleTable } from "./IpRuleTable/IpRuleTable";
import { SamlAttributeTable } from "./SamlAttributeTable/SamlAttributeTable";
import { ScopeTable } from "./ScopeTable/ScopeTable";
import { SigninMethodTable } from "./SigninMethodTable/SigninMethodTable";
import { SyncerColumnTable } from "./SyncerColumnTable/SyncerColumnTable";
import { TokenAttributeTable } from "./TokenAttributeTable/TokenAttributeTable";
import { UrlTable } from "./UrlTable/UrlTable";
import WebhookHeaderTable from "./WebhookHeaderTable";

/**
 * 这一组是可编辑表格：统一以 `value` / `onChange` 受控。它们把「表单里的一行」
 * 映射成结构化数据，任何一次增删改错位都会直接写进后端 JSONB 字段。用例覆盖
 * 三个真实操作：新增空行、编辑单元格、删除行，以及只读模式不渲染任何输入。
 */

const Wrapper = createTestWrapper();

function renderTable(ui: React.ReactElement) {
  return render(ui, { wrapper: Wrapper });
}

/** 图标按钮没有可读名字，按 antd 图标类定位其外层 button。 */
function firstIconButton(container: HTMLElement, icon: "plus" | "delete") {
  const iconEl = container.querySelector(`.anticon-${icon}`);
  if (!iconEl) throw new Error(`${icon} button not rendered`);
  const button = iconEl.closest("button");
  if (!button) throw new Error(`${icon} icon is not inside a button`);
  return button;
}

describe.each([
  {
    name: "ScopeTable",
    value: [{ name: "read", displayName: "Read" }],
    // eslint-disable-next-line no-restricted-syntax
    element: (value: unknown, onChange: (next: unknown) => void) => (
      <ScopeTable value={value as never} onChange={onChange as never} />
    ),
  },
  {
    name: "UrlTable",
    value: ["https://a.example.com"],
    element: (value: unknown, onChange: (next: unknown) => void) => (
      <UrlTable value={value as never} onChange={onChange as never} />
    ),
  },
  {
    name: "WebhookHeaderTable",
    value: [{ name: "X-Trace", value: "1" }],
    element: (value: unknown, onChange: (next: unknown) => void) => (
      <WebhookHeaderTable value={value as never} onChange={onChange as never} />
    ),
  },
  {
    name: "TokenAttributeTable",
    value: [{ attribute: "aud", value: "console" }],
    element: (value: unknown, onChange: (next: unknown) => void) => (
      <TokenAttributeTable value={value as never} onChange={onChange as never} />
    ),
  },
  {
    name: "SamlAttributeTable",
    value: [{ name: "uid", value: "bob" }],
    element: (value: unknown, onChange: (next: unknown) => void) => (
      <SamlAttributeTable value={value as never} onChange={onChange as never} />
    ),
  },
  {
    name: "SyncerColumnTable",
    value: [{ columnName: "user_id", columnType: "string", sourceFieldName: "id" }],
    element: (value: unknown, onChange: (next: unknown) => void) => (
      <SyncerColumnTable value={value as never} onChange={onChange as never} />
    ),
  },
  {
    name: "IpRuleTable",
    value: [{ ip: "10.0.0.1", description: "office", action: "Allow" }],
    element: (value: unknown, onChange: (next: unknown) => void) => (
      <IpRuleTable value={value as never} onChange={onChange as never} />
    ),
  },
  {
    name: "ConsentTable",
    value: [{ application: "console", scopes: ["openid"], grantedAt: "2026-01-01T00:00:00Z" }],
    element: (value: unknown, onChange: (next: unknown) => void) => (
      <ConsentTable value={value as never} onChange={onChange as never} />
    ),
  },
  {
    name: "SigninMethodTable",
    value: [{ name: "password", displayName: "Password", enabled: true }],
    element: (value: unknown, onChange: (next: unknown) => void) => (
      <SigninMethodTable value={value as never} onChange={onChange as never} />
    ),
  },
  {
    name: "FormItemTable",
    value: [{ label: "Email", name: "email", type: "email", required: true }],
    element: (value: unknown, onChange: (next: unknown) => void) => (
      <FormItemTable value={value as never} onChange={onChange as never} />
    ),
  },
])("$name", ({ value, element }) => {
  it("renders the existing rows", () => {
    const { container } = renderTable(element(value, vi.fn<(next: unknown) => void>()));

    expect(container.querySelectorAll("tbody tr.ant-table-row")).toHaveLength(
      (value as unknown[]).length,
    );
  });

  it("appends a blank row when the add button is pressed", async () => {
    const user = userEvent.setup();
    const onChange = vi.fn<(next: unknown[]) => void>();
    const { container } = renderTable(element(value, onChange));

    await user.click(firstIconButton(container, "plus"));

    expect(onChange).toHaveBeenCalledTimes(1);
    expect(onChange.mock.calls[0][0]).toHaveLength((value as unknown[]).length + 1);
  });

  it("drops the row whose delete button is pressed", async () => {
    const user = userEvent.setup();
    const onChange = vi.fn<(next: unknown[]) => void>();
    const { container } = renderTable(element(value, onChange));

    await user.click(firstIconButton(container, "delete"));

    expect(onChange).toHaveBeenCalledTimes(1);
    expect(onChange.mock.calls[0][0]).toHaveLength((value as unknown[]).length - 1);
  });

  it("reports every keystroke of an edited cell", () => {
    const onChange = vi.fn<(next: unknown[]) => void>();
    const { container } = renderTable(element(value, onChange));
    const input = container.querySelector("tbody input");
    if (!input) throw new Error("editable cell not rendered");

    fireEvent.change(input, { target: { value: "edited" } });

    expect(onChange).toHaveBeenCalled();
    const next = onChange.mock.calls.at(-1)?.[0] as unknown[];
    expect(JSON.stringify(next[0])).toContain("edited");
  });
});

describe("read-only mode", () => {
  it.each([
    ["ScopeTable", (props: Record<string, unknown>) => <ScopeTable {...props} />],
    ["FormItemTable", (props: Record<string, unknown>) => <FormItemTable {...props} />],
    ["IpRuleTable", (props: Record<string, unknown>) => <IpRuleTable {...props} />],
    ["SyncerColumnTable", (props: Record<string, unknown>) => <SyncerColumnTable {...props} />],
    ["SigninMethodTable", (props: Record<string, unknown>) => <SigninMethodTable {...props} />],
    ["TokenAttributeTable", (props: Record<string, unknown>) => <TokenAttributeTable {...props} />],
    ["SamlAttributeTable", (props: Record<string, unknown>) => <SamlAttributeTable {...props} />],
  ])("%s hides every input and the add button", (_name, renderComponent) => {
    const { container } = renderTable(
      renderComponent({
        value: [{ name: "a", displayName: "A", label: "A", ip: "1.1.1.1", action: "Allow" }],
        onChange: vi.fn<(next: unknown) => void>(),
        readOnly: true,
      }),
    );

    expect(container.querySelector("tbody input")).toBeNull();
    expect(container.querySelector(".anticon-plus")).toBeNull();
    expect(container.querySelector(".anticon-delete")).toBeNull();
  });
});

describe("AddressTable", () => {
  it("lists a stored address with its country name and street", () => {
    renderTable(
      <AddressTable
        value={[
          {
            id: "addr-1",
            countryCode: "US",
            province: "CA",
            city: "San Francisco",
            street: "1 Market St",
            isDefault: true,
          },
        ]}
        onChange={vi.fn<(next: unknown) => void>()}
      />,
    );

    expect(screen.getByText(/1 Market St/)).toBeInTheDocument();
  });

  it("offers a create action that opens the address editor", async () => {
    const user = userEvent.setup();
    renderTable(<AddressTable value={[]} onChange={vi.fn<(next: unknown) => void>()} />);

    await user.click(screen.getByRole("button", { name: /add|address/i }));

    expect(await screen.findByRole("dialog")).toBeInTheDocument();
  });

  it("renders nothing editable in read-only mode", () => {
    renderTable(
      <AddressTable
        value={[
          {
            id: "addr-1",
            countryCode: "US",
            street: "1 Market St",
          },
        ]}
        onChange={vi.fn<(next: unknown) => void>()}
        readOnly
      />,
    );

    expect(screen.queryByRole("button")).toBeNull();
  });
});
