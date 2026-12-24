---
doc_id: GL-IAM-REL-003
title: 需求、安全、数据与交付验收报告
version: 1.17.1
status: draft
owner: 发布负责人
approver: null
baseline: e62079af
upstream:
- GL-IAM-ENG-008
- GL-IAM-REL-002
- GL-IAM-TST-004
downstream:
- GL-IAM-REL-004
related:
- docs/requirements/README.md
- docs/requirements/functional.md
- docs/requirements/non-functional.md
- docs/requirements/data.md
- docs/testing/test-case-matrix.md
- docs/testing/test-report.md
- contracts/registries/open-items.yaml
- contracts/registries/dr.yaml
- contracts/registries/slo.yaml
- docs/operations/backup-and-dr.md
- docs/release/delivery-validation-report.md
classification: internal
---

# 需求、安全、数据与交付验收报告

| 版本 | 日期 | 编制/修改角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.17.1 | 2026-12-24 | 文档工程师 | 按 J-05 澄清 `8df1442` 为外部 handoff/DB 复验工作区 SHA，本仓不可解析；映射到仓内可解析提交 `bcceaaa7`/`cadcdca8`，验收结论与签署状态不变 | 待评审（07c 仅授权整改，非批准） |
| 1.0.0 | 2026-12-13 | 产品负责人、测试负责人 | 建立按 REQ/AC、安全、数据、兼容、性能、恢复和签署分组的待验收报告 | 待评审 |
| 1.0.1 | 2026-12-19 | 文档工程师 | front matter 补反向 upstream/downstream 引用，闭合 B1 双向闭包；无正文语义变更（DES-013 批次 B1） | 待评审 |
| 1.1.0 | 2026-12-20 | 发布负责人（文档工程师代笔） | 按 `F=e62079af`/HEAD `30378d7d` 更新验收结论：错误语义阻断、SEC-001–004 均不通过、真实环境未执行 | 待评审 |
| 1.2.0 | 2026-12-20 | 发布负责人（文档工程师代笔） | 补入 E2E 首轮 42 例 37 通过/5 失败与 F1–F5，验收结论维持不通过 | 待评审 |
| 1.3.0 | 2026-12-20 | 发布负责人（文档工程师代笔） | 登记修复 HEAD `5146e76b`：F1–F5、11 处 422、生成物零差异已修；DB/E2E 复验前验收仍 FAIL | 待评审 |
| 1.4.0 | 2026-12-20 | 发布负责人（文档工程师代笔） | E2E 复跑 42/42、Playwright 24/24，F1–F5 关闭；新增 F6 P2；验收仍 FAIL，等 F6/DB/覆盖决策 | 待评审 |
| 1.5.0 | 2026-12-20 | 发布负责人（文档工程师代笔） | F6 已在 `48579fea` 修复（ptype/rule 分离），状态改为已修复待 E2E/DB 复验；新增 `OPEN-API-126` 数据清理；F1 代码残留关闭；验收仍 FAIL | 待评审 |
| 1.6.0 | 2026-12-20 | 发布负责人（文档工程师代笔） | `48579fea` E2E 复跑 43/43、Playwright 24/24：F6 通过并关闭（列位正确、同 kind 200/跨 kind 403）；`OPEN-API-126` 仍待 DB 数据清理；覆盖 4.23%；验收仍 FAIL | 待评审 |
| 1.7.0 | 2026-12-20 | 发布负责人（文档工程师代笔） | F6 DB 双层复验 PASS（旧版 `p\|p\|f6probe\|users\|read`→`Enforce=false`，新版 `p\|f6probe\|built-in\|users\|read`→`Enforce=true`）；`OPEN-API-126` ①–④ 已执行但 ④ 缺仓库脚本、F1 `shifted_ptype` 指标缺口，保持 open；验收仍 FAIL | 待评审 |
| 1.8.0 | 2026-12-20 | 发布负责人（文档工程师代笔） | `OPEN-API-126` ④ 脚本已交付（默认只读、`--repair` 三重约束、`--restore-from`、库名守卫；15 单测 + 真实 PG），待全栈合并；④ 证据按 A+B 归档，g 行用 `pType:"g"`（无需 `--include-grouping`）；验收仍 FAIL | 待评审 |
| 1.9.0 | 2026-12-20 | 发布负责人（文档工程师代笔） | `e7333a0a` 合入 ④ 脚本（17 单测、CI/`verify-docs`/Makefile 接线）、`shifted_ptype` 指标 PG/MySQL、g 行 `pType:"g"`；`OPEN-API-126` 缺口收窄为各部署环境只读核查归档，DB A+B 与 43 例复跑进行中；验收仍 FAIL | 待评审 |
| 1.10.0 | 2026-12-20 | 发布负责人（文档工程师代笔） | `OPEN-API-126` A+B+C+D 在 `e7333a0a` 闭环并置 `closed: true`，DBD-006 新增 DBP-17；验收仍 FAIL（备份恢复/Redis/多方言/扫描/覆盖） | 待评审 |
| 1.11.0 | 2026-12-20 | 发布负责人（文档工程师代笔） | `e7333a0a` 复跑 HTTP E2E 44/44、Playwright 24/24，F6 PASS；新增观察 OBS-METRICS-01（`shifted_ptype` 单次 reload +2 疑似双计）与 `METRICS_SCRAPE_TOKEN` 开发 fail-open；验收仍 FAIL | 待评审 |
| 1.12.0 | 2026-12-20 | 发布负责人（文档工程师代笔） | `9a88fe18` 修复 OBS-METRICS-01 根因（冷缓存 `NewEnforcer` 加载 + 显式 `LoadPolicy` 双加载，新增 `reload_single_load_test.go`），状态改已修复待 metrics-01 复验；`release-plan.md` 1.0.2 明确生产必设 `METRICS_SCRAPE_TOKEN`（未设拒绝启动），非生产仅 `X-Warning` fail-open。 验收仍 FAIL（待复验/覆盖/备份恢复） | 待评审 |
| 1.13.0 | 2026-12-20 | 发布负责人（文档工程师代笔） | `9a88fe18` 复跑 metrics-01 `before=0 → after=1`（+1 PASS），OBS-METRICS-01 关闭；E2E 44/44、Playwright 24/24；覆盖 32/780 = 4.10%（旧库缺 `POST /auth/password/change`，全新库预期 33/780 = 4.23%）；验收仍 FAIL | 待评审 |
| 1.14.0 | 2026-12-20 | 发布负责人（文档工程师代笔） | 60% 档位扫描触达 539/780 = 69.1%（2xx 225/28.8%、仅 4xx 301、仅 5xx 13）；新增 F7 P1（`GET /api/v1/privacy/consents` 500）与 F8 P2（12 个不存在 UUID 返回 500 应 404）；首版夹具误删种子已重建（非产品缺陷）；验收仍 FAIL | 待评审 |
| 1.15.0 | 2026-12-20 | 发布负责人（文档工程师代笔） | 按测试工程师最新基线：HTTP E2E 46 例（44 通过 / 2 失败）；覆盖 538/780 = 68.97%（2xx 224、仅 4xx 301、仅 5xx 13）；F7 `privacy/consents` 500；F8 为 11×500 + 1×400（`actions/{id}/versions` 400/404 契约待统一）；修复后判据 46/46；验收仍 FAIL | 待评审 |
| 1.16.0 | 2026-12-20 | 发布负责人（文档工程师代笔） | 数据库收尾：备份恢复 PASS（166 表行数/md5/账本/授权指纹一致）；PG 23/23 包、MySQL 74 包 ok（mysql/outbox 同库串跑守卫风险）；Redis 探针 429（P2）与启动/运行期语义不一致（F2，待架构裁决）；根包 `internal/infra/postgres` 测试变量口径缺口；GaussDB/openGauss/KingbaseES 无实例未验证；验收仍 FAIL | 待评审 |
| 1.17.0 | 2026-12-20 | 发布负责人（文档工程师代笔） | 对齐 ADR-019 1.1.0：Redis 故障时 `/healthz`/`/livez`/`/readyz` 状态码不变（`/metrics` 走 ops token，可能 401，不在恒 200 集合）、业务 fail-close 429、`/readyz` 200+degraded、启动不 fail-fast，`RATE_LIMIT_REDIS_FAILURE_MODE` 已登记；断连演练/阈值校准 open；验收仍 FAIL | 待评审 |

