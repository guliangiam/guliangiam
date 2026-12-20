---
doc_id: GL-IAM-DBD-007
title: 数据库与持久层接管计划：只读审计、缺口优先级、文件所有权与交接契约
version: 1.1.0
status: draft
owner: 数据库工程师（DBA）
approver: null
baseline: be8bde2
upstream:
- GL-IAM-DBD-001
- GL-IAM-DBD-004
- GL-IAM-DBD-005
- GL-IAM-DBD-006
downstream:
- GL-IAM-DES-012
related:
- docs/design/refactor/blueprint.md
- docs/design/refactor/roadmap.md
- docs/database/gap-register.md
- docs/database/physical-model.md
- docs/database/persistence-portability.md
- contracts/schema
- contracts/registries/tenant-isolation.yaml
- contracts/registries/referential-integrity.yaml
- contracts/registries/lifecycle.yaml
- contracts/registries/open-items.yaml
- contracts/registries/known-red.yaml
- internal/infra/postgres/querykit
- internal/platform/db/plan.go
- internal/infra/mysql
- scripts/check-schema-consistency.sh
- scripts/dev/check-rollback-independence.sh
classification: internal
---

# 数据库与持久层接管计划：只读审计、缺口优先级、文件所有权与交接契约

| 版本 | 日期 | 编制/修改角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.0.0 | 2026-12-19 | 数据库工程师（DBA） | 只读审计 `feature/db-persistence-standardization`（0104e13）：复核 DBD-006 的 DBP-01～14、结构与迁移链、querykit/MySQL 覆盖面、门禁实测，给出缺口优先级、真实 PostgreSQL 验证清单、文件所有权与交接契约 | 待评审 |
| 1.1.0 | 2026-12-19 | 数据库工程师（DBA） | 基线升为 `be8bde2`（`0104e13..be8bde2` 复核：DBP-02/DBP-14 闭合、DBP-11 workload 落地、新增 DBP-15/16）；按 ADR-022 决策 8 与 `1f355e0` 重写 V1 段：V1 forward-only 是决策而非缺口，残留为生成器与门禁的命名漂移（OPEN-API-122），并同步 G2/G6/V4/B0 与验收口径 | 待评审 |

## 1. 结论摘要

**接管可行，但不能按“持久层已收口”直接进入发布态。**

- 结构侧证据充分：165 表 / 2174 列 / 326 索引 / 267 外键 / 123 CHECK 与 DBD-006 一致；外键支撑索引缺失 0 列；`check-fk-coverage.py`、`check-redundant-index.py`、`check-sql-columns.py`、`check-rls.sh`、`check-tenant-isolation.py` 等静态门禁实测 PASS。[实测证据]
- 有三个必须先解决的阻塞：
  1. **DBP-12 仍未闭合**：本环境无 `psql`/`pg_isready`/`docker`，V1→V33 真实重放、回滚、锁等待、执行计划一次都没有跑过。V33 的 68 个索引在真实库的建索引耗时与锁窗口完全未知。[实测证据]
  2. **`gen_schema.py --check` 在本环境不可执行**：`web/node_modules/.bin/oxfmt` 缺失，四个方言的 DDL 零差异在本环境**无法证明**；只有 `check-schema-parity.py`（声明↔PG 产物）PASS 作为间接证据。[实测证据]
  3. **`check-schema-consistency.sh` 存在门禁缺陷**：`set -euo pipefail` 下 `CHECK_OUTPUT=$(python3 ...)` 失败会立即退出，只打印标题、不打印任何原因（实测只输出两行标题后 exit 1）。该缺陷会把“环境缺 oxfmt”与“DDL 真漂移”都变成无诊断静默失败。[实测证据] + [代码事实]
- DBD-006 有 **4 处口径偏差**需要更正（详见 §4、§5）：`126 个枚举列无 CHECK` 实际为 **62 列**缺（64 列已有闭集 CHECK）；声明文件数为 **14** 而非 12；`fmt.Sprintf` 在审计起点 `0104e13` 为 **37 处 / 15 文件** 而非 35（`be8bde2` 后 postgres 构造点归零）；DBP-13 的处置建议因此可缩小到一半范围。
- 另发现两处 DBD-006 未登记的回归风险：**V1 基线回滚**（ADR-022 决策 8 已裁定 V1 forward-only、不回滚，基线缺 down 属决策落地而非缺口；残留为生成器常量与门禁的命名漂移，见 `OPEN-API-122`）；**`check-db-error-mapping.py` 基线漂移**（new entries 43 / fixed 30，属报告型门禁，未阻断但显示 DBP-07 只覆盖 querykit 路径）。

## 2. 基线与证据口径

| 项 | 事实 |
|---|---|
| 仓库 | `guliangiam`（origin `https://github.com/guliangiam/guliangiam.git`） |
| 目标分支 | `feature/db-persistence-standardization` 存在；审计起点 `0104e13`，复核基线 `be8bde2`（其后再有 5 个功能提交 + artifacts）[实测证据] |
| 上游 | `develop` = `c2bd02f`，领先 `main`(9b93dda) 11 个提交；feature 分支基于 develop 再领先 [实测证据] |
| 本地基线 | 本审计工作树由 `0104e13` 创建，结论按 `0104e13..be8bde2` 复核；分支 `docs/db-takeover-plan`，未修改任何代码、Schema 或迁移文件 |
| 环境 | 无 `psql` / `pg_isready` / `docker`；无 `DATABASE_URL`/`POSTGRES_DSN`；`web/node_modules` 不存在（`oxfmt` 缺失）；Go 1.27 工具链可用 [实测证据] |

