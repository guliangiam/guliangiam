---
doc_id: GL-IAM-DBD-006
title: 持久层与迁移差距登记册：分类、影响面、OPEN 映射与复验方式
version: 1.4.0
status: draft
owner: DBA/架构
approver: null
baseline: e62079af
upstream:
- GL-IAM-DBD-001
- GL-IAM-DBD-005
downstream:
- GL-IAM-DBD-007
- GL-IAM-DES-012
related:
- docs/database/db-takeover-plan.md
- docs/database/physical-model.md
- docs/database/persistence-portability.md
- docs/design/refactor/blueprint.md
- docs/design/refactor/roadmap.md
- contracts/registries/open-items.yaml
- contracts/registries/state-machines.yaml
- contracts/schema
- internal/infra/postgres/querykit
- internal/platform/db/plan.go
- cmd/migrate
classification: internal
---

# 持久层与迁移差距登记册：分类、影响面、OPEN 映射与复验方式

| 版本 | 日期 | 编制/修改角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.0.0 | 2026-12-19 | 全栈工程（数据库与持久层阶段） | 建立 165 表/2174 列/326 索引/267 外键/123 CHECK 的现状盘点，登记 DBP-01～DBP-12 差距，交付 querykit、V33 外键支撑索引与 `migrate plan/verify` | 待评审 |
| 1.1.0 | 2026-12-19 | 全栈工程（全量重构与标准化阶段） | 收口 iga/workload/users/webhookevents 的动态 SQL 点；querykit 增补 `Page.WithOffset`；列名校验覆盖 querykit 声明；登记 DBP-14 与剩余动态点清单 | 待评审 |
| 1.2.0 | 2026-12-19 | 数据库工程师（DBA） | 文档由 `persistence-standardization.md` 更名为 `gap-register.md`，归口为「差距分类 → 影响面 → OPEN 映射 → 复验方式」；front matter 与版本表统一到 1.2.0（此前 front matter 与表均为 1.1.0，不存在 1.2.0 行）；按 `0104e13` 实测校正数字（声明文件 14、拼接点 37、126 个枚举列中 62 列缺 CHECK）；状态一律回指 `open-items.yaml`，本表不再维护独立状态列。原 `persistence-standardization.md` 的 1.2.0 收口记录（35 处动态 SQL 收口、querykit 扩展、MySQL 统一适配层迁移 3 包、残留允许清单门禁、DBP-15/16 登记）并入本行；旧文件已删除，不存在同号两义 | 待评审 |
| 1.2.1 | 2026-12-19 | 数据库工程师（DBA） | 架构师批准新增 OPEN-API-122～125，E 类四处「无 OPEN」差距补齐编号并建立双向锚点（OPEN ⇄ DBD-006）；不改状态判定 | 待评审 |
| 1.2.2 | 2026-12-19 | 数据库工程师（DBA） | OPEN-API-123 修复并关闭：Schema 一致性门禁失败时输出诊断分类与定位行，E 类对应行更新为已修复口径 | 待评审 |
| 1.2.3 | 2026-12-19 | 数据库工程师（DBA） | OPEN-API-122 按架构裁决改为「V1 不可回滚 + 命名漂移」：ADR-022 决策 8 落地，回滚门禁与迁移门禁的 V1 forward-only 语义对齐，E 类行同步 | 待评审 |
| 1.2.4 | 2026-12-19 | 文档工程师 | front matter `downstream` 补 DBD-007，闭合接管计划的上游引用；无正文语义变更 | 待评审 |
| 1.3.0 | 2026-12-19 | 数据库工程师（DBA） | 只读复核 `0104e13..be8bde2`（5 个功能提交 + artifacts）：DBP-02 闭合（postgres 扫描口径动态 SQL 点 0，新增 `check-dynamic-sql-allowlist.py` 双向门禁）、DBP-14 闭合、DBP-11 采用受控表达式路线且 workload 落地、新增 DBP-15（MySQL 79 包，3 已迁移）与 DBP-16（dialect 标识符守卫缺失）；结构数值与迁移版本未变 | 待评审 |
| 1.4.0 | 2026-12-20 | 数据库工程师（DBA） | 新增 DBP-17（Casbin 历史错位 `p` 行数据缺口）并回指 `OPEN-API-126`：A+B+C+D 已在真实库闭环（干净库 0 行、注入 2 行→API 重存→`--repair` 归零→`Enforce` allow/deny→exit 0；`shifted_ptype` 指标累加并经删行停止；证据归档 `.trae/documents/openapi-126-audit-2026-12-20.{txt,json}` 与修复前备份 `.sql`）；状态以 `open-items.yaml` 为准，已由 open 置 closed | 待评审 |