## 1. 验收状态与对象

**当前验收结论：不通过（当前证据范围），不予验收。** `e7333a0a` 复跑 HTTP E2E 44/46、Playwright 24/24；metrics-01 的 `shifted_ptype` 单次 reload 为 +2（DB C 为 +1），根因已由 `9a88fe18` 定位并修复（冷缓存 `NewEnforcer` + 显式 `LoadPolicy` 双加载，新增 `reload_single_load_test.go`），复跑 `before=0 → after=1`（+1 PASS）已关闭；`/metrics` 的 `X-Warning` 属非生产 fail-open，生产按 `release-plan.md` 1.0.2 未设 `METRICS_SCRAPE_TOKEN` 拒绝启动。 E2E 复跑 44/46、Playwright 24/24，F1–F6 已关闭；60% 档位扫描触达 538/780 = 68.97%，新增 F7（P1，`GET /api/v1/privacy/consents` 500）与 F8（P2，12 个不存在 UUID 返回 500 应 404），待修复复验（F6 为 E2E + DB 双层 PASS：旧版写 `p|p|f6probe|users|read` 时 `Enforce=false`，新版写 `p|f6probe|built-in|users|read` 时 `Enforce=true`）；`OPEN-API-126` 已关闭：A+B+C+D 已在 `e7333a0a` 真实库闭环：A 干净库 `misaligned_rows=0`；B 注入 `v0='p'`/`v0='g'` 两条 → 核查 2 → 经 API 重存（p 用 `pType:"p"`、g 用 `pType:"g"`）→ `--repair` 删除 2、归零、非错位指纹不变、`Enforce` allow/deny → exit 0；C `shifted_ptype` 累加、删行停止；D 归档 `.trae/documents/openapi-126-audit-2026-12-20.{txt,json}` 与修复前备份 `.sql`，登记册置 `closed: true` 并在 DBD-006 落地 DBP-17；备份恢复演练、Redis、GaussDB/KingbaseES、覆盖决策未完成；未取得客户或责任人签署，不得填写“通过”或“有条件通过”。

