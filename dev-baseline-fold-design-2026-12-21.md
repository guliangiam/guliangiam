# 开发期迁移基线折叠正式设计（DEV-BASELINE-FOLD-20261221）

- 文档 ID：GL-IAM-REVIEW-FOLD-DESIGN-20261221
- 状态：**待评审裁决的只读设计**（本轮未改代码、未删迁移、未合并、未推送、未执行折叠）
- 日期：2026-12-21
- 责任角色：架构师（方案）；数据库工程师（实施输入与证据）；测试负责人（门禁与 E2E）
- 适用仓库：`guliangiam/guliangiam`（本设计代码事实基线为本地检出提交 `43f4ec2`）
- 批准前提（用户在本轮任务中明确）：**选择方案 A「开发期基线折叠」；确认当前无生产环境已应用 V1–V34；最终活动链只保留「V1 init + V2 seed」**
- 证据分级：本文「代码事实」来自本工作区提交 `43f4ec2`（`Develop (#11)`，分支 `trae/agent-62cb2eb2024459fd`，工作区干净）；「外部输入」来自 DB 工程师共享盘点（沙箱 HEAD `4239d49`、共享盘 `db-hardening-20261221/`）；凡实施时才能取得的 SHA、DSN、运行结果均标注为待补证据，未做推断性填写。

---

## 0. 总结论（先读）

### 0.1 可执行（设计已闭环，批准后可按第 11 节 Runbook 实施）

1. **折叠对象与产物确定**：归档旧 structure `V1..V34`、data `V1/V2` 全链与全部生成物、快照、发布清单；活动集折叠为恰好两个单元：
   - `structure:V1` —— `db/postgresql/V1__guliangiam_schema_init.sql`，由当前 14 个 `contracts/schema/*.yaml`（175 表终态）重新冻结的 `active/V1` 全量渲染；
   - `data:V2` —— `db/seeds/V2__guliangiam_seed_baseline.sql`，合并旧种子 V1 + 历史 data-enrich V2 + 经等价矩阵确认必须保留的 V31/V32 数据效果。
2. **编号唯一口径裁定（见第 2 节）**：**保留 `(kind, version)` 双链账本，不做全局单链**；「V1 init + V2 seed」是折叠纪元的两个交付单元，版本号始终按 kind 作用域解释——structure 纪元基线为 V1、下一结构迁移为 `structure:V2`；data 纪元合并基线沿终端版本号为 `data:V2`（新纪元无 `data:V1`，基线起点由纪元清单显式声明）。
3. **旧链完整可追溯**：先新增 `db/archive/dev-baseline-fold-20261221/`（保留仓库相对路径 + `SHA256SUMS` + `FOLD-MANIFEST.yaml` + `RESTORE.md` + 账本导出），并打注解标签 `pre-dev-baseline-fold-20261221`，**归档提交先于任何活动文件移动**。
4. **开发库不静默升级**：折叠后二进制对旧账本 fail-closed，输出 `LEGACY_PRE_FOLD_LEDGER_DETECTED` 与重建/恢复指引；`ALLOW_CHECKSUM_DRIFT`（含非生产隐式放行）**不得**放行纪元不匹配；提供只读预检脚本与显式确认的重建脚本设计，优先蓝/绿新库。
5. **验收路径明确**：静态门禁、PG18 全新 V1→V2 重放与幂等、账本负例、RLS/加密/生命周期、MySQL 8.4、46 例 HTTP E2E、6 场景探针、Go/前端/文档门禁均给出合并前/后分级（第 6 节）。
6. **提交与评审切分明确**：M-002 → M-004 → syslog 时区小修 → M-001 测试治理为独立前置；折叠分支只做折叠，按 6 个提交边界推进，评审通过后 `--no-ff` 合 `develop` 并删分支；本轮不执行。

### 0.2 需补充（实施启动前或实施中必须取得，不得编造）

1. **HEAD/远端 SHA 不一致必须先核实**：本工作区为 `43f4ec2`；DB 工程师盘点沙箱为 `4239d49`（含**半注册 V35**：SQL/embed/测试期望已在、`Migrations()` 运行时列表未登记、精确 Go 链测试 FAIL、`deploy/release/v1-checksums.sha256` drift、`check_release_readiness.py` RC=1）；其文档另称基线为 `1a8d1d94`。实施第一步必须 `git fetch origin` 核实 `origin/develop` 真实 SHA 与三者拓扑关系，折叠分支只能从单一、干净、门禁一致的提交切出（见第 9 节）。
2. DB 工程师《PLAN-A-IMPACT-INVENTORY.md》截至本文写作时**尚未同步**到团队共享证据目录 `db-hardening-20261221/`（DB 工程师共享盘，任务内只读；该目录现有 4 份 Markdown + 99 个日志）；路径确认后作为实施输入归档。
3. 各共享 dev/CI 库的真实账本导出（当前任务无 DSN）；`FOLD-MANIFEST.yaml` 中的 pre-fold commit/tree SHA、归档文件数、账本 CSV、验收运行链接均须实施时填写。
4. M-003（7 个 FK 缺支撑索引 + 1 个冗余索引）的时机裁决：折叠前作为独立正式 V35 合入（归档范围随之扩为 V1..V35），还是折叠后作为新纪元 `structure:V2` 场景化迁移；默认建议**零语义差异折叠 + 折叠后 V2 修复**（第 7、9 节）。
5. 归档目录 `db/archive/` 是否被 `check-migrations.sh`、`check-generated-zero-diff.sh`、RTM/链接扫描等递归 glob 命中，需在 C1 提交后实跑确认并按需加显式排除（归档不参与活动链校验）。
6. 脚本级变量 `ALLOW_SCHEMA_RESET`（当前在 `contracts/registries/env.yaml` 未检索到登记，仅 `open-items.yaml` 正文出现）与拟新增 `CONFIRM_BASELINE_FOLD`、`EXPECT_DATABASE_NAME` 的环境变量契约登记核对（`check-registry-sync.py --strict` 与 `gen_env_vars.py`）。
7. 46/46 E2E、6 探针矩阵、MySQL 8.4 重放在**折叠候选提交 + 全新折叠库**上的真实结果；历史证据为 44/46（F7/F8 曾失败）与 DBA 沙箱日志，不能替代候选提交证据。

### 0.3 主要风险（详见第 12 节）

- 非生产环境 `ALLOW_CHECKSUM_DRIFT` 隐式默认开启（`internal/platform/db/migrate.go:188-200`），若纪元识别接在 drift 重放之后，旧账本可能被部分重放——**legacy 识别必须前置于一切 drift/pending 执行路径并有负例测试**。
- V31/V32 是「结构迁移内 DML」，在全新空库按旧链重放时**可能因种子数据尚未注入而均为 0 行 no-op**（结构阶段先于 data 阶段），但这必须由旧链/新链数据等价矩阵实测证明，不能推断。
- 半注册 V35 与 v1-checksums drift 若带入折叠提交，会使「折叠零语义差异」无法评审、无法回溯；必须先稳定基线。
- 折叠后旧二进制连新账本、新二进制连旧账本均为不支持组合，回滚依赖蓝/绿切回或重置前 `pg_dump -Fc`；未做恢复演练前不得宣称可回滚。
- M-001 全量 `-tags=integration -p=1 ./...` 本地曾有 10 包 13 测试失败（共享日志 `60-*`），不得把该全量红灯光饰成折叠阻断或折叠回归；按第 7 节拆单处理。

---

## 1. 背景与已核实代码事实（基线 `43f4ec2`）

### 1.1 资产规模

| 资产 | 现状 |
|---|---|
| `db/postgresql/` | 34 个：`V1__guliangiam_schema_init.sql` + `V2..V34` |
| `db/rollback/` | `README.md` + `V2..V34` 共 33 个 `.down.sql`（V1 forward-only，ADR-022 决策 8） |
| `db/generated/{postgresql,mysql,gaussdb,kingbasees}/current.up.sql` | 四方言当前态全量渲染各 1 份 |
| `db/mysql/V1__...sql`、`db/gaussdb/V1__...sql`、`db/kingbasees/V1__...sql` | 非 PG 方言当前态全量 V1（各 1） |
| `db/seeds/` | 仅 `V1__guliangiam_seed_init.sql`（数据链 authored 唯一源） |
| `internal/bootstrap/schema_sql/` | 34 个 PG 结构 embed 镜像，与 `db/postgresql/` 逐字节一致（门禁校验） |
| `internal/bootstrap/rollback_sql/` | 仅 V27/V33/V34 三个可执行 down 镜像 |
| `internal/bootstrap/seed_sql/` | `V1__guliangiam_seed_init.sql` 镜像 + 无 `db/seeds` 源的历史 `V2__admin_profile_enrich.sql`（不可变 data-enrich 例外） |
| `contracts/schema/history/active/V1..V34/` | 476 个活动快照文件 |
| `contracts/schema/*.yaml` | 14 个声明源；`table_name:` 共 175 处 |
| 发布清单 | `deploy/release/v1-checksums.sha256`（6 行：5 个 V1 文件 SHA256 + `active/V1/` 目录树哈希） |

### 1.2 执行器与账本（代码事实）

