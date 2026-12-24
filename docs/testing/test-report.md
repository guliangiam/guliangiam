---
doc_id: GL-IAM-TST-004
title: 测试执行报告
version: 1.17.1
status: draft
owner: 测试负责人
approver: null
baseline: e62079af
upstream:
- GL-IAM-TST-003
downstream:
- GL-IAM-REL-001
- GL-IAM-REL-003
related:
- docs/testing/test-plan.md
- docs/testing/test-case-matrix.md
- .github/workflows/ci.yml
- contracts/registries/known-red.yaml
- contracts/registries/open-items.yaml
- docs/release/delivery-validation-report.md
classification: internal
---

# 测试执行报告

| 版本 | 日期 | 编制/修改角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.17.1 | 2026-12-24 | 文档工程师 | 按 J-05 更正证据 SHA 可解析性：`8df1442` 为外部 handoff/DB 复验工作区 SHA，仓内映射见 `bcceaaa7`/`cadcdca8`；不新增测试通过结论 | 待评审（07c 仅授权整改，非批准） |
| 1.0.0 | 2026-12-13 | 测试负责人 | 建立只记录真实命令、退出码、覆盖率和未验证边界的报告结构 | 待评审 |
| 1.0.1 | 2026-12-19 | 架构负责人 | 移除未入库的过程证据引用，改为文字说明 | 待评审 |
| 1.1.0 | 2026-12-20 | 测试负责人（文档工程师代笔） | 按 `F=e62079af` 重记本轮实际执行的门禁、构建与目标测试，登记 11 处错误语义失败和未执行范围 | 待评审 |
| 1.2.0 | 2026-12-20 | 测试负责人（文档工程师代笔） | 补入 E2E 首轮 42 例 37 通过/5 失败、Playwright 23/24 与 OpenAPI operation 覆盖 31/780=3.97% | 待评审 |
| 1.3.0 | 2026-12-20 | 测试负责人（文档工程师代笔） | 登记修复 HEAD `5146e76b`：F1–F5、11 处 422、生成物零差异已修；修复后 E2E 未重跑 | 待评审 |
| 1.4.0 | 2026-12-20 | 测试负责人（文档工程师代笔） | E2E 复跑 42/42、Playwright 24/24，F1–F5 关闭；新增 F6 P2；operation 覆盖仍 3.97% | 待评审 |
| 1.5.0 | 2026-12-20 | 测试负责人（文档工程师代笔） | F6 已在 `48579fea` 修复（ptype/rule 分离）待 E2E/DB 复验；F1 加载指标与 MySQL 单测关闭残留；新增 `OPEN-API-126` 数据清理；覆盖仍 3.97% | 待评审 |
| 1.6.0 | 2026-12-20 | 测试负责人（文档工程师代笔） | `48579fea` E2E 复跑 43/43、Playwright 24/24：F6 关闭（列位正确、同 kind 200/跨 kind 403）；`OPEN-API-126` 待 DB 清理；覆盖 4.23%（33/780） | 待评审 |
| 1.7.0 | 2026-12-20 | 测试负责人（文档工程师代笔） | F6 DB 双层复验 PASS（旧版 `p\|p\|f6probe\|users\|read`→false，新版 `p\|f6probe\|built-in\|users\|read`→true）；`OPEN-API-126` ①–④ 执行但 ④ 缺脚本、`shifted_ptype` 无指标；Redis/GaussDB/备份恢复未验证 | 待评审 |
| 1.8.0 | 2026-12-20 | 测试负责人（文档工程师代笔） | ④ 脚本已交付（默认只读、`--repair` 三重约束、`--restore-from`、库名守卫；15 单测 + 真实 PG），待合并 + 一次执行记录；`shifted_ptype`/`--include-grouping`/CI 未完成 | 待评审 |
| 1.9.0 | 2026-12-20 | 测试负责人（文档工程师代笔） | `e7333a0a` 合入 ④ 脚本（17 单测、CI/`verify-docs`/Makefile）、`shifted_ptype` 指标 PG/MySQL、g 行 `pType:"g"`；`OPEN-API-126` 缺口收窄为各环境只读核查归档；DB A+B 与 43 例复跑中 | 待评审 |
| 1.10.0 | 2026-12-20 | 测试负责人（文档工程师代笔） | `OPEN-API-126` A+B+C+D 在 `e7333a0a` 闭环并置 `closed: true`（核查 2→重存→`--repair` 归零→`Enforce` allow/deny→exit 0；指标累加并随删行停止）；DBD-006 新增 DBP-17 | 待评审 |
| 1.11.0 | 2026-12-20 | 测试负责人（文档工程师代笔） | `e7333a0a` 复跑 HTTP E2E 44/44、Playwright 24/24；F6 PASS；metrics-01 `shifted_ptype` 单次 reload +2（DB C 为 +1，疑似双计，交全栈排查）；`/metrics` 带 `X-Warning: METRICS_SCRAPE_TOKEN not set`（开发 fail-open）；覆盖仍 4.23% | 待评审 |
| 1.12.0 | 2026-12-20 | 测试负责人（文档工程师代笔） | `9a88fe18` 修复 OBS-METRICS-01 根因（冷缓存 `NewEnforcer` + 显式 `LoadPolicy` 双加载），新增 `reload_single_load_test.go`，状态改已修复待 metrics-01 复验；`release-plan.md` 1.0.2 明确生产必设 `METRICS_SCRAPE_TOKEN` | 待评审 |
| 1.13.0 | 2026-12-20 | 测试负责人（文档工程师代笔） | `9a88fe18` 复跑 metrics-01 `before=0 → after=1`（+1 PASS）关闭 OBS-METRICS-01；E2E 44/44、Playwright 24/24；覆盖 32/780 = 4.10%（旧库缺 `POST /auth/password/change`，全新库预期 33/780 = 4.23%） | 待评审 |
| 1.14.0 | 2026-12-20 | 测试负责人（文档工程师代笔） | 60% 档位扫描：触达 539/780 = 69.1%（2xx 225/28.8%、仅 4xx 301、仅 5xx 13）；新增 F7 P1（`GET /api/v1/privacy/consents` 500）与 F8 P2（12 个不存在 UUID 返回 500，应 404）；首版夹具误删种子已重建（非产品缺陷） | 待评审 |
| 1.15.0 | 2026-12-20 | 测试负责人（文档工程师代笔） | 按测试工程师最新基线：HTTP E2E 46 例（44 通过 / 2 失败）；覆盖 538/780 = 68.97%（2xx 224、仅 4xx 301、仅 5xx 13）；F7 `privacy/consents` 500；F8 为 11×500 + 1×400（`actions/{id}/versions` 400/404 契约待统一）；修复后判据 46/46 | 待评审 |
| 1.16.0 | 2026-12-20 | 测试负责人（文档工程师代笔） | 数据库收尾：备份恢复 PASS（166 表行数/md5/账本/授权指纹一致）；PG 23/23 包、MySQL 74 包 ok（mysql/outbox 同库串跑守卫风险）；Redis 探针 429（P2）与启动/运行期语义不一致（F2，待架构裁决）；根包 `internal/infra/postgres` 测试变量口径缺口；GaussDB/openGauss/KingbaseES 无实例未验证 | 待评审 |
| 1.17.0 | 2026-12-20 | 测试负责人（文档工程师代笔） | 对齐 ADR-019 1.1.0 架构裁决：Redis 故障时 `/healthz`/`/livez`/`/readyz` 状态码不变（`/metrics` 走 ops token，可能 401，不在恒 200 集合）、业务 fail-close 429、`/readyz` 200+degraded、启动不 fail-fast；`RATE_LIMIT_REDIS_FAILURE_MODE=reject|local`；断连演练与阈值校准保持 open | 待评审 |

