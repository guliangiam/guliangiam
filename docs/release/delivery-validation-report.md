---
doc_id: GL-IAM-REL-004
title: 交付物完整性与最终校验报告
version: 1.2.0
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
| 1.0.0 | 2026-12-13 | 发布经理、研发负责人 | 建立代码、制品、契约、测试、文档和遗留风险的最终交付核对表 | 待评审 |
| 1.0.1 | 2026-12-19 | 架构负责人 | 移除未入库的过程证据引用 | 待评审 |
| 1.1.0 | 2026-12-20 | 发布经理（文档工程师代笔） | 按 `F=e62079af` 与最终 HEAD `30378d7d` 重做四维自检，纳入 B0、SEC-001–004、分级问题与分阶段建议 | 待评审 |
| 1.2.0 | 2026-12-20 | 发布经理（文档工程师代笔） | 补入 E2E 首轮 42 例 37 通过/5 失败、Playwright 23/24、F1–F5 与 operation 覆盖 3.97% | 待评审 |

## 1. 报告状态

**最终结论：FAIL + NOT_VALIDATED。** FAIL 来自 `check-error-semantics.py` 在 `F=e62079af` 的 11 处 400/422 语义不一致、E2E 首轮 42 例 37 通过/5 失败（F1/F2 P1、F3/F4/F5 P2）以及四份安全审计均为“不通过（当前证据范围）”；NOT_VALIDATED 来自 MySQL 方言、迁移回滚、备份恢复、性能、外部互操作与责任人签署未执行。OpenAPI operation 覆盖仅 31/780 = 3.97%，不宣称 80% 已达成。

本报告不把文档门禁通过写成产品验收通过，也不把静态检查写成运行期证据。代码树等于冻结提交 `F=e62079af`，最终 HEAD `30378d7d` 为 docs-only；本分支只追加 B0 重签、安全审计与最终报告，不改代码、Schema、迁移。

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
| 安全审计 | SEC-000 汇总 + SEC-001–004 四份正文已写，基线 `F`，发现回填 ARC-006 1.2.0 | `docs/security/`、`docs/architecture/threat-model.md` |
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
| 错误语义 | **11 处 400/422 不一致** | `check-error-semantics.py` = 1 |
| API/OpenAPI | 780 operations、565 paths、0 dangling | `check-api-contract.sh`、`check-openapi-contract.sh` = 0 |
| 入参边界 | 30 个前端参数被 108 个 handler 参数接受 | `check-api-params.py` = 0 |
| 生成物零差异 | 安装 `web` 依赖后 **全部 PASS**；初次 7 项失败均为缺 `oxfmt` 假红（4 dialect schema、error-codes TS、api-contracts TS、brand palette），真实漂移 0 | `check-generated-zero-diff.sh` = 0 |

结论：代码规范 **FAIL（仅错误语义）**。分层/模块/契约/生成物零差异均通过；7 项生成物失败经 `pnpm --dir web install --frozen-lockfile` 后全部消失，确认是环境缺失而非真实漂移；未运行 `go vet`、全量测试、race 与覆盖率。

### 2.3 测试通过率

| 范围 | 结果 | 可计算性 |
|---|---|---|
| 文档/门禁 | 文档 10 项、安全/结构/契约 12 项通过 | 可计为门禁通过项，不等同产品测试通过率 |
| Go 目标包 | `internal/platform/errors`、`route`、`presenter`、`sessions`、`providers`、`auth`、`querykit`、`users`、`applications` 全部 `ok` | 目标包通过；非全量 |
| HTTP E2E | 42 例：37 通过 / 5 失败 | 用例通过率 88.1%；F1/F2 P1、F3/F4/F5 P2 |
| Playwright | 24 例：23 通过 / 1 失败 | 失败为 F5 |
| OpenAPI operation 覆盖 | 31/780 = 3.97% | 明确未达 80%，不得宣称达成 |
| 全量 Go / 前端 | 未执行 | 不可计算 |
| MySQL/回滚/备份/性能 | 未执行 | 不可计算 |

结论：**不能给出全量测试通过率**。E2E 用例级 37/42（88.1%）与 operation 覆盖 3.97% 是定向回归的两个不同口径，均不能替代全量测试或验收；不得把 37/42 写成“功能通过”或把 operation 覆盖写成 80%。

### 2.4 功能一致性

