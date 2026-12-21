#!/usr/bin/env python3
"""通知模板种子门禁：事件目录 ↔ 平台模板种子行一致性

Why this exists
---------------
`contracts/registries/notification-events.yaml` 是通知规范文案的唯一事实源（v2 起
同时是渠道策略 L1 的权威来源），而运行期渲染在「无租户模板」时读取
`notification_template_versions` 的**平台行**（`organization_id IS NULL`）。种子把
目录文案落成这些平台模板后，两份事实之间只靠人工同步：文案改了种子没改，线上就会
继续发出旧文案；variables_schema 少了变量，渲染会把占位符静默剥离；checksum 与运行期
`templateChecksum` 算法不一致，则审校/回滚比对失去意义。本门禁逐项重算并阻断漂移。

判定（任一不满足即 exit 1，并逐条打印 event_type/channel）：
  R1. 目录里 default_channels 含 inapp/email/sms 的事件，种子里必须有对应的平台
      模板行（organization_id IS NULL、scope_organization_id=零 UUID、locale=zh-CN），
      且不得有多余平台模板行。
  R2. 每个平台模板必须恰好有 1 个 status='published' 的版本行，published_at 非空。
  R3. subject/body/format 与目录一致（inapp/email: 标题=title、正文=content；
      sms: 标题为空、正文=content、format=text）。
  R4. variables_schema 的变量名集合等于运行期 CatalogCanonicalVariables
      （title+content 中 {{var}} 去重排序）。
  R5. checksum 等于运行期 templateChecksum 的同算法结果（sha256 over
      Go encoding/json 序列化的 {subject,body,format,variables,link,sms}）。

输入：contracts/registries/notification-events.yaml、db/seeds/V1__guliangiam_seed_init.sql
输出：PASS/FAIL + 人类可读摘要（期望模板数、命中数、逐条漂移）
--check 行为：默认即检查（--check 为显式同义参数，不改变判定）
消费方：scripts/verify-docs.sh(RUN_CODE_CHECKS=1)、本地/CI
"""

from __future__ import annotations

import hashlib
import json
import re
import sys
from pathlib import Path

import yaml

ROOT = Path(__file__).resolve().parent.parent
REGISTRY = ROOT / "contracts" / "registries" / "notification-events.yaml"
SEED = ROOT / "db" / "seeds" / "V1__guliangiam_seed_init.sql"

# 与运行期一致的常量：平台行 scope 固定零 UUID，落库 locale 统一 zh-CN。
PLATFORM_SCOPE = "00000000-0000-0000-0000-000000000000"
SEED_LOCALE = "zh-CN"
SEED_FORMAT = "text"
# 本次落库的三类渠道（与 notification_templates.channel CHECK 一致）。
SEED_CHANNELS = ("inapp", "email", "sms")

# 与 internal/app/notifications/catalog.go 的 catalogVarPattern 一致。
VAR_PATTERN = re.compile(r"\{\{\s*([a-zA-Z][a-zA-Z0-9_]*)\s*\}\}")

TEMPLATES_TABLE = "INSERT INTO guliangiam.notification_templates ("
VERSIONS_TABLE = "INSERT INTO guliangiam.notification_template_versions ("

TEMPLATE_COLUMNS = [
    "id", "organization_id", "scope_organization_id", "event_type", "channel",
    "locale", "created_at", "updated_at", "revision",
]
VERSION_COLUMNS = [
    "id", "template_id", "organization_id", "scope_organization_id", "version",
    "status", "subject_template", "body_template", "format", "variables_schema",
    "sms_provider_template_code", "link_pattern", "checksum", "reviewed_by",
    "published_at", "created_at", "updated_at", "revision",
]


# ── 运行期算法复刻 ────────────────────────────────────────────────────────


def canonical_variables(title: str, content: str) -> list[str]:
    """目录变量白名单：title+content 中出现的 {{var}}，去重排序。"""
    names = {match.group(1) for match in VAR_PATTERN.finditer(f"{title} {content}")}
    return sorted(names)


def variables_schema_json(names: list[str]) -> str:
    """variables_schema 落库形态：与 domain.TemplateVariable 的 JSON 字段一致。

    required 必须为 false：目录回退路径（render.go）构造的变量白名单同样不强制，
    写成 true 会让缺变量的合法调用方从「跳过变量」变成渲染失败。
    """
    return json.dumps(
        [{"name": name, "type": "string", "required": False} for name in names],
        ensure_ascii=False,
        separators=(",", ":"),
    )


