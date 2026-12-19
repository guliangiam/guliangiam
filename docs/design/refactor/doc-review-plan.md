---
doc_id: GL-IAM-DES-013
title: 重构文档逐篇审查与重签计划
version: 1.1.0
status: draft
owner: 文档工程师
approver: null
baseline: c2bd02f
upstream:
- GL-IAM-DES-010
- GL-IAM-DES-011
- GL-IAM-DES-012
- GL-IAM-ENG-001
- GL-IAM-ENG-002
- GL-IAM-GOV-001
downstream: []
related:
- docs/design/refactor/static-baseline.md
- docs/design/refactor/blueprint.md
- docs/design/refactor/roadmap.md
- docs/design/README.md
- docs/README.md
- docs/engineering/document-control.md
- docs/engineering/document-templates.md
- docs/architecture/threat-model.md
- docs/database/README.md
- docs/traceability-matrix.md
- docs/release/acceptance-report.md
- scripts/check_sdlc_docs.py
- scripts/check-doc-links.py
- scripts/gen_traceability.py
- scripts/verify-docs.sh
- CHANGELOG.md
classification: internal
---

# 重构文档逐篇审查与重签计划

设计锚点：[DESIGN:refactor/doc-review-plan]

| 版本 | 日期 | 编制/修改角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.0.0 | 2026-12-19 | 文档工程师 | 基于 `develop`（`c2bd02f`）只读盘点 58 份受控文档、41 份 ADR 身份文件与生成物，输出问题清单、逐篇重签计划、门禁命令与依赖阶段 | 待评审 |
| 1.1.0 | 2026-12-19 | 文档工程师 | 确认 DBD-006 位于 `feature/db-persistence-standardization`（`be8bde2`）；B0 推迟至代码冻结后；完成 B1 追溯与口径修正、B3 ADR 清单草案；ADR 粒度、威胁模型复评范围与审计目录保留待架构师裁决 | 待评审 |

本文件是只读盘点的产物，不修改任何既有文档、代码、Schema 与迁移。所有整改动作在后续批次由表中责任人执行。

## 1. 目的、范围与边界

### 1.1 目的

回答三个问题：现有文档资产有哪些、哪些内容已经与代码或彼此不一致、按什么顺序和标准逐篇重签。产出物是执行清单，不是文档重写本身。

### 1.2 盘点范围

- 七阶段 SDLC 受控文档：治理、商业分析、需求分析、架构设计、数据库设计、详细设计、开发配置、测试质量、部署运维、发布收尾。
- 重构设计三件套：DES-010（静态基线）、DES-011（重构方案）、DES-012（实施路线）。
- ADR：ADR-001 至 ADR-040，另含 `docs/adr/README.md` 索引身份文件。
- 追溯与生成物：`docs/traceability-matrix.md`、`docs/generated/**`、`docs/design/frontend/registry.md`。
- 模板、安全威胁模型、部署与回滚、应急预案、验收报告、变更记录：分别对应 ENG-002、ARC-006、OPS-002/003/006/007、REL-003/004、`CHANGELOG.md`。

### 1.3 边界与口径

| 项 | 口径 |
|---|---|
| 盘点基线 | `develop` 分支 `c2bd02f`（本地工作分支 `docs/refactor-doc-review-plan` 自该提交创建） |
| 事实来源 | 文档 front matter 与正文、`contracts/schema/*.yaml`、`openapi/openapi.yaml`、门禁脚本实际输出 |
| 证据分级 | 本文件结论均为 `[代码事实]`、`[契约事实]` 或 `[实测证据]`；无 `[外部输入]` 验证 |
| 不做的事 | 不改既有文档；不改代码、Schema、迁移、注册表；不代表责任人签署或验收结论 |
| 已知环境限制 | 本地为浅克隆（`git rev-list --count HEAD` = 12），`b90e114`、`b1eec31` 在本地不可解析，重签前必须 `git fetch --unshallow`；无 PostgreSQL/Docker，L6 证据不可得 |
| 分支边界 | `GL-IAM-DBD-006` 位于 `feature/db-persistence-standardization`，未合入 `develop`；本计划只登记事实，不复制其正文，也不新建编号 |
| B0 时点 | 基线重签暂缓，待代码冻结提交后统一执行；B1、B3 草案与不依赖代码的准备先行 |
| 文档身份 | `GL-IAM-DES-013` 已确认保留给本计划，不再重新分配 |

## 2. 盘点方法与门禁实测

### 2.1 方法

1. 解析全部 `docs/**/*.md` 的 YAML front matter，抽取 `doc_id`、`version`、`status`、`owner`、`upstream`、`downstream`、`related`、`baseline`。
2. 运行仓库既有文档门禁，记录实际输出而非引用历史报告。
3. 对关键数字做独立复算：表/列/索引/外键/CHECK 从 `contracts/schema/*.yaml` 统计，operation 从 `openapi/openapi.yaml` 统计。
4. 对"代码入口"类引用做存在性检查（正文反引号路径逐一 `os.path.exists`），区分"计划新增"与"已失效"。

### 2.2 门禁实测结果（`c2bd02f` 工作树）

| 门禁 | 命令 | 结果 |
|---|---|---|
| 文档身份与结构 | `python3 scripts/check_sdlc_docs.py --root docs` | PASS，58 份受控文档 0 问题 |
| 相对链接 | `python3 scripts/check-doc-links.py` | PASS，445 个相对链接 0 断链 |
| 章节锚点 | `python3 scripts/check-doc-anchors.py` | PASS，259 处章节引用可解析，无重复章节号 |
| AC 双向追溯 | `python3 scripts/check-ac-traceability.py` | PASS，AC 230 条双向完备 |
| RTM 零差异 | `python3 scripts/gen_traceability.py --check` | PASS，未定义引用 0；扫描 AC 230、ADR 40、设计锚点 11 个、开放项 132、需求 280 |
| 文档红线 | `python3 scripts/check-doc-redlines.py` | PASS，扫描 98 份 Markdown（ADR 仅扫批次标记），0 命中 |
| 文档事实 | `bash scripts/check-doc-facts.sh` | PASS，文档版本 V5.1 与 CHANGELOG 沿革一致 |

说明：本文件合入后受控文档变为 59 份、Markdown 文件变为 133 份，上表为合入前实测值。

### 2.3 数字复算

| 对象 | 盘点值 | 复算方式 | 与文档声明对照 |
|---|---|---|---|
| 表 | 165 | `grep -c '^table_name:' contracts/schema/*.yaml` 求和 | 与 DES-010 一致 |
| 列 | 2,174 | 逐表累加 `columns` | 与 DES-010 一致 |
| 索引 | 258 | 逐表累加 `indexes` | 与 DES-010 一致 |
| 外键 | 267 | 逐表累加 `fk_constraints` | 与 DES-010 一致 |
| CHECK | 123 | 逐表统计 `constraints[].type == check` | 与 DES-010 一致 |
| OpenAPI operation | 780 | `grep -c operationId openapi/openapi.yaml` | 与 DES-010、DES-012 一致 |

结论：重构三件套的结构与接口规模数字可信；口径问题集中在"文档数量"一类表述，见 DOC-REV-08。

## 3. 文档资产盘点

### 3.1 总量与身份分层

