#!/usr/bin/env python3
"""Scan SQL seeds and Go infra code for resolvable ON CONFLICT targets.

This module is extracted from ``scripts/dev/validate_schema_replay.sh`` so the
attribution rules can be unit tested.  It is intentionally fail-closed:

* exit 0: one or more arbiter targets were parsed;
* exit 3: an ON CONFLICT clause cannot be attributed to exactly one table;
* exit 4: no arbiter target was parsed (the scanner may be blind).

Go query constants may be assembled as ``baseInsert + conflictSuffix``.  The
parser follows same-file constant references to recover the INSERT table while
still refusing to guess when a file contains multiple INSERT targets.
"""

from __future__ import annotations

import re
import sys
from dataclasses import dataclass, field
from pathlib import Path

INSERT_RE = re.compile(
    r'INSERT\s+INTO\s+"?guliangiam"?\s*\.\s*"?([a-z_][a-z0-9_]*)"?',
    re.I,
)
CONFLICT_RE = re.compile(r"ON\s+CONFLICT\s*\(([^)]*)\)", re.I)
CONST_KEYWORD_RE = re.compile(r"\bconst\b")
CONST_SPEC_RE = re.compile(
    r"(?:^|\n)\s*([A-Za-z_]\w*)\s*"
    r"(?:[A-Za-z_][\w\.\[\]\*]*\s*)?="
)
IDENT_RE = re.compile(r"\b[A-Za-z_]\w*\b")


@dataclass(frozen=True)
class RawFragment:
    start: int
    end: int
    text: str
    owner: str | None = None


@dataclass
class ConstSpec:
    name: str
    body_start: int
    body_end: int
    fragments: list[RawFragment] = field(default_factory=list)
    refs: set[str] = field(default_factory=set)


def sql_chunks_from_go(src: str) -> list[str]:
    """Return each backtick raw string of a .go file as its own SQL fragment.

    Chunks are kept separate, not concatenated: joining constants would let a
    later ``ON CONFLICT`` be attributed to an earlier ``INSERT``.  Comments and
    ordinary Go strings are skipped while looking for raw-string delimiters.
    """
    return [fragment.text for fragment in iter_raw_fragments(src)]


def iter_raw_fragments(src: str) -> list[RawFragment]:
    """Yield raw Go string fragments with their global source ranges."""
    fragments: list[RawFragment] = []
    i, n = 0, len(src)
    while i < n:
        c = src[i]
        if src.startswith("//", i):
            j = src.find("\n", i)
            i = n if j < 0 else j + 1
            continue
        if src.startswith("/*", i):
            j = src.find("*/", i + 2)
            i = n if j < 0 else j + 2
            continue
        if c in {'"', "'"}:
            quote = c
            i += 1
            while i < n:
                if src[i] == "\\":
                    i += 2
                    continue
                if src[i] == quote:
                    i += 1
                    break
                i += 1
            continue
        if c == "`":
            j = i + 1
            while j < n and src[j] != "`":
                j += 1
            fragments.append(RawFragment(i + 1, j, src[i + 1 : j]))
            i = j + 1 if j < n else n
            continue
        i += 1
    return fragments


def build_noncode_mask(src: str) -> bytearray:
    """Mark bytes belonging to comments, interpreted strings, or raw strings."""
    masked = bytearray(len(src))
    i, n = 0, len(src)
    while i < n:
        if src.startswith("//", i):
            j = src.find("\n", i)
            end = n if j < 0 else j
            masked[i:end] = b"\x01" * (end - i)
            i = n if j < 0 else j + 1
            continue
        if src.startswith("/*", i):
            j = src.find("*/", i + 2)
            end = n if j < 0 else min(n, j + 2)
            masked[i:end] = b"\x01" * (end - i)
            i = end
            continue
        if src[i] == "`":
            j = i + 1
            while j < n and src[j] != "`":
                j += 1
            end = min(n, j + 1)
            masked[i:end] = b"\x01" * (end - i)
            i = end
            continue
        if src[i] in {'"', "'"}:
            quote = src[i]
            start = i
            i += 1
            while i < n:
                if src[i] == "\\":
                    i += 2
                    continue
                if src[i] == quote:
                    i += 1
                    break
                i += 1
            masked[start:i] = b"\x01" * (i - start)
            continue
        i += 1
    return masked