## 1. 报告状态与执行对象

**结论：E2E 复跑 44/46（2 失败，Playwright 24/24），F6 另获 DB 双层 PASS，但验收仍 FAIL；F7/F8 待修复，修复后判据 46/46。** `metrics-01` 曾出现的 `shifted_ptype` 单次 reload **+2** 已由 `9a88fe18` 修复（冷缓存 `NewEnforcer` 加载 + 显式 `LoadPolicy` 双加载，新增 `reload_single_load_test.go`），复跑 `before=0 → after=1`（+1）**PASS**，`OBS-METRICS-01` 关闭；`/metrics` 的 `X-Warning: METRICS_SCRAPE_TOKEN not set` 属非生产 fail-open，生产按 `release-plan.md` 1.0.2 必须设置 token，未设拒绝启动。 F1–F6 与 11 处 400/422 已关闭，F1 的 PG/MySQL 真实库复验 PASS；F6（`POST /enforcers/{id}/policies` 写 `p` 行错位）经 E2E 44/46（落库 `ptype=p`、`v0=<角色>`、`v1=built-in`、`v2=captcha-providers`、`v3=read`，未 `/reload` 即同 kind 200 / 跨 kind 403）与 DB 双层复验（旧版 `p|p|f6probe|users|read` → `Enforce=false`，新版 `p|f6probe|built-in|users|read` → `Enforce=true`）关闭。`OPEN-API-126` ①–④ 已在真实库执行（错位行写入、`pg_dump`+快照备份、重存、删除；授权指纹不变、账本未动）；`OPEN-API-126` 已关闭：A+B+C+D 已在 `e7333a0a` 真实库闭环：A 干净库 `misaligned_rows=0`；B 注入 `v0='p'`/`v0='g'` 两条 → 核查 2 → 经 API 重存（p 用 `pType:"p"`、g 用 `pType:"g"`）→ `--repair` 删除 2、归零、非错位指纹不变、`Enforce` allow/deny → exit 0；C `shifted_ptype` 累加、删行停止；D 归档 `.trae/documents/openapi-126-audit-2026-12-20.{txt,json}` 与修复前备份 `.sql`，登记册置 `closed: true`，DBD-006 新增 DBP-17。`govulncheck`/`trivy`/`-race`、MySQL 全矩阵、回滚/RLS、备份恢复演练、全量 Go/前端未执行；Redis 未启动，GaussDB/KingbaseES 未验证；operation 覆盖 538/780=68.97%（60% 档位：2xx 224/28.72%、仅 4xx 301、仅 5xx 13；仍未达 80%）。

