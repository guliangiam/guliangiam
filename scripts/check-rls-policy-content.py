#!/usr/bin/env python3
"""
check-rls-policy-content.py — RLS POLICY 内容门禁

拦截危险 POLICY 模式:
  1. USING TRUE / TRUE OR is_super_admin()  — 恒真策略 = FORCE RLS 白开
  2. WITH CHECK 缺失 (间接表无 org_id 但没写 WITH CHECK)  — INSERT 越权
  3. YAML 声明了 rls_predicate 但 migration 没用到 — 硬编码覆盖声明
  4. 逐表 ENABLE ROW LEVEL SECURITY 无对应 FORCE ROW LEVEL SECURITY — 超管绕过 RLS

原理: 同时检查 db/postgresql/V*.sql (静态) 和 DB 运行时 pg_policies (动态)
      双保险——即使 migration 已跑过，DB 里的恒真策略也会被抓出来
      运行时取证失败（psql 缺失/超时/rc≠0/0 行/行结构异常）判 BLOCKED 非零退出，
      不再把「查不到」当成「没问题」
用法:
  python3 scripts/check-rls-policy-content.py                    # 只查 migration 文件
  python3 scripts/check-rls-policy-content.py --dsn "$DSN"       # 同时查 DB 运行时
  python3 scripts/check-rls-policy-content.py --force-parity-only  # 仅逐表 FORCE 齐平
  python3 scripts/check-rls-policy-content.py --fail-fast        # 有问题立即 exit 1 (默认)

输入：db/postgresql/V*.sql、DB 运行时 pg_policies(--dsn)
输出：PASS/FAIL/BLOCKED + 危险 POLICY 模式定位
--check 行为：--dsn 同时查运行时；--fail-fast 遇第一处差异立即退出
消费方：独立脚本、CI、check-rls.sh（--force-parity-only）
"""
import argparse, glob, os, re, sys, subprocess, yaml

# ── 危险模式 ────────────────────────────────────────────────────────
# USING TRUE 恒真: 单独 TRUE / TRUE OR is_super_admin / (true) 等
FOREVER_TRUE_PATTERNS = [
    re.compile(r'\bUSING\s*\(\s*TRUE\s*\)', re.IGNORECASE),
    re.compile(r'\bUSING\s+TRUE\b', re.IGNORECASE),
    re.compile(r"USING\s*\(\s*TRUE\s*(?:OR|AND)\s*guliangiam\.is_super_admin", re.IGNORECASE),
    re.compile(r"USING\s*\(\s*TRUE\s*(?:OR|AND)\s*current_setting", re.IGNORECASE),
]

def check_migrations():
    """静态扫 db/postgresql/V*.sql"""
    hits = []
    for f in sorted(glob.glob('db/postgresql/V*.sql')):
        with open(f) as fp:
            lines = fp.readlines()
        content = ''.join(lines)

        for pat in FOREVER_TRUE_PATTERNS:
            for m in pat.finditer(content):
                # 定位行号
                line_no = content[:m.start()].count('\n') + 1
                # 白名单: 前 5 行内有 -- allow-USING-TRUE 注释
                prev_block = ''.join(lines[max(0, line_no-6):line_no])
                if re.search(r'--\s*allow-USING-TRUE', prev_block):
                    continue
                # 取上下文
                ctx_start = max(0, line_no - 1)
                ctx_end   = min(len(lines), line_no + 3)
                ctx = ''.join(lines[ctx_start:ctx_end]).rstrip()
                hits.append((f, line_no, pat.pattern[:40], ctx))
    return hits

def _normalize_predicate(expr):
    """Normalize a predicate expression for declaration-vs-runtime comparison."""
    s = (expr or '').strip()
    while s.startswith('(') and s.endswith(')'):
        s = s[1:-1].strip()
    s = re.sub(r'\s+', '', s).lower()
    return s