def _parse_const_specs(src: str, start: int, end: int, masked: bytearray) -> list[ConstSpec]:
    chunk = src[start:end]
    specs: list[ConstSpec] = []
    matches = list(CONST_SPEC_RE.finditer(chunk))
    for index, match in enumerate(matches):
        name_start = start + match.start(1)
        if masked[name_start]:
            continue
        body_start = start + match.end()
        body_end = start + matches[index + 1].start() if index + 1 < len(matches) else end
        specs.append(ConstSpec(match.group(1), body_start, body_end))
    return specs


def parse_go_consts(
    src: str, fragments: list[RawFragment] | None = None
) -> dict[str, ConstSpec]:
    """Parse same-file Go constants that may own SQL raw fragments."""
    masked = build_noncode_mask(src)
    specs: list[ConstSpec] = []
    n = len(src)

    for keyword in CONST_KEYWORD_RE.finditer(src):
        if masked[keyword.start()]:
            continue
        i = keyword.end()
        while i < n and src[i].isspace():
            i += 1

        if i < n and src[i] == "(":
            depth = 1
            j = i + 1
            while j < n and depth:
                if not masked[j]:
                    if src[j] == "(":
                        depth += 1
                    elif src[j] == ")":
                        depth -= 1
                j += 1
            close = j - 1
            specs.extend(_parse_const_specs(src, i + 1, close, masked))
            continue

        end = i
        while end < n and src[end] != "\n":
            end += 1
        specs.extend(_parse_const_specs(src, keyword.start(), end, masked))

    by_name = {spec.name: spec for spec in specs}
    all_names = set(by_name)
    all_fragments = fragments if fragments is not None else iter_raw_fragments(src)

    for spec in specs:
        spec.fragments = [
            fragment
            for fragment in all_fragments
            if spec.body_start <= fragment.start and fragment.end <= spec.body_end
        ]
        body = src[spec.body_start : spec.body_end]
        # Raw SQL is data, not Go identifier references.  Replace its contents
        # with spaces while retaining offsets (not needed here, but harmless).
        code_chars = list(body)
        for fragment in spec.fragments:
            for pos in range(
                fragment.start - spec.body_start,
                min(fragment.end - spec.body_start, len(code_chars)),
            ):
                code_chars[pos] = " "
        code = "".join(code_chars)
        spec.refs = {
            ident
            for ident in IDENT_RE.findall(code)
            if ident in all_names and ident != spec.name
        }

    for fragment in all_fragments:
        for spec in specs:
            if spec.body_start <= fragment.start and fragment.end <= spec.body_end:
                object.__setattr__(fragment, "owner", spec.name)
                break

    return by_name


def strip_sql_comments_and_split(text: str) -> list[str]:
    """Drop SQL comments (string-aware) and split on top-level ``;``."""
    buf: list[str] = []
    stmts: list[str] = []
    i, n = 0, len(text)
    while i < n:
        c = text[i]
        if text.startswith("--", i):
            j = text.find("\n", i)
            i = n if j < 0 else j + 1
            continue
        if text.startswith("/*", i):
            j = text.find("*/", i + 2)
            i = n if j < 0 else j + 2
            continue
        if c == "'":
            j = i + 1
            while j < n:
                if text[j] == "'":
                    if j + 1 < n and text[j + 1] == "'":
                        j += 2
                        continue
                    break
                j += 1
            buf.append(text[i : j + 1])
            i = j + 1
            continue
        if c == '"':
            j = text.find('"', i + 1)
            j = n - 1 if j < 0 else j
            buf.append(text[i : j + 1])
            i = j + 1
            continue
        dollar = re.match(r"\$[A-Za-z_]*\$", text[i:])
        if dollar:
            tag = dollar.group(0)
            j = text.find(tag, i + len(tag))
            end = n if j < 0 else j + len(tag)
            buf.append(text[i:end])
            i = end
            continue
        if c == ";":
            stmts.append("".join(buf))
            buf = []
            i += 1
            continue
        buf.append(c)
        i += 1
    stmts.append("".join(buf))
    return stmts


