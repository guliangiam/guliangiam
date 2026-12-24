---
doc_id: GL-IAM-REL-004
title: 交付物完整性与最终校验报告
version: 1.17.1
status: draft
owner: 发布负责人
approver: null
baseline: e62079af
upstream:
- GL-IAM-REL-003
downstream: []
related:
- AGENTS.md
- docs/engineering/ci-cd-and-quality-gates.md
- docs/testing/test-report.md
- docs/release/release-record.md
- docs/release/acceptance-report.md
- scripts/check_sdlc_docs.py
- scripts/check-generated-zero-diff.sh
- scripts/check-registry-sync.py
- scripts/check-openapi-contract.sh
- scripts/check-frontend-coverage.py
- contracts/registries/open-items.yaml
- CHANGELOG.md
classification: internal
---

# 交付物完整性与最终校验报告

| 版本 | 日期 | 编制/修改角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.17.1 | 2026-12-24 | 文档工程师 | 按 J-05 澄清外部证据 SHA `8df1442` 的可解析性边界，并补仓内映射提交；不新增交付验证或签署事实 | 待评审（07c 仅授权整改，非批准） |
| 1.0.0 | 2026-12-13 | 发布经理、研发负责人 | 建立代码、制品、契约、测试、文档和遗留风险的最终交付核对表 | 待评审 |
| 1.0.1 | 2026-12-19 | 架构负责人 | 移除未入库的过程证据引用 | 待评审 |
| 1.1.0 | 2026-12-20 | 发布经理（文档工程师代笔） | 按 `F=e62079af` 与最终 HEAD `30378d7d` 重做四维自检，纳入 B0、SEC-001–004、分级问题与分阶段建议 | 待评审 |
| 1.2.0 | 2026-12-20 | 发布经理（文档工程师代笔） | 补入 E2E 首轮 42 例 37 通过/5 失败、Playwright 23/24、F1–F5 与 operation 覆盖 3.97% | 待评审 |
| 1.3.0 | 2026-12-20 | 发布经理（文档工程师代笔） | 登记修复 HEAD `5146e76b`：F1–F5/11 处 422/生成物已修；DB/E2E 复验前结论维持 FAIL | 待评审 |
| 1.4.0 | 2026-12-20 | 发布经理（文档工程师代笔） | E2E 复跑 42/42、Playwright 24/24，F1–F5 关闭；新增 F6 P2；验收仍 FAIL，等 F6/DB/覆盖决策 | 待评审 |
| 1.5.0 | 2026-12-20 | 发布经理（文档工程师代笔） | F6 已在 `48579fea` 修复（ptype/rule 分离、F1 加载指标与 MySQL 单测），状态改为已修复待 E2E/DB 复验；新增 `OPEN-API-126` 数据清理；结论仍 FAIL | 待评审 |
| 1.6.0 | 2026-12-20 | 发布经理（文档工程师代笔） | `48579fea` E2E 复跑 43/43、Playwright 24/24：F6 通过并关闭；`OPEN-API-126` 仍待 DB 数据清理；覆盖 4.23%（33/780）；结论仍 FAIL | 待评审 |
| 1.7.0 | 2026-12-20 | 发布经理（文档工程师代笔） | F6 DB 双层复验 PASS（旧版 `p\|p\|f6probe\|users\|read`→false，新版 `p\|f6probe\|built-in\|users\|read`→true）；`OPEN-API-126` ①–④ 已执行但 ④ 缺脚本、`shifted_ptype` 无指标，保持 open；结论仍 FAIL | 待评审 |
| 1.8.0 | 2026-12-20 | 发布经理（文档工程师代笔） | `OPEN-API-126` ④ 脚本已交付（只读默认 / `--repair` 三重约束 / `--restore-from` / 库名守卫；15 单测 + 真实 PG），待合并；④ 证据按 A+B 归档，g 行用 `pType:"g"`（无需 `--include-grouping`）；结论仍 FAIL | 待评审 |
| 1.9.0 | 2026-12-20 | 发布经理（文档工程师代笔） | `e7333a0a` 合入 ④ 脚本（17 单测、CI/`verify-docs`/Makefile 接线）、`shifted_ptype` 指标 PG/MySQL、g 行 `pType:"g"`；缺口收窄为各部署环境只读核查归档，DB A+B 与 43 例复跑中；结论仍 FAIL | 待评审 |
| 1.10.0 | 2026-12-20 | 发布经理（文档工程师代笔） | `OPEN-API-126` A+B+C+D 闭环并置 `closed: true`，DBD-006 新增 DBP-17；结论仍 FAIL（备份恢复/Redis/多方言/扫描/覆盖） | 待评审 |
| 1.11.0 | 2026-12-20 | 发布经理（文档工程师代笔） | `e7333a0a` 复跑 HTTP E2E 44/44、Playwright 24/24，F6 PASS；新增 OBS-METRICS-01（`shifted_ptype` +2 疑似双计）与 `METRICS_SCRAPE_TOKEN` 开发 fail-open；结论仍 FAIL | 待评审 |
| 1.12.0 | 2026-12-20 | 发布经理（文档工程师代笔） | `9a88fe18` 修复 OBS-METRICS-01 根因（冷缓存 `NewEnforcer` 加载 + 显式 `LoadPolicy` 双加载，新增 `reload_single_load_test.go`），状态改已修复待 metrics-01 复验；`release-plan.md` 1.0.2 明确生产必设 `METRICS_SCRAPE_TOKEN`（未设拒绝启动），非生产仅 `X-Warning` fail-open。 结论仍 FAIL（待复验/覆盖/备份恢复） | 待评审 |
| 1.13.0 | 2026-12-20 | 发布经理（文档工程师代笔） | `9a88fe18` 复跑 metrics-01 `before=0 → after=1`（+1 PASS），OBS-METRICS-01 关闭；E2E 44/44、Playwright 24/24；覆盖 32/780 = 4.10%（旧库缺 `POST /auth/password/change`，全新库预期 33/780 = 4.23%）；结论仍 FAIL | 待评审 |
| 1.14.0 | 2026-12-20 | 发布经理（文档工程师代笔） | 60% 档位扫描触达 539/780 = 69.1%（2xx 225/28.8%、仅 4xx 301、仅 5xx 13）；新增 F7 P1（`GET /api/v1/privacy/consents` 500）与 F8 P2（12 个不存在 UUID 返回 500 应 404）；首版夹具误删种子已重建（非产品缺陷）；结论仍 FAIL | 待评审 |
| 1.15.0 | 2026-12-20 | 发布经理（文档工程师代笔） | 按测试工程师最新基线：HTTP E2E 46 例（44 通过 / 2 失败）；覆盖 538/780 = 68.97%（2xx 224、仅 4xx 301、仅 5xx 13）；F7 `privacy/consents` 500；F8 为 11×500 + 1×400（`actions/{id}/versions` 400/404 契约待统一）；修复后判据 46/46；结论仍 FAIL | 待评审 |
| 1.16.0 | 2026-12-20 | 发布经理（文档工程师代笔） | 数据库收尾：备份恢复 PASS（166 表行数/md5/账本/授权指纹一致）；PG 23/23 包、MySQL 74 包 ok（mysql/outbox 同库串跑守卫风险）；Redis 探针 429（P2）与启动/运行期语义不一致（F2，待架构裁决）；根包 `internal/infra/postgres` 测试变量口径缺口；GaussDB/openGauss/KingbaseES 无实例未验证；结论仍 FAIL | 待评审 |
| 1.17.0 | 2026-12-20 | 发布经理（文档工程师代笔） | 对齐 ADR-019 1.1.0 与新增 `RATE_LIMIT_REDIS_FAILURE_MODE`；Redis 故障时 `/healthz`/`/livez`/`/readyz` 状态码不变（`/metrics` 走 ops token，可能 401，不在恒 200 集合）、业务 429、`/readyz` degraded、启动不 fail-fast；断连演练/阈值校准 open；结论仍 FAIL | 待评审 |

