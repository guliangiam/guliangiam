#!/usr/bin/env bash
# 逐个包使用独立数据库运行 PostgreSQL 集成用例。
#
# 为什么必须分库：SetupPostgres 只重放结构与种子，不清理业务数据。多个包共用一个
# 库时，前一个包留下的行会让“并发 / 过期写 / 唯一约束”类用例互相污染（本仓库实测：
# coupons 的 412 竞争、groups 的仓储快照、casbin 的残留 g 边都因此假失败）。分库是
# 唯一能同时保持并行安全与真实 RLS 的做法。
#
# 必填：
#   POSTGRES_MAINTENANCE_DSN 超级用户 DSN，用于建库、重放结构与授权
#   POSTGRES_APP_ROLE        非超级用户、非 BYPASSRLS 应用角色（RLS 用例的登录角色）
# 可选：
#   POSTGRES_IT_PREFIX       临时库前缀，默认 guliangiam_it
#   POSTGRES_IT_PACKAGES     包列表（空格分隔），默认只跑 internal/infra/postgres/...
#   POSTGRES_IT_KEEP=1       保留临时库，便于事后排查
#
# 前置：psql 客户端在 PATH 中；db/postgresql/V*.sql 为当前结构链。
set -euo pipefail

: "${POSTGRES_MAINTENANCE_DSN:?POSTGRES_MAINTENANCE_DSN is required (superuser DSN)}"
: "${POSTGRES_APP_ROLE:?POSTGRES_APP_ROLE is required (non-superuser, non-BYPASSRLS role)}"

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "$root"

prefix="${POSTGRES_IT_PREFIX:-guliangiam_it}"
keep="${POSTGRES_IT_KEEP:-0}"
read -r -a packages <<<"${POSTGRES_IT_PACKAGES:-$(go list -tags=integration ./internal/infra/postgres/...)}"

failures=()
databases=()

cleanup() {
  if [[ "$keep" == "1" ]]; then
    printf 'kept databases: %s\n' "${databases[*]:-none}"
    return
  fi
  for db in "${databases[@]:-}"; do
    [[ -n "$db" ]] || continue
    psql "$POSTGRES_MAINTENANCE_DSN" -q -c "DROP DATABASE IF EXISTS \"$db\" WITH (FORCE)" >/dev/null 2>&1 || true
  done
}
trap cleanup EXIT

for pkg in "${packages[@]}"; do
  [[ -n "$pkg" ]] || continue
  slug="$(printf '%s' "$pkg" | sed -E 's#^.*/internal/#internal/#; s#[/.]#_#g')"
  # 库名必须以 _verify 结尾：多个用例用该后缀作为“非开发库”的守卫。
  db="${prefix}_${slug}_verify"
  databases+=("$db")

  printf '\n=== %s -> %s ===\n' "$pkg" "$db"
  psql "$POSTGRES_MAINTENANCE_DSN" -q -c "DROP DATABASE IF EXISTS \"$db\" WITH (FORCE)" >/dev/null 2>&1 || true
  psql "$POSTGRES_MAINTENANCE_DSN" -q -c "CREATE DATABASE \"$db\"" >/dev/null

  # 把维护 DSN 的库名换成临时库名，协议与查询参数保持不变
  dsn_db="$(printf '%s' "$POSTGRES_MAINTENANCE_DSN" | sed -E "s#^(postgres(ql)?://[^/]+/)[^?]*#\\1${db}#")"

  for migration in $(ls db/postgresql/V*.sql | sort -V); do
    psql "$dsn_db" -q -v ON_ERROR_STOP=1 -f "$migration" >/dev/null
  done
  # 种子是集成用例的固定 fixture（enforcer、内置组织等）；缺了会得到 no rows。
  psql "$dsn_db" -q -v ON_ERROR_STOP=1 -f db/seeds/V1__guliangiam_seed_init.sql >/dev/null
  # RLS 用例必须用非超级用户角色；表由超级用户创建，因此显式授权。
  psql "$dsn_db" -q -c "GRANT USAGE ON SCHEMA guliangiam TO \"$POSTGRES_APP_ROLE\";
    GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA guliangiam TO \"$POSTGRES_APP_ROLE\";" >/dev/null

  rls_dsn="$(printf '%s' "$dsn_db" | sed -E "s#^(postgres(ql)?://)[^:/@]+(:[^@]*)?@#\\1${POSTGRES_APP_ROLE}\\3@#")"

  test_pkg="$pkg"
  [[ "$test_pkg" == ./* || "$test_pkg" == github.com/* ]] || test_pkg="./$test_pkg"

  if POSTGRES_TEST_DSN="$dsn_db" POSTGRES_RLS_TEST_DSN="$rls_dsn" \
     go test -tags=integration -count=1 "$test_pkg"; then
    :
  else
    failures+=("$pkg")
  fi
done

if ((${#failures[@]} > 0)); then
  printf '\nFAIL: %s\n' "${failures[*]}"
  exit 1
fi

printf '\nPASS: 每个包在独立数据库上通过（共 %d 个包）\n' "${#packages[@]}"