- 账本表 `guliangiam.schema_migrations`，复合主键 `(kind, version)`，字段 `kind/version/name/checksum/applied_at/execution_ms`，由 `internal/platform/db/migrate.go` 的 `ledgerDDL` 自建，不属于 `contracts/schema` 业务表。
- 镜像唯一声明点：`internal/bootstrap/migrate.go:195-232` 的 `migrations` 切片，当前共 **36 个单元 = 34 structure + 2 data**；每个 SQL 经独立 `//go:embed` 变量注入（同文件 `:22-137`），`Migrations()` 返回副本（`:237-241`）。
- 执行顺序与门控：`validateMigrations` 去重并稳定排序——structure 优先、kind 内按 version 升序（`internal/platform/db/migrate.go:218-257`）；structure 单元仅在 `autoMigrate` 时执行、data 单元仅在 `autoSeed` 时执行（`migrate.go:157`、`:280`）。`-seed` 隐含 `-migrate` 的开关裁决在 `internal/bootstrap/startup_flags.go`。
- 镜像内连续性：`VerifyMigrationSet` 按 kind 分组排序后强制 `version == index+1`，即**每个 kind 必须从 V1 起且连续**（`internal/platform/db/plan.go:354-383`，关键在 `:372-381`）。
- 账本核对：`VerifyLedger` 对「账本行在镜像缺失（database is newer than the binary）」「checksum drift」「name drift」「同 kind 高版本已应用而低版本缺失（ledger gap）」分别出 error（`plan.go:385-426`）；`Pending` 仅按 `(kind,version)` 集合差计算（`:428-442`）。
- checksum drift 重放：`Migrate` 在 `allowChecksumDrift=true` 时仅对**同 `(kind,version)` 键**的 checksum 变化做幂等重放并修复账本（`internal/platform/db/migrate.go:145-173`）；生产显式设置 `ALLOW_CHECKSUM_DRIFT` 直接报错，非生产未设置时取 `config.DriftImplicitlyAllowed()`（`:188-200`；环境变量登记见 `contracts/registries/env.yaml:1238-1241`）。
- 结构内容钉：`StructureContentHash` 只哈希 structure 链的 `version:name:checksum`（`migrate.go:202-213`），供 `SCHEMA_CONTENT_HASH` 比对（`:126-134`）；**折叠改变 structure V1 内容后该值必然变化**，所有引用旧钉值的部署/测试夹具必须同步。
- 启动完整性：`internal/bootstrap/integrity.go` 做账本连续性、核心种子表非空、`admin@built-in` 凭据非空校验；严格模式默认拒绝监听，校验只报告不修复（AGENTS §4.3）。

### 1.3 生成器与门禁（代码事实）

- `scripts/gen_schema.py`：
  - `--initialize-active-baseline`（仅 PG）：当 `contracts/schema/history/active/V1` 已存在时**拒绝覆盖**；否则把当前 14 个 YAML 冻结为新的 `active/V1`。
  - 默认总是渲染 `db/generated/<dialect>/current.up.sql`；PG 额外从 `active/V1` 渲染 `db/postgresql/V1__guliangiam_schema_init.sql` 与 bootstrap 镜像，并遍历 `active/V2+` 渲染增量与 `db/rollback/V{n}__*.down.sql`（bootstrap down 镜像仅在已存在时同步）；非 PG 方言渲染 `db/{mysql,gaussdb,kingbasees}/V1__...sql`；同时生成 Go/TS 结构类型。
  - `--version N>=2`（仅 PG）要求版本连续且 `V{N-1}` 快照存在，拒绝删表/删列，识别声明的 migration DML 元数据。
- `scripts/check-migrations.sh`：
  - 种子版本连续性当前硬编码 `expect=1` 递增（约 `:274-279`）；种子头必须精确为 `-- @seed-chain: authored file=<basename>`（`:261-269`）。
  - 结构迁移内 DML 白名单仅 V31/V32 且逐语句正则限定（`:293-305` 及后续）。
  - data-enrich 镜像豁免：允许 `internal/bootstrap/seed_sql/` 中存在版本严格大于 `db/seeds` 最大版本的无源文件（约 `:464-483`）；并校验 seed 与 bootstrap 镜像 SHA256 一致、embed 覆盖完整。
- `scripts/check-active-schema-history.py`：要求 `active/V1` 目录存在（`:29-30`）、活动历史无多余文件（`:40`）、快照版本从 V1 连续（`:51`）。
- `scripts/sync-seed-mirror.sh`：把 `db/seeds/V*.sql` 复制到 `internal/bootstrap/seed_sql/`，容忍更高版本 data-enrich，最后逐文件 `cmp`。
- `scripts/release/check_release_readiness.py`：
  - 清单固定为 `deploy/release/v1-checksums.sha256`（`:19`）；`V1_FILES` 硬编码 5 个结构 V1 路径（PG 源 + PG 镜像 + mysql/gaussdb/kingbasees，`:20-26`），另有 `active/V1` 目录树哈希（`:40-48`、`:53`）。
  - `--write-manifest` 重新生成清单（`:57-61`）；默认校验 drift（`:64-79`），并扫描 `deploy/**`、`.env*`、compose/k8s/charts 中是否出现启用 `ALLOW_CHECKSUM_DRIFT` 的配置（`:28-29`、`:82-95`、`:107-108`）。
  - **清单不覆盖种子文件与迁移纪元注册表**——本设计建议在折叠变更中扩展（见 3.4）。

### 1.4 历史先例（折叠不是新操作类型）

`internal/bootstrap/migrate.go:165-194` 注释明确记录两次开发期折叠：

- **2026-11-04 开发期迁移折叠**：原 V2–V14 增量（provider/支付闭集、密文列扩宽、组织策略、connectors、凭据 `*_sealed`、多租户列与补 RLS 等）全部并入单一 V1（当时 145 表），增量均为纯 DDL；
- **2026-10-29 种子 squash**：原种子 V1–V8 合并为单一 V1 种子，幂等规则不变。

本次是同一治理模式在 175 表终态上的再次应用，但本次首次合并种子与 data-enrich，并首次需要显式纪元清单与旧账本 fail-closed 诊断。

### 1.5 文档 ID 校正（避免改错文件）

- 用户提到的 **DBD-008** 是 `docs/database/notification-model-proposal.md`（通知数据模型评审定稿，v1.3.0，in_review）；**DES-017** 是 `docs/design/infrastructure/notification.md`（通知架构设计，v1.0.4）。二者只承载通知表的迁移溯源更新，**不是迁移链主文档**。
- 迁移链主文档是 **ADR-022**（`docs/adr/ADR-022-declarative-schema-versioned-migration.md`，当前 v1.1.0，status: draft）与 **GL-IAM-DBD-004** `docs/database/physical-model.md`（其「迁移链与当前态 V1」段落约 `:172-209` 仍写 V1–V28，已落后于 V34，折叠时必须更正）。
- 运维文档实际文件：`docs/operations/{README,deployment,runbook,rollback,backup-and-dr,incident-response,monitoring-and-alerting}.md`。

---

## 2. 唯一编号口径裁决

### 2.1 裁决：纪元折叠、双链保留、种子沿 V2

设立折叠纪元 **`DEV-BASELINE-FOLD-20261221`**（若实际实施日期变化，使用批准的实际日期并在 ADR 与清单中保持同一 ID）。纪元内：

| 交付单元 | 账本键 | 活动文件 | 来源 |
|---|---|---|---|
| U1 结构基线 | `(structure, 1)` | `db/postgresql/V1__guliangiam_schema_init.sql` + `internal/bootstrap/schema_sql/V1__guliangiam_schema_init.sql` | 新冻结 `active/V1` 从 14 个 YAML 全量渲染（175 表终态） |
| U2 种子基线 | `(data, 2)` | `db/seeds/V2__guliangiam_seed_baseline.sql` + `internal/bootstrap/seed_sql/V2__guliangiam_seed_baseline.sql` | 旧 data V1 种子 + 旧 data V2 enrich + 经等价矩阵确认的 V31/V32 数据效果合并 |

编号作用域规则（必须写入 ADR、纪元清单与门禁注释）：

1. **版本号始终是 kind 作用域**，任何文档、日志、工单必须使用 `structure:Vn` / `data:Vn` 限定，不得裸称「V2」。
2. structure 链折叠后从 V1 重新起算；下一个结构场景迁移为 **`structure:V2`**，复用生成器现有的 `active/V1 → --version 2` 快照与增量机制，不跳号、不预留全局空洞。
3. data 链合并基线**沿终端版本号 V2**（表达「data V1 + data V2 的合并继承者」），新纪元不存在 `data:V1`；data 链基线起点由纪元清单显式声明为 2。未来如经单独显式批准允许新 data 版本，从 `data:V3` 起。
4. 因此折叠后未来某个时刻可能同时存在 `db/postgresql/V2__*.sql` 与 `db/seeds/V2__*.sql`：它们目录、kind、账本键、执行门控均不同，是**预期共存**而非版本冲突；门禁以 `(kind,version)` 去重，不得以文件名版本全局去重。
5. 「最终只保留 V1 init + V2 seed」描述的是**折叠提交后的活动交付集**，不是禁止未来新增迁移；未来结构演进仍按 ADR-022 场景化立版（折叠后首个为 `structure:V2`）。

### 2.2 为什么不采用「全局单链 V1→V2」字面方案

若把 seed 改成全局 V2 并并入 structure 物理链（单一 `db/postgresql/` 序列），将产生不可接受的语义破坏：

- 当前 structure/data 有不同执行门控：`-migrate` 只跑 structure，`-seed` 才跑 data（`internal/platform/db/migrate.go:157,280`）。合并成单链后，仅执行 `-migrate` 的部署会被强制写入种子（含管理员/哨兵），破坏 AGENTS §4.3「默认不导入种子」与生产注入 Secret 口令的边界。
- `StructureContentHash`/`SCHEMA_CONTENT_HASH`、`VerifyMigrationSet` 的 kind 分组、RLS/迁移测试、`cmd/migrate` 输出均建立在双链模型上；全局单链改造爆炸半径大且无功能收益。
- 故「V1 init + V2 seed」按**两个交付单元的人类可读序列**落地，物理账本保持双链；这是对用户目标（活动集只剩一个初始化基线和一个合并种子）的忠实实现，而非字面全局版本号。

### 2.3 为什么不采用 DB 工程师原提案「structure V1 + data V1」

- 该口径可让 `VerifyMigrationSet` 的「每 kind 从 1 连续」零改动通过，但不满足用户明确给出的「V2 seed」目标编号，也丢失「合并基线继承自 data V2」的溯源表达。
- 本设计选择用户口径，并承担由此产生的**局部、可测试**的执行器/门禁改造（纪元基线起点声明化，见 2.4）。若评审时用户改选双 V1，仅需把 data 版本/文件名改为 V1 并删除基线偏移改造，第 3–12 节其余内容不变；该备选与放弃理由须在 ADR-022 决策记录中留痕。

### 2.4 执行器、生成器、账本与文档的调整点