| 项目 | 实际内容 |
|---|---|
| 候选版本 / commit | 代码冻结 `F=e62079af`；F6 修复与 E2E/DB 复验 HEAD `48579fea` |
| 验收环境 | Linux 本机静态/目标测试；E2E 独立环境 PG 18.7/MySQL 8.4/Redis 8.0；DB 复验 PG + MySQL（Redis 未启动） |
| 验收范围 | 文档完整性、B0 重签、SEC-001–004、结构/契约门禁、目标测试与 E2E/DB 复跑 |
| 验收时间与参与人 | 2026-12-20；AI 执行，责任人待签署 |
| 测试报告 | `docs/testing/test-report.md`（TST-004 1.17.0） |
| 已知阻断 | F1–F6 已关闭，E2E 44/46、F6 DB 双层 PASS；备份恢复 PASS（166 表）；Redis 探针 429 与启动/运行期语义不一致已由 ADR-019 1.1.0 裁决（探针不返回 429，`/metrics` 仍走 ops token）；MySQL 74 包 ok 但 mysql/outbox 同库串跑需守卫，根包 `internal/infra/postgres` 变量口径缺口；`OPEN-API-126` 已关闭（A+B+C+D 归档，`closed: true`）；OBS-METRICS-01 已关闭（复跑 +1 PASS）；`METRICS_SCRAPE_TOKEN` 生产必配（未设拒绝启动，非生产 fail-open）；覆盖 68.97%（60% 档位：2xx 224/28.72%、仅 4xx 301、仅 5xx 13；仍未达 80%）；备份恢复演练未做；Redis 未启动；GaussDB/KingbaseES 未验证；govulncheck/trivy/-race 未执行；operation 覆盖 68.97%；验收维持 FAIL |

验收依据是 `docs/requirements/` 的稳定 REQ、已批准 AC、当前契约和发布范围。RTM 已完成 280/280 REQ 到 AC 的规格映射，但映射不等于执行证据；本报告不声称任何需求或 AC 已完成真实验收，验收时仍须逐项核对候选版本、环境和结果。

## 2. 验收范围与方法

### 2.1 范围分组

