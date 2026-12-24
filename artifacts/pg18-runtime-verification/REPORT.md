# PostgreSQL 18 迁移、RLS 与集成测试运行期验证报告

- 验证时间：2026-12-24（CST，时间取自验证日志）
- 验证代码：`/home/trae/iam-launch-20261223/bundles/final-type-safety.bundle`
- 克隆位置：`/home/trae/iam-launch-20261223/verify-final-type-safety/guliangiam`
- 分支 / HEAD：`develop` / `9c1bd8765b6738ccaceb3e8430288b45c5605a3c`
- 克隆工作树：验证结束后 `git status --porcelain | wc -l = 0`
- PostgreSQL：**18.7（Debian 包 `18.7-1.pgdg13+5`，PGDG 源）**，未降级到 PG17
- Go：`go1.27.5 linux/amd64`，`CGO_ENABLED=1`，gcc `14.2.0`
- 总体结论：**迁移重放/回滚、真实 PG RLS、审计链、通知相关专项、18 个 integration 包和启动场景均通过；128 个改动包的 `go test -race` 为红色（`RACE_RC=1`），失败集中在两个测试文件的并发同步缺陷。**

> 凭据处理：本报告和归档日志不包含 DSN 密码；归档中的 DSN 已脱敏为 `postgres://<redacted>@...`。外部环境文件 `pg.env` 未复制到交付目录。

---

## 1. 结论摘要

| 验证域 | 最终结果 | 关键证据 |
|---|---:|---|
| PGDG 安装 PostgreSQL 18 | 通过 | `PostgreSQL 18.7 ... 18.7-1.pgdg13+5`，集群 `18/main` online |
| 隔离库与角色边界 | 通过 | 全部业务库均为 `guliangiam*verify`；业务角色均非超级、无 `BYPASSRLS` |
| Schema 全量重放 | 通过，`VALIDATE_RC=0` | V1→V35；最终 `structure=35/data=2` |
| 二次执行幂等 | 通过 | 仍为 35 行，已应用行 `applied_at` 不变 |
| 34 个回滚脚本逆序执行 | 通过 | V2–V35 共 34 个 down；冻结 V1 无 down |
| 重置后重新播种 | 通过 | `structure=35`、`data=2`、种子数据齐备 |
| 静态 RLS 门禁 | 通过，`CHECK_RLS_RC=0` | 170 条 ENABLE/FORCE RLS；51 条 `guliangiam_app` GRANT |
| RLS 真实运行期矩阵 | 通过，`PASS=55 FAIL=0` | 审计、通知、会话及授权审计表均验证 fail-closed/跨租户拒绝 |
| Go RLS/UOW 集成用例 | 通过，`UOW_FULL_RC=0` | 6 个顶层测试，含 5 个租户上下文子测试 |
| SM3 审计链真实 PG | 通过，`SM3_RC=0` | 5 个子测试全部 PASS |
| audit-verify CLI | 通过，`AUDITVERIFY_RC=0` | `TestVerifyChainIntegration` PASS |
| 通知租约/死信相关包 | 通过 | outbox 4 个关键用例及 app/notificationledger 包 PASS |
| postgres integration 包 | 通过，`IT_RC=0` | 18/18 个包在各自独立数据库通过 |
| 改动包 `-race` | **失败，`RACE_RC=1`** | 125 个 `ok`、2 个 FAIL 包、1 个无测试文件；共 5 组 DATA RACE 报告 |
| 失败包聚焦复跑 | **失败，`FOLLOWUP_RC=1`** | `aigateway` 2 个测试、`iga` 1 个测试被 race detector 判定失败 |
| 启动场景脚本 | 通过，`STARTUP_RC=0` | 3 个编号场景，其中场景 1 分 1a/1b，共四个阶段 |

**收尾结论：** 验证克隆内没有代码或夹具改动，外部辅助脚本和合成 RLS 夹具均位于克隆仓库之外，因此未提交、未合并、未导出新 bundle。本工作区仅新增报告和日志证据目录。

