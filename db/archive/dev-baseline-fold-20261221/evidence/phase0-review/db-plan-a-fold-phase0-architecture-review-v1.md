# Phase 0 架构师复审报告：db-plan-a-fold-phase0

- 报告 ID：PHASE0-REVIEW-20261221-01
- 复审日期：2026-12-21
- 复审人：架构师 Agent（只读复审；未修改代码、未 commit、未 push、未合并）
- 复审对象 bundle：`db-plan-a-fold-phase0-20261221T150914Z.bundle`
- Bundle SHA256：`f3d56350e44706dacc32ee4cb3926905805e65dcde94ad2fd078ee047be8839d`（与委托值**逐字节一致**）
- 基准提交：`1a8d1d948ed8282809cdfba775ed89e681b80424`（远端 `develop`，提交信息 `merge: P0 F7/F8/F1/F2 修复…`）
- Bundle 末端：`b615e4a857e72ab697f15a9e6c271272ad1f51ca`（分支 `db/plan-a-fold`）
- 对照设计：《开发期迁移基线折叠正式设计 v1.1》§9.2、§10.1、§11（`dev-baseline-fold-design-v1.1.md`，SHA256 `00b82f63…0c2f25` MD / `a0254b59…688cbd` HTML）
- 复审方式：SHA256 核验 → 在隔离临时仓库从 GitHub 取基准对象 → `git fetch <bundle>` 拉入 5 个提交 → 逐提交 `show/diff` + 静态门禁/编译/单测/actionlint 实证。**未在交付工作区执行任何 git 写操作**；交付工作区 HEAD 仍为环境自动快照 `b3e758b`，`git status` 干净。

---

## 0. 最终裁定（先给结论）

# ✅ Phase 0 可批准进入 C1（无合并阻塞项），但带 2 项必须在 C2/C4 前闭环的条件（C-1、C-2）与 1 项外部设置确认（C-3）

| 裁定问题 | 结论 |
|---|---|
| 5 个提交是否严格限定 Phase 0、禁入路径是否零改动 | **通过**：线性 5 提交，20 个文件全部属于设计 §10.1 P0-1…P0-5 声明范围；`contracts/schema/`、`db/`、`openapi/`、`deploy/release/`、`internal/bootstrap/migrate.go`、`schema_sql/`、任何 `V35`/checksum 路径 **零命中**；Range 内**无任何非测试生产 `.go` 文件**变更（仅 `*_test.go`、脚本、workflow、env 注册表/生成物） |
| P0-3 + P0-4 是否完整覆盖 7 个夹具文件，有无夹带/遗漏 | **完整覆盖 7/7，无遗漏、无夹带**：P0-3 覆盖 syslog（1 个），P0-4 覆盖其余 6 个；5 个提交文件数 3+2+1+6+8=20，与累计 diff 完全对账；P0-5 的 8 个文件与 M-001 清单（CI 3 + otel 拆分 2 + env 3）一致 |
| scopeauthorizer 测试「无 DSN 即 SKIP」是否阻塞合并 | **SKIP 机制本身不阻塞**（有 `//go:build integration` 标签 + `DATABASE_URL` 守卫，默认 `go test ./...` 编译并跳过，符合设计的分层门禁）。**但发现 1 个高置信度的 canary 实跑缺陷（F-01，P1）**：该测试清理步骤使用 `TRUNCATE … CASCADE`，而 canary 测试阶段把 `DATABASE_URL` 覆盖为非超级用户 `guliangiam_app`，该角色只有 DML/SEQUENCE/FUNCTION 授权、**无 TRUNCATE 权限**，测试会在清理处 `t.Fatal`。canary 按设计是非阻断的，因此不阻塞 Phase 0 合入；但它必须在折叠 C4 真实 PG 验收前修复或取得等价证据（见 C-1） |
| 三个 workflow 未跑 actionlint 是否阻塞 | **不阻塞**。复审人已用 actionlint **v1.7.7** 对三个文件实跑：**RC=0，零告警**（基准 `1a8d1d94` 旧两文件同样 RC=0，无新增告警被掩盖）。YAML 也经 PyYAML 解析通过。建议后续把 actionlint 纳入 `scripts/check-*`/CI gates（F-04），属增量改进而非本批阻塞 |
| release checksum drift 是否仍按设计留到折叠阶段 | **是，且实测确认**：`deploy/release/v1-checksums.sha256` 在 `1a8d1d94..b615e4a` 范围内**逐字节未改**；在 bundle 末端实跑 `scripts/release/check_release_readiness.py` 仍 RC=1，漂移值与设计 v1.1 §3.4 记录一致（PG 清单 `5457ed73…` vs 实际 `0fddbf45…`，另有 mysql/gaussdb/kingbasees 行）。Phase 0 未用 `--write-manifest` 洗绿，**处置正确**；按设计留到 C2 统一重生成并记录前后值（条件 C-4 不变） |