## 1. 报告状态

**最终结论：FAIL + NOT_VALIDATED（待 F7/F8 复验、覆盖决策、备份恢复、多方言/Redis 与扫描，保留 FAIL）。** `e7333a0a` 复跑 HTTP E2E 44/46、Playwright 24/24；metrics-01 的 `shifted_ptype` 单次 reload 为 +2（DB C 为 +1），根因已由 `9a88fe18` 修复（冷缓存 `NewEnforcer` + 显式 `LoadPolicy` 双加载，新增 `reload_single_load_test.go`），复跑 `before=0 → after=1`（+1 PASS）已关闭；`/metrics` 的 `X-Warning` 属非生产 fail-open，生产按 `release-plan.md` 1.0.2 未设 token 拒绝启动。 E2E 复跑 44/46、Playwright 24/24，F1–F6 与 11 处 400/422 已关闭，`check-error-semantics`、`check-generated-zero-diff`、`check-layers` 与前端/文档门禁通过，`gosec` 无新增；F6 为 E2E + DB 双层 PASS（旧版写 `p|p|f6probe|users|read` 时 `Enforce=false`，新版写 `p|f6probe|built-in|users|read` 时 `Enforce=true`；错位行 `pg_dump`+快照备份后重存、删除后授权指纹不变、迁移账本未动）。`OPEN-API-126` ④ 的核查/修复脚本 `check-casbin-misaligned-policies.py` 已随 `e7333a0a` 合入（默认只读、`--repair` 三重约束、`--restore-from`、库名守卫；17 单测；CI/`verify-docs`/Makefile 接线），同批落地 `shifted_ptype` 指标 PG/MySQL 与 g 行 `pType:"g"`；`OPEN-API-126` 已按 A+B+C+D 闭环并置 `closed: true`，DBD-006 新增 DBP-17。备份恢复演练、Redis 故障注入、GaussDB/KingbaseES、迁移回滚、性能、外部互操作与签署未完成，`govulncheck`/`trivy`/`-race` 未执行。OpenAPI operation 覆盖为 538/780 = 68.97%，不宣称 80% 已达成。