---

## 2. 环境、来源与隔离边界

### 2.1 PostgreSQL 18 安装

优先使用 PGDG apt 源完成安装，实际安装版本不是 PG17：

```text
psql (PostgreSQL) 18.7 (Debian 18.7-1.pgdg13+5)
PostgreSQL 18.7 (Debian 18.7-1.pgdg13+5) on x86_64-pc-linux-gnu,
compiled by gcc (Debian 14.2.0-19) 14.2.0, 64-bit
server_version_num = 180007
集群：18/main，端口 5432，状态 online
```

安装后集群未自动启动时，使用 `sudo pg_ctlcluster 18 main start` 启动；未进行 PostgreSQL 大版本降级。

### 2.2 代码来源核对

```text
origin = /home/trae/iam-launch-20261223/bundles/final-type-safety.bundle
branch = develop
HEAD   = 9c1bd8765b6738ccaceb3e8430288b45c5605a3c
commit = fix(lint): 修复增量门禁发现的 2 处本批新增静态问题
```

全部测试结束后，克隆目录仍为干净工作树：

```bash
git -C /home/trae/iam-launch-20261223/verify-final-type-safety/guliangiam status --porcelain
# 无输出；计数为 0
```

### 2.3 隔离库与角色

元数据查询连接维护库 `postgres`，仅用于创建隔离库/角色和查询集群目录；所有业务命令均通过显式 DSN 指向下列 `guliangiam*verify` 隔离库，未指向任何开发业务库。

业务库共 23 个，均保留用于复查：

- 全量重放：`guliangiam_replay_verify`
- RLS 运行期：`guliangiam_rls_verify`
- SM3 审计链：`guliangiam_chain_sm3_verify`
- audit-verify CLI：`guliangiam_audit_verify`
- 启动场景：`guliangiam_startup_verify`
- 18 个 integration 包独立库：
  - `guliangiam_it_internal_infra_postgres_verify`
  - `guliangiam_it_internal_infra_postgres_applications_verify`
  - `guliangiam_it_internal_infra_postgres_coupons_verify`
  - `guliangiam_it_internal_infra_postgres_deviceauthcodes_verify`
  - `guliangiam_it_internal_infra_postgres_groups_verify`
  - `guliangiam_it_internal_infra_postgres_idempotency_verify`
  - `guliangiam_it_internal_infra_postgres_keys_verify`
  - `guliangiam_it_internal_infra_postgres_ldapsync_verify`
  - `guliangiam_it_internal_infra_postgres_organizations_verify`
  - `guliangiam_it_internal_infra_postgres_payments_verify`
  - `guliangiam_it_internal_infra_postgres_permissions_verify`
  - `guliangiam_it_internal_infra_postgres_roles_verify`
  - `guliangiam_it_internal_infra_postgres_sessions_verify`
  - `guliangiam_it_internal_infra_postgres_subscriptions_verify`
  - `guliangiam_it_internal_infra_postgres_tokens_verify`
  - `guliangiam_it_internal_infra_postgres_users_verify`
  - `guliangiam_it_internal_infra_postgres_verifications_verify`
  - `guliangiam_it_internal_infra_postgres_webhooks_verify`

角色属性：

| 角色 | super | bypassrls | login | 用途 |
|---|---:|---:|---:|---|
| `postgres` | true | true | true | 集群维护、建库、夹具加载 |
| `guliangiam` | false | false | true | 启动场景服务角色 |
| `guliangiam_app` | false | false | true | RLS/UOW 与 integration 应用角色 |
| `guliangiam_migrator` | false | false | true | 启动场景迁移角色 |
| `rls_tenant_a` | false | false | true | 租户 A 运行期探针 |
| `rls_tenant_b` | false | false | true | 租户 B 运行期探针 |

---

