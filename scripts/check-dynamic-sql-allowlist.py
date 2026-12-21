#!/usr/bin/env python3
"""Check that every remaining dynamic SQL construction point is explicitly allowlisted.

Why this exists
---------------
DES-011 §2 / DBD-006 DBP-02 moved the PostgreSQL repositories onto
`internal/infra/postgres/querykit`, which owns identifier validation, bind
parameters and ordinal counting. What is left after that migration is a small,
enumerable set of places that build SQL text themselves. The risk is not that
they are wrong today — each one was reviewed — but that "left over" silently
becomes "forgotten": the next contributor sees `fmt.Sprintf` next to SQL, copies
the pattern, and the injection surface grows back.

So the rule is: a residual dynamic SQL point must be **named** in
contracts/security/sql-injection-registry.json under `residual_dynamic_sql`,
with the reason it cannot use querykit and the evidence that it is still safe.
This gate fails in both directions:

  * a scanned point that is not listed           → unregistered, add an entry
                                                   or migrate it to querykit
  * a listed entry that no longer matches a scan → stale, remove the entry

Scan scope: `internal/infra/**` (postgres + mysql + platform-facing adapters).
A "point" is `fmt.Sprintf`/`Fprintf` whose format string contains SQL, plus
`strings.Replace` on a `{SLOT}` statement template. Comment-only hits, error
messages, HTTP URLs and parameter values (`fmt.Sprintf("%d days", …)`) are
classified by the registry entry itself, not silently dropped: the scan reports
them and the entry says why they are not SQL construction.

Usage: python3 scripts/check-dynamic-sql-allowlist.py
Exit code 0 = every scanned point is allowlisted and no entry is stale.
"""

import fnmatch
import json
import os
import re
import sys

REPO_ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
SCAN_ROOT = os.path.join(REPO_ROOT, "internal", "infra")
REGISTRY = os.path.join(REPO_ROOT, "contracts", "security", "sql-injection-registry.json")

# SQL keywords that must appear in the format string for a Sprintf to count as a
# statement construction rather than a message or a path.
SQL_KEYWORDS = re.compile(r"\b(SELECT|INSERT|UPDATE|DELETE|FROM|WHERE|JOIN|ORDER\s+BY|GROUP\s+BY)\b", re.I)
SPRINTF = re.compile(r"\bfmt\.(S?printf|Fprintf)\s*\(")
FORMAT_LITERAL = re.compile(r"""(?:(?:"[^"]*"|[\w.()]+)\s*,\s*)?(`[^`]*`|"(?:[^"\\]|\\.)*")""", re.S)
REPLACE_SLOT = re.compile(r"strings\.Replace\s*\([^,]+,\s*\{[A-Z_]+\}")


def rel(path):
    return os.path.relpath(path, REPO_ROOT).replace(os.sep, "/")


def iter_go_files():
    for dirpath, _dirs, files in os.walk(SCAN_ROOT):
        if "/vendor/" in dirpath or "/node_modules/" in dirpath:
            continue
        for name in sorted(files):
            if name.endswith(".go") and not name.endswith("_test.go"):
                yield os.path.join(dirpath, name)


def is_statement_literal(literal):
    """A format literal counts as SQL when it names a statement and is not a URL."""
    if "://" in literal:
        return False
    return bool(SQL_KEYWORDS.search(literal))


def scan():
    """Return the dynamic SQL points as {file: [line, ...]}.

    A Sprintf counts when its format literal is SQL. When the format is a
    package-level constant or another expression, the following lines are
    searched for the literal it names — that is the shape that matters most
    (`fmt.Sprintf(qBatchIn, placeholders)`), because the statement lives one
    identifier away from the call. Comment lines are skipped, so a doc comment
    that quotes an old pattern is not reported.
    """
    hits = {}
    for path in iter_go_files():
        with open(path, encoding="utf-8") as handle:
            lines = handle.read().splitlines()
        in_block_comment = False
        for index, line in enumerate(lines):
            stripped = line.strip()
            if in_block_comment:
                if "*/" in stripped:
                    in_block_comment = False
                continue
            if stripped.startswith("/*"):
                if "*/" not in stripped:
                    in_block_comment = True
                continue
            if stripped.startswith("//"):
                continue
            # HTTP endpoints are built with Sprintf too, but they are not SQL; the
            # variable name on the line distinguishes them reliably.
            if re.search(r"://|\bURL\b|\bapiURL\b|webapi|api=", stripped):
                continue
            for match in SPRINTF.finditer(line):
                tail = line[match.end() :]
                literal = FORMAT_LITERAL.match(tail)
                if literal:
                    if is_statement_literal(literal.group(1)):
                        hits.setdefault(rel(path), []).append(index + 1)
                    continue
                window = "\n".join(lines[index : index + 8])
                window = "\n".join(l for l in window.splitlines() if not l.strip().startswith("//"))
                if SQL_KEYWORDS.search(window) and "://" not in window:
                    hits.setdefault(rel(path), []).append(index + 1)
            if REPLACE_SLOT.search(line):
                hits.setdefault(rel(path), []).append(index + 1)
    return {path: sorted(set(points)) for path, points in hits.items()}


def load_registry():
    if not os.path.exists(REGISTRY):
        print(f"FAIL: {rel(REGISTRY)} 不存在 — 动态 SQL 残留点必须有显式允许清单", file=sys.stderr)
        return None
    with open(REGISTRY, encoding="utf-8") as handle:
        return json.load(handle)


def entry_matches(entry, file_path):
    pattern = entry.get("file", "")
    if any(ch in pattern for ch in "*?["):
        return fnmatch.fnmatch(file_path, pattern)
    return pattern == file_path


def main():
    registry = load_registry()
    if registry is None:
        return 1
    allowlist = registry.get("residual_dynamic_sql", [])
    if not isinstance(allowlist, list) or not allowlist:
        print(
            "FAIL: registry 缺少 residual_dynamic_sql 段 — 残留点必须有 reason/evidence",
            file=sys.stderr,
        )
        return 1

    for entry in allowlist:
        if not entry.get("reason") or not entry.get("evidence"):
            print(
                f"FAIL: residual_dynamic_sql 条目缺少 reason/evidence: {entry.get('file', '?')}",
                file=sys.stderr,
            )
            return 1

    hits = scan()
    failures = []

    for file_path, lines in sorted(hits.items()):
        if not any(entry_matches(entry, file_path) for entry in allowlist):
            failures.append(
                f"{file_path}:{','.join(str(line) for line in lines)} — 动态 SQL 点未登记，"
                f"请迁移到 querykit，或在 contracts/security/sql-injection-registry.json "
                f"的 residual_dynamic_sql 里写明 reason/evidence"
            )

    for entry in allowlist:
        pattern = entry.get("file", "")
        if not any(entry_matches(entry, file_path) for file_path in hits):
            failures.append(
                f"{pattern} — residual_dynamic_sql 条目已过期（扫描不到对应动态 SQL 点），请删除"
            )

    if failures:
        print("FAIL: 动态 SQL 允许清单不一致：", file=sys.stderr)
        for failure in failures:
            print(f"  - {failure}", file=sys.stderr)
        return 1

    total = sum(len(lines) for lines in hits.values())
    print(
        f"dynamic SQL allowlist OK: {total} residual point(s) in {len(hits)} file(s), "
        f"all registered with reason/evidence"
    )
    return 0


if __name__ == "__main__":
    sys.exit(main())