本报告不把文档门禁通过写成产品验收通过，也不把静态检查写成运行期证据。代码树等于冻结提交 `F=e62079af`，最终 HEAD `30378d7d` 为 docs-only，F6 修复提交为 `48579fea`；本分支只追加 B0 重签、安全审计与最终报告，不改代码、Schema、迁移。

## 2. 四维自检

### 2.1 文档完整性

| 检查项 | 实际结果 | 证据 |
|---|---|---|
| 受控文档 | 69 份通过元数据、版本、章节、上下游校验 | `check_sdlc_docs --root docs` = 0 |
| 文档身份 | 114 条 active doc-id，文档 114 份，七条断言通过 | `check-doc-ids.py` = 0 |
| 链接/锚点 | 465 个相对链接 0 断链；260 处章节引用可解析 | `check-doc-links.py`、`check-doc-anchors.py` = 0 |
| 上下游闭包 | 114 份文档 0 对豁免 | `check-doc-reciprocity.py --check-stale` = 0 |
| 追溯 | 280/280 REQ 有 AC；230 AC 双向完备 | `check-ac-traceability.py`、`gen_traceability.py` = 0 |
| 红线/事实/版本 | 0 命中；文档版本 V5.1 与 CHANGELOG 一致 | `check-doc-redlines.py`、`check-doc-facts.sh` = 0 |
| 门禁接线 | 82 个门禁脚本全部接线，0 未接线 | `check-gate-coverage.py` = 0 |
| B0 基线重签 | 7 批覆盖 GOV/BIZ/REQ、ARC、ADR-001–022、ADR-023–044+索引、DBD/DES、ENG/SEC、TST/OPS/REL，共 114 份重签至 `F` | CHANGELOG 的 B0-1–B0-7 条目 |
| 未随 F 重签 | 0 份；114 份 front matter `baseline` 均为 `e62079af` | 文档扫描计数 |
| 安全审计 | SEC-000 汇总 + SEC-001–004 四份正文已写，基线 `F`，发现回填 ARC-006 1.7.0 | `docs/security/`、`docs/architecture/threat-model.md` |
| 最终报告 | 本报告与 REL-003 验收报告已按同一基线更新 | 本文件、`docs/release/acceptance-report.md` |