## 1. 定位与状态源

本文件是持久层与迁移类差距的**归口登记册**：只回答「差什么、影响谁、挂在哪个开放项、怎么复验」。它不复制字段清单、不复制路由或错误码，也不判定开放项状态。

三条硬约束：

1. **状态唯一源**：任何差距的 open/closed 只在 `contracts/registries/open-items.yaml` 中记录，且只有满足 `close_condition` 的证据才能关闭（AGENTS §2 不变量 9）。本文件不设状态列，避免出现第二套状态清单。
2. **结构唯一源**：表、列、索引、约束、外键、RLS 以 `contracts/schema/*.yaml` 为准，逐字段明细以 `docs/generated/database/*.md` 为准。
3. **证据分级**：`[代码事实]`、`[契约事实]`、`[实测证据]`、`[待确认]` 含义见 DBD-001 §证据标签与基线。历史实测不等于本轮复跑。

与相邻文档的分工：DBD-004 说明物理结构与索引/迁移如何组织，DBD-005 说明仓储、方言与错误映射的运行期边界，DBD-007 说明文件所有权、交接点与验收排期，本文件只登记差距与复验入口。

> 编号说明：DBP 编号是持久层差距的内部序号，不替代 OPEN 编号。未映射到 OPEN 的 DBP 项不代表已闭合，只表示尚未登记为开放项；纳入 `open-items.yaml` 需单独批准。2026-12-19 架构师批准新增 122–125，E 类四项迁移与验证基础设施差距已建立 OPEN ⇄ 本册双向锚点。

## 2. 现状基线（`be8bde2` 复核；结构数值与 `0104e13` 相同）

统计口径：读取 `contracts/schema/*.yaml`（14 个文件，其中 13 个含表定义；`00_infra.yaml` 只含扩展/函数/触发器/角色），逐表累加 `columns`、`indexes`、`fk_constraints`、`constraints[type=check]`。`0104e13..be8bde2` 未改动 `contracts/schema` 与 `db/`，故下表结构数值不变。

| 维度 | 数值 | 备注 |
|---|---|---|
| 表 | 165 | 分区表 0；按域最大为 `20_identity` 36、`80_governance` 36 |
| 列 | 2174 | 不含隐式列推导部分 |
| 声明索引 | 326（唯一索引 5） | 其中本阶段新增 68 个外键支撑索引 |
| 唯一约束 | 105 | 与唯一索引分列统计，勿混用 |
| 外键 | 267 | 外键支撑索引缺失 0 列 |
| CHECK | 123 | 覆盖 64 个枚举语义列 |
| 租户分类 | direct 116 / indirect 38 / self_scoped 1 / platform_scoped 5 / global 5 | `check-tenant-isolation.py` |
| 结构迁移 | V1–V33（33 个前向） | 回滚 32 个，缺 V1；账本 35 单元 |
| 枚举语义 VARCHAR 列 | 126 | 64 列已有闭集 `IN (...)`，62 列无 CHECK |
| 含 `deleted_at` 表 | 20 | 软删除未全表落地 |

[契约事实] + [实测证据]

## 3. 差距分类与归口

六类：A 查询与分页、B 写入与错误映射、C 标识符与列名安全、D 结构与完整性、E 迁移与发布、F 方言与镜像。

### 3.1 A 查询与分页