| 分层 | 数量 | 判定方式 |
|---|---|---|
| `docs/**/*.md` 全量 | 132 | `find docs -name '*.md'` |
| 不含 `docs/generated/` | 101 | 排除生成物目录 |
| 含 `doc_id` 的身份文件 | 99 | 其中 58 份受控 + 40 篇 ADR + 1 份 ADR 索引身份文件 |
| 受控文档（门禁口径） | 58 | `check_sdlc_docs.py` 排除 `generated`、`adr`、`docs-archive` 与生成物文件名 |
| 无 `doc_id` 的生成物 | 33 | 31 份 `docs/generated/*` + RTM + 前端注册表 |

`docs/design/frontend/registry.md` 由 `scripts/gen_frontend_registry.py` 生成且头部已声明"禁止手改"，不计入受控文档，无需补 `doc_id`。

`docs/database/persistence-standardization.md`（`GL-IAM-DBD-006`，front matter 1.1.0、版本表最新 1.2.0）存在于 `feature/db-persistence-standardization`（`be8bde2`），未合入 `develop`，因此不在上表 132 个文件中；合入后受控文档增加 1 份。

### 3.2 七阶段与治理文档

#### 治理与文档中心（2 份）

| 文档 ID | 文件 | 版本 | 状态 | 责任人 | 上游/下游数 | 关联工件（节选） |
|---|---|---|---|---|---|---|
| GL-IAM-GOV-001 | `docs/README.md` | 1.0.4 | draft | 架构负责人 | 0/8 | `AGENTS.md`、`CHANGELOG.md` 等 5 项 |
| GL-IAM-GOV-002 | `docs/registries/README.md` | 1.0.0 | draft | 架构负责人 | 1/3 | `contracts/registries`、`scripts/gen_registry_md.py` 等 4 项 |

#### 阶段 1 商业分析（2 份）

| 文档 ID | 文件 | 版本 | 状态 | 责任人 | 上游/下游数 | 关联工件（节选） |
|---|---|---|---|---|---|---|
| GL-IAM-BIZ-001 | `docs/business/business-case.md` | 1.0.1 | draft | 产品负责人 | 1/2 | `README-CN.md`、`contracts/registries/open-items.yaml` |
| GL-IAM-BIZ-002 | `docs/business/stakeholders-scope.md` | 1.0.1 | draft | 产品负责人 | 1/1 | `AGENTS.md`、`docs/business/business-case.md` 等 3 项 |

#### 阶段 2 需求分析（5 份）

| 文档 ID | 文件 | 版本 | 状态 | 责任人 | 上游/下游数 | 关联工件（节选） |
|---|---|---|---|---|---|---|
| GL-IAM-REQ-001 | `docs/requirements/README.md` | 1.0.1 | draft | 产品负责人、测试负责人 | 3/5 | `docs/business/business-case.md`、`docs/business/stakeholders-scope.md` 等 3 项 |
| GL-IAM-REQ-002 | `docs/requirements/functional.md` | 1.0.1 | draft | 产品负责人、测试负责人 | 1/1 | `docs/requirements/README.md`、`contracts/registries/state-machines.yaml` |
| GL-IAM-REQ-003 | `docs/requirements/non-functional.md` | 1.0.0 | draft | 产品负责人、测试负责人、安全负责人 | 1/1 | `docs/requirements/README.md`、`contracts/registries/slo.yaml` 等 5 项 |
| GL-IAM-REQ-004 | `docs/requirements/data.md` | 1.0.1 | draft | 产品负责人、架构负责人、DBA | 1/1 | `docs/requirements/README.md`、`contracts/schema` 等 5 项 |
| GL-IAM-REQ-005 | `docs/acceptance-criteria.md` | 1.0.0 | draft | 测试负责人 | 1/0 | `docs/requirements/functional.md` |

#### 阶段 3 架构设计（9 份）

| 文档 ID | 文件 | 版本 | 状态 | 责任人 | 上游/下游数 | 关联工件（节选） |
|---|---|---|---|---|---|---|
| GL-IAM-ARC-001 | `docs/architecture/README.md` | 1.0.1 | draft | 架构负责人 | 1/9 | `docs/engineering/document-control.md`、`docs/engineering/document-templates.md` 等 7 项 |
| GL-IAM-ARC-002 | `docs/architecture/system-overview.md` | 1.0.1 | draft | 架构负责人 | 5/1 | `docs/architecture/README.md`、`AGENTS.md` 等 8 项 |
| GL-IAM-ARC-003 | `docs/architecture/runtime-and-modules.md` | 1.0.1 | draft | 架构负责人 | 1/1 | `docs/architecture/system-overview.md`、`main.go` 等 11 项 |
| GL-IAM-ARC-004 | `docs/architecture/data-flow-and-integration.md` | 1.0.1 | draft | 架构负责人 | 1/1 | `docs/architecture/runtime-and-modules.md`、`internal/bootstrap/chi.go` 等 12 项 |
| GL-IAM-ARC-005 | `docs/architecture/security-architecture.md` | 1.0.1 | draft | 架构负责人 | 1/1 | `docs/architecture/data-flow-and-integration.md`、`docs/architecture/threat-model.md` 等 12 项 |
| GL-IAM-ARC-006 | `docs/architecture/threat-model.md` | 1.0.0 | draft | 安全负责人 | 1/1 | `docs/architecture/security-architecture.md`、`docs/architecture/data-flow-and-integration.md` 等 9 项 |
| GL-IAM-ARC-007 | `docs/architecture/observability.md` | 1.0.1 | draft | 架构负责人 | 1/1 | `docs/architecture/system-overview.md`、`internal/bootstrap/telemetry.go` 等 11 项 |
| GL-IAM-ARC-008 | `docs/architecture/resilience-and-multi-region.md` | 1.0.1 | draft | 架构负责人 | 1/1 | `docs/architecture/runtime-and-modules.md`、`scripts/operations/backup.sh` 等 9 项 |
| GL-IAM-ARC-009 | `docs/architecture/technology-decisions.md` | 1.0.0 | draft | 架构负责人 | 1/1 | `docs/architecture/system-overview.md`、`docs/architecture/resilience-and-multi-region.md` 等 8 项 |

#### 阶段 3 数据库设计（5 份）

| 文档 ID | 文件 | 版本 | 状态 | 责任人 | 上游/下游数 | 关联工件（节选） |
|---|---|---|---|---|---|---|
| GL-IAM-DBD-001 | `docs/database/README.md` | 1.0.1 | draft | DBA/架构 | 2/4 | `docs/engineering/document-control.md`、`docs/engineering/document-templates.md` 等 15 项 |
| GL-IAM-DBD-002 | `docs/database/conceptual-model.md` | 1.0.1 | draft | DBA/架构 | 1/0 | `docs/database/README.md`、`docs/database/logical-model.md` 等 14 项 |
| GL-IAM-DBD-003 | `docs/database/logical-model.md` | 1.0.1 | draft | DBA/架构 | 1/0 | `docs/database/conceptual-model.md`、`docs/database/physical-model.md` 等 14 项 |
| GL-IAM-DBD-004 | `docs/database/physical-model.md` | 1.0.1 | draft | DBA/架构 | 1/0 | `docs/database/logical-model.md`、`docs/database/persistence-portability.md` 等 29 项 |
| GL-IAM-DBD-005 | `docs/database/persistence-portability.md` | 1.0.1 | draft | DBA/架构 | 1/1 | `docs/database/physical-model.md`、`docs/database/logical-model.md` 等 18 项 |

#### 阶段 3 详细设计（12 份）