**进入 C1–C5 的条件（汇总，详见 §7）**：

- **C1（归档）现在即可开始**——C1 为 archive-only，与 Phase 0 合入动作无代码依赖；建议归档的 Phase 0 实际末端 SHA 更新为 `b615e4a857e72ab697f15a9e6c271272ad1f51ca`（设计 v1.1 撰写时该 SHA 尚不存在，文档中 `1a8d1d94/4239d49` 拓扑核实要求仍然有效）。
- **C2 前条件 C-1**：F-01 修复优先以**独立小 PR** 合入 develop（推荐：scopeauthorizer 测试改用有 DELETE 权限的有序清理，或 owner DSN 专用清理连接池），避免压进折叠 C4 污染提交边界；若团队选择在折叠分支 C4 修复，则必须在 `FOLD-MANIFEST.yaml` 单列该测试修复。
- **C2 前条件 C-2**：取得 P0-4 六个夹具包的**真实 PG18 执行证据**（建议直接 `workflow_dispatch` 触发一次 `Integration Canary` 并归档 run URL/日志；若 canary 因 F-01 或其他既存集成债非全绿，则至少用隔离库对 6 个变更包 + syslog 做定向 `-tags=integration` 运行并留日志）。**无 DSN 的 SKIP 日志不得作为执行证据。**
- **C2 前外部确认 C-3**：在 GitHub 分支保护设置中确认新增的 `PostgreSQL Integration Suite`（job `postgres-integration`，仅跑 `^TestDBTX_` 且 SKIP 即 fail）已被列为 required check；bundle 本身无法证明远端保护规则。
- **C2 硬条件 C-4（沿用设计，不放松）**：M-003 的 7 增 1 删随 C2 吸收；`check-fk-coverage.py`/`check-redundant-index.py` 在折叠候选必须 RC=0；release manifest 在 C2 生成物齐备后 `--write-manifest`，并记录折叠前 drift（`5457ed73→0fddbf45` 等）与折叠后新值；禁止手改哈希。
- **C4 硬条件 C-5**：折叠后恰好 2 units、legacy 账本负例、四场景、PG18 隔离重放与六个夹具包真实 DSN 证据齐备；`known-red.yaml` 基线不调高（evolution-audit 实测已 RC=0，`baseline_failures: 0` 维持）。

---

## 1. 提交链与范围对账（问题 1）

### 1.1 线性链（`git log 1a8d1d94..p0`，rev-list 计数 = 5）

| # | SHA | 提交信息（原样） | 设计对应 | 变更文件数 |
|---|---|---|---|---:|
| P0-1 | `755e2f7b5046e1b5786a3b302f18e0728583d8c1` | `fix(scripts): extract ON CONFLICT arbiter scanner` | §10.1 P0-1 M-002 | 3（A 2 + M 1） |
| P0-2 | `b3e5d8e…` | `fix(scripts): scope evolution audit SQL aliases` | §10.1 P0-2 M-004 | 2（M 2） |
| P0-3 | `7af1fae…` | `test(audit): make RFC3164 assertion envelope-aware` | §10.1 P0-3 syslog | 1（M 1） |
| P0-4 | `47c2843…` | `test(db): stabilize isolated integration fixtures` | §10.1 P0-4 DBH 夹具 | 6（M 6） |
| P0-5 | `b615e4a857e72ab697f15a9e6c271272ad1f51ca` | `ci: split required database gate from integration canary` | §10.1 P0-5 M-001 | 8（A 2 + M 6） |

- 父提交链逐环正确：`755e2f7 parent=1a8d1d94`，其后依次串联至 `b615e4a`；无 merge commit、无 fixup 残留、无跨主题混合提交。**这与 `4239d49` 的 44 文件自动快照混合形态形成正确切割**——设计要求「Phase 0 独立 PR、不得整体 cherry-pick 4239d49」在 bundle 中得到遵守（bundle 是从干净 `1a8d1d94` 重建的等价修复，而非搬运混合快照）。
- 全部提交作者 `traeagent <traeagent@users.noreply.github.com>`，时间 2026-12-21 22:57–23:05（+0800）。

### 1.2 累计 20 文件清单（`git diff --name-status 1a8d1d94..b615e4a`）