## 3. 命令、退出码与证据索引

| # | 命令 / 验证动作 | 实际退出码 | 关键结果 | 完整证据 |
|---:|---|---:|---|---|
| 1 | `psql --version`、`SELECT version()`、包与集群查询 | 0 | PG 18.7 / `180007` / `18/main online` | [00-environment.log](logs/00-environment.log) |
| 2 | `ALLOW_SCHEMA_RESET=1 DATABASE_URL="$REPLAY_DSN" ... bash scripts/dev/validate_schema_replay.sh` | 0（`VALIDATE_RC=0`） | 全量重放、幂等、回滚、重置播种全部通过 | [01-validate-schema-replay.log](logs/01-validate-schema-replay.log) |
| 3 | 迁移账本与 SHA-256 校验和查询 | 0 | `structure=35`、`data=2`，校验和均为 64 位十六进制 | [03-ledger-checksums.txt](logs/03-ledger-checksums.txt) |
| 4 | `bash scripts/check-rls.sh` | 0（`CHECK_RLS_RC=0`） | 静态 RLS 门禁通过；不支持 `--dsn` | [02-check-rls-static.log](logs/02-check-rls-static.log) |
| 5 | 加载外部合成夹具并执行 `run_rls_probes.sh` | 夹具 0；探针 0 | `PASS=55 FAIL=0` | [04-rls-runtime-matrix.log](logs/04-rls-runtime-matrix.log)、[rls_fixture.sql](rls_fixture.sql)、[run_rls_probes.sh](run_rls_probes.sh) |
| 6 | `go test -tags=integration ... ./internal/infra/postgres/uow` | 0（`UOW_FULL_RC=0`） | 6 个顶层测试全部 PASS | [12-go-uow-full.log](logs/12-go-uow-full.log) |
| 7 | `go test -tags=integration ... -run TestUserContactVerification_RealRLS ./internal/infra/postgres/users` | 0（`USERS_RC=0`） | 真实 RLS 用户联系信息用例 PASS | [06-go-rls-users-realrls.log](logs/06-go-rls-users-realrls.log) |
| 8 | `go test ... -run TestAuditChainSM3Postgres ./internal/infra/postgres/records` | 0（`SM3_RC=0`） | SM3 完整链、篡改定位、混合算法、未知算法拒绝均 PASS | [07-audit-chain-sm3-pg.log](logs/07-audit-chain-sm3-pg.log) |
| 9 | `AUDIT_VERIFY_TEST_DSN=... go test ... -run TestVerifyChainIntegration ./cmd/audit-verify/...` | 0（`AUDITVERIFY_RC=0`） | CLI 集成验证 PASS | [08-audit-verify-cli.log](logs/08-audit-verify-cli.log) |
| 10 | outbox 租约/死信、`internal/app/notifications`、`notificationledger` | 三个命令均为 0 | 4 个关键 outbox 用例及两个包 PASS | [09-notification-lease-deadletter.log](logs/09-notification-lease-deadletter.log) |
| 11 | `POSTGRES_MAINTENANCE_DSN=... POSTGRES_IT_KEEP=1 ... bash scripts/dev/verify_postgres_runtime.sh` | 0（`IT_RC=0`） | 18 个 integration 包分别在独立库通过 | [10-postgres-integration.log](logs/10-postgres-integration.log)、[10-it-packages.txt](logs/10-it-packages.txt) |
| 12 | `bash run_race.sh`：128 个改动包 `go test -race -count=1 -timeout 20m ...` | **1（`RACE_RC=1`）** | 125 `ok`、2 FAIL、1 `[no test files]`；5 组 DATA RACE | [13-race-changed-packages.log](logs/13-race-changed-packages.log)、[11-race-packages.txt](logs/11-race-packages.txt)、[run_race.sh](run_race.sh) |
| 13 | 对两个失败包聚焦复跑 `go test -race -count=1 -v ./internal/app/aigateway ./internal/app/iga` | **1（`FOLLOWUP_RC=1`）** | 复现 3 个失败测试与 10 组 DATA RACE 报告 | [15-race-failed-packages-followup.log](logs/15-race-failed-packages-followup.log) |
| 14 | `ALLOW_SCHEMA_RESET=1 DATABASE_URL="$STARTUP_DSN" ... bash scripts/dev/verify_startup_scenarios.sh` | 0（`STARTUP_RC=0`） | 空库拒绝、已初始化跳过、仅迁移、迁移+播种均符合预期 | [14-startup-scenarios.log](logs/14-startup-scenarios.log) |