1. **新增机器可读纪元注册表** `contracts/registries/migration-chain.yaml`（当前不存在，已核实）。建议 schema：

   ```yaml
   epoch: DEV-BASELINE-FOLD-20261221
   status: approved-pending-implementation   # 实施合并后改为 active
   scope: development_ci_sandbox_only
   production_applied_pre_fold_chain: false  # 用户 2026-12-21 确认；实施时复核
   pre_fold:
     structure_versions: [1, 34]
     data_versions: [1, 2]
     archive_root: db/archive/dev-baseline-fold-20261221
     tag: pre-dev-baseline-fold-20261221
   units:
     - seq: 1
       kind: structure
       version: 1
       name: guliangiam_schema_init
       artifact: db/postgresql/V1__guliangiam_schema_init.sql
     - seq: 2
       kind: data
       version: 2
       name: guliangiam_seed_baseline
       artifact: db/seeds/V2__guliangiam_seed_baseline.sql
   chain_rules:
     kind_scoped_versions: true
     structure_baseline_version: 1
     structure_next_version: 2
     data_baseline_version: 2
     data_next_version: 3
     data_baseline_omits_versions: [1]
   legacy_detection:
     code: LEGACY_PRE_FOLD_LEDGER_DETECTED
     signatures:
       - "ledger contains structure rows with version 2..34"
       - "ledger contains data:1 guliangiam_seed_init"
       - "ledger contains data:2 name=admin_profile_enrich with pre-fold checksum"
   dev_rebuild:
     preflight: scripts/dev/preflight_baseline_fold.sh
     rebuild: scripts/dev/rebuild_dev_baseline_fold.sh
     require_confirm_env: CONFIRM_BASELINE_FOLD
   ```

   按 AGENTS 不变量 7，新增注册表必须同步生成器/注册表文档与 `check-registry-sync.py --strict`；若评审决定不新增 YAML，则同等规则必须固化在 Go 镜像声明、`check-migrations.sh` 与 ADR 中，并在 ADR 说明取舍。**推荐新增**，因为「data 链从 V2 起」是现有连续性假设的例外，需要单一权威机器源。

2. **`internal/platform/db/plan.go`**：把 `VerifyMigrationSet` 中硬编码的 `want := index+1`（`:374-379`）升级为「严格递增 + 纪元基线起点校验」。推荐做法：新增带基线参数的校验入口（例如 `VerifyMigrationSetForEpoch(migrations, baselines map[MigrationKind]int64)`，原函数保留为 `baseline=1` 的包装以减少测试扰动）；缺口、重复、未知版本语义不变。同步更新 `internal/platform/db/plan_test.go`：现有 `[1,3]` 缺口用例仍须报错；新增「data 基线 V2、无 data V1 合法」「data V2 后缺 V3 而 V4 已应用报 gap」用例。
3. **`internal/bootstrap/migrate.go`**：
   - `migrations` 切片折叠为恰好 2 项：`{structure,1,guliangiam_schema_init,schemaBaselineV1}` 与 `{data,2,guliangiam_seed_baseline,seedBaselineV2}`；删除 V2..V34、dataEnrichV2 的 embed 变量与列表项（**删除活动引用，不删除归档文件**），新增两个基线 embed。
   - 新增 `detectLegacyPreFoldLedger(applied)`：在 `Migrate` 读取账本之后、`allowChecksumDrift` 重放（`:145`）与 `planMigrations`（`:175`）之前执行；命中旧链签名即返回带 `LEGACY_PRE_FOLD_LEDGER_DETECTED` 的不可自动恢复错误（错误仍走 `internal/platform/errors`），并在 `cmd/migrate` 与启动日志输出预检/重建/恢复指引。该判定**不受** `ALLOW_CHECKSUM_DRIFT`、`BOOTSTRAP_INTEGRITY_STRICT=false` 影响。
   - 更新 `:152-194` 的链历史注释与 `StructureContentHash` 相关夹具；更新 `cmd/migrate` 的 verify/status/plan 期望（镜像从 36 units 变为 2 units；具体输出以实施运行为准，不预设文案）。
4. **`internal/bootstrap/integrity.go`**：纪元感知的期望账本集合 = 新库仅 `(structure,1)`、`(data,2)`；旧账本走 legacy 诊断而非泛化 checksum 错误；种子非空与管理员凭据校验逻辑不变。
5. **`scripts/check-migrations.sh`**：种子连续性段（`:274-279`）改为读取纪元清单：活动 `db/seeds/` 恰好一个 `V2__guliangiam_seed_baseline.sql`，头契约为 `-- @seed-chain: authored file=V2__guliangiam_seed_baseline.sql`；删除/改写 data-enrich 高版本无源豁免（`:464-483`）为纪元规则——新纪元 seed V2 有 authored 源且镜像同名同 SHA；structure 链校验 V1 + 纪元内后续连续；V31/V32 DML 白名单随旧文件归档后从活动门禁移除（旧规则在归档副本对应的历史门禁版本中可追溯）。
6. **`scripts/sync-seed-mirror.sh`**：移除「容忍更高无源 data-enrich」分支；折叠后仅同步并 `cmp` 新的 V2 基线镜像。
7. **`scripts/gen_schema.py`**：生成算法无需为折叠改版本模型；实施顺序上先归档/清空 `active/V1..V34` 再 `--initialize-active-baseline`（该命令在 V1 已存在时拒绝覆盖，正好防止误操作）。更新脚本帮助文本与注释中「种子/链版本」描述；`--version` 连续性保持 structure kind 内规则。
8. **`scripts/release/check_release_readiness.py` + `deploy/release/v1-checksums.sha256`**：折叠后用 `--write-manifest` 重生成结构 V1 新哈希与 `active/V1` 新树哈希；建议同变更把 `db/seeds/V2__guliangiam_seed_baseline.sql` 与 `contracts/registries/migration-chain.yaml` 纳入 `V1_FILES`（或重命名为 `BASELINE_FILES` 并保留兼容），使发布清单覆盖完整基线集；旧清单原样归档。
9. **文档与注册表生成物**：ADR-022、AGENTS.md、DBD-004、运维文档、CHANGELOG、`open-items.yaml`、env 注册表改动后，重跑注册表/RTM/数据库字典生成器（见第 5、8 节）。

---

## 3. 旧链归档、SHA256 清单与可恢复方式（问题 1）

### 3.1 归档根目录与命名

```text
db/archive/dev-baseline-fold-20261221/
  FOLD-MANIFEST.yaml          # 折叠元数据、新旧映射、批准证据、计数、恢复入口、待补证据
  SHA256SUMS                  # 归档内 files/ 全部文件的 SHA256（相对归档根路径）
  RESTORE.md                  # 从 tag / 归档 / 数据库备份三条恢复路径的操作步骤
  files/                      # 完整保留仓库相对路径
    db/postgresql/V1__...sql ... V34__...sql
    db/rollback/V2__...down.sql ... V34__...down.sql
    db/generated/postgresql/current.up.sql
    db/generated/mysql/current.up.sql
    db/generated/gaussdb/current.up.sql
    db/generated/kingbasees/current.up.sql
    db/mysql/V1__guliangiam_schema_init.sql
    db/gaussdb/V1__guliangiam_schema_init.sql
    db/kingbasees/V1__guliangiam_schema_init.sql
    db/seeds/V1__guliangiam_seed_init.sql
    deploy/release/v1-checksums.sha256
    internal/bootstrap/schema_sql/V1__...sql ... V34__...sql
    internal/bootstrap/rollback_sql/V27... V33... V34...
    internal/bootstrap/seed_sql/V1__guliangiam_seed_init.sql
    internal/bootstrap/seed_sql/V2__admin_profile_enrich.sql
    contracts/schema/history/active/V1/ ... V34/
    contracts/schema/*.yaml                      # 折叠时声明源快照（fold-input 副本）
    contracts/registries/                        # 折叠时相关注册表副本（open-items/env 等）
  ledger/
    schema_migrations.<db-alias>.csv             # 每个仍需保留的共享 dev 库只读导出
    schema_migrations.<db-alias>.data-only.sql   # 可选 pg_dump --data-only 备份
  wip-evidence/
    dba-sandbox-4239d49/                         # 半注册 V35、git status/diff、缺失对象等证据（脱敏）
  evidence/
    replay-old-chain/                            # 旧链全新重放与数据等价矩阵证据（实施时产出）
    replay-new-chain/
    gates/
```

命名规则：归档根目录 = `db/archive/<fold-epoch-lowercase>/`；若同一纪元需要重做，使用 `-r2` 后缀并在 MANIFEST 说明，**不得覆盖**第一版归档。

### 3.2 归档清单生成与校验（实施命令，本轮不执行）

```bash
FOLD=db/archive/dev-baseline-fold-20261221
mkdir -p "$FOLD/files"
# 1) 按 3.1 清单复制（保留相对路径），建议用 cp -a --parents 或 rsync -R
# 2) 生成 SHA256SUMS
( cd "$FOLD" && find files ledger wip-evidence evidence -type f -print0 2>/dev/null \
    | sort -z | xargs -0 sha256sum > SHA256SUMS )
# 3) 实施验收必须 RC=0
( cd "$FOLD" && sha256sum -c SHA256SUMS )
```

`FOLD-MANIFEST.yaml` 至少包含：

- fold id、创建时间（实施实际时间）、批准证据（用户 2026-12-21 选择方案 A、确认无生产 V1–V34 的任务记录链接/摘要）；
- pre-fold commit 完整 SHA 与 tree SHA（**实施时填写真实值**；须先完成第 9.1 的远端核对，不得使用 `4239d49`/`1a8d1d94`/`43f4ec2` 中任何未核实值直接冒充）；
- 归档文件数、SHA256SUMS 文件名与校验结果、注解标签名；
- 旧→新编号映射（34+2 units → 2 units；文件路径映射表）；
- 旧账本导出文件清单（库别名、导出时间、账本 kind/version 集合、行数）；
- V31/V32 DML 等价矩阵结论位置；
- 恢复步骤摘要与 `RESTORE.md` 路径；
- 未验证边界（无真实账本导出、无 MySQL/国产库实机、E2E 待跑等）。

### 3.3 旧账本（数据库内事实）只读导出

仓库无法凭空生成账本。对每个仍需保留的共享 dev/CI 库，实施时用**只读账号**执行（DSN 不落盘、不写入 MANIFEST，仅记录库别名与主机逻辑名）：

