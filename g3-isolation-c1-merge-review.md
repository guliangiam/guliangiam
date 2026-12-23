# G3 隔离修复与 C1 合并前只读复核报告

- 复核日期：2026-12-22（沙箱 UTC 时钟为 2026-12-21T20:32Z）
- 复核人：架构师 Agent
- 复核性质：**只读复核**。未修改产品代码、未切换分支、未 commit、未 merge、未 push；为核验远端对象，将相关远端分支 fetch 到本地独立引用 `refs/review/*`。
- 复核仓库：`/workspace/guliangiam-epzqj76c`
- 委托目标：
  - `test/g3-isolation` @ `d1a25865a0ed79098614a305e0e028da84bbaf64`
  - 父提交：`1f73382a`
  - C1 分支：`chore/db-dev-baseline-fold-20261221`
- 远端只读核验（`git ls-remote origin`）：
  - `refs/heads/test/g3-isolation` → `d1a25865a0ed79098614a305e0e028da84bbaf64`
  - `refs/heads/chore/db-dev-baseline-fold-20261221` → `2bb77e283448db600dc04221fd5bf5710cfbdb4a`
  - `refs/heads/develop` → `2e937905fa5e8337d12457a0de4d1e6ce4f5fcc5`

> 证据等级：Git 对象、workflow 与测试代码为 **L1 直接静态证据**；测试负责人转述的 **12,792 PASS / 0 FAIL / 89 SKIP / 574 包 / RC=0** 为 **L2 委托运行证据**。本沙箱无 PostgreSQL/Redis/Docker/相关 DSN，未复跑全量测试，也未取得原始 `go test -json` 或 Actions URL。

---

## 0. 最终结论

1. **用户指定的 `1f73382a..d1a2586` G3 精确范围通过范围复核。**  
   该范围只有 1 个提交 `d1a25865 test: isolate G3 canary fixtures and DSN gates`，共 14 个文件、354 行新增、54 行删除；全部是 `.github/workflows/*` 或 `*_test.go`。无产品 Go、Schema、迁移、种子、权限点或注册表变化。

2. **B/C/D/E 修复从静态代码看是真实测试隔离，不是弱化断言或将失败改 SKIP。**
   - B：owner DSN 与 app DSN 分离，owner 夹具不再回退到 canary 中被覆盖成 `guliangiam_app` 的通用 DSN。
   - C：共享串行库中的组织、用户、region 等夹具改为 UUID 唯一数据；部分包通过幂等重放权威种子恢复前置数据；新增清理与写入断言。
   - D：DSN 优先级负例显式清空 `DB_DSN`、`POSTGRES_DSN`、`DATABASE_URL`，避免环境污染。
   - E：请求推导 issuer 的用例显式清空 `ISSUER_URL`，避免 CI 的 issuer 覆盖请求 host/转发头断言。
   - 精确 diff 中未发现删除既有业务断言来换取绿色；新增的主要是严格 `require.NoError`、owner DSN 缺失 skip 与种子文件定位 skip。

3. **F1/G1（`f1d742d7`）与 F2/G2（`0b7357e4`）修复方向正确且仍属 test-only。**
   - F1 将 scopeauthorizer 审计清理从 `TRUNCATE ... CASCADE` 改为有序 `DELETE`，未给 `guliangiam_app` 增加 `TRUNCATE` 权限，未改 Schema/DDL/权限注册表。
   - F2 为 DSAR 生命周期测试注入可控时钟，保留并补强了冷静期内 HTTP 409 / `CodeConflict` / `cooling window is still open` 负向断言，再推进时钟验证超窗后成功；未改短 `CoolingWindow`，未改生产状态机。

4. **89 个 SKIP 的分类框架总体成立，但总数逐条闭环仍缺原始 SKIP 清单。**  
   静态搜索在 `d1a2586` 得到 176 处 `t.Skip(...)` 调用行；这不是运行时 89 个 SKIP 的计数。MySQL DSN、专用 PG 夹具 DSN、`_verify`/reset/outbox 安全守卫、部分数据前置与 1 个路由形状子测试均有合理 skip 依据。可进一步消除的主要是 session 数据前置、路由形状拆分、可隔离 outbox 守卫；MySQL 与专用夹具 DSN 类需要新增 CI 服务或隔离库，不应通过回退共享 app DSN 或删除安全守卫来降数。  
   另发现 `webhookevents/revision_integration_test.go:39-41` 仍把任意 webhook 夹具 INSERT 错误统一转为 SKIP，属于潜在掩盖 Schema/权限/夹具漂移的 Warning，应在干净 PG18 单跑取证实锤。

5. **CI required / canary 契约未被降级。**
   - `ci.yml` 的 PR required PostgreSQL job 仍只运行 `-run '^TestDBTX_'`，并在日志出现 `--- SKIP: TestDBTX_` 时 `exit 1`。
   - `integration-canary.yml` 仅由 `schedule` / `workflow_dispatch` 触发，运行完整 `go test -tags=integration -count=1 -p=1 -timeout=1800s ./...`；没有 `-run`、`-short` 或 `continue-on-error`。其“非阻断”是**不作为 PR required check** 的治理层级，不是隐藏失败。
   - G5 仍未闭环：本复核未取得 required check 与 canary 针对 `d1a2586`/合并候选 SHA 的真实 Actions URL，也未取得分支保护设置证据；`gh` 未登录，匿名 GitHub API 此前受限。

6. **Bundle 不能按原始分支直接合入 `develop`。**
   - `f4f0a501` 在 `test/g3-isolation` 与 C1 历史中加入两个 bundle：312,378 B 与 35,973 B。
   - 远端 C1 tip `2bb77e28` 比 `test/g3-isolation` 还多一个环境快照提交，再加入 660,594 B 的第三个 bundle。
   - 只读 `git merge-tree --write-tree` 显示 raw merge 无文本冲突，但模拟合并树会包含这些 bundle；普通 merge commit 的第二父历史也会保留 blob。
   - 仅在分支顶部“删除文件并提交”不能满足“bundle 不进入 develop 历史/对象可达范围”的严格要求，除非最终采用 squash/rebase merge 且坏提交不成为 `develop` 可达父提交。
   - 推荐基于最新 `origin/develop` 创建干净集成分支，显式 cherry-pick 10 个提交并跳过 `f4f0a501` 与 `2bb77e28`；本轮不执行该写操作。

