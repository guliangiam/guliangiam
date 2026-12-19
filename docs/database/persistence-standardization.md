---
doc_id: GL-IAM-DBD-006
title: 持久层标准化与迁移预检：差距清单、querykit 与外键支撑索引
version: 1.1.0
status: draft
owner: DBA/架构
approver: null
baseline: c2bd02f
upstream:
- GL-IAM-DBD-001
- GL-IAM-DBD-005
downstream:
- GL-IAM-DES-012
related:
- docs/design/refactor/blueprint.md
- docs/design/refactor/roadmap.md
- docs/database/physical-model.md
- docs/database/persistence-portability.md
- internal/infra/postgres/querykit
- internal/platform/db/plan.go
- cmd/migrate
- contracts/security/sql-injection-registry.json
classification: internal
---

# 持久层标准化与迁移预检：差距清单、querykit 与外键支撑索引

| 版本 | 日期 | 编制/修改角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.0.0 | 2026-12-19 | 全栈工程（数据库与持久层阶段） | 建立 165 表/2174 列/326 索引/267 外键/123 CHECK 的现状盘点，登记 DBP-01～DBP-12 差距，交付 querykit、V33 外键支撑索引与 `migrate plan/verify` | 待评审 |
| 1.1.0 | 2026-12-19 | 全栈工程（全量重构与标准化阶段） | 收口 iga/workload/users/webhookevents 的动态 SQL 点；querykit 增补 `Page.WithOffset`；列名校验覆盖 querykit 声明；登记 DBP-14 与剩余动态点清单 | 待评审 |
| 1.2.0 | 2026-12-19 | 全栈工程（数据库与持久层阶段） | 收口 `internal/infra/postgres` 剩余 35 处动态 SQL（迁移 33 处、删除死代码 2 处）；querykit 增补 `Formatter`/`Stmt`/`Window`/`InList`/`SelectItem`/`Expr`/`Join`；DBP-11 采用受控表达式路线在 workload 落地；MySQL 镜像建立统一执行适配层并迁移 3 个包；新增 `check-dynamic-sql-allowlist.py` 门禁与 2 条残留点登记；登记 DBP-15/DBP-16 | 待评审 |

## 1. 范围与证据口径

本文件回答三件事：现状与目标态之间差什么、本阶段改了什么、哪些结论仍未验证。字段级明细不在本文复制，以 `contracts/schema/*.yaml` 与 `docs/generated/database/*.md` 为准。

- `[代码事实]`：当前工作树可定位的实现。
- `[契约事实]`：声明式 Schema 或注册表中的声明。
- `[实测证据]`：本轮真实执行过的命令及结果。
- `[待确认]`：需要隔离 PostgreSQL 实例或 DBA 裁决才能给出的结论。

本阶段在 `feature/db-persistence-standardization` 分支执行，基线为 `feature/refactor-design-blueprint` 的 `c2bd02f`（DES-010/011/012 交付）。环境无 Docker、无 PostgreSQL 服务端，因此**未执行**真实迁移重放、锁等待测量和集成测试；相关结论一律标 `[待确认]`，不以静态检查代替。

## 2. 现状盘点

| 维度 | 数值 | 事实源 |
|---|---|---|
| 表 | 165 | `contracts/schema/*.yaml`（12 个声明文件）[契约事实] |
| 列 | 2174 | 同上，不含 `created_at/updated_at/deleted_at/revision` 等隐式列 |
| 声明索引 | 258 → **326** | 本阶段新增 68 个外键支撑索引 |
| 外键 | 267 | `fk_constraints` |
| CHECK | 123 | `constraints[type=check]` |
| 结构迁移 | V1–V32 → **V33** | `internal/bootstrap/migrate.go`、`db/postgresql/` |
| 数据迁移 | 种子 V1 + 冻结的 data-enrich V2 | 同上；V2 不可再编辑（AGENTS §2 不变量 6） |

数据访问层的既有构件：

