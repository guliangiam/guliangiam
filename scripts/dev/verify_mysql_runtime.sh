#!/usr/bin/env bash
# Verify the MySQL mirror against a real MySQL 8.4+ database.
#
# Required:
#   MYSQL_DSN   go-sql-driver DSN, e.g. root:root@tcp(127.0.0.1:3306)/guliangiam_verify?parseTime=true
#
# The database must first replay db/mysql/V1__guliangiam_schema_init.sql.
# Use an isolated *_verify database: the HTTP composition-root test refuses
# other database names and cleans only its fixed fixture organization/IDs.
# This script is evidence tooling for the MySQL mirror; it does not claim full
# parity (seed/migration ledger, payment schedulers and some external E2E remain open).
set -euo pipefail

: "${MYSQL_DSN:?MYSQL_DSN is required (point it at a migrated MySQL 8.4+ database)}"

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "$root"

echo "== MySQL identity repositories =="
go test -count=1 ./internal/infra/mysql/users/

echo "== MySQL organization repositories =="
go test -count=1 ./internal/infra/mysql/organizations/

echo "== MySQL Casbin policy store =="
go test -count=1 ./internal/infra/mysql/casbin/

echo "== MySQL authorization audit hash chain =="
go test -count=1 ./internal/infra/mysql/authorization_audit/

echo "== MySQL AI Gateway repositories =="
go test -count=1 ./internal/infra/mysql/aigateway/

echo "== MySQL payments channel config =="
go test -count=1 ./internal/infra/mysql/payments/

echo "== MySQL SSF receiver registry =="
go test -count=1 ./internal/infra/mysql/ssf/

echo "== AI Gateway MySQL completion =="
go test -count=1 -run TestGatewayService_Chat_MySQLUsage ./internal/app/aigateway/

echo "== SSF MySQL delivery =="
go test -count=1 -run TestHandlerDeliversThroughMySQLReceiverRegistry ./internal/outbound/ssf/

echo "== MySQL outbox lease and idempotency SQL =="
# 复用同一个 *_verify 库重跑时，上一次运行留下的事件仍可被领取。lease 用例会
# 拒绝任何已存在的可领取行（防止掩盖真实泄漏，不能放宽），所以在运行前按库清理
# outbox 的瞬时事件，而不是假设“永远是新建的库”。
python3 - "$MYSQL_DSN" <<'PY'
import os, re, shutil, subprocess, sys

dsn = sys.argv[1]
match = re.match(
    r'^(?P<user>[^:@/]+)(?::(?P<password>[^@]*))?@tcp\((?P<host>[^:)]+)(?::(?P<port>\d+))?\)/(?P<db>[^?]+)',
    dsn,
)
if not match:
    sys.exit("FAIL: cannot parse MYSQL_DSN; expected user[:password]@tcp(host:port)/db?params")
if not shutil.which("mysql"):
    sys.exit("FAIL: mysql client is required to reset outbox before the lease cases")

env = dict(os.environ)
if match.group("password"):
    env["MYSQL_PWD"] = match.group("password")
subprocess.run(
    [
        "mysql",
        "-h", match.group("host"),
        "-P", match.group("port") or "3306",
        "-u", match.group("user"),
        match.group("db"),
        "-e", "DELETE FROM outbox; DELETE FROM outbox_dead_letters;",
    ],
    env=env,
    check=True,
)
PY
go test -count=1 ./internal/infra/mysql/outbox/ ./internal/infra/mysql/idempotency/

echo "== MySQL composition root + real HTTP login/management/payment =="
go test -count=1 -timeout=3m -run '^(TestMySQLRuntimeStarts|TestMySQLHTTPLoginManagementReadAndPaymentConfig)$' ./internal/bootstrap/

echo "PASS: selected MySQL identity/commerce/outbox/HTTP integration suites"
