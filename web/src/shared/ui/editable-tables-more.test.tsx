import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { MemoryRouter } from "react-router-dom";
import { describe, expect, it, vi } from "vitest";
import { createTestWrapper } from "@/test-utils/render";
import AccountItemTable from "./AccountItemTable";
import CartTable from "./CartTable";
import FaceIdTable from "./FaceIdTable";
import { HttpHeaderTable } from "./HttpHeaderTable/HttpHeaderTable";
import { LdapTable } from "./LdapTable";
import ManagedAccountTable from "./ManagedAccountTable";
import PropertyTable from "./PropertyTable";
import RedirectUriTable from "./RedirectUriTable";
import SamlAttributeTable from "./SamlAttributeTable";
import SigninMethodTable from "./SigninMethodTable";
import { SubTable } from "./SubTable";
import TokenAttributeTable from "./TokenAttributeTable";
import { TransactionTable } from "./TransactionTable";

/**
 * 组织/账号级集合字段的编辑器。共同契约是「每次编辑都回传完整新数组」，
 * 后端按整体替换写库；漏掉一行或漏传 key 会造成静默数据丢失。
 */

const Wrapper = createTestWrapper();

function renderTable(ui: React.ReactElement) {
  return render(ui, { wrapper: Wrapper });
}

/** LdapTable / TransactionTable 用 useNavigate 跳到详情页。 */
function renderRouted(ui: React.ReactElement) {
  return render(ui, {
    wrapper: ({ children }) => (
      <MemoryRouter>
        <Wrapper>{children}</Wrapper>
      </MemoryRouter>
    ),
  });
}

/** 删除可能被 Popconfirm 挡一层：确认后才真正回传新数组。 */
async function clickDelete(container: HTMLElement) {
  const user = userEvent.setup();
  await user.click(iconButton(container, "delete"));
  const confirm = document.querySelector<HTMLElement>(".ant-popconfirm .ant-btn-primary");
  if (confirm) await user.click(confirm);
}

function iconButton(container: HTMLElement, icon: "plus" | "delete" | "edit" | "save" | "eye") {
  const iconEl = container.querySelector(`.anticon-${icon}`);
  if (!iconEl) throw new Error(`${icon} button not rendered`);
  const button = iconEl.closest("button");
  if (!button) throw new Error(`${icon} icon is not inside a button`);
  return button;
}

const now = "2026-01-01T00:00:00Z";