| 构件 | 作用 | 本阶段判断 |
|---|---|---|
| `postgres/shared.DBTX` | 池与事务的统一读写接口 | 保留；querykit 的 `Querier/Execer` 与其结构兼容 |
| `shared.AppendParamCondition` | 追加 `AND col = $N` | 保留签名（actions/iga 仍用），内部改由 `querykit.Col` + formatter 生成序号 |
| `shared.ApplyCursorPagination` | 游标分页片段 | 无调用方，已删除（同时移除 3 处动态 SQL 点） |
| `shared.BatchInsert` | 反射式批量插入 | 无调用方，已删除；批量写入统一 `querykit.BulkInsert` |
| `shared.PageOffset` | 计算 offset，不做上限 clamp | 由 `querykit.Page` 统一 clamp（复用 `platform/pagination`） |
| `shared.BatchInsert` | 带 `ON CONFLICT` 的批量插入 | 保留给未迁移仓储；querykit.BulkInsert 提供分块与冲突策略 |
| `platform/sorting` + `platform/sqlguard` | 排序白名单与 SQL 片段校验 | querykit 直接复用，不另造一套 |
| `postgres/pgerror` | SQLSTATE → 平台错误码 | querykit 写入/读取错误统一经它映射 |

## 3. 差距清单

状态取值：`已闭合`（本阶段有代码与门禁证据）、`部分`（有试点与统一入口，存量未迁移）、`未闭合`（需要真实库或后续阶段）。