```text
M  .env.example
M  .github/workflows/ci.yml
A  .github/workflows/integration-canary.yml
M  .github/workflows/nightly-db.yml
M  contracts/registries/env.yaml
M  docs/generated/env-registry.md
M  internal/app/organizations/policy_inheritance_pg_test.go
M  internal/app/tokens/refresh_concurrency_pg_test.go
M  internal/app/users/custom_attributes_pg_test.go
M  internal/bootstrap/e2e_trace_test.go
M  internal/bootstrap/privacy_ac_integration_test.go
M  internal/infra/audit/syslog_test.go
A  internal/infra/postgres/otel_instrumented_integration_test.go
M  internal/infra/postgres/otel_instrumented_test.go
M  internal/platform/scopeauthorizer/audit_chain_integration_test.go
M  scripts/check-schema-evolution-audit.py
A  scripts/dev/scan_arbiter_targets.py
M  scripts/dev/validate_schema_replay.sh
M  scripts/test_check_schema_evolution_audit.py
A  scripts/test_scan_arbiter_targets.py
```

**生产代码影响面：0 个非测试 `.go` 文件。** 全部 Go 改动位于 `*_test.go`；其余为脚本/CI/注册表与生成物。这是本批可批准的重要风险基础：不改变任何运行期行为、SQL、Schema 或 API 契约。

### 1.3 禁入路径机器核查

对累计 diff 执行路径正则：

```text
^(contracts/schema/|db/|openapi/|deploy/release/|
  internal/bootstrap/migrate\.go|internal/bootstrap/schema_sql/|
  internal/bootstrap/rollback_sql/)|V35|v1-checksums
→ FORBIDDEN-PATHS: ZERO HITS
```

- 对 diff 内容扫描 `V35`、`schema_sql`、`Migrations()`、`v1-checksums`、新增通知索引等关键词：**无任何新增行命中**。
- `deploy/release/v1-checksums.sha256`：`git diff --quiet 1a8d1d94..b615e4a -- <file>` 确认 **UNCHANGED**。
- `contracts/schema/`、`db/postgresql/`（含 V1…V34 与任何 V35）、`internal/bootstrap/migrate.go`、`internal/bootstrap/{schema_sql,rollback_sql}`、`openapi/openapi.yaml`：均不在变更列表。
- `contracts/registries/` 下仅 `env.yaml`（新增 10 个 `test_only: true` 变量），**未触碰** open-items / known-red / migration-chain / 权限注册表。

---

## 2. 七个夹具文件覆盖矩阵（问题 2）

设计 v1.1 §10.1 P0-4 原始七项（其中 syslog 在提交序列中独立为 P0-3，故 P0-4 为其余 6 个文件）：

| 设计所列夹具项 | 实际文件 | 提交 | Diff 要点核对 | 结论 |
|---|---|---|---|---|
| ① syslog RFC3164 断言 | `internal/infra/audit/syslog_test.go` | P0-3 `7af1fae` | 以 `rfc3164EnvelopeRE`（BSD 月/日、时分秒、host、tag[pid]）替代脆弱的 `NotContains("1 20")`；新增 5 个边界表驱动子用例（12 月晚间误命中串、1 月单日空格填充、月末最后一秒、RFC5424 版本信封拒绝、缺秒拒绝） | ✅ 完整且超出（含反向用例） |
| ② organizations policy minLength | `internal/app/organizations/policy_inheritance_pg_test.go` | P0-4 | fixture JSON `minLength:8→14`，断言期望值 `12→14` | ✅（**事实更正 F-03**：设计/摘要口述为「12→14」，实际是输入 8→14、断言 12→14；意图一致：对齐 14 位口令策略，无功能问题，建议在 C5 文档中更正措辞） |
| ③ tokens noop Outbox | `internal/app/tokens/refresh_concurrency_pg_test.go` | P0-4 | `Outbox()` 由 `return nil` 改为 `refreshNoopOutbox{}`，实现 `Enqueue/EnqueueBatch` 两个 noop 方法；解决真实 UoW 提交期 nil Outbox  panic 类夹具缺陷 | ✅ |
| ④ users `ENCRYPTION_KEY_CURRENT` | `internal/app/users/custom_attributes_pg_test.go` | P0-4 | 测试入口 `t.Setenv("ENCRYPTION_KEY_CURRENT", cryptotest.Key)`，import `…/platform/crypto/cryptotest`；不写死真实密钥 | ✅ 符合不变量 5 |
| ⑤ e2e_trace 非 superuser DSN | `internal/bootstrap/e2e_trace_test.go` | P0-4 | 新增 `e2eRuntimeDSN()`，只接受 `POSTGRES_APP_TEST_DSN`/`POSTGRES_RLS_TEST_DSN` 并在缺失时 SKIP（**不回退 owner DSN**）；`TestE2E_Trace_HTTP_Healthz` 把 `DB_DSN/POSTGRES_DSN/DATABASE_URL` 全部钉到同一应用角色 DSN，契合 AGENTS §4.3 DSN 优先级（DB_DSN 最高）与运行时 superuser/BYPASSRLS fail-fast | ✅ |
| ⑥ privacy DSAR 清理 | `internal/bootstrap/privacy_ac_integration_test.go` | P0-4 | `t.Cleanup` 注册**前移**到创建数据之前（修复中途失败导致 cleanup 未注册的泄漏），并在生命周期前按 org/subject 预清理上次中断残留；先删 `dsar_events` 再删 `dsar_requests`（外键顺序正确） | ✅ |
| ⑦ scopeauthorizer FK fixtures | `internal/platform/scopeauthorizer/audit_chain_integration_test.go` | P0-4 | 在审计链写入前插入确定性组织 `bbbb…/cccc…` 与用户 `aaaa…`（`ON CONFLICT (id) DO NOTHING`），满足审计行真实 org/user 外键；最小用户列 `(id, organization_id, username)` 与仓内 `refresh_concurrency_pg_test.go:173`、`webauthn_credentials_pg_test.go:56` 等既有合法插入模式一致 | ✅ 内容正确；但**执行角色存在 F-01 缺陷**（见 §3） |