```bash
psql "$OLD_DEV_DSN" -v ON_ERROR_STOP=1 -Atc "SELECT current_database(), version();"
psql "$OLD_DEV_DSN" -v ON_ERROR_STOP=1 -c "\copy (SELECT kind,version,name,checksum,applied_at,execution_ms FROM guliangiam.schema_migrations ORDER BY kind,version) TO 'ledger/schema_migrations.<db-alias>.csv' CSV HEADER"
pg_dump --data-only --table=guliangiam.schema_migrations "$OLD_DEV_DSN" \
  -f "$FOLD/ledger/schema_migrations.<db-alias>.data-only.sql"
```

导出文件可能含库名/账号路径信息，提交前人工复核；**禁止把 DSN、口令、`.env` 复制进归档**。若实施时无任何可用旧库 DSN，MANIFEST 必须写明「账本导出缺失」，不得声称已保留真实账本；此时旧库恢复仅能依赖各库自身备份。

### 3.4 与 `deploy/release/v1-checksums.sha256` 的关系（补充问题专项）

- 该文件是**发布就绪门禁**的冻结清单（OPEN-API-57 工具链），固定记录 5 个结构 V1 产物 + `active/V1` 树哈希，并扫描部署配置中的 drift 开关；它不是迁移链的一部分，也不被运行期加载。
- 折叠后 PG V1 从「旧 145 表冻结基线 + V2..V34 增量」变为「175 表单文件全量基线」，`active/V1` 目录整体重新冻结，**6 个哈希全部会变**；因此：
  1. C1 归档提交先把旧清单复制到 `files/deploy/release/v1-checksums.sha256`；
  2. C2/C3 完成生成物更新后运行 `python3 scripts/release/check_release_readiness.py --write-manifest` 重生成，再以默认模式跑至 RC=0；
  3. DB 工程师沙箱 `4239d49` 上的该文件 drift 与半注册 V35 同源可疑，**不得在未核查前手工改哈希或 `--write-manifest` 掩盖**；先按第 9.1 稳定 HEAD。
- 建议（纳入折叠同一变更的脚本改造）把 seed V2 基线与 `migration-chain.yaml` 加入发布清单覆盖；该扩展属于工具代码变更，在提交 C2 或 C3 中独立成块并补 pytest/手工验证记录。

### 3.5 可恢复方式（三条路径，写入 `RESTORE.md`）

1. **Git 标签恢复（首选代码路径）**：折叠合并前在稳定的 pre-fold 提交打**注解标签**（本轮不执行；推送标签需用户另行明确授权）：

   ```bash
   git tag -a pre-dev-baseline-fold-20261221 <verified-pre-fold-sha> \
     -m "Pre dev-baseline-fold DEV-BASELINE-FOLD-20261221; V1..V34 + data V1/V2"
   # 隔离演练：
   git worktree add <pre-fold-worktree-dir> pre-dev-baseline-fold-20261221
   # 在隔离 PG18 库按该 worktree 的 AGENTS §6 重放旧链 V1..V34 + seed，验证可恢复
   ```

2. **归档目录恢复**：在恢复分支按 `RESTORE.md` 用 `cp -a --parents files/<repo-path> <repo-path>` 逐个还原，还原后 `sha256sum -c SHA256SUMS` 与 `bash scripts/check-migrations.sh`（旧链版本）核验；归档副本只用于追溯与恢复分支，**不得在 develop 活动目录与新链并存**。
3. **数据库恢复**：in-place 重建前必须 `pg_dump -Fc` 全库备份；失败时 `pg_restore --clean --if-exists`（或按运维 `docs/operations/backup-and-dr.md`/`rollback.md` 执行）；蓝/绿方案直接把应用 DSN 切回保留的旧库。
4. **恢复演练是合并前必须项**：至少在隔离库完成一次「从标签 worktree 重放旧链」与一次「从 `pg_dump -Fc` 恢复」的桌面+实操演练并记录耗时；未演练则在 MANIFEST 标记回滚未验证。

---

## 4. 新 V1/V2 的确定性生成与零丢失保证（问题 3）

### 4.1 结构 V1 生成步骤（实施 Runbook 摘要）

```bash
# 前置：C1 归档提交已合入折叠分支，SHA256SUMS 校验 RC=0，标签已在本地存在
# 1) 移走活动旧快照（移动到归档 files/ 已在 C1 以复制方式完成；确认归档校验后再删除活动副本）
git rm -r contracts/schema/history/active/V1 ... contracts/schema/history/active/V34
# 2) 由当前 YAML 重新冻结全量基线（active/V1 不存在时才允许）
python3 scripts/gen_schema.py --initialize-active-baseline
# 3) 全量重渲染四方言与 Go/TS 类型
python3 scripts/gen_schema.py --all
# 4) 零差异/对等门禁
python3 scripts/gen_schema.py --check
bash scripts/check-generated-zero-diff.sh
python3 scripts/check-schema-parity.py
```

确定性等价核对（证据入 `evidence/replay-new-chain/`）：

- 新 PG `db/postgresql/V1__guliangiam_schema_init.sql` 与归档的旧 `db/generated/postgresql/current.up.sql` 做**结构等价**比对：先直接 `cmp` 留证；若仅生成器头注释/banner 不同导致字节不一致，用去除 banner 的归一化 `diff` 与 SQL 语句级 catalog 对比证明；不得手工编辑生成文件去凑哈希。
- 新 `db/mysql/V1__...sql`、`db/gaussdb/V1__...sql`、`db/kingbasees/V1__...sql` 分别与归档的对应 `db/generated/<dialect>/current.up.sql` 比对（同源渲染，预期一致或仅 banner 差异）。
- 新 `active/V1` 与 `contracts/schema/*.yaml` 由 `check-active-schema-history.py` 与零差异门禁证明一致。

### 4.2 V31/V32 结构内 DML 的数据效果矩阵（最关键的语义风险）

旧链执行顺序是**全部 structure（含 V31/V32）先于全部 data（V1/V2）**：

- V31 是 `UPDATE user_profiles p SET organization_id = u.organization_id FROM users u WHERE ... p.organization_id IS NULL`（`scripts/check-migrations.sh:300` 白名单正则）；
- V32 是向 `casbin_rules` 插入 `built-in-admin/users/admin` 精确策略，其行依赖 `SELECT ... FROM` 内置 enforcer（`:303-305`）。

因此在**全新空库**旧链重放时，V31 执行点 `users` 尚无种子行、V32 执行点 enforcer/内置角色可能尚未由 data V1 注入，二者很可能均为 0 行 no-op；但在历史 dev 库前向升级时它们有真实回填/补权效果。折叠只服务「全新重放 + 显式重建」，仍须用证据闭环：

1. **旧链参照库**：隔离 PG18 全新库重放归档/标签旧链 `V1..V34` + data V1/V2（`validate_schema_replay.sh` 或 `cmd/migrate up --seed`），在 V31/V32 执行前后、全链结束后分别采集：
   - `user_profiles.organization_id IS NULL` 计数与总数；
   - `casbin_rules` 中 `ptype='p' AND v0='built-in-admin' AND v1='built-in' AND v2='users' AND v3='admin'` 行数与完整行哈希；
   - 核心种子表（organizations/users/user_credentials/user_profiles/casbin_*/providers/app_* 等）count 与排序内容指纹。
2. **新链库**：全新隔离库执行 `(structure,1)` + `(data,2)`，采集同口径数据。
3. **比对裁决**：
   - 若证明 V31/V32 在全新旧链也是 no-op、终态数据全部由旧 data V1/V2 产生，则新 V2 仅做种子合并，不额外加入 V31/V32 语句，MANIFEST 附计数证据；
   - 若存在残留数据效果（例如 V32 的 `ON CONFLICT` 目标在种子中未覆盖），则把其**幂等最终形态**按「V31 回填 → V32 策略 → 旧 seed V1 → 旧 enrich V2」的来源顺序合并进 `V2__guliangiam_seed_baseline.sql`，每段保留来源注释（如 `-- merged-from: structure V32 (approved narrow DML exception)`），仍须满足无 DDL、全部幂等、外键用业务键子查询。
4. 折叠后活动 YAML 中的 `migration_backfill`（`contracts/schema/20_identity.yaml`）与 `migration_dml.versions:[32]`（`contracts/schema/30_authz.yaml`）元数据：因对应增量版本已归档，应在同一折叠变更中转换为纪元兼容形态或从活动声明移除（原貌保留在归档 `files/contracts/schema/*.yaml`），并同步 `check-migrations.sh` 的 V31/V32 专属白名单，避免门禁继续寻找已不存在的活动版本。

### 4.3 V2 种子合并的内容与安全约束

- 文件头必须满足更新后的契约：`-- @seed-chain: authored file=V2__guliangiam_seed_baseline.sql`。
- 合并顺序固定：经矩阵确认的 V31/V32 必要效果 → 旧 `V1__guliangiam_seed_init.sql` → 旧 `V2__admin_profile_enrich.sql`（后者以内容并入新文件，**原不可变文件在归档中原样保留、不编辑**；这是经批准的「合并后继者」，不是改写历史文件）。
- 保持全部 INSERT 幂等（`ON CONFLICT`/业务键子查询）、无 DDL、无新增真实个人信息；开发哨兵口令与 Argon2id 哈希常量（`internal/bootstrap/migrate.go:145-150`）保持既有种子事实，禁止写入日志/API/前端产物；生产哨兵检测逻辑不变。
- 合并后必须在隔离库**连续导入两次**验证幂等（第二次 0 新增、账本不新增行、`applied_at` 不变）。

### 4.4 四方言、RLS、加密列、FK/索引、lifecycle 零丢失

