#!/usr/bin/env bash
# 手工 RLS 运行期矩阵：两个租户登录角色 + 未设上下文 fail-closed + 跨租户读写拒绝
# 目标库：guliangiam_rls_verify（隔离库）。上下文经 PGOPTIONS 注入（避免 SET 语法/标签问题）。
set -uo pipefail

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=pg.env
source "$HERE/pg.env"

ORG_A='019a0000-0000-7000-8000-000000000001'
ORG_B='019b0000-0000-7000-8000-000000000002'
N_A='019a0000-0000-7000-8000-000000000401'; N_B='019b0000-0000-7000-8000-000000000402'
S_A='019a0000-0000-7000-8000-000000000501'; S_B='019b0000-0000-7000-8000-000000000502'
R_A='019a0000-0000-7000-8000-000000000601'; R_B='019b0000-0000-7000-8000-000000000602'
U_A='019a0000-0000-7000-8000-000000000101'; U_B='019b0000-0000-7000-8000-000000000102'
APP_A='019a0000-0000-7000-8000-000000000201'; APP_B='019b0000-0000-7000-8000-000000000202'
PROV_A='019a0000-0000-7000-8000-000000000301'; PROV_B='019b0000-0000-7000-8000-000000000302'

PASS=0; FAIL=0
note() { printf '\n========== %s ==========\n' "$1"; }
ok()   { echo "  [PASS] $1"; PASS=$((PASS+1)); }
bad()  { echo "  [FAIL] $1"; FAIL=$((FAIL+1)); }

# 上下文通过 GUC_OPTS（PGOPTIONS 片段）注入
scalar() { PGOPTIONS="${GUC_OPTS:-}" psql "$1" -tAc "$2" 2>/dev/null | tr -d '[:space:]'; }

expect_scalar() {
  local name="$1" dsn="$2" want="$3" sql="$4" got
  got=$(scalar "$dsn" "$sql")
  if [ "$got" = "$want" ]; then ok "$name (=$got)"; else bad "$name（期望 '$want'，实际 '$got'）"; fi
}

expect_deny() {
  local name="$1" dsn="$2" sql="$3" out rc
  out=$(PGOPTIONS="${GUC_OPTS:-}" psql "$dsn" -v ON_ERROR_STOP=1 -tAc "$sql" 2>&1)
  rc=$?
  if [ $rc -ne 0 ] && printf '%s' "$out" | grep -qE '42501|row-level security|permission denied'; then
    ok "$name（已拒绝 rc=$rc：$(printf '%s' "$out" | grep -oE 'ERROR:.*' | head -1)）"
  else
    bad "$name（未被拒绝 rc=$rc，输出：$out）"
  fi
}

# expect_session_reset_closed <名称> <dsn> <org> <table>：
# 同一会话先带上下文，再用 set_config(...,false) 清空，随后计数必须 fail-closed=0。
# 用 stdin 多语句保证顺序；第一个 SELECT 的空值输出经 tr 去除后只剩计数。
expect_session_reset_closed() {
  local name="$1" dsn="$2" org="$3" table="$4" got
  got=$(PGOPTIONS="-c app.current_organization_id=$org" psql "$dsn" -tA 2>/dev/null <<SQL | tr -d '[:space:]'
SELECT set_config('app.current_organization_id','',false);
SELECT count(*) FROM guliangiam.$table;
SQL
)
  if [ "$got" = "0" ]; then ok "$name (=$got)"; else bad "$name（期望 0，实际 '$got'）"; fi
}

# 租户上下文快捷前缀
ctx() { echo "-c app.current_organization_id=$1"; }
SUPER_CTX="-c app.current_role=super_admin"

note "0. 角色安全属性与 FORCE RLS（目标库 $RLS_DSN）"
expect_scalar "rls_tenant_a 非超级/无 BYPASSRLS" "$PG_MAINT_DSN" "false|false" \
  "SELECT rolsuper::text||'|'||rolbypassrls::text FROM pg_roles WHERE rolname='rls_tenant_a'"
expect_scalar "rls_tenant_b 非超级/无 BYPASSRLS" "$PG_MAINT_DSN" "false|false" \
  "SELECT rolsuper::text||'|'||rolbypassrls::text FROM pg_roles WHERE rolname='rls_tenant_b'"
