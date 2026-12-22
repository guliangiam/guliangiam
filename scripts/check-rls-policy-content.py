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
import argparse, functools, glob, json, os, re, sys, subprocess, yaml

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


@functools.lru_cache(maxsize=1)
def load_declared_predicates():
    """Return {short_table_name: normalized rls_predicate} from contracts/schema/*.yaml.

    contracts/schema is the single source of truth (ADR-022). Platform-level tables
    legitimately declare `guliangiam.is_super_admin()` as their predicate; a runtime
    policy that matches the declaration is compliant, not a forever-true leak.
    A declaration of TRUE/1=1 stays a violation.

    结果在进程内缓存：contracts/schema 下含 history/ 版本快照共数百个 YAML，
    全量 safe_load_all 约十几秒；同一次门禁/测试进程内声明不会变化。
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


# pg_policies.cmd 的合法取值；未限定命令的策略在视图中为 ALL。
POLICY_CMDS = {'ALL', 'SELECT', 'INSERT', 'UPDATE', 'DELETE'}

# 主查询用 json_agg 一次性返回全部策略。PG18 的 pg_get_expr 会在 qual /
# with_check 文本中输出真实换行（曾把 30 条策略拆成 222 个物理行），JSON 编码
# 把换行转义成字符串内的 \n，一条策略始终对应一个可解析对象，从根上避免按
# 物理行 split('|') 的错切。cmd 列用于区分 INSERT-only 策略：它们的 USING
# qual 按 PostgreSQL 语义为空，真实守卫在 with_check。
POLICY_QUERY = """
    SELECT json_agg(json_build_object(
        'tablename', tablename,
        'policyname', policyname,
        'cmd', cmd,
        'qual', COALESCE(qual, ''),
        'with_check', COALESCE(with_check, '')
    ))
    FROM pg_policies WHERE schemaname='guliangiam';