7. **C1 归档在排除 bundle 后可进入本地合并准备；C2 暂不建议启动。**  
   当前 Git 文本冲突风险低：`develop` 与 G3/C1 相对共同祖先 `1a8d1d94` 的变更路径交集为空，两次 `git merge-tree` 均 RC=0。但 G3/G4 的原始日志尚未归档到可审计位置，测试结果对应 `d1a2586` 而不是已包含最新 `develop` 7 个提交的合并候选 SHA，G5 也仍待管理员证据。按 Phase 0 v1.1 的 G1–G5 门控，**C2 结构重基线/重冻结在干净合并候选通过验证且 G5 闭环前不应启动**。

---

## 1. 复核范围、方法与拓扑

### 1.1 使用的只读引用

| 引用 | SHA | 说明 |
|---|---|---|
| merge-base | `1a8d1d948ed8282809cdfba775ed89e681b80424` | `develop`、`test/g3-isolation`、C1 分支的共同祖先 |
| `refs/review/develop` | `2e937905fa5e8337d12457a0de4d1e6ce4f5fcc5` | 复核时远端 `develop` tip |
| `refs/review/test-g3-isolation` | `d1a25865a0ed79098614a305e0e028da84bbaf64` | G3 委托 tip |
| `refs/review/c1-fold` | `2bb77e283448db600dc04221fd5bf5710cfbdb4a` | 复核时远端 C1 分支 tip |

本地工作树原分支为 `trae/agent-62cb2eb2024459fd` @ `3b23fb57`。复核结束时未切换分支；fetch 写入的是独立 `.git/refs/review/*` 元数据。

### 1.2 分支提交链

`test/g3-isolation` 相对 merge-base 有 11 个提交（旧到新）：

```text
755e2f7b fix(scripts): extract ON CONFLICT arbiter scanner
b3e5d8e7 fix(scripts): scope evolution audit SQL aliases
7af1fae0 test(audit): make RFC3164 assertion envelope-aware
47c2843d test(db): stabilize isolated integration fixtures
b615e4a8 ci: split required database gate from integration canary
3fbd4ee9 chore(db): archive pre-fold baseline and V35 WIP
f4f0a501 feat: update workspace                         # 环境快照，夹带 2 个 bundle
f1d742d7 test(scopeauthorizer): use ordered delete...   # G1/F1
0b7357e4 test(privacy): control DSAR cooling window...  # G2/F2
1f73382a fix(db): isolate archived WIP Go sources      # C1 归档补救
d1a25865 test: isolate G3 canary fixtures and DSN gates # G3
```

远端 C1 分支 `chore/db-dev-baseline-fold-20261221` 的 tip 是 `2bb77e28`，其父为 `0b7357e4`；因此它：

- 包含到 `0b7357e4` 为止的历史，包括 `f4f0a501`、F1、F2；
- 不包含 `1f73382a` 与 `d1a25865`；
- 额外包含 `2bb77e28 feat: update workspace`，只新增第三个 bundle。

`develop` 相对 merge-base 有 7 个提交，主要是 P0 UX StateView/GuidedTour、P0/P1 设计文档与 doc-id 门禁，集中在 `web/`、`docs/`、`contracts/registries/doc-ids.yaml`、`scripts/check-doc-ids.py`。

---

## 2. `1f73382a..d1a2586` 精确范围复核

### 2.1 文件清单

该范围只有 `d1a25865` 一个提交，共 14 个文件：

| 类型 | 文件 |
|---|---|
| CI | `.github/workflows/ci.yml` |
| CI | `.github/workflows/integration-canary.yml` |
| 测试 | `internal/app/risk/risk_runtime_pg_test.go` |
| 测试 | `internal/bootstrap/db_driver_test.go` |
| 测试 | `internal/bootstrap/e2e_trace_test.go` |
| 测试 | `internal/infra/postgres/applications/list_integration_test.go` |
| 测试 | `internal/infra/postgres/mfachallenges/integration_test.go` |
| 测试 | `internal/infra/postgres/organizations/list_integration_test.go` |
| 测试 | `internal/infra/postgres/privacy/export_integration_test.go` |
| 测试 | `internal/infra/postgres/regions/guard_integration_test.go` |
| 测试 | `internal/infra/postgres/uow/public_pool_pg_test.go` |
| 测试 | `internal/infra/postgres/uow/rls_integration_test.go` |
| 测试 | `internal/platform/config/validate_test.go` |
| 测试 | `internal/transport/http/api/v1/wellknown/pure_test.go` |

统计：`354 insertions(+), 54 deletions(-)`。

范围核验结果：

- 非测试产品 `.go`：0；
- `contracts/schema/**`：0；
- `db/postgresql/**`：0；
- `db/seeds/**`：0；
- `internal/bootstrap/seed_sql/**`：0；
- `contracts/registries/permissions.yaml`：0；
- 其他 `contracts/registries/**`：0；
- bundle / 二进制归档：0。

### 2.2 更宽的待合并分支范围（不同于用户指定 G3 范围）

`1a8d1d94..d1a2586` 整条分支共 778 个变更路径，其中：

- 745 个位于 `db/archive/dev-baseline-fold-20261221/**`，属于 C1 归档；
- 33 个非归档路径，包含 Phase 0 脚本、测试、workflow、env 注册表/生成物、C1 bundle 等。

宽范围静态核验：

- 非测试产品 `.go`：0；
- `contracts/schema/**`、活动 `db/postgresql/**`、`db/seeds/**`、`internal/bootstrap/seed_sql/**`：0；
- `contracts/registries/permissions.yaml`：0；
- 唯一变化的活动注册表是 `contracts/registries/env.yaml`，并同步 `.env.example` 与 `docs/generated/env-registry.md`，内容为测试专用 DSN/Redis 变量，不是权限点或产品运行时语义扩张。