| ID | 差距 | 证据 | 处置 | 状态 |
|---|---|---|---|---|
| DBP-01 | 列表 SELECT 与 COUNT 的 WHERE 谓词双写，改动一处漏另一处会导致 total 与页不一致 | `metering/repository.go`、`actions/repository.go` 迁移前各自拼接 count 与 select | `querykit.Filter` 单一值编译，`Query.SelectSQL/CountSQL` 共用 | 部分（metering/actions/iga/risk/workload 已迁移；users 列表与 MySQL 镜像未迁移，见 DBP-15） |
| DBP-02 | LIMIT/OFFSET 以 `fmt.Sprintf` 拼字面量，分页上限由各仓储自行决定 | 迁移前 metering/actions/iga/workload 共 39 处动态 SQL 点；本阶段起点 `internal/infra/postgres` 15 个文件 35 处 | `querykit.Page`/`Window` 绑定占位符；scim/groups/risk/regions/providers/pii/cryptopayload/rebac/users 全部改由 querykit 装配 | 已闭合（`internal/infra/postgres` 扫描口径下动态 SQL 点 = 0；方言 DSL 2 处登记为残留，见 DBP-16） |
| DBP-03 | 批量写入逐条往返（Outbox 批量、计量批次） | `outbox.EnqueueBatch`、`metering.IngestBatch` | `querykit.BulkInsert` 分块 500 行、冲突策略显式 | 已闭合（两处试点） |
| DBP-04 | 外键列缺少支撑索引：父行删除/更新需全表扫描子表 | 68 列在 `contracts/schema` 中无以其开头的索引 | V33 补 68 个单列索引；`check-fk-coverage.py` 扩为强制 | 已闭合（结构声明与门禁）；真实库执行 `[待确认]` |
| DBP-05 | 迁移只能 `up`，缺少应用前预检与账本对账 | 迁移前无 plan/verify 命令 | `db.Plan/VerifyLedger/Pending` + `cmd/migrate plan|verify` | 已闭合（离线部分） |
| DBP-06 | 标识符校验分散：`syncer` 自带正则，仓储直接拼表名/列名 | `syncer/database_syncer.go` 旧 `validIdentifier` | `querykit.Table/Column/Ident` 统一校验；syncer 接入 | 已闭合（本阶段触点） |
| DBP-07 | 写错误映射不一致：唯一/外键/CHECK 违反可能落到 500 | 各仓储自行 `return err` | `querykit` 写入与读取统一经 `pgerror.Map` | 已闭合（querykit 路径） |
| DBP-08 | 仓储侧未 clamp pageSize，与 HTTP 层上限可能不一致 | metering/actions 直接用 `q.PageSize` | `querykit.Page` | 已闭合（metering/actions/iga/workload/users） |
| DBP-09 | 仅按 `occurred_at`/`period`/`updated_at` 排序，同值行跨页可能重复或遗漏 | 迁移前 ORDER BY 无唯一 tiebreaker | 迁移后的列表追加 `id ASC`；`ListSpec` 文档化该要求 | 已闭合（metering/actions/iga/workload/webhookevents；users 排序白名单原本已带 `id` 兜底） |
| DBP-10 | 缺少统一 CRUD 抽象，单行写各写各的 | 无共享 Insert/Update/Delete | `querykit.Insert/Update/Delete/Get`；拒绝空谓词全表写 | 已闭合（抽象可用，存量未迁移） |
| DBP-11 | 列表投影含表达式（`COALESCE(...)`）或联表，白名单列模型无法表达 | `workload/repository.go`、`users/repository_list.go`（5 个 LEFT JOIN + 58 个 COALESCE） | 决策：**受控表达式路线**。querykit 增 `SelectItem`/`Expr`（COALESCE、`::text`、`lower()`）与 `Literal` 闭集、`Join`/`Ref` 联表；workload 三个读模型已迁移 | 部分（workload 已闭合；users 5 表联表未迁移，见 DBP-15 的 why 说明） |
| DBP-12 | 迁移重放、锁等待、并发与真实执行计划未验证 | 环境无 Docker/PostgreSQL | 提供 `migrate plan/verify` 与离线重放清单，交隔离库执行 | 未闭合（外部环境阻塞） |
| DBP-13 | 126 个枚举语义列（`status`/`*_type`/`kind`/`mode`/`state`）只有 VARCHAR 长度约束，数据库侧无 CHECK 闭集，与应用闭集可能漂移 | 声明扫描：CHECK 表达式未引用该列 | 不批量补 CHECK：需先冻结合法值并清洗历史数据，按 `contracts/registries/state-machines.yaml` 逐域生成 | 未闭合 |
| DBP-15 | MySQL 镜像 79 个包各自维护 SQL 常量，未接入统一持久层 | `internal/infra/mysql/*/sql.go` 的 `queryXxx` 常量与手写 `LIMIT ? OFFSET ?` 拼接 | 新增 `internal/infra/mysql/querykit`（复用语句模型 + `database/sql` 执行器）；已迁移 `groups`、`users`、`applications` 三个包的分页/IN 装配 | 部分（76 个包待迁移；配方见 §7） |
| DBP-16 | `internal/infra/dialect` 的 `QuoteIdentifier` 不做标识符校验，`Upsert/UpsertClause` 直接插值列名 | `dialect/postgres.go:65`、`dialect/mysql.go:76`（残留动态 SQL 点） | 暂登记 `contracts/security/sql-injection-registry.json` 的 `residual_dynamic_sql`，说明入参为调用方字面量常量 | 未闭合（后续改为可返回错误的构造器） |
| DBP-14 | 迁移到 querykit 后，列名从 SQL 字面量变成 `MustCols("...")` 声明，`check-sql-columns.py` 扫不到，等于静默放弃列名校验 | 迁移前 metering/actions 的 `MustCols` 未被任何门禁解析 | `check-sql-columns.py` 新增 querykit 段：`MustTable` 校验表存在，`Query`/`BulkSpec` 成对列校验归属，未配对列校验存在于 schema；负向样本已验证会失败 | 已闭合 |

## 4. querykit 设计要点

包路径 `internal/infra/postgres/querykit`，仅产出 PostgreSQL 片段；MySQL 仓储继续走 `internal/infra/dialect`（ADR-023），两条路径不共享 SQL 字符串。