| 验收域 | REQ/证据入口 | 验收方法 | 当前状态 |
|---|---|---|---|
| 核心身份与认证 | AUTH、USER、ORG、APP；TST-N/E/B 对应用例 | 正常登录、MFA、协议、撤销、异常和边界测试 | 待验收 |
| 权限与租户 | PERM、REBAC、B2B、SEC；安全架构与 scope 规则 | 水平/垂直/跨租户矩阵、策略故障、组织树和审计 | 待验收 |
| 应用与外部集成 | PROV、INFRA、EXT、WLI、IGA | SCIM/LDAP/Webhook/外部 IdP/issuer 按版本联调 | 按候选范围验收 |
| 商业与计量 | COMM、METER、ORDERS/PAYMENTS 相关 AC | 订单、回调、退款、订阅、对账、去重和配额 | 按候选范围验收 |
| AI 网关 | AI 相关需求、OPEN 和真实上游证据 | 密钥、模型权限、流式、配额、用量、超时和重试 | 按候选范围验收 |
| 隐私与数据权利 | PRIV-001、PRIV-009、PRIV-010 | DSAR 状态与审计、加密能力、驻留与导出限制 | 待验收 |
| 可用性与灾备 | DR-001～005、SLO/DR 注册表 | 故障注入、备份恢复/PITR、RTO/RPO 计时和观测 | 按发布风险验收 |
| 前端体验 | FE-001～017、交互与无障碍规范 | 关键旅程、视口、主题、语言、权限、反馈和性能预算 | 待验收 |
| 文档与运维 | OPS/ENG/REL 受控文档和实际 runbook | 链接、步骤可执行性、回滚、监控和责任角色 | 待验收 |

### 2.2 判定规则

每条 REQ/AC 记录为以下之一：

- **通过**：前置条件、步骤和预期均执行，实际结果符合 AC，证据可访问且对应候选版本。
- **有条件通过**：主体行为通过，存在已批准的非阻断限制、替代措施、责任人和到期日；不能用于掩盖 P0 安全或数据问题。
- **不通过**：实际行为不符合 AC，或出现可复现越权、数据错误、假成功、审计缺失等阻断问题。
- **待验收 / 未验证**：未执行、环境阻塞、只有静态证据或证据不匹配当前版本。

自动化测试通过、真实环境验收通过和责任人签署分别记录，不能相互替代。mock、Dummy 支付、页面存在、路由注册和历史报告不能单独支持“通过”。

## 3. REQ/AC 验收明细

执行时按域追加明细，不必把全部 280 条复制到本报告；可使用追溯矩阵作为全量附件，但 P0 和发布范围内 P1 的汇总必须可核对。

| REQ / AC | 优先级 | 验收场景与用例 | 实际结果 | 证据（run/截图/trace/日志） | 缺陷/OPEN | 结论 |
|---|---|---|---|---|---|---|
| 待按候选范围填写 | 待核对 | 待执行 | 待填写 | 待填写 | 待填写 | 待验收 |

汇总表：

| 分组 | 应验收数 | 通过 | 有条件通过 | 不通过 | 未验证 | 备注 |
|---|---:|---:|---:|---:|---:|---|
| P0 | 执行后统计 | 待填写 | 待填写 | 待填写 | 待填写 | 每个 P0 需有效证据 |
| P1（本候选范围） | 执行后统计 | 待填写 | 待填写 | 待填写 | 待填写 | 裁剪需产品批准 |
| P2（本候选范围） | 执行后统计 | 待填写 | 待填写 | 待填写 | 待填写 | 不纳入则明确未交付 |
| 非功能/数据/恢复 | 执行后统计 | 待填写 | 待填写 | 待填写 | 待填写 | 不与功能通过率混算 |

## 4. 专项验收

### 4.1 安全、租户与隐私

核对认证与会话撤销、CSRF、可信租户、对象授权、跨租户窄读/批量/导出/缓存、密钥脱敏、审计完整性和外部输入验证。记录安全测试范围、发现的问题、修复复验和高危例外。

当前 `OPEN-API-103/105/106/107/108` 等开放项只能作为风险核对入口，具体状态以 `contracts/registries/open-items.yaml` 为准。验收人不得仅凭本报告点名就认定其已关闭或可豁免。