def _go_json_string(value: str) -> str:
    """复刻 Go encoding/json 的字符串转义（HTML 转义默认开启、UTF-8 原样输出）。"""
    out = ['"']
    for char in value:
        code = ord(char)
        if char == '"':
            out.append('\\"')
        elif char == "\\":
            out.append("\\\\")
        elif char == "\n":
            out.append("\\n")
        elif char == "\r":
            out.append("\\r")
        elif char == "\t":
            out.append("\\t")
        elif char in "<>&" or code == 0x2028 or code == 0x2029:
            out.append(f"\\u{code:04x}")
        elif code < 0x20:
            out.append(f"\\u{code:04x}")
        else:
            out.append(char)
    out.append('"')
    return "".join(out)


def template_checksum(
    subject: str,
    body: str,
    fmt: str,
    variables: list[str],
    link: str = "",
    sms: str = "",
) -> str:
    """复刻 internal/app/notifications.templateChecksum。

    Go 侧是 json.Marshal(map[string]any{...})，键按字典序输出：
    body, format, link, sms, subject, variables。变量取名字排序后的 []string。
    """
    names = sorted(variables)
    payload = (
        '{"body":' + _go_json_string(body)
        + ',"format":' + _go_json_string(fmt)
        + ',"link":' + _go_json_string(link)
        + ',"sms":' + _go_json_string(sms)
        + ',"subject":' + _go_json_string(subject)
        + ',"variables":[' + ",".join(_go_json_string(name) for name in names) + "]}"
    )
    return hashlib.sha256(payload.encode("utf-8")).hexdigest()


# ── 期望集合 ──────────────────────────────────────────────────────────────


def expected_templates(registry: dict) -> list[dict]:
    """按目录顺序展开「事件 × 已声明渠道」的期望平台模板。"""
    rows = []
    for event in registry.get("events") or []:
        event_type = str(event.get("event_type", "")).strip()
        template_key = str(event.get("template_key") or event_type).strip()
        title = event.get("title_template") or ""
        content = event.get("content_template") or ""
        declared = [str(channel).strip() for channel in event.get("default_channels") or []]
        variables = canonical_variables(title, content)
        for channel in SEED_CHANNELS:
            if channel not in declared:
                continue
            subject = "" if channel == "sms" else title
            rows.append({
                "event_type": event_type,
                "template_key": template_key,
                "channel": channel,
                "subject": subject,
                "body": content,
                "format": SEED_FORMAT,
                "variables": variables,
                "checksum": template_checksum(subject, content, SEED_FORMAT, variables),
            })
    return rows


# ── 种子 SQL 解析 ─────────────────────────────────────────────────────────


def strip_comments(sql: str) -> str:
    """去除 -- 行注释与 /* */ 块注释（不影响字符串内的内容：本种子不含含 -- 的字面量）。"""
    sql = re.sub(r"/\*.*?\*/", "", sql, flags=re.DOTALL)
    return re.sub(r"--[^\n]*", "", sql)


def iter_statements(sql: str) -> list[str]:
    """按顶层分号切分 SQL 语句（引号内的分号不切）。"""
    statements: list[str] = []
    buffer: list[str] = []
    in_quote = False
    index = 0
    while index < len(sql):
        char = sql[index]
        if in_quote:
            buffer.append(char)
            if char == "'":
                if index + 1 < len(sql) and sql[index + 1] == "'":
                    buffer.append("'")
                    index += 1
                else:
                    in_quote = False
        elif char == "'":
            in_quote = True
            buffer.append(char)
        elif char == ";":
            statement = "".join(buffer).strip()
            if statement:
                statements.append(statement)
            buffer = []
        else:
            buffer.append(char)
        index += 1
    tail = "".join(buffer).strip()
    if tail:
        statements.append(tail)
    return statements