执行对象：分支 `docs/b0-security-final-review-r3`，代码树等于 `F=e62079af`，最终交付 HEAD 为 `30378d7d`（docs-only），F6 修复提交为 `48579fea`；本分支只追加文档/B0 重签，不改代码。原始输出保留在执行终端，本报告只记录命令、退出码与摘要，不引用历史报告或混合工作树结果。

| 项目 | 实际记录 |
|---|---|
| 候选版本 / tag | 未创建 |
| 代码基线 / 修复 HEAD | `e62079af` / `48579fea`；F1 DB 复验 `bcceaaa7`（原外部 handoff/DB 复验工作区 SHA `8df1442` 在本仓 git 不可解析；映射与证据边界见本文 2026-12-24 版本行） |
| 测试环境 | 本机 Linux、Go 1.27.5、Python 3；无本地 DSN/前端依赖。E2E 独立环境：Debian 13、PG 18.7、MySQL 8.4.13、Redis 8.0.2、Go 1.27.4、Node 22.23.4、pnpm 12.29 |
| 测试数据与隔离库 | E2E 使用 `guliangiam_e2e`（PG 18.7，V1–V33 + 种子 + data-enrich V2，非超级用户 `guliangiam_app`）；本机静态/目标测试无数据库写入 |
| 执行人 / 复核人 | AI 执行并记录；测试负责人/安全/DBA 复核待签署 |

## 2. 执行记录

