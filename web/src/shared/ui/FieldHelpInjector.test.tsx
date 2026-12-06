import { describe, it, expect, beforeEach } from "vitest";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { MemoryRouter } from "react-router-dom";
import { FieldHelpInjector, reconcileInjectionTargets } from "./FieldHelpInjector";
import { HelpTip } from "./FieldHelp";

/**
 * 全局注入器的行为契约：
 * 1. 表单 label 自动追加问号图标，说明文本按「路由 scope + 字段名」解析；
 * 2. 未登记字段使用本地化兜底文案，仍保证有图标；
 * 3. 显式 `data-gl-help-key` 标记的功能点（Tabs 标签等）同样获得图标；
 * 4. 异步渲染出的新字段会被 MutationObserver 补注入。
 */
function mountForm(extra?: React.ReactNode) {
  return (
    <form>
      <label className="gl-form-row__label" htmlFor="username">
        Username
      </label>
      <input id="username" name="username" />
      <label className="gl-form-row__label" htmlFor="nickname">
        Nickname
      </label>
      <input id="nickname" name="nickname" />
      {extra}
    </form>
  );
}

function renderInjector(path: string, children: React.ReactNode) {
  return render(
    <MemoryRouter initialEntries={[path]}>
      <main>{children}</main>
      <FieldHelpInjector />
    </MemoryRouter>,
  );
}

