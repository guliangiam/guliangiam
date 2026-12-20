#!/usr/bin/env python3
"""按包汇总 Go 覆盖率并执行总量门禁。

为什么需要它
------------
`go tool cover -func | tail -1` 只给一行总量：门禁失败时看不出是哪个包拖低，
提 PR 的人只能本地重跑 `-coverprofile` 再手工排序。本脚本解析同一次测试生成的
profile，输出「覆盖率升序 + 缺失语句数」的包级表，并在总量低于阈值时 exit 1，
让 CI 日志和 GitHub Step Summary 同时回答两个问题：总量够不够、缺口在哪。

行为约定
--------
- 只读 profile，不重跑测试；语句数与 `go test -cover` 口径一致（按语句块去重）。
- 默认门禁 60%，只比较总量；`--report-only` 用于观察期输出（永远 exit 0）。
- 设置了 GITHUB_STEP_SUMMARY 时追加 Markdown 表格，否则只打印纯文本表。

用法
----
python3 scripts/coverage-report.py --profile coverage.out --gate 60 --top 15
"""

from __future__ import annotations

import argparse
import collections
import os
import sys
from pathlib import Path

MODULE_PREFIX = "github.com/guliangiam/guliangiam"


def parse_profile(path: Path) -> dict[str, tuple[int, int]]:
    """返回 {package: (covered_statements, total_statements)}。"""
    packages: dict[str, list[int]] = collections.defaultdict(lambda: [0, 0])
    with path.open(encoding="utf-8") as handle:
        for line in handle:
            line = line.strip()
            if not line or line.startswith("mode:"):
                continue
            location, statements, count = line.rsplit(" ", 2)
            file_path = location.split(":")[0]
            package = str(Path(file_path).parent)
            if package.startswith(MODULE_PREFIX):
                package = package[len(MODULE_PREFIX):].lstrip("/") or "."
            total = int(statements)
            packages[package][1] += total
            if int(count) > 0:
                packages[package][0] += total
    return {name: (covered[0], covered[1]) for name, covered in packages.items()}


def percent(covered: int, total: int) -> float:
    return 0.0 if total == 0 else 100.0 * covered / total


def render(packages: dict[str, tuple[int, int]], top: int) -> list[str]:
    rows = sorted(
        ((percent(c, t), c, t, name) for name, (c, t) in packages.items()),
        key=lambda row: (row[0], -row[2], row[3]),
    )
    lines = [f"{'覆盖率':>7}  {'缺失':>6}  {'语句':>6}  包"]
    for pct, covered, total, name in rows[:top]:
        lines.append(f"{pct:6.1f}%  {total - covered:6d}  {total:6d}  {name}")
    return lines


def render_markdown(packages: dict[str, tuple[int, int]], gate: float, top: int) -> list[str]:
    rows = sorted(
        ((percent(c, t), c, t, name) for name, (c, t) in packages.items()),
        key=lambda row: (row[0], -row[2], row[3]),
    )
    covered = sum(c for c, _ in packages.values())
    total = sum(t for _, t in packages.values())
    lines = [
        "## Go 覆盖率（按包，升序）",
        "",
        f"总量：**{percent(covered, total):.1f}%**（门禁 {gate:.0f}%）",
        "",
        "| 覆盖率 | 缺失语句 | 总语句 | 包 |",
        "| ---: | ---: | ---: | --- |",
    ]
    for pct, cov, tot, name in rows[:top]:
        lines.append(f"| {pct:.1f}% | {tot - cov} | {tot} | `{name}` |")
    return lines


def main() -> int:
    parser = argparse.ArgumentParser(description="按包汇总 Go 覆盖率并执行总量门禁")
    parser.add_argument("--profile", default="coverage.out", help="go test -coverprofile 输出文件")
    parser.add_argument("--gate", type=float, default=60.0, help="总量门禁百分比（默认 60）")
    parser.add_argument("--top", type=int, default=20, help="按包表最多显示多少个包")
    parser.add_argument("--report-only", action="store_true", help="只报告不判定（观察期）")
    args = parser.parse_args()

    profile = Path(args.profile)
    if not profile.is_file():
        print(f"::error::coverage profile not found: {profile}", file=sys.stderr)
        return 2

    packages = parse_profile(profile)
    covered = sum(c for c, _ in packages.values())
    total = sum(t for _, t in packages.values())
    if total == 0:
        print("::error::coverage profile contains no statements", file=sys.stderr)
        return 2

    for line in render(packages, args.top):
        print(line)
    total_pct = percent(covered, total)
    print(f"total: {total_pct:.1f}% ({covered}/{total} statements), gate {args.gate:.0f}%")

    summary = os.environ.get("GITHUB_STEP_SUMMARY")
    if summary:
        with open(summary, "a", encoding="utf-8") as handle:
            handle.write("\n".join(render_markdown(packages, args.gate, args.top)) + "\n")

    if args.report_only:
        return 0
    if total_pct < args.gate:
        print(
            f"::error::Go coverage {total_pct:.1f}% is below gate {args.gate:.0f}%",
            file=sys.stderr,
        )
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