因此，“只改测试/CI”对 **G3 精确 range** 完全成立；对整条待合并分支，应表述为“测试/CI/脚本/C1 归档/测试环境变量契约”，其中 C1 归档占绝大多数文件，且 bundle 必须在合并前排除。

---

## 3. B/C/D/E 修复真实性

### 3.1 B：owner DSN 与 app DSN 分离

Canary 的全量测试步骤在 `integration-canary.yml:179-192` 将三个通用运行时 DSN 覆盖为受限 app 角色：

```yaml
POSTGRES_DSN: ${{ env.POSTGRES_APP_TEST_DSN }}
DATABASE_URL: ${{ env.POSTGRES_APP_TEST_DSN }}
DB_DSN: ${{ env.POSTGRES_APP_TEST_DSN }}
```

而 workflow 级 `POSTGRES_TEST_DSN` / `GIAM_TEST_PG_DSN` 仍指向 owner DSN（`integration-canary.yml:57-70`）。

G3 后，以下 owner/seed/DDL 类测试改为只从 `POSTGRES_TEST_DSN`、`GIAM_TEST_PG_DSN` 取连接，且不回退到被覆盖的通用 DSN：

- `internal/bootstrap/e2e_trace_test.go`：新增 `e2eOwnerDSN`，用于读取 seed admin/model/enforcer 的 trace 用例；
- `internal/infra/postgres/applications/list_integration_test.go`：新增 `realSchemaOwnerDSN`；
- `internal/infra/postgres/organizations/list_integration_test.go`：新增同名 owner helper；
- `internal/infra/postgres/uow/rls_integration_test.go`：新增 `ownerFixtureDSN`，用于 probe table、grant 与 seed-backed RLS 用例；
- `internal/infra/postgres/mfachallenges/integration_test.go`：新增 `ownerIntegrationDSN`，避免直接租户夹具 INSERT 走 app 角色被 RLS/权限拒绝。

这保持了“被测运行时使用 app DSN，夹具/种子恢复使用 owner DSN”的角色分离，没有通过给 `guliangiam_app` 加 superuser、bypassrls 或 TRUNCATE 权限来让测试变绿。

### 3.2 C：共享串行库的夹具隔离与种子恢复

G3 针对 `-p=1` 共享一个 PG 库时前序包可能 TRUNCATE 业务表的问题，采用两类真实前置修复：

1. **自建 UUID 租户/主体/引用数据**
   - `risk_runtime_pg_test.go`：新建 UUID `organizations` 与 `users`，slug/username 带唯一前缀；cleanup 先删 user 再删 org，两个 DELETE 均 `require.NoError`。
   - `privacy/export_integration_test.go`：同样新建 UUID org/user，cleanup 严格断言。
   - `regions/guard_integration_test.go`：插入唯一 `region_code`（`it-region-<uuid8>`），使用 `ON CONFLICT DO NOTHING`，cleanup 按唯一 code 删除。这里 cleanup 错误目前被忽略（`_, _ = ...`），是测试卫生 Warning，但不影响主断言隔离方向。

2. **幂等恢复权威种子**
   - `e2e_trace_test.go`、`applications/list_integration_test.go`、`organizations/list_integration_test.go`、`uow/rls_integration_test.go`、`uow/public_pool_pg_test.go` 增加或调用 `ensureCanonicalSeedFixture`。
   - helper 从测试工作目录向上查找 `db/seeds/V1__guliangiam_seed_init.sql`，用 `database/sql` + pgx stdlib 执行权威幂等种子；找不到文件时 skip，执行/读取/Ping 失败则 `require.NoError` 失败。
   - 该 helper 恢复的是测试前置数据，不是放宽断言。重复执行种子的幂等性属于既有种子契约；本次未改种子文件。

Review Warning：同一 `ensureCanonicalSeedFixture` 在多个包重复复制，后续可抽成 test fixture helper 包以降低维护漂移；本轮不要求因此阻塞合并。

### 3.3 D：DSN 优先级环境污染

仓库运行时优先级为 `DB_DSN > POSTGRES_DSN > DATABASE_URL`。G3 在负例中显式清空完整链路：

- `internal/bootstrap/db_driver_test.go`
  - MySQL missing DSN 用例清空 `DB_DSN`、`POSTGRES_DSN`、`DATABASE_URL`，避免 PG app DSN 被误当成 MySQL fallback；
  - 默认 pgx missing DSN 用例补清 `DB_DSN`。
- `internal/platform/config/validate_test.go`：missing DSN panic 用例补清 `DB_DSN`。

这些修改针对真实环境变量污染，断言目标仍是“缺 DSN 必须严格失败”。

### 3.4 E：`ISSUER_URL` 环境污染

`internal/transport/http/api/v1/wellknown/pure_test.go` 中所有“由请求 host / forwarded headers 推导 issuer”的相关用例显式：

```go
t.Setenv("ISSUER_URL", "")
```

覆盖普通 HTTP、HTTPS 转发、可信代理 host、伪造 `X-Forwarded-Host`、畸形 host 与 authorization server discovery 等断言。原断言值未被删除或放宽。

### 3.5 Skip / 断言 diff 审计

`1f73382a..d1a2586` 中与 skip/assert 相关的变化呈现以下模式：

- 删除旧的 `POSTGRES_DSN not set` / `POSTGRES_DSN or DATABASE_URL required` skip；
- 替换为更精确的 `POSTGRES_TEST_DSN / GIAM_TEST_PG_DSN not set` owner DSN skip；
- 新增 seed 文件定位 skip；
- 新增大量 `require.NoError` 于夹具写入、种子读取、DB Ping、种子执行和 cleanup；
- 未发现把原失败断言改成 skip、删除错误返回断言或降低期望值的 diff。

结论：**G3 精确范围内未发现“弱化断言/把失败改 SKIP”的证据。**

---

## 4. F1/G1 与 F2/G2 专项复核

这两个提交不在 `1f73382a..d1a2586` 范围内，但位于待合并分支，且是 C2 准入门 G1/G2 的核心证据。

### 4.1 F1/G1：scopeauthorizer 有序删除