for t in notifications sessions records; do
  expect_scalar "$t 已 ENABLE+FORCE RLS" "$RLS_DSN" "true|true" \
    "SELECT c.relrowsecurity::text||'|'||c.relforcerowsecurity::text FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace WHERE n.nspname='guliangiam' AND c.relname='$t'"
done
expect_scalar "夹具行数 notifications=2" "$RLS_DSN" "2" "SELECT count(*) FROM guliangiam.notifications WHERE id IN ('$N_A','$N_B')"
expect_scalar "夹具行数 sessions=2" "$RLS_DSN" "2" "SELECT count(*) FROM guliangiam.sessions WHERE id IN ('$S_A','$S_B')"
expect_scalar "夹具行数 records=2" "$RLS_DSN" "2" "SELECT count(*) FROM guliangiam.records WHERE id IN ('$R_A','$R_B')"

# tag|dsn|myorg|otherorg|nmy|nother|smy|sother|rmy|rother|umy|uother|appmy|appother|provmy|provother
ROWS=(
"A|$TENANT_A_DSN|$ORG_A|$ORG_B|$N_A|$N_B|$S_A|$S_B|$R_A|$R_B|$U_A|$U_B|$APP_A|$APP_B|$PROV_A|$PROV_B"
"B|$TENANT_B_DSN|$ORG_B|$ORG_A|$N_B|$N_A|$S_B|$S_A|$R_B|$R_A|$U_B|$U_A|$APP_B|$APP_A|$PROV_B|$PROV_A"
)
for row in "${ROWS[@]}"; do
  IFS='|' read -r tag dsn myorg otherorg nmy nother smy sother rmy rother umy uother appmy appother provmy provother <<<"$row"
  login=$(printf '%s' "$dsn" | sed -E 's#.*://([^:]+):.*#\1#')
  note "租户 $tag （登录角色 $login，本组织 $myorg）"

  note "[$tag/notifications] 未设上下文 fail-closed"
  GUC_OPTS="" expect_scalar "无 GUC 全表可见行数=0" "$dsn" "0" "SELECT count(*) FROM guliangiam.notifications"
  GUC_OPTS="" expect_scalar "无 GUC 直读本租户行=0" "$dsn" "0" "SELECT count(*) FROM guliangiam.notifications WHERE id='$nmy'"
  GUC_OPTS="" expect_deny   "无 GUC 插入（WITH CHECK）被拒" "$dsn" \
    "INSERT INTO guliangiam.notifications (id,organization_id,provider_id,recipient,content) VALUES (gen_random_uuid(),'$myorg','$provmy','x@rls.example','denied')"

  note "[$tag/notifications] 设本租户上下文"
  GUC_OPTS="$(ctx "$myorg")" expect_scalar "上下文=$tag 仅见本租户 1 行" "$dsn" "1" \
    "SELECT count(*) FROM guliangiam.notifications"
  GUC_OPTS="$(ctx "$myorg")" expect_scalar "上下文=$tag 可见行内容正确" "$dsn" "hello-${tag,,}" \
    "SELECT content FROM guliangiam.notifications WHERE id='$nmy'"
  GUC_OPTS="$(ctx "$myorg")" expect_scalar "跨租户直读他租户行=0" "$dsn" "0" \
    "SELECT count(*) FROM guliangiam.notifications WHERE id='$nother'"
  GUC_OPTS="$(ctx "$myorg")" expect_scalar "跨租户 UPDATE 影响行数=0" "$dsn" "0" \
    "WITH u AS (UPDATE guliangiam.notifications SET content='hijacked' WHERE id='$nother' RETURNING 1) SELECT count(*) FROM u"
  GUC_OPTS="$(ctx "$myorg")" expect_scalar "跨租户 DELETE 影响行数=0" "$dsn" "0" \
    "WITH d AS (DELETE FROM guliangiam.notifications WHERE id='$nother' RETURNING 1) SELECT count(*) FROM d"
  GUC_OPTS="$(ctx "$myorg")" expect_deny "跨租户 INSERT 伪造他组织被 WITH CHECK 拒绝" "$dsn" \
    "INSERT INTO guliangiam.notifications (id,organization_id,provider_id,recipient,content) VALUES (gen_random_uuid(),'$otherorg','$provother','x@rls.example','cross-tenant')"
  expect_session_reset_closed "会话内清空上下文后 fail-closed=0" "$dsn" "$myorg" "notifications"
  GUC_OPTS="$SUPER_CTX" expect_scalar "super_admin 角色 GUC 可见全部=2（正向控制）" "$dsn" "2" \
    "SELECT count(*) FROM guliangiam.notifications WHERE id IN ('$N_A','$N_B')"

  note "[$tag/records 审计链] fail-closed 与跨租户"
  GUC_OPTS="" expect_scalar "无 GUC 审计记录可见=0" "$dsn" "0" "SELECT count(*) FROM guliangiam.records"
  GUC_OPTS="$(ctx "$myorg")" expect_scalar "上下文=$tag 仅见本租户审计 1 行" "$dsn" "1" \
    "SELECT count(*) FROM guliangiam.records WHERE id IN ('$R_A','$R_B')"
  GUC_OPTS="$(ctx "$myorg")" expect_scalar "跨租户读审计=0" "$dsn" "0" \
    "SELECT count(*) FROM guliangiam.records WHERE id='$rother'"
  GUC_OPTS="$(ctx "$myorg")" expect_scalar "跨租户改审计影响=0" "$dsn" "0" \
    "WITH u AS (UPDATE guliangiam.records SET action='hijacked' WHERE id='$rother' RETURNING 1) SELECT count(*) FROM u"
  GUC_OPTS="$(ctx "$myorg")" expect_deny "跨租户写审计被拒" "$dsn" \
    "INSERT INTO guliangiam.records (id,organization_id,action,resource_type) VALUES (gen_random_uuid(),'$otherorg','rls.cross.write','rls_probe')"

  note "[$tag/sessions 会话] 经 users 子查询策略"
  GUC_OPTS="" expect_scalar "无 GUC 会话可见=0" "$dsn" "0" "SELECT count(*) FROM guliangiam.sessions"
  GUC_OPTS="$(ctx "$myorg")" expect_scalar "上下文=$tag 仅见本租户会话 1 行" "$dsn" "1" \
    "SELECT count(*) FROM guliangiam.sessions WHERE id IN ('$S_A','$S_B')"
  GUC_OPTS="$(ctx "$myorg")" expect_scalar "跨租户直读他租户会话=0" "$dsn" "0" \
    "SELECT count(*) FROM guliangiam.sessions WHERE id='$sother'"
  GUC_OPTS="$(ctx "$myorg")" expect_scalar "跨租户 UPDATE 会话影响=0" "$dsn" "0" \
    "WITH u AS (UPDATE guliangiam.sessions SET session_state='revoked' WHERE id='$sother' RETURNING 1) SELECT count(*) FROM u"
  GUC_OPTS="$(ctx "$myorg")" expect_scalar "跨租户 DELETE 会话影响=0" "$dsn" "0" \
    "WITH d AS (DELETE FROM guliangiam.sessions WHERE id='$sother' RETURNING 1) SELECT count(*) FROM d"
  GUC_OPTS="$(ctx "$myorg")" expect_deny "跨租户 INSERT 会话（他租户 user）被 WITH CHECK 拒绝" "$dsn" \
    "INSERT INTO guliangiam.sessions (id,user_id,application_id,expires_at) VALUES (gen_random_uuid(),'$uother','$appother',now()+interval '1 day')"
  GUC_OPTS="$SUPER_CTX" expect_scalar "super_admin GUC 可见全部会话=2（正向控制）" "$dsn" "2" \
    "SELECT count(*) FROM guliangiam.sessions WHERE id IN ('$S_A','$S_B')"
done

note "审计授权表 authorization_audit_records 策略形态（仅 super_admin 可读）"
GUC_OPTS="$(ctx "$ORG_A")" expect_scalar "非 super 角色即使带租户 GUC 也不可见" "$TENANT_A_DSN" "0" \
  "SELECT count(*) FROM guliangiam.authorization_audit_records"
psql "$RLS_DSN" -tAc "SELECT polname::text||' cmd='||polcmd::text||' using='||pg_get_expr(polqual, polrelid) FROM pg_policy WHERE polrelid=(SELECT oid FROM pg_class WHERE relname='authorization_audit_records' AND relnamespace='guliangiam'::regnamespace)" | sed 's/^/  POLICY: /'

note "汇总"
echo "PASS=$PASS FAIL=$FAIL"
[ "$FAIL" -eq 0 ]