| 文件 | 职责 | 安全边界 |
|---|---|---|
| `ident.go` | `Table`/`Column`/`Ident` 白名单 | 只接受 `[a-z_][a-z0-9_]{0,62}`；表限定在 `guliangiam` schema；`Ident` 仅供 syncer 这类配置驱动的对象名 |
| `filter.go` | 算子闭集、条件累积、占位符编译 | 值全部走 `$n`；空 `IN` 折叠为 `FALSE`，空 `NOT IN` 为 `TRUE`；未知列立即报参数错误 |
| `page.go` | 分页窗口 | 复用 `platform/pagination`，LIMIT/OFFSET 也是绑定参数 |
| `order.go` | 排序方向与白名单 | 方向闭集；最终子句再经 `sqlguard.ValidOrderByClause` |
| `query.go` | 列表/单行读取 | SELECT 与 COUNT 共用同一 Filter；`rows.Err()` 与 `pgx.ErrNoRows` 分别映射 |
| `crud.go` | 单行 Insert/Update/Delete | 列名白名单；UPDATE/DELETE 空谓词直接拒绝；写错误经 `pgerror.Map` |
| `batch.go` | 多行 INSERT | 分块、宽度校验、`ON CONFLICT DO NOTHING/DO UPDATE` |

上下文与超时：所有 API 首参为 `context.Context` 并原样传给 pgx；querykit 不创建 `context.Background`，超时与取消由 HTTP/用例层决定。`List` 在流式读取后检查 `rows.Err()`，避免断连被当成短结果。

不引入 `any` 滥用：`BulkInsert` 的 `[][]any` 是驱动参数序列的边界类型；其余 API 均为具名类型或 `Column` 值。

## 5. V33 外键支撑索引

- 声明改动：在 12 个 `contracts/schema/*.yaml` 的 68 张表上新增 `indexes` 条目，命名 `idx_<table>_<column>`，列为单一外键列。
- 生成物：`db/postgresql/V33__access_lifecycle_agents.sql`、配对 `db/rollback/V33__access_lifecycle_agents.down.sql`、四方言 `db/generated/*/current.up.sql`、`internal/bootstrap/schema_sql/` 与 `rollback_sql/` 镜像、`docs/generated/database/*`。
- 前滚只执行 `CREATE INDEX IF NOT EXISTS`，不改列、不写数据；回滚只执行 `DROP INDEX IF EXISTS`，不丢数据。
- `migrate plan` 对 V33 的预估：每张表 `SHARE` 锁、建索引期间阻塞写、不阻塞读；生产窗口需按表体积评估或改为 `CONCURRENTLY`（生成器当前不产出并发索引，属后续能力）。
- `scripts/check-fk-coverage.py` 新增规则：每个物理外键的首列必须有以其开头的 PK/唯一约束/索引，否则失败。`scripts/check-db-conventions.sh` 的索引名正则补上数字，修复 `idx_web3_*` 被截断成 `idx_web` 的误报。

## 6. 验证记录

| 命令 | 结果 |
|---|---|
| `go build ./...` | PASS |
| `go vet ./...` | PASS |
| `go test ./internal/infra/postgres/querykit/` | PASS（ident/filter/page/query/batch/crud 单测） |
| `go test ./internal/infra/postgres/metering/ ./internal/infra/postgres/outbox/ ./internal/infra/postgres/actions/ ./internal/infra/syncer/` | PASS |
| `go test ./internal/platform/db/` | PASS（拆分器、锁预估、账本/镜像对账、嵌入迁移链体检） |
| `go run ./cmd/migrate verify` | PASS：35 个迁移单元，校验和与顺序一致（无 DSN，仅镜像内校验） |
| `go run ./cmd/migrate plan` | PASS：输出各版本语句数、对象锁与数据丢失标记 |
| `bash scripts/check-migrations.sh` | PASS |
| `bash scripts/check-generated-zero-diff.sh` | PASS |
| `python3 scripts/gen_database_dictionary.py --check` | PASS |
| `bash scripts/check-db-conventions.sh` | PASS |
| `python3 scripts/check-schema-parity.py` / `check-schema-defaults.py` | PASS |
| `bash scripts/check-schema.sh` / `check-schema-consistency.sh` | PASS |
| `python3 scripts/check-fk-coverage.py` | PASS（外键支撑索引缺失 0 列） |
| `python3 scripts/check-redundant-index.py` | PASS |
| `python3 scripts/check-schema-evolution-audit.py` | PASS（5 维度；E-3 为非致命 WARN） |
| `python3 scripts/check-sql-columns.py` / `check-sql-location.py` / `check-sql-args.py` | PASS |
| `bash scripts/check-sql-portability.sh` | PASS（0 违规） |
| `bash scripts/check-layers.sh` / `check-module-boundaries.sh --strict` | PASS |
| `python3 scripts/check-sql-runtime.py` | SKIP：无 `SQL_CHECK_DSN`/`POSTGRES_DSN`/`DATABASE_URL` |
| 真实迁移重放（V1→V33 两次幂等）、回滚、锁等待、执行计划 | **未执行** `[待确认]`：环境无 PostgreSQL/Docker |
| `go test ./...` | 除 `internal/infra/postgres` 的 4 个 `TestDBTX_*_Integration`（`pgxpool.Ping` 需要可达 PostgreSQL）外全部通过；这 4 项与本阶段改动无关，属环境依赖 |