提交：`f1d742d774f4e0c1da7e0e6244d5b8b671774005`  
文件：`internal/platform/scopeauthorizer/audit_chain_integration_test.go`

关键变化：

```diff
- if _, err := cleanupTx.Exec(ctx, `TRUNCATE guliangiam.authorization_audit_records CASCADE`); err != nil {
+ // The application role has DELETE but lacks table truncation privilege.
+ // authorization_audit_records has no child-table foreign keys, so an ordered
+ // row delete preserves the app-DSN permission path without a privilege grant.
+ if _, err := cleanupTx.Exec(ctx, `DELETE FROM guliangiam.authorization_audit_records`); err != nil {
```

复核意见：

- 这是适配生产最小权限角色的测试清理修复，方向与 Phase 0 v1.1 报告 F-01 的推荐方案 A 一致。
- 未修改 `contracts/schema/**`、迁移、权限注册表或 CI 授权 SQL；未给 `guliangiam_app` 增加 `GRANT TRUNCATE`。
- 代码注释声称“该表无子表外键”。静态 diff 本身不能替代 `pg_constraint` 实库留证；测试负责人转述的全量 RC=0 是运行支持，但建议将该包定向日志与数据库约束查询结果一并归档。

### 4.2 F2/G2：DSAR 冷静期时钟

提交：`0b7357e49f67ea09acc55893290e11786b512bd3`  
文件：`internal/bootstrap/privacy_ac_integration_test.go`

关键事实：

- 新增带 mutex 的 `dsarLifecycleClock`，初始固定为 `2026-12-22 01:00:00 UTC`，实现 `clock.Clock`，可 `Advance`。
- `appprivacy.NewService` 从 `clock.SystemClock{}` 改为注入该时钟。
- SLA 断言从宽松的 `assert.WithinDuration(time.Now().Add(...), ..., 10*time.Second)` 改为精确的：

```go
assert.Equal(t, lifecycleClock.Now().Add(domain.SLABudget), created.SLADueAt)
```

- 状态推进拆为：
  1. 所有类型先到 `Verifying`、`InProgress`；
  2. 对 `RequestTypeErase` 立即尝试 `Fulfilled`；
  3. 断言返回 `apperrors.CodeConflict`、HTTP 409，错误文本包含 `cooling window is still open`；
  4. `lifecycleClock.Advance(domain.CoolingWindow + time.Minute)`；
  5. 再推进到 `Fulfilled` 并断言成功。

复核意见：

- 该修复同时闭合冷静期负向路径和超窗正向路径，没有改短 `domain.CoolingWindow`，没有修改生产状态机。
- Diff 仅限测试文件，符合 G2 验收方向。
- 仍需归档 `TestACPRIV001_DSARLifecyclePostgres` 在干净 PG18 上的 `-tags=integration -count=1 -v` 原始日志，以便 G3/G4 审计。

---

## 5. 89 SKIP 分类复核

### 5.1 静态盘点口径

在 `d1a2586` 上：

- `git grep` 得到 **176 处** `t.Skip(...)` / `t.Skipf(...)` 调用行；
- 其中 skip 行文本匹配 MySQL 的有 **46 处**；
- `skipping integration test in short mode` 相关调用有 **13 处**；
- 常见环境变量包括：`MYSQL_DSN`（43 次）、`GIAM_TEST_PG_DSN`（43 次）、`POSTGRES_TEST_DSN`（34 次）、`AUDIT_VERIFY_TEST_DSN`、`ORG_CREATE_VERIFY_DSN`、`P1_VERIFY_DSN`、`PLATFORM_ADMIN_PG_FIXTURE_DSN/APP_DSN`、`ROLE_INHERITANCE_PG_FIXTURE_DSN/APP_DSN`、`CONTACT_LOCK_PG_FIXTURE_DSN/APP_DSN` 等。

静态调用点数不等于运行时 SKIP 数：同一测试函数可能有多个 skip 分支，且大量 skip 只在 DSN 缺失或安全条件不满足时触发。要精确核对委托的 89 SKIP，需要完整 `go test -json` 或包含每个 `--- SKIP:` 行的日志。本次在共享盘本 Agent 目录未发现 `d1a2586` / 12,792 / G3 全量日志；仅发现 F1/F2 定向日志目录。

### 5.2 分类表

| 类别 | 典型证据 | 复核判断 | 可消除性 / 后续动作 |
|---|---|---|---|
| MySQL DSN / 方言 | `MYSQL_DSN`、`GIAM_TEST_MYSQL_DSN`、`RESOURCE_OBJECT_MYSQL_DSN`；多处要求 MySQL 库名以 `_verify` 结尾 | Canary 只提供 PG18 + Redis8，不提供 MySQL 8.4；跳过成立 | 需要独立 MySQL 8.4 service/workflow；不应在 PG canary 中强行运行，也不应让 MySQL 用例回退 PG DSN |
| 专用 PG 夹具 DSN | `AUDIT_VERIFY_TEST_DSN`、`ORG_CREATE_VERIFY_DSN`、`P1_VERIFY_DSN`、`PLATFORM_ADMIN_PG_FIXTURE_DSN/APP_DSN`、`ROLE_INHERITANCE_PG_FIXTURE_DSN/APP_DSN`、`CONTACT_LOCK_PG_FIXTURE_DSN/APP_DSN` | 通用 canary env 未设置这些变量；专用隔离库/角色缺失时 skip 符合设计 | 可为每个专用夹具建隔离库、角色和 job；不应回退共享 app DSN 或降低夹具隔离要求 |
| 安全 / 隔离守卫 | 数据库名必须含 `_verify` 或 `integration`；`ALLOW_SCHEMA_RESET=1`；outbox 存在 pending/processing 时拒绝 broad worker；symlink 不支持 | 属 fail-closed 安全守卫，不是假绿；canary 库名 `guliangiam_integration_verify` 满足名称要求 | reset 类应保留显式确认；outbox 守卫可用独立库/schema 或确定性 drain 消除；symlink 取决于文件系统能力 |
| 数据前置 | `e2e_trace_test.go:220-225`：`no session row in the target database`；新增 seed 文件定位 skip | session 不是种子保证数据，skip 有注释说明且 instrumentation 另有 user repo 用例覆盖；seed 文件 skip 在正常 Actions checkout 中不应触发 | 可在测试内创建最小 session 夹具并清理，以减少环境依赖；若 seed helper skip 在 CI 出现，应检查工作目录/检出完整性 |
| 路由形状子测试 | `internal/transport/http/api/v1/users/tenant_delete_relations_test.go:507-509`：`route has no child id to cross` | 表驱动中部分路由没有 `otherID`，该交叉子测试形状不适用；1 个 skip 合理 | 可重构为只生成适用子测试，降低运行时 skip 计数；优先级低 |
| `-short` 模式 | 13 处 `skipping integration test in short mode` | Canary 命令没有 `-short`，若日志中出现这类 SKIP，需要核对实际命令或环境 | 正常 G3/G4 canary 的 89 SKIP 不应包含 `-short` 类；如出现则运行口径与委托不一致 |
| 通用 owner DSN 缺失 | G3 后改为 `POSTGRES_TEST_DSN` / `GIAM_TEST_PG_DSN` 缺失 skip | 干净 canary 显式设置这两个 owner DSN，因此这些 skip 不应出现在 89 中 | 若原始日志仍有这些 skip，应核对运行 shell 是否继承了 workflow env、是否手工执行而非 Actions 步骤 |