结论：文档完整性 **PASS**。B0 为元数据基线重签，未改变正文语义；未做逐句事实重写的文档不以 B0 冒充内容复核。

### 2.2 代码规范

| 检查项 | 实际结果 | 证据 |
|---|---|---|
| Go 构建 | `go build ./...` 退出 0 | 本轮执行 |
| 分层 | 0 违规 | `check-layers.sh` = 0 |
| 模块边界 | 基线违规 0 | `check-module-boundaries.sh --strict` = 0 |
| SQL 位置/可移植 | 0 违规；SQL 仅在 infra/platform 豁免点 | `check-sql-location.py` = 0 |
| 动态 SQL | 2 条 dialect 残留均登记，未登记 0 | `check-dynamic-sql-allowlist.py` = 0 |
| 错误 writer | 无手写错误体、无缺状态错误类型 | `check-errors.py` = 0 |
| 错误语义 | **已修复**：11 处改 422，门禁 0 | `check-error-semantics.py` = 0（`5146e76b`） |
| API/OpenAPI | 780 operations、565 paths、0 dangling | `check-api-contract.sh`、`check-openapi-contract.sh` = 0 |
| 入参边界 | 30 个前端参数被 108 个 handler 参数接受 | `check-api-params.py` = 0 |
| 生成物零差异 | 安装 `web` 依赖后 **全部 PASS**；初次 7 项失败均为缺 `oxfmt` 假红，真实漂移 0 | `check-generated-zero-diff.sh` = 0 |

结论：代码规范 **PASS（已执行项）**。分层、模块、契约、错误语义与生成物零差异均通过；7 项生成物失败经 `pnpm --dir web install --frozen-lockfile` 后全部消失，确认是环境缺失而非真实漂移。仍未运行 `go vet`、全量测试、race 与覆盖率；`gosec` 265 条为既有基线、无新增，`govulncheck`/`trivy` 未执行。

### 2.3 测试通过率

| 范围 | 结果 | 可计算性 |
|---|---|---|
| 文档/门禁 | 文档 10 项、安全/结构/契约 12 项通过 | 可计为门禁通过项，不等同产品测试通过率 |
| Go 目标包 | `internal/platform/errors`、`route`、`presenter`、`sessions`、`providers`、`auth`、`querykit`、`users`、`applications` 全部 `ok` | 目标包通过；非全量 |
| HTTP E2E | 复跑 46 例，44 通过 / 2 失败（F7/F8） | 用例通过率 95.7%；F6 落库列位与同 kind 200/跨 kind 403 断言通过 |
| 指标口径 | `shifted_ptype` 单次 reload +2（DB C 为 +1）；`9a88fe18` 修冷缓存双加载 | **已关闭**：复跑 `before=0 → after=1`（+1 PASS） |
| 指标暴露 | `/metrics` 带 `X-Warning: METRICS_SCRAPE_TOKEN not set` | 非生产 fail-open；生产按 `release-plan.md` 1.0.2 未设 token 拒绝启动 |
| Playwright | 复跑 24/24 通过（F5 关闭） | 通过 |
| OpenAPI operation 覆盖 | 60% 档位 538/780 = 68.97%（2xx 224/28.72%、仅 4xx 301、仅 5xx 13） | 明确未达 80%，不得宣称达成 |
| 全量 Go / 前端 | 未执行 | 不可计算 |
| 备份恢复 | **PASS**（166 表行数/md5/账本/授权指纹一致） | 已执行，PITR/异地未演练 |
| MySQL/回滚/性能 | MySQL 74 包 ok（同库串跑需守卫）、PG 23/23 包 ok；回滚矩阵/性能未执行 | 部分可计算 |
| Redis 语义 | 探针 429（P2）与启动/运行期语义不一致（F2）已由 ADR-019 1.1.0 裁决（探针不返回 429，`/metrics` 仍走 ops token，401 属预期） | 断连演练/阈值校准未关闭 |