| 维度 | 保证手段 | 合并前要求 |
|---|---|---|
| 表/列/类型 | 同一 YAML 源 + `check-schema-parity.py` + 新 V1 与归档 `current.up.sql` 结构等价比对 | 必须 |
| 索引/FK/CHECK/唯一约束 | PG catalog 对比（`pg_indexes`、`pg_constraint`、`pg_check_constraints`）新旧链 175 表对象集合一致；`check-fk-coverage.py`、`check-redundant-index.py` 结果与折叠前基线**逐行一致**（当前二者为 RC=1 的 M-003 既有红灯，折叠不得新增/消除，除非 M-003 经裁决同批处理并在 MANIFEST 列明语义差异） | 必须（无差异） |
| RLS | `bash scripts/check-rls.sh`（实测口径曾为 170 表 ENABLE+FORCE）、`python3 scripts/check-rls-policy-content.py`；新旧库 `pg_policies` 定义对比；跨租户拒绝用例 | 必须 |
| 加密列 | `python3 scripts/check-encrypted-columns.py`；密文列 `*_sealed`、`XxxSet/XxxMasked` 契约不回退；缺 `ENCRYPTION_KEY_CURRENT` 的测试按 M-001 隔离处理 | 必须 |
| lifecycle | `python3 scripts/check-lifecycle-coverage.py` 与 `contracts/schema/lifecycle.yaml` | 必须 |
| 回滚产物 | 新 V1 按 ADR-022 决策 8 forward-only 不生成 down；旧 V2..V34 down 全部归档仅服务旧链恢复；新种子 V2 不提供自动 down（回退走库恢复/蓝绿） | 必须（文档说明） |
| MySQL 8.4 | 新 `db/mysql/V1` 在隔离 MySQL 8.4 重放（`scripts/dev/replay_mysql_schema.sh`，必要时 `verify_mysql_runtime.sh`）；能力边界遵守 OPEN-API-105/106/031 | 必须（重放 RC=0） |
| GaussDB/openGauss、KingbaseES | 生成物 parity 与 `gen_schema --check` 必须；无真实实例时 **OPEN-API-112 保持 open**，不得宣称实机兼容 | 静态必须，实机待补 |

Catalog 对比建议固化为 `scripts/dev/` 下的只读对比脚本或本次证据 SQL（实施时新增，属折叠交付的一部分）：对 `pg_class/pg_attribute/pg_index/pg_constraint/pg_policy/pg_proc/pg_trigger` 按 schema `guliangiam` 导出排序后 diff，输出存入 `evidence/`。

---

## 5. 开发库处理裁决：只读预检 + 显式重建（问题 4）

### 5.1 裁决

**不做强制静默 reset、不做 baseline-pin 执行器特性，采用「只读预检脚本 + 显式确认重建脚本 + 执行器 fail-closed」组合。**

- 方案 A 的前提是无生产 V1–V34，折叠本质是开发期 rebaseline；baseline-pin（让新执行器接受旧版本集合并钉到新基线）属于 DB 工程师方案 B，需要新增账本 kind/钉版本语义与双轨识别，与「开发期一次性折叠」目标不匹配，本轮不立项。
- 服务启动与 `cmd/migrate up` **绝不自动 DROP/reset/改账本**；完整性校验「只报告、不修复」的既有原则不变。

### 5.2 旧账本 fail-closed 语义

新二进制连接旧链库时（任一旧签名命中：`structure:2..34`、`data:1 guliangiam_seed_init`、`data:2 name=admin_profile_enrich` 旧 checksum）：

1. `detectLegacyPreFoldLedger` 返回 `LEGACY_PRE_FOLD_LEDGER_DETECTED`，错误详情包含：检测到的版本集合、期望的新纪元集合、三条处置入口（运行预检、运行显式重建、恢复 pre-fold 标签/备份）；
2. 该错误在 drift 重放与 pending 执行之前返回，因此 `ALLOW_CHECKSUM_DRIFT=true`（含非生产隐式默认）无法触发任何旧版本重放；生产 drift 开关本就禁止；
3. 严格完整性模式下服务拒绝监听（现有行为）；`BOOTSTRAP_INTEGRITY_STRICT=false`（仅非生产）也**不得**跳过纪元不匹配——纪元识别属于镜像/账本兼容性而非完整性装饰检查；
4. 新账本（仅两行）被旧二进制连接时，旧 `VerifyLedger` 会报大量「applied version is not present in this image / checksum drift」，同样 fail-closed；文档明确**不支持新旧交叉组合**。

### 5.3 两个脚本设计（本轮仅设计，实施时创建）

**`scripts/dev/preflight_baseline_fold.sh`（只读，无任何写操作）**

- 输入：`DATABASE_URL`（或 `APP_DATABASE_URL`）；可选 `EXPECT_DATABASE_NAME`。
- 输出：`SELECT current_database(), current_user, version()`；`APP_ENV` 判定（生产直接拒绝并退出 3）；账本是否存在、kind/version/name/checksum 清单；用户表数量（预期约 175 张 `guliangiam.*` 表，以实测为准）；分类结论：
  - `EMPTY`（无账本/无业务表）；
  - `NEW_FOLD`（恰为 `(structure,1)` + `(data,2)` 且 checksum 与镜像一致）；
  - `LEGACY_PRE_FOLD`（命中旧链签名，退出码 2，打印重建/恢复指引与账本导出命令）；
  - `UNKNOWN_DRIFT`（版本集合不属于任一纪元，退出码 4，转人工）。
- 顺带生成第 3.3 节的账本 CSV 导出命令提示（或在调用者显式提供 `--export-dir` 时执行 `\copy`，仍为只读事务）。

**`scripts/dev/rebuild_dev_baseline_fold.sh`（显式破坏性，多重确认）**

- 必填环境变量：`ALLOW_SCHEMA_RESET=1`、`CONFIRM_BASELINE_FOLD=DEV-BASELINE-FOLD-20261221`、`EXPECT_DATABASE_NAME=<目标库精确名>`、`DATABASE_URL`；建议同时接受 `APP_DATABASE_URL`/`MIGRATION_DATABASE_URL`/`APP_DATABASE_ROLE`/`MIGRATION_DATABASE_ROLE` 以复用 `verify_startup_scenarios.sh` 的最小权限模型。
- 执行前：核对 `current_database() = EXPECT_DATABASE_NAME`；拒绝 `APP_ENV=production` 与未登记的高危库名（可选白名单后缀 `_dev/_test/_verify/_fold`）；强制先执行 `pg_dump -Fc` 到调用者指定目录（或优先指引蓝/绿新建库）。
- 推荐路径（蓝/绿）：创建 `<db>_fold_<YYYYMMDDHHMM>` 新库 → 在新库 `migrate up --seed`（或 `go run . -migrate -seed`）→ 跑 verify 与冒烟 → 调用方自行切换 DSN；旧库保留至少一个观察周，不自动删除。
- 一次性隔离库路径：`DROP SCHEMA guliangiam CASCADE`（需 `ALLOW_SCHEMA_RESET=1`，沿用 `validate_schema_replay.sh` 既有约定）→ 重新 V1→V2 → 校验账本恰好两行。
- 脚本不得在服务启动路径被自动调用；CI 中仅允许对新建隔离库使用。

### 5.4 失败回退矩阵

| 场景 | 回退动作 |
|---|---|
| 蓝/绿新库验证失败 | 应用 DSN 切回保留的旧库；新库保留供排障或显式删除 |
| in-place 重建失败 | 用重建前 `pg_dump -Fc` 执行 `pg_restore` 恢复到原库 |
| 折叠代码/镜像缺陷 | `git revert -m 1 <fold-merge-sha>` 或重新部署 `pre-dev-baseline-fold-20261221` 标签构建；数据库侧用旧库/备份恢复（旧二进制不接受新折叠账本） |
| 旧链需重新取证 | 从标签 worktree 或 `db/archive` 在隔离库重放旧 V1..V34 + data V1/V2 |
| 共享 dev 库已被新二进制拒绝启动 | 按预检分类选择重建或恢复；禁止用 `ALLOW_CHECKSUM_DRIFT`/`INTEGRITY_STRICT=false` 强行启动 |

---

## 6. 门禁与验收清单（问题 5）

### 6.1 合并前必须在折叠分支候选提交 + 全新折叠库完成

**A. 归档与可追溯**

- [ ] C1 归档提交独立存在；`SHA256SUMS` 生成并 `sha256sum -c` RC=0；`FOLD-MANIFEST.yaml`/`RESTORE.md` 齐全；
- [ ] 真实 pre-fold SHA 已核实并打本地注解标签；至少一次标签 worktree 旧链隔离重放演练与一次 `pg_dump -Fc | pg_restore` 演练（可与 DBA/测试协作，证据入 `evidence/`）。

**B. 静态门禁（全部 RC=0，除明确登记的既有红门外不得新增红灯）**

```bash
python3 -m pip install -r scripts/requirements.txt
bash scripts/check-migrations.sh
python3 scripts/check-active-schema-history.py
for d in postgresql mysql gaussdb kingbasees; do python3 scripts/gen_schema.py --dialect "$d" --check || exit 1; done
bash scripts/check-generated-zero-diff.sh
python3 scripts/check-schema-parity.py
bash scripts/sync-seed-mirror.sh && git diff --exit-code -- internal/bootstrap/seed_sql
python3 scripts/release/check_release_readiness.py            # 重生成清单后 RC=0
python3 scripts/check-registry-sync.py --strict               # 若新增/改动注册表
bash scripts/check-layers.sh
bash scripts/check-module-boundaries.sh --strict
```

注意：`check-fk-coverage.py`、`check-redundant-index.py`、`check-schema-evolution-audit.py` 在 `43f4ec2` 上当前为 RC=1（M-003/M-004）。折叠是**零语义差异**时，这三个脚本的结果必须与折叠前完全一致并在 MANIFEST 记录「既有红灯、非折叠回归」；其中 M-004 属检查器误报，建议先独立修复（第 7 节）。不得通过调高 `known-red.yaml` 基线使折叠变绿（evolution-audit 当前 `baseline_failures: 0`）。

**C. Go 构建、账本与执行器测试**

```bash
go build ./... && go vet ./...
go test ./internal/platform/db/... ./internal/bootstrap/... ./cmd/migrate/...
```

必须新增/更新并通过的用例：