def _const_insert_tables(
    name: str,
    consts: dict[str, ConstSpec],
    memo: dict[str, set[str]],
    visiting: set[str],
) -> set[str]:
    if name in memo:
        return memo[name]
    if name in visiting or name not in consts:
        return set()
    visiting.add(name)
    spec = consts[name]
    tables = {
        match.group(1)
        for fragment in spec.fragments
        for match in INSERT_RE.finditer(fragment.text)
    }
    for ref in sorted(spec.refs):
        tables.update(_const_insert_tables(ref, consts, memo, visiting))
    visiting.remove(name)
    memo[name] = tables
    return tables


def _fragment_candidate_tables(
    fragment: RawFragment,
    file_tables: set[str],
    consts: dict[str, ConstSpec],
) -> set[str]:
    if fragment.owner and fragment.owner in consts:
        owned = _const_insert_tables(fragment.owner, consts, {}, set())
        if owned:
            return owned
    if len(file_tables) == 1:
        return set(file_tables)
    return set()


def scan(paths: list[str | Path]) -> tuple[list[tuple[str, str, str, str]], list[str]]:
    rows: list[tuple[str, str, str, str]] = []
    orphans: list[str] = []

    for raw_path in paths:
        path = Path(raw_path)
        source = path.read_text(encoding="utf-8")
        is_go = path.suffix == ".go"
        fragments = (
            iter_raw_fragments(source)
            if is_go
            else [RawFragment(0, len(source), source)]
        )
        consts = parse_go_consts(source, fragments) if is_go else {}
        file_tables = {
            match.group(1)
            for fragment in fragments
            for match in INSERT_RE.finditer(fragment.text)
        }

        for fragment in fragments:
            for stmt in strip_sql_comments_and_split(fragment.text):
                conflict = CONFLICT_RE.search(stmt)
                if not conflict:
                    continue

                inserted = INSERT_RE.search(stmt)
                if inserted:
                    table = inserted.group(1)
                else:
                    candidates = _fragment_candidate_tables(fragment, file_tables, consts)
                    if len(candidates) == 1:
                        table = next(iter(candidates))
                    else:
                        # Reporting an unattributable conflict is required.
                        # Treating "did not parse" as "passed" blinds the gate.
                        orphans.append(str(path))
                        continue

                columns = [c.strip().strip('"') for c in conflict.group(1).split(",")]
                normalized_columns = ",".join(sorted(c for c in columns if c))
                rest = stmt[conflict.end() :]
                predicate = "true" if re.match(r"\s*WHERE\b", rest, re.I) else "false"
                raw = re.sub(r"\s+", " ", conflict.group(0)).strip()
                rows.append((table, normalized_columns, predicate, raw))

    return rows, orphans


def main(argv: list[str] | None = None) -> int:
    paths = sys.argv[1:] if argv is None else argv
    rows, orphans = scan(paths)

    if orphans:
        print(
            "    FAIL: 以下文件含无法定位表名的 ON CONFLICT，脚本模式需更新：",
            file=sys.stderr,
        )
        for orphan in sorted(set(orphans)):
            print("      " + orphan, file=sys.stderr)
        return 3

    if not rows:
        print(
            "    FAIL: 未解析到任何带表名的 ON CONFLICT 仲裁目标（脚本可能失效）",
            file=sys.stderr,
        )
        return 4

    for table, columns, predicate, raw in sorted(set(rows)):
        print("\t".join((table, columns, predicate, raw)))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