### 6.1 全量重构与标准化阶段（v1.1.0 补充）

| 命令 | 结果 |
|---|---|
| `go test ./internal/infra/postgres/{iga,workload,users,webhookevents,querykit}/` | PASS；新增 `repository_list_querykit_test.go`（谓词同源、`$N` 分页、clamp、tiebreaker、SCIM 显式偏移）与 `Page.WithOffset` 用例 |
| `python3 scripts/check-sql-columns.py` | PASS：新增 querykit 段（10 组表/列配对 + 9 个列清单），负向样本（把 `end_date` 改错）可复现失败 |
| `python3 scripts/check-sql-args.py` / `check-sql-location.py` / `check-sql-portability.sh` | PASS |
| `bash scripts/check-migrations.sh` / `check-generated-zero-diff.sh` | PASS |
| `python3 scripts/gen_database_dictionary.py --check` / `gen_traceability.py --check` / `check_sdlc_docs.py --root docs` | PASS |
| `python3 scripts/check-type-safety.py` | PASS：8 个分区 3393 any / 1946 map[string]any，全部未超登记上限 |
| 真实 PostgreSQL 执行（iga/workload/users 列表 SQL、webhookevents 批量 INSERT 的 uuid 绑定） | **未执行** `[待确认]`：环境无 PostgreSQL。批量 INSERT 去掉 `::uuid` 转换后，依赖 pgx 在 uuid 参数上回退 text 格式编码 Go string（`pgtype.Map.planEncode` 的 text fallback），代码路径已按此核对，仍需真实库回归 |

### 6.2 数据库与持久层收口阶段（v1.2.0 补充）

| 命令 | 结果 |
|---|---|
| `go test ./internal/infra/postgres/... ./internal/infra/mysql/...` | PASS（唯一失败为 `TestDBTX_*_Integration` 4 个真实库用例：环境无 PostgreSQL，`[待确认]`） |
| `go build ./...` / `go vet ./...` / `gofmt -l internal cmd` | PASS（无输出） |
| `python3 scripts/check-sql-args.py` | PASS：546 个调用点参数个数一致，40 处无法静态解析 |
| `python3 scripts/check-sql-columns.py` | PASS：165 表引用全部可解析，33 组 list/COUNT 一致 |
| `python3 scripts/check-dynamic-sql-allowlist.py`（新增） | PASS：2 个残留点（dialect upsert DSL）均已登记 reason/evidence |
| `python3 scripts/check-schema-evolution-audit.py` | PASS（5 维度，E3 WARN 为既有） |
| `bash scripts/check-layers.sh` / `check-module-boundaries.sh --strict` / `check-migrations.sh` / `check-sql-portability.sh` | PASS |
| `python3 scripts/check-type-safety.py` | PASS：8 分区 3393 any / 1946 map[string]any，未新增 any |
| `python3 scripts/check-gate-coverage.py` | 9 处既有失败（DES 文档引用阶段四目标态路径），与本轮无关；新门禁已接线 `verify-docs.sh` |