| 检查项 | 结果 | 说明 |
|---|---|---|
| REQ→AC | 280/280 规格映射；230 AC 双向完备 | 只证明映射，不证明执行 |
| OpenAPI/路由 | 780 operations / 565 paths，0 dangling | 契约一致 |
| 错误契约 | 11 处语义不一致 | 客户端可能把可修正输入当成畸形请求 |
| 认证/登录 | **不通过**：SSO-only 应用口令登录仍 200（F2） | E2E auth-04；SEC-003 F-SEC-003-05 |
| 权限/管理面 | **不通过**：非管理员管理面 503 `authorization engine unavailable`（F1） | E2E provider-04/05/06；SEC-003 F-SEC-003-04 |
| 注册开关 | **不通过**：`enableSignup=false` 仍 201（F3） | E2E auth-08；SEC-003/004 |
| Provider 类型 | **不通过**：未注册 `providerType` 静默 `custom`（F4） | E2E provider-07；SEC-003 F-SEC-003-07 |
| 身份概览 UI | **不通过**：antd `Space direction` 弃用（F5） | Playwright users.spec；SEC-003 F-SEC-003-08 |
| 跨租户/会话/Provider 权限键 | 仅 L3/L4 静态与目标测试；F1 阻断权限键端到端 | 真实矩阵未完成 |
| 品牌/CSP | 客户端净化与主题工具存在 | 服务端规范化、CSP 强制未完成 |
| 数据库方言 | PG 18.7 E2E 迁移+种子可启动；MySQL 未用于服务 | DBP-12/15/16 仍开放 |

结论：功能一致性 **FAIL**。E2E 五处失败直接对应登录、权限、注册、Provider 与 UI 一致性；契约结构一致不等于功能通过，operation 覆盖 3.97% 不能支持全量一致性结论。

## 3. 交付清单

| 类别 | 交付物 | 状态 | 证据/缺口 |
|---|---|---|---|
| 源码 | 冻结提交 `F=e62079af`；最终 HEAD `30378d7d`（docs-only） | 已固定 | bundle `guliangiam-final.bundle` |
| 后端制品 | 服务二进制、`cmd/migrate` | 未构建发布制品 | 本轮仅 `go build ./...` |
| 前端制品 | `web/dist` | 未构建 | 依赖缺失 |
| 容器/镜像 | 镜像、digest、SBOM/provenance | 未生成 | 无 Docker |
| 数据库 | Schema、V* 迁移、回滚、种子 | 静态通过 | 真实 replay/rollback NOT_RUN |
| API/权限/错误 | OpenAPI、路由、权限点、errors、env | 通过（错误语义除外） | 780 ops / 565 paths |
| 测试 | 目标测试、门禁台账、E2E 首轮 | 部分 | 11 处错误语义 + E2E 5 失败；全量/前端/MySQL/备份未执行 |
| E2E 证据 | HTTP 42 例、Playwright 24 例、OpenAPI operation 覆盖 | 首轮已取得，失败未修复 | `/trae/shared/agv2_ea3d1b30adb87595f27d109131f747e299ad025a/e2e-handoff/report.md`、`http-e2e-results.json`、`openapi-coverage.json` |
| 文档 | 69 份受控文档 + 44 篇 ADR + 索引；114 doc-id | 通过 | B0-1–B0-7；链接/锚点/RTM/红线 |
| 安全 | SEC-000–004、ARC-006 1.3.0 | 已写，结论不通过 | 20 个 `F-SEC-*` 发现（含 E2E F1–F5） |
| 运维/发布 | 部署、回滚、备份、应急预案、发布记录 | 文档已交付 | 演练/签署未执行 |
| 验收 | REL-003 验收报告 | 不通过/不予验收 | 见第 5 节 |

## 4. 校验结果与分级问题清单