| 文档 ID | 文件 | 版本 | 状态 | 责任人 | 上游/下游数 | 关联工件（节选） |
|---|---|---|---|---|---|---|
| GL-IAM-DES-001 | `docs/design/README.md` | 1.0.2 | draft | 架构负责人 | 8/11 | `docs/engineering/document-control.md`、`docs/engineering/document-templates.md` 等 13 项 |
| GL-IAM-DES-002 | `docs/design/iam/core.md` | 1.0.0 | draft | IAM 技术负责人 | 1/1 | `docs/requirements/functional.md`、`docs/requirements/data.md` 等 25 项 |
| GL-IAM-DES-003 | `docs/design/auth/authentication.md` | 1.0.0 | draft | 认证技术负责人 | 1/1 | `docs/requirements/functional.md`、`docs/requirements/non-functional.md` 等 24 项 |
| GL-IAM-DES-004 | `docs/design/protocol/protocols.md` | 1.0.0 | draft | 协议技术负责人 | 1/1 | `docs/requirements/functional.md`、`docs/architecture/data-flow-and-integration.md` 等 28 项 |
| GL-IAM-DES-005 | `docs/design/commerce/commerce.md` | 1.0.0 | draft | 商业技术负责人 | 1/1 | `docs/requirements/functional.md`、`docs/requirements/data.md` 等 25 项 |
| GL-IAM-DES-006 | `docs/design/ai-gateway/ai-gateway.md` | 1.0.0 | draft | AI 网关技术负责人 | 1/1 | `docs/requirements/functional.md`、`docs/requirements/data.md` 等 22 项 |
| GL-IAM-DES-007 | `docs/design/infrastructure/platform.md` | 1.0.0 | draft | 平台技术负责人 | 2/1 | `docs/requirements/functional.md`、`docs/requirements/data.md` 等 37 项 |
| GL-IAM-DES-008 | `docs/design/governance/identity-governance.md` | 1.0.0 | draft | 身份治理技术负责人 | 1/1 | `docs/requirements/functional.md`、`docs/requirements/non-functional.md` 等 32 项 |
| GL-IAM-DES-009 | `docs/design/frontend/console.md` | 1.0.1 | draft | 前端技术负责人 | 1/1 | `docs/requirements/functional.md`、`docs/requirements/non-functional.md` 等 22 项 |
| GL-IAM-DES-010 | `docs/design/refactor/static-baseline.md` | 1.0.2 | draft | 架构负责人 | 5/2 | `AGENTS.md`、`go.mod` 等 12 项 |
| GL-IAM-DES-011 | `docs/design/refactor/blueprint.md` | 1.0.1 | draft | 架构负责人 | 4/1 | `docs/design/refactor/static-baseline.md`、`docs/design/refactor/roadmap.md` 等 15 项 |
| GL-IAM-DES-012 | `docs/design/refactor/roadmap.md` | 1.0.0 | draft | 架构负责人 | 3/2 | `docs/design/refactor/blueprint.md`、`docs/design/refactor/static-baseline.md` 等 11 项 |

#### 阶段 4 开发配置（8 份）

| 文档 ID | 文件 | 版本 | 状态 | 责任人 | 上游/下游数 | 关联工件（节选） |
|---|---|---|---|---|---|---|
| GL-IAM-ENG-001 | `docs/engineering/document-control.md` | 1.0.0 | draft | 架构负责人 | 0/6 | `AGENTS.md`、`CHANGELOG.md` 等 3 项 |
| GL-IAM-ENG-002 | `docs/engineering/document-templates.md` | 1.0.0 | draft | 架构负责人 | 1/0 | `docs/engineering/document-control.md` |
| GL-IAM-ENG-003 | `docs/engineering/development-environment.md` | 1.0.0 | draft | 研发负责人 | 2/1 | `AGENTS.md`、`go.mod` 等 18 项 |
| GL-IAM-ENG-004 | `docs/engineering/configuration-management.md` | 1.0.0 | draft | 研发负责人 | 1/1 | `contracts/registries/env.yaml`、`.env.example` 等 11 项 |
| GL-IAM-ENG-005 | `docs/engineering/coding-and-review.md` | 1.0.0 | draft | 研发负责人 | 1/1 | `AGENTS.md`、`docs/GuliangIAM-开发规范.md` 等 15 项 |
| GL-IAM-ENG-006 | `docs/engineering/ci-cd-and-quality-gates.md` | 1.0.0 | draft | 研发负责人 | 1/1 | `.github/workflows/ci.yml`、`.github/workflows/release.yml` 等 12 项 |
| GL-IAM-ENG-007 | `docs/GuliangIAM-开发规范.md` | 1.0.1 | draft | 研发负责人 | 1/1 | `AGENTS.md`、`docs/engineering/development-environment.md` 等 19 项 |
| GL-IAM-ENG-008 | `docs/engineering/review-playbook.md` | 1.0.0 | draft | 架构负责人、测试负责人 | 2/2 | `AGENTS.md`、`docs/engineering/coding-and-review.md` 等 5 项 |

#### 阶段 5 测试质量（4 份）

| 文档 ID | 文件 | 版本 | 状态 | 责任人 | 上游/下游数 | 关联工件（节选） |
|---|---|---|---|---|---|---|
| GL-IAM-TST-001 | `docs/testing/test-strategy.md` | 1.0.1 | draft | 测试负责人 | 14/1 | `docs/requirements/functional.md`、`docs/requirements/non-functional.md` 等 12 项 |
| GL-IAM-TST-002 | `docs/testing/test-plan.md` | 1.0.1 | draft | 测试负责人 | 1/1 | `docs/testing/test-strategy.md`、`docs/testing/test-case-matrix.md` 等 9 项 |
| GL-IAM-TST-003 | `docs/testing/test-case-matrix.md` | 1.0.1 | draft | 测试负责人 | 1/1 | `docs/requirements/functional.md`、`docs/requirements/non-functional.md` 等 8 项 |
| GL-IAM-TST-004 | `docs/testing/test-report.md` | 1.0.1 | draft | 测试负责人 | 1/2 | `docs/testing/test-plan.md`、`docs/testing/test-case-matrix.md` 等 6 项 |

#### 阶段 6 部署运维（7 份）

| 文档 ID | 文件 | 版本 | 状态 | 责任人 | 上游/下游数 | 关联工件（节选） |
|---|---|---|---|---|---|---|
| GL-IAM-OPS-001 | `docs/operations/README.md` | 1.0.0 | draft | SRE负责人 | 1/6 | `docs/engineering/document-control.md`、`docs/engineering/document-templates.md` 等 11 项 |
| GL-IAM-OPS-002 | `docs/operations/deployment.md` | 1.0.0 | draft | SRE负责人 | 1/1 | `docs/operations/README.md`、`docs/operations/backup-and-dr.md` 等 17 项 |
| GL-IAM-OPS-003 | `docs/operations/backup-and-dr.md` | 1.0.0 | draft | SRE负责人 | 1/1 | `docs/operations/README.md`、`docs/operations/deployment.md` 等 12 项 |
| GL-IAM-OPS-004 | `docs/operations/monitoring-and-alerting.md` | 1.0.0 | draft | SRE负责人 | 1/1 | `docs/operations/README.md`、`docs/operations/runbook.md` 等 13 项 |
| GL-IAM-OPS-005 | `docs/operations/runbook.md` | 1.0.0 | draft | SRE负责人 | 1/1 | `docs/operations/README.md`、`docs/operations/deployment.md` 等 15 项 |
| GL-IAM-OPS-006 | `docs/operations/rollback.md` | 1.0.0 | draft | SRE负责人 | 1/1 | `docs/operations/README.md`、`docs/operations/deployment.md` 等 13 项 |
| GL-IAM-OPS-007 | `docs/operations/incident-response.md` | 1.0.0 | draft | SRE负责人 | 1/1 | `docs/operations/README.md`、`docs/operations/monitoring-and-alerting.md` 等 11 项 |