证据标签沿用仓库约定：`[代码事实]` 当前工作树可定位的实现；`[契约事实]` `contracts/schema` 或注册表声明；`[实测证据]` 本轮真实执行的命令与结果；`[待确认]` 需要隔离 PostgreSQL / MySQL 实例或产品裁决。

> 编号核对：用户简报中的 “`develop` 含设计阶段文档、V1–V33、DBP-01～13” 与实际基本一致——V1–V33 为 33 个结构迁移单元；差异是 DBP 已登记到 **DBP-14**。设计侧编号为 `GL-IAM-DES-010/011/012`（`docs/design/refactor/{static-baseline,blueprint,roadmap}.md`），数据库侧为 `GL-IAM-DBD-001～006`；DES 三件套不另立数据库章节，DB 侧要求落在 DBD-005/006。

## 3. 结构与迁移盘点（实测）

### 3.1 声明层统计

统计口径：读取 `contracts/schema/*.yaml`（14 个文件，PyYAML `safe_load_all`；`00_infra.yaml` 无表定义），逐表累加 `columns` / `indexes` / `fk_constraints` / `constraints[type=check]`。

| 维度 | DBD-006 声明 | 本轮实测 | 判定 |
|---|---|---|---|
| 表 | 165 | **165** | 一致 |
| 列 | 2174（不含隐式列） | **2174** | 一致 |
| 声明索引 | 326（258 原有 + 68 新增） | **326**（其中唯一索引 5；唯一约束 105） | 一致 |
| 外键 | 267 | **267** | 一致 |
| CHECK | 123 | **123** | 一致 |
| 声明文件 | 12 | **14（13 个含表）** | DBD-006 需更正 |
| 分区表 | — | **0** | 分表/分区仍停留在 ADR-011 设计态 |
| 含 `deleted_at` 表 | — | **20** | 软删除只在 20/165 表落地 |
| 生命周期声明 | DBD-006 未记 | **0 处表级 `lifecycle`**；`check-lifecycle-coverage.py` 以注册表 default_policy 覆盖 103 表 | 生命周期主要在注册表而非 Schema |

[契约事实] + [实测证据]

按声明文件分布（表数）：`00_platform` 4、`10_tenant` 16、`20_identity` 36、`30_authz` 13、`40_session` 10、`50_protocol` 8、`60_audit` 6、`70_commerce` 16、`75_ai_gateway` 10、`80_governance` 36、`82_support` 3、`85_workload` 3、`90_metering` 4。身份与治理两域合计 72 表（44%），是索引与迁移风险的主要承载面。

### 3.2 租户隔离分类

`check-tenant-isolation.py` 实测：`tables=165 direct=116 indirect=38 self_scoped=1 platform_scoped=5 global=5`，PASS。[实测证据]

- `global` 5 张（`casbin_rules`、`deployment_regions`、`dpop_replay`、`encryption_keys`、`encryption_reencrypt_progress`）在 `contracts/registries/tenant-isolation.yaml` 中**逐条登记了理由**，不是遗漏。[契约事实]
- `casbin_rules` 的 global 出口条件绑定 `OPEN-API-44`，属于接管后必须跟踪的悬空约束。[契约事实]

### 3.3 枚举列 CHECK 闭集（DBP-13 复核）

统计口径：列名匹配 `^(status|kind|mode|state)$|_(type|kind|mode|state|status)$` 且类型为 `VARCHAR`；同表任一 CHECK 表达式命中 `IN (` 即视为闭集。

| 指标 | 数值 |
|---|---|
| 枚举语义 VARCHAR 列 | **126** |
| 已有闭集 `IN (...)` CHECK | **64** |
| 无条件/非闭集 CHECK | 0 |
| **完全没有 CHECK** | **62** |

缺 CHECK 的分布：`20_identity` 22、`80_governance` 14、`30_authz` 7、`70_commerce` 5、`10_tenant` 4、`40_session` 3、`50_protocol` 3、`75_ai_gateway` 3、`82_support` 1。[实测证据]

**结论：DBP-13 的“126 列全部无 CHECK”表述不准确**，实际待补为 62 列；且已有 64 列闭集说明生成器与声明层（`constraints[type=check]`）已具备表达能力，缺口是“未逐域补齐”，不是“能力缺失”。这使 DBP-13 从“大范围批量补 CHECK”降级为“按域冻结值域后逐域补齐 62 列”。

### 3.4 迁移链