结论：**E2E 用例级 44/46 通过，但不能据此给出全量测试通过率或验收通过。** operation 覆盖仅 68.97%，未达 80%；用例通过率与接口覆盖是两个口径，不能把 44/46 写成“全量功能通过”或把 operation 覆盖写成 80%。

### 2.4 功能一致性

| 检查项 | 结果 | 说明 |
|---|---|---|
| REQ→AC | 280/280 规格映射；230 AC 双向完备 | 只证明映射，不证明执行 |
| OpenAPI/路由 | 780 operations / 565 paths，0 dangling | 契约一致 |
| 错误契约 | 11 处已改 422，门禁 0 | **已关闭** |
| 认证/登录 | **已关闭**：SSO-only 口令登录 403（F2），44/46 | `rerun-48579fea`；SEC-003 F-SEC-003-05 |
| 权限/管理面 | **已关闭**：Casbin p 行对齐，44/46；DB 复验 PASS（7 包、`bcceaaa7`（原外部 handoff/DB 复验工作区 SHA `8df1442` 在本仓 git 不可解析；映射与证据边界见本文 2026-12-24 版本行）） | `rerun-48579fea`；SEC-003 F1 |
| 注册开关 | **已关闭**：`enableSignup=false` 注册 403（F3），44/46 | `rerun-48579fea`；SEC-003/004 |
| Provider 类型 | **已关闭**：未注册 `providerType` 422（F4），44/46 | `rerun-48579fea`；SEC-003 F-SEC-003-07 |
| 身份概览 UI | **已关闭**：`Space orientation`（F5），Playwright 24/24 | `rerun-48579fea` |
| Enforcer 策略写入（F6） | **已关闭（E2E + DB 双层）**：旧版 `p\|p\|f6probe\|users\|read` → `Enforce=false`，新版 `p\|f6probe\|built-in\|users\|read` → `Enforce=true`；授权指纹不变、账本未动 | **`OPEN-API-126` 保持 open（④ 缺脚本、无 `shifted_ptype` 指标）** |
| 跨租户/会话/Provider 权限键 | F1 DB 复验 PASS；其余真实矩阵仍未完成 | 不能外推到所有租户/会话 |
| 品牌/CSP | 客户端净化与主题工具存在 | 服务端规范化、CSP 强制未完成 |
| 数据库方言 | PG 18.7 + MySQL 8.4.13 F1/F6 加载 PASS，PG 23/23、MySQL 74 包 ok；GaussDB/openGauss/KingbaseES 无实例未验证；回滚矩阵未执行 | DBP-12/15/16 仍开放 |

结论：功能一致性 **FAIL（F7/F8 修复复验、覆盖决策/备份恢复/扫描前）**。F1–F6 已经 E2E 44/46、Playwright 24/24 与 DB 复验关闭（F6 为 E2E + DB 双层 PASS）；`OPEN-API-126` ①–④ 已在真实库执行但 ④ 缺仓库脚本、F1 `shifted_ptype` 指标不覆盖错位形状，故保持 open；operation 覆盖 68.97% 不能支持全量一致性结论。

## 3. 交付清单

