---
doc_id: GL-IAM-ADR-041
title: querykit 作为持久层查询与批量写入的唯一装配点
version: 1.0.0
status: draft
owner: 架构负责人
approver: null
baseline: e62079af
upstream: []
downstream: []
related: [internal/infra/postgres/querykit/query.go, internal/infra/postgres/querykit/filter.go, internal/infra/postgres/querykit/ident.go, internal/infra/postgres/querykit/page.go, internal/infra/postgres/querykit/batch.go, internal/infra/postgres/querykit/format.go, internal/infra/mysql/querykit/querykit.go, internal/platform/pagination/pagination.go, internal/platform/sqlguard, contracts/security/sql-injection-registry.json, docs/database/persistence-portability.md, docs/database/gap-register.md, scripts/check-sql-columns.py, scripts/check-dynamic-sql-allowlist.py]
classification: internal
---

# ADR-041：querykit 作为持久层查询与批量写入的唯一装配点

| 版本 | 日期 | 角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.0.0 | 2026-12-20 | 架构负责人 | 固化 Table/Column 白名单、Filter SELECT/COUNT 同源、Page/BulkInsert 与方言边界，并登记 DBD-006 的 DBP 残留 | 待评审 |

**决策状态：Current/Target/Open**——PostgreSQL 产品仓储的列表、计数与批量写入已收敛到 `querykit`；MySQL 镜像已复用同一语句模型但只迁移了部分包；真实 PostgreSQL 重放与执行计划尚未取证，`DBP-12/15/16` 继续约束完成度。

## 背景

列表端点曾把同一个 WHERE 谓词维护两份：一份给 SELECT，一份手抄给 COUNT。两份随后漂移——一处把 UUID 列与文本比较，另一处漏掉过滤条件——接口返回的总数便不再描述当前页。动态排序、分页边界和批量 INSERT 也各自拼接 SQL 文本，标识符来自请求或配置时，注入面随复制粘贴扩散。

ADR-006 已决定不用 ORM、保留显式 SQL；本决策回答“显式 SQL 由谁装配、哪些片段允许动态、如何让方言差异不重新引入第二套谓词”。

## 决策

1. **标识符是校验后的值，不是字符串**：`Table`、`Column` 只能经 `MustTable`/`Col`/`MustCol` 构造，内部字段不导出；普通产品仓储不得调用 `Ident` 拼接表列名。`Ident` 仅保留给外部数据库同步器等配置驱动的少数位置，并继续使用受限正则。
2. **谓词只编译一次**：`Filter` 记录条件与绑定值，`Query.SelectSQL` 与 `Query.CountSQL` 共用同一个 `fromSQL()` 和同一个 `Filter.SQLWith`；JOIN 也进入共享 FROM 片段，因此 COUNT 不会统计到与 SELECT 不同的行集。
3. **投影显式**：`Columns` 或受控 `Select` 二选一，`SELECT *` 不可表达；新增列不会静默改变响应契约。受控表达式通过 `SelectItem`/`Expr`/`Literal`/`Ref` 表达，仍不接受任意 SQL 文本。
4. **排序与分页走平台约束**：`OrderBy` 进入语句前由 `platform/sqlguard` 复核；`Page` 的页码、页大小与偏移全部委托 `platform/pagination` 夹取，`Window` 服务于 SCIM 的 offset 语义，二者互斥。
5. **批量写入有统一形态**：`BulkSpec` 声明表、列、冲突策略和分块大小；`BulkInsert` 默认每 500 行一条语句，`ON CONFLICT DO NOTHING/DO UPDATE` 由枚举选择，更新列必须出现在插入列中。值始终是绑定参数。
6. **方言只影响占位符与执行器**：`Formatter` 只决定 `$n` 或 `?`；PostgreSQL 包不 import MySQL 驱动。MySQL 镜像通过 `internal/infra/mysql/querykit` 复用语句模型并用自己的执行器，两个存储引擎不共享 SQL 字符串。
7. **写路径错误映射留在基础设施层**：CRUD 与批量写入把驱动错误交给 `pgerror` 映射，应用层只接收 `internal/platform/errors` 的语义错误，不在仓储里自造状态码。