### 5.3 需要单独跟踪的 Warning：webhook 夹具错误被泛化为 SKIP

`internal/infra/postgres/webhookevents/revision_integration_test.go:33-41`：

```go
_, err = pool.Exec(ctx, `INSERT INTO guliangiam.webhooks (...) VALUES (...)`, ...)
if err != nil {
    t.Skipf("webhook fixture columns differ in this database: %v", err)
}
```

问题：

- 任意 INSERT 错误——列漂移、NOT NULL、权限不足、类型错误、RLS、约束失败——都会变成 SKIP；
- 该 skip 不在本次 `1f73382a..d1a2586` diff 中，不是 G3 引入；
- 但它可能让真实迁移/Schema/测试夹具漂移在全量报告中被计入“环境 SKIP”，与 G4“必需 AC 不得用 SKIP 充数”的证据要求冲突。

建议复验：

```bash
POSTGRES_TEST_DSN='postgres://.../guliangiam_integration_verify?sslmode=disable' \
go test -tags=integration ./internal/infra/postgres/webhookevents \
  -run '^TestWebhookEventUpdateCASPostgres$' -count=1 -v
```

- 若 PASS：保留现状但建议后续收窄 skip 条件；
- 若 SKIP：必须保留完整 `%v` 错误并判定是测试夹具列过期、权限问题还是迁移漂移；在修复或登记经批准的开放项前，不应把该 SKIP 当作合理环境缺口关闭。

### 5.4 可消除 SKIP 的优先级

1. **先取得 89 条 SKIP 的包名/测试名/原因**，与上述分类逐项对账；没有清单前不宜承诺“全部合理”。
2. 可安全优化：
   - 为 session trace 用例自建最小 session 夹具；
   - 将无 child id 的路由表项拆成不生成交叉子测试；
   - 为 broad role worker 提供独立 outbox 库/schema 或测试前置确定性 drain。
3. 需新增 CI 资源：
   - MySQL 8.4 service；
   - `AUDIT_VERIFY_TEST_DSN`、`P1_VERIFY_DSN`、`ORG_CREATE_VERIFY_DSN`、各 `*_PG_FIXTURE_DSN` 的隔离库/角色/job。
4. 不应为降 SKIP 数而做：
   - 给 `guliangiam_app` 加 superuser/bypassrls/TRUNCATE；
   - 让专用夹具回退共享 app DSN；
   - 删除 `_verify`、outbox pending、`ALLOW_SCHEMA_RESET` 等守卫；
   - 把真实夹具/Schema 错误继续静默转 SKIP。

---

## 6. CI / Canary DSN 契约与 G5

### 6.1 Required `postgres-integration`

`ci.yml:176-202` 定义 owner/app 两类 DSN：

- owner：`POSTGRES_DSN`、`POSTGRES_TEST_DSN`、`DATABASE_URL`、`GIAM_TEST_PG_DSN`、`IDEMPOTENCY_TEST_DSN`、`KEYS_PRIVATE_KEY_TEST_DSN`、`RESOURCE_OBJECT_PG_DSN`；
- app：`DB_DSN`、`POSTGRES_RLS_TEST_DSN`、`POSTGRES_APP_TEST_DSN`、`GIAM_TEST_PG_APP_DSN`。

关键控制：

- `ci.yml:211-229` 创建隔离库 `guliangiam_integration_verify` 和 `guliangiam_app`，角色属性为 `NOSUPERUSER NOBYPASSRLS NOCREATEDB`；
- `ci.yml:236-240` 迁移种子步骤临时将 `DB_DSN` 设为 owner DSN，并执行 `go run ./cmd/migrate up --seed`；
- `ci.yml:242-257` 只授予 DML/sequence/function 等运行时权限；
- `ci.yml:260-283` 校验所有 DSN 指向隔离库，并通过 `POSTGRES_RLS_TEST_DSN` 断言 `rolsuper=f|rolbypassrls=f`；
- `ci.yml:285-293` required 测试仍为：

```bash
go test -tags=integration ./internal/infra/postgres \
  -run '^TestDBTX_' -count=1 -v 2>&1 | tee /tmp/m001-dbtx-integration.log
if grep -Eq -- '--- SKIP: TestDBTX_' /tmp/m001-dbtx-integration.log; then
  echo "::error::Required M-001 PostgreSQL integration test was skipped"
  exit 1
fi
```

补充事实：`-run '^TestDBTX_'` 当前匹配 5 个函数：

- `TestDBTX_SpanNames`（普通单元测试）；
- `TestDBTX_DBTX_Exec_Integration`；
- `TestDBTX_DBTX_QueryRow_Integration`；
- `TestDBTX_SessionsRepo_Integration`；
- `TestDBTX_Transaction_Integration`。

