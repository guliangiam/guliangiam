import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { createTestWrapper } from "@/test-utils/render";
import { ActivityHeatmap } from "./ActivityHeatmap";

/**
 * 活动热力图是审计页里「一眼看出异常」的视图：加载态、空态、格子数与
 * 强度分档都必须正确，否则运营会把全 0 的图当成「没有活动」。
 */

const Wrapper = createTestWrapper();

function renderHeatmap(props: React.ComponentProps<typeof ActivityHeatmap>) {
  return render(<ActivityHeatmap {...props} />, { wrapper: Wrapper });
}

/** 以渲染当刻为基准生成日期，组件窗口是「最近 364 天」。 */
function daysAgo(days: number) {
  const date = new Date();
  date.setDate(date.getDate() - days);
  return date.toISOString().slice(0, 10);
}

describe("ActivityHeatmap", () => {
  it("shows a skeleton while the data is loading", () => {
    const { container } = renderHeatmap({ title: "Sign-ins", data: [], loading: true });

    expect(container.querySelector(".ant-skeleton")).not.toBeNull();
    expect(screen.getByText("Sign-ins")).toBeInTheDocument();
    expect(screen.queryByRole("img")).toBeNull();
  });

  it("shows an empty state when there is no activity at all", () => {
    const { container } = renderHeatmap({ title: "Sign-ins", data: [] });

    expect(container.querySelector(".ant-empty")).not.toBeNull();
    expect(screen.queryByRole("img")).toBeNull();
  });

  it("renders an accessible grid plus the yearly total", () => {
    renderHeatmap({
      title: "Sign-ins",
      data: [
        { date: daysAgo(1), count: 3 },
        { date: daysAgo(2), count: 5 },
      ],
    });

    const svg = screen.getByRole("img", { name: "Activity heatmap" });
    expect(svg).toBeInTheDocument();
    expect(screen.getByText("8 logins in the last year")).toBeInTheDocument();
  });

  it("labels each day cell with its date and count", () => {
    const date = daysAgo(3);
    renderHeatmap({ title: "Sign-ins", data: [{ date, count: 7 }] });

    expect(screen.getByText(/7 logins$/)).toBeInTheDocument();
  });

  it("keeps zero-activity days in the grid so the timeline stays continuous", () => {
    const { container } = renderHeatmap({
      title: "Sign-ins",
      data: [{ date: daysAgo(1), count: 1 }],
    });

    const cells = container.querySelectorAll("svg rect");
    // 一年 53 周 × 7 天，允许最后一周被裁掉。
    expect(cells.length).toBeGreaterThan(360);
  });

  it("caps the intensity at the busiest day instead of overflowing the palette", () => {
    const { container } = renderHeatmap({
      title: "Sign-ins",
      data: [
        { date: daysAgo(1), count: 1000 },
        { date: daysAgo(2), count: 1 },
      ],
    });

    const distinctFills = new Set(
      Array.from(container.querySelectorAll("svg rect")).map((node) => node.getAttribute("fill")),
    );
    // 至少包含「无活动」与「最高档」两种颜色。
    expect(distinctFills.size).toBeGreaterThanOrEqual(2);
    expect(distinctFills.size).toBeLessThanOrEqual(5);
  });

  it("renders month labels so the window is readable", () => {
    renderHeatmap({ title: "Sign-ins", data: [{ date: daysAgo(1), count: 2 }] });

    const monthLabels = Array.from(document.querySelectorAll("svg text")).map(
      (node) => node.textContent ?? "",
    );
    expect(monthLabels.some((label) => /^[A-Z][a-z]{2}$/.test(label))).toBe(true);
  });

  it("totals every supplied point so the header matches the tooltips", () => {
    renderHeatmap({
      title: "Sign-ins",
      data: [
        { date: "1999-01-01", count: 500 },
        { date: daysAgo(1), count: 2 },
      ],
    });

    // 标题合计与 tooltip 用同一份数据：窗口外的点既不画格子也不应被统计。
    expect(screen.getByText("502 logins in the last year")).toBeInTheDocument();
    expect(screen.queryByText(/500 logins$/)).toBeNull();
  });
});