def extract_value_tuples(statement: str) -> list[list[str]]:
    """取出 INSERT ... VALUES 之后的顶层括号元组（支持多行元组）。"""
    match = re.search(r"(?i)\bVALUES\b", statement)
    if not match:
        return []
    text = statement[match.end():]
    tuples: list[list[str]] = []
    index = 0
    while index < len(text):
        if text[index] != "(":
            index += 1
            continue
        depth = 0
        in_quote = False
        fields: list[str] = []
        current: list[str] = []
        index += 1
        while index < len(text):
            char = text[index]
            if in_quote:
                if char == "'":
                    if index + 1 < len(text) and text[index + 1] == "'":
                        current.append("''")
                        index += 1
                    else:
                        in_quote = False
                        current.append(char)
                else:
                    current.append(char)
            elif char == "'":
                in_quote = True
                current.append(char)
            elif char == "(":
                depth += 1
                current.append(char)
            elif char == ")":
                if depth == 0:
                    fields.append("".join(current).strip())
                    tuples.append(fields)
                    break
                depth -= 1
                current.append(char)
            elif char == "," and depth == 0:
                fields.append("".join(current).strip())
                current = []
            else:
                current.append(char)
            index += 1
        index += 1
    return tuples


def normalise_value(raw: str):
    """把 SQL 字面量归一为 Python 值：'…'::cast → 字符串，NULL → None。"""
    text = raw.strip()
    if not text:
        return ""
    cast = re.match(r"^(.*?)::[a-zA-Z_ ]+$", text, re.DOTALL)
    if cast:
        text = cast.group(1).strip()
    if text.upper() == "NULL":
        return None
    if len(text) >= 2 and text.startswith("'") and text.endswith("'"):
        return text[1:-1].replace("''", "'")
    return text


def parse_seed(sql: str) -> tuple[list[dict], list[dict]]:
    """返回 (平台模板行, 版本行)。仅解析通知模板两张表，其它行忽略。"""
    templates: list[dict] = []
    versions: list[dict] = []
    for statement in iter_statements(strip_comments(sql)):
        compact = " ".join(statement.split())
        if compact.startswith(TEMPLATES_TABLE):
            columns = TEMPLATE_COLUMNS
            target = templates
        elif compact.startswith(VERSIONS_TABLE):
            columns = VERSION_COLUMNS
            target = versions
        else:
            continue
        for fields in extract_value_tuples(statement):
            if len(fields) != len(columns):
                raise SystemExit(
                    f"FAIL: {compact[:80]}… 的 VALUES 元组字段数 {len(fields)} 与列数 {len(columns)} 不一致"
                )
            target.append({
                column: normalise_value(value) for column, value in zip(columns, fields)
            })
    return templates, versions


# ── 主检查 ────────────────────────────────────────────────────────────────