| 检查项 | 实际结果 | 证据 | 遗留风险/批准 |
|---|---|---|---|
| 水平/垂直/跨租户拒绝 | 未验收：仅静态 RLS/权限门禁 + 目标测试 | `check-rls.sh`、`check-permission-keys.py` = 0 | 需真实 PG/MySQL 双租户矩阵（F-SEC-002-01） |
| 秘密脱敏、日志与审计 | 结构通过；19 条例外未逐条复核 | `check-credential-masking.py` = 0，30 命中/19 例外 | F-SEC-004-04 |
| 密钥、加密能力与轮换 | 加密列结构通过；轮换未执行 | `check-encrypted-columns.py` = 0（33 列） | 需 KMS/轮换演练 |
| DSAR、驻留、删除/导出 | 未验收 | 无真实 DB/E2E | F-SEC-004-01/02 |
| 高危漏洞与供应链扫描 | 部分通过：gosec 无新增、pnpm audit 0；govulncheck/trivy/-race 未执行 | SEC-001 1.2.0 | F-SEC-001-01 部分缓解 |
| 错误语义与功能安全 | **已关闭**：11 处已改 422，`check-error-semantics` = 0 | `5146e76b`；TST-004 | 保持门禁 0 |
| 管理面权限（E2E F1） | **已关闭**：Casbin p 行对齐，复跑 44/46 | `rerun-48579fea`；SEC-003 1.7.0 | 无 |
| 登录策略（E2E F2） | **已关闭**：SSO-only 口令登录 403 | `rerun-48579fea`；SEC-003 | 无 |
| 注册/Provider（E2E F3/F4） | **已关闭**：注册 403；未注册 kind 422 | `rerun-48579fea`；SEC-003/004 | 无 |
| 身份概览（E2E F5） | **已关闭**：`Space orientation`，Playwright 24/24 | `rerun-48579fea` | 无 |
| Enforcer 策略写入（E2E F6） | **已关闭（E2E 44/46 + DB 双层 PASS）**：E2E 落库 `ptype=p`、`v0=<角色>`、`v1=built-in`、`v2=captcha-providers`、`v3=read`，未 `/reload` 即同 kind 200 / 跨 kind 403；DB 旧版 `p\|p\|f6probe\|users\|read` → `Enforce=false`，新版 `p\|f6probe\|built-in\|users\|read` → `Enforce=true` | `rerun-48579fea`；SEC-003 F6；DB 复验 | **`OPEN-API-126` 保持 open（④ 缺脚本、无 `shifted_ptype` 指标）** |
| 指标口径 | **已关闭**：`shifted_ptype` 单次 reload +2（DB C 为 +1）根因为冷缓存双加载；修复后复跑 `before=0 → after=1`（+1 PASS） | 模拟器 metrics-01；`9a88fe18` | 保持 `reload_single_load_test.go` 回归 |
| 指标暴露 | `/metrics` 带 `X-Warning: METRICS_SCRAPE_TOKEN not set` | 模拟器抓取 | 非生产 fail-open；生产按 `release-plan.md` 1.0.2 未设 token 拒绝启动 |
| 操作覆盖（60% 档位） | **68.97%**（538/780；2xx 224/28.72%、仅 4xx 301、仅 5xx 13） | `rerun-48579fea/openapi-coverage.json` | 保留；不得宣称 80% |

### 4.2 数据、迁移与兼容

核对目标数据库版本、迁移起点/终点、checksum、回滚配对、RLS 或 MySQL 显式谓词、审计/Outbox、生命周期、备份和数据校验。API 的向后兼容、弃用、前端生成类型、协议版本和配置变化也须逐项确认。

| 检查项 | 实际结果 | 证据 | 遗留风险 |
|---|---|---|---|
| 迁移与账本连续 | 待验收 | 待填写 | 待填写 |
| 回滚与前向修复路径 | 待验收 | 待填写 | 待填写 |
| 数据一致性与审计链 | 待验收 | 待填写 | 待填写 |
| API/协议/前端兼容 | 待验收 | 待填写 | 待填写 |
| 多方言边界（如适用） | 待验收/不适用 | 待填写 | 待填写 |

### 4.3 性能、可用性与恢复