---

## 4. Schema 全量重放、幂等、回滚与账本

### 4.1 执行命令

```bash
cd /home/trae/iam-launch-20261223/verify-final-type-safety/guliangiam
source ../pg.env

ALLOW_SCHEMA_RESET=1 \
DATABASE_URL="$REPLAY_DSN" \
BOOTSTRAP_ADMIN_PASSWORD="$BOOTSTRAP_ADMIN_PASSWORD" \
bash scripts/dev/validate_schema_replay.sh
```

命令退出码为 0，日志末尾为：

```text
通过：schema 全量重放验证全部通过
VALIDATE_RC=0
```

### 4.2 重放与幂等

- 首次执行冻结基线 `V1__guliangiam_schema_init.sql` 成功。
- V1 二次执行成功，大量 `already exists, skipping` 为幂等 NOTICE，不是失败。
- V2–V35 增量迁移全部 OK，覆盖 `V31` 确定性回填、`V32` 精确策略补齐、V33–V35 通知与访问生命周期结构。
- 脚本内置结构断言通过，包括：
  - 定点数列为 `DECIMAL(19,4)`；
  - 币种列为 `VARCHAR(3)`；
  - 时间列类型与声明式 Schema 一致；
  - 所有表有主键；
  - 租户上下文函数齐备；
  - 带 `organization_id` 的表均启用 RLS；
  - `tenant_isolation` 策略与 RLS 表一一对应；
  - 55 个 `ON CONFLICT` 仲裁目标均能匹配唯一约束/索引。
- 二次迁移未新增账本行：`结构版本数 = 35`。
- 已应用行时间保持不变：

```text
applied_at = 2026-12-24 10:31:01.455298+08
```

- 脚本还验证了两类防漂移保护：
  - 已应用迁移内容被编辑时拒绝启动；
  - 数据库版本超前于镜像时拒绝启动。

### 4.3 回滚链

- 回滚脚本数量：**34**。
- 范围：V2–V35；V1 是冻结基线，无 down 脚本。
- 执行方式：脚本使用 `find db/rollback -maxdepth 1 -name 'V*.down.sql' | sort -rV` 逆序执行。
- 34 个回滚全部成功。
- V2+ 全部回滚后：
  - 冻结 V1 schema 保留；
  - `guliangiam.organizations` 表保留。

### 4.4 重置后重新播种与最终账本

回滚验证后再次 reset，并执行 `migrate up --seed`。最终账本：

| kind | 行数 | min_version | max_version |
|---|---:|---:|---:|
| `structure` | 35 | 1 | 35 |
| `data` | 2 | 1 | 2 |

Data 账本：

| version | name | checksum 前缀 |
|---:|---|---|
| 1 | `guliangiam_seed_init` | `7f647a0dde385437` |
| 2 | `admin_profile_enrich` | `65c3db307ffc1157` |

Structure V1 校验和：

```text
0fddbf4554f73f231197d89bd47505f9835aefd2546c6bda590abce400fce435
```

所有抽查校验和均为 64 位 SHA-256 形态。完整 35 行 structure 账本见 [03-ledger-checksums.txt](logs/03-ledger-checksums.txt)。

---

## 5. RLS 运行期证据

### 5.1 关于 `check-rls.sh --dsn` 的事实更正