| 项 | 事实 |
|---|---|
| 结构迁移 | V1–V33，共 33 个前向脚本（V1 基线 1491 条语句；V33 为 68 个 `CREATE INDEX IF NOT EXISTS` + 一段 GRANT）[实测证据] |
| 回滚脚本 | 32 个；**缺 V1** [实测证据] |
| 账本单元 | 35（33 结构 + 种子 V1 + 冻结 data-enrich V2），`go run ./cmd/migrate verify` PASS [实测证据] |
| 预检 | `go run ./cmd/migrate plan` 可离线输出逐版本语句数、对象锁与数据丢失标记（V33 标 `SHARE`、阻塞写）[实测证据] |
| 历史卫生 | V7–V14 共 8 个连续版本同名 `ck_providers_kind`，属生成器重复修约束的产物，回滚脚本同质 [代码事实] |
| 已批准 DML 例外 | V31 `organization_id` 回填、V32 `built-in-admin users/admin` 补齐，由 `check-migrations.sh` 逐语句限定 [契约事实] |

**V1 为 forward-only 基线（决策，`OPEN-API-122`）**：ADR-022 已升 1.1.0 并新增决策 8——V1 不生成 down，回滚由备份/PITR 重建。此前把「基线缺 down」当缺口，会让回滚演练与迁移门禁对同一事实给出相反判定。残留的真实缺口是**命名漂移**：`scripts/gen_schema.py` 的 `ROLLBACK_DDL` 常量取值仍为 `db/rollback/V1__guliangiam_schema_init__down.sql`（双下划线 `__down`），`MYSQL_ROLLBACK_PATH` 亦为 `db/mysql/` 下同名双下划线形式；而 `scripts/check-migrations.sh`、`scripts/dev/check-rollback-independence.sh` 与 `db/rollback` 实际文件使用 `V{N}__{desc}.down.sql`。这些常量指向的文件在仓库与历史中均不存在（V1 不再物化 down），故漂移当前不产生失败，但会让未来物化 V1 down 或新增方言回滚时按错误路径生成/校验。[代码事实] + [契约事实]

后果（决策落地后）：ADR-022 的“配对回滚”出口条件已按决策 8 对 V1 豁免；`check-rollback-independence.sh` 在 V1 无 down 时按 forward-only 跳过并打印 `PASS: V1 forward-only baseline, rollback by restore`（`1f355e0` 落地，`scripts/test_check_migrations.py` 5 条用例覆盖含负向对照）；`check-migrations.sh` 打印同一语义。V2→V33 的逐版本回滚与真实库执行仍属 DBP-12 未验证项（§6 V4）。

### 3.5 外键支撑索引（DBP-04）

`check-fk-coverage.py`：2174 列扫描下 **外键支撑索引缺失 0 列**，267 个物理 FK 全部有以其首列开头的 PK/唯一约束/索引；19 个 UUID 引用列登记为逻辑引用（OPEN-API-30），44 列外部标识豁免。[实测证据]

V33 的 68 个索引已在四方言 `db/generated/*/current.up.sql` 与 PG `V33` 中一致生成，MySQL 侧多出 204 行（含投影/前缀差异）。[代码事实]

### 3.6 门禁与测试实测（本环境）

| 命令 | 结果 |
|---|---|
| `go build ./...` | PASS [实测证据] |
| `go test ./internal/infra/postgres/querykit/ ./internal/platform/db/` | PASS [实测证据] |
| `go test ./internal/infra/postgres/...` | **4 FAIL**：`TestDBTX_DBTX_Exec_Integration`、`TestDBTX_DBTX_QueryRow_Integration`、`TestDBTX_SessionsRepo_Integration`、`TestDBTX_Transaction_Integration`，全部为 `pgxpool.Ping — Postgres not reachable`（`/tmp/.s.PGSQL.5432` 不存在），与代码改动无关 [实测证据] |
| `go run ./cmd/migrate verify` | PASS：35 个迁移单元，校验和与顺序一致（无 DSN，仅镜像内校验）[实测证据] |
| `go run ./cmd/migrate plan` | PASS：逐版本语句数、对象锁、数据丢失标记；V33 标 `SHARE` 阻塞写 [实测证据] |
| `bash scripts/check-migrations.sh` | PASS（7 段全过，含 V31/V32 例外逐语句限定）[实测证据] |
| `bash scripts/check-db-conventions.sh` | PASS [实测证据] |
| `bash scripts/check-schema.sh` | PASS：DDL 必需表齐全 [实测证据] |
| `bash scripts/check-schema-consistency.sh` | **FAIL（静默）**：仅打印标题后 exit 1，无原因输出（见 G4）[实测证据] |
| `bash scripts/check-rls.sh` / `check-rls-policy-content.py` | PASS [实测证据] |
| `python3 scripts/check-tenant-isolation.py` | PASS（116/38/1/5/5）[实测证据] |
| `python3 scripts/check-sql-columns.py` | PASS：165 表、33 对 list/COUNT 一致、querykit 10 组配对 [实测证据] |
| `python3 scripts/check-sql-args.py` | PASS：538 调用点参数数匹配，40 处静态不可解析 [实测证据] |
| `python3 scripts/check-sql-location.py` | PASS：`app/domain/platform/transport` 1634 文件无 SQL 字面量（2 条白名单）[实测证据] |
| `bash scripts/check-sql-portability.sh` | PASS（0 违规）；NOTE 显示驱动条目 2，但括注仍写“当前仅 pgx/v5”，与 `go.mod` 实际两条（pgx/v5 + go-sql-driver/mysql）不符，属门禁文案过期 [实测证据] |
| `python3 scripts/check-fk-coverage.py` | PASS：外键支撑索引缺失 0 列 [实测证据] |
| `python3 scripts/check-redundant-index.py` | PASS：165 表无冗余索引 [实测证据] |
| `python3 scripts/check-schema-parity.py` | PASS：165 表、1 个产物结构等价 [实测证据] |
| `python3 scripts/check-schema-defaults.py` / `check-enums.py` | PASS [实测证据] |
| `python3 scripts/check-schema-evolution-audit.py` | PASS（5 维度；E-3 一条 WARN，非致命）[实测证据] |
| `python3 scripts/check-lifecycle-coverage.py` | PASS：62 表命中类别全覆蓋，其余 103 表按 default_policy [实测证据] |
| `python3 scripts/check-db-error-mapping.py` | 报告型 exit 0：102 仓储 / 361 写函数 / new 43 / fixed 30（基线 266）[实测证据] |
| `python3 scripts/gen_database_dictionary.py --check` | PASS：13 个文件、165 表零差异 [实测证据] |
| `python3 scripts/check_sdlc_docs.py --root docs` / `check-doc-links.py` | PASS：60 份受控文档；446 个链接 0 断链 [实测证据] |
| `python3 scripts/gen_traceability.py --check` | FAIL：本文新增的 ADR / OPEN 锚点需要重新生成 `docs/traceability-matrix.md`；本轮受“只新增本文件”约束未重生成（见 §8 B6）[实测证据] |
| `python3 scripts/gen_schema.py --dialect {postgresql,mysql,gaussdb,kingbasees} --check` | **不可执行**：`RuntimeError: 未找到 oxfmt`（`web/node_modules` 缺失）[实测证据] |
| `python3 scripts/check-sql-runtime.py` / `check-schema-vs-db.py` | SKIP：无 `SQL_CHECK_DSN` / `DATABASE_URL` |