## 与 DBD-005、DBP 的关系

- DBD-005 定义仓储端口、事务边界、方言移植与真实数据库准入；本 ADR 只固定“语句如何装配”，不替代 DBD-005 的部署与验收条件。
- DBD-006 的 DBP-01/02/03/06/08/09/10/11/14 记录本抽象的落地检查项；DBP-12（真实 PostgreSQL 全链）、DBP-15（MySQL 镜像覆盖）与 DBP-16（`dialect.QuoteIdentifier` 运行时守卫）仍是开放缺口。
- 静态门禁通过只证明声明与代码结构一致，不证明真实执行语义、锁窗口或跨租户拒绝；这两类证据分别由 DBD-005 与 DBD-006 的出口条件约束。

## 理由与替代方案

- **全量 ORM**：能减少简单 CRUD 代码，但把租户谓词、`SKIP LOCKED`、`RETURNING`、`ON CONFLICT` 与部分索引隐藏在生成器后面，审查者无法从调用点确认租户条件；同时引入第二套结构源，与 ADR-022 冲突。
- **继续手写 SQL**：灵活，但 SELECT/COUNT 同源只能靠人工纪律，已经发生过漂移；也无法为动态标识符提供统一入口。
- **通用查询构造器（任意表达式）**：比 querykit 表达力强，却把“受控表达式”退化为“可拼接 SQL 文本”，等于把注入面重新开放。当前选择是受控表达式路线：需要新表达式形态时扩展 `SelectItem`，而不是放开字符串入口。
- **只为 PostgreSQL 建设、不共享模型**：会让 MySQL 镜像永久复制谓词逻辑；当前选择共享语句模型、独立执行器，代价是 MySQL 迁移仍需逐包完成。

## 后果

- 列表总数与页内数据由同一谓词产生，减少“总数对不上”的契约缺陷；新增过滤条件只需改一处。
- 仓储代码从字符串拼接转为声明式结构，列名错误更早暴露；但迁移存量仓储需要逐包替换，期间两套写法并存。
- MySQL 镜像的语句模型复用降低了谓词漂移，但没有消除方言差异；未迁移的包仍是手写 SQL，不能按“共享模型”推断等价。
- 极复杂读模型（多表聚合、窗口函数、递归）仍可能需要显式 SQL；此时必须登记原因并接受 `check-sql-columns.py` 与 allowlist 门禁约束。

## 验证证据

- 代码事实：`ident.go` 的表列校验与 `Ident` 例外、`filter.go` 的条件编译、`query.go` 的 `SelectSQL/CountSQL` 共享 `fromSQL`、`page.go` 的分页夹取、`batch.go` 的分块与冲突策略、`format.go` 的方言占位符、`internal/infra/mysql/querykit/querykit.go` 的镜像执行器。
- 静态复验：`python3 scripts/check-dynamic-sql-allowlist.py`。按该门禁口径，PostgreSQL 产品仓储的 `fmt.Sprintf` SQL 构造点为 0；`contracts/security/sql-injection-registry.json` 的 `residual_dynamic_sql` 仅登记 2 条 `internal/infra/dialect` 的 upsert 片段生成器（DBP-16），入参为调用方编译期列名列表。
- 结构复验：`python3 scripts/check-sql-columns.py` 校验 `MustTable` 表存在、`Query`/`BulkSpec` 成对列归属与未配对列。
- 单元/集成复验：`go test ./internal/infra/postgres/querykit ./internal/infra/mysql/querykit -count=1`；真实 PostgreSQL 用例须使用隔离库并按 `-p=1` 串行执行。
- 证据基线：`be8bde2` 的 querykit 迁移结果；DBP-02/DBP-14 已按该基线闭合，DBP-01/DBP-03/DBP-11 为部分闭合，DBP-12/15/16 保持开放。

## 复审条件

新增持久化范式、引入 ORM 或第三方查询构造器、放开任意表达式/标识符入口、改变 SELECT/COUNT 同源方式、扩展 MySQL 方言执行器，或出现新的批量写入语义时复审。不得以“门禁绿灯”替代真实 PostgreSQL 重放、执行计划与跨租户拒绝证据；也不得为迁移方便恢复请求值直接拼接表列名。