workflow 注释中的“4 cases”指 4 个真实 PG 集成用例，措辞略不精确，但不影响 SKIP fail 守卫。建议后续把注释改成“4 个 PG 集成用例 + 1 个同前缀单元测试”，属 Nit。

`ci.yml:361` 附近的 P1 seed verify 还对 `--- SKIP|no tests to run|\[证据不足\]` 采取失败策略，未发现 required 路径允许 skip 假绿。

### 6.2 Full integration canary

`integration-canary.yml:18-22`：

```yaml
on:
  schedule:
    - cron: '17 18 * * *'
  workflow_dispatch:
```

没有 `pull_request` 触发。

`integration-canary.yml:92-102` 明确：

- 完整 `-tags=integration ./...` 套件的夜间/手动 canary；
- 失败在 Actions 页面真实可见；
- 不使用 `continue-on-error`；
- 不是 PR required check；
- 连续 3 次夜间全绿后再评估提升阻断。

全量步骤 `integration-canary.yml:179-192`：

```yaml
env:
  POSTGRES_DSN: ${{ env.POSTGRES_APP_TEST_DSN }}
  DATABASE_URL: ${{ env.POSTGRES_APP_TEST_DSN }}
  DB_DSN: ${{ env.POSTGRES_APP_TEST_DSN }}
run: go test -tags=integration -count=1 -p=1 -timeout=1800s ./...
```

复核结论：canary 没有被改成 skip、`-short`、`-run` 过滤或 `continue-on-error`。“非阻断”仅表示不决定 PR 合并；失败仍应作为 G3/G4/G5 证据缺口处理。

### 6.3 G5 仍待管理员证据

以下证据本次无法从本地 Git 或未认证网络取得：

1. PR 上 required `PostgreSQL Integration Suite` / job `postgres-integration` 的真实 run URL 与成功结果；
2. `integration-canary.yml` 针对 `d1a2586` 或合并候选 SHA 的 `workflow_dispatch` / schedule run URL 与结果；
3. GitHub 分支保护设置中 `postgres-integration` 已列为 required check 的设置页链接或截图；
4. 与 12,792 PASS / 89 SKIP 对应的 `go test -json`、完整日志或 CI artifact。

因此 **G5 必须继续保持 open/待管理员确认**，不能仅凭测试负责人转述的本地干净环境结果关闭。

---

## 7. Bundle 历史与最小清理方案

### 7.1 已确认进入待合并历史的 bundle

| 提交 | 文件 | Git blob | 大小 |
|---|---|---|---:|
| `f4f0a501` | `artifacts/db-plan-a-fold-c1-archive-20261221T162510Z.bundle` | `f68254974b84ee84b36e037ecff0ab015d56faab` | 312,378 B |
| `f4f0a501` | `artifacts/db-plan-a-fold-phase0-20261221T150914Z.bundle` | `60641ff6ea2997ff55f99e602f2fd28eff4d0bb8` | 35,973 B |
| `2bb77e28` | `artifacts/db-f1-f2-fixes-20261221T163546Z.bundle` | `e8ccee479bfb639aadc1dbc1cf74443602359349` | 660,594 B |

只读对象可达性：

```text
git rev-list --objects develop..test/g3-isolation
  -> 前两个 bundle

git rev-list --objects develop..c1-fold
  -> 三个 bundle
```

`develop` 当前树中已有一个历史 bundle：

```text
artifacts/db-persistence-standardization.bundle  # 1,281,119 B
```

这是**本次合并前已存在的存量问题**，不是 G3/C1 新增；建议另开清理项评估，不应在本次合并清理中顺手删除，以免扩大范围。

`.gitignore` 当前没有 `*.bundle` 规则；`scripts/check-bundle-budget.py` 是前端首屏 bundle 预算，不是 Git 二进制 bundle 守卫。

### 7.2 Raw merge 模拟

执行只读：

```bash
git merge-tree --write-tree --name-only \
  refs/review/develop refs/review/test-g3-isolation

git merge-tree --write-tree --name-only \
  refs/review/develop refs/review/c1-fold
```

结果：

- G3 raw merge：RC=0，模拟 tree `eac8f7b5690175841f3665f685b7e708bda61c5e`；树中包含存量 bundle + `f4f0a501` 的两个 bundle。
- C1 raw merge：RC=0，模拟 tree `4ac2aefc8073387ca77744bda6b3eebd41a356ec`；树中包含存量 bundle + 三个 C1/G3 bundle。
- 两个模拟均无冲突信息输出。

因此问题不是文本冲突，而是**合并树和历史对象卫生**。

### 7.3 方案 A：顶部新增删除提交

做法：在分支顶部 `git rm` bundle 后新增删除提交。

- 优点：不改写已发布历史，不需要 force push，适合多人共享分支。
- 限制：若通过普通 merge commit 合入本地 `develop`，`f4f0a501` / `2bb77e28` 仍是第二父历史中的可达提交，bundle blob 仍可从 `develop` 历史到达。
- 结论：**不满足“不能把 bundle 带进 develop”的严格含义**。只有在平台最终使用 squash merge 或 rebase merge，且坏提交不进入 `develop` 可达历史时，顶部删除才可能让主干历史不含这些 blob；这依赖合并方式，不适合作为本地普通 merge 的默认保证。

### 7.4 方案 B：重写现有远端分支历史

做法示例：

- 对 `test/g3-isolation`：用 rebase 丢弃 `f4f0a501`；
- 对 C1 分支：丢弃 `f4f0a501` 与 `2bb77e28`；
- 若要清除所有历史中的 `artifacts/*.bundle`，可评估 `git filter-repo --path-glob '*.bundle' --invert-paths`。

优点：可保持 raw branch merge topology，并彻底移除坏对象。  
缺点：分支已在远端且可能由测试、DB、架构等多 Agent/多人引用；需要协调、备份、`--force-with-lease` 与重新核验 SHA。用户本轮明确要求不合并不推送，因此不应执行。

### 7.5 推荐方案 C：基于最新 `develop` 建干净集成分支并 cherry-pick