## 4. DBP-01～14 复核

状态口径：`已闭合` = 代码/门禁可验证；`部分` = 有统一入口但存量未迁移；`未闭合` = 需真实库或外部裁决。判定列为 `be8bde2` 复核结论，括号内标注审计起点 `0104e13` 的差异。

| ID | DBD-006 口径 | 本轮实测/复核 | 判定 | 优先级 |
|---|---|---|---|---|
| DBP-01 | list/COUNT 谓词单一来源 | `check-sql-columns.py` 实测 **33 对 list/COUNT 一致**；`be8bde2` 已迁移 metering/actions/iga/risk/workload（含 workload 投影），users 列表与 MySQL 镜像未迁移（见 DBP-15） | 部分（起点判定相同，缺口收窄） | P1 |
| DBP-02 | LIMIT/OFFSET 拼接 | 起点 `0104e13` 实测 `fmt.Sprintf` **37 处 / 15 文件**（DBD-006 记 35）；`be8bde2` 后仅剩 5 处且均为注释或 `"%d days"` 参数值，**SQL 构造点 = 0**，新增 `check-dynamic-sql-allowlist.py` 双向门禁 | 已闭合（数量需在历史基线中标注） | — |
| DBP-03 | 批量写入 | `querykit.BulkInsert` + outbox/metering 两处试点，单测 PASS | 已闭合（试点） | — |
| DBP-04 | 外键支撑索引 | 缺失 0 列；真实库建索引耗时 `[待确认]` | 已闭合（声明/门禁） | P1（生产窗口） |
| DBP-05 | 迁移预检 | `migrate plan` / `migrate verify` 实测可用；真实账本对账 `[待确认]` | 已闭合（离线） | P1 |
| DBP-06 | 标识符校验 | `querykit.Ident` + syncer 接入；`check-sql-location.py` 仅 2 条白名单 | 已闭合 | — |
| DBP-07 | 写错误映射 | `check-db-error-mapping.py` 为报告型：102 仓储 / 361 写函数 / **new entries 43、fixed 30**，基线文件 266 条 | 部分（querykit 路径闭合，存量未清） | P2 |
| DBP-08 | pageSize clamp | `querykit.Page` 复用 `platform/pagination` | 已闭合 | — |
| DBP-09 | 分页 tiebreaker | 迁移后列表追加 `id ASC`；users 排序白名单本就带 `id` | 已闭合 | — |
| DBP-10 | 统一 CRUD | `querykit.Insert/Update/Delete/Get` 可用，存量未迁移 | 部分 | P2 |
| DBP-11 | 表达式投影 | 决策为受控表达式路线：querykit 增 `SelectItem`/`Expr`/`Literal`/`Join`/`Ref`，`be8bde2` 已迁移 workload 三个读模型；users 未迁移（包内仍有 28 处 `COALESCE`、38 处 `LEFT JOIN` 文本），决策为视图化 `v_user_list`，前置是生成器支持视图（当前无 `CREATE VIEW` 生成） | 部分（workload 闭合；users 依赖生成器能力） | P2（需架构裁决是否扩生成器） |
| DBP-12 | 真实库验证 | **未执行**：无 PG/Docker | 未闭合 | **P0** |
| DBP-13 | 枚举 CHECK | 实测 126 列中 **64 已闭集、62 缺** | 未闭合（范围应缩半） | P1 |
| DBP-14 | querykit 列名校验 | `check-sql-columns.py` 新增 querykit 段实测 PASS（`MustTable` 表存在性、`Query`/`BulkSpec` 成对列归属、未配对列清单；负向样本已验证会失败） | 已闭合 | — |
| DBP-15 | MySQL 镜像未接入统一持久层 | `be8bde2` 新建 `internal/infra/mysql/querykit`（复用语句模型 + MySQL formatter + `database/sql` 执行器），79 包中已迁移 groups/users/applications **3 个，76 个待迁移** | 部分 | P1 |
| DBP-16 | `dialect.QuoteIdentifier` 无运行时守卫 | `dialect/postgres.go`、`dialect/mysql.go` 的 upsert 直接插值列名，入参现为编译期字面量；已登记 `sql-injection-registry.json` 的 `residual_dynamic_sql`（2 处） | 未闭合（暂由 allowlist 门禁兜底） | P2 |