| 类别 | 交付物 | 状态 | 证据/缺口 |
|---|---|---|---|
| 源码 | 冻结提交 `F=e62079af`；最终 HEAD `30378d7d`（docs-only）；F6 修复 `48579fea` | 已固定 | bundle `guliangiam-final.bundle`（HEAD `48579fea`） |
| 后端制品 | 服务二进制、`cmd/migrate` | 未构建发布制品 | 本轮仅 `go build ./...` |
| 前端制品 | `web/dist` | 未构建 | 依赖缺失 |
| 容器/镜像 | 镜像、digest、SBOM/provenance | 未生成 | 无 Docker |
| 数据库 | Schema、V* 迁移、回滚、种子 | 静态通过 | 真实 replay/rollback NOT_RUN |
| API/权限/错误 | OpenAPI、路由、权限点、errors、env | 通过（11 处已改 422） | 780 ops / 565 paths |
| 测试 | 目标测试、门禁台账、E2E + DB 复验 | 部分 | F1–F6 已关闭；`OPEN-API-126` 开放；全量 Go/备份恢复未执行 |
| E2E 证据 | HTTP 44/46、Playwright 24/24、OpenAPI 覆盖 68.97% | 复跑通过（含 F6） | `/trae/shared/agv2_ea3d1b30adb87595f27d109131f747e299ad025a/e2e-handoff/rerun-48579fea/` |
| 文档 | 69 份受控文档 + 44 篇 ADR + 索引；114 doc-id | 通过 | B0-1–B0-7；链接/锚点/RTM/红线 |
| 安全 | SEC-000–004、ARC-006 1.11.0 | 已写，结论不通过（备份恢复/Redis/多方言/扫描/覆盖） | 21 个 `F-SEC-*`（F1–F6 与 `OPEN-API-126` 均已关闭） |
| 运维/发布 | 部署、回滚、备份、应急预案、发布记录 | 文档已交付 | 演练/签署未执行 |
| 验收 | REL-003 验收报告 | 不通过/不予验收（复验前） | 见第 5 节 |

## 4. 校验结果与分级问题清单

