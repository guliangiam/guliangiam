---
doc_id: GL-IAM-SEC-000
title: 安全审计导航与判定口径
version: 1.11.1
status: draft
owner: 安全负责人
approver: null
baseline: e62079af
upstream:
- GL-IAM-GOV-001
- GL-IAM-ARC-005
- GL-IAM-ARC-006
downstream:
- GL-IAM-SEC-001
- GL-IAM-SEC-002
- GL-IAM-SEC-003
- GL-IAM-SEC-004
- GL-IAM-SEC-005
- GL-IAM-SEC-006
- GL-IAM-SEC-007
related:
- docs/architecture/threat-model.md
- docs/architecture/security-architecture.md
- docs/design/refactor/blueprint.md
- docs/release/acceptance-report.md
- contracts/registries/open-items.yaml
- contracts/registries/security-readiness.yaml
- scripts/check-doc-reciprocity.py
classification: internal
---

# 安全审计导航与判定口径

| 版本 | 日期 | 编制/修改角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.11.1 | 2026-12-24 | 文档工程师 | 按 J-05 补记外部 SHA `8df1442` 与仓内提交 `bcceaaa7`/`cadcdca8` 的映射边界；SEC-005/006/007 与既有审计结论不变 | 待评审（07c 仅授权整改，非批准） |
| 1.0.0 | 2026-12-19 | 安全负责人 | 建立安全审计阶段码、四份子报告的受控目录、证据等级与结论口径 | 待评审 |
| 1.1.0 | 2026-12-20 | 安全负责人（文档工程师代笔） | 按冻结基线 `F=e62079af` 汇总四份子报告结论与未验证边界 | 待评审 |
| 1.2.0 | 2026-12-20 | 安全负责人（文档工程师代笔） | 补入 E2E 首轮 F1–F5 与 3.97% operation 覆盖，更新 SEC-003/004 结论 | 待评审 |
| 1.3.0 | 2026-12-20 | 安全负责人（文档工程师代笔） | 登记修复 HEAD `5146e76b`：F1–F5/11 处 422/生成物已修；复验前结论仍不通过 | 待评审 |
| 1.4.0 | 2026-12-20 | 安全负责人（文档工程师代笔） | E2E 42/42、Playwright 24/24、F1 DB 复验 PASS，F1–F5 关闭；新增 F6 与 F1 残留 | 待评审 |
| 1.5.0 | 2026-12-20 | 安全负责人（文档工程师代笔） | F6 已在 `48579fea` 修复待 E2E/DB 复验；F1 残留关闭；新增 `OPEN-API-126` 数据清理；结论仍不通过 | 待评审 |
| 1.6.0 | 2026-12-20 | 安全负责人（文档工程师代笔） | `48579fea` E2E 43/43、Playwright 24/24：F6 关闭；`OPEN-API-126` 仍待 DB 数据清理；覆盖 4.23%；结论仍不通过 | 待评审 |
| 1.7.0 | 2026-12-20 | 安全负责人（文档工程师代笔） | F6 DB 双层复验 PASS（旧版 `p\|p\|f6probe\|users\|read`→false，新版 `p\|f6probe\|built-in\|users\|read`→true）；`OPEN-API-126` ①–④ 已执行但 ④ 缺脚本、`shifted_ptype` 无指标，保持 open；结论仍不通过 | 待评审 |
| 1.8.0 | 2026-12-20 | 安全负责人（文档工程师代笔） | `OPEN-API-126` ④ 脚本已交付（只读默认、`--repair` 三重约束、`--restore-from`、库名守卫；15 单测 + 真实 PG），待合并；④ 证据按 A+B 归档，g 行用 `pType:"g"`；结论仍不通过 | 待评审 |
| 1.9.0 | 2026-12-20 | 安全负责人（文档工程师代笔） | `e7333a0a` 合入 ④ 脚本（17 单测、CI/`verify-docs`/Makefile 接线）、`shifted_ptype` 指标 PG/MySQL、g 行 `pType:"g"`；缺口收窄为各部署环境只读核查归档；结论仍不通过 | 待评审 |
| 1.10.0 | 2026-12-20 | 安全负责人（文档工程师代笔） | `OPEN-API-126` 按 A+B+C+D 在 `e7333a0a` 真实库闭环并置 `closed: true`，DBD-006 新增 DBP-17；结论仍不通过（备份恢复/Redis/多方言/扫描/覆盖） | 待评审 |
| 1.11.0 | 2026-12-24 | 安全负责人（文档工程师代笔） | 新增 SEC-005/006/007 三篇专项受控规格导航（身份绑定生命周期、撤权传播矩阵、合规表述基线）及 REL-005 验收台账互链；既有审计结论与口径不变，新文档均为 draft、approver 留空 | 待评审 |