## 5. 缺口与风险清单

### 5.1 P0（阻断正确性/数据安全，必须先解决）

| # | 缺口 | 证据 | 影响 |
|---|---|---|---|
| G1 | 真实 PostgreSQL 全链未验证（DBP-12） | 无 `psql`/`docker`/DSN；DBD-006 §6 自述“未执行” | V1→V33 幂等、回滚、68 个索引锁窗口、`uuid` 参数绑定（webhookevents 批量 INSERT 去掉 `::uuid` 后依赖 pgx text fallback）全部无证据 |
| G2 | V1 基线 forward-only（决策）+ 生成器命名漂移 | ADR-022 决策 8；`db/rollback` 无 V1 down 属预期；`gen_schema.py` 的 `ROLLBACK_DDL`/`MYSQL_ROLLBACK_PATH` 仍为 `__down.sql`，门禁与实文件为 `V{N}__{desc}.down.sql` | 不再是阻断项：两个门禁对 V1 缺失按 forward-only PASS（`1f355e0`）；风险收敛为未来物化 V1 down 或新增方言时按错误路径生成（`OPEN-API-122`） |

### 5.2 P1（阻断发布/验证链，或影响契约一致性）

| # | 缺口 | 证据 | 影响 |
|---|---|---|---|
| G3 | `gen_schema.py --check` 依赖 `web/node_modules/.bin/oxfmt` | 实测四方言全部 `RuntimeError: 未找到 oxfmt` | DDL 零差异无法被证明；CI 若无 pnpm install 步骤则门禁整体失效 |
| G4 | `check-schema-consistency.sh` 静默失败 | `set -euo pipefail` + 命令替换赋值，失败时不打印原因（实测仅两行标题 + exit 1） | 把环境问题与真实漂移都变成无诊断失败，违反“门禁必须可诊断” |
| G5 | 62 个枚举列无 CHECK 闭集（DBP-13 实际范围） | §3.3 实测 | 应用闭集与库内数据可漂移；脏数据可写库 |
| G6（已闭合） | 动态 SQL 拼接点 | 起点 37 处 / 15 文件；`be8bde2` 后 postgres 仅剩 5 处非 SQL 命中，构造点 0，并新增 `check-dynamic-sql-allowlist.py` 双向门禁（未登记失败、过期失败） | 无；残留 2 处 dialect upsert 已登记（DBP-16） |
| G7 | 33 对 list/COUNT 中剩余未纳入 querykit 的仓储 | `check-sql-columns.py` NOTE 列出 33 个“无表引用、调用点拼接”的 SQL 片段 | total 与页内数据可能不一致（DBP-01） |
| G8 | 文档事实偏差（12→14 文件、35→37 拼接点、126→62 枚举列） | §3.1、§3.3、§4 | 后续排期与验收若沿用旧数字会误判工作量；已在 DBD-006 v1.2.0（`docs/database/gap-register.md`）更正，残留项为跨文档引用与 RTM |

### 5.3 P2（质量/性能/卫生，可与主线并行）

| # | 缺口 | 证据 | 影响 |
|---|---|---|---|
| G9 | MySQL 镜像仓储无 querykit 等价物 | `internal/infra/mysql` 76 个 `repository*.go`，0 处引用 querykit；仅 `shared/` 209 行 + `dialect` 能力位 | 两条持久层路径继续分叉，ADR-023 边界内的“等价实现”靠人工保证 |
| G10 | `db-error-mapping` 基线漂移 43 条新增裸返回 | 报告型门禁实测 | 唯一/外键/CHECK 冲突可能仍落到 500 |
| G11 | V33 索引均为非并发建索引 | `migrate plan` 标 `SHARE` + 阻塞写 | 生产窗口按表体积可能不可接受；生成器尚不支持 `CONCURRENTLY` |
| G12 | 68 个外键索引缺少使用证据 | 无 `pg_stat_user_indexes` 数据 | 低频配置表索引可能成为纯写放大成本 |
| G13 | 20/165 表有 `deleted_at`，软删除与保留策略未在 Schema 表达 | §3.1 + `lifecycle.yaml` default_policy | 数据保留期与清理作业缺少结构层锚点 |
| G14 | V7–V14 八个同名迁移 | §3.4 | 迁移史可读性差，回滚脚本同质，审计时难以判定差异 |
| G15 | PG 依赖测试未统一 build tag | 31 个集成测试带 `//go:build integration`，但 `internal/infra/postgres/otel_instrumented_test.go` 无 tag 直接 `pgxpool.Ping` | 无库环境 `go test ./...` 必红 4 项，掩盖真实回归信号 |