- **夹带检查**：P0-3 仅 syslog 1 文件；P0-4 恰为表中 6 文件，每个 hunk 均服务于「隔离库集成测试稳定化」同一主题，未发现顺手改生产代码/脚本/CI。
- **遗漏检查**：设计 P0-4 七项全部有对应提交；设计 P0-5 所述「两个 otel 测试拆分」经函数清单比对为**搬迁而非删减**：基准与末端 `otel_instrumented_test.go`+`otel_instrumented_integration_test.go` 的 `Test*` 函数集合均为 5 个，`comm` 差集为空；带 `//go:build integration` 的新文件承接真实 DB 部分（+245 行），原文件净减约 238 行 mock/单元部分。

---

## 3. 专项裁定一：scopeauthorizer「无 DSN SKIP」是否阻塞（问题 3）

### 3.1 事实链（Symptom → Source）

1. `internal/platform/scopeauthorizer/audit_chain_integration_test.go:1` 带 `//go:build integration`；`:31-34` 读取 `DATABASE_URL`，空则 `t.Skip("DATABASE_URL not set — skip integration test")`。因此：
   - 默认 `go test ./...`（无 integration 标签）**根本不编译该文件**；
   - 带标签但无 DSN 时 SKIP。这与设计 v1.1 §6.1「DBTX/集成测试缺 DSN 必须显式 skip、不得假绿或失败」的分层策略一致。
2. PR required 新 job `postgres-integration`（`.github/workflows/ci.yml`）只运行：
   `go test -tags=integration ./internal/infra/postgres -run '^TestDBTX_'`，并对 `--- SKIP: TestDBTX_` 设了 fail 守卫。**scopeauthorizer 包不在 PR 阻断范围内**。
3. 全量 `-tags=integration ./...` 被移到 `.github/workflows/integration-canary.yml`（schedule `18:17 UTC` + 手动，非 PR required，策略明示「真实执行、失败可见、不用 continue-on-error、连续 3 次夜间全绿后再评估提升阻断」）。

### 3.2 发现 F-01（P1，canary/C4 前置，不是 Phase 0 合并阻塞）

- **Symptom（高置信静态推断，尚未在本复审实跑 PG）**：canary 测试步骤（`integration-canary.yml:179-187`）为模拟生产角色，把 `POSTGRES_DSN` 与 `DATABASE_URL` 覆盖为 `guliangiam_app` 应用角色；而 `audit_chain_integration_test.go:50-53` 在清理阶段执行
  `TRUNCATE guliangiam.authorization_audit_records CASCADE`，出错即 `t.Fatal(err)`。
- **Source（权限事实）**：
  - CI 创建角色为 `NOSUPERUSER NOBYPASSRLS NOCREATEDB`，授权步骤仅 `GRANT SELECT, INSERT, UPDATE, DELETE`（表）/`USAGE, SELECT`（序列）/`EXECUTE`（函数）+ 对应 `ALTER DEFAULT PRIVILEGES`，**无 `TRUNCATE`**；
  - 迁移本体 `db/postgresql/V1__guliangiam_schema_init.sql:25-37` 对 `guliangiam_app` 的内置授权同样只有 SELECT/INSERT/UPDATE/DELETE/EXECUTE，`grep -c "GRANT TRUNCATE"` = 0；
  - PostgreSQL 中 `TRUNCATE` 需表 owner 或显式 TRUNCATE 特权，DELETE 授权不蕴含 TRUNCATE。