任务描述假定该提交存在 `check-rls.sh --dsn` 模式，但在 `9c1bd876` 上读取克隆内 `scripts/check-rls.sh` 后确认：

- 脚本只接受一个可选位置参数 `[repo_root]`；
- 第 19 行执行 `repo_root=$(cd "${1:-...}" && pwd)`；
- 没有 `--dsn`、`getopt` 或 DSN 解析逻辑；
- 若传入 `--dsn`，会被当作仓库根目录路径处理，不能形成真实数据库检查模式。

因此本轮没有把静态脚本包装成“`--dsn` 真实检查”，而是：

1. 如实运行仓库现有静态门禁 `bash scripts/check-rls.sh`，退出码 0；
2. 用真实 PostgreSQL 18 数据库、两个非超级租户角色和 Go 集成测试补足运行期证据。

### 5.2 静态门禁

```text
rls.force = true
所有租户表均声明 rls
生成 SQL 含 170 条 FORCE RLS（170 条 ENABLE RLS）
所有 RLS 表均启用 FORCE
SQL 含 51 条对 guliangiam_app 的 GRANT 语句
CHECK_RLS_RC=0
```

### 5.3 真实数据库矩阵

RLS 库 `guliangiam_rls_verify` 先由仓库外预编译迁移命令供给为 `structure=35/data=2`，随后以超级用户加载仅含固定合成 UUID 的 [rls_fixture.sql](rls_fixture.sql)。探针 [run_rls_probes.sh](run_rls_probes.sh) 以 `rls_tenant_a`、`rls_tenant_b` 登录真实数据库执行，最终：

```text
PASS=55 FAIL=0
```

抽查表：

- 通知：`guliangiam.notifications`
- 会话：`guliangiam.sessions`（策略经 `users` 子查询解析租户）
- 审计链：`guliangiam.records`
- 授权审计：`guliangiam.authorization_audit_records`

覆盖的运行期行为：

1. 三张主表均为 `relrowsecurity=true` 且 `relforcerowsecurity=true`。
2. 租户角色均为 `NOSUPERUSER`、`NOBYPASSRLS`。
3. 未设置 `app.current_organization_id` GUC 时：
   - 全表读取为 0；
   - 直读本租户行也为 0；
   - 插入被 `WITH CHECK` 拒绝，SQLSTATE 为 `42501`，错误为 `new row violates row-level security policy`。
4. 通过 `PGOPTIONS="-c app.current_organization_id=<org-uuid>"` 注入可信上下文后：
   - 每个租户只能看到本租户 1 行；
   - 通知内容分别匹配合成值 `hello-a` / `hello-b`；
   - 跨租户直读为 0；
   - 跨租户 `UPDATE` / `DELETE` 的 `RETURNING` 影响行数为 0；
   - 跨租户伪造 organization 的 `INSERT` 被 RLS 拒绝。
5. 同一会话内用 `set_config('app.current_organization_id', '', false)` 清空上下文后，查询立即恢复 fail-closed。
6. `PGOPTIONS="-c app.current_role=super_admin"` 作为正向控制可看到 2 行，证明不是夹具本身只有单行。
7. `records` 审计表的跨租户读、改、写均被过滤或拒绝。
8. `sessions` 跨租户读/改/删影响为 0；伪造他租户 user/application 的插入被 `WITH CHECK` 拒绝。
9. `authorization_audit_records` 的策略为：

```text
tenant_isolation cmd=* using=guliangiam.is_super_admin()
```

非超级角色即使携带租户 GUC，计数仍为 0。

### 5.4 Go 原生 RLS / 事务证据

使用 owner DSN 与 `guliangiam_app` 非超级 RLS DSN 运行：