| 批次 | 命令 / 范围 | 退出码 | 通过/失败/跳过 | 备注 |
|---|---|---|---|---|
| Go 构建 | `go build ./...` | 0 | 通过 | 全包编译 |
| Go 目标测试 | `go test ./internal/platform/errors ./internal/transport/http/route ./internal/transport/http/presenter ./internal/domain/sessions ./internal/app/providers ./internal/transport/http/api/v1/auth ./internal/infra/postgres/querykit ./internal/infra/mysql/querykit ./internal/app/auth ./internal/app/users ./internal/app/applications -count=1` | 0 | 全部 `ok` | 安全/认证/querykit 目标包；非全量 |
| 错误契约 | `python3 scripts/check-errors.py` | 0 | 通过 | 统一 writer、错误类型状态 |
| 错误语义 | `python3 scripts/check-error-semantics.py` | 0 | 通过：11 处已改 422（`5146e76b`） | 门禁 0；集成复验待做 |
| 入参/权限/RLS/加密 | `check-api-params.py`、`check-permission-keys.py`、`check-rls.sh`、`check-encrypted-columns.py`、`check-lifecycle-coverage.py` | 0 | 通过 | 结构/注册表级 |
| 分层/模块/动态 SQL | `check-layers.sh`、`check-module-boundaries.sh --strict`、`check-dynamic-sql-allowlist.py`、`check-sql-location.py` | 0 | 通过 | 分层 0 违规；动态 SQL 2 条 allowlist |
| 迁移/契约 | `check-migrations.sh`、`check-api-contract.sh`、`check-openapi-contract.sh` | 0 | 通过 | 780 operations / 565 paths，0 dangling |
| 生成物零差异 | `check-generated-zero-diff.sh`（安装 `web` 依赖后） | 0 | 通过 | 初次 7 项因缺 `oxfmt` 假红；`pnpm --dir web install --frozen-lockfile` 后全部 PASS，真实漂移 0 |
| 文档门禁 | `check_sdlc_docs --root docs`、`check-doc-ids`、`check-doc-links`、`check-doc-anchors`、`check-doc-reciprocity`、`check-ac-traceability`、`gen_traceability --check`、`check-doc-redlines`、`check-doc-facts`、`check-gate-coverage` | 0 | 通过 | 69 份受控文档、114 条 doc-id、230 AC、465 链接 |
| 全量 Go 测试 | `go test ./... -count=1` | 未执行 | NOT_RUN | 时间与环境限制；仅目标包 |
| Go vet/race/覆盖率 | `go vet ./...`、`go test -race -cover ./internal/...` | 未执行 | NOT_RUN | 无结论 |
| 前端质量 | typecheck、lint、format:check、vitest、build | 未执行 | NOT_RUN | `web/node_modules` 缺失 |
| 数据库/迁移 | E2E：PG 18.7 `migrate up --seed`（V1–V33 + 种子 + data-enrich V2） | 0 | 通过（PG） | E2E 服务仅 PG；MySQL 8.4.13 用于 F1 加载复验；replay/rollback/RLS 矩阵 NOT_RUN |
| F1 DB 复验 | PG 18.7 + MySQL 8.4.13：4 类历史形状、`p` 4 元/`g` 2 元、`Enforce`；7 包 runner | 0 | PASS（`bcceaaa7`（原外部 handoff/DB 复验工作区 SHA `8df1442` 在本仓 git 不可解析；映射与证据边界见本文 2026-12-24 版本行）） | 修复前对照复现 `missing definition p2` / `invalid policy size 3`；providers 全 PASS；`shifted_ptype` 形状无指标 |
| F6 DB 双层复验 | PG + MySQL：旧版 API 写入 1 行 `p\|p\|f6probe\|users\|read`（`Enforce=false`）→ `pg_dump`+快照备份 → 重存 `p\|f6probe\|built-in\|users\|read`（`Enforce=true`）→ 删除 | 0 | **PASS（双层）** | 授权指纹不变、迁移账本未动；④ 未沉淀仓库脚本；备份恢复演练未做 |
| 数据库回滚/并发 | 隔离库 rollback、RLS 双租户、并发写 | 未执行 | NOT_RUN | 无回滚/双租户脚本执行记录 |
| HTTP E2E | 复跑 `node tests/e2e/http/api-e2e.mjs`（46 例） | **2** | **44/46 通过** | 失败为 F7（`privacy/consents` 500）与 F8（11×500 + 1×400）；修复后判据 46/46 |
| Playwright | 复跑 `auth.spec.ts` + `smoke.spec.ts` + `users.spec.ts` | 0 | **24/24 通过** | F5 关闭 |
| 指标正确性 | `e7333a0a`：metrics-01 对 `shifted_ptype` 单次 reload **+2**（DB C 为 +1）；`9a88fe18` 定位为冷缓存 `NewEnforcer` 加载 + 显式 `LoadPolicy` 双加载并修复，新增 `reload_single_load_test.go`；复跑 metrics-01 `before=0 → after=1` | — | **已关闭（+1 PASS）** | 保持 `reload_single_load_test.go` 回归 |
| `/metrics` 暴露面 | 抓取返回 `X-Warning: METRICS_SCRAPE_TOKEN not set` | 0 | 非生产 fail-open | `release-plan.md` 1.0.2：生产未设 `METRICS_SCRAPE_TOKEN` 拒绝启动 |
| OpenAPI operation 覆盖 | `openapi-coverage.py`：538/780 operations，111 次请求 | 0 | **68.97%** | 定向回归覆盖，不代表全量可用性；60% 档位下 2xx 224（28.72%）、仅 4xx 301、仅 5xx 13 |
| 安全扫描 | gosec、govulncheck、trivy、pnpm audit | 未执行 | NOT_RUN | 工具/网络缺失 |
| 备份恢复 | 隔离库恢复：166 张表行数、md5、迁移账本、授权指纹逐项比对 | 0 | **PASS** | 行数/md5/账本/授权指纹一致 |
| PG 包测试 | `go test ./internal/infra/postgres/...` | 0 | **23/23 包 ok** | 根包 `internal/infra/postgres` 存在测试变量口径缺口，未随包计入 |
| MySQL 包测试 | `go test ./internal/infra/mysql/...` | 0 | **74 包 ok** | mysql/outbox 同库串跑存在守卫风险，需串行执行 |
| Redis 探针 | 限流/健康探针压测 | — | **探针曾 429（P2）**：ADR-019 1.1.0 裁决探针不参与限流、不返回 429；`/metrics` 仍走 ops token（无 Token 401 属预期） | 待断连演练验证探针状态码不变 |
| Redis 语义 | 启动期与运行期配置解析对比 | — | **不一致（F2，已由 ADR-019 1.1.0 裁决）** | 同一配置在启动/运行期解释不同，详见 ADR-019 1.1.0 |
| 性能/外部互操作 | 压测、IdP/支付/AI 上游 | 未执行 | NOT_RUN | 无环境 |