#### 阶段 7 发布收尾（4 份）

| 文档 ID | 文件 | 版本 | 状态 | 责任人 | 上游/下游数 | 关联工件（节选） |
|---|---|---|---|---|---|---|
| GL-IAM-REL-001 | `docs/release/release-plan.md` | 1.0.0 | draft | 发布负责人 | 8/1 | `.github/workflows/release.yml`、`.goreleaser.yaml` 等 13 项 |
| GL-IAM-REL-002 | `docs/release/release-record.md` | 1.0.0 | draft | 发布负责人 | 1/1 | `docs/release/release-plan.md`、`docs/operations/deployment.md` 等 7 项 |
| GL-IAM-REL-003 | `docs/release/acceptance-report.md` | 1.0.0 | draft | 发布负责人 | 2/1 | `docs/requirements/README.md`、`docs/requirements/functional.md` 等 11 项 |
| GL-IAM-REL-004 | `docs/release/delivery-validation-report.md` | 1.0.1 | draft | 发布负责人 | 1/0 | `AGENTS.md`、`docs/engineering/ci-cd-and-quality-gates.md` 等 12 项 |

### 3.3 ADR 与关键文档快照

- ADR 共 41 个身份文件：`docs/adr/README.md` 索引 1 份 + ADR-001 至 ADR-040，全部 `status: draft`、`owner: 架构负责人`、`approver: null`。版本 1.0.0 为多数；1.0.1 为 ADR-001/002/011/014/021/023/025/032/039；1.0.2 为 ADR-022。逐篇明细见 9.2。
- 安全威胁模型：ARC-006，1.0.0，责任人安全负责人，含"资产、对手与安全假设""数据流图与信任边界""STRIDE 威胁与控制映射""纵深防御测试与残余风险处置""复评触发条件"五节。
- 部署、回滚与应急：OPS-002（部署）、OPS-003（备份与灾备）、OPS-006（回滚）、OPS-007（应急预案），均为 1.0.0。
- 验收与变更记录：REL-003（验收报告，当前结论"待验收"）、REL-004（交付校验报告，1.0.1）、`CHANGELOG.md`（2026-12-19 已登记三件套与阶段一证据闭环）。
- 模板：ENG-002 提供商业分析、需求与验收、架构与详细设计、数据库设计、开发与测试、部署回滚运维应急、发布与验收七类结构，不含"安全审计子报告"与"重构/迁移方案"专用结构。

## 4. 问题清单

等级定义：P0 阻断（直接误导实施或使门禁失效）、P1 高（影响阶段验收与对外结论）、P2 中（一致性与可读性）、P3 低（表述漂移）。编号 `DOC-REV-*` 仅用于本计划内部跟踪，不写入 `open-items.yaml`。

| 编号 | 等级 | 问题 | 证据 | 影响 | 建议动作 | 责任人 |
|---|---|---|---|---|---|---|
| DOC-REV-01 | P0 | 文档基线未按域重签：95 份 `baseline: b90e114`、ENG-008 为 `b1eec31`，而 `develop` 顶为 `c2bd02f` | `grep -rl '^baseline: b90e114' docs --include=*.md \| wc -l` = 95；`git log -1` = `c2bd02f`；`CHANGELOG.md` 记录 `b90e114` 落后 228 提交；浅克隆下 `git cat-file -e b90e114` 失败 | 无法证明文档结论对应哪次提交，重签缺少可比基线 | 阶段一一次性重签全部受控文档 `baseline`，版本表记"基线重签，无语义变更" | 文档工程师执行、架构负责人批准 |
| DOC-REV-02 | P1 | 追溯不对称：DES-012 声明 `downstream` 含 TST-001、REL-001，但两份文档 `upstream` 未列 DES-012 | `docs/design/refactor/roadmap.md` front matter；`docs/testing/test-strategy.md`、`docs/release/release-plan.md` front matter | 按上游阅读会漏掉重构路线，RTM 只保证"引用存在"不保证双向 | 补 TST-001、REL-001 的 `upstream`，并复核 DES-011 与 GOV-001 的关系 | 文档工程师 |
| DOC-REV-03 | P1 | `DBD-006` 未合入 `develop`：文档实际存在于 `feature/db-persistence-standardization`（`be8bde2`），`develop` 上 0 命中 | `git show be8bde2:docs/database/persistence-standardization.md` 可读，front matter 为 `GL-IAM-DBD-006`；`develop` 的 `docs/database/` 仅 DBD-001 至 DBD-005 | 合入前 B2 无文档锚点；合并冲突集中在数据库导航与 `DES-012` 下游 | 由数据库与持久层分支合并；合入后本计划补登记并与 DES-011 第 2 节对账 | 数据库工程师、文档工程师 |
| DOC-REV-04 | P1 | 新增跨模块决策未进 ADR：querykit 查询构造器、错误码单一生成源、`provider-fields.yaml`、`Branding` 投影仅写在 DES-011 | ADR 编号止于 ADR-040；`docs/architecture/technology-decisions.md` 未收录四项 | 决策缺少不可变记录，后续实现可被反复推翻 | 由架构负责人裁决新增 ADR（可合并为 1 至 4 篇），并更新 ADR 索引与 ARC-009 | 架构负责人 |
| DOC-REV-05 | P1 | 安全文档未覆盖重构新增攻击面：ARC-006、ARC-005 全文 0 处提及 querykit、provider-fields、branding、profile_policy | `grep -rln 'querykit\|provider-fields\|profile_policy\|branding' docs --include=*.md` 命中仅重构三件套与两份生成物；ARC-006"复评触发条件"未列本次重构 | 阶段六四维审计缺少威胁基线，新面（动态标识符、字段注入、品牌 HTML/CSS）无 STRIDE 映射 | 阶段六前重评威胁模型并补复评触发条件；安全架构补新面控制 | 安全负责人、架构负责人 |
| DOC-REV-06 | P1 | 模板缺两类受控文档结构：安全审计子报告、重构/迁移方案 | `docs/engineering/document-templates.md` 章节清单仅七类 | DES-012 第 7 节要求四份独立审计报告，但无统一结构，报告质量不可比 | 在 ENG-002 增补两类模板与必备要素，再据此新建报告 | 架构负责人、安全负责人 |
| DOC-REV-07 | P2 | DES-010 债务表列错位：表头 6 列，D3 至 D9、D12 至 D14 行仅 5 个单元格 | 逐行单元格计数：L190-204，异常行 192-198、201-203 | 渲染后"状态"列丢失，已修复项与未修复项混淆 | 补齐空状态单元格或调整表头；改动需架构负责人确认 | 架构负责人 |
| DOC-REV-08 | P2 | 文档数量口径混用：DES-011 称"129 份受控文档"，实际 132 个 Markdown 文件、58 份受控；CHANGELOG 记"36 份受控文档"，DES-010 记"37 份文档""40 份文档" | 见 3.1 分层计数；`docs/design/refactor/blueprint.md` 第 10 节；`CHANGELOG.md` 2026-12-19 两条 | 同一集合出现四种数字，读者无法判断口径 | 统一为"受控文档 N 份（门禁口径）+ ADR M 篇 + 生成物 K 份"表述，并注明统计时点 | 文档工程师 |
| DOC-REV-09 | P2 | 测试、运维、发布文档停留在重构前结论：TST-001 至 TST-004、OPS-002/003/005/006/007、REL-001 至 REL-004 均为 `b90e114`，未含覆盖率 60/80、`migrate plan/verify`、Provider 双写回退窗口、四维自检 | 各文档 front matter；DES-012 第 5 至 8 节要求 | 阶段五至七验收时文档与实际门禁不一致 | 按阶段五、六、七分别重签，不提前写入未发生的结论 | 测试负责人、SRE、发布负责人 |
| DOC-REV-10 | P2 | 域设计未登记重构触达点：DES-002 至 DES-009 无"本次重构影响"小节，按域阅读会漏掉 DES-011 的第 6、7、8 节 | `grep` 结果显示四项新构件仅出现在重构三件套 | 设计与实施脱节，评审时需跨文件拼接 | 在受影响域设计（DES-002/007/009 优先）增加指向 DES-011 对应小节的引用，不复制方案正文 | 各域技术负责人 |
| DOC-REV-11 | P2 | 数据库文档未含阶段二目标态：DBD-004/005 描述现状 32 个迁移版本与仓储实现，未含扩展-收缩三段式与迁移预演 | `docs/database/physical-model.md`、`docs/database/persistence-portability.md` 当前表述 | 阶段二完成后文档即过期 | 等阶段二实现落地后重签，禁止提前写成已实现 | DBA/架构 |
| DOC-REV-12 | P1 | `DBD-006` 自身版本号不一致：front matter 为 1.1.0，版本表最新行为 1.2.0 | `git show be8bde2:docs/database/persistence-standardization.md` 第 4 行与第 8 节版本表 | 违反 document-control"version 与版本表当前行一致"；该分支未跑本仓库文档门禁 | 报告全栈工程师修正；本计划不代改他人分支文件 | 全栈工程师 |
| DOC-REV-13 | P2 | 分支间结构数字不一致：DBD-006 记 326 索引、V33，DES-010 记 258 索引、V32 | DBD-006 第 2 节；DES-010 第 4 节 | 合入后 DES-010/011/012 的规模数字必然过期 | 合入后按 B0 统一重签；本轮只报告不改数字 | 文档工程师、架构负责人 |

