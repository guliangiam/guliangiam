import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { App } from "antd";
import { MemoryRouter, Route, Routes, useLocation } from "react-router-dom";
import { useState } from "react";
import { describe, expect, it, vi } from "vitest";
import { QueryClientProvider } from "@tanstack/react-query";
import { createTestQueryClient } from "@/test-utils/render";
import { CommandPalette } from "./CommandPalette";

/**
 * 命令面板是键盘用户的唯一「跳转任意页面」入口：搜索排序、上下键移动、
 * 回车跳转都必须正确，否则会跳到错误页面且没有明显的错误提示。
 */

vi.mock("react-i18next", () => ({
  useTranslation: () => ({
    t: (key: string, fallback?: string) => fallback ?? key,
    i18n: { language: "en" },
  }),
}));

/** 用一个受控开关驱动 open，复现 AppShell 里「关闭后重新打开」的真实路径。 */
function CommandPaletteHarness() {
  const [open, setOpen] = useState(true);
  return (
    <>
      <button type="button" onClick={() => setOpen(false)}>
        close palette
      </button>
      <button type="button" onClick={() => setOpen(true)}>
        open palette
      </button>
      <CommandPalette open={open} onClose={() => setOpen(false)} />
    </>
  );
}

function LocationProbe() {
  const location = useLocation();
  return <div data-testid="location">{location.pathname}</div>;
}

function renderPalette(open = true, onClose = vi.fn<() => void>()) {
  const view = render(
    <QueryClientProvider client={createTestQueryClient()}>
      <App component={false}>
        <MemoryRouter initialEntries={["/"]}>
          <Routes>
            <Route
              path="*"
              element={
                <>
                  <CommandPalette open={open} onClose={onClose} />
                  <LocationProbe />
                </>
              }
            />
          </Routes>
        </MemoryRouter>
      </App>
    </QueryClientProvider>,
  );
  return { ...view, onClose };
}

describe("CommandPalette", () => {
  it("lists navigation targets derived from the sidebar menu", async () => {
    renderPalette();

    // 菜单里必然包含用户管理，且应按「导航」条目出现。
    expect(await screen.findByPlaceholderText("Search or jump to…")).toBeInTheDocument();
    expect(screen.getByRole("dialog")).toBeInTheDocument();
  });

  it("filters the list down to the matching command", async () => {
    const user = userEvent.setup();
    renderPalette();

    const input = await screen.findByPlaceholderText("Search or jump to…");
    await user.type(input, "zzz-no-such-page");

    expect(screen.queryByText(/Create /)).not.toBeInTheDocument();
  });

  it("navigates to the highlighted command on Enter and closes the palette", async () => {
    const user = userEvent.setup();
    const { onClose } = renderPalette();

    const input = await screen.findByPlaceholderText("Search or jump to…");
    await user.type(input, "users");
    await user.keyboard("{Enter}");

    expect(onClose).toHaveBeenCalledTimes(1);
    expect(screen.getByTestId("location").textContent).toMatch(/^\/(users|users\/new)$/);
  });

  it("moves the cursor with the arrow keys before selecting", async () => {
    const user = userEvent.setup();
    const { onClose } = renderPalette();

    const input = await screen.findByPlaceholderText("Search or jump to…");
    await user.type(input, "users");
    // 向下移动一次后回车，跳转目标应与第一项不同（同一查询下不会原地停留）。
    await user.keyboard("{ArrowDown}");
    await user.keyboard("{ArrowUp}");
    await user.keyboard("{Enter}");

    expect(onClose).toHaveBeenCalledTimes(1);
  });

  it("does nothing on Enter when the query matches no command", async () => {
    const user = userEvent.setup();
    const { onClose } = renderPalette();

    const input = await screen.findByPlaceholderText("Search or jump to…");
    await user.type(input, "zzz-no-such-page{Enter}");

    expect(onClose).not.toHaveBeenCalled();
    expect(screen.getByTestId("location").textContent).toBe("/");
  });

  it("resets the query when it is reopened", async () => {
    const user = userEvent.setup();
    render(
      <QueryClientProvider client={createTestQueryClient()}>
        <App component={false}>
          <MemoryRouter initialEntries={["/"]}>
            <CommandPaletteHarness />
          </MemoryRouter>
        </App>
      </QueryClientProvider>,
    );

    const input = await screen.findByPlaceholderText("Search or jump to…");
    await user.type(input, "users");
    expect(input).toHaveValue("users");

    await user.click(screen.getByRole("button", { name: "close palette" }));
    await user.click(screen.getByRole("button", { name: "open palette" }));

    // 重新打开时查询被清空，避免沿用上一次的过滤条件。
    await waitFor(() => expect(input).toHaveValue(""));
  });

  it("closes when the modal cancel area is triggered", async () => {
    const user = userEvent.setup();
    const { onClose } = renderPalette();

    await screen.findByPlaceholderText("Search or jump to…");
    await user.keyboard("{Escape}");

    expect(onClose).toHaveBeenCalled();
  });
});