## 7. 剩余缺口与下一阶段

1. **DBP-12 真实库闭环**：在隔离 PostgreSQL 18 上执行 `validate_schema_replay.sh`、`verify_startup_scenarios.sh`、`cmd/migrate up --seed`，并用 `migrate plan/verify` 对照账本；采集 68 个索引的建索引耗时与锁等待。
2. **DBP-02 已收口**：`internal/infra/postgres` 的 35 处动态点全部处理——33 处迁移到 querykit，2 处随死代码删除（`shared.ApplyCursorPagination` 3 处中的 2 处 Sprintf 与 `shared.BatchInsert`）。扫描口径下 postgres 残留 = 0；`records/sql.go` 的命中只是注释，`aigateway/repo_quota.go` 的 `fmt.Sprintf("%d days", days)` 是绑定参数值。
3. **DBP-11 决策与剩余**：采用**受控表达式路线**，`workload` 三个读模型已迁移（投影 `SelectItem`、谓词 `Filter`、count 与 SELECT 同源）。`users` 列表未迁移，原因是它的基础谓词含 `guliangiam.resolve_org_id()` 与「关键词 OR 组」，这两个模板不在 querykit 受控集合内；视图化需要 `scripts/gen_schema.py` 支持视图（当前不支持）。**决策**：users 走视图化路线，待生成器支持后在 V34 建 `v_user_list` 读模型，禁止在仓储里另拼 SQL。
4. **DBP-15 MySQL 镜像**：已建立 `internal/infra/mysql/querykit`（共享 `Filter`/`Query`/`Page`/`Window`/`Stmt` 模型 + MySQL formatter + `database/sql` 执行器 + `List`/`Get`/`InList`），已迁移 `groups`、`users`、`applications` 三个包。剩余 76 个包的迁移配方：
   - 单表列表：用 `mysqlquerykit.NativeTable` + `MustCols` 声明 `Query`，`Filter` 替换 `(? = '' OR col = ?)` 哨兵，`Page`/`Window` 替换 `LIMIT ? OFFSET ?`；
   - IN 列表：`InList` 渲染 `?` 占位符；
   - 多行写：`Stmt`（MySQL 不支持 `Ref` 序号复用，重复值需再绑定）；
   - 方言片段（`ON DUPLICATE KEY`、`FOR UPDATE SKIP LOCKED`）继续走 `internal/infra/dialect`。
5. **DBP-16 dialect 标识符守卫**：`QuoteIdentifier` 目前不校验列名，`Upsert/UpsertClause` 直接插值；已在 `residual_dynamic_sql` 登记证据，下一步改成可返回错误的构造器并在 `sql.go` 调用点传播。
6. **并发索引**：V33 在生产库可能长时间阻塞写；需要生成器支持 `CREATE INDEX CONCURRENTLY`（不能在事务块内执行，需单独版本语义）。
7. **索引价值复核**：68 个索引中的低频配置表（如 `organization_settings`）应在真实执行计划与 pg_stat_user_indexes 上复核，长期零使用的索引需按容量策略回收。
8. **DBP-13 枚举 CHECK**：按域冻结 `state-machines.yaml` 后再逐域生成，不在本阶段批量补。

## 8. 修订记录

| 版本 | 日期 | 说明 |
|---|---|---|
| 1.0.0 | 2026-12-19 | 首版：现状盘点、DBP-01～12、querykit、V33 与验证记录 |
| 1.1.0 | 2026-12-19 | 全量重构阶段：iga 四个列表、webhookevents 批量写入、workload/users 分页收口；新增 DBP-14；剩余动态点清单 |
| 1.2.0 | 2026-12-19 | 动态 SQL 收口完成（35 处 → 0 处产品代码）、querykit 增 `Formatter`/`Stmt`/`Window`/`InList`/`Expr`/`Join`、DBP-11 workload 落地与 users 决策、MySQL 统一适配层与 3 个包迁移、新增残留允许清单门禁；登记 DBP-15/DBP-16 |