## 1. 阶段码与目录

安全审计使用独立的阶段码 `GL-IAM-SEC`，与七阶段文档并列但不并入发布收尾阶段：审计结论既服务于阶段六整改，也被发布收尾阶段引用。文件布局固定为：

```
docs/security/
├── README.md                          # SEC-000 导航与判定口径
├── binding-lifecycle-security-spec.md # SEC-005 身份绑定生命周期安全规格
├── revocation-propagation-matrix.md   # SEC-006 撤权传播矩阵
├── compliance-claims-baseline.md      # SEC-007 合规表述基线
└── audits/
    ├── code.md             # SEC-001 代码安全
    ├── information.md      # SEC-002 信息安全
    ├── functional.md       # SEC-003 功能安全
    └── data.md             # SEC-004 数据安全
```

四份子报告各自独立结论，不允许合并为一份"总体安全良好"。`docs/security/` 只放受控审计文档，过程证据与原始扫描输出仍写入 `.trae/documents/` 或被版本管理接纳的证据目录，不写进本目录。

## 2. 审计维度与判据

| 编号 | 维度 | 检查对象 | 通过判据 |
|---|---|---|---|
| SEC-001 | 代码安全 | 编码规范、依赖风险、注入、入参边界、动态 SQL 白名单 | 高危 0；中危 0 或全部有处置记录；入参边界在 transport 层全覆盖 |
| SEC-002 | 信息安全 | 敏感信息存储与传输、细粒度权限、认证与会话、凭据脱敏 | 无明文凭据落库；越权路径全部拒绝；会话撤销可验证 |
| SEC-003 | 功能安全 | 异常处理、降级、故障恢复、边界兼容、迁移回滚 | 每类异常有确定响应；降级有开关与告警；故障恢复有演练记录 |
| SEC-004 | 数据安全 | 采集、存储、传输、销毁、合规、保留策略 | 每个 PII 字段有密级与保留期；删除请求链路可执行可审计 |

判据来源为 [重构设计方案](../design/refactor/blueprint.md) 第 9 节与 [威胁模型](../architecture/threat-model.md) 的 STRIDE 映射；两处冲突时以威胁模型的资产与信任边界为准，并登记差异。

## 3. 证据等级

沿用全链路审查手册的 L1–L6 分级：L1 静态阅读、L2 契约/注册表声明、L3 自动化门禁、L4 单元或集成测试、L5 真实环境联调、L6 生产类环境与外部渠道验证。每条结论必须标注证据等级与定位（文件、路由、表或命令）；无法取得 L6 的项目写"未验证"，不得写"通过"。

## 4. 结论口径

| 结论 | 使用条件 |
|---|---|
| 通过 | 判据全部满足，且证据等级满足该维度要求 |
| 有条件通过 | 判据满足但存在已批准的风险接受项，接受人、期限与复验条件明确 |
| 不通过 | 存在未处置的高危或中危项 |
| 待审计 | 尚未执行审计；本文件与四份子报告创建时的默认状态 |

结论不替代验收签署：安全结论、自动化门禁通过、真实环境验证与责任人签署是四种独立状态。

## 5. 与发布收尾的关系