## 3. 覆盖率与需求追溯

| 指标 | 统计范围 | 实际值 | 门槛 | 结论 |
|---|---|---|---|---|
| Python 变更行覆盖率 | 本轮未运行 coverage.py | 未测量 | 80% | 不引用历史值 |
| Go 总覆盖率 | 本轮未加 `-cover` | 未测量 | 38% | 不宣称通过 |
| 前端单元覆盖率 | 本轮未运行 vitest | 未测量 | 无统一门槛 | 不宣称通过 |
| REQ→AC 映射 | `gen_traceability.py` | 280/280 REQ 有 AC；230 AC 双向完备 | 规格映射 | 只证明映射，不证明执行 |
| HTTP E2E 用例通过率 | 复跑 46 例 | 44/46 = 95.7% | 2 例失败（F7/F8） | 用例级通过率；不等于 operation 覆盖；修复后判据 46/46 |
| OpenAPI operation 覆盖 | 538/780 operations | **68.97%** | 未达 80% | 明确未达成，不得宣称 80%；60% 档位下 2xx 224（28.72%）、仅 4xx 301、仅 5xx 13 |
| 实际 AC 执行率 | 需逐条关联命令与环境 | 未统计为通过 | 按候选范围 | 不能把矩阵行数当通过率 |

## 4. 缺陷、跳过与重测

`check-error-semantics.py` 的 11 处失败（均为语义校验返回 400，规范要求 422）：

```text
internal/app/users/update_profile.go:83/317/321/326
internal/app/verifications/mfa_code.go:28
internal/app/keys/validation.go:53
internal/app/invitations/create_invitation.go:109
internal/app/mfa/radius.go:90
internal/app/providers/validation.go:33
internal/app/ldaps/validation.go:23/40
```