这是本轮推荐的**最小、可审计、不改写远端分支**方案。先 fetch 最新 `origin/develop`，然后：

```bash
git fetch origin develop
git switch -c integration/c1-g3-clean-20261222 origin/develop

git cherry-pick \
  755e2f7b \
  b3e5d8e7 \
  7af1fae0 \
  47c2843d \
  b615e4a8 \
  3fbd4ee9 \
  f1d742d7 \
  0b7357e4 \
  1f73382a \
  d1a25865
```

明确跳过：

- `f4f0a501`：环境自动快照，仅新增两个 bundle；
- `2bb77e28`：C1 远端环境自动快照，仅新增第三个 bundle。

说明：

- `3fbd4ee9` 是 C1 归档主提交；
- `f1d742d7`、`0b7357e4` 是 G1/G2 测试修复；
- `1f73382a` 是 C1 归档补救，只改 `db/archive/dev-baseline-fold-20261221/**`；
- `d1a25865` 是 G3 精确隔离修复。

Cherry-pick 后、合并前执行：

```bash
# 合并差异树不得出现 bundle
git diff --name-only origin/develop...HEAD | grep -E '\.bundle$' && exit 1 || true

# develop..HEAD 可达对象中不得出现新 bundle 路径
git rev-list --objects origin/develop..HEAD \
  | awk '$2 ~ /\.bundle$/ { print; bad=1 } END { exit bad }'

# 只读合并模拟应无冲突
git merge-tree --write-tree --name-only origin/develop HEAD

# 工作树与分支状态
git status --short --branch
```

如团队要求保留 raw branch 的 merge topology，则只能选择方案 B 并走分支重写/force-with-lease 协调；本轮未执行任何此类操作。

### 7.6 防复发建议

可在后续独立 chore/CI 中增加（本报告不直接改）：

- `.gitignore` 增加 `artifacts/**/*.bundle` 或更精确的 bundle 归档目录规则；已跟踪的存量 `artifacts/db-persistence-standardization.bundle` 需单独决定是否移除；
- PR diff 守卫禁止新增 `*.bundle` 二进制归档，除非有明确 release/证据例外；
- 环境自动快照 Agent 应避免把共享盘/本地 artifact 目录纳入 Git 提交。

---

## 8. 合并顺序、冲突预判与合并后验证

### 8.1 推荐本地合并顺序

1. `git fetch origin develop`，确认本地 `develop` 与远端 `2e937905...` 一致；若远端又前进，以最新 SHA 重新做只读 merge-tree。
2. 创建 `integration/c1-g3-clean-20261222`。
3. 按第 7.5 节顺序 cherry-pick 10 个提交，跳过 `f4f0a501`、`2bb77e28`。
4. 执行 bundle 缺席校验、`git merge-tree` 与 `git status`。
5. 在干净候选 SHA 上跑最小门禁与定向测试。
6. 若候选 SHA 验证通过且用户另行明确授权，再合入本地 `develop`；本轮不 merge。
7. 不直接 merge raw `test/g3-isolation` 或 raw C1 tip：前者含 `f4f0a501` 两个 bundle，后者还含 `2bb77e28` 第三个 bundle。

如果团队坚持拆成两个 PR：

- PR-A：Phase 0 脚本/CI/测试 + C1 归档与补救；
- PR-B：F1/F2 + G3 DSN/夹具隔离。

但现有历史是线性交织的，单条干净 integration train 更能保留原始顺序、减少重复解冲突；拆分时需特别处理 `1f73382a` 与 `3fbd4ee9` 的归档路径依赖。

### 8.2 冲突预判

已核验事实：

- `develop` 与 `test/g3-isolation` 的 merge-base 为 `1a8d1d94`；
- `comm` 比较 `1a8d1d94..develop` 与 `1a8d1d94..test/g3-isolation` 的变更路径交集为空；
- `develop + test/g3-isolation` 与 `develop + c1-fold` 的 `git merge-tree --write-tree` 均 RC=0；
- C1 的 745 个归档文件集中在 `db/archive/dev-baseline-fold-20261221/`，与 `develop` 的 `web/`、`docs/`、doc-id 脚本不重叠；
- `1f73382a` 也只修改 C1 归档目录。

因此**文本冲突风险低**。

需关注的是非文本/语义一致性：

- G3/Phase 0 分支修改 `contracts/registries/env.yaml`、`.env.example`、`docs/generated/env-registry.md`；
- 最新 `develop` 修改 doc-id 注册表、`scripts/check-doc-ids.py` 与设计文档；
- 路径虽不重叠，合并后仍应跑注册表/生成物/文档门禁，防止语义漂移；
- C1 归档中的旧文档、旧 `doc-ids.yaml`、旧 SHA256SUMS 是冻结证据，不应为对齐最新 `develop` 而手工更新归档快照；若门禁扫描归档，应沿用 `1f73382a` 的隔离/豁免方式。

### 8.3 干净候选 SHA 上的建议验证

最小静态/编译：

```bash
go build ./...
go vet ./...
bash scripts/check-layers.sh
bash scripts/check-module-boundaries.sh --strict
```

注册表/生成物：

```bash
python3 scripts/check-registry-sync.py --strict
python3 scripts/gen_env_vars.py --check
bash scripts/check-generated-zero-diff.sh
python3 scripts/check-doc-ids.py
```

G1/G2/G3 定向：

```bash
go test -tags=integration ./internal/platform/scopeauthorizer \
  -run '^TestAuditWriter_EndToEnd$' -count=1 -v

go test -tags=integration ./internal/bootstrap \
  -run '^TestACPRIV001_DSARLifecyclePostgres$' -count=1 -v

go test -tags=integration ./internal/bootstrap \
  -run 'TestE2E_Trace|TestDriver' -count=1 -v

go test -tags=integration ./internal/infra/postgres/... \
  -run 'TestList_AgainstRealSchema|TestIntegration_ConcurrentConsumeAllowsOneWinner|TestCrossRegionGuardPostgres|TestListDeploymentRegionsPostgres|TestCollectSubjectDataPostgres|TestRiskDecisionAppealAuditPostgres|TestSetTenantContext|TestResolveBuiltInApplication' \
  -count=1 -v
```