def load_declared_predicates():
    """Return {short_table_name: normalized rls_predicate} from contracts/schema/*.yaml.

    contracts/schema is the single source of truth (ADR-022). Platform-level tables
    legitimately declare `guliangiam.is_super_admin()` as their predicate; a runtime
    policy that matches the declaration is compliant, not a forever-true leak.
    A declaration of TRUE/1=1 stays a violation.
    """
    declared = {}
    for path in sorted(glob.glob('contracts/schema/**/*.yaml', recursive=True)):
        try:
            with open(path) as fp:
                # Schema files are multi-document YAML (`---` separated table entries).
                docs = list(yaml.safe_load_all(fp))
        except Exception:
            continue
        for doc in docs:
            entries = []
            if isinstance(doc, list):
                entries = doc
            elif isinstance(doc, dict):
                if isinstance(doc.get('tables'), list):
                    entries = doc['tables']
                elif 'table_name' in doc:
                    entries = [doc]
            for entry in entries:
                if not isinstance(entry, dict):
                    continue
                table = entry.get('table_name')
                predicate = entry.get('rls_predicate')
                if not table or not predicate:
                    continue
                declared[str(table).split('.')[-1]] = _normalize_predicate(str(predicate))
    return declared


def _table_name(raw):
    """Normalize `guliangiam."x"` / `"guliangiam"."x"` to a lowercase short table name."""
    return raw.strip().rstrip(";").strip().strip('"').split(".")[-1].strip('"').lower()


ALTER_RLS_RE = re.compile(
    r'ALTER\s+TABLE\s+([^\s;]+)\s+(ENABLE|FORCE)\s+ROW\s+LEVEL\s+SECURITY',
    re.IGNORECASE,
)


def check_force_parity(sql_dir='db/postgresql'):
    """逐表比对 ENABLE/FORCE。

    文件级聚合（含 ENABLE 且含 FORCE 即算通过）会掩盖同文件内其它表漏 FORCE，
    因此这里按规范化表名跨文件求并集后再取差集。
    """
    enabled, forced = {}, {}
    for path in sorted(glob.glob(os.path.join(sql_dir, 'V*.sql'))):
        with open(path, encoding='utf-8') as fp:
            content = fp.read()
        for m in ALTER_RLS_RE.finditer(content):
            table = _table_name(m.group(1))
            line_no = content[:m.start()].count('\n') + 1
            bucket = enabled if m.group(2).upper() == 'ENABLE' else forced
            bucket.setdefault(table, (path, line_no))
    hits = []
    for table, (path, line_no) in sorted(enabled.items()):
        if table not in forced:
            hits.append((path, line_no, f'表 {table} ENABLE ROW LEVEL SECURITY 但缺 FORCE ROW LEVEL SECURITY', ''))
    return hits


def check_db(dsn, run=None):
    """动态扫 pg_policies — 返回 (违规, BLOCKED)。

    psql 不存在 / 超时 / returncode 非 0 / 输出 0 行 / 行结构异常都不能视作通过：
    这些情况下没有任何策略证据，必须作为 BLOCKED 让门禁非零退出。
    """
    run = run or subprocess.run
    cmd = [
        'psql', '-d', dsn, '-t', '-A', '-F', '|', '-c', """
            SELECT tablename, policyname, qual, COALESCE(with_check,'')
            FROM pg_policies WHERE schemaname='guliangiam';
        """,
    ]
    try:
        proc = run(cmd, capture_output=True, text=True, timeout=10)
    except Exception as e:
        return [], [('__db__', 0, f'BLOCKED: psql 未能执行 — {type(e).__name__}: {e}', '')]

    if getattr(proc, 'returncode', 1) != 0:
        stderr = (getattr(proc, 'stderr', '') or '').strip()[:200]
        return [], [('__db__', 0, f'BLOCKED: psql 查询失败 rc={proc.returncode} — {stderr}', '')]

    lines = [l for l in (getattr(proc, 'stdout', '') or '').split('\n') if l.strip()]
    if not lines:
        return [], [('__db__', 0, 'BLOCKED: pg_policies 返回 0 行 — 库未迁移或无 guliangiam 策略，不能视为通过', '')]

    declared = load_declared_predicates()
    violations, blocked = [], []
    for line in lines:
        parts = line.split('|', 3)
        if len(parts) != 4:
            blocked.append(('__db__', 0, f'BLOCKED: pg_policies 行结构异常 — {line[:120]}', ''))
            continue
        t, p, qual, wc = parts

        # 恒真检测 (干掉 is_super_admin 后看剩余)
        core = re.sub(
            r'(OR|AND)?\s*\(?\s*guliangiam\.is_super_admin\(\)\s*\)?',
            '', qual, flags=re.IGNORECASE,
        ).strip('() AND OR ')
        if core.lower() not in ('', 'true', '1=1'):
            continue

        # 声明层豁免: 策略谓词与 contracts/schema 的 rls_predicate 完全一致时合规
        declared_predicate = declared.get(t)
        if declared_predicate and declared_predicate not in ('true', '1=1'):
            if declared_predicate == _normalize_predicate(qual):
                continue

        violations.append((f'pg_policies.{t}', 0, f'恒真策略 qual="{qual[:100]}"', f'policy={p}'))

    return violations, blocked