def main() -> int:
    if not REGISTRY.exists():
        print(f"FAIL: 缺少事实源 {REGISTRY.relative_to(ROOT)}")
        return 1
    if not SEED.exists():
        print(f"FAIL: 缺少种子 {SEED.relative_to(ROOT)}")
        return 1

    registry = yaml.safe_load(REGISTRY.read_text(encoding="utf-8")) or {}
    expected = expected_templates(registry)
    templates, versions = parse_seed(SEED.read_text(encoding="utf-8"))

    failures: list[str] = []

    def fail(message: str) -> None:
        failures.append(message)

    platform = [
        row for row in templates
        if row["organization_id"] is None
    ]
    tenant_rows = [row for row in templates if row["organization_id"] is not None]
    if tenant_rows:
        for row in tenant_rows:
            fail(
                f"通知模板行不应带 organization_id（种子只落平台模板）："
                f"event_type={row['event_type']} channel={row['channel']} org={row['organization_id']}"
            )

    by_key: dict[tuple[str, str, str], list[dict]] = {}
    for row in platform:
        key = (row["event_type"], row["channel"], row["locale"])
        by_key.setdefault(key, []).append(row)

    versions_by_template: dict[str, list[dict]] = {}
    for row in versions:
        versions_by_template.setdefault(row["template_id"], []).append(row)

    expected_keys = set()
    for want in expected:
        key = (want["template_key"], want["channel"], SEED_LOCALE)
        expected_keys.add(key)
        label = f"event_type={want['event_type']} channel={want['channel']}"
        rows = by_key.get(key) or []
        if not rows:
            fail(f"缺少平台模板行：{label}（locale={SEED_LOCALE}）")
            continue
        if len(rows) > 1:
            fail(f"平台模板行重复：{label}（{len(rows)} 行）")
            continue
        template = rows[0]
        if template["scope_organization_id"] != PLATFORM_SCOPE:
            fail(
                f"scope_organization_id 非平台零 UUID：{label}"
                f"（实际 {template['scope_organization_id']}）"
            )

        published = [row for row in versions_by_template.get(template["id"], []) if row["status"] == "published"]
        if not published:
            fail(f"缺少 published 版本行：{label}")
            continue
        if len(published) > 1:
            fail(f"published 版本行重复：{label}（{len(published)} 行，运行期唯一索引会拒绝）")
            continue
        version = published[0]
        if not version["published_at"]:
            fail(f"published 版本缺少 published_at：{label}")

        if (version["subject_template"] or "") != want["subject"]:
            fail(
                f"subject_template 漂移：{label}\n"
                f"    期望 {want['subject']!r}\n    种子 {version['subject_template']!r}"
            )
        if (version["body_template"] or "") != want["body"]:
            fail(
                f"body_template 漂移：{label}\n"
                f"    期望 {want['body']!r}\n    种子 {version['body_template']!r}"
            )
        if (version["format"] or "") != want["format"]:
            fail(f"format 漂移：{label}（期望 text，种子 {version['format']!r}）")
        if version["link_pattern"]:
            fail(f"link_pattern 应为空：{label}（实际 {version['link_pattern']!r}）")
        if version["sms_provider_template_code"]:
            fail(
                f"sms_provider_template_code 应为空：{label}"
                f"（实际 {version['sms_provider_template_code']!r}）"
            )

        try:
            variables = json.loads(version["variables_schema"] or "[]")
        except json.JSONDecodeError as err:
            fail(f"variables_schema 不是合法 JSON：{label}（{err}）")
            variables = []
        names = [str(item.get("name", "")) for item in variables if isinstance(item, dict)]
        if sorted(names) != want["variables"]:
            fail(
                f"variables_schema 与目录变量不一致：{label}\n"
                f"    期望 {want['variables']}\n    种子 {sorted(names)}"
            )
        checksum = template_checksum(
            version["subject_template"] or "",
            version["body_template"] or "",
            version["format"] or "",
            names,
            version["link_pattern"] or "",
            version["sms_provider_template_code"] or "",
        )
        if checksum != want["checksum"]:
            fail(
                f"checksum 与目录重算值不一致：{label}\n"
                f"    期望 {want['checksum']}\n    重算 {checksum}"
            )
        if checksum != version["checksum"]:
            fail(
                f"checksum 与种子正文不匹配（写死的指纹已过期）：{label}\n"
                f"    种子 {version['checksum']}\n    按种子正文重算 {checksum}"
            )

    for key in sorted(by_key):
        if key not in expected_keys:
            fail(f"多余的平台模板行：event_type={key[0]} channel={key[1]} locale={key[2]}")

    expected_version_count = len(expected)
    platform_ids = {row["id"] for row in platform}
    platform_versions = [row for row in versions if row["template_id"] in platform_ids]
    if len(platform_versions) != expected_version_count:
        fail(
            f"种子平台模板版本行数 {len(platform_versions)} 与期望 {expected_version_count} 不一致"
            f"（每个平台模板必须恰好 1 个 published 版本）"
        )

    print(
        f"通知平台模板：期望 {len(expected)} 条（inapp/email/sms，locale={SEED_LOCALE}），"
        f"种子平台模板 {len(platform)} 行 / 版本 {len(platform_versions)} 行"
    )
    if failures:
        for message in failures:
            print(f"FAIL: {message}")
        print(f"FAIL: 共 {len(failures)} 项漂移——请同步 db/seeds/V1__guliangiam_seed_init.sql 与目录")
        return 1
    print("PASS: 通知平台模板与 notification-events.yaml 一致（正文/变量/checksum 均已重算）")
    return 0


if __name__ == "__main__":
    # --check 为显式同义参数（默认即检查），保留以便 verify-docs/CI 统一写法。
    for argument in sys.argv[1:]:
        if argument not in ("--check", "--strict"):
            print(f"FAIL: 未知参数 {argument}（支持 --check）")
            sys.exit(2)
    sys.exit(main())