### 4.1 已排除的候选问题

| 候选 | 排除理由 |
|---|---|
| `.trae/documents/sdlc-evidence/*` 断链（历史 39 个问题、7 处断链） | `develop` 的 `814f508` 已移除未入库引用；本次实测 `check-doc-links.py` 445 链接 0 断链 |
| `docs/design/frontend/registry.md` 缺 `doc_id` | 生成物，头部已声明禁止手改，门禁按生成物排除 |
| NCI 相关 `internal/app/networkidentity/`、`internal/infra/identity/ncidas/` 路径不存在 | AC 正文明确标注为规划态"未来路径"，与 AGENTS.md 的 NCI 禁行边界一致 |
| 设计文档中的新增路径（querykit、`branding.ts`、`provider-fields.yaml` 等）不存在 | DES-011 明确标注为"新增"，属目标设计而非失效引用 |
| `approver` 全为 `null` | 文档治理要求真实评审后才能填写，仓库无人员任命信息，不虚构签署 |

## 5. 逐篇审查与重签计划

### 5.1 批次与优先级

| 批次 | 主题 | 优先级 | 状态 | 依赖 | 出口条件 |
|---|---|---|---|---|---|
| B0 | 基线重签（全部受控文档 + ADR） | P0 | 暂缓，待代码冻结提交 | 完整历史仓库（`git fetch --unshallow`）；代码冻结 | 每份 `baseline` 可在仓库解析，版本表记录重签 |
| B1 | 追溯对称与口径统一 | P1 | 本轮完成，待评审 | 无 | DOC-REV-02/07/08 关闭，RTM 零差异 |
| B2 | 数据库与持久层承接文档 | P1 | 准备中：DBD-006 待合并 | 阶段二方案定稿、DBD-006 合入 | DOC-REV-03/11/13 关闭，DBD-006 通过本仓库门禁 |
| B3 | 架构决策与安全文档 | P1 | 草案完成：清单待架构师裁决 | 架构口径（粒度、范围、目录） | DOC-REV-04/05/06 关闭 |
| B4 | 测试、运维、发布重签 | P2 | 未启动 | 阶段五、六、七 | DOC-REV-09 关闭，结论与实际命令一致 |
| B5 | 域设计与需求补注 | P2 | 未启动 | 阶段三、四 | DOC-REV-10 关闭，引用可解析 |
批次不改变 DES-012 的阶段顺序；B3 的 ADR 裁决必须早于阶段三代码合入，B4 不得早于对应阶段完成。

### 5.2 受控文档逐篇计划

门禁代号见 7.1。所有行都包含 B0 的基线重签动作，表中"审查重点"只列 B0 之外的内容工作；无内容工作的文档标"仅基线重签"。