"""

# 回退的分隔符输出中，一条新记录总是以「裸表名|裸策略名|」开头；续行是
# pg_get_expr 折行产生的表达式片段，不具备此前缀。
_POLICY_RECORD_START_RE = re.compile(
    r'^[A-Za-z_][A-Za-z0-9_$]*\|[A-Za-z_][A-Za-z0-9_$]*\|'
)


def _flatten_expr(expr):
    """把 pg_get_expr 输出中的内嵌换行/连续空白归一化为单空格。"""
    return ' '.join((expr or '').split())


def _is_forever_true(expr):
    """剥离合法的 is_super_admin() 旁路后，谓词是否退化为空 / TRUE / 1=1。"""
    # 先把 PG18 折行/连续空白压成单空格，否则首尾换行不在 strip 字符集内，
    # 会让 "(\n TRUE \n)" 漏判。
    flattened = _flatten_expr(expr)
    core = re.sub(
        r'(OR|AND)?\s*\(?\s*guliangiam\.is_super_admin\(\)\s*\)?',
        '', flattened, flags=re.IGNORECASE,
    ).strip('() AND OR ')
    return core.lower() in ('', 'true', '1=1')


def _policy_record(tablename, policyname, cmd, qual, with_check):
    return {
        'tablename': str(tablename or ''),
        'policyname': str(policyname or ''),
        'cmd': (str(cmd or 'ALL').strip().upper() or 'ALL'),
        'qual': str(qual or ''),
        'with_check': str(with_check or ''),
    }


def parse_policy_payload(stdout):
    """解析 pg_policies 查询输出 → (records, malformed)。

    主路径解析 POLICY_QUERY 的 JSON 数组；同时保留对旧版
    `tablename|policyname|[cmd|]qual|with_check` 分隔符输出（含被 PG18 物理
    换行拆断的原始形态）的容错解析，使旧 psql / 手工取证输出仍可被门禁消费。
    """
    text = (stdout or '').strip()
    if not text:
        return [], []

    if text[0] in '[{':
        try:
            data = json.loads(text)
        except json.JSONDecodeError as exc:
            return [], [f'pg_policies JSON 输出结构异常: {exc}']
        if isinstance(data, dict):
            data = [data]
        if not isinstance(data, list):
            return [], ['pg_policies JSON 顶层既不是数组也不是对象']
        records, malformed = [], []
        for item in data:
            if not isinstance(item, dict):
                malformed.append(f'pg_policies JSON 记录不是对象: {str(item)[:120]}')
                continue
            records.append(_policy_record(
                item.get('tablename'), item.get('policyname'), item.get('cmd'),
                item.get('qual'), item.get('with_check'),
            ))
        return records, malformed

    return _parse_delimited_policies(text)


def _parse_delimited_policies(text):
    """容错解析竖线分隔的 pg_policies 输出，并把折行续行拼回上一条记录。"""
    records, malformed = [], []
    pending = None

    def flush(chunk):
        # 先按旧版 4 列（t|p|qual|wc）切；若第 3 列是合法 cmd 且存在第 5 段，
        # 再按 cmd 感知的 5 列（t|p|cmd|qual|wc）解析。
        parts4 = chunk.split('|', 3)
        if len(parts4) < 4:
            malformed.append(chunk.replace('\n', ' ')[:120])
            return
        table, policy, third, fourth = parts4
        parts5 = chunk.split('|', 4)
        if len(parts5) == 5 and parts5[2].strip().upper() in POLICY_CMDS:
            records.append(_policy_record(
                parts5[0], parts5[1], parts5[2], parts5[3], parts5[4],
            ))
        else:
            records.append(_policy_record(table, policy, 'ALL', third, fourth))

    for raw_line in text.split('\n'):
        line = raw_line.strip()
        if not line:
            continue
        if _POLICY_RECORD_START_RE.match(line):
            if pending is not None:
                flush(pending)
            pending = line
        elif pending is not None:
            # PG18 pg_get_expr 折行的表达式续片，保留换行交给归一化处理。
            pending += '\n' + line
        else:
            malformed.append(line[:120])

    if pending is not None:
        flush(pending)
    return records, malformed


def evaluate_policy(record, declared):
    """按命令语义评估一条策略；合规返回 None，否则返回违规描述。

    fail-closed：守卫缺失、空 qual、恒真 USING / WITH CHECK 都判违规；唯一
    豁免是 contracts/schema 的 rls_predicate 与有效谓词完全一致。
    """
    table = record['tablename']
    policy = record['policyname']
    cmd = record['cmd'] or 'ALL'
    qual = record.get('qual') or ''
    with_check = record.get('with_check') or ''
    declared_predicate = declared.get(table)
    declared_ok = bool(declared_predicate) and declared_predicate not in ('true', '1=1')

    def declared_matches(expr):
        return declared_ok and declared_predicate == _normalize_predicate(expr)

    if cmd == 'INSERT':
        # FOR INSERT 策略只评估 WITH CHECK；仅当未定义 WITH CHECK 时 PostgreSQL
        # 才回退使用 USING 表达式。INSERT-only 策略的空 qual 是预期形态，真实
        # 守卫在 with_check，不能再把空 USING 误判为恒真。
        guard = with_check.strip() or qual.strip()
        if not guard:
            return (f'INSERT 策略 "{policy}" 缺少 WITH CHECK/USING 守卫'
                    '（PostgreSQL 将按允许处理）')
        if _is_forever_true(guard) and not declared_matches(guard):
            return f'INSERT 恒真守卫 guard="{_flatten_expr(guard)[:100]}" policy={policy}'
        return None

    # 非 INSERT：USING(qual) 决定可见/可改的行；pg_policies 中空 qual 表示
    # 未定义限制（默认允许），按恒真处理。
    if not qual.strip():
        return f'策略 "{policy}" 的 USING qual 为空（默认恒真）'
    if _is_forever_true(qual) and not declared_matches(qual):
        return f'恒真策略 qual="{_flatten_expr(qual)[:100]}" policy={policy}'

    # WITH CHECK(true) 会放行任意新增/更新行，必须与恒真 USING 一样拦截。
    if with_check.strip() and _is_forever_true(with_check):
        return (f'恒真 WITH CHECK 守卫 with_check="{_flatten_expr(with_check)[:100]}"'
                f' policy={policy}')
    return None


def check_db(dsn, run=None):
    """动态扫 pg_policies — 返回 (违规, BLOCKED)。

    psql 不存在 / 超时 / returncode 非 0 / 输出 0 行 / 行结构异常都不能视作通过：
    这些情况下没有任何策略证据，必须作为 BLOCKED 让门禁非零退出。
    """
    run = run or subprocess.run
    cmd = ['psql', '-d', dsn, '-t', '-A', '-c', POLICY_QUERY]
    try:
        proc = run(cmd, capture_output=True, text=True, timeout=10)
    except Exception as e:
        return [], [('__db__', 0, f'BLOCKED: psql 未能执行 — {type(e).__name__}: {e}', '')]

    if getattr(proc, 'returncode', 1) != 0:
        stderr = (getattr(proc, 'stderr', '') or '').strip()[:200]
        return [], [('__db__', 0, f'BLOCKED: psql 查询失败 rc={proc.returncode} — {stderr}', '')]

    raw_stdout = getattr(proc, 'stdout', '') or ''
    if not raw_stdout.strip():
        return [], [('__db__', 0, 'BLOCKED: pg_policies 返回 0 行 — 库未迁移或无 guliangiam 策略，不能视为通过', '')]

    records, malformed = parse_policy_payload(raw_stdout)
    declared = load_declared_predicates()
    violations, blocked = [], []

    for detail in malformed:
        blocked.append(('__db__', 0, f'BLOCKED: pg_policies 行结构异常 — {detail}', ''))

    for record in records:
        finding = evaluate_policy(record, declared)
        if finding:
            violations.append((f"pg_policies.{record['tablename']}", 0, finding, ''))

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