## 6. 需要真实 PostgreSQL / Docker 的验证项

全部标记 `[待确认]`，按执行顺序排列。**这些是接管后须优先执行的工作，不可用静态门禁替代。**

| # | 验证项 | 命令 | 通过判据 |
|---|---|---|---|
| V1 | Schema 全量重放两次幂等（含种子） | `ALLOW_SCHEMA_RESET=1 BOOTSTRAP_ADMIN_PASSWORD='<临时口令>' DATABASE_URL='postgres://<super>@<隔离库>' bash scripts/dev/validate_schema_replay.sh` | 两次退出 0；结构断言全过；种子二次导入无新增行 |
| V2 | 启动四场景 | `ALLOW_SCHEMA_RESET=1 DATABASE_URL=... APP_DATABASE_URL=... MIGRATION_DATABASE_URL=... MIGRATION_DATABASE_ROLE=... bash scripts/dev/verify_startup_scenarios.sh` | 空库拒绝 / 已初始化跳过 / 仅重放 / 重放+导入 四场景符合 AGENTS §4.3 |
| V3 | 迁移账本对账 | `go run ./cmd/migrate verify -dsn '<隔离库>'`、`go run ./cmd/migrate plan -dsn '<隔离库>'` | 账本 35 单元校验和一致；plan 输出与真实待应用版本一致 |
| V4 | 逐版本回滚独立性 | `bash scripts/dev/check-rollback-independence.sh`（会 DROP SCHEMA，仅隔离库） | 每个 `V{N} down` 后回到 `V{N-1}`；**V1 段按 forward-only 跳过**（打印 `PASS: V1 forward-only baseline, rollback by restore`，不要求 down） |
| V5 | V33 建索引实测 | 在等价数据量库执行 `V33`，记录 `pg_stat_progress_create_index`、锁等待、耗时 | 68 个索引全部成功；单表阻塞写时长与业务窗口匹配；否则改用 `CONCURRENTLY`（需生成器支持） |
| V6 | 核心查询执行计划 | `EXPLAIN (ANALYZE, BUFFERS)` 覆盖：用户列表、令牌查询、Outbox 领取、审计链写入、支付对账、计量聚合 | 命中预期索引；无意外 Seq Scan / 大排序 / 临时文件；锁等待可接受 |
| V7 | uuid 参数绑定回归 | `POSTGRES_TEST_DSN=<隔离库> go test -p=1 ./internal/infra/postgres/webhookevents/ ./internal/infra/postgres/{iga,users,workload}/` | 批量 INSERT 无 `::uuid` 转换仍可写入与回读 |
| V8 | 索引使用率复核 | `SELECT relname, indexrelname, idx_scan FROM pg_stat_user_indexes`（稳定运行后） | 长期 `idx_scan=0` 的 68 个新索引登记回收决策 |
| V9 | MySQL 镜像（可选，OPEN-API-105/106） | `MYSQL_DSN=... bash scripts/dev/verify_mysql_runtime.sh`；`ALLOW_MYSQL_SCHEMA_RESET=1 ... bash scripts/dev/replay_mysql_schema.sh` | 165 表重放一致；镜像仓储集成测试通过 |

前提：`POSTGRES_TEST_DSN` 必须指向**新建隔离库**，多包共享同一 DSN 时必须 `-p=1` 串行；先用 `SELECT current_database()` 核对目标（AGENTS §6）。

## 7. 接管计划

### 7.1 文件所有权

| 归属 | 范围（文件/目录） | 约束 |
|---|---|---|
| **数据库工程师（本人）独占** | `contracts/schema/00_infra.yaml`；`contracts/schema/*.yaml` 的 `indexes`/`constraints`/`fk_constraints`/`rls_predicate` 声明段；`db/rollback/**`；`docs/database/DBD-002～007`；`contracts/registries/{tenant-isolation,referential-integrity,lifecycle}.yaml`；`scripts/{check-fk-coverage,check-redundant-index,check-schema-parity,check-schema-defaults,check-lifecycle-coverage,check-tenant-isolation,gen_database_dictionary}.py`；`scripts/{check-db-conventions,check-schema,check-schema-consistency,check-rls}.sh` | 生成物（`db/postgresql/V*.sql`、`db/generated/**`、`internal/bootstrap/schema_sql/**`、`docs/generated/database/**`）只经生成器写入，任何人不得手改 |
| **全栈工程师独占** | `internal/infra/postgres/querykit/**`；`internal/infra/postgres/**/{repository,sql}*.go`；`internal/infra/mysql/**`；`internal/infra/dialect/**`；`internal/platform/db/{migrate,plan}.go`；`cmd/migrate/**`；`internal/bootstrap/{migrate,startup_flags,integrity}.go` | 迁移执行器语义与账本写入者仍由全栈维护；DBA 只读复核 |
| **同批需协商（先后顺序，不并行改同一文件）** | `scripts/check-sql-columns.py`（querykit 段 ↔ Schema 列）；`scripts/check-sql-portability.sh` 白名单；`db/seeds/V1__guliangiam_seed_init.sql`；`contracts/schema/history/active/V*/**`（生成快照）；`CHANGELOG.md`；`docs/database/README.md`（DBD 导航注册） | 见 §7.2 交接点 H1/H4 |
| **架构师裁决** | DBP-11 投影方案（querykit 受控表达式 vs 视图化）；MySQL querykit 等价物是否立项；V33 是否改并发索引 | 需 ADR 级结论，不在本轮 |

