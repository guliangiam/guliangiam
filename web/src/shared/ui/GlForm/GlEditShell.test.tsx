import { act, fireEvent, render, screen } from "@testing-library/react";
import { Form, Input } from "antd";
import type { FormInstance } from "antd";
import { afterEach, describe, expect, it, vi } from "vitest";
import { GlEditShell } from "./GlEditShell";

const DRAFT_KEY = "gl:draft:settings:settings-1";

interface Values {
  name?: string;
  password?: string;
  clientSecret?: string;
  nested?: { apiKey?: string; displayName?: string };
}

function renderShell(onSave = vi.fn<() => Promise<void>>().mockResolvedValue(undefined)) {
  let form!: FormInstance<Values>;
  function Demo() {
    [form] = Form.useForm<Values>();
    return (
      <GlEditShell
        form={form}
        entityId="settings-1"
        route="settings"
        title="Settings"
        onSave={onSave}
        onCancel={() => undefined}
      >
        <Form.Item name="name">
          <Input aria-label="Name" />
        </Form.Item>
        <Form.Item name="password">
          <Input.Password aria-label="Password" />
        </Form.Item>
        <Form.Item name="clientSecret">
          <Input.Password aria-label="Client secret" />
        </Form.Item>
        <Form.Item name={["nested", "displayName"]}>
          <Input aria-label="Nested display name" />
        </Form.Item>
        <Form.Item name={["nested", "apiKey"]}>
          <Input.Password aria-label="Nested API key" />
        </Form.Item>
      </GlEditShell>
    );
  }
  return { ...render(<Demo />), onSave };
}

function draftValues() {
  const raw = localStorage.getItem(DRAFT_KEY);
  expect(raw).not.toBeNull();
  const envelope = JSON.parse(raw!);
  return envelope.values ?? envelope;
}

afterEach(() => {
  localStorage.removeItem(DRAFT_KEY);
  vi.useRealTimers();
  vi.restoreAllMocks();
});

describe("GlEditShell draft safety", () => {
  it("does not persist credential fields at any nesting level", () => {
    vi.useFakeTimers();
    renderShell();
    fireEvent.change(screen.getByLabelText("Name"), { target: { value: "production" } });
    fireEvent.change(screen.getByLabelText("Password"), { target: { value: "plain-password" } });
    fireEvent.change(screen.getByLabelText("Client secret"), { target: { value: "plain-secret" } });
    fireEvent.change(screen.getByLabelText("Nested API key"), {
      target: { value: "plain-api-key" },
    });
    act(() => vi.advanceTimersByTime(2000));

    expect(draftValues()).toEqual({
      name: "production",
      nested: { displayName: undefined },
    });
    expect(localStorage.getItem(DRAFT_KEY)).not.toMatch(/plain-(password|secret|api-key)/);
  });

  it("restores a legacy draft without restoring credentials and rewrites storage safely", () => {
    localStorage.setItem(
      DRAFT_KEY,
      JSON.stringify({
        name: "legacy",
        password: "legacy-password",
        clientSecret: "legacy-secret",
        nested: { displayName: "visible", apiKey: "legacy-api-key" },
      }),
    );
    renderShell();

    expect(screen.getByLabelText("Name")).toHaveValue("legacy");
    expect(screen.getByLabelText("Password")).toHaveValue("");
    expect(screen.getByLabelText("Client secret")).toHaveValue("");
    expect(screen.getByLabelText("Nested API key")).toHaveValue("");
    expect(draftValues()).toEqual({ name: "legacy", nested: { displayName: "visible" } });
    expect(localStorage.getItem(DRAFT_KEY)).not.toMatch(/legacy-(password|secret|api-key)/);
  });

  it("cancels a pending draft write after a successful save", async () => {
    vi.useFakeTimers();
    const { onSave } = renderShell();
    fireEvent.change(screen.getByLabelText("Name"), { target: { value: "saved" } });
    fireEvent.click(screen.getByRole("button", { name: "Save" }));
    await act(async () => undefined);
    expect(onSave).toHaveBeenCalledOnce();
    expect(localStorage.getItem(DRAFT_KEY)).toBeNull();

    act(() => vi.advanceTimersByTime(2000));
    expect(localStorage.getItem(DRAFT_KEY)).toBeNull();
  });
});