| DBP | 差距 | 影响面 | 对应 OPEN | 复验方式 |
|---|---|---|---|---|
| DBP-01 | 列表 SELECT 与 COUNT 的 WHERE 谓词两处维护，改一处漏另一处会让 total 与页内数据不一致 | 全部列表端点；`be8bde2` 已收敛 metering/actions/iga/risk/workload（含 workload 投影），users 列表与 MySQL 镜像未收敛（后者见 DBP-15） | OPEN-API-89（列表分页契约与 OFFSET 边界） | `python3 scripts/check-sql-columns.py`（当前比对 33 对 list/COUNT） |
| DBP-02 | LIMIT/OFFSET 与 SQL 片段曾用 `fmt.Sprintf` 拼装，基线 `0104e13` 为 37 处 / 15 文件 | 分页上限与片段可读性；SQL 注入防护依赖各仓储自觉 | —（无 OPEN；`be8bde2` 已闭合，改由白名单门禁双向校验） | `python3 scripts/check-dynamic-sql-allowlist.py`（未登记即失败、条目过期也失败）、`python3 scripts/check-sql-args.py`、`bash scripts/check-sql-portability.sh`；`be8bde2` 实测 postgres 仅剩 5 处 `fmt.Sprintf`，均为注释或 `"%d days"` 参数值，非 SQL 构造 |
| DBP-08 | 仓储侧未统一 clamp `pageSize`，与 HTTP 上限可能不一致 | 全部分页端点 | —（无 OPEN） | `go test ./internal/infra/postgres/querykit/`（`Page` clamp 用例） |
| DBP-09 | 仅按 `occurred_at`/`period`/`updated_at` 排序时，同值行跨页可能重复或遗漏 | 审计、计量、事件类列表 | OPEN-API-89（该处已记录排序含 `id` tiebreaker） | 仓储列表单测；`repository_list_querykit_test.go` |

### 3.2 B 写入与错误映射

| DBP | 差距 | 影响面 | 对应 OPEN | 复验方式 |
|---|---|---|---|---|
| DBP-03 | 批量写入曾逐条往返 | Outbox `EnqueueBatch`、`metering.IngestBatch` | —（无 OPEN） | `go test ./internal/infra/postgres/querykit/`（`BulkInsert` 分块/冲突策略） |
| DBP-07 | 写错误映射不一致，唯一/外键/CHECK 违反可能落到 500 | 全仓 102 仓储 / 361 写函数；基线 266 条、当前 new 43 / fixed 30 | —（无 OPEN；报告型门禁） | `python3 scripts/check-db-error-mapping.py` |
| DBP-10 | 单行 CRUD 各写各的，缺统一入口 | 存量仓储 | —（无 OPEN） | `querykit.Insert/Update/Delete/Get` 单测；空谓词拒绝用例 |

### 3.3 C 标识符与列名安全

| DBP | 差距 | 影响面 | 对应 OPEN | 复验方式 |
|---|---|---|---|---|
| DBP-06 | 标识符校验曾分散（syncer 自带正则、仓储直接拼表名/列名） | 动态表名/列名的少数位置（syncer） | —（无 OPEN） | `python3 scripts/check-sql-location.py`（`app/domain/platform/transport` 无 SQL 字面量，2 条白名单） |
| DBP-14 | 列名从 SQL 字面量变成 `MustCols("...")` 声明后，若门禁不解析 querykit 就等于静默放弃列名校验 | 已迁移仓储的可维护性 | —（无 OPEN；`be8bde2` 已闭合） | `python3 scripts/check-sql-columns.py`（querykit 段：`MustTable` 校验表、`Query`/`BulkSpec` 成对列归属、未配对列清单；负向样本已验证会失败） |
| DBP-16 | `internal/infra/dialect` 的 `QuoteIdentifier` 不做标识符校验，`Upsert/UpsertClause` 直接插值列名（`dialect/postgres.go`、`dialect/mysql.go`） | 方言 DSL 的全部 upsert 调用点；当前入参为编译期字面量，但 DSL 自身缺运行时守卫 | —（无 OPEN；暂由 `contracts/security/sql-injection-registry.json` 的 `residual_dynamic_sql` 登记 reason/evidence） | `python3 scripts/check-dynamic-sql-allowlist.py`（残留点必须登记且不可过期）；后续改为可返回错误的构造器 |
| DBP-17 | 历史 Enforcer 策略写入把 ptype 当作规则首列，`casbin_rules` 中残留 `v0='p'` 错位行；API 按修复后形状无法精确删除 | 各环境 `casbin_rules` 中历史上经 `POST /api/v1/enforcers/{id}/policies` 写入的策略；错位行不可匹配、持续占用策略空间并可能掩盖真实授权缺口 | OPEN-API-126（已关闭：A+B+C+D 真实库闭环 + 脚本合入） | `python3 check-casbin-misaligned-policies.py`（默认只读；`--repair` 三重约束；`--restore-from`；库名守卫）；证据 `.trae/documents/openapi-126-audit-2026-12-20.{txt,json}`；指标 `shifted_ptype`（PG/MySQL） |