| 文档 | 优先级 | 依赖阶段 | 审查重点 | 验收标准 | 门禁 | 责任人 |
|---|---|---|---|---|---|---|
| GOV-001 `docs/README.md` | P0 | 阶段一 | 导航补入 DES-013 与后续安全审计报告；七阶段表链接与角色导航复核 | 新增文档可从导航两跳内到达；链接零断链 | G1 G2 G3 | 架构负责人 |
| GOV-002 `docs/registries/README.md` | P2 | 阶段一 | 注册表份数与生成物边界叙述 | 份数与 `contracts/registries/*.yaml` 实计一致 | G1 G2 G8 | 架构负责人 |
| BIZ-001 `docs/business/business-case.md` | P3 | 阶段一 | 仅基线重签；确认重构不改变商业范围表述 | 无新增范围承诺 | G1 G2 | 产品负责人 |
| BIZ-002 `docs/business/stakeholders-scope.md` | P3 | 阶段一 | 仅基线重签；RACI 与文档责任人一致 | 角色名与各文档 `owner` 不冲突 | G1 G2 | 产品负责人 |
| REQ-001 `docs/requirements/README.md` | P2 | 阶段一 | 编号治理与 DESIGN 映射说明 | 与 RTM 的 REQ 280 条一致 | G1 G2 G3 G6 | 产品负责人、测试负责人 |
| REQ-002 `docs/requirements/functional.md` | P1 | 阶段四 | 核对 PROV、USER、AUTH、FE 族是否覆盖 DES-011 第 6、7、8 节判据 | 每项专项验收点有需求编号或明确"无需新增"结论 | G1 G2 G3 G6 | 产品负责人 |
| REQ-003 `docs/requirements/non-functional.md` | P1 | 阶段五 | 覆盖率 60%、operation 覆盖 80%、可视化报告是否作为非功能指标登记 | 指标可度量且与 CI 门禁同名 | G1 G2 G6 | 产品负责人、测试负责人 |
| REQ-004 `docs/requirements/data.md` | P2 | 阶段二 | 数据所有权、生命周期与 DBD 一致 | 无与 DBD-003 冲突的生命周期表述 | G1 G2 G3 | 产品负责人、DBA |
| REQ-005 `docs/acceptance-criteria.md` | P1 | 阶段四 | 230 条 AC 是否覆盖 Provider 统一入口、资料同步、品牌统一 | 新增专项有 AC 或登记复用既有 AC | G1 G2 G6 | 测试负责人 |
| ARC-001 `docs/architecture/README.md` | P2 | 阶段一 | 导航与事实源表复核 | 链接与事实源路径全部存在 | G1 G2 G4 | 架构负责人 |
| ARC-002 `docs/architecture/system-overview.md` | P2 | 阶段一 | 技术基线（Go、pnpm 12.29、Ant Design 6）与实测一致 | 版本声明与 `go.mod`、`web/package.json` 一致 | G1 G2 G5 | 架构负责人 |
| ARC-003 `docs/architecture/runtime-and-modules.md` | P1 | 阶段二 | querykit 落位与模块地图、worker 清单 | 新增包位置与 DES-011 第 1 节一致 | G1 G2 G4 | 架构负责人 |
| ARC-004 `docs/architecture/data-flow-and-integration.md` | P1 | 阶段二 | 统一写入路径后的写读路径与事务边界 | 写路径图与实现一致，无第二套写入描述 | G1 G2 G4 | 架构负责人 |
| ARC-005 `docs/architecture/security-architecture.md` | P1 | 阶段六 | 新增信任边界：字段注册表、品牌投影、动态标识符 | 每个新面有控制与拒绝路径 | G1 G2 G4 | 架构负责人、安全负责人 |
| ARC-006 `docs/architecture/threat-model.md` | P0 | 阶段六 | 补 STRIDE 新面与复评触发条件（统一写入、品牌投影、查询构造器） | 复评记录含日期、基线、新增数据流、残余风险 | G1 G2 G4 | 安全负责人 |
| ARC-007 `docs/architecture/observability.md` | P2 | 阶段五 | 覆盖率与其他质量产物是否纳入观测/报告链路 | 产物上传与告警口径可执行 | G1 G2 | 架构负责人 |
| ARC-008 `docs/architecture/resilience-and-multi-region.md` | P2 | 阶段四 | Provider 双写窗口的回退与降级描述 | 有开关与差异日志的架构位点 | G1 G2 | 架构负责人 |
| ARC-009 `docs/architecture/technology-decisions.md` | P1 | 阶段三 | ADR 索引补入新决策 | 索引与 `docs/adr/` 实际文件一一对应 | G1 G2 G3 | 架构负责人 |
| DBD-001 `docs/database/README.md` | P1 | 阶段二 | 导航补入 DBD-006；方言能力边界 | 新增文档可从导航到达 | G1 G2 | DBA/架构 |
| DBD-002 `docs/database/conceptual-model.md` | P2 | 阶段一 | 仅基线重签；实体与租户所有权复核 | 与 DBD-003 不冲突 | G1 G2 | DBA/架构 |
| DBD-003 `docs/database/logical-model.md` | P2 | 阶段一 | 仅基线重签；不变量与生命周期复核 | 与 `contracts/schema` 一致 | G1 G2 | DBA/架构 |
| DBD-004 `docs/database/physical-model.md` | P1 | 阶段二 | 迁移预演、扩展-收缩三段式、索引与外键治理规则 | 与 `check-migrations.sh` 输出一致，未实现项标未验证 | G1 G2 | DBA/架构 |
| DBD-005 `docs/database/persistence-portability.md` | P1 | 阶段二 | 仓储契约、querykit 与方言边界、MySQL 能力边界 | 与 DES-011 第 2 节一致；`OPEN-API-105/106` 引用有效 | G1 G2 G3 | DBA/架构 |
| DES-001 `docs/design/README.md` | P0 | 阶段一 | 文档地图补入 DES-013；锚点规则与扫描根说明 | 12 份设计文档全部入表，锚点唯一 | G1 G2 G4 | 架构负责人 |
| DES-002 `docs/design/iam/core.md` | P1 | 阶段四 | Provider 统一写入、`profile_policy` 对 IAM 核心的影响 | 新增引用指向 DES-011 对应小节 | G1 G2 G4 | IAM 技术负责人 |
| DES-003 `docs/design/auth/authentication.md` | P2 | 阶段四 | 自助资料写入与登录交互对认证域的影响 | 与 DES-011 第 7、8 节一致 | G1 G2 G4 | 认证技术负责人 |
| DES-004 `docs/design/protocol/protocols.md` | P2 | 阶段三 | 错误码单一源对 OAuth/SCIM 错误写出器的影响 | 四个协议面写出器映射与实现一致 | G1 G2 G4 | 协议技术负责人 |
| DES-005 `docs/design/commerce/commerce.md` | P3 | 阶段一 | 仅基线重签 | 无语义变更 | G1 G2 | 商业技术负责人 |
| DES-006 `docs/design/ai-gateway/ai-gateway.md` | P3 | 阶段一 | 仅基线重签 | 无语义变更 | G1 G2 | AI 网关技术负责人 |
| DES-007 `docs/design/infrastructure/platform.md` | P1 | 阶段二 | querykit 与错误码生成器对平台层的改动 | 新增构件定位与依赖方向一致 | G1 G2 G4 | 平台技术负责人 |
| DES-008 `docs/design/governance/identity-governance.md` | P3 | 阶段一 | 仅基线重签 | 无语义变更 | G1 G2 | 治理技术负责人 |
| DES-009 `docs/design/frontend/console.md` | P1 | 阶段四 | `provider-fields` 驱动表单、`Branding` 投影、共享资料表单 | 交互与状态规范可对照验收 | G1 G2 G4 | 前端技术负责人 |
| DES-010 `docs/design/refactor/static-baseline.md` | P0 | 阶段一 | 债务表列错位（DOC-REV-07）、基线可达性表述（D11） | 表格每行列数一致；基线状态描述与实测一致 | G1 G2 G5 | 架构负责人 |
| DES-011 `docs/design/refactor/blueprint.md` | P0 | 阶段一 | 文档数量口径（DOC-REV-08）、第 10 节待落地项与 DES-013 互引 | 数量口径唯一；与 DES-013 互相引用 | G1 G2 G3 | 架构负责人 |
| DES-012 `docs/design/refactor/roadmap.md` | P0 | 阶段一 | 下游文档 `upstream` 对称（DOC-REV-02）、阶段一完成度表述 | 下游文档均回指 DES-012；完成项有证据 | G1 G2 G3 | 架构负责人 |
| ENG-001 `docs/engineering/document-control.md` | P1 | 阶段一 | 新增文档类型（计划、审计子报告）的编号与归属规则 | 新类型有阶段前缀与责任角色 | G1 G2 | 架构负责人 |
| ENG-002 `docs/engineering/document-templates.md` | P0 | 阶段六 | 补安全审计子报告与重构/迁移方案模板 | 两类模板含范围、方法、发现、证据、结论、整改 | G1 G2 | 架构负责人 |
| ENG-003 `docs/engineering/development-environment.md` | P2 | 阶段一 | pnpm 12.29.0、Go 1.27 与构建命令 | 命令可复现，版本与声明一致 | G1 G2 G5 | 研发负责人 |
| ENG-004 `docs/engineering/configuration-management.md` | P2 | 阶段一 | 环境变量语义与 `env.yaml` 一致 | 引用注册表而非复制全量 | G1 G2 G8 | 研发负责人 |
| ENG-005 `docs/engineering/coding-and-review.md` | P1 | 阶段三 | 数据访问规则（querykit）、错误码来源、类型安全允许清单 | 规则与新增门禁同名可执行 | G1 G2 | 研发负责人 |
| ENG-006 `docs/engineering/ci-cd-and-quality-gates.md` | P1 | 阶段五 | 覆盖率 60%、operation 覆盖 80%、产物上传与失败阻断 | 与 `.github/workflows/ci.yml` 实际一致 | G1 G2 | 研发负责人 |
| ENG-007 `docs/GuliangIAM-开发规范.md` | P2 | 阶段三 | 第 3、4 章与新数据访问/错误码规则同步 | 与 AGENTS.md 不冲突 | G1 G2 G5 | 研发负责人 |
| ENG-008 `docs/engineering/review-playbook.md` | P2 | 阶段一 | 前端 D1 至 D7 清单纳入新构件审查项 | 清单覆盖 Provider 表单与品牌投影 | G1 G2 | 架构负责人、测试负责人 |
| TST-001 `docs/testing/test-strategy.md` | P1 | 阶段五 | 分层策略含 operation 级覆盖与覆盖率分域阈值 | 与 DES-012 第 6 节判据一致 | G1 G2 G3 G6 | 测试负责人 |
| TST-002 `docs/testing/test-plan.md` | P1 | 阶段五 | 环境、隔离库、串行执行与出口准则 | 命令与脚本实参一致 | G1 G2 G6 | 测试负责人 |
| TST-003 `docs/testing/test-case-matrix.md` | P2 | 阶段五 | 新增专项用例（Provider 四类、双路径资料、品牌视口） | 每条 AC 有用例或登记缺口 | G1 G2 G6 | 测试负责人 |
| TST-004 `docs/testing/test-report.md` | P1 | 阶段五 | 执行记录、覆盖率、未验证边界 | 结果与当次命令输出一致，未执行项标未验证 | G1 G2 G6 | 测试负责人 |
| OPS-001 `docs/operations/README.md` | P2 | 阶段一 | 导航与责任角色 | 链接零断链 | G1 G2 | SRE负责人 |
| OPS-002 `docs/operations/deployment.md` | P1 | 阶段二 | `migrate plan/verify`、迁移顺序与观察窗口 | 命令真实存在且步骤可执行 | G1 G2 | SRE负责人 |
| OPS-003 `docs/operations/backup-and-dr.md` | P2 | 阶段一 | 备份加密与恢复演练口径 | 与 `contracts/registries/dr.yaml` 一致 | G1 G2 | SRE负责人 |
| OPS-004 `docs/operations/monitoring-and-alerting.md` | P2 | 阶段一 | 告警与 SLO 注册表一致 | 指标名与 `slo.yaml` 一致 | G1 G2 | SRE负责人 |
| OPS-005 `docs/operations/runbook.md` | P1 | 阶段二 | 新增故障模式（迁移预演失败、查询构造器白名单拒绝） | 每条有检测、处置、升级 | G1 G2 | SRE负责人 |
| OPS-006 `docs/operations/rollback.md` | P1 | 阶段二 | 数据库回滚与 Provider 双写回退顺序 | 应用/配置/库/密钥/前端五类回滚齐全 | G1 G2 | SRE负责人 |
| OPS-007 `docs/operations/incident-response.md` | P2 | 阶段一 | 分级与证据保全 | 与 REL-003 验收口径不冲突 | G1 G2 | SRE负责人 |
| REL-001 `docs/release/release-plan.md` | P1 | 阶段七 | 发布范围、Go/No-Go 与观察窗口 | 含四维自检与遗留风险 | G1 G2 G3 | 发布负责人 |
| REL-002 `docs/release/release-record.md` | P2 | 阶段七 | 版本、审批、发布结果 | 与实际发布一致 | G1 G2 | 发布负责人 |
| REL-003 `docs/release/acceptance-report.md` | P1 | 阶段六、七 | 验收结论只使用四种状态，证据分级 | 每条结论有命令或报告指向 | G1 G2 G6 | 发布负责人 |
| REL-004 `docs/release/delivery-validation-report.md` | P1 | 阶段七 | 交付清单与仓库文件一一对应 | 文档清单含 DES-013 与新增审计报告 | G1 G2 G3 | 发布负责人 |