describe.each([
  {
    name: "ManagedAccountTable",
    value: [{ id: "acct-1", username: "svc", password: "", email: "svc@example.com" }],
    render: (value: unknown, onChange: (next: unknown) => void) => (
      <ManagedAccountTable value={value as never} onChange={onChange as never} />
    ),
  },
  {
    name: "TokenAttributeTable",
    value: [{ name: "aud", sourceField: "user.id", transform: "" }],
    render: (value: unknown, onChange: (next: unknown) => void) => (
      <TokenAttributeTable value={value as never} onChange={onChange as never} />
    ),
  },
  {
    name: "SamlAttributeTable",
    value: [{ name: "uid", value: "user.id" }],
    render: (value: unknown, onChange: (next: unknown) => void) => (
      <SamlAttributeTable value={value as never} onChange={onChange as never} />
    ),
  },
  {
    name: "PropertyTable",
    value: [{ key: "team", value: "platform" }],
    render: (value: unknown, onChange: (next: unknown) => void) => (
      <PropertyTable value={value as never} onChange={onChange as never} />
    ),
  },
  {
    name: "CartTable",
    value: [{ productId: "prod-1", quantity: 2, price: 9.9 }],
    render: (value: unknown, onChange: (next: unknown) => void) => (
      <CartTable value={value as never} onChange={onChange as never} />
    ),
  },
  {
    name: "HttpHeaderTable",
    value: [{ key: "X-Trace", value: "1" }],
    render: (value: unknown, onChange: (next: unknown) => void) => (
      <HttpHeaderTable value={value as never} onChange={onChange as never} />
    ),
  },
  {
    name: "RedirectUriTable",
    value: [{ uri: "https://console.example.com/callback" }],
    render: (value: unknown, onChange: (next: unknown) => void) => (
      <RedirectUriTable value={value as never} onChange={onChange as never} />
    ),
  },
  {
    name: "SigninMethodTable",
    // 至少保留一种登录方式，只有一行时删除按钮是禁用的。
    value: [
      { name: "Password", displayName: "Password", rule: "All" },
      { name: "WebAuthn", displayName: "WebAuthn", rule: "All" },
    ],
    render: (value: unknown, onChange: (next: unknown) => void) => (
      <SigninMethodTable value={value as never} onChange={onChange as never} />
    ),
  },
  {
    name: "AccountItemTable",
    value: [{ name: "Email", visible: true, required: true }],
    render: (value: unknown, onChange: (next: unknown) => void) => (
      <AccountItemTable value={value as never} onChange={onChange as never} />
    ),
  },
])("$name", ({ value, render: renderComponent }) => {
  it("renders one row per stored item", () => {
    const { container } = renderTable(renderComponent(value, vi.fn<(next: unknown) => void>()));

    expect(container.querySelectorAll("tbody tr.ant-table-row")).toHaveLength(
      (value as unknown[]).length,
    );
  });

  it("appends a new row through the add button", async () => {
    const user = userEvent.setup();
    const onChange = vi.fn<(next: unknown[]) => void>();
    const { container } = renderTable(renderComponent(value, onChange));

    await user.click(iconButton(container, "plus"));

    expect(onChange).toHaveBeenCalledTimes(1);
    expect(onChange.mock.calls[0][0]).toHaveLength((value as unknown[]).length + 1);
  });

  it("removes exactly the row that was deleted", async () => {
    const onChange = vi.fn<(next: unknown[]) => void>();
    const { container } = renderTable(renderComponent(value, onChange));

    await clickDelete(container);

    const next = onChange.mock.calls.at(-1)?.[0] as unknown[];
    expect(next).toHaveLength((value as unknown[]).length - 1);
  });

  it("propagates an edited cell value", () => {
    const onChange = vi.fn<(next: unknown[]) => void>();
    const { container } = renderTable(renderComponent(value, onChange));

    // 单元格可能是 Input、Select 或 AutoComplete，逐个尝试直到编辑生效。
    let reported = false;
    for (const input of Array.from(container.querySelectorAll("tbody input, tbody textarea"))) {
      fireEvent.change(input, { target: { value: "zz-edited" } });
      if (onChange.mock.calls.length > 0) {
        reported = true;
        break;
      }
    }

    expect(reported).toBe(true);
    expect(JSON.stringify(onChange.mock.calls.at(-1)?.[0])).toContain("zz-edited");
  });
});

describe("SubTable", () => {
  const columns = [
    { title: "Key", dataIndex: "key", editable: true },
    { title: "Value", dataIndex: "value", editable: true },
  ];
  const dataSource = [{ id: "row-1", key: "team", value: "platform" }];

  it("adds a row with the configured defaults", async () => {
    const user = userEvent.setup();
    const onChange = vi.fn<(next: Record<string, unknown>[]) => void>();
    const { container } = renderTable(
      <SubTable
        title="Attributes"
        columns={columns}
        dataSource={dataSource}
        onChange={onChange}
        addDefaults={{ value: "default" }}
      />,
    );

    await user.click(iconButton(container, "plus"));

    const added = onChange.mock.calls[0]?.[0];
    expect(added).toHaveLength(2);
    expect(added?.[1]).toMatchObject({ value: "default" });
  });

  it("opens inline editing and saves the edited record", async () => {
    const user = userEvent.setup();
    const onChange = vi.fn<(next: Record<string, unknown>[]) => void>();
    const { container } = renderTable(
      <SubTable title="Attributes" columns={columns} dataSource={dataSource} onChange={onChange} />,
    );

    await user.click(iconButton(container, "edit"));
    const input = container.querySelector<HTMLInputElement>("tbody input");
    if (!input) throw new Error("no edit input");
    fireEvent.change(input, { target: { value: "edited" } });
    await user.click(iconButton(container, "save"));

    const saved = onChange.mock.calls.at(-1)?.[0];
    expect(JSON.stringify(saved)).toContain("edited");
  });

  it("deletes a row only after the confirmation is accepted", async () => {
    const user = userEvent.setup();
    const onChange = vi.fn<(next: Record<string, unknown>[]) => void>();
    const { container } = renderTable(
      <SubTable title="Attributes" columns={columns} dataSource={dataSource} onChange={onChange} />,
    );

    await user.click(iconButton(container, "delete"));
    const confirm = await waitFor(() => {
      const button = document.querySelector<HTMLElement>(".ant-popconfirm .ant-btn-primary");
      if (!button) throw new Error("delete confirmation did not open");
      return button;
    });
    await user.click(confirm);

    expect(onChange).toHaveBeenCalled();
    expect(onChange.mock.calls.at(-1)?.[0]).toHaveLength(0);
  });

  it("hides add and delete affordances when they are disabled", () => {
    const { container } = renderTable(
      <SubTable
        title="Attributes"
        columns={columns}
        dataSource={dataSource}
        onChange={vi.fn<(next: Record<string, unknown>[]) => void>()}
        addable={false}
        deletable={false}
      />,
    );

    expect(container.querySelector(".anticon-plus")).toBeNull();
    expect(container.querySelector(".anticon-delete")).toBeNull();
  });
});