SLO 注册表中的目标不是当前可用率，DR 注册表中的 RTO/RPO 也不是演练结果。只有在目标环境完成压测、故障注入或恢复演练后，才能填写实测分位、错误率、可用率、RTO/RPO 和数据差异。

| 项目 | 目标/批准口径 | 实测结果 | 环境与原始报告 | 结论 |
|---|---|---|---|---|
| 管理/认证/协议延迟与错误率 | 以 NFR 和批准基线为准 | 待测量 | 待填写 | 待验收 |
| 容量与饱和点 | 以批准容量模型为准 | 待测量 | 待填写 | 待验收 |
| 多实例/Redis/Outbox 故障 | 按可靠性场景 | 待注入 | 待填写 | 待验收 |
| 备份恢复 | 隔离库恢复：166 表行数/md5/账本/授权指纹 | **PASS**（逐项一致） | 待填写 | 已演练 |
| 备份恢复 / PITR | 以 `dr.yaml` 对应档位为准 | 待演练 | 待填写 | 待验收（PITR/异地未做） |
| 滚动终止与在途请求 | 验证优雅排空边界 | 待验证 | 待填写 | 待验收 |

## 5. 遗留问题、裁剪与风险接受

| 编号 | 影响 REQ/客户 | 当前缺口 | 严重度 | 补偿控制 | 责任人/期限 | 批准人/证据 |
|---|---|---|---|---|---|---|
| F-SEC-003-01 | 错误契约/所有管理面 | 11 处已改 422；门禁 0 | P1 | **已关闭**（`5146e76b`） | 研发/已复验 | TST-004 |
| F-SEC-003-04 | 权限/管理面 | F1 已修；复跑 44/46 | P1 | **已关闭** | 后端/已复验 | SEC-003 F1 |
| F-SEC-003-05 | 登录策略 | F2 已修；复跑 44/46 | P1 | **已关闭** | 认证/已复验 | SEC-003 F2 |
| F-SEC-003-06/07/08 | 注册/Provider/UI | F3/F4/F5 已修；44/46、24/24 | P2 | **已关闭** | 后端/前端/已复验 | SEC-003 F3–F5 |
| F-SEC-003-09（F6） | Enforcer 策略授权 | E2E 44/46 + DB 双层 PASS（`p\|p\|f6probe\|users\|read`→false；`p\|f6probe\|built-in\|users\|read`→true） | P2 | 定向 E2E + 真实库复验 | 后端/DB 工程师 | **已关闭（E2E + DB）**；`OPEN-API-126` 开放 |
| OPEN-API-126 | Enforcer 策略数据 | ①旧版写入 1 行错位 ②`pg_dump`+快照备份 ③重存 ④删除 已在真实库执行，授权指纹不变、账本未动；④ 脚本 `check-casbin-misaligned-policies.py` 已合入（默认只读、`--repair` 三重约束、`--restore-from`、库名守卫；17 单测，CI/`verify-docs`/Makefile 接线）；A+B+C+D 已在 `e7333a0a` 真实库闭环：A 干净库 `misaligned_rows=0`；B 注入 `v0='p'`/`v0='g'` 两条 → 核查 2 → 经 API 重存（p 用 `pType:"p"`、g 用 `pType:"g"`）→ `--repair` 删除 2、归零、非错位指纹不变、`Enforce` allow/deny → exit 0；C `shifted_ptype` 累加、删行停止；D 归档 `.trae/documents/openapi-126-audit-2026-12-20.{txt,json}` 与修复前备份 `.sql` | P2 | 已闭环，运维按脚本例行核查 | DBA/全栈 | **已关闭（`closed: true`）** |
| F7 | 功能错误 | `GET /api/v1/privacy/consents` 返回 500 | P1 | 待修 | 后端/待定 | 修复后复验 |
| F8 | 错误语义 | 12 个不存在 UUID：11 个返回 500、1 个（`actions/{id}/versions`）返回 400，应统一 404 | P2 | 待修 | 后端/待定 | 修复后复验，判据 46/46 |
| E2E 覆盖 | 验收证据 | 60% 档位 538/780=68.97%，仅 5xx 13 | P1 | 定向回归 | 测试/待定 | 未批准；不得宣称 80% |
| F-SEC-001-01 | 供应链/发布 | gosec 无新增、pnpm audit 0；govulncheck/trivy/-race 未执行 | P1 | 部分扫描 | 安全/CI/待定 | 未批准；SEC-001 |
| F-SEC-002-01 | 租户/会话 | 真实双租户/双实例/IdP 未执行 | P1 | 静态 RLS + 目标测试 | 安全/测试/待定 | 未批准；SEC-002 |
| F-SEC-003-02 | 迁移/回滚 | 真实 replay/rollback 未执行 | P1 | 静态迁移链 | DBA/待定 | 未批准；SEC-003 |
| F-SEC-004-01/02 | 隐私/灾备 | DSAR、备份加密/PITR 未执行 | P1 | 文档化方案 | 安全/SRE/待定 | 未批准；SEC-004 |