- **Consequence**：canary 跑到该包时（`-p=1` 串行，若套件未在更早处超时/终止）会在清理处得到 `permission denied for table authorization_audit_records`（SQLSTATE 42501）并 FAIL；新增的 FK fixture（本批修复点）反而可能尚未被执行到。**这与 P0-4「稳定隔离集成夹具」的目标在 canary 角色姿态下未完全闭环。**
- **为何不阻塞本次 Phase 0 批准**：该测试是 integration-tagged、非 PR required；required job 的 `TestDBTX_` 守卫与默认编译均不受影响；bundle 未改运行期代码；canary 按设计本就是「失败可见但不阻断」的孵化通道。
- **Remedy（建议二选一，优先方案 A，独立小 PR）**：
  - **A（推荐，最小且贴合最小权限）**：把该测试的 `TRUNCATE … CASCADE` 改为有序 `DELETE`（先删引用 `authorization_audit_records` 的子表/或直接 `DELETE FROM guliangiam.authorization_audit_records`，再按需 `UPDATE authorization_chain_state …`）。应用角色已有 DELETE；若确需 CASCADE 语义，按外键依赖顺序显式删除。
  - **B**：为清理单独使用 owner DSN（如 `POSTGRES_TEST_DSN` 显式 owner 连接池），业务写入与断言仍用 `DATABASE_URL` 应用角色池；注意不要让业务路径借 owner 池绕过 RLS 验证。
  - 不建议在 CI 给 `guliangiam_app` 追加 `GRANT TRUNCATE`：那会让 CI 角色偏离生产最小权限姿态，削弱 RLS/权限证据价值。
- **验收**：在隔离 PG18 以 `DATABASE_URL=<app DSN>` 实跑
  `go test -tags=integration ./internal/platform/scopeauthorizer -run TestAuditWriter_EndToEnd -count=1 -v` 全绿，并归档日志到折叠 `evidence/`。

### 3.3 其他六个夹具包的执行通道观察（F-02，P2）

- `organizations/tokens/users/privacy` 四个包读 `GIAM_TEST_PG_DSN`（owner 语义）：ci.yml required job 虽设置了该变量但 `-run` 限定 `TestDBTX_` 不执行它们；canary 的 job 级环境把 `GIAM_TEST_PG_DSN` 指向 **owner** DSN（canary 测试步骤只覆盖 `POSTGRES_DSN/DATABASE_URL/DB_DSN`），因此它们在 canary 中会以 owner 真实运行——通道存在，但依赖夜间调度或手动 dispatch，**bundle 内没有已运行证据**。
- `e2e_trace` 走 `POSTGRES_APP_TEST_DSN/POSTGRES_RLS_TEST_DSN`（app 角色），与 canary 覆盖一致。
- 结论：不阻塞 Phase 0；但 C-2 要求折叠 C4 前补齐真实运行证据，避免把「CI 接线完成」误记为「夹具已验证」。

---

## 4. 专项裁定二：actionlint 未跑是否阻塞（问题 4）

复审人在隔离审查环境下载 actionlint **v1.7.7**（linux/amd64 官方 release）实跑：

```text
actionlint .github/workflows/ci.yml \
           .github/workflows/integration-canary.yml \
           .github/workflows/nightly-db.yml
→ RC=0，无任何输出（零 error/warning）
```

- 对照：对基准 `1a8d1d94` 的 `ci.yml`、`nightly-db.yml` 跑同版本 actionlint 同样 RC=0，说明本批未引入新的 workflow 静态问题。
- PyYAML 解析：三文件均 OK；`on` 触发器分别为 ci `[push, pull_request]`、canary `[schedule, workflow_dispatch]`、nightly `[schedule, workflow_dispatch]`；job 结构完整（ci 10 jobs 含新增 `postgres-integration`，canary 1 job，nightly 1 job）。
- 人工语义复核要点（actionlint 不覆盖的部分）：
  - 两个新/改 job 均使用 `postgres:18-alpine` + `redis:8-alpine` service、独立库 `guliangiam_integration_verify`、显式健康检查；
  - 迁移步骤 `go run ./cmd/migrate up --seed -dsn "$POSTGRES_DSN"` 在 `APP_ENV=test` 下使用开发哨兵口令，符合 AGENTS §3（生产哨兵检测不触发；未写入仓库/日志/前端）；
  - DSN 守卫步骤校验所有 DSN 均指向隔离库，并断言 app 角色 `rolsuper=f, rolbypassrls=f`；
  - required job 对 `--- SKIP: TestDBTX_` 显式 fail，防止「缺 DSN 假绿」，与设计一致；
  - canary 明确非阻断、无 `continue-on-error`、`-p=1 -timeout=1800s` 串行，符合 AGENTS 多包共享 DSN 必须 `-p=1` 的要求。