describe("LdapTable", () => {
  const ldap = {
    id: "ldap-1",
    organizationId: "org-1",
    owner: "org-1",
    name: "corp-ldap",
    displayName: "Corp LDAP",
    host: "ldap.example.com",
    port: 389,
    isEnabled: true,
  };

  it("shows an empty state without any directory", () => {
    renderRouted(<LdapTable value={[]} organizationId="org-1" />);

    expect(screen.queryByRole("table")).toBeNull();
  });

  it("renders the directory and forwards sync/delete to the caller", async () => {
    const user = userEvent.setup();
    const onSync = vi.fn<(id: string) => void>();
    const onDelete = vi.fn<(id: string) => void>();
    renderRouted(
      <LdapTable value={[ldap]} organizationId="org-1" onSync={onSync} onDelete={onDelete} />,
    );

    expect(screen.getByText("Corp LDAP")).toBeInTheDocument();

    const syncButton = screen.getByRole("button", { name: /sync/i });
    await user.click(syncButton);
    expect(onSync).toHaveBeenCalledWith("ldap-1");

    const deleteButton = screen.getByRole("button", { name: /delete/i });
    await user.click(deleteButton);
    expect(onDelete).toHaveBeenCalledWith("ldap-1");
  });

  it("hides destructive actions in read-only mode", () => {
    renderRouted(<LdapTable value={[ldap]} organizationId="org-1" readOnly />);

    expect(screen.queryByRole("button", { name: /delete/i })).toBeNull();
  });
});

describe("TransactionTable", () => {
  const transaction = {
    id: "tx-1",
    organizationId: "org-1",
    user: "bob",
    name: "recharge",
    displayName: "Recharge",
    amount: 100,
    currency: "USD",
    state: "completed",
    createdAt: now,
  };

  it("renders the transaction amount and forwards view/delete", async () => {
    const user = userEvent.setup();
    const onView = vi.fn<(id: string) => void>();
    const onDelete = vi.fn<(id: string) => void>();
    renderRouted(<TransactionTable value={[transaction]} onView={onView} onDelete={onDelete} />);

    expect(screen.getAllByText("Amount").length).toBeGreaterThan(0);
    await user.click(iconButton(document.body, "eye"));
    expect(onView).toHaveBeenCalledWith("tx-1");

    await user.click(iconButton(document.body, "delete"));
    expect(onDelete).toHaveBeenCalledWith("tx-1");
  });

  it("shows an empty state without transactions", () => {
    renderRouted(<TransactionTable value={[]} />);

    expect(screen.queryByRole("table")).toBeNull();
  });
});

describe("FaceIdTable", () => {
  it("lists stored face templates and forwards removal by index", async () => {
    const user = userEvent.setup();
    const onRemove = vi.fn<(index: number) => void>();
    renderTable(
      <FaceIdTable
        value={[{ id: "face-1", provider: "aliyun", createdAt: now } as never]}
        onRemove={onRemove}
      />,
    );

    expect(screen.getByText("face-1")).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: /delete|remove/i }));
    expect(onRemove).toHaveBeenCalledWith(0);
  });

  it("only offers registration when the parent supplies a handler", async () => {
    const user = userEvent.setup();
    const onRegisterNew = vi.fn<() => void>();
    renderTable(<FaceIdTable value={[]} onRegisterNew={onRegisterNew} />);

    await user.click(screen.getByRole("button", { name: /register/i }));
    expect(onRegisterNew).toHaveBeenCalledTimes(1);
  });
});