### 3.4 D 结构与完整性

| DBP | 差距 | 影响面 | 对应 OPEN | 复验方式 |
|---|---|---|---|---|
| DBP-04 | 外键列缺支撑索引时，父行删除/更新会全表扫描子表 | 267 个物理外键；V33 已补 68 个 | OPEN-API-30（close_condition 要求 `pending_physical_fks` 为空，已满足） | `python3 scripts/check-fk-coverage.py`、`python3 scripts/check-redundant-index.py` |
| DBP-13 | 枚举语义列只有 VARCHAR 长度约束：126 列中 62 列无 CHECK 闭集（`20_identity` 22、`80_governance` 14、`30_authz` 7、`70_commerce` 5、`10_tenant` 4、`40_session` 3、`50_protocol` 3、`75_ai_gateway` 3、`82_support` 1） | 应用闭集与库内数据可漂移；脏值可写库 | OPEN-API-92（`users.user_type` 无闭集，为已登记实例）；其余 61 列尚未逐条登记 | `python3 scripts/check-enums.py`；按 `state-machines.yaml` 逐域核对；真实库需验证既有数据 |
| DBP-11 | 列表投影含 `COALESCE(...)` 或联表，白名单列模型无法表达 | `be8bde2`：决策为受控表达式路线，querykit 增 `SelectItem`/`Expr`/`Literal`/`Join`/`Ref`，workload 三个读模型已迁移；**users 未迁移**（users 包仍有 28 处 `COALESCE`、38 处 `LEFT JOIN` 文本），决策为视图化（`v_user_list`），前置是 `gen_schema.py` 支持视图——当前生成器无 `CREATE VIEW` 能力 | —（无 OPEN；users 视图化依赖生成器能力，需架构裁决是否立项） | workload 仓储单测 + `check-sql-columns.py` 的 33 对谓词比对；users 待视图化后纳入 |

结构类差距（非 DBP 序号，DBA 复核补充）：

| 差距 | 影响面 | 对应 OPEN | 复验方式 |
|---|---|---|---|
| 同一组织内手机号无唯一约束，共享号码可影响账号恢复与第二因素 | `user_profiles` 联系方式 | OPEN-API-116 | 真实 PG/MySQL HTTP 攻击链用例 |
| 邮箱大小写无关唯一锚点依赖存量重复盘点，重复数据会让 V31 建索引失败并整笔回滚 | `user_profiles` 唯一索引、V31 | OPEN-API-109 | `scripts/dev/precheck_email_uniqueness.sh` + 真实库升级/回滚 |
| `casbin_rules` 无 `organization` 列，被登记为 global 表 | 授权策略读写路径 | OPEN-API-44（close_condition 要求全部入口先做归属裁决） | `python3 scripts/check-tenant-isolation.py`、PG/MySQL 仓储归属用例 |
| 分区表声明为 0，时间分区仍在设计态 | 审计、计量、事件类大表 | OPEN-API-40（close_condition 要求 ADR-011 出口条件逐表取证） | 容量探测、`EXPLAIN`、归档演练 |

### 3.5 E 迁移与发布