### 5.3 ADR 逐篇计划

41 个 ADR 身份文件统一执行两项动作：`baseline` 重签；决策状态（Current/Target/Open）与正文一致性复核。内容复核范围按本次重构触达面收敛为下表，其余 ADR 仅做基线重签与链接检查。

| ADR | 复核点 | 依赖 | 责任人 |
|---|---|---|---|
| ADR-001、ADR-002、ADR-006、ADR-012、ADR-022 | 被 DES-011 引为"不可变更承诺"，确认表述未被重构改写 | 阶段一 | 架构负责人 |
| ADR-022 | 声明式 Schema 与扩展-收缩三段式、迁移预演是否需补充决策 | 阶段二 | 架构负责人、DBA |
| ADR-023 | 方言边界与 querykit 只产 PostgreSQL 片段的约束 | 阶段二 | 架构负责人 |
| ADR-036 | Scope-aware RLS 与统一写入路径的交互 | 阶段二 | 架构负责人、安全负责人 |
| ADR-037 | Provider 双轨边界与"单一写入路径"是否冲突，需要明确裁决 | 阶段四 | 架构负责人 |
| ADR-039 | 三上下文边界与新增横切构件落位 | 阶段三 | 架构负责人 |
| ADR 索引（`docs/adr/README.md`） | 新增 ADR 后更新索引与批次记录 | 阶段三 | 架构负责人 |
| 其余 32 篇 | 仅基线重签与链接检查 | 阶段一 | 架构负责人 |

### 5.4 ADR 清单草案（待架构师裁决，不定稿）

原则：只登记候选决策与影响面，不预分配编号、不写决策结论；粒度、范围与目录由架构负责人口径决定。

| 候选 | 决策对象 | 触发来源 | 与既有 ADR 的关系 | 不裁决的后果 |
|---|---|---|---|---|
| C1 | querykit 查询构造器：标识符白名单、谓词单一来源、批量写入 | DES-011 第 1、2 节 | 补充 ADR-006（无 ORM）与 ADR-023（方言边界） | 动态 SQL 白名单与批量写入无不可变约束 |
| C2 | 错误码单一生成源：注册表生成 Go 与前端常量 | DES-011 第 4 节 | 与 ADR-012（OpenAPI 为契约源）同族 | 错误码继续人工同步 |
| C3 | Provider 字段能力注册表驱动创建与校验 | DES-011 第 6 节 | 与 ADR-037（Provider 双轨）边界交叉，需一并裁决 | 三套详情页与三套校验继续并存 |
| C4 | 品牌投影单一描述符：登录、注册、定制预览共用 | DES-011 第 8 节 | 无对应既有 ADR | 三处各自解析应用 UI 配置 |

待架构师口径（占位）：

1. 粒度：C1 至 C4 合并为 1 篇"重构横切构件"决策，还是拆分 4 篇？
2. 编号：若新增，是否从 ADR-041 起连续分配；本计划不预占编号。
3. 威胁模型复评范围：只覆盖 C1、C3、C4 新增面，还是全量 STRIDE 重跑？
4. 安全审计报告受控目录与四份子报告命名。
以上四项未定前，B3 不进入编辑阶段。

## 6. 依赖阶段与重签时序

### 6.1 必须等待代码或数据库阶段完成后才能重签