| 级别 | 编号 | 问题 | 影响 | 建议动作 |
|---|---|---|---|---|
| P0 | 无 | 未发现已确认的入侵、数据泄露或可直接利用高危 | — | 保持现行禁用/脱敏控制，不以“无 P0”替代证据补齐 |
| P1 | F-SEC-003-01 | 11 处错误语义已改 422，门禁 0 | **已关闭** | 保持门禁 0 |
| P1 | F-SEC-003-04（E2E F1） | Casbin p 行已对齐；E2E 44/46；DB 复验 PASS（PG/MySQL，7 包，`bcceaaa7`（原外部 handoff/DB 复验工作区 SHA `8df1442` 在本仓 git 不可解析；映射与证据边界见本文 2026-12-24 版本行）） | **已关闭** | 保留 DB 回归 |
| P1 | F-SEC-003-05（E2E F2） | SSO-only 口令登录 403；E2E 44/46 | **已关闭** | 保持正负用例 |
| P1 | F7 | `GET /api/v1/privacy/consents` 返回 500（60% 档位扫描） | 待修，未验证根因 | 后端修复后复验该 operation |
| P2 | F8 | 12 个不存在 UUID：11 个 500、1 个（`actions/{id}/versions`）400，应统一 404 | 待修；400/404 契约需统一 | 修复后复跑 12 个 operation 并加回归 |
| P1 | E2E 覆盖缺口 | E2E 44/46，但 60% 档位 operation 覆盖仅 538/780 = 68.97%（仅 5xx 13） | 不能支持全量一致性/可用性结论 | 扩到 AI/Commerce/SCIM/SAML；不得宣称 80% |
| P3 | OBS-METRICS-01 | `shifted_ptype` 单次 reload +2（DB C 为 +1）；根因冷缓存 `NewEnforcer` + 显式 `LoadPolicy` 双加载 | **已关闭**：复跑 `before=0 → after=1`（+1 PASS） | `9a88fe18` + `reload_single_load_test.go` |
| P3 | METRICS_SCRAPE_TOKEN | 非生产 fail-open（带 `X-Warning`） | 生产未设拒绝启动 | `release-plan.md` 1.0.2；部署清单核对 |
| P2 | F-SEC-003-09（E2E F6） | `POST /enforcers/{id}/policies` 写入 `p` 行错位（`v0='p'`、动作丢失） | E2E 44/46 + DB 双层 PASS（旧版 `p\|p\|f6probe\|users\|read`→false，新版 `p\|f6probe\|built-in\|users\|read`→true） | **已关闭（E2E + DB）**；历史脏行转 `OPEN-API-126` |
| P2 | OPEN-API-126 | A+B+C+D 已在 `e7333a0a` 真实库闭环：A 干净库 `misaligned_rows=0`；B 注入 `v0='p'`/`v0='g'` 两条 → 核查 2 → 经 API 重存（p 用 `pType:"p"`、g 用 `pType:"g"`）→ `--repair` 删除 2、归零、非错位指纹不变、`Enforce` allow/deny → exit 0；C `shifted_ptype` 累加、删行停止；D 归档 `.trae/documents/openapi-126-audit-2026-12-20.{txt,json}` 与修复前备份 `.sql`；脚本已合入（默认只读、`--repair` 三重约束、`--restore-from`、库名守卫；17 单测；CI/`verify-docs`/Makefile 接线） | **已关闭（`closed: true`）**；DBD-006 DBP-17 双向回指 | 各环境按脚本例行只读核查 |
| P3 | F1 残留 | MySQL `padPolicyRule` 单测、`adapter.go:406` 注释、未知 ptype 指标 | **已随 `48579fea` 关闭** | 保持回归 |
| P2 | G-01 生成物门禁环境 | 缺 `web/node_modules` 时 7 项生成物检查因 `oxfmt` 缺失假红；安装依赖后全部 PASS，真实漂移 0 | 无真实漂移；CI 若未装前端依赖会误判 | 生成物门禁前执行 `pnpm --dir web install --frozen-lockfile`；不得用跳过门禁代替 |
| P1 | F-SEC-001-01 | `gosec` 无新增、`pnpm audit` 0；`govulncheck`/`trivy`/`-race` 未执行 | 仍无法完整证明依赖/镜像高危为 0 | 在兼容环境补跑并附报告 |
| P1 | F-SEC-002-01 | 真实双租户、双实例会话撤销、IdP 未执行 | 越权/撤销无法验收 | 隔离环境执行矩阵 |
| P1 | F-SEC-003-02 | 真实迁移 replay/rollback 未执行（DBP-12） | 回滚可用性未证明 | 隔离 PG 全链重放/回滚 |
| P1 | F-SEC-004-01/02 | DSAR、备份加密/PITR/跨区域未执行 | 数据权利与灾备未验收 | 按 DATA/DR 文档执行并留证 |
| P2 | F-SEC-003-06/07/08（E2E F3/F4/F5） | F3 403、F4 422、F5 orientation 已修 | 已修复；待 E2E/Playwright 复验 | 重跑注册/Provider/用户页用例 |
| P2 | F-SEC-003-08（E2E F5） | 身份概览 antd `Space direction` 弃用 | 后续升级风险；E2E 控制台零错误失败 | 迁 `orientation` 并复验 |
| P2 | F-SEC-001-02/03 | dialect upsert 无运行时标识符守卫；MySQL 镜像未全覆盖（DBP-15/16） | SQL 漂移/注入面 | 类型化标识符；逐包迁移 |
| P2 | F-SEC-002-02/03 | 26 个权限 mirror 前缀基线覆盖；19 处权限键不可判定 | 新增路由可能绕过词表 | 登记/类型化并复验 |
| P2 | F-SEC-002-04 | 多实例会话/权限缓存撤销时序未验证 | 旧会话可能存活 | 双实例撤销矩阵 |
| P2 | F-SEC-003-03 | Redis/DB/Outbox 故障注入未执行 | 降级/恢复未证明 | 故障注入与告警核对 |
| P2 | F-SEC-004-03/04 | 103 表默认生命周期策略；19 条脱敏例外未逐条复核 | PII 覆盖/泄露风险 | 字段级抽查与例外复核 |
| P2 | 前端未验证 | typecheck/lint/test/build/E2E 未执行 | 前端功能一致性未知 | 安装依赖后全量执行 |

## 5. 遗留风险与分阶段建议