```bash
POSTGRES_TEST_DSN="$RLS_DSN" \
POSTGRES_DSN="$RLS_DSN" \
GIAM_TEST_PG_DSN="$RLS_DSN" \
GIAM_TEST_PG_RLS_DSN="$APP_ROLE_DSN" \
POSTGRES_RLS_TEST_DSN="$APP_ROLE_DSN" \
go test -tags=integration -count=1 -v ./internal/infra/postgres/uow
```

结果 `UOW_FULL_RC=0`，通过：

- `TestNestedTransactionQueryFailurePreservesOuterTransaction`
- `TestWithinTransactionPreservesPublicPool`
- `TestTenantFilterCrossScopesToSingleTenant`
- `TestSetTenantContextFailsClosedAndResetsPooledConnection`
  - missing tenant scope fail-closed；
  - tenant scope 仅在事务内有效；
  - rollback 不泄漏 tenant scope；
  - super admin 仍需显式 scope；
  - write policy 拒绝其他租户。
- `TestResolveBuiltInApplicationWithTenantScope`
- `TestNew`

另有 `TestUserContactVerification_RealRLS` 以真实 RLS 角色运行并 PASS，见 [06-go-rls-users-realrls.log](logs/06-go-rls-users-realrls.log)。

---

## 6. 集成测试、审计链与通知专项

### 6.1 18 个 PostgreSQL integration 包

仓库脚本 `scripts/dev/verify_postgres_runtime.sh` 为每个包含 `//go:build integration` 的包创建并保留独立数据库，每个库均重放 `db/postgresql/V*.sql` 与 `db/seeds/V1__guliangiam_seed_init.sql`。

执行结果：

```text
PASS: 每个包在独立数据库上通过（共 18 个包）
IT_RC=0
```

通过包列表见 [10-postgres-integration.log](logs/10-postgres-integration.log)。日志中的 `idx_groups_parent_id already exists, skipping` 是 V33 重放时的 NOTICE，未导致失败。

### 6.2 SM3 审计链真实 PG

在独立库 `guliangiam_chain_sm3_verify` 上运行 `TestAuditChainSM3Postgres`，5 个子测试全部 PASS：

- 完整 SM3 链写入与分页验证：4 行、`verified=4`、`page_size=2`；
- payload 篡改被定位到 `breakpoint_seq=2` 与具体 record ID；
- entry hash 篡改被定位到 `breakpoint_seq=3` 与具体 record ID；
- 同一链从 SM3 切换到 SHA-256 在切换 seq 被拒绝；
- 未知算法 `gost` 被 CHECK 约束 `ck_records_chain_algo` 拒绝，且不会静默回退 SHA-256。

### 6.3 audit-verify CLI

`TestVerifyChainIntegration` 在 `guliangiam_audit_verify` 上 PASS，退出码 0。

### 6.4 通知租约与死信

通过的关键用例：

- `TestMarkSuccessRejectsLostLease`
- `TestMarkRetryRejectsLostLease`
- `TestMarkDeadLetterCopiesOrganizationID`
- `TestMarkDeadLetterTargetsTenantVisibleTable`

同时：

- `go test ./internal/app/notifications`：ok；
- `go test ./internal/infra/postgres/notificationledger`：ok。

边界说明：该提交中未发现通知仓储包内由真实 PG DSN 门控的额外 integration 测试；上述租约/死信证据属于普通 Go/SQL 测试，不应表述为“通知仓储全链路真实 PG E2E 已覆盖”。死信表为 `guliangiam.outbox_dead_letters`。

---

## 7. 改动包 `-race` 结果（未全绿）

### 7.1 批量执行

本轮以 `43f4ec2..9c1bd876` 之间改动的 128 个唯一 Go 包目录为范围，执行：

```bash
go test -race -count=1 -timeout 20m <128 个 ./internal/... 与 ./cmd/... 包>
```

最终统计：

- 包目录：128；
- `ok`：125；
- FAIL 包：2；
- `[no test files]`：1；
- 批量日志中的 `WARNING: DATA RACE`：5 组；
- 脚本最终输出：`RACE_RC=1`。