- **裁定：作者未跑 actionlint 不构成合并阻塞**（复审已代跑且通过）。F-04 建议把 actionlint 与 `bash -n` 一并纳入 `scripts/check-*-sh`/CI gates 或 pre-commit，避免后续 workflow 变更依赖人工补跑。

---

## 5. 专项裁定三：release checksum drift 归属（问题 5）

实测（bundle 末端工作树）：

```text
$ python3 scripts/release/check_release_readiness.py
RC=1
FAIL: release readiness
  - checksum drift: db/postgresql/V1__guliangiam_schema_init.sql
      manifest 5457ed7371b04d56e6388665ac6cbe4c2c638dfc2234f585a1f645b40ea184bf
      actual   0fddbf4554f73f231197d89bd47505f9835aefd2546c6bda590abce400fce435
  - checksum drift: internal/bootstrap/schema_sql/V1__guliangiam_schema_init.sql（同上一对哈希）
  - checksum drift: db/mysql/V1__…sql（manifest aeaf5129… vs actual 1406e0a4…）
  - checksum drift: db/gaussdb/V1__…sql（711c63a3… vs 8a8ace66…）
  - checksum drift: db/kingbasees/V1__…sql（同 gaussdb 一对）
```

- 该漂移在基准 `1a8d1d94` 即存在（Phase 0 对 `db/` 与 manifest 零改动可证），与设计 v1.1 §3.4 记录的 P0 既存 drift 完全同源；**Phase 0 不处理是正确的范围纪律**——在 Phase 0 独立 PR 中 `--write-manifest` 会把未知来源漂移与 CI/夹具变更混合，违背提交边界。
- 处置仍按设计：C1 把旧清单原样归档；C2 重冻结 `active/V1` 与全量生成物后统一 `--write-manifest`，在 `FOLD-MANIFEST.yaml` 记录折叠前 5 个文件的 manifest/actual 哈希对与折叠后新值；OPEN-API-57 保持开放，不以「重生成」冒充根因关闭。

---

## 6. 复审实际执行的验证与未验证边界

### 6.1 已执行（隔离临时仓库，只读/只写 `/tmp`）

| 验证 | 命令/方式 | 结果 |
|---|---|---|
| Bundle 完整性 | `sha256sum`；`git bundle verify`（在含基准对象的隔离仓） | SHA 一致；bundle 头声明 prerequisite `-1a8d1d94…` 与 tip `b615e4a… refs/heads/db/plan-a-fold`；verify 通过 |
| 提交拓扑 | 从 GitHub 对隔离仓 `fetch --depth=1 1a8d1d94` 后 `git fetch <bundle>`；`git rev-list --count`、父链 | 恰 5 提交、线性、base 正确 |
| 禁入路径 | 累计/逐提交 `--name-status` + 正则 + diff 内容扫描 | 零命中；checksums 文件 UNCHANGED |
| Python 单测 | `python3 -m pytest scripts/test_scan_arbiter_targets.py scripts/test_check_schema_evolution_audit.py -q` | **36 passed, 30 subtests passed** |
| env 生成物 | `python3 scripts/gen_env_vars.py --check` | RC=0，`.env.example 与 env.yaml 零差异` |
| M-004 门禁 | `python3 scripts/check-schema-evolution-audit.py` | **RC=0，全 PASS（5 维度）**（仅余 E3 WARN 溯源提示，非失败） |
| M-003 门禁（预期仍红） | `check-fk-coverage.py` / `check-redundant-index.py` | 均 RC=1，精确报出设计所载 1 个缺失支撑索引族与 1 个冗余索引；Phase 0 未误碰，留 C2 |
| Shell 语法 | `bash -n scripts/dev/validate_schema_replay.sh` | OK；脚本 `set` 后 `repo_root` 自解析并 `cd "$repo_root"`，任意 cwd 调用安全；抽取后保留扫描器退出码 3/4 与 `if ! python3 …` 失败传播 |
| Go 编译 | `go test -run '^$'` 对 7 个变更包（默认标签，go1.27.5） | RC=0 |
| Go integration 编译 | 同批包 `-tags=integration -run '^$'`（含两个 integration 标签测试文件） | RC=0 |
| Go vet | `go vet` 对 7 个变更包 | RC=0 |
| P0-3 单测实跑 | `go test ./internal/infra/audit -run 'TestSyslogSink_FormatRFC3164|TestRFC3164…' -v` | 全部 PASS（含 5 个边界子用例） |
| Workflow 静态 | PyYAML + actionlint v1.7.7（三文件 + 基准对照） | 全部 RC=0 |
| 工作区保护 | 复审前后 `git status`/`rev-parse` 交付工作区 | 仅环境快照提交 `b3e758b`，无本复审产生的改动；未 fetch 入交付仓（基准对象只取到 `/tmp` 隔离仓） |