describe("FieldHelpInjector", () => {
  beforeEach(() => {
    document.body.innerHTML = "";
  });

  it("为已登记字段追加图标并解析 help 文案", async () => {
    renderInjector("/users", mountForm());

    const label = screen.getByText("Username").closest("label")!;
    await waitFor(() => expect(label.querySelector(".gl-help-tip")).not.toBeNull());
    expect(label).toHaveAttribute("data-gl-help-done", "1");

    const user = userEvent.setup();
    await user.hover(label.querySelector(".gl-help-tip") as HTMLElement);
    expect(await screen.findByText(/Sign-in username within the organization/)).toBeInTheDocument();
  });

  it("未登记字段使用本地化兜底文案", async () => {
    renderInjector("/users", mountForm());

    const label = screen.getByText("Nickname").closest("label")!;
    await waitFor(() => expect(label.querySelector(".gl-help-tip")).not.toBeNull());

    const user = userEvent.setup();
    await user.hover(label.querySelector(".gl-help-tip") as HTMLElement);
    expect(await screen.findByText(/"Nickname"/)).toBeInTheDocument();
  });

  it("为显式标记的功能点注入图标", async () => {
    renderInjector(
      "/rebac",
      <span data-gl-help-key="tabs.rebac.tuples" data-testid="tab-label">
        Relation Tuples
      </span>,
    );

    const target = screen.getByTestId("tab-label");
    await waitFor(() => expect(target.querySelector(".gl-help-tip")).not.toBeNull());
  });

  it("按字段名命中概念层说明", async () => {
    renderInjector(
      "/users",
      <form>
        <label className="gl-form-row__label" htmlFor="description">
          Description
        </label>
        <input id="description" name="description" />
      </form>,
    );

    const label = screen.getByText("Description").closest("label")!;
    await waitFor(() => expect(label.querySelector(".gl-help-slot")).not.toBeNull());
    expect(label.querySelector(".gl-help-slot")).toHaveAttribute(
      "data-gl-help-resolved-key",
      "concept.description",
    );
    expect(label.querySelector(".gl-help-slot")).not.toHaveAttribute("data-gl-help-fallback");
  });

  it("无 for/id 的自定义控件按标签文本命中概念层", async () => {
    renderInjector(
      "/account",
      <form>
        {/* 刻意模拟没有 for/id 的自定义控件 label，验证按文本推导概念键的路径 */}
        {/* eslint-disable-next-line jsx-a11y/label-has-associated-control */}
        <label className="gl-form-row__label">Username</label>
      </form>,
    );

    const label = screen.getByText("Username").closest("label")!;
    await waitFor(() => expect(label.querySelector(".gl-help-slot")).not.toBeNull());
    expect(label.querySelector(".gl-help-slot")).toHaveAttribute(
      "data-gl-help-resolved-key",
      "concept.username",
    );
    expect(label.querySelector(".gl-help-slot")).not.toHaveAttribute("data-gl-help-fallback");
  });

  it("无 for/id 的本地化标签可用 data-gl-help-field 精确命中概念键", async () => {
    renderInjector(
      "/users",
      <form>
        {/* eslint-disable-next-line jsx-a11y/label-has-associated-control */}
        <label className="gl-form-row__label" data-help-field="idCardFront">
          身份证正面
        </label>
      </form>,
    );

    const label = screen.getByText("身份证正面").closest("label")!;
    await waitFor(() => expect(label.querySelector(".gl-help-slot")).not.toBeNull());
    expect(label.querySelector(".gl-help-slot")).toHaveAttribute(
      "data-gl-help-resolved-key",
      "concept.idCardFront",
    );
    expect(label.querySelector(".gl-help-slot")).not.toHaveAttribute("data-gl-help-fallback");
  });

  it("无 for/id 时优先使用当前路由 scope，并规范化括号标签", async () => {
    renderInjector(
      "/organizations/current",
      <form>
        {/* eslint-disable-next-line jsx-a11y/label-has-associated-control */}
        <label className="gl-form-row__label">Admin Navigation</label>
        {/* eslint-disable-next-line jsx-a11y/label-has-associated-control */}
        <label className="gl-form-row__label">ID Card (Front)</label>
      </form>,
    );

    await waitFor(() => {
      const scoped = document.querySelector(
        "[data-gl-help-resolved-key='organizations.adminNavigation']",
      );
      expect(scoped).not.toBeNull();
      expect(scoped).not.toHaveAttribute("data-gl-help-fallback");
      const card = document.querySelector("[data-gl-help-resolved-key='concept.iDCardFront']");
      expect(card).not.toBeNull();
      expect(card).not.toHaveAttribute("data-gl-help-fallback");
    });
  });

  it("已有显式 HelpTip 的标签不重复注入", async () => {
    renderInjector(
      "/organizations",
      <form>
        <label className="ant-form-item-label" htmlFor="theme-name">
          <span>Theme Name</span>
          <HelpTip text="Theme preset help" />
        </label>
        <input id="theme-name" name="themeName" />
      </form>,
    );

    await waitFor(() => {
      const label = document.querySelector("label")!;
      expect(label.querySelectorAll(".gl-help-tip")).toHaveLength(1);
      expect(label.querySelector(".gl-help-slot")).toBeNull();
      expect(label).not.toHaveAttribute("data-gl-help-done");
    });
  });

  it("新增子树同时含旧帮助槽和新字段时仍补注入", async () => {
    const { container } = renderInjector("/organizations", mountForm());
    await waitFor(() => expect(container.querySelector(".gl-help-slot")).not.toBeNull());

    const batch = document.createElement("div");
    const existingSlot = document.createElement("span");
    existingSlot.className = "gl-help-slot";
    const late = document.createElement("label");
    late.className = "gl-form-row__label";
    late.htmlFor = "website";
    late.textContent = "Website URL";
    batch.append(existingSlot, late);
    container.querySelector("form")!.append(batch);

    await waitFor(() => expect(late.querySelector(".gl-help-tip")).not.toBeNull());
  });

  it("清理已随 Modal/Drawer 断连的 portal target", () => {
    const connectedSlot = document.createElement("span");
    document.body.appendChild(connectedSlot);
    const detachedSlot = document.createElement("span");
    const previous = [
      { id: "live", slot: connectedSlot },
      { id: "stale", slot: detachedSlot },
    ];
    const added = [{ id: "new", slot: document.createElement("span") }];

    const reconciled = reconcileInjectionTargets(previous, added);
    expect(reconciled.map((target) => target.id)).toEqual(["live", "new"]);
    expect(reconcileInjectionTargets(previous, [])).toEqual([previous[0]]);
    expect(reconcileInjectionTargets([previous[0]], [])).toBeInstanceOf(Array);
    expect(reconcileInjectionTargets([previous[0]], [])[0]).toBe(previous[0]);
    connectedSlot.remove();
  });

  it("反复挂载和移除弹窗字段后仍只为现存 label 保留帮助槽", async () => {
    renderInjector("/users", mountForm());
    await waitFor(() => expect(document.querySelectorAll(".gl-help-slot")).toHaveLength(2));

    for (let cycle = 0; cycle < 3; cycle += 1) {
      const modal = document.createElement("div");
      const label = document.createElement("label");
      label.className = "gl-form-row__label";
      label.htmlFor = `modal-field-${cycle}`;
      label.textContent = `Modal Field ${cycle}`;
      modal.appendChild(label);
      document.body.appendChild(modal);

      await waitFor(() => expect(label.querySelector(".gl-help-tip")).not.toBeNull());
      modal.remove();
      await waitFor(() => expect(label.isConnected).toBe(false));
    }

    expect(document.querySelectorAll("body > div .gl-help-slot").length).toBeGreaterThanOrEqual(2);
    expect(
      document.querySelectorAll(".gl-help-slot[data-gl-help-resolved-key*='modalField']"),
    ).toHaveLength(0);
  });

  it("为异步插入的字段补注入图标", async () => {
    const { container } = renderInjector("/users", mountForm());

    const late = document.createElement("label");
    late.className = "gl-form-row__label";
    late.htmlFor = "email";
    late.textContent = "Email";
    const input = document.createElement("input");
    input.id = "email";
    input.name = "email";
    container.querySelector("form")!.append(late, input);

    await waitFor(() => expect(late.querySelector(".gl-help-tip")).not.toBeNull());
  });
});