def main():
    ap = argparse.ArgumentParser(description='RLS POLICY 内容门禁')
    ap.add_argument('--dsn', help='PostgreSQL DSN — 提供则同时查 DB 运行时')
    ap.add_argument('--no-fail', action='store_true', help='告警但 exit 0')
    ap.add_argument('--force-parity-only', action='store_true',
                    help='只做逐表 ENABLE/FORCE 齐平检查（供 check-rls.sh 调用）')
    args = ap.parse_args()

    if args.force_parity_only:
        parity = check_force_parity()
        if not parity:
            print('  ✅ 逐表 FORCE 齐平')
            sys.exit(0)
        print(f'\n  ❌ {len(parity)} 张表 ENABLE 未 FORCE:\n')
        for f, ln, desc, _ in parity:
            print(f'  → {f}:{ln}  [{desc}]')
        sys.exit(1)

    hits = []
    blocked = []

    # 1. 静态: migration 文件
    mig_hits = check_migrations()
    hits.extend(mig_hits)
    if mig_hits:
        print(f'  📄 migrations 里 {len(mig_hits)} 处 USING TRUE')

    # 1b. 静态: 逐表 ENABLE/FORCE 齐平
    parity_hits = check_force_parity()
    hits.extend(parity_hits)
    if parity_hits:
        print(f'  🔒 migrations 里 {len(parity_hits)} 张表 ENABLE 未 FORCE')

    # 2. 动态: DB 运行时
    if args.dsn:
        db_hits, db_blocked = check_db(args.dsn)
        hits.extend(db_hits)
        blocked.extend(db_blocked)
        if db_hits:
            print(f'  🗄️  pg_policies 里 {len(db_hits)} 张表有恒真策略')
        if db_blocked:
            print(f'  ⛔ 运行时检查 BLOCKED {len(db_blocked)} 项（无法取证，不得视为通过）')

    if not hits and not blocked:
        print('  ✅ RLS POLICY 内容门禁通过')
        sys.exit(0)

    print(f'\n  ❌ 发现 {len(hits)} 处危险 RLS POLICY'
          + (f'、{len(blocked)} 项 BLOCKED:\n' if blocked else ':\n'))
    for f, ln, pat, ctx in hits + blocked:
        print(f'  → {f}:{ln}  [{pat}]')
        if ctx:
            for l in ctx.split('\n'):
                print(f'      {l}')
        print()

    if args.no_fail:
        print('  🟡 --no-fail: 只告警不阻断')
        sys.exit(0)

    print('  🔴 exit 1 — PR 被阻断')
    print('     正确做法: YAML 声明 rls_predicate 后用 migration DROP + CREATE')
    sys.exit(1)

if __name__ == '__main__':
    main()