| 编号 | 关联 | 严重度 | 状态 | 修复/批准 | 复验 |
|---|---|---|---|---|---|
| F-SEC-003-01 | AC-API-001/002；错误契约 | P1 | **已关闭**（门禁 0，E2E 44/46） | 11 处改 422 | 保持 0 |
| F-SEC-003-04（E2E F1） | 管理面权限 | P1 | **已关闭**（E2E 44/46；DB 复验 PASS，`bcceaaa7`（原外部 handoff/DB 复验工作区 SHA `8df1442` 在本仓 git 不可解析；映射与证据边界见本文 2026-12-24 版本行）） | PG/MySQL 适配器同修 + 加载测试 | 保留 DB 回归 |
| F-SEC-003-05（E2E F2） | 登录策略 | P1 | **已关闭**（E2E 44/46） | `DeriveSigninState` fail-close | 保持正负用例 |
| F-SEC-003-06（E2E F3） | 注册开关 | P2 | **已关闭**（E2E 44/46） | 应用级 `enableSignup` 强制 | 保持注册关闭用例 |
| F-SEC-003-07（E2E F4） | Provider 类型 | P2 | **已关闭**（E2E 44/46） | 闭集校验 | 保持未注册 kind 用例 |
| F-SEC-003-08（E2E F5） | 身份概览 UI | P2 | **已关闭**（Playwright 24/24） | 组件迁移 | 保持 users.spec |
| F-SEC-003-09（E2E F6） | Enforcer 策略写入 | P2 | **已关闭（E2E 44/46 + DB 双层）**：E2E 落库列位正确、同 kind 200/跨 kind 403；DB 旧版 `p\|p\|f6probe\|users\|read`→false，新版 `p\|f6probe\|built-in\|users\|read`→true | 修复提交 + 真实库复验 | 保持 F6 接口授权回归；`OPEN-API-126` 开放 |
| F7 | `GET /api/v1/privacy/consents` 返回 500（60% 档位扫描发现，P1） | P1 | **待修** | 待全栈修复 | 修复后重扫该 operation |
| F8 | 12 个不存在 UUID 的资源读取：11 个返回 500、1 个（`actions/{id}/versions`）返回 400，应统一 404（P2） | P2 | **待修** | 待全栈修复；属错误语义类，400/404 契约需统一 | 修复后重扫 12 个 operation 并加回归 |
| 观察项 OBS-METRICS-01 | 指标口径 | P3 | **已关闭**：`e7333a0a` 单次 reload `shifted_ptype` +2、DB C 为 +1；`9a88fe18` 修为单次加载并新增 `reload_single_load_test.go`；复跑 metrics-01 `before=0 → after=1`（+1 PASS） | 单次加载去重 | 保持 `reload_single_load_test.go` 回归 |
| OPEN-API-126 | Enforcer 策略数据 | P2 | **已关闭（`closed: true`）**：A+B+C+D 已在 `e7333a0a` 真实库闭环：A 干净库 `misaligned_rows=0`；B 注入 `v0='p'`/`v0='g'` 两条 → 核查 2 → 经 API 重存（p 用 `pType:"p"`、g 用 `pType:"g"`）→ `--repair` 删除 2、归零、非错位指纹不变、`Enforce` allow/deny → exit 0；C `shifted_ptype` 累加、删行停止；D 归档 `.trae/documents/openapi-126-audit-2026-12-20.{txt,json}` 与修复前备份 `.sql` | 运维例行只读核查 | DBA/全栈留证 |
| F1 残留 | 测试/可维护性/指标 | P2/P3 | **已关闭**：`48579fea` 补 MySQL `padPolicyRule` 单测、未知 ptype/尾列截断指标、`adapter.go:406` 注释 | 随 `48579fea` 关闭 | 保持回归 |
| F-SEC-003-02 | DBP-12；迁移回滚 | P1 | 未执行（F1 加载已 PASS，不等于回滚） | 隔离 PG replay/rollback | 附库名/退出码 |
| F-SEC-001-01 | 安全扫描 | P1 | 部分：gosec 无新增/pnpm audit 0；govulncheck/trivy/-race 未执行 | 兼容环境补跑 | 附报告 |