失败包：

1. `github.com/guliangiam/guliangiam/internal/app/aigateway`
2. `github.com/guliangiam/guliangiam/internal/app/iga`

### 7.2 聚焦复跑

为避免只依据批量输出判断，另执行：

```bash
go test -race -count=1 -v ./internal/app/aigateway ./internal/app/iga
```

退出码仍为 1，完整输出见 [15-race-failed-packages-followup.log](logs/15-race-failed-packages-followup.log)。

#### `internal/app/aigateway`

失败测试：

- `TestHealthProbeWorker_Start_LogsNonCancelError`
- `TestHealthProbeWorker_Start_ContextCancelIsNotAnError`

Race 栈显示：

- worker goroutine 中 `slog.TextHandler` 向同一个 `bytes.Buffer` 写入日志；
- 测试主 goroutine 在 `assert.Eventually` 回调中调用 `bytes.Buffer.String()` 轮询断言；
- 两边没有互斥同步，race detector 报告并发 read/write。

相关测试代码位于克隆内：

- `internal/app/aigateway/health_probe_worker_exit_test.go:20-32`
- `internal/app/aigateway/health_probe_worker_exit_test.go:35-48`

这是测试日志 Buffer 的同步缺陷；栈中未显示生产业务对象的共享 map/slice 数据竞争。

#### `internal/app/iga`

失败测试：

- `TestExpireWorker_FailureIsRecordedAndRetried`

Race 栈显示：

- worker goroutine 调用 mock 的 `RecordLifecycleFailure` 写入 `failureCalls`（`internal/app/iga/worker_test.go:102`），并在 `RevokeJITArtifacts` 中读取 `revokeErr`（`worker_test.go:78`）；
- 测试主 goroutine 在 `worker_test.go:236` 读取 `repo.failureCalls`，并在 `worker_test.go:237` 写入 `repo.revokeErr`；
- worker 仍在后台运行，mock 字段没有 mutex/channel 同步。

这是测试 mock 与运行中 worker 之间的同步缺陷；现有证据不足以认定生产 worker 或数据库事务存在数据竞争。

### 7.3 判定

- **不能宣称本轮改动包 `-race` 全绿。**
- 但失败性质是 race detector 检出的测试夹具/断言共享状态问题，而不是跨租户 RLS 绕过、迁移失败或真实 PG 集成失败。
- 本轮任务是验证与报告，未获得修复授权，且克隆工作树必须保持干净，因此未修改测试代码。
- 建议下一轮修复方向：
  - aigateway：使用带 mutex 的线程安全 Buffer，或通过 channel/同步日志 handler 收集日志后再断言；
  - iga：为 mock 计数和 `revokeErr` 增加 mutex，或用 channel/启停同步确保 worker 停止后再修改字段、读取计数；
  - 修复后先复跑这两个包的 `-race`，再重跑 128 个改动包批量命令。

---

## 8. 启动四阶段场景

脚本 `scripts/dev/verify_startup_scenarios.sh` 编号为 3 个场景，但场景 1 包含 1a/1b，因此对应任务中的“四场景/四阶段”。

执行命令：

```bash
cd /home/trae/iam-launch-20261223/verify-final-type-safety/guliangiam
source ../pg.env

ALLOW_SCHEMA_RESET=1 \
DATABASE_URL="$STARTUP_DSN" \
APP_DATABASE_URL="$APP_DSN" \
MIGRATION_DATABASE_URL="$MIGRATOR_DSN" \
APP_DATABASE_ROLE="guliangiam" \
MIGRATION_DATABASE_ROLE="guliangiam_migrator" \
bash scripts/dev/verify_startup_scenarios.sh
```

结果：

```text
通过：三种启动场景全部通过
STARTUP_RC=0
```

关键证据：