### 6.2 未验证边界（不得在报告中写成已通过）

- **未启动真实 PostgreSQL18/Redis 容器**：六个 P0-4 集成夹具包与 `TestAuditWriter_EndToEnd` 的真实运行结果未由本复审执行；F-01 为基于授权 DDL 与角色配置的**高置信静态推断**，需 C-2 的 canary/定向实跑证实或证伪。
- **未触发 GitHub Actions**：required check 的实际阻断效力、分支保护设置、runner 上 `go-version-file: ${{ env.GO_VERSION_FILE }}` 变量在该 job 上下文的解析（ci.yml 新 job 沿用文件顶部 env，actionlint 未报错）需在 PR 上观察一次真实运行。
- 未跑 MySQL 8.4 / GaussDB / KingbaseES、未跑前端门禁与 E2E（本批未触达相关代码，按风险导向未展开）。
- Bundle 仅含 5 个新提交对象；基准 `1a8d1d94` 是复审时从远端只读获取，若委托方的「远端 develop」在复审后移动，C1 切分支前需再次 `git fetch` 核对。

---

## 7. 进入 C1–C5 的条件与更新后的 Runbook 增量

> 不改变设计 v1.1 第 10.1/11 节主体，仅插入本复审产生的准入门。

1. **现在：Phase 0 批准合入（建议 PR 描述附本报告 §1/§4/§6 证据）**。合入后以真实 develop SHA 替换设计中的 Phase 0 末端占位；C1 可与 PR 评审并行准备（归档分支不依赖合入）。
2. **C1（archive-only）**：
   - 归档基线改为「`1a8d1d94` + Phase 0 五提交 = `b615e4a`（或 GitHub merge commit SHA，需在 `git fetch` 后记录）」；
   - 归档内容仍为旧链 V1..V34 + V35 WIP 候选 + release 旧清单；Phase 0 本身无需进归档（它在 develop 历史中），但建议把本报告与 bundle SHA 登记进 `FOLD-MANIFEST.yaml` 的 `phase0_review` 段。
3. **C2 前必须完成**：
   - **C-1/F-01**：scopeauthorizer 应用角色 TRUNCATE 缺陷以独立小 PR 修复并取得 app-DSN 实跑证据（或书面裁决接受 canary 首次红并在 C4 修——架构师不推荐后者，因为会污染折叠验收信号）；
   - **C-2/F-02**：一次 `integration-canary` 手动调度 run URL + 日志归档，或六个变更包的定向 PG18 集成日志；
   - **C-3**：确认 GitHub 分支保护已把 `postgres-integration` 设为 required；
   - 若 C-1 改变了测试清理 SQL，注意它属于测试夹具修复，**不得**借此改动任何 `contracts/schema`、迁移或权限 DDL（CI 授权步骤的调整仅限 workflow `.github/workflows/integration-canary.yml`/`ci.yml`，且需重新 actionlint）。
4. **C2（结构重基线，硬条件不变）**：仅抽 `80_governance.yaml` M-003 索引 hunk（7 增 1 删）；`--initialize-active-baseline` + `--all`；两索引门 RC=0；catalog diff 与 V35 候选逐条对账；release manifest `--write-manifest` 并记录 §5 的 drift 哈希对与折叠后新值。
5. **C3/C4**：2 units（`(structure,1)+(data,2)`）执行器与 legacy fail-closed；三命名测试按 2-unit 改写（WIP 37/35 期望丢弃）；PG18 隔离重放、四场景、RLS/加密/lifecycle、六夹具包真实 DSN 证据、E2E；`check-schema-evolution-audit.py` 保持 RC=0 且 `known-red.yaml` 不调基线。
6. **C5**：ADR-022/AGENTS/CHANGELOG/注册表/生成物；在设计文档或 ADR 引用本复审 ID 与 F-01/F-02/F-03/F-04 处置结果；OPEN-API-57/112/125 不违规关闭。

---

## 8. 发现台账（Brooks 式：Symptom → Source → Consequence → Remedy）