### 7.2 交接点

| # | 交接内容 | 触发条件 | 产出 | 责任方 |
|---|---|---|---|---|
| H1 | 持久层分支交接：确认 `0104e13` 为审计基线，冻结 querykit 抽象接口 | 本文件评审通过 | 接口冻结记录 + 本文件 | 全栈 → DBA |
| H2 | 迁移预检能力移交：`cmd/migrate plan/verify` 语义与锁预估表归 DBA 用于发布前评审 | H1 完成 | 发布前必跑清单（§6 V3/V5） | 全栈 → DBA |
| H3 | 真实库验证窗口：DBA 提供隔离 PG18，全栈按失败项修仓储 SQL | 环境就绪（当前阻塞） | §6 V1–V7 执行记录 | DBA 执行 / 全栈修复 |
| H4 | DBP-13 枚举闭集：DBA 按域补 `constraints[type=check]` 并生成迁移，全栈同步应用侧闭集常量 | 先冻结 `contracts/registries/state-machines.yaml` 各域值域 | 逐域迁移 + `check-enums.py` 绿 | DBA 主导 |
| H5 | DBP-02 已闭合（`be8bde2`）；后续由全栈接手 DBP-15 的 MySQL 76 包迁移与 DBP-11 的 users 视图化，DBA 复核 `check-sql-columns.py` 与 allowlist 登记 | H3 首批通过 | allowlist 仅含 dialect 2 处；MySQL 包接入 `mysql/querykit` | 全栈主导 |
| H6 | 文档回归：DBD-006 数字更正 + DBD-001 导航注册 DBD-007 + `CHANGELOG` 登记 | 需用户批准改多文件（本轮受“仅新增一文件”约束未做） | 更正后的 DBD-006 | DBA |

### 7.3 分批路线

| 批 | 范围 | 门禁 | 退出条件 |
|---|---|---|---|
| B0（已由 `1f355e0` 取代） | 取消「补 V1 down」：ADR-022 决策 8 定 V1 为 forward-only、回滚由备份/PITR 重建；本批只保留生成器命名统一（`OPEN-API-122`，属代码改动另批） | `check-migrations.sh`、`python3 scripts/test_check_migrations.py`、（真实库）`check-rollback-independence.sh` | 两个门禁对 V1 缺失输出 forward-only PASS；命名统一后 `OPEN-API-122` 可关闭 |
| B1 | 修 `check-schema-consistency.sh` 静默失败；在 CI 明确 `pnpm install` 前置或改用 parity 判据 | `bash scripts/check-schema-consistency.sh` 能打印失败原因 | 失败可诊断；四方言零差异可证 |
| B2 | 真实 PG 验证 §6 V1–V7 | 上述全部 | DBP-12 可判定闭合/不闭合 |
| B3 | DBP-13 逐域补 CHECK（先 `20_identity` 22 列、`80_governance` 14 列） | `check-enums.py`、`check-schema-parity.py`、`check-migrations.sh`、真实库重放 | 62 → 0（或登记豁免） |
| B4 | DBP-01/15 余量（users 列表 + MySQL 76 包）；DBP-02 已由 `be8bde2` 闭合 | `check-sql-columns.py`、`check-sql-args.py`、`check-dynamic-sql-allowlist.py`、`check-sql-portability.sh` | 拼接点仅剩 allowlist 登记项；MySQL 包接入 `mysql/querykit` |
| B5 | DBP-11/MySQL 等价物（架构裁决后立项） | 裁决 ADR | 不在本轮承诺 |

### 7.4 验收标准

1. **结构**：`contracts/schema` 与四方言产物零差异（含 `gen_schema --check` 可执行），`check-schema-parity.py` 165 表全量等价。
2. **完整性**：外键支撑索引缺失 0；每个结构迁移有配对 down（V1 按 ADR-022 决策 8 豁免，由 forward-only 语义替代）；`check-fk-coverage.py` / `check-redundant-index.py` / `check-db-conventions.sh` 绿。
3. **迁移**：隔离 PG18 上 V1→V33 连续重放两次幂等；`migrate verify` 账本 35 单元一致；`migrate plan` 锁预估与实测一致。
4. **租户**：`check-rls.sh`、`check-rls-policy-content.py`、`check-tenant-isolation.py` 绿；5 张 global 表理由仍与实现一致。
5. **枚举**：62 个缺 CHECK 列按域处置完毕，或有编号豁免并写入 `open-items.yaml`。
6. **持久层**：`check-dynamic-sql-allowlist.py` 仅剩已登记残留点；list/COUNT 谓词 100% 同源；`check-db-error-mapping.py` new entries 归零。
7. **文档**：DBD-006 数字更正；DBD-007 注册进 DBD-001；`CHANGELOG` 记录；`check_sdlc_docs.py --root docs` 绿。

### 7.5 门禁命令

**本环境可直接执行（已实测）**