1. 折叠镜像恰好 `(structure,1)` + `(data,2)`，名称/SQL/checksum 与嵌入文件一致；
2. 全新库 V1→V2 成功；二次 `up --seed` 幂等（账本仍两行、`applied_at` 不变）；
3. checksum 负例：篡改 V1/V2 内容 → verify RC≠0；未知版本 V999 → 拒绝；同 kind 缺口 → ledger gap；
4. **旧链账本负例（最高优先）**：构造含 `structure:2..34`/`data:1`/旧 `data:2` 的账本，断言返回 `LEGACY_PRE_FOLD_LEDGER_DETECTED`，且在 `ALLOW_CHECKSUM_DRIFT=true` 与非生产隐式漂移下均**不发生** replay/修复/写账本；
5. `SCHEMA_CONTENT_HASH` 新钉值夹具更新；`StructureContentHash` 只含 structure:1；
6. 空库裸启动 fail-fast、已初始化折叠库裸启动跳过迁移但完整性通过（AGENTS §4.3 四场景）。

**D. 真实 PostgreSQL 18 隔离库（禁止指向 dev 库；先 `SELECT current_database()` 核对）**

```bash
ALLOW_SCHEMA_RESET=1 DATABASE_URL='postgres://.../<fold_isolated_db>' \
BOOTSTRAP_ADMIN_PASSWORD='<测试口令>' bash scripts/dev/validate_schema_replay.sh
go run ./cmd/migrate up --seed -dsn "$DATABASE_URL"
go run ./cmd/migrate verify            # 期望新纪元 2 units PASS（以实际命令输出为准）
# 账本核对：SELECT kind,version,name FROM guliangiam.schema_migrations ORDER BY kind,version;
ALLOW_SCHEMA_RESET=1 DATABASE_URL=... APP_DATABASE_URL=... MIGRATION_DATABASE_URL=... \
APP_DATABASE_ROLE=... MIGRATION_DATABASE_ROLE=... \
  bash scripts/dev/verify_startup_scenarios.sh
bash scripts/check-rls.sh
python3 scripts/check-rls-policy-content.py
python3 scripts/check-encrypted-columns.py
python3 scripts/check-lifecycle-coverage.py
```

前置依赖：`validate_schema_replay.sh` 的静态扫描器红灯（M-002）必须先修复合入，或折叠分支包含经评审的同一修复（推荐前者，保持提交边界）。

**E. 数据等价与种子**

- [ ] 旧链参照库 vs 新链库的 catalog 与核心数据指纹对比完成，V31/V32 no-op/合并结论有证据（4.2）；
- [ ] 管理员存在、凭据非空、强制改密标记与哨兵哈希符合 AGENTS §3；种子重复导入幂等。

**F. MySQL 8.4**

- [ ] `bash scripts/dev/replay_mysql_schema.sh` 在全新 MySQL 8.4 隔离实例 RC=0；如运行期脚本可用则 `verify_mysql_runtime.sh`；MySQL 审计链边界遵守 ADR-031。

**G. HTTP E2E 与探针（折叠直接改启动/种子/嵌入，列为合并前必须）**

```bash
# 46 例 HTTP E2E（在折叠候选后端 + 全新折叠库上）
E2E_BASE_URL=http://127.0.0.1:8001 node tests/e2e/http/api-e2e.mjs
# 期望 46/46 PASS；若 F7/F8 等失败，必须提供同一候选 SHA 在折叠前对照库的同源失败证据 + 独立工单，
# 否则折叠不得宣称验收通过，且不得合并（或经用户显式风险接受后合并，但阻断任何共享环境重建）。

# 6 场景探针矩阵（注意：是 probe-01..06 六个场景，不是 6 个 HTTP 端点；脚本自管 API 进程与 Redis）
python3 tests/e2e/http/health_probe_matrix.py \
  --bin <e2e-bin-dir>/guliangiam --env-file <e2e-env-file> \
  --redis-server <redis-dist>/src/redis-server \
  --redis-cli <redis-dist>/src/redis-cli \
  --out .trae/documents/2026-12-21-fold-probe-matrix/probe-matrix.json
```

**H. 前端**

- 结构终态表/列不变，预期生成 TS **零 diff**；仍须至少 `pnpm --dir web typecheck && pnpm --dir web build`（生成器零差异门禁依赖前端格式化工具链）；若有 TS diff，则跑全量 `typecheck/lint/format:check/test --run/test:coverage/build` 与 `check-frontend-coverage.py`、`gen_frontend_registry.py --check`、`check-i18n-keys.py`、`check-ui-wiring.py`。

**I. 文档/注册表门禁（第 8 节改动完成后）**

```bash
python3 scripts/gen_registry_md.py --check
python3 scripts/gen_traceability.py --check
python3 scripts/gen_database_dictionary.py --check
python3 scripts/check_sdlc_docs.py --root docs
SQL_CHECK_DSN=postgres://... RUN_CODE_CHECKS=1 bash scripts/verify-docs.sh
```

注意 M-003/M-004 未修复时 `verify-docs.sh` 可能 RC=1；按第 7 节顺序先合 M-004，M-003 按裁决处理或带显式豁免记录。

### 6.2 可在合并后、但阻断共享 dev 重建与任何发布裁剪

- GaussDB/openGauss、KingbaseES 真实实例兼容（OPEN-API-112 保持 open）；
- 全量 `-tags=integration -p=1 ./...` 的剩余包级红灯治理（M-001：测试夹具/共享库污染/时间敏感断言），但迁移、bootstrap、平台 db、cmd/migrate、RLS、DSAR 等**折叠关键包**必须在合并前于隔离 PG18 跑绿；
- 归档在团队共享盘/远端的异地副本与保留期限确认；
- 运维文档桌面演练后的实操打磨。

---

## 7. 与 M-001/M-002/M-003/M-004 的关系与提交切分（问题 7）

总原则：**折叠分支只做折叠**；测试治理、检查器修复、索引语义修复各自独立提交/PR，禁止一个提交混多种变更。

| 项 | 性质 | 与折叠的关系 | 建议顺序 |
|---|---|---|---|
| M-002 | `scan_arbiter_targets.py` 抽模块 + 5 个 pytest + exit 3/4 fail-closed；修复 `validate_schema_replay.sh` 静态扫描 RC | **折叠重放验收的直接前置**，独立先合 | 1 |
| M-004 | `check-schema-evolution-audit.py` CTE 别名作用域误报（`picked.delivery_id` 被误判为物理列）；补正负 pytest；**不得调 baseline** | 使折叠分支 `verify-docs.sh` 与静态门不被误报阻断；独立先合 | 2 |
| syslog 时间断言 | `internal/infra/audit/syslog_test.go:47-55` 宽泛 `NotContains(line,"1 20")` 在特定日期/小时窗口（如 RFC3164 `Dec 21 20:..`）误失败；UTC 与其他时段通过 | 独立小修（精确断言 RFC3164 时间戳格式或注入时钟），可与 M-001 测试质量批同列，**不得混入折叠提交** | 3 |
| M-001 | DBTX 测试缺 DSN 应 skip、PG18 隔离 4 例、CI integration 全量调度与 `-p=1`、DBTX 不得 SKIP 守卫、OPEN-API-125 不关闭 | 测试治理独立 PR；折叠只要求关键包与隔离重放绿，不把全量 13 红灯作为折叠阻断，也不谎报全绿 | 4 |
| M-003-A/B | 7 个 FK 缺前导支撑索引 + 1 个冗余索引（`notification_delivery_attempts` 索引被唯一约束最左前缀覆盖） | **二选一裁决**：(a) 折叠前作为旧链正式 `V35` 完成注册/生成/回滚/EXPLAIN 证据并合入，则归档范围改为 V1..V35，新基线吸收其终态，MANIFEST 单列「含 M-003 语义差异」；(b) **推荐**：折叠保持零语义差异（归档 V1..V34），M-003 在折叠后以新纪元 `structure:V2` 走完整 Schema 声明流（改 YAML → 生成增量/down → 快照 → EXPLAIN/门禁）。DB 沙箱中的半注册 V35 不得直接带入（见第 9 节） | 5 或折叠后 |

折叠分支内建议的提交边界（每提交可独立评审、可单独 revert）：

1. **C1 archive only**：新增 `db/archive/dev-baseline-fold-20261221/`（旧链复制、SHA256SUMS、MANIFEST 骨架、RESTORE、账本导出与 WIP 证据）；不动任何活动文件；门禁应保持原状 RC。
2. **C2 structure rebaseline**：移走活动 `active/V1..V34` 与旧结构产物；初始化新 `active/V1`；重生成 PG/MySQL/Gauss/Kingbase V1、`current.up.sql`、Go/TS 类型；更新 `migration-chain.yaml` 与 release 清单机制（含种子/纪元清单纳入清单的脚本变更）；`check-migrations.sh`/`check-active-schema-history.py` 纪元规则。
3. **C3 data baseline + executor**：合并 `V2__guliangiam_seed_baseline.sql` 与镜像；重塑 `migrations` 切片/embed；纪元感知 `VerifyMigrationSet`、legacy 检测与错误码；`sync-seed-mirror.sh` 与种子门禁改造；preflight/rebuild 脚本。
4. **C4 tests**：纪元/连续性/账本负例/legacy 不可被 drift 放行/幂等/四场景/数据等价对比脚本与证据。
5. **C5 docs & generated governance**：ADR-022、AGENTS.md、DBD-004、DBD-008、DES-017、运维四文档、CHANGELOG、open-items/env 注册表及全部生成文档/RTM/数据字典/`.env.example`。
6. **C6 acceptance evidence（可选）**：把脱敏后的验收报告/清单索引放入 `.trae/documents/`（若该目录被 gitignore 则仅作为任务交付物，不强行入库；以实施时 `git check-ignore` 为准）。

---

## 8. 文档与治理变更清单（问题 6）