| ID | 级别 | 类型 | 摘要 | 处置门 |
|---|---|---|---|---|
| F-01 | **P1（对 canary/C4）** | 测试/CI 权限错配 | scopeauthorizer 集成测试用 `TRUNCATE … CASCADE` 清理，canary 以无 TRUNCATE 特权的 `guliangiam_app` 运行 → 高置信 FAIL；新 FK 夹具未被验证 | C2 前独立 PR 修复 + app-DSN 实跑（C-1）；**不阻塞 Phase 0 合入** |
| F-02 | P2 | 证据缺口 | 六个 P0-4 夹具包与 canary 全套件在 bundle 中无真实 PG 运行证据；SKIP 不等于通过 | C2 前 canary dispatch 或定向集成日志（C-2） |
| F-03 | P3 | 文档措辞 | 组织策略夹具实为 `minLength` 输入 8→14、断言 12→14，非「12→14」 | C5 更正设计/ADR/CHANGELOG 措辞 |
| F-04 | P3 | 可维护性/流程 | `check-schema-evolution-audit.py` 本批 +722 行（含 SQL tokenizer），脚本持续膨胀；actionlint 未入口令 | 已有 161 行新测试且门禁 RC=0，本批接受；后续仿 P0-1 抽独立模块；actionlint 纳入 gates |
| F-05 | P3 | 外部配置待证 | 新 `postgres-integration` job 是否已被分支保护列为 required，无法从 bundle 证明 | C-3：GitHub 设置截图/链接归档 |

**正面确认（避免整改扩大化）**：提交边界纯净、禁入路径零改动、零生产代码变更；P0-1 抽取保留扫描器失败语义并有 180 行新测试；P0-2 后门禁实测转绿且未调 known-red；P0-3 修复含反向边界用例并实跑 PASS；P0-5 的 env 注册表/`.env.example`/生成物零差异、10 个变量全部标注 `test_only` 与缺失行为；otel 测试为等价搬迁（5=5 函数集合）；CI DSN 隔离/角色断言/SKIP 即 fail/串行 `-p=1` 设计正确；release drift 未被洗绿。

---

## 附录 A：复审复现命令（只读）

```bash
# 1) 校验 bundle
sha256sum db-plan-a-fold-phase0-20261221T150914Z.bundle
# 期望 f3d56350e44706dacc32ee4cb3926905805e65dcde94ad2fd078ee047be8839d

# 2) 隔离取基准与 bundle（在临时目录，勿在交付工作区操作）
git init /tmp/p0review && cd /tmp/p0review
git remote add origin https://github.com/guliangiam/guliangiam.git
git fetch --depth=1 origin 1a8d1d948ed8282809cdfba775ed89e681b80424
git fetch <bundle路径> refs/heads/db/plan-a-fold:refs/heads/p0
git checkout -q p0
git log --oneline 1a8d1d94..p0

# 3) 禁入路径
git diff --name-status 1a8d1d94..p0
git diff --name-only 1a8d1d94..p0 | grep -E '^(contracts/schema/|db/|openapi/|deploy/release/|internal/bootstrap/migrate\.go)' \
  && echo HIT || echo ZERO-HIT

# 4) 实测门禁/编译/actionlint
python3 -m pytest scripts/test_scan_arbiter_targets.py scripts/test_check_schema_evolution_audit.py -q
python3 scripts/gen_env_vars.py --check
python3 scripts/check-schema-evolution-audit.py
go test -run '^$' ./internal/...        # 变更包定向即可
go test -tags=integration -run '^$' ./internal/infra/postgres/ ./internal/platform/scopeauthorizer/
/tmp/actionlint/actionlint .github/workflows/{ci,integration-canary,nightly-db}.yml
python3 scripts/release/check_release_readiness.py   # 预期 RC=1（drift 留 C2）

# 5) F-01 验证（需隔离 PG18；本复审未执行）
#    按 .github/workflows/integration-canary.yml 起 PG18 + 迁移 + guliangiam_app 授权后：
DATABASE_URL='postgres://guliangiam_app:guliangiam_app@localhost:5432/guliangiam_integration_verify?sslmode=disable' \
  go test -tags=integration ./internal/platform/scopeauthorizer -run TestAuditWriter_EndToEnd -count=1 -v
```

## 附录 B：关键证据位置（bundle 内路径）

- 提交：`755e2f7` / `b3e5d8e` / `7af1fae` / `47c2843` / `b615e4a`（范围 `1a8d1d94..b615e4a`）
- F-01 源头：`internal/platform/scopeauthorizer/audit_chain_integration_test.go:1,31-34,50-53`；授权 `.github/workflows/integration-canary.yml:135-151,179-187`；迁移授权 `db/postgresql/V1__guliangiam_schema_init.sql:25-37`
- CI 新门禁：`.github/workflows/ci.yml` job `postgres-integration`（`Required DBTX integration tests… must run not skip`）
- 漂移清单：`deploy/release/v1-checksums.sha256`（本批未改）
- 设计依据：《开发期迁移基线折叠正式设计 v1.1》§3.4、§6.1、§9.2、§10.1、§11、R13