| 差距 | 影响面 | 对应 OPEN | 复验方式 |
|---|---|---|---|
| DBP-05 迁移只能 `up`，缺应用前预检与账本对账 | 发布前置 | OPEN-API-57（发布前置：首版基线归档、生产回滚演练签署） | `go run ./cmd/migrate verify`、`go run ./cmd/migrate plan` |
| DBP-12 迁移重放、锁等待、并发与执行计划未在真实库验证 | 全部结构迁移；V33 的 68 个索引 | OPEN-API-57 | 见 §4「需真实 PostgreSQL 隔离库」组；接管排期与验证项编号见 DBD-007 §6 |
| V1 基线不回滚（ADR-022 决策 8）：`db/rollback` 无 V1 down，回滚由备份/PITR 重建；残留缺口是生成器 `__down.sql` 与门禁 `.down.sql` 的命名漂移 | 回滚能力语义与产物路径一致性 | OPEN-API-122 | `bash scripts/dev/check-rollback-independence.sh`（V1 输出 forward-only PASS）、`bash scripts/check-migrations.sh`、`python3 scripts/test_check_migrations.py` |
| `gen_schema.py --check` 依赖 `web/node_modules/.bin/oxfmt` | 四方言 DDL 零差异判定 | OPEN-API-124 | `pnpm --dir web install` 后运行 `bash scripts/check-schema-consistency.sh` |
| `check-schema-consistency.sh` 曾在 `set -euo pipefail` 下静默失败（命令替换触发 errexit，FAIL 分支不可达） | 门禁可诊断性 | OPEN-API-123 | 已修复：失败输出先分类（依赖缺失/产物漂移/异常退出/无输出）再给定位行；注入四类故障均非零退出且命中分类，正常路径仍 PASS；复跑 `bash scripts/check-schema-consistency.sh` |
| PG 依赖集成测试未统一 build tag（`internal/infra/postgres/otel_instrumented_test.go` 无 `integration` tag） | 无库环境 `go test ./...` 必红 4 项 | OPEN-API-125 | `go test ./internal/infra/postgres/...` 输出 |

### 3.6 F 方言与镜像

| 差距 | 影响面 | 对应 OPEN | 复验方式 |
|---|---|---|---|
| DBP-15 MySQL 镜像 79 个包各自维护 SQL 常量，未接入统一持久层 | 双持久层长期分叉；MySQL 侧批量 IN/死信 SQL 曾出现参数份数错配 | OPEN-API-105、OPEN-API-106 | `be8bde2` 已建 `internal/infra/mysql/querykit`（复用 `Filter`/`Query`/`Page`/`Window`/`Stmt` 模型 + MySQL formatter + `database/sql` 执行器），迁移 groups/users/applications 3 个包，**76 个包待迁移**；复验 `python3 scripts/check-sql-columns.py`、`MYSQL_DSN=... bash scripts/dev/verify_mysql_runtime.sh` |
| GaussDB/openGauss、KingbaseES 属于 PG 复用部分适配，无目标实例应用闭环 | 国产库支持承诺 | OPEN-API-112 | 精确版本隔离实例；不得由 DDL 可生成推断可用 |
| V33 索引均为非并发建索引，生产窗口可能长时间阻塞写 | 升级窗口 | —（无 OPEN） | `go run ./cmd/migrate plan`（标 `SHARE`）；真实库测量后决定是否引入 `CONCURRENTLY` |

## 4. 复验方式

按依赖分组。前两组可在无数据库环境执行；后两组必须在隔离实例上执行，且 `POSTGRES_TEST_DSN` 指向新建隔离库、多包共享 DSN 时用 `-p=1` 串行。

**无外部依赖**

```bash
go build ./... && go vet ./...
go test ./internal/infra/postgres/querykit/ ./internal/platform/db/
go run ./cmd/migrate verify && go run ./cmd/migrate plan
bash scripts/check-migrations.sh
bash scripts/check-db-conventions.sh && bash scripts/check-schema.sh && bash scripts/check-rls.sh
bash scripts/check-sql-portability.sh
python3 scripts/check-sql-columns.py && python3 scripts/check-sql-args.py && python3 scripts/check-sql-location.py
python3 scripts/check-dynamic-sql-allowlist.py
python3 scripts/check-fk-coverage.py && python3 scripts/check-redundant-index.py
python3 scripts/check-schema-parity.py && python3 scripts/check-schema-defaults.py
python3 scripts/check-tenant-isolation.py && python3 scripts/check-rls-policy-content.py
python3 scripts/check-enums.py && python3 scripts/check-db-error-mapping.py
python3 scripts/check-schema-evolution-audit.py && python3 scripts/check-lifecycle-coverage.py
python3 scripts/gen_database_dictionary.py --check
```

**需 `pnpm --dir web install`**

```bash
python3 scripts/gen_schema.py --dialect postgresql --check   # 及 mysql / gaussdb / kingbasees
bash scripts/check-schema-consistency.sh
bash scripts/check-generated-zero-diff.sh
```