| 文件/生成物 | 变更性质 | 要点 |
|---|---|---|
| `docs/adr/ADR-022-...md` | 受控修订：新增决策 9 + 版本行（建议 1.2.0，日期 2026-12-21） | 记录折叠纪元、用户批准与无生产前提、双链编号口径（structure:1 / data:2、kind 作用域、structure 下一版 V2）、旧链归档与标签、旧账本 fail-closed 与不静默升级、V1 forward-only 不变、V31/V32 例外在新纪元的处置、恢复演练要求；保留历史条文与 1.0.0–1.1.0 版本记录，不抹痕；status/approver 仍按文档治理由责任人流转，AI 不代签批准 |
| `AGENTS.md` | 同一变更修订不变量 1/6、§4.1 Schema/种子流、§4.3（如涉及脚本变量）、§7 记忆 | 增补折叠纪元例外：活动种子基线为 `db/seeds/V2__guliangiam_seed_baseline.sql`（旧 V1 与 data-enrich V2 已归档不可变）；structure 纪元基线 V1、下一版 V2；纪元清单 `contracts/registries/migration-chain.yaml`；旧账本 LEGACY 拒绝与重建入口；更新「种子只改 V1、禁止新增版本」的旧表述为纪元内规则；保留生产哨兵与 data-enrich 历史不可变的事实陈述 |
| `docs/database/physical-model.md`（GL-IAM-DBD-004） | 受控修订 | 重写约 `:172-209` 的迁移链段：当前事实为 V1–V34（非 V1–V28）；折叠后期望账本两行、编号作用域、legacy 诊断、归档/恢复、四方言边界；更新自身版本表与 baseline |
| `docs/database/notification-model-proposal.md`（DBD-008） | 仅溯源修订 | 通知表（V34 落地，源 `contracts/schema/80_governance.yaml`）已并入折叠 V1；旧 V34 路径与归档标签；不改通知模型结论；按文档控制升版本行 |
| `docs/design/infrastructure/notification.md`（DES-017） | 仅实现引用修订 | 迁移引用从活动 V34 改为折叠 V1 + 归档路径；设计语义不变 |
| `docs/operations/deployment.md`、`runbook.md`、`rollback.md`、`backup-and-dr.md` | 增补 | 折叠后部署顺序（先迁移后应用不变）、`LEGACY_PRE_FOLD_LEDGER_DETECTED` 处置、preflight/rebuild 脚本用法、蓝/绿与 `pg_dump`/`pg_restore`、标签/归档恢复、新旧二进制-账本兼容矩阵 |
| `CHANGELOG.md` | 新增条目（`[Unreleased]` 产品变更区；如修订开发规范版本再动「文档版本沿革」表） | 开发期基线折叠、归档位置、dev 库需显式重建、无生产影响声明、回滚入口、M-003/M-004 等前置项链接；一行摘要指向 ADR-022 与纪元清单，不复制实现叙事 |
| `contracts/registries/open-items.yaml` | 只补证据/备注，**不关闭** | OPEN-API-57（发布就绪/生产基线与恢复演练）：折叠与 release 清单重生成是开发期证据，不满足生产首版基线与备份恢复演练关闭条件；OPEN-API-125（M-001/测试治理）保持 open；OPEN-API-105/106/112 边界不变；如新增折叠专项开放项（如「共享 dev 库账本导出/重建完成」）按注册表 schema 登记并给可复验关闭条件 |
| `contracts/registries/env.yaml` + `.env.example` | 按需新增/核对 | `CONFIRM_BASELINE_FOLD`、`EXPECT_DATABASE_NAME`（dev 脚本确认变量）；核对 `ALLOW_SCHEMA_RESET` 是否应登记（当前未检索到）；改后 `python3 scripts/gen_env_vars.py` 与 `check-registry-sync.py --strict` |
| `docs/traceability-matrix.md`、`docs/generated/**`（注册表 MD、数据库字典、open-item-registry、errors/env 等） | 纯生成物 | 由 `gen_traceability.py`/`gen_registry_md.py`/`gen_database_dictionary.py`/`gen_env_vars.py` 重生成，禁止手改；RTM 中 ADR 数量变化（若 ADR-022 升版不新增 ID 则数量不变；若新增 ADR-046 记录折叠则必须重生成并在本文同步——**推荐用 ADR-022 新决策而非新 ADR**，避免 ID 膨胀） |
| `contracts/registries/migration-chain.yaml` | 新增注册表（推荐） | 见 2.4；同步注册表索引/生成器 |

文档门禁统一按第 6.1-I 执行；过程证据（本设计、验收报告、探针 JSON）放 `.trae/documents/`，不得写入 `docs/` 根目录（`scripts/check-docs-root.py`）。

---

## 9. HEAD 不一致、V35 半注册与「先稳定还是先设计」（补充问题专项）

### 9.1 结论：设计可以先行（本文已完成，全程只读）；**实施必须先稳定基线，再切折叠分支**

三个 SHA 的关系在本沙箱无法判定：本工作区 `43f4ec2`（`Develop (#11)`，干净，链尾 V34、无任何 V35 文件）；DB 工程师沙箱 `4239d49`（存在半注册 V35 与 release drift）；其文档称 P0 基线 `1a8d1d94`（该对象在本沙箱不可见，历史 bundle 校验曾报缺对象）。实施第一步（只读）：

```bash
git fetch origin --tags
git rev-parse origin/develop
git log --oneline --decorate -8 origin/develop
# 核对 43f4ec2 / 4239d49 / 1a8d1d94 是否存在于 origin 拓扑：
for s in 43f4ec2 4239d49 1a8d1d94; do git cat-file -t "$s" 2>/dev/null && git log -1 --oneline "$s"; done
# 在 DB 工程师沙箱核查 V35 来源：
git status --short
git log --oneline -5 -- db/postgresql/V35* internal/bootstrap/schema_sql/V35*
git diff -- <V35 相关路径>      # 未提交内容
```

并检查 `artifacts/patches/db-persistence/` 中 `0019-feat-update-workspace.patch`、`0027-chore-artifacts-bundle.patch`（检索可见 V35/checksum 相关命中）是否为 V35 补丁来源；共享盘《PLAN-A-IMPACT-INVENTORY.md》同步后与其逐项对账。

### 9.2 V35 处置裁决

**不得「补注册半注册 V35」后直接折叠，也不得把它静默删除。** 按核查结果二选一：

1. **V35 = 未完成的 M-003 索引修复 WIP（默认判断，需核查证实）**：
   - 先把 V35 的 SQL/embed/测试期望、`git status`/`git diff`、失败测试输出脱敏复制到 `db/archive/dev-baseline-fold-20261221/wip-evidence/dba-sandbox-4239d49/`（C1 归档提交的一部分）；
   - DB 工程师在其沙箱丢弃该未提交半状态或转移到独立 WIP 分支（由其本人执行，本 Agent 不跨沙箱改文件），回到与 `origin/develop` 一致的干净提交；
   - M-003 走第 7 节推荐路径：折叠后以新纪元 `structure:V2` 正式实现。
2. **V35 = 已批准、已评审、应随本次发布的 M-003 修复**：
   - 先在独立 PR 完成正式 V35：`contracts/schema` 声明变更 → `gen_schema.py --version 35` 生成 SQL/down/快照 → 补 `migrations` 切片登记与测试 → 静态/重放/EXPLAIN 证据 → 合入 develop；
   - 折叠分支改从包含 V35 的新 develop 切出，归档范围变为 `V1..V35`，新 V1 吸收索引终态，`FOLD-MANIFEST.yaml` 与 CHANGELOG 必须单列「折叠同时吸收 M-003 语义差异（新增支撑索引/消除冗余索引）」，评审按「折叠 + 一个已独立评审的修复」复核。
3. 无论哪条路径，`deploy/release/v1-checksums.sha256` 的 drift 都必须在 HEAD 稳定后用 `--write-manifest` 在**对应正式变更**中重生成；折叠 C2 会再次重生成，旧值在 C1 已归档。禁止用手工改哈希让 `check_release_readiness.py` 变绿。

### 9.3 为什么不能在不一致 HEAD 上直接做折叠

- 折叠的核心证据是「新 V1 ≡ 当前声明终态 ≡ 归档 current.up.sql」；若输入提交本身含未注册 V35 与 drift 清单，等价矩阵无法定义「折叠前终态」，评审无法区分折叠移动与未评审语义变更。
- `Migrations()` 运行时列表与 embed/测试不一致会使 `go test ./internal/bootstrap/...` 失败，折叠分支将无法证明 C3 的负例测试来自纪元改造。
- 跨沙箱 SHA 不可见意味着标签与归档 MANIFEST 可能指向不存在对象；必须先 fetch 并以 `origin/develop` 为唯一权威切分支。

---

## 10. 分支、评审、合并顺序与回滚方案（问题 8）

### 10.1 分支与提交顺序（本轮不执行）

```text
develop (verified origin SHA)
  ├─ fix/m002-scanner-arbiter        → 独立 PR，先合
  ├─ fix/m004-evolution-audit-cte    → 独立 PR，次合
  ├─ fix/syslog-rfc3164-assertion    → 独立小 PR
  └─ test/m001-integration-governance→ 独立 PR
        └─ chore/db-dev-baseline-fold-20261221（从上述合入后的 develop 切出）
              C1 archive → C2 structure rebaseline → C3 data+executor
              → C4 tests → C5 docs/generated → C6 evidence
```

- 折叠分支名：`chore/db-dev-baseline-fold-20261221`；每个提交信息标注 `chore(db)!:`/`feat(db)!:` 的开发期破坏性（仅对旧 dev 账本），正文引用 ADR-022 与本设计 ID。
- 评审角色：数据库工程师（生成器/账本/归档证据）、测试负责人（第 6 节门禁与 E2E）、架构师（编号口径/边界/文档）；至少一名非作者批准。
- 评审检查单：提交边界是否纯净、归档 `sha256sum -c`、旧链零修改（C1 仅新增）、新 V1 与 YAML 等价证据、legacy 负例不可被 drift 绕过、种子无真实凭据、文档/注册表生成物零 diff 检查通过、OPEN 项未被违规关闭。

### 10.2 合并与分支清理（用户指定口径；本轮不执行）

评审与全部门禁通过后，由有权限者执行（**本轮明确不合并、不推送**；未来执行时 push/merge 仍以用户当次明确指令为准）：

```bash
git switch develop
git merge --no-ff chore/db-dev-baseline-fold-20261221 \
  -m "merge: dev baseline fold DEV-BASELINE-FOLD-20261221 (V1 init + V2 seed)"
git branch -d chore/db-dev-baseline-fold-20261221
# 标签 pre-dev-baseline-fold-20261221 是否推送远端，需另行明确授权
```

使用 `--no-ff` 保留 C1–C5 的归档/生成/执行器/文档边界，**不使用 squash**（squash 会把「先归档后移动」的可追溯结构压平）；不使用 `--no-verify` 跳过 hooks。

### 10.3 回滚方案