所有 SKIP、条件跳过、未运行和环境阻塞均在第 2 节标为 NOT_RUN；未计入通过。

## 5. 未验证边界

- PG/MySQL 包测试虽全绿（23/23、74 包），但根包 `internal/infra/postgres` 测试变量口径缺口未补，mysql/outbox 同库串跑需守卫；
- MySQL 全量方言/版本矩阵、国产数据库、PG 回滚/RLS 双租户/并发；F1 仅证明 PG/MySQL 历史形状加载与 Enforce，不等于迁移回滚。
- 60% 档位扫描为一次性夹具运行，首版夹具误删种子已重建（属夹具问题，非产品缺陷）；F7/F8 未修复前 13 个仅 5xx 不能计为通过。
- 前端 typecheck/lint/format/test/build 未执行；E2E 44/46 + Playwright 24/24，但 operation 覆盖仅 538/780 = 68.97%（2xx 224、仅 4xx 301、仅 5xx 13；仍未达 80%），视觉/无障碍/多视口未跑。
- DB 复验为 7 包 runner 的定向范围，不等于全量 Go 集成；`shifted_ptype` 形状无加载指标。
- 备份恢复已 PASS（166 表行数/md5/账本/授权指纹一致），但 PITR/异地恢复未演练；Redis 语义已由 ADR-019 1.1.0 裁决（探针 `/healthz`/`/livez`/`/readyz` 不返回 429、`/metrics` 仍走 ops token），断连演练与阈值校准仍未执行；GaussDB/openGauss、KingbaseES 未验证。
- `OPEN-API-126` 已按 A+B+C+D 在真实库闭环并归档；各部署环境仍应按脚本留存自身只读核查记录（属运维例行）。OBS-METRICS-01 已关闭（复跑 +1 PASS）；`METRICS_SCRAPE_TOKEN` 生产必配（未设拒绝启动），非生产 fail-open。
- 外部 IdP、SAML/CAS/SCIM/LDAP、WebAuthn、支付、短信、AI 上游、KMS/HSM。
- 性能/容量/SLO、多实例故障、滚动排空、PITR/异地恢复、生产冒烟。
- `govulncheck`/`trivy`/`-race` 未执行；`gosec` 无新增、`pnpm audit` 0；SBOM/镜像签名未生成。
- `OPEN-API-*` 中未满足 close condition 的项目保持开放，不因本报告关闭。

## 6. 测试结论

**不通过（F7/F8 修复复验、Redis 断连演练/阈值校准、多方言与覆盖决策前，保留 FAIL）。** E2E 44/46、Playwright 24/24，F1–F6 与 11 处错误语义已关闭，F1 的 PG/MySQL 真实库复验 PASS（7 包，`bcceaaa7`（原外部 handoff/DB 复验工作区 SHA `8df1442` 在本仓 git 不可解析；映射与证据边界见本文 2026-12-24 版本行）），F6 为 E2E + DB 双层 PASS；60% 档位触达 538/780 = 68.97%，新发现 F7（P1，`GET /api/v1/privacy/consents` 500）与 F8（P2，12 个不存在 UUID 返回 500 应 404），待全栈修复后复验； `OPEN-API-126` 已关闭（A+B+C+D 已在 `e7333a0a` 真实库闭环：A 干净库 `misaligned_rows=0`；B 注入 `v0='p'`/`v0='g'` 两条 → 核查 2 → 经 API 重存（p 用 `pType:"p"`、g 用 `pType:"g"`）→ `--repair` 删除 2、归零、非错位指纹不变、`Enforce` allow/deny → exit 0；C `shifted_ptype` 累加、删行停止；D 归档 `.trae/documents/openapi-126-audit-2026-12-20.{txt,json}` 与修复前备份 `.sql`）；`govulncheck`/`trivy`/`-race`、MySQL 全矩阵、回滚/RLS、备份恢复演练、全量 Go/前端仍未执行，Redis 未启动，GaussDB/KingbaseES 未验证，operation 覆盖 68.97%。不得把 44/46 写成全量通过，也不得宣称 80% 达成。