**需真实 PostgreSQL 隔离库**

```bash
ALLOW_SCHEMA_RESET=1 BOOTSTRAP_ADMIN_PASSWORD='<临时口令>' DATABASE_URL='postgres://<super>@<隔离库>' \
  bash scripts/dev/validate_schema_replay.sh
bash scripts/dev/verify_startup_scenarios.sh
bash scripts/dev/check-rollback-independence.sh
POSTGRES_TEST_DSN='<隔离库>' go test -p=1 ./internal/infra/postgres/...
python3 scripts/check-schema-vs-db.py --dsn '<隔离库>'
SQL_CHECK_DSN='<隔离库>' python3 scripts/check-sql-runtime.py
```

**需 MySQL 8.4 隔离库**

```bash
MYSQL_DSN='<verify 库>' bash scripts/dev/verify_mysql_runtime.sh
ALLOW_MYSQL_SCHEMA_RESET=1 MYSQL_HOST=... MYSQL_DATABASE='<库名含 _test>' bash scripts/dev/replay_mysql_schema.sh
```

## 5. 未验证边界

| 边界 | 分类 | 复验入口 |
|---|---|---|
| V1→V33 真实重放幂等、回滚独立性、锁等待、执行计划 | 环境阻塞（无 PG/Docker） | §4 第三组 |
| 四方言 DDL 零差异 | 环境阻塞（缺 oxfmt） | §4 第二组 |
| 68 个新索引的建索引耗时与使用率 | 需真实数据量与稳定运行窗口 | `pg_stat_user_indexes`、`pg_stat_progress_create_index` |
| MySQL 全路由与 Outbox 故障注入 | 环境阻塞（无 MySQL 8.4） | §4 第四组 |
| GaussDB/openGauss、KingbaseES 真实兼容 | 产品与外部实例阻塞 | OPEN-API-112 条件 |
| 62 个枚举列的权威值集 | 契约前置：须先冻结 `state-machines.yaml` 各域值集 | 逐域核对后生成 CHECK |
| `users` 列表视图化（DBP-11 决策）依赖 `gen_schema.py` 支持视图 | 生成器能力缺失（当前无 `CREATE VIEW` 生成） | 先扩展声明式 Schema 与生成器（含 V34 及回滚），再迁移 users 读模型 |
| MySQL 76 个镜像包未接入 `mysql/querykit`（DBP-15） | 存量迁移未完成 | 按 DBD-006 §7 配方逐包迁移；`verify_mysql_runtime.sh` 需 MySQL 8.4 隔离库 |

## 6. 维护约定

1. 新增差距先判定归类（A–F），再确认是否已有 OPEN；无 OPEN 的差距只能作为「未登记差距」存在，不得据此声称闭合。
2. 关闭差距必须改 `open-items.yaml` 并附 `close_condition` 证据，本文件只更新映射与复验命令。
3. 结构与迁移数字只在真实复跑后更新，并标注基线与命令；不得沿用历史报告数字。
4. 文件名与 ID 解耦：本文件更名不改变 `GL-IAM-DBD-006`，导航入口见 DBD-001。

| 版本 | 日期 | 说明 |
|---|---|---|
| 1.0.0 | 2026-12-19 | 首版：现状盘点、DBP-01～12、querykit、V33 与验证记录 |
| 1.1.0 | 2026-12-19 | 全量重构阶段：iga 四个列表、webhookevents 批量写入、workload/users 分页收口；新增 DBP-14 |
| 1.2.0 | 2026-12-19 | 更名 `gap-register.md` 并按「分类 → 影响面 → OPEN → 复验」重组；统一版本号；状态回指 `open-items.yaml` |
| 1.2.1 | 2026-12-19 | E 类四处无 OPEN 差距映射 OPEN-API-122～125，形成双向锚点 |
| 1.2.2 | 2026-12-19 | OPEN-API-123 修复并关闭（门禁失败诊断） |
| 1.2.3 | 2026-12-19 | OPEN-API-122 归口为 V1 forward-only 决策 + 命名漂移残留 |
| 1.2.4 | 2026-12-19 | front matter `downstream` 补 DBD-007，闭合接管计划上游引用 |