合并候选全量证据：

- 若资源允许，应在干净 PG18（迁移 + 种子）+ Redis8 上对**合并候选 SHA** 重跑：

```bash
go test -tags=integration -count=1 -p=1 -timeout=1800s ./...
```

原因：委托的 12,792 PASS / 89 SKIP 对应 `d1a2586`，尚未包含最新 `develop` 的 7 个提交。虽然这些提交主要是前端/文档且 Go 产品代码路径交集为空，运行时风险预计较低，但 G3/G4 证据应与实际拟合并 SHA 对应。

---

## 9. C2 是否可启动

Phase 0 v1.1 门控要求 **G1–G5 全部满足前不得开始 C2 结构重基线提交**。当前状态：

| 门 | 静态/委托状态 | 本复核结论 |
|---|---|---|
| G1 / F1 | `f1d742d7` 已将 TRUNCATE 改为有序 DELETE，无权限扩张 | 代码侧基本闭环；建议归档 app-DSN 定向实跑日志 |
| G2 / F2 | `0b7357e4` 已注入可控时钟并保留冷静期 409 负向路径、补超窗成功路径 | 代码侧基本闭环；建议归档定向 `-v` 日志 |
| G3 | 测试负责人称干净 PG18 + Redis8 定向与全量前置通过 | 有 L2 转述，但本复核未见原始环境记录/日志；需归档 |
| G4 | 委托结果为 12,792 PASS / 0 FAIL / 89 SKIP / 574 包 / RC=0 | 结果积极，但缺 `go test -json`/完整日志与 89 条 SKIP 名称；且需覆盖合并候选 SHA |
| G5 | Required/canary Actions URL 与分支保护设置未提供 | **未闭环，必须待管理员确认** |
| 合并卫生 | Raw 分支含 3 个 bundle；干净 cherry-pick 方案尚未执行/验证 | **未闭环** |

最终判断：

- **C1 归档内容**：在排除 `f4f0a501`、`2bb77e28` 且干净候选通过静态/定向门禁后，可进入本地 `develop` 合并准备；本轮不执行合并。
- **C2 structure rebaseline / 重冻结**：**暂不启动**。需先完成干净集成分支、G3/G4 原始证据归档、合并候选 SHA 验证、G5 Actions/分支保护证据，并确认 C2 只抽取 M-003 的 7 增 1 删索引差量与重冻结 `structure:V1` / `data:V2`，不得夹带 G3 测试修复、bundle、demo 数据或其他 Schema 语义变更。

---

## 10. 未验证边界

1. 本沙箱无 `psql`、`redis-cli`、Docker 或可用 PostgreSQL/Redis DSN，未复跑 G3/G4 全量测试。
2. 12,792 PASS / 0 FAIL / 89 SKIP / 574 包 / RC=0 为测试负责人委托转述；未取得原始 `go test -json`、完整 stdout/stderr 或 CI artifact。
3. 89 个运行时 SKIP 未逐条对账；本报告的分类来自 `d1a2586` 静态代码、workflow env 与 skip 文本。
4. `gh` 未登录，匿名 GitHub API 受限；`git ls-remote` 只证明远端分支 tip，不证明 check run、Actions 结果或分支保护设置。
5. 未执行 `git bundle verify` 或解开三个 bundle；结论针对它们作为 Git blob 进入提交树/历史的事实，不评价 bundle 内部内容。
6. `develop` 已有的 `artifacts/db-persistence-standardization.bundle` 是存量问题，未评估其内容、敏感性或清理方式。
7. 只读 `git merge-tree` 证明当前 refs 下无文本冲突；若操作员 fetch 后 `origin/develop` 再前进，应重新模拟。
8. 本报告未修改任何代码、受控文档、注册表或生成物；报告文件本身是应用户要求写入工作区的交付物。

---

## 附录 A：关键复核命令索引

```bash
# 远端 tip
git ls-remote origin \
  refs/heads/test/g3-isolation \
  refs/heads/chore/db-dev-baseline-fold-20261221 \
  refs/heads/develop

# G3 精确范围
git diff --name-status 1f73382a..d1a25865a0ed79098614a305e0e028da84bbaf64
git diff --stat       1f73382a..d1a25865a0ed79098614a305e0e028da84bbaf64

# 宽范围禁入路径
git diff --name-only 1a8d1d94..refs/review/test-g3-isolation \
  -- '*.go' ':(exclude)**/*_test.go'
git diff --name-only 1a8d1d94..refs/review/test-g3-isolation \
  -- contracts/schema db/postgresql db/seeds internal/bootstrap/seed_sql
git diff --name-only 1a8d1d94..refs/review/test-g3-isolation \
  -- contracts/registries

# Bundle 可达性与模拟合并
git rev-list --objects refs/review/develop..refs/review/test-g3-isolation \
  | awk '$2 ~ /\.bundle$/'
git rev-list --objects refs/review/develop..refs/review/c1-fold \
  | awk '$2 ~ /\.bundle$/'
git merge-tree --write-tree --name-only \
  refs/review/develop refs/review/test-g3-isolation
git merge-tree --write-tree --name-only \
  refs/review/develop refs/review/c1-fold
```

## 附录 B：建议归档的最小证据包

1. `d1a2586` 或干净合并候选 SHA 的完整 `go test -json` 输出（至少包含 package/action/test/elapsed 字段）；
2. 89 条 `--- SKIP:` 行及对应环境变量/守卫原因；
3. F1、F2、G3 受影响包的 `-tags=integration -count=1 -v` 定向日志；
4. 干净 PG18 数据库名、迁移/种子命令、`current_database()` 与角色属性查询输出（不得包含密码或真实个人数据）；
5. required `PostgreSQL Integration Suite` run URL；
6. `integration-canary.yml` 的 schedule/workflow_dispatch run URL；
7. GitHub 分支保护 required checks 设置页链接或截图；
8. 干净 integration train 的 SHA、`git diff --name-only`、bundle 缺席校验和合并模拟结果。