1. **阶段 1（F7/F8 修复与 `OPEN-API-126` 收口）**：F7（privacy/consents 500）与 F8（不存在 UUID 应 404）待后端修复后复验；F6 已由 E2E 44/46 + DB 双层复验关闭；OBS-METRICS-01 已关闭（复跑 +1 PASS）；`e7333a0a` 已合入脚本（17 单测、CI/`verify-docs`/Makefile 接线）、`shifted_ptype` 指标与 g 行 `pType:"g"`；`OPEN-API-126` 已按 A+B+C+D 闭环并置 `closed: true`；各部署环境按脚本例行只读核查并留档即可。
2. **阶段 2（数据面复验）**：备份恢复 PASS（166 表一致），F1 DB 复验 PASS（7 包，`bcceaaa7`（原外部 handoff/DB 复验工作区 SHA `8df1442` 在本仓 git 不可解析；映射与证据边界见本文 2026-12-24 版本行）），PG 23/23、MySQL 74 包 ok；待补根包变量口径、Redis 语义裁决与国产库验证；继续执行 V1→V33 replay、rollback、startup 四场景、RLS 双租户；MySQL 全矩阵并记录 DBP-15/16。
3. **阶段 3（前端与覆盖）**：前端 typecheck/lint/test/build 全量；Playwright route-sweep/page-audit；扩 E2E 到 AI/Commerce/SCIM/SAML，提升 operation 覆盖并明确仍不达 80% 的缺口。
4. **阶段 4（数据灾备）**：DSAR、备份加密/PITR、跨区域恢复、19 条脱敏例外与 103 表默认策略复核。
5. **阶段 5（验收与签署）**：在同一候选 commit/digest 上由测试、安全、DBA/SRE、产品签署；未满足项不得以“文档已交付”“44/46 用例通过”或“代码已修复”替代 DB/灾备复验。operation 覆盖 68.97% 未达 80%，不得宣称 80% 已达成。

## 6. 最终交付结论

**FAIL + NOT_VALIDATED（待 F7/F8 复验、覆盖决策、Redis 断连演练/阈值校准、多方言与扫描）。** 文档完整性与 B0 重签通过；代码结构/契约/错误语义/生成物零差异通过，`gosec` 无新增、`pnpm audit` 0；E2E 44/46、Playwright 24/24，F1–F6 已关闭，F1 的 PG/MySQL 真实库复验 PASS（7 包，`bcceaaa7`（原外部 handoff/DB 复验工作区 SHA `8df1442` 在本仓 git 不可解析；映射与证据边界见本文 2026-12-24 版本行）），F6 为 E2E + DB 双层 PASS（旧版 `p|p|f6probe|users|read`→`Enforce=false`，新版 `p|f6probe|built-in|users|read`→`Enforce=true`；备份后重存、删除后授权指纹不变、账本未动）。`OPEN-API-126` 已关闭（A+B+C+D 归档、脚本与指标合入并接 CI）；备份恢复演练、Redis（未启动）、GaussDB/KingbaseES、迁移回滚、性能、外部互操作、`govulncheck`/`trivy`/`-race` 与签署未完成，operation 覆盖 538/780 = 68.97%。上述复验与覆盖决策前不得改为 PASS 或“有条件通过”。

| 角色 | 结论/签署 | 日期 | 证据 |
|---|---|---|---|
| 研发负责人 | F1–F6 与 `OPEN-API-126` 均已关闭 | 待签署 | `e7333a0a`、`bcceaaa7`（原外部 handoff/DB 复验工作区 SHA `8df1442` 在本仓 git 不可解析；映射与证据边界见本文 2026-12-24 版本行）；构建、契约、44/46 |
| 测试负责人 | E2E 44/46；F7/F8 待修（判据 46/46）；覆盖待决策 | 待签署 | TST-004 1.17.0 |
| 发布经理 | 待签署 | 待填写 | 制品/发布记录 |
| 安全负责人 | 待 SEC-001–004 复验 | 待签署 | 四份审计 |
| 产品/验收负责人 | 不予验收（F7/F8、覆盖决策前） | 2026-12-20 | REL-003 |