“有条件通过”必须逐项关联上述记录，并明确到期复核和退出条件。未验证的外部 E2E、缺少审批的安全能力、未经实测的性能/容量/RTO/RPO 不得为了关闭数量而写成通过。

## 6. 验收结论与签署

最终结论只允许：**通过、有条件通过、不通过、待验收**。当前为 **不通过（待 F7/F8 修复复验、覆盖决策、备份恢复、多方言/Redis 与扫描）**，不予验收。E2E 复跑 44/46、Playwright 24/24，F1–F6 与 11 处错误语义已关闭，F1 的 PG/MySQL 真实库复验 PASS（7 包，`bcceaaa7`（原外部 handoff/DB 复验工作区 SHA `8df1442` 在本仓 git 不可解析；映射与证据边界见本文 2026-12-24 版本行））；F6 为 E2E + DB 双层 PASS（旧版 `p|p|f6probe|users|read` → `Enforce=false`，新版 `p|f6probe|built-in|users|read` → `Enforce=true`；错位行备份后重存、删除后授权指纹不变、账本未动）。`OPEN-API-126` 已关闭（A+B+C+D 已在 `e7333a0a` 真实库闭环：A 干净库 `misaligned_rows=0`；B 注入 `v0='p'`/`v0='g'` 两条 → 核查 2 → 经 API 重存（p 用 `pType:"p"`、g 用 `pType:"g"`）→ `--repair` 删除 2、归零、非错位指纹不变、`Enforce` allow/deny → exit 0；C `shifted_ptype` 累加、删行停止；D 归档 `.trae/documents/openapi-126-audit-2026-12-20.{txt,json}` 与修复前备份 `.sql`），DBD-006 新增 DBP-17；备份恢复演练未执行，Redis 未启动，GaussDB/KingbaseES 未验证，govulncheck/trivy/-race 未执行，operation 覆盖 538/780=68.97%，无责任人签署。上述复验与覆盖决策完成前不得改为 PASS 或“有条件通过”。

| 角色 | 验收意见 | 姓名/角色签署 | 日期 | 证据 |
|---|---|---|---|---|
| 产品/业务负责人 | 不予验收 | 待签署 | 2026-12-20 | REL-003/REL-004 |
| 测试负责人 | 不通过（F7/F8 待修，判据 46/46；覆盖决策） | 待签署 | 待填写 | TST-004 1.17.0 |
| 安全负责人 | 不通过（四份审计） | 待签署 | 待填写 | SEC-001–004 |
| 架构/研发负责人 | F1–F6 与 `OPEN-API-126` 均已关闭 | 待签署 | 待填写 | `e7333a0a`；F-SEC-003-09；DBP-17 |
| DBA/SRE | F1/F6 DB 复验、`OPEN-API-126` 与备份恢复 PASS；Redis 已裁决但断连演练/阈值校准未做；多方言未验证 | 待签署 | 待填写 | `e7333a0a`；`bcceaaa7`（原外部 handoff/DB 复验工作区 SHA `8df1442` 在本仓 git 不可解析；映射与证据边界见本文 2026-12-24 版本行）；Redis/GaussDB 未验证 |
| 客户/验收方（合同要求时） | 未启动 | 待签署 | 待填写 | 无 |

没有真实签署时，`approver` 保持 `null`，文档保持 draft。发布经理的上线批准不等于业务验收签署；生产冒烟通过也不等于合同验收完成。