1. **1a 空库裸启动必须拒绝且不偷跑迁移**
   - 初始表数 0；
   - 服务 exit=1；
   - 日志含 `schema is empty and AUTO_MIGRATE is not enabled`；
   - 开关 JSON 为 `migrate=false,migrate_source=default,seed=false,seed_source=default`；
   - 日志含 `database bootstrap skipped`；
   - 失败后表数仍为 0。

2. **1b 已初始化库裸启动跳过迁移/播种**
   - 先 `migrate up --seed` 到 `structure=35/data=2`；
   - healthz 返回 200；
   - 开关仍为 default false；
   - `database bootstrap skipped`；
   - 账本 `applied_at=2026-12-24 10:59:16.692814+08` 未变；
   - 组织数保持 1。

3. **场景 2：仅 `-migrate`**
   - 显式设置 `BOOTSTRAP_INTEGRITY_STRICT=false`，因为此阶段刻意只重放结构链、缺少数据链/管理员；
   - healthz=200；
   - 开关记录为 `migrate=true,migrate_source=flag,seed=false,seed_source=default`；
   - `database bootstrap finished`，`applied_now=35`；
   - 最终 `structure=35`、`data=0`、管理员数 0；
   - 日志含完整性检查显式跳过及 `BOOTSTRAP_INTEGRITY_STRICT=false`。

4. **场景 3：`-migrate -seed`**
   - healthz=200；
   - 开关记录为 `migrate=true,migrate_source=flag,seed=true,seed_source=flag`；
   - `applied_now=37`：表示一次启动应用 35 个结构版本和 2 个数据版本，不是 37 个结构版本；
   - 最终 `structure=35`、`data=2`；
   - 管理员数 1，用户名为 `admin`；
   - 脚本从 `internal/bootstrap/migrate.go` 解析开发哨兵 argon2id 哈希并与数据库哈希比对，结果匹配；报告和日志不输出口令或哈希；
   - `need_update_password=true`。

---

## 9. 收尾、提交与 Bundle

- 验证克隆 `guliangiam` 中没有源代码、迁移、夹具或脚本改动；所有辅助脚本和外部夹具均位于克隆的上级验证目录。
- 最终 `git status --porcelain` 为空，因此：
  - 未创建修复提交；
  - 未合并到本地 `develop`；
  - 未导出新的 bundle；
  - 原始 bundle `/home/trae/iam-launch-20261223/bundles/final-type-safety.bundle` 保持为本次代码来源。
- 报告与证据复制到当前工作区：
  - `/workspace/guliangiam-frykp2nl/artifacts/pg18-runtime-verification/`
- 该工作区是另一个仓库；本次仅新增验证交付物，未提交 Git。

---

## 10. 未验证边界与下一轮建议

1. **数据库方言边界**：本轮只验证真实 PostgreSQL 18.7；未运行 MySQL、GaussDB/openGauss、KingbaseES 实机兼容验证。
2. **Race 覆盖边界**：128 个改动包的 `-race` 批量运行未带 `-tags=integration`，未设置 DB DSN；真实 PG integration 包是在非 `-race` 模式下按仓库脚本运行。若要求“集成测试也在 race detector 下运行”，需要另建隔离库并串行执行，避免多个包并行重放/截断同一数据库。
3. **通知链路边界**：已覆盖租约、死信和通知应用/账本包的普通测试，但没有额外的真实 PG 通知仓储端到端集成测试。
4. **隔离库保留**：23 个 `guliangiam*verify` 数据库和角色仍保留在本地 PG18 集群供复查；未执行删除。
5. **建议下一轮**：
   - 修复上述两个测试文件的同步问题后重跑 `-race`；
   - 如团队要求 race+integration 合并证据，使用全新隔离 DSN、`-p=1` 串行执行；
   - 若要关闭数据库方言相关开放项，应按 `contracts/registries/open-items.yaml` 的 close condition 另补对应实机证据，不能用本次 PG18 结果替代。