| 级别 | 编号 | 问题 | 影响 | 建议动作 |
|---|---|---|---|---|
| P0 | 无 | 未发现已确认的入侵、数据泄露或可直接利用高危 | — | 保持现行禁用/脱敏控制，不以“无 P0”替代证据补齐 |
| P1 | F-SEC-003-01 | 11 处错误语义返回 400，规范要求 422 | 错误契约不一致；总门禁失败 | 逐条改 422/枚举闭集并补回归 |
| P1 | F-SEC-003-04（E2E F1） | 非管理员管理面 503 `authorization engine unavailable` | 权限体系端到端不可用；Provider 权限键无法验证 | 定位 auth middleware，补 403/降级与真实角色矩阵 |
| P1 | F-SEC-003-05（E2E F2） | SSO-only 应用口令登录仍 200 | 应用级登录策略未强制执行 | 后端按应用登录态 fail-close |
| P1 | E2E 覆盖缺口 | OpenAPI operation 覆盖 31/780 = 3.97% | 定向回归不能支持全量一致性/可用性结论 | 扩到 AI/Commerce/SCIM/SAML 等模块；不得宣称 80% |
| P2 | G-01 生成物门禁环境 | 缺 `web/node_modules` 时 7 项生成物检查因 `oxfmt` 缺失假红；安装依赖后全部 PASS，真实漂移 0 | 无真实漂移；CI 若未装前端依赖会误判 | 生成物门禁前执行 `pnpm --dir web install --frozen-lockfile`；不得用跳过门禁代替 |
| P1 | F-SEC-001-01 | gosec/govulncheck/trivy/pnpm audit 未执行 | 无法证明依赖与代码高危为 0 | CI 联网补跑并附报告 |
| P1 | F-SEC-002-01 | 真实双租户、双实例会话撤销、IdP 未执行 | 越权/撤销无法验收 | 隔离环境执行矩阵 |
| P1 | F-SEC-003-02 | 真实迁移 replay/rollback 未执行（DBP-12） | 回滚可用性未证明 | 隔离 PG 全链重放/回滚 |
| P1 | F-SEC-004-01/02 | DSAR、备份加密/PITR/跨区域未执行 | 数据权利与灾备未验收 | 按 DATA/DR 文档执行并留证 |
| P2 | F-SEC-003-06（E2E F3） | 应用 `enableSignup=false` 仍 201 | 非预期账号/PII 写入 | 服务端强制应用级开关 |
| P2 | F-SEC-003-07（E2E F4） | 未注册 `providerType` 静默 `custom` | 脏 kind 入库，权限/字段分支错配 | 未注册类型返回 422 |
| P2 | F-SEC-003-08（E2E F5） | 身份概览 antd `Space direction` 弃用 | 后续升级风险；E2E 控制台零错误失败 | 迁 `orientation` 并复验 |
| P2 | F-SEC-001-02/03 | dialect upsert 无运行时标识符守卫；MySQL 镜像未全覆盖（DBP-15/16） | SQL 漂移/注入面 | 类型化标识符；逐包迁移 |
| P2 | F-SEC-002-02/03 | 26 个权限 mirror 前缀基线覆盖；19 处权限键不可判定 | 新增路由可能绕过词表 | 登记/类型化并复验 |
| P2 | F-SEC-002-04 | 多实例会话/权限缓存撤销时序未验证 | 旧会话可能存活 | 双实例撤销矩阵 |
| P2 | F-SEC-003-03 | Redis/DB/Outbox 故障注入未执行 | 降级/恢复未证明 | 故障注入与告警核对 |
| P2 | F-SEC-004-03/04 | 103 表默认生命周期策略；19 条脱敏例外未逐条复核 | PII 覆盖/泄露风险 | 字段级抽查与例外复核 |
| P2 | 前端未验证 | typecheck/lint/test/build/E2E 未执行 | 前端功能一致性未知 | 安装依赖后全量执行 |

## 5. 遗留风险与分阶段建议

1. **阶段 1（阻断修复，P1）**：修复 11 处错误语义；修复 F1 非管理员管理面 503 与 F2 SSO-only 口令登录；在联网 CI 补跑 gosec/govulncheck/trivy/pnpm audit。生成物零差异已在安装 `web` 依赖后全绿，CI 需保证同样前置。
2. **阶段 2（真实数据面）**：隔离 PG 执行 V1→V33 replay、rollback、startup 四场景、RLS 双租户；MySQL 8.4 执行对应矩阵并记录 DBP-15/16。
3. **阶段 3（注册/Provider/前端）**：F3 应用级注册开关、F4 未注册 providerType 422、F5 `Space orientation`；前端 typecheck/lint/test/build 与 Playwright route-sweep/page-audit。
4. **阶段 4（覆盖与数据灾备）**：扩 E2E 到 AI/Commerce/SCIM/SAML 等模块，提升 operation 覆盖并明确仍不达 80% 的缺口；DSAR、备份加密/PITR、跨区域恢复、19 条脱敏例外与 103 表默认策略复核。
5. **阶段 5（验收与签署）**：在同一候选 commit/digest 上由测试、安全、DBA/SRE、产品签署；未满足项不得以“文档已交付”或“37/42 用例通过”替代。operation 覆盖 3.97% 未达 80%，不得宣称 80% 已达成。

## 6. 最终交付结论

**FAIL + NOT_VALIDATED，不予放行。** 文档完整性与 B0 重签通过；代码结构/契约/生成物零差异通过，仅错误语义未过；E2E 首轮 37/42 且 F1/F2 为 P1；安全四审计均因证据缺口或语义/功能缺陷判为不通过；operation 覆盖 3.97%。必须在阶段 1–4 补齐证据并复审后，才可重新判定 PASS 或 CONDITIONAL PASS；不得声称通过或 80% 已达成。

| 角色 | 结论/签署 | 日期 | 证据 |
|---|---|---|---|
| 研发负责人 | 待签署（错误语义修复后） | 待填写 | 构建、契约、11 处修复 |
| 测试负责人 | 待签署（全量/E2E 后） | 待填写 | TST-004 |
| 发布经理 | 待签署 | 待填写 | 制品/发布记录 |
| 安全负责人 | 待签署（SEC-001–004 复审） | 待填写 | 四份审计 |
| 产品/验收负责人 | 不予验收 | 2026-12-20 | REL-003 |