```bash
go build ./... && go vet ./...
go test ./internal/infra/postgres/querykit/ ./internal/platform/db/
go run ./cmd/migrate verify && go run ./cmd/migrate plan
bash scripts/check-migrations.sh
bash scripts/check-layers.sh && bash scripts/check-module-boundaries.sh --strict
bash scripts/check-db-conventions.sh && bash scripts/check-schema.sh && bash scripts/check-rls.sh
bash scripts/check-sql-portability.sh
python3 scripts/check-sql-columns.py && python3 scripts/check-sql-args.py && python3 scripts/check-sql-location.py
python3 scripts/check-fk-coverage.py && python3 scripts/check-redundant-index.py
python3 scripts/check-schema-parity.py && python3 scripts/check-schema-defaults.py
python3 scripts/check-tenant-isolation.py && python3 scripts/check-rls-policy-content.py
python3 scripts/check-schema-evolution-audit.py && python3 scripts/check-lifecycle-coverage.py
python3 scripts/check-enums.py && python3 scripts/check-db-error-mapping.py
python3 scripts/gen_database_dictionary.py --check
```

依赖 `python3 -m pip install --break-system-packages -r scripts/requirements.txt`（本环境 `pyyaml` 缺失，已临时安装）。

**需 `pnpm install`（web/）后可用**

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
ALLOW_MYSQL_SCHEMA_RESET=1 MYSQL_HOST=... MYSQL_DATABASE='<含 _test>' bash scripts/dev/replay_mysql_schema.sh
```

## 8. 未验证边界与阻塞

| # | 边界 | 分类 | 下一步 |
|---|---|---|---|
| B1 | 真实 PostgreSQL 全部验证项（§6 V1–V8） | 环境阻塞 | 提供隔离 PG18（或 Docker），按 §6 顺序执行 |
| B2 | 四方言 DDL 零差异（`gen_schema --check`） | 环境阻塞 | `pnpm install` 后重跑；否则只能以 `check-schema-parity.py` 作为间接证据 |
| B3 | MySQL 镜像与 OPEN-API-105/106 | 环境阻塞 | 需 MySQL 8.4 隔离库；本轮未复验，沿用注册表既有结论 |
| B4 | GaussDB/openGauss、KingbaseES 真实兼容（OPEN-API-112） | 产品/环境阻塞 | 维持“PG 复用部分适配”表述，不得宣称生产可用 |
| B5 | DBP-11 投影方案、MySQL querykit 等价物 | 待架构裁决 | 需 ADR 结论后再排期 |
| B6 | DBD-006 数字更正、DBD-001 导航注册、`CHANGELOG`、`docs/traceability-matrix.md` 重生成 | 授权约束 | 本轮按“只新增 `docs/database/db-takeover-plan.md`”执行，未改其他文件。合并前需执行：`python3 scripts/gen_traceability.py`（仅改生成物 `docs/traceability-matrix.md`），并把 DBD-007 注册进 `docs/database/README.md` 与 `CHANGELOG.md` |
| B7 | 62 个枚举列的值域冻结 | 契约前置 | 需按 `state-machines.yaml` 逐域确认合法值，禁止凭代码常量直接生成 CHECK |

## 9. 与 DES-011 / DES-012 的对应

| 设计要求 | 出处 | 当前状态 |
|---|---|---|
| 查询构造器成为唯一 SQL 组装点 | DES-011 §2.2 | 部分：querykit 已被 22 个 postgres 包引用；`be8bde2` 后 postgres 动态 SQL 构造点为 0，MySQL 76 包未迁移 |
| 仓储内 SQL 标识符拼接只允许出现在 querykit | DES-011 §1.3 规则 2 | 部分：postgres 已闭合，残留 2 处登记在 `residual_dynamic_sql`（`dialect` upsert，DBP-16） |
| list 与 count 谓词 100% 同源 | DES-011 §2.4 | 部分：33 对已被门禁比对，其余仓储未纳入 |
| 外键列必须有支撑索引 | DES-011 §2.3 | 已闭合（声明与门禁），真实库待测 |
| 扩展-收缩三段式、结构迁移内 DML 归零 | DES-011 §3 | 已遵守（V31/V32 为批准例外），无新增结构内 DML |
| 迁移可预演（plan/verify） | DES-011 §3.3、DES-012 阶段二 | 已交付（离线），真实账本对账待测 |
| 阶段二验收：重放两次幂等 | DES-012 §3 | **未验证**，阶段二不能宣称完成 |
| 分批提交计划（querykit → migrate → 测试） | DES-012 §3 | 实际提交按域推进，未完全按计划分批（历史可见） |

## 10. 本轮变更声明

- 仅新增本文件 `docs/database/db-takeover-plan.md`。
- 未修改任何代码、`contracts/schema`、迁移、回滚、注册表或生成物。
- 未推送 `main`/`develop`；改动在独立分支 `docs/db-takeover-plan`。
- 已知副作用：本文引用的 ADR / OPEN 锚点会使 `gen_traceability.py --check` 报差异，需在合并批次内重生成 `docs/traceability-matrix.md`（生成物，非本文职责），见 §8 B6。

| 版本 | 日期 | 说明 |
|---|---|---|
| 1.0.0 | 2026-12-19 | 首版：只读审计与接管计划 |