| 阶段完成物 | 可重签文档 | 原因 |
|---|---|---|
| 阶段二 持久层试点与 `migrate plan/verify` 落地 | DBD-004、DBD-005、DBD-006、ARC-003、ARC-004、DES-007、OPS-002、OPS-005、OPS-006、ADR-022、ADR-023、ADR-036 | 目标态尚无实现证据，提前重签等于把目标写成事实 |
| 阶段三 错误码生成与类型安全改造 | ENG-005、ENG-007、DES-004、ARC-009、新增 ADR | 错误码来源与类型允许清单以生成物为准 |
| 阶段四 Provider 统一入口、资料同步、品牌投影 | DES-002、DES-003、DES-009、REQ-002、REQ-005、ARC-008、ADR-037 | 需端到端用例与双写窗口证据 |
| 阶段五 覆盖率与 CI 产物 | TST-001、TST-002、TST-003、TST-004、ENG-006、ARC-007、REQ-003 | 覆盖率与 operation 覆盖必须以真实报告为证 |
| 阶段六 四维安全审计 | ARC-005、ARC-006、ENG-002、REL-003、新增审计子报告 | 审计结论依赖稳定实现与独立报告 |
| 阶段七 四维自检 | REL-001、REL-002、REL-003、REL-004、GOV-001、DES-010、DES-011、DES-012 | 验收结论必须收敛到最终事实 |

### 6.2 可立即执行（不依赖代码变化）

已执行：B1 追溯与口径、DOC-REV-07 表格修复、B3 ADR 清单草案（见第 10 节）。暂缓：B0 基线重签（待代码冻结提交）、GOV-001 与 DES-001 的导航补入（等 B3 编号口径，避免二次改导航）。上述动作只改文档元数据与引用，不改结论语义。

## 7. 门禁命令与判定口径

### 7.1 门禁代号

| 代号 | 命令 | 适用 |
|---|---|---|
| G1 | `python3 scripts/check_sdlc_docs.py --root docs` | 全部受控文档 |
| G2 | `python3 scripts/check-doc-links.py` | 全部文档 |
| G3 | `python3 scripts/gen_traceability.py --check` | 涉及需求、设计、AC、OPEN 引用 |
| G4 | `python3 scripts/check-doc-anchors.py` | 涉及章节引用与设计锚点 |
| G5 | `bash scripts/check-doc-facts.sh` | 涉及版本号、历史数字 |
| G6 | `python3 scripts/check-ac-traceability.py` | 需求与 AC |
| G7 | `python3 scripts/check-doc-redlines.py` | 全部文档 |
| G8 | `python3 scripts/check-registry-sync.py --strict` | 涉及注册表叙述 |
| G9 | `bash scripts/verify-docs.sh` | 阶段收口全量（需 `SQL_CHECK_DSN` 与 `RUN_CODE_CHECKS=1`） |
| G10 | `git cat-file -e <baseline>^{commit}` | 基线可达性复核（本计划引入，非仓库门禁） |

### 7.2 判定口径

1. B0 出口：G1、G2、G7 全绿；每份受控文档 G10 通过；版本表含新版本行且 `baseline` 已更新。
2. B1 出口：G1、G2、G3 全绿；上游与下游互指一致；DOC-REV-08 的数量表述在同一批内唯一。
3. B2 至 B5 出口：对应批次涉及的门禁全绿，且新增结论附命令与退出码；不可复现的结论标"未验证"。
4. 任一阶段收口：G9 通过，或明确记录未通过项与阻塞原因；不得以调整阈值或基线的方式达成绿色。
5. 本计划不新增门禁脚本；若需把 G10 固化为门禁，须单独立项并同步 `CHANGELOG.md`。

## 8. 风险与待确认项

### 8.1 风险

| 风险 | 影响 | 缓解 |
|---|---|---|
| 与全栈工程师并行改同一批文件 | 冲突与覆盖 | 文档工程师只改 `docs/**`；代码与 Schema 不动；每批只 stage 明确文件 |
| 基线重签被理解为"内容已复核" | 虚假合规 | 重签批次在版本表明确写"仅基线，无语义变更"，内容复核单独批次 |
| 一次改 96 份 front matter | 大 diff 难以评审 | 按阶段分批提交，每批附门禁输出 |
| 提前按目标态重写文档 | 把规划写成事实 | 6.1 的依赖表作为硬约束，未落地内容只写"目标设计" |
| 浅克隆导致基线与历史无法比对 | 结论不可复验 | 重签前在完整历史仓库执行 `git fetch --unshallow` 并记录比对结果 |

### 8.2 待确认项

| 项 | 需要谁裁决 | 影响 |
|---|---|---|
| `DBD-006` 合入 `develop` 的时点与方式 | 数据库工程师、全栈工程师 | 决定 B2 启动；本计划不复制其正文、不新建编号 |
| 新增 ADR 的粒度与编号 | 架构负责人 | 决定 B3 的文档数量与索引结构 |
| 威胁模型复评范围 | 架构负责人、安全负责人 | 决定 ARC-006 重评是全量还是增量 |
| 安全审计子报告受控目录与命名 | 架构负责人 | 决定 ENG-002 模板与 REL-004 清单 |
| 文档基线统一到哪个代码冻结提交 | 架构负责人、发布负责人 | 决定 B0 执行时点；过早重签会再次落后 |
| 阶段二至七的启动时间 | 团队助理 | 本计划不排期，只给出依赖与出口条件 |

## 9. 附录

### 9.1 复验命令

```bash
# 文档总量与身份分层
find docs -name '*.md' | wc -l
find docs -name '*.md' | grep -v '/generated/' | wc -l
grep -rl '^doc_id:' docs --include='*.md' | wc -l
python3 scripts/check_sdlc_docs.py --root docs

# 基线分布
grep -rl '^baseline: b90e114' docs --include='*.md' | wc -l
grep -rl '^baseline: b1eec31' docs --include='*.md' | wc -l
grep -rl '^baseline: 9b93dda' docs --include='*.md' | wc -l
git cat-file -e b90e114^{commit}

# 结构规模（Python + PyYAML）
python3 - <<'PY'
import glob, yaml
cols = idx = fk = chk = tables = 0
for f in glob.glob('contracts/schema/*.yaml'):
    for d in yaml.safe_load_all(open(f, encoding='utf-8')):
        if isinstance(d, dict):
            ts = d.get('tables') if isinstance(d.get('tables'), list) else ([d] if 'table_name' in d else [])
        elif isinstance(d, list):
            ts = [x for x in d if isinstance(x, dict)]
        else:
            ts = []
        for t in ts:
            if 'table_name' not in t:
                continue
            tables += 1
            cols += len(t.get('columns', []))
            idx += len(t.get('indexes') or [])
            fk += len(t.get('fk_constraints') or [])
            chk += sum(1 for c in (t.get('constraints') or []) if isinstance(c, dict) and c.get('type') == 'check')
print('tables', tables, 'cols', cols, 'indexes', idx, 'fks', fk, 'checks', chk)
PY

# 接口规模
grep -c operationId openapi/openapi.yaml

# 追溯与链接
python3 scripts/gen_traceability.py --check
python3 scripts/check-doc-links.py
python3 scripts/check-ac-traceability.py
```

### 9.2 ADR 身份清单

ADR 共 41 个身份文件：`docs/adr/README.md` 索引 1 份，加编号 001 至 040 的决策 40 篇。五类属性完全一致，逐篇不重复记录：

| 字段 | 取值 |
|---|---|
| 状态 | 全部 `draft`，`approver: null`；决策状态另以正文 Current/Target/Open 标记，不用文档状态替代 |
| 责任人 | 全部"架构负责人" |
| 版本 | 默认 1.0.0；1.0.1 为 ADR-001/002/011/014/021/023/025/032/039；1.0.2 为 ADR-022 |
| 关联工件 | 每篇 5 至 8 项代码入口与注册表，完整清单见各文件 front matter 的 `related` |
| 编号 | 连续 001 至 040，无空缺、无复用、无跨阶段前缀混用 |

内容复核目标见 5.3；未列入 5.3 的 ADR 只执行基线重签与链接检查。