1. **代码回滚**：`git revert -m 1 <fold-merge-sha>` 生成反向合并提交（遵守「不 amend、不 reset 已发布提交」）；或重新部署标签 `pre-dev-baseline-fold-20261221` 的构建。
2. **数据库回滚**：优先蓝/绿 DSN 切回旧库；in-place 故障用重建前 `pg_dump -Fc` 恢复；恢复后运行旧标签二进制与 `cmd/migrate verify`。
3. **旧链重建**：在隔离/恢复环境用标签 worktree 按 AGENTS §6 重放 V1..V34 + data V1/V2；或按 `db/archive/.../RESTORE.md` 从归档复制后重放。
4. **禁止组合**：旧二进制 + 折叠账本、新二进制 + 旧账本均不支持（双向 fail-closed）；回滚代码必须同步回滚数据库到旧纪元，反之亦然。
5. **回滚演练证据**：合并前至少完成一次隔离环境「折叠 → 验证 → revert/恢复 → 旧链可用」闭环并记录 RTO；未完成则在 CHANGELOG/MANIFEST 标注回滚未演练。

---

## 11. 实施 Runbook（批准后按序执行；本文不执行）

1. **稳定基线（第 9 节）**：fetch 核对 SHA；核查/处置半注册 V35；等待或合入 M-002、M-004、syslog、M-001 关键修复；确认 `check-migrations.sh`、`check-release-readiness`、关键 Go 包在干净 develop 的真实状态。
2. **批准与分支**：用户最终确认编号口径（structure:1 + data:2）、M-003 时机、标签推送意愿；从 verified develop 切 `chore/db-dev-baseline-fold-20261221`。
3. **C1 归档**：建归档目录与 MANIFEST 骨架；复制旧链/快照/清单/注册表；导出可获得的旧账本；保存 V35 WIP 证据；生成并校验 SHA256SUMS；撰写 RESTORE.md；提交「仅新增」。
4. **恢复演练前置**：打本地标签；worktree 旧链隔离重放；`pg_dump/restore` 演练；记录证据。
5. **C2 结构重基线**：归档校验通过后 `git rm` 活动旧快照/旧结构产物；`--initialize-active-baseline`；`--all` 重生成；结构等价 `cmp`/catalog diff；更新纪元 YAML、release 清单脚本与 `--write-manifest`；跑 B 组静态门（除登记红门外 RC=0）。
6. **C3 种子与执行器**：数据等价矩阵采集（先旧链参照库后新链库）；合并 V2 seed；重塑 embed/切片；纪元校验与 legacy 检测；preflight/rebuild 脚本；种子镜像同步；更新 check-migrations/sync 脚本。
7. **C4 测试**：补齐并跑通第 6.1-C/D/E 全部用例；PG18 隔离重放、四场景、RLS/加密/lifecycle；MySQL 8.4；E2E 46/46 与 6 探针；前端门禁。
8. **C5 文档治理**：第 8 节全部文件与生成器；ADR-022 新决策/版本行；AGENTS 修订；CHANGELOG；注册表与 env；RTM/字典/注册表 MD 零差异检查；`verify-docs.sh`。
9. **C6 证据与评审**：汇总证据到 `.trae/documents/` 与 `evidence/`；填写 FOLD-MANIFEST 全部真实 SHA/计数/结果；发起评审；按检查单修订。
10. **合并与后置**：用户授权后 `--no-ff` 合 develop、删分支；按 6.2 完成共享 dev 库预检/蓝绿重建与账本导出归档；保持 OPEN-API-57/112/125 开放；折叠后首个结构需求按 `structure:V2` 场景化迁移执行（若 M-003 未在折叠前处理，优先落地）。

---

## 12. 风险登记与缓解

| # | 风险 | 等级 | 缓解/证据要求 |
|---|---|---|---|
| R1 | 旧账本被非生产 drift 隐式重放，纪元不匹配被当成普通 checksum drift | 高 | legacy 检测前置于 drift/pending；专门负例测试断言任何 drift 开关下零写账本；预检脚本分类 |
| R2 | V31/V32 在全新库的 no-op 假设不成立，种子合并丢数据效果 | 高 | 旧链/新链双库数据指纹与逐语句影响行数证据；必要时按幂等最终形态并入 V2 |
| R3 | HEAD 不一致、半注册 V35 导致折叠输入不可复现 | 高 | 先 fetch 核实拓扑；V35 证据归档后二选一处置；折叠分支只从 verified develop 切出 |
| R4 | 归档遗漏（快照/down/发布清单/账本）或清单失真 | 中高 | 3.1 全量清单 + `sha256sum -c` + C1 只增提交 + 标签双保险；RESTORE 演练 |
| R5 | 误把 M-003 语义修复、NCI 或其他 schema 变更夹带进折叠 | 中高 | 零语义差异为默认；catalog/索引 diff 必须与折叠前一致；例外须用户批准并在 MANIFEST/CHANGELOG 单列；NCI 仍按 AGENTS §5 禁落地 |
| R6 | 四方言静态等价被误读为实机兼容（尤其 GaussDB/KingbaseES） | 中 | OPEN-API-112 不关闭；MySQL 8.4 实跑；国产库仅声明 PG 复用部分适配 |
| R7 | E2E/集成既有红灯（F7/F8、syslog 窗口、13 个 integration 失败、共享库污染）混淆折叠验收 | 中高 | 候选提交 + 全新折叠库取证；前置独立修复；对照库同源证据；不调基线、不谎报全绿 |
| R8 | 重建脚本误指生产或错误库 | 高 | 多重确认变量、`current_database()` 精确比对、生产拒绝、强制 `pg_dump`、优先蓝/绿 |
| R9 | 文档/生成物漏更新导致门禁或 RTM 漂移 | 中 | 第 8 节清单 + 全部生成器 `--check`；ADR/AGENTS/CHANGELOG 同变更 |
| R10 | 回滚未演练，备份不可用 | 中高 | 合并前标签旧链重放与 `pg_restore` 演练；记录 RTO；否则 CHANGELOG 标注未验证 |
| R11 | `db/archive/` 被活动门禁 glob 递归扫到导致误失败或旧 SQL 触发 Rule 10/SQL 基线 | 中 | C1 后实跑全部门禁；必要时为归档路径加显式排除（排除只针对归档根，不得放宽活动链规则），并在 ADR/门禁注释说明 |
| R12 | `StructureContentHash`/部署钉值/CI 缓存与新镜像不一致 | 中 | 全仓检索旧哈希与 `SCHEMA_CONTENT_HASH` 夹具；C4 测试覆盖；部署文档更新 |

---

## 13. 待用户/评审确认项（实施授权边界）

1. 批准编号唯一口径：**双链保留 + structure:1 基线 + data:2 合并种子（kind 作用域版本）**；若改选双 V1 或全局单链，需重新评估第 2.4 节改造范围（全局单链方案本设计不推荐）。
2. 批准折叠纪元 ID `DEV-BASELINE-FOLD-20261221`、归档入库 `db/archive/` 与本地标签命名；是否授权推送标签/远端分支与最终 `--no-ff` 合并（本轮均未执行）。
3. M-003 时机：折叠后 `structure:V2`（推荐，零差异）还是折叠前补正式 V35（归档范围 V1..V35）。
4. 共享 dev 库处置窗口与 DSN/只读导出责任人；蓝/绿新库命名与保留期。
5. 是否把种子 V2 与纪元清单纳入 `deploy/release` 发布清单覆盖（推荐），以及 `ALLOW_SCHEMA_RESET`/新确认变量的 env 登记口径。
6. 折叠合并的门禁严格度：46/46 E2E + 6 探针是否作为绝对合并前置（建议是）；若历史不稳定项无法在窗口内转绿，是否接受「候选提交对照证据 + 独立工单 + 阻断环境重建/发布」的有条件合并。

---

## 附录 A：本设计引用的关键代码位置（基线 `43f4ec2`）

- 镜像声明与 embed：`internal/bootstrap/migrate.go:22-137`（embed）、`:195-241`（切片与 `Migrations()`）、`:145-150`（种子哨兵哈希）、`:152-194`（含 2026-11-04/2026-10-29 折叠先例注释）。
- 执行器：`internal/platform/db/migrate.go:104-186`（`Migrate`/drift）、`:188-200`（drift 开关裁决）、`:202-213`（`StructureContentHash`）、`:218-257`（校验与排序）、`:261-274`（plan 起点）。
- 账本校验：`internal/platform/db/plan.go:354-383`（镜像连续性）、`:385-426`（账本核对）、`:428-442`（Pending）。
- 种子/迁移门禁：`scripts/check-migrations.sh:261-279`（种子头与连续性）、`:293-314`（V31/V32 白名单）、约 `:464-503`（data-enrich 豁免与 embed 覆盖）。
- 快照门禁：`scripts/check-active-schema-history.py:29-51`。
- 发布清单：`scripts/release/check_release_readiness.py:19-29,40-79,98-126`；清单本体 `deploy/release/v1-checksums.sha256`。
- 生成器 CLI：`scripts/gen_schema.py`（`--initialize-active-baseline`、`--version`、`--all`、`--check`；具体行号以实施时文件为准）。
- 文档：`docs/adr/ADR-022-declarative-schema-versioned-migration.md`（v1.1.0，决策 3/4/5/6/8）、`docs/database/physical-model.md:172-209`、`docs/database/notification-model-proposal.md`（DBD-008）、`docs/design/infrastructure/notification.md`（DES-017）。
- E2E/探针：`tests/e2e/http/api-e2e.mjs`（46 例）、`tests/e2e/http/health_probe_matrix.py:1-29`（probe-01..06 与参数）。
- 环境变量：`contracts/registries/env.yaml:1238-1241`（`ALLOW_CHECKSUM_DRIFT`）；`ALLOW_SCHEMA_RESET` 未在该注册表检出。

## 附录 B：本轮执行边界声明

本轮仅进行只读盘点与本设计文档写入：未修改 `internal/`、`web/`、`db/`、`contracts/`、`openapi/`、`deploy/`、`docs/` 任何受控文件；未移动/删除迁移；未运行折叠脚本；未提交、合并、推送或打标签；未连接任何数据库。文中所有实施命令均为经代码核对的**待执行设计**，真实 SHA、账本、测试与 E2E 结果以实施证据为准。