发布验收报告引用本目录四份子报告的结论与证据等级，不复制其正文。审计发现转入 `contracts/registries/open-items.yaml` 时必须写明关闭条件；不得为减少开放项数量而关闭。审计范围不含国家网络身份认证（NCI）规划态能力，该边界见威胁模型与需求文档。

## 6. 子报告

| 编号 | 文件 | 维度 | 当前结论 |
|---|---|---|---|
| SEC-001 | [代码安全](audits/code.md) | 代码安全 | 不通过（扫描器/依赖审计缺失，证据不完整） |
| SEC-002 | [信息安全](audits/information.md) | 信息安全 | 不通过（真实租户/会话撤销/IdP 矩阵未执行） |
| SEC-003 | [功能安全](audits/functional.md) | 功能安全 | 不通过（`OPEN-API-126`/备份恢复/覆盖）：F1–F6 已关闭（E2E 43/43、F6 DB 双层 PASS）；`OPEN-API-126` 已关闭（A+B+C+D 归档）；覆盖 4.23% |
| SEC-004 | [数据安全](audits/data.md) | 数据安全 | 不通过：F3 已关闭；DSAR/备份恢复未执行；默认策略 103 表 |

四份子报告的基线均为 `F=e62079af`，F6 修复与 E2E/DB 复验 HEAD 为 `48579fea`，F1 DB 复验为 `bcceaaa7`（原外部 handoff/DB 复验工作区 SHA `8df1442` 在本仓 git 不可解析；映射与证据边界见本文 2026-12-24 版本行）。E2E 43/43、Playwright 24/24，F1–F6 已关闭；F6 为 E2E + DB 双层 PASS（旧版 `p|p|f6probe|users|read` → `Enforce=false`，新版 `p|f6probe|built-in|users|read` → `Enforce=true`）。`OPEN-API-126` ①–④ 已在真实库执行（错位行写入、`pg_dump`+快照备份、重存、删除；授权指纹不变、账本未动）；`e7333a0a` 已合入 ④ 脚本（默认只读、`--repair` 三重约束、`--restore-from`、库名守卫；17 单测；CI/`verify-docs`/Makefile 接线）、`shifted_ptype` 指标 PG/MySQL 与 g 行 `pType:"g"`，并以 A+B+C+D 在真实库闭环（注入 2 行→API 重存→`--repair` 归零→`Enforce` allow/deny→exit 0；指标累加随删行停止；证据归档 + 备份 `.sql`），登记册已置 `closed: true`；备份恢复演练、Redis（未启动）、GaussDB/KingbaseES 未验证，不能据此改为通过。补齐后必须复审。

## 7. 专项规格与验收台账

下列专项文档为高校统一身份认证评审增量的受控规格，状态均为 draft、`approver: null`；它们是目标规格与验收索引，不改变本文件第 1–6 节既有审计结论，也不构成运行通过证据：

| 编号 | 文件 | 用途 |
|---|---|---|
| SEC-005 | [身份绑定生命周期安全规格](binding-lifecycle-security-spec.md) | 受控绑定票据、回调校验、查重冲突、解绑再认证、审计事件与 NEG-01～06 负向测试规格 |
| SEC-006 | [撤权传播矩阵](revocation-propagation-matrix.md) | 触发源 × 撤销对象 × 时限口径 × 验证方法；S-13 按 SID 级联撤销缺口与隔离复验步骤 |
| SEC-007 | [合规表述基线](compliance-claims-baseline.md) | 个人信息、等级保护、人脸识别、日志留存、密评与 NCI 的分层表述与纠偏对照表 |
| REL-005 | [上线验收台账](../release/negative-test-acceptance-ledger.md) | 六类负向测试与既有 AC 映射、证据要求、证据等级与责任人签署位 |

专项规格与四份子报告的关系：SEC-001～004 记录各维度审计发现与结论，SEC-005～007 记录目标安全规格与表述基线，REL-005 记录验收映射与签署；审计发现转入 `open-items.yaml` 或验收台账时仍须满足各自的关闭证据要求。
