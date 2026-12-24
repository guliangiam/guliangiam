# 06 · 谷梁 IAM 统一设计终稿（联合评审收敛版 · 后续开发唯一依据）

| 项 | 内容 |
|---|---|
| 版本 | v1.0（联合评审组收敛稿，2026-12-24） |
| 效力状态 | **待 [07-signoff-sheet.md](./07-signoff-sheet.md) 三角色签署后生效为后续开发唯一依据**；签署前作为整改工作组的统一执行口径。本文不保留未决选项：[05](./05-joint-review-record.md) 第 3 节 JD-01~JD-17 的推荐结论在本文直接落成方案；其中依法务/评审会才生效的外部承诺与受控改名，文中以明确的"生效条件"标注，不写备选路线 |
| 基线 | `/home/trae/iam-launch-20261224/work/baseline`，`3e27e98e2395993e8cb5ac480889d9768090617d`（干净工作树，已复核） |
| 输入 | 报告 01/02/03、台账 04；代码事实抽检 `internal/domain/privacy/dsar.go`、`web/src/pages/privacy/dsar-model.ts`、`internal/domain/notifications/delivery.go`、`contracts/schema/80_governance.yaml`、`contracts/registries/state-machines.yaml`、`internal/platform/outbox/outbox_status.go`、`docs/security/binding-lifecycle-security-spec.md` |
| 适用范围 | 文档治理、状态机/契约同步、通知域、DSAR、Provider、SEC-005 四冲突簇及后续迭代开发；不替代 AGENTS.md 与 `docs/GuliangIAM-开发规范.md`，冲突时按本文件第 7 节裁决顺序处理 |

> 标签约定：**【代码事实】**=基线代码/契约可复核；**【契约事实】**=contracts/ 与注册表；**【目标设计】**=已批准/待批准 ADR 或设计文档中的目标态；**【评审裁决】**=本次联合评审收敛结论（待签署）。证据格式 `文件:行号` 均相对 `3e27e98e`。

---

# 第一部分 · 单一事实源文档地图

## 1. 事实类型 → 唯一权威源（SSOT 分层）

沿用 AGENTS.md「权威源按事实类型分立」与报告 02 §5.2、报告 03 第 6 节五层模型，收敛为下表。**任何文档不得复制权威源的全量数值/枚举/字段，只能摘要 + 相对链接 + as-of 标注。**

| 事实类型 | 唯一权威源 | 生成物（禁手改） | 文档的正确角色 |
|---|---|---|---|
| 表/列/约束/索引/RLS | `contracts/schema/*.yaml`（ADR-022） | `db/postgresql/*.sql`、`internal/bootstrap/schema_sql/*.sql`、前端生成类型、`docs/generated/database/*`、数据库字典 | DBD-002/003/004 只保留概念/逻辑/物理**设计说明与取舍**，全量字段以字典/迁移为准 |
| 路由/权限点/错误码/环境变量/表/枚举/开放项 | `contracts/registries/*.yaml`、路由声明 | `docs/generated/*-registry.md`、`openapi/openapi.yaml`（生成段）、`.env.example` | REQ/DES/ARC 引用编号与链接，不手写全量清单 |
| 状态机 | `contracts/registries/state-machines.yaml`（注册视图）+ 领域常量/迁移代码（运行行为）+ Schema CHECK（合法值域）；三者必须一致，差异以第 4 节收敛规则消除 | `docs/generated/state-machine-registry.md` | 设计/安全文档可画状态图，但必须标注"以注册表与代码为准"及 as-of SHA |
| API 契约 | 路由声明 + DTO + OpenAPI 生成（ADR-012/042） | `openapi/openapi.yaml`、错误码注册表 | DES-004 等保留协议设计与示例 |
| 架构边界/分层 | AGENTS.md 不变量 2、ADR-039、`contracts/registries/module-contexts.yaml`（**新增，JD-14**）、`scripts/check-layers.sh`、`check-module-boundaries.sh --strict` | 边界检查报告（归档） | ARC-002/003 是当前态叙述权威；ADR 是裁决理由权威 |
| 需求与验收 | `docs/requirements/functional.md`(REQ-002)、`non-functional.md`(REQ-003)、`data.md`(REQ-004)、`docs/acceptance-criteria.md`(REQ-005) | `docs/traceability-matrix.md`（生成）、`docs/generated/traceability-code-map.md`（**新增**） | AC 文本是验收权威；执行结果在 TST/REL 证据文档，不回写 AC 为"已通过" |
| 测试/发布证据 | TST-003 用例矩阵、TST-004 测试报告、REL-003/004/005、隔离库/CI 产物（命令、退出码、SHA、库名、哈希） | 覆盖率/门禁报告（CI 归档） | 证据文档为时点冻结件，更新走新版本行 + 签署 |
| 安全控制规格 | SEC-005（绑定生命周期）、SEC-006（撤权传播矩阵）、SEC-007（合规声明基线）；SEC-001~004 为时点审计证据 | 安全门禁脚本与 `docs/generated/security-readiness.md` | ARC-005/006、DES-003/008 仅保留架构视角摘要并双向链接 |
| 术语 | `contracts/registries/naming.yaml` 的 glossary 段（**扩展，JD-14/JD-09/JD-29**） | `docs/generated/naming-registry.md` | 任何文档术语分歧以术语表为准 |
| 过程证据 | `.trae/documents/`（仓库内工作过程件，不参与门禁扫描）；发布证据包（仓外归档 + SHA256 清单 + 完整 mirror bundle） | 无 | 受控文档只引用摘要与仓内锚点，不放不可复验的仓外裸路径 |
| 工程治理 | AGENTS.md（操作契约）、ENG-001 文档控制、ENG-002 模板、ENG-005/006 编码与门禁、ENG-008 审查手册 | 无 | 本终稿是跨报告收敛件；三者冲突按 AGENTS → 注册表/契约 → ENG-001 → 本文的顺序裁决 |

## 2. 受控文档处置总表（保留 / 合并 / 重写 / 归档 / 新增）

> doc_id 与路径已经基线 front matter 逐一核对（共 122 份受控文档）。"动作"列即后续文档工程师被授权批次的工作清单；未获授权前只允许执行第 8 节 M0 风险缓释动作。

### 2.1 保留为权威（原则上只做勘误与版本追加）

| doc_id | 路径 | 权威范围 | 必须完成的修正（编号对应 05 总清单） |
|---|---|---|---|
| GOV-001 | [docs/README.md](file:///home/trae/iam-launch-20261224/work/baseline/docs/README.md) | 七阶段文档地图与导航 | 补 SEC 安全审计/专项行、REL-005 入口、DES-013/GOV-002/ENG-002 入链（J-11/J-14） |
| GOV-002 | [docs/registries/README.md](file:///home/trae/iam-launch-20261224/work/baseline/docs/registries/README.md) | 注册表体系说明 | 补 module-contexts、traceability 两个新注册表说明（J-13/J-17） |
| ENG-001 | [document-control.md](file:///home/trae/iam-launch-20261224/work/baseline/docs/engineering/document-control.md) | SDLC 文档身份/版本/状态规则 | 升版固定版本行序规则、FM==当前行、baseline/证据基线语义、证据型文档签署容器规则（J-02/J-10/J-12/J-26） |
| ENG-002 | [document-templates.md](file:///home/trae/iam-launch-20261224/work/baseline/docs/engineering/document-templates.md) | 文档模板与签署章 | 补证据型文档独立签署表/下游统一承载两种合规模板；清理双 approver 噪声（J-12/J-35） |
| ENG-003/004/005/006/008 | `docs/engineering/` | 环境、配置、编码评审、CI 门禁、审查手册 | pnpm 版本等事实勘误；artifacts 大文件与证据归档规则写入 ENG-006（J-05/J-28/J-35） |
| ENG-007 | [GuliangIAM-开发规范.md](file:///home/trae/iam-launch-20261224/work/baseline/docs/GuliangIAM-开发规范.md) | 研发流程与错误/分层规范 | 不动正文裁决；如引用计数漂移由生成片段替换（J-28） |
| REQ-001~005 | `docs/requirements/`、`docs/acceptance-criteria.md` | 需求与 AC 唯一文本源 | 时态修正（PDX-003/005/006）、DSAR/通知 AC 状态只追加执行证据不改写原文；AI §13 映射核定（J-22/J-28/J-34） |
| ADR-001~044 | `docs/adr/` | 架构裁决历史 | 评审会按 JD-17 分批追认 draft→approved（含 ADR-039/042/043 等已在代码生效者）；历史正文不回改，状态变更走版本行 |
| ADR-045 | [ADR-045-notification-channel-orchestration.md](file:///home/trae/iam-launch-20261224/work/baseline/docs/adr/ADR-045-notification-channel-orchestration.md) | 通知渠道编排裁决 | 分段升版：已落地机制（Publisher/Worker/Reconciler/8+4 态/11 指标）标 Current 并挂锚点；PG18 并发、IM 两段绑定、频控后端、SLO 标 Target；修正"均未落地"表述（J-07/J-09/J-20） |
| ADR-046 | [ADR-046-p0p1-delivery-scope-and-closure-register.md](file:///home/trae/iam-launch-20261224/work/baseline/docs/adr/ADR-046-p0p1-delivery-scope-and-closure-register.md) | P0/P1 范围与关闭登记册 | DCR→CLR 改名（JD-09）；:31 根过程件裸引用改为归档指针（J-08）；PDX-001/002 延后结论回登 Closure Register（JD-03） |
| ARC-001~009 | `docs/architecture/` | 当前态架构叙述 | 通知相关六处勘误（ARC-003:81、ARC-004:104、ARC-005:112、ARC-007:65、ARC-009:88-97,131）；ARC-001 自指歧义、internal/outbound 入模块表等低优清理（J-09/J-35） |
| DBD-001~006 | `docs/database/`（除 DBD-007/008） | 数据库概念/逻辑/物理/方言/差距 | DBD-001 FM 对齐、双基线段落说明；DBD-004:245 迁移表述勘误；DBD-006 重复版本表清理；全量结构以生成字典为准（J-09/J-26/J-35） |
| DES-001~009、014~017 | `docs/design/` 各域 | 域设计权威 | 按第 4/5 节同步状态机、IA 与四冲突簇；DES-014 增账号中心通知锚点目标 IA；DES-016 五分区改七分区；DES-015 版本块去重与锁定注记修正；DES-008 DSAR 五态改写（J-15/J-21/J-23/J-35） |
| SEC-000、SEC-005/006/007 | `docs/security/` | 安全控制规格权威族 | 按第 5.4 节确立层级；SEC-005 保持 Target 标注直至 ADR+实施；补签署容器或 REL-005 锚点（J-12/J-18） |
| TST-001/002/003 | `docs/testing/` | 测试策略/计划/矩阵 | 版本行序、用例分配、覆盖率口径按 JD-15；矩阵与 traceability 映射对接（J-10/J-13） |
| OPS-001~007 | `docs/operations/` | 部署/运行/备份/回滚/应急 | OPS-003 恢复演练措辞与证据；OPS-006/007 审批留痕位（J-04/J-12） |
| BIZ-001/002 | `docs/business/` | 商业论证与干系人范围 | 保留；演示链范围变更同步干系人表述（J-06） |
| REL-001/002 | `docs/release/release-plan.md`、`release-record.md` | 发布计划与记录 | 保持"未发布"直至证据与签署；候选 SHA 与范围（含 JD-03/04 结论）回登（J-01/J-02） |

### 2.2 合并（去重，不新增平行正文）

| 源 | 并入目标 | 合并方式 |
|---|---|---|
| 术语分歧（账号/账户、租户/组织、通知四名、品牌名、DCR 双义，03 N7、02 §4.3） | `contracts/registries/naming.yaml` 新增 `glossary:` 段 → 生成 `docs/generated/naming-registry.md` | 本文第 3 节术语表作为初始内容录入；各域 owner 审阅后入库；不新建 glossary.md（避免双源，JD-14） |
| 通知状态/能力现状叙述（ARC-003/004/005/007/009、DBD-004、DES-017、ADR-045 八处重复且矛盾） | 现状唯一登记处 = **DES-017 差距台账 + ADR-045 CLR 条目**；结构权威 = `80_governance.yaml` + `state-machines.yaml` | 其余文档只保留"摘要 + 链接 + as-of SHA"；勘误批次按 J-09 清单逐处改 |
| DBD-008 通知模型提案的已落地段 | 结构并入 DBD-003/004 与生成数据库字典（权威仍是 schema YAML）；未决出口保留在 DBD-008 | DBD-008 状态按 JD-04 评审结论升 `approved-with-conditions` 或维持 `in_review`，删除与 schema 重复的全量表 |
| 安全重叠叙述：撤权（ARC-005/006、DES-003）、绑定（DES-008、ARC-005）、合规声明 | SEC-006（撤权矩阵）、SEC-005（绑定生命周期）、SEC-007（合规基线）为唯一正文源 | ARC/DES 对应段落压成架构摘要 + 双向链接；门禁校验链接存在（J-18） |
| 模块边界三源（ADR-039 散文、check-module-boundaries.sh 硬编码、仓外 `.trae` 基线） | 新增 `contracts/registries/module-contexts.yaml`（JD-14/J-17） | 脚本改读注册表；ADR-039 保留裁决理由；豁免/违规基线入库 |
| 跨层追溯自由文本（AC 验证锚点、open-items code_reference、REL-005 NEG） | 新增 `contracts/registries/traceability.yaml` + `scripts/gen_traceability_map.py` + `docs/generated/traceability-code-map.md` | 只存编号/引用映射，不复制 AC 正文；分期范围见报告 03 §6.6 |
| 根目录过程件中的有效结论（fold 评审、g3 隔离评审、P0-P1 设计缺口、基线折叠设计） | `.trae/documents/root-process-20261224/` 工作原件 + 发布证据包脱敏副本；受控结论分别归入 ADR-022/046、ENG-008 与本终稿 | 从 Git 跟踪移除（`git rm --cached` 工作区保留或整体移动，由文档工程师在授权批次执行）；ADR-046:31 引用改归档指针（J-08/JD-11） |

### 2.3 废弃 / 归档（保留历史，不参与当前事实与导航）

| 对象 | 处置 |
|---|---|
| `docs/design/refactor/`（DES-010 static-baseline、DES-011 blueprint、DES-012 roadmap、DES-013 doc-review-plan） | 加 `status: archived`（或文档控制允许的历史状态）与结项横幅："重构盘点阶段产物，现行结构以 ADR-022/039/046 与 contracts 为准"；DES-013 若仍被 GOV-002 需要则保留导航，否则随归档移出主地图；**不删除文件、不进 `docs-archive/pre-sdlc-20261213/`（该卷只读，AGENTS §5）** |
| DBD-007 `db-takeover-plan.md` | 加历史横幅："接管计划已由 ADR-022 声明式 Schema + V1–V35 迁移链执行取代"；保留作为迁移历史 |
| 根目录 `dev-baseline-fold-design-2026-12-21.md` / `.html`、`P0-P1-ARCHITECTURE-DESIGN-20261222.md`、`g3-isolation-c1-merge-review.md`、`03-code-design-gap.md` | 移出 Git 跟踪（见 2.2 末行）；fold 件在移出前**先加禁止执行横幅**（M0，1 日内）：未批准、前提"链尾 V34"已被 V35 注册超越（`internal/bootstrap/migrate.go:237-238`），禁止照做任何迁移折叠；现行路线为 ADR-022 + ADR-046 |
| `docs-archive/pre-sdlc-20261213/` | 维持只读，不修改、不迁入新文件（AGENTS §5） |
| 旧 REL/TST/SEC/DBD 报告中的 FAIL/NOT_RUN/旧计数 | **不就地改写**；作为时点证据冻结，以追加版本行/基线附录承载新结论（JD-02）；现在时导航与 README 不得继续把旧结论表述为当前态 |

### 2.4 重写（勘误批次，不改裁决）

1. **通知八处现状段**（J-09 清单）：统一拆"已落地【代码事实】/部分落地/仍 Open【目标设计】"三段，每段挂锚点与 as-of SHA；同步修正 `80_governance.yaml:617` 注释中的错误 ADR 指针（ADR-041→ADR-045；属声明源注释修正，走 Schema PR 与生成零差异验证，不手改生成物）。
2. **DSAR 状态与双时钟**（J-15/J-21）：DES-008 §8 八态枚举改为五态模型 + 未来扩展段；AC-PRIV-002 改为"冷静期实现已存在（`dsar.go:37-40,154-194`），端到端处置证据待补"；隐私告知/客服话术待法务确认后更新。
3. **版本表与元数据**（J-10/J-11/J-28/J-35）：21 份 FM/版本行不一致、DES-015 重复块、SEC-003 跳号、22 处日期倒挂、updated 时间戳、根 README/CHANGELOG 缺登记、pnpm 12.18.0→12.29.0（`release-plan.md:81`，对照 `web/package.json` packageManager 与 CI）。
4. **事实硬错误**（J-35）：409/412/428 语义（DES-014 UXF08）、Provider 五/七分区（DES-016 对照 `ProviderDetailPage.tsx:262-282`）、DES-015:252 过时注记、DBD-004:245"未生成迁移"、REL-003:129 过期版本引用、`docker-entrypoint.sh:7-8` 注释默认值。
5. **签署容器**（J-12）：TST-004、SEC-001~007 补签署章或 REL-005 统一承载锚点；空容器显式"待签署"。

### 2.5 新增（均走注册表/生成器链，不为文档而建手写清单）

| 新增物 | 类型 | 依据 |
|---|---|---|
| `contracts/registries/module-contexts.yaml` | 注册表 | J-17/JD-14；ADR-039 |
| `contracts/registries/traceability.yaml` + `scripts/gen_traceability_map.py` | 注册表+生成器 | J-13；报告 03 §6 |
| `naming.yaml` glossary 段 | 注册表扩展 | 本文件第一部分 §3 |
| `state-machines.yaml` 补录：`dsar_requests`（五态）、`notification_deliveries`（8 态）、`notification_channel_bindings`（4 态）；Outbox 模型改登记为代码兼容模型 | 注册表修改 | J-15/J-16，本文件第 4 节 |
| `docs/generated/traceability-code-map.md` | 生成物 | zero-diff 门禁 |
| 发布证据包结构（仓外）：`evidence/<candidate-sha>/{tests,pg-replay,backup-restore,concurrency,transcripts}/` + `SHA256SUMS` + 完整 mirror bundle | 发布制品（非受控文档） | J-05/JD-10 |

## 3. 目标目录结构（收敛后）

```
guliangiam/
├── AGENTS.md                         # 操作契约（不变量 1-10，权威）
├── CHANGELOG.md                      # 文档集级与代码变更登记（补 12-24 批次）
├── contracts/
│   ├── schema/*.yaml                 # 结构唯一源（ADR-022）
│   └── registries/
│       ├── state-machines.yaml       # 补 DSAR/通知/Outbox 收敛模型
│       ├── naming.yaml               # +glossary 术语段
│       ├── module-contexts.yaml      # 新增：上下文/边界/豁免
│       └── traceability.yaml         # 新增：L1↔L4 映射
├── docs/
│   ├── README.md                     # GOV-001：七阶段+安全审计行的唯一导航
│   ├── acceptance-criteria.md        # REQ-005（只追加执行证据引用，不改写 AC）
│   ├── requirements/                 # REQ-001~004
│   ├── adr/                          # ADR-000 索引 + ADR-001~046（追认批次）
│   ├── architecture/                 # ARC-001~009 当前态叙述（通知勘误批次）
│   ├── design/
│   │   ├── README.md  iam/ auth/ protocol/ commerce/ ai-gateway/
│   │   ├── governance/               # DES-008（DSAR 五态收敛）
│   │   ├── infrastructure/           # DES-017 通知唯一差距台账 + DES-007
│   │   ├── frontend/                 # DES-009 控制台 IA；registry.md 为生成物
│   │   ├── ux/                       # DES-014/015/016（账号中心/品牌/Provider）
│   │   └── refactor/                 # DES-010~013 原地 archived + 横幅
│   ├── database/                     # DBD-001~006 权威；DBD-007 历史；DBD-008 提案
│   ├── security/                     # SEC-000 索引 + SEC-001~007（控制规格权威族）
│   ├── testing/                      # TST-001~004（证据追加 + 签署容器）
│   ├── operations/                   # OPS-001~007
│   ├── release/                      # REL-001~005（时点证据冻结+新版本）
│   ├── business/                     # BIZ-001/002
│   ├── engineering/                  # ENG-001~008（治理/模板/门禁/审查手册）
│   ├── registries/README.md          # GOV-002
│   ├── generated/                    # 全部生成物（含新增 traceability-code-map.md）
│   └── traceability-matrix.md        # 生成物（不动手改）
├── docs-archive/pre-sdlc-20261213/   # 只读旧归档（不写入）
└── （仓外）.trae/documents/root-process-20261224/   # 根过程件工作原件；发布证据包另存
```

迁移原则：**只做"加横幅/加状态/追加版本/移动非受控过程件"四类低风险动作**；受控文档物理移动（如 refactor 子目录归档）若引发 doc_id/链接/RTM 变更，必须在同一 PR 内跑 `check-doc-ids.py`、`check-doc-links.py`、`gen_traceability.py --check` 与 SDLC 门禁，不允许只移动不修链。

## 4. 迁移步骤（M0–M5，可派工、可回滚）

| 阶段 | 动作 | 责任角色 | 验证 | 授权要求 |
|---|---|---|---|---|
| **M0 风险缓释（T+1 日）** | ①fold 件禁止执行横幅；②旧报告/旧基线加 as-of 水印模板；③根 README 与导航补显式"候选基线 3e27e98e、旧报告为 e62079af 时点证据"声明；④REL-002 维持未发布并补 No-Go 原因链接到 05 | 架构师 + 文档工程师 + 发布经理 | 横幅/水印存在；`check-docs-root.py` 与链接门禁 PASS；无代码/DDL 变更 | 本终稿签署前即可做（只加警示，不改裁决） |
| **M1 证据与签署（T+1~7 日）** | J-03 隔离 PG18 复验（F7/F8/UUID 契约/46 E2E/DSAR 三层）；J-04 恢复演练；J-20 通知并发/租约/fencing/死信；J-05 证据包与 SHA256、8df1442 映射；J-01/J-12/JD-17 签署与追认 | 测试/DBA/SRE/安全/发布/PMO | 证据包含命令、退出码、库名、SHA、哈希；REL/TST/SEC 签署真实；AGENTS 不变量 9 | 发布评审会 |
| **M2 纯文档勘误（T+2~10 日，可与 M1 并行）** | J-09 通知八处、J-10 版本秩序、J-11/J-14 导航、J-28 计数、J-35 小修包、J-21 DSAR 文档、J-25 CLR 改名、术语录入 | 文档工程师代笔，各域 owner 对事实签字 | 每批 PR：`check_sdlc_docs.py`、`check-doc-ids/links`、`gen_registry_md --check`、`gen_traceability --check`、`check-generated-zero-diff`；CHANGELOG 同批 | CLR 改名、受控文档语义变更按 AGENTS 不变量 10 逐项授权 |
| **M3 注册表/门禁根因（T+5~15 日）** | module-contexts.yaml、traceability.yaml + 生成器、state-machines 补录与 Outbox 收敛、CHECK 覆盖与迁移边等价门禁、Provider 交叉引用、naming glossary | 架构师 + 平台/工具工程师 + 域 owner | `go build/vet/test`、`check-layers.sh`、`check-module-boundaries.sh --strict`、`check-migrations.sh`、`check-schema-parity.py`、新门禁先 warning/known-red 后 strict；生成物零差异 | JD-12/JD-14 批准；Schema/状态机变更走 Schema 流 |
| **M4 产品体验对齐（下迭代）** | JD-07 IA（DSAR 迁治理区、个人通知入账号中心）、J-22 受理要素、J-24 状态覆盖与权限只读提示、J-31/32/33 Tour/IM/i18n、JD-03 范围口径 | 产品原型师 + 前端 + 测试 | 前端四门禁 + `check-frontend-coverage.py`、`check-ui-wiring.py`、`check-form-detail-patterns.py --strict`；关键旅程 E2E；i18n 门禁 | IA/菜单/权限点变更需产品与授权确认 |
| **M5 归档与物理处置（M2/M3 后）** | 根过程件移出 Git 跟踪并入 `.trae`/证据包；DES-010~013、DBD-007 转 archived；artifacts 规则落地（大文件不入库，历史不删） | 配置管理员 + 文档工程师 | `git ls-files` 根目录仅剩正式入口；归档链接与引用全量检查；发布包体积清单 | `git rm --cached` 与归档移动在评审授权批次内执行；禁止删除历史证据 |

每批结束按 AGENTS §8 模板交接：变更/证据/风险与下一轮；每批必须核对适用门禁与 CHANGELOG，未验证边界显式登记 OPEN，不得把规划写成已验收（AGENTS 不变量 8/9）。

---

# 第二部分 · 统一术语表（录入 naming.yaml 的初始内容）

> 规则：中文文档统一使用"推荐中文名"；代码标识符保持英文原样；同义词仅允许在历史版本/引用中保留。术语表为 JD-14 授权后的机器可读源，下表是其内容基线。

| # | 推荐术语（中 / 英） | 定义与边界 | 禁用/避免写法与混淆点 | 依据 |
|---|---|---|---|---|
| 1 | 谷梁 IAM / GuliangIAM | 本产品；多租户 IAM 模块化单体 | 中文语境避免无定义的"谷梁"单独指代产品；品牌渲染规则遵 ADR-044 | 03 N7；ADR-044 |
| 2 | 组织（Organization）= 租户（Tenant） | 租户边界实体；`organizations` 表；可信来源是认证上下文而非请求参数（AGENTS 不变量 4） | 不得把请求 query/body 的 `organizationId` 当可信输入；ADR-010 中并列读法以 ADR-016/036 为准 | AGENTS §2-4；ADR-016/036 |
| 3 | 用户账号（User Account）/ 账户资料（Account Profile） | 登录凭据主体称"账号"（user account、`users`+`user_credentials`）；自助资料页称"账户资料"（Account/Profile） | 禁止在同一文档无说明混用账号/账户表达同一概念；DES-014 标题与版本记录统一 | 03 N7；`web/src/pages/account/AccountPage.tsx` |
| 4 | 内置组织 / 平台管理员 | `built-in` 组织；`admin` 为 platform admin + `all` 租户 scope；开发哨兵口令仅本地/测试（AGENTS §3） | 禁止把哨兵口令写入日志/响应/前端产物或用于 staging/production | AGENTS §3 |
| 5 | 数据主体请求（DSAR, Data Subject Access Request） | 访问/更正/冻结/擦除/可携带/撤回同意六类请求（`dsar.go:42-45`） | 避免"隐私工单/合规申请"等异名进入菜单；菜单统一"隐私请求（DSAR）" | 01 PE-16；`dsar.go` |
| 6 | 擦除请求（Erasure Request） | `request_type=erase` 的 DSAR；受 7 天冷静期与 30 天 SLA 双时钟约束 | 不得与"注销账号"混用；账号注销是身份生命周期，擦除是隐私请求类型 | `dsar.go:34-40` |
| 7 | 冷静期（Cooling Window） | 仅 erase 进入 `in_progress` 后登记的 7×24h 撤回窗口；期内可撤回（→rejected），期满前禁止 fulfilled | 不得写成 30 天；不得泛化到非 erase 类型 | `dsar.go:37-40,154-194` |
| 8 | 法定响应窗口（DSAR SLA Budget） | 30×24h 响应上限（`SLABudget`），与冷静期独立计时 | 不得与冷静期互相替代或相加表述 | `dsar.go:33-35` |
| 9 | 通知事件（Notification Event） | 一次 Publish 的请求级幂等载体、扇出分组键（`notification_events`，追加型） | 不称"消息主表" | `80_governance.yaml:814-830` |
| 10 | 通知投递（Notification Delivery） | 事件 × 接收人 × 渠道的一条执行台账（`notification_deliveries`，8 态） | 与"站内信"区分：投递是渠道执行记录，站内信是用户收件箱事实 | `delivery.go:23-46`；`80_governance.yaml:855` |
| 11 | 站内信（Inbox Message / User Notification） | 应用内收件箱消息与已读/归档状态（`user_notifications`），是渠道之一 `inapp` 的用户面 | 不得与遗留 `/messages` 或 LLM 消息混称 | `80_governance.yaml`；02 §3.6 |
| 12 | 遗留消息 API（Legacy Messages API） | `/api/v1/messages/*` 同步直发兼容接口，不经统一台账（`internal/app/messages/service.go:20-69`）；本发布冻结 | 新功能不得接入；文档必须带 Legacy 标注与替代（统一 Publisher） | ARCH-V3-02；J-19 |
| 13 | 模型消息（LLM Chat Message） | AI 网关 `/messages` 协议资源，属 AI 网关上下文 | 不得与通知/站内信/遗留消息共用"消息中心"叙述 | ADR-039；02 §3.6 |
| 14 | 渠道（Channel） | 8 个合法值：`inapp/email/sms/wechat_official/wecom_app/dingtalk/lark/qq`（CHECK 约束） | 不得把 Provider 名当渠道；渠道是枚举，Provider 是渠道实现配置 | `80_governance.yaml:857` |
| 15 | Provider 类型（Provider Kind）/ Provider 字段（Provider Field） | Kind=可路由的提供方类型身份（`provider-kinds.yaml`，128 kind）；Field=动态表单字段族（`provider-fields.yaml`，62 令牌） | 两表不得互相充当唯一源；交叉引用由门禁校验 | ARCH-V2-09；ADR-037/043 |
| 16 | 渠道绑定（Notification Binding） | 用户-渠道-外部身份的验证关系（`notification_channel_bindings`，4 态）；租户内同渠道同外部身份仅一条 verified（部分唯一索引） | 不等同 `user_identities` 登录联合身份；后者走 SEC-005 绑定生命周期 | `80_governance.yaml:601-610`；SEC-005:59-60 |
| 17 | 绑定票据（Binding Ticket，SEC-005 Target） | 目标态一次性票据 `issued→consumed\|expired\|revoked`；**尚未实施** | 不得在现行注册表/文档写成已存在的表或状态机 | SEC-005:102；J-18 |
| 18 | 状态机聚合（State Machine Aggregation） | `state-machines.yaml` 顶层聚合（基线 39 个）；注册视图，运行以领域代码为准 | 新增状态枚举必须同 PR 入册并加 CHECK 覆盖门禁 | `state-machines.yaml`；J-16 |
| 19 | 结构迁移（Migration V{N}） | 由 schema YAML 生成的版本化 DDL/DML；基线最新 V35（`migrate.go:237-238`） | 禁止手改 `db/postgresql` 与 `schema_sql`；历史迁移不可变（AGENTS 不变量 1/6） | ADR-022；AGENTS §2 |
| 20 | 基线（Baseline）/ 取证基线（As-of SHA） | FM `baseline`=文档集冻结提交；正文证据须写"取证基线 `<sha>` + 日期"；候选发布基线由评审会唯一指定 | 禁止不标 SHA 的现在时计数；禁止把旧报告 FAIL 叙述套用到新 SHA | J-02/J-26；ENG-001 待升版 |
| 21 | 关闭登记册（CLR, Closure Register） | ADR-046 中跟踪 P0/P1 关闭的登记册（原缩写 DCR，编号 CLR-NN） | 与 OAuth 动态客户端注册（DCR, RFC 7591/7592）严格区分；过渡期首次出现写全称 | JD-09；ARCH-V2-03 |
| 22 | OAuth 动态客户端注册（OAuth DCR） | RFC 7591/7592 协议能力，DES-004/AC 中的可测功能 | 不得再用于称呼决策关闭登记册 | `acceptance-criteria.md:366-380` |
| 23 | 开放项（OPEN）/ 已知红基线（known-red） | `open-items.yaml` 中未满足 close_condition 的条目（基线 136 个唯一编号：44 open/92 closed）；known-red 为门禁允许的存量基线 | 不得为降数量无证据关闭；不得静默提高 known-red 基线 | AGENTS 不变量 9；03 §4.1 |
| 24 | 追溯矩阵（RTM）/ 五层映射 | RTM=REQ/AC↔文档的生成矩阵；五层映射=L1 需求→L2 AC→L3 设计/路由→L4 代码/测试→L5 证据（新增 traceability.yaml） | "开放项 138"是锚点出现次数，不是 OPEN 编号数；统计口径必须分列 | J-28；03 §6 |
| 25 | 限界上下文（Bounded Context） | ADR-039 三域：IAM 控制面、AI 网关、Commerce，加 Shared/HUB；依赖方向受 `check-module-boundaries.sh --strict` 约束 | 禁止跨上下文直连数据库表/绕过窄 UoW；两条必切直连边以 module-contexts.yaml 为准 | ADR-039；J-17 |
| 26 | 遗留兼容渲染（Legacy Render Source） | 通知正文来源 `render_source IN ('template','legacy')`；legacy=调用方自带标题内容的兼容窗口 | 不得与"遗留消息 API"混为一谈：前者是渲染来源，后者是直发接口 | `80_governance.yaml:856` |

---

# 第三部分 · 系统边界与模块职责（目标态）

## 5. 总体架构

【契约事实 + 评审裁决】维持 ADR-001 模块化单体与 Clean Architecture 单向依赖，不做服务拆分；在单体内部以 ADR-039 限界上下文实施隔离，模块边界注册表化（JD-14/J-17）。

```
transport/http（chi 路由、DTO、WriteError/WriteOAuthError/WriteSCIMError）
   │  只做协议适配、可信租户解析（authtransport.TrustedOrganizationID / tenantctx）
   ▼
app/<域>（用例编排、UnitOfWork 事务边界、审计/Outbox 嵌入；不 import infra/transport）
   │  端口接口定义于 domain / app
   ▼
domain/<域>（实体、状态机、领域规则；不 import app/infra/transport）
   ▲
   │ 实现端口
infra/postgres · infra/mysql（独立方言）· infra/dialect（能力声明）
platform/（config、errors、clock、uuid、db、outbox、crypto、scopeauthorizer 横切豁免）
```

- **SQL 只允许出现在 `internal/infra/**`**；`app/transport/domain` 非测试 SQL 字面量基线 0（AGENTS 不变量 2，Rule 10）。
- **错误统一**使用 `internal/platform/errors` 与对应协议 writer，禁止 `fmt.Errorf` 丢 `%w` 与自造无状态错误类型（AGENTS 不变量 3）。
- **租户可信**：所有 handler 以认证上下文裁决 organization；仓储显式 `organization_id` 过滤（MySQL 无 RLS），RLS 与 scope authorizer 为 PG 侧增强（AGENTS 不变量 4，ADR-016/036）。

## 6. 上下文与模块职责（ADR-039 收敛）

| 上下文 | 职责 | 主要模块（基线事实） | 边界约束 |
|---|---|---|---|
| **IAM 控制面（Core）** | 身份与目录、认证与会话、授权（RBAC/ReBAC/Casbin）、协议（OAuth2/OIDC/SAML/CAS/SCIM/LDAP）、组织/租户、审计、通知、隐私 DSAR、品牌/配置 | `internal/{domain,app,infra,transport}/` 下 identity、auth、authz、oauth/oidc/saml/cas/scim/ldap、organization、audit、notifications、privacy、branding 等域；`web/src/pages/` 对应页面 | 不直接依赖 AI/Commerce 的 infra 实现；跨域经领域端口/事件（ADR-017）与窄 UoW |
| **AI 网关** | LLM Provider/模型/别名/路由、配额策略、用量日志、AI 网关 `/messages` 协议面 | `llm_*` 表族与 AI 域模块；`docs/design/ai-gateway/ai-gateway.md`(DES-006) | 独立上下文；Provider 注册表可复用平台注册表但表/配额独立；不得复用通知 Provider 概念 |
| **Commerce** | 订单、支付、支付渠道 SPI、退款、回调、订阅、优惠券、发票 | `orders/payments/refunds/subscriptions/coupons/products/plans/invoices` 表族；DES-005；ADR-035 | 支付回调验签与幂等独立；经 Outbox/事件与 Core 集成，不跨库直写 |
| **Shared / HUB** | 平台横切：配置、错误、时钟、UUID、DB/UoW、Outbox、加密/KMS、scopeauthorizer、租户上下文、审计嵌入 | `internal/platform/*` | 横切豁免以 AGENTS §2 与 module-contexts.yaml 登记为准；不得反向依赖业务域 |

**运行时进程组成（基线事实，ARC-003 勘误后口径）**：

1. **主服务进程**：HTTP API + 静态前端；启动开关 `-migrate`/`-seed` 默认关闭（AGENTS §4.3），裸启动做 schema/账本/种子/管理员完整性校验。
2. **通知 Worker**：`internal/app/notifications/worker.go`，两段式领取（到期 `pending/retry_wait` + 过期 `processing` 租约回收），`SKIP LOCKED`、租约 fencing、attempts 预算、死信；批量/租约参数以代码与 ARC-003 勘误值为准（15s/50/15s、max_attempts=6，报告 02 §2.1）。
3. **Reconciler**：Outbox/通知/幂等/加密键等对账与修复作业；调度覆盖缺口仍受 OPEN-API-105/106 约束（AGENTS §7）。
4. **运维入口**：`cmd/migrate up [--seed]`；`cmd/` 下其他维护命令；迁移账本不可变校验。
5. **遗留兼容面**：`/api/v1/messages/*` 同步直发（冻结态）与 AI 网关 `/messages`（独立），三者不得合并叙述。

## 7. 数据与契约边界

- PostgreSQL 18 是唯一产品与升级基线；MySQL 为独立 infra 方言，GaussDB/openGauss、KingbaseES 仅 PG 复用部分适配，能力边界以 ADR-023、`open-items.yaml` OPEN-API-105/106/112 为准（AGENTS §1/§7）。
- 结构变更流：改 `contracts/schema/*.yaml` → `gen_schema.py` 生成 V{N} 与回滚 → 更新快照 → 四方言生成 → `check-migrations.sh`/`check-schema-parity.py`/`check-generated-zero-diff.sh`。历史迁移不可编辑；V31/V32 窄例外与 data-enrich V2 不可变（AGENTS 不变量 6）。
- 新增/修改路由、权限点、错误码、环境变量、表、枚举必须同步注册表与生成物（不变量 7）；OpenAPI 由路由声明生成（ADR-012），错误码单一源 ADR-042。
- 种子只改 `db/seeds/V1__guliangiam_seed_init.sql` 并跑 `sync-seed-mirror.sh`；禁止新增种子版本；演示数据链 PDX-001/002 未交付（JD-03），不得以种子夹带演示业务数据。

---

# 第四部分 · 关键状态机（以代码事实为准并同步文档）

> 总规则：**运行行为以领域代码为准、合法值域以 Schema CHECK 为准、注册视图以 state-machines.yaml 为准**；三者不一致时按本节各簇的收敛动作在同一变更中对齐，禁止只改文档状态图。

## 8. DSAR 请求状态机（现行权威：五态）

【代码事实】状态常量 `internal/domain/privacy/dsar.go:21-25`；迁移表 `transitions`（同文件）与前端唯一声明 `web/src/pages/privacy/dsar-model.ts:85-96` 一致：

```
received ──► verifying ──► in_progress ──► fulfilled（终态）
                  │              │
                  └──► rejected ◄─┘        （rejected 终态，必须带 rejectionReason）
```

| 当前态 | 允许目标态 | 守卫（代码事实） |
|---|---|---|
| received | verifying | 受理后进入核验 |
| verifying | in_progress, rejected | 核验通过进入处置；驳回需理由 |
| in_progress | fulfilled, rejected | ①erase 进入本态时写 `cooling_until = now+7d`（`dsar.go:186-190`）；②erase 冷静期内仅允许 →rejected（主体撤回，限 erase，`dsar.go:154-163`）；③erase 冷静期未结束禁止 →fulfilled（409，`dsar.go:164-171`）；④→rejected 必须有理由（`dsar.go:178-185`） |
| fulfilled | （无出边，终态） | 写 `closed_at` |
| rejected | （无出边，终态） | 写 `closed_at`；理由必填 |

同步动作（J-15/JD-05）：

1. `state-machines.yaml` 新增 `dsar_requests` 聚合（table `dsar_requests`、column `state`），状态与迁移照上表登记，重生成 `state-machine-registry.md`；
2. DES-008 §8 的"八态"叙述改为本五态图 + 一节"未来扩展（未承诺）"：`waiting_external_dependency`、`partially_completed`、`exception` 等在有真实跨系统处置需求与 Schema/迁移/AC 批准前不得进入枚举；"部分失败不得关闭"的现行承载方式是 **保持 `in_progress` + 失败子记录/尝试审计**，不新增状态；
3. AC-PRIV-001/002 与隐私文档按第 5.2 节更新；前端 `BASE_TRANSITIONS` 已是权威镜像，保持与注册生成类型一致；
4. 双时钟文案统一：7 天冷静期（撤回窗口）与 30 天 SLA（法定响应上限）独立，法务确认前不新增对外承诺（JD-06）。

## 9. 通知投递与绑定状态机（现行权威：Schema 值域 + 领域终态 + Worker 行为）

### 9.1 投递台账 `notification_deliveries`

【契约事实】值域 CHECK：`status IN ('pending','processing','sent','retry_wait','unknown','failed','dead','suppressed')`（`80_governance.yaml:855`）；【代码事实】常量与终态 `internal/domain/notifications/delivery.go:28-46`：终态 = `sent / dead / suppressed`；`processing` 是租约态而非终态（崩溃行可回收，崩溃不消耗尝试预算，注释 `delivery.go:23-25`）。

已核实的执行机制（`internal/app/notifications/worker.go` 与 `internal/infra/mysql/notificationledger/sql.go`，报告 02 §2.1 取证）：

- 领取：`pending`/`retry_wait` 到期可取；过期 `processing` 租约可被回收；`SKIP LOCKED` 两段式领取；
- 结果分支：成功 → `sent`（CHECK 要求 `sent_at NOT NULL`）；瞬时/限流错误 → 退避 `retry_wait` 后再领取；永久错误或耗尽 `max_attempts`（CHECK 1–20，默认 6）→ `dead`（CHECK 要求 `dead_at NOT NULL`）；`suppressed` 为免打扰/抑制终态；`unknown` 为需要对账的观察态。

**收敛动作（J-16/JD-12）**：

1. 把上述 8 态与**实际迁移边**登记入 `state-machines.yaml` 的 `notification_deliveries` 聚合。迁移边表必须由 Worker/Repo 代码与现有测试提取，并以状态迁移单测锁定；**不得照抄 DES-017/ARC 文档中的示意边**；
2. 新增"Schema CHECK 状态列 ↔ state-machines 聚合"覆盖门禁（先 warning + 豁免清单，后 strict），防止再出现"有 CHECK 无注册"；
3. 文档同步：DES-017 状态节、ARC-003:81、ARC-009 通知段以注册生成物 + as-of 锚点替换旧的"30 秒/100 批量/无 SKIP LOCKED/均未落地"叙述；
4. 可靠性出口（多副本并发、租约回收/fencing、死信重放幂等、PG18 证据）未完成前，ADR-045/DES-017 对应能力保持 Target，发布口径按第 11.1 节分层（J-20/J-07）。

### 9.2 渠道绑定 `notification_channel_bindings`

【契约事实】`bind_status IN ('pending','verified','expired','revoked')`（`80_governance.yaml:601`）；部分唯一索引保证同租户同渠道同外部身份仅一条 `verified`（`:604-606`）。登记为 `notification_channel_bindings` 聚合；迁移语义：`pending→verified|expired|revoked`，`verified→expired|revoked`（过期/撤销不得复活，具体边以绑定服务代码核对后锁定）；`expired/revoked` 为终态。IM 两段绑定（扫码/OAuth 换 openid/unionid 等）在代码与 AC 证据完成前保持 Target，UI 统一"规划中"标识（J-32）。

## 10. Outbox 状态机（现行兼容模型登记，消除四源漂移）

基线存在两套表达（报告 02 §4.5、J-16）：

- 注册表/生成码模型 `state-machines.yaml:287-311`：`pending→processing|dead`、`processing→succeeded|failed`、`failed→pending|dead`，终态 `succeeded/dead`；
- 手写运行模型 `internal/platform/outbox/outbox_status.go:20-80`：五值 `pending/processing/succeeded/dead/failed`；Domain 重试统一回 `pending`，`failed` 仅为 DB CHECK 兼容旧行/审计的兼容终态；实际允许 `processing→pending|dead|failed|succeeded`。

**裁决（JD-12 的唯一收敛方案）**：发布前**不改变 Outbox 运行行为**（避免在发布候选引入可靠性回归），以"运行代码 + DB CHECK"为现行事实，把 `state-machines.yaml` 的 `outbox` 聚合改写登记为代码兼容模型：

```
pending    → processing
processing → succeeded | pending（瞬时失败退避） | dead（耗尽） | failed（旧码兼容）
succeeded  （终态）
dead       （终态；人工修复后以新行重放，不改历史，沿用注册表 dead_fix）
failed     （兼容终态：仅旧行/审计；新代码不再主动写入，重试统一 pending）
```

配套：

1. 生成 `state_generated.go` 与注册文档零差异；在 `outbox_status.go` 注释与注册元数据互相加锚点；
2. 新增 YAML↔手写 Go 迁移边等价检查（或对手写文件加显式 `codegen:false` 豁免与差异基线），差异只允许出现在登记的兼容项（failed 语义）；
3. 未来"移除 failed 兼容值"作为独立 ADR + Schema 迁移（CHECK 收紧需数据核查）+ 发布窗口处理，不进入本次整改；
4. `internal/platform/outbox` 属 AGENTS §2 豁免的平台作业，SQL 边界不变。

## 11. SEC-005 绑定票据状态机（目标态，实施前置条件固定）

【目标设计】SEC-005:102 定义票据状态机 `issued → consumed | expired | revoked`，三终态不可复活；【代码事实】基线无票据表、`state-machines.yaml` 无该聚合；`user_identities.link_state` 现行四态 `auto_linked/merge_pending/linked/rejected`（`state-machines.yaml` 的 `user_identities_merge`；SEC-005:59-60）表达的是登录期账号合并裁决，**不是**显式绑定事务生命周期。

**裁决（JD-13/JD-12，唯一建模方案 = SEC-005:150 方案三）**：

1. **不新增平行身份表、不扩展 `link_state` 枚举承载票据/撤销语义**；采用"一次性绑定票据状态机（新表或 short-lived-state 登记）+ 既有 `user_identities.link_state` 关系状态组合 + 外键/引用关联"；
2. 实施顺序强制（缺一步不得写业务代码）：**新 ADR（或 SEC-005 升 Approved 并经安全/架构签署）→ `contracts/schema` 声明票据表/CHECK → `state-machines.yaml`/`short-lived-state.yaml` 登记并生成 → 契约/权限/错误码登记 → 领域常量与迁移 → 前端联合类型/i18n → 测试与威胁建模复核**；
3. 当前 SEC-005 保持 `draft` + 显著"Target 规格，未实施"标注；不得在 ARC/DES/发布材料把票据态写成现行能力；
4. 与通知渠道绑定（第 9.2 节）严格区分：前者是登录身份联合（OIDC/SAML/社交登录的 subject 绑定与合并），后者是通知投递目的地验证；两者不得共用状态机或表。

---

# 第五部分 · 四个已知冲突簇的收敛方案

## 12. 通知域冲突簇（治理倒挂 / 现状失实 / 可靠性证据 / 多入口）

### 12.1 范围与治理：追认有边界交付（JD-04/JD-03 口径）

产品负责人在联合评审会正式追认通知域 P0/P1 边界与 NOTIF 编号（functional.md:488、DES-017:5、ADR-045:5 的 draft 前置条件）。发布能力按四层如实表述，作为 REL-001/002 与对外材料的**唯一口径**：

| 层 | 能力 | 发布表述 |
|---|---|---|
| L1 站内信与偏好 | 收件箱、已读/归档、通知偏好、渠道开关（真实页面与 API） | 可用；AC-NOTIF 执行证据按 J-03/J-20 补齐后转已验收 |
| L2 邮件/短信 Provider 配置 | Provider 统一入口、密钥子表/掩码/测试连接 | 配置能力可用；送达率依赖外部 Provider，SLO 未批准前不承诺 |
| L3 可靠投递内核 | 统一 Publisher、台账、Worker、租约/重试/死信、审计同事务、11 指标 | 机制已落地（代码锚点）；**PG18 多副本并发/故障注入证据补齐前标"可靠性验证中"**（DCR-02 不关闭） |
| L4 外部渠道与高级能力 | 微信/企微/钉钉/飞书/QQ、Webhook/Slack/Teams、IM 两段绑定、Webhook 订阅 | 结构/占位/部分配置；统一"预览/规划中"标识，不作为本期承诺 |

**预定的发布闸门（确定规则，不是开放选项）**：若复评会时 L3 的 J-20 证据或 J-07 签署仍缺失，则发布构建通过既有前端特性开关/菜单权限默认隐藏四个通知管理入口（菜单 `web/src/shared/.../menu.tsx:300-327`、`infra-routes.tsx:146-147` 对应路由），仅保留 L1 必要的用户收件箱；隐藏动作走标准配置/权限方案，不删除代码与路由。

### 12.2 文档现状收敛

- 通知现状唯一叙述源 = DES-017 差距台账 + ADR-045 CLR 条目；八处失实段落按 J-09 清单与本文件第 9 节状态事实重写为"Current（锚点）/Partial/Target"；
- DBD-008 按第 2.2 节拆分；`80_governance.yaml:617` 错误 ADR 指针走 Schema 注释 PR；
- 渠道状态词全端统一：**已支持 / 配置已就绪待验证 / 规划中（仅结构）/ 未联调**，用于 DES-017 §6.1 矩阵、Provider 注册表、页面徽标与发布说明（J-32）。

### 12.3 可靠性、频控与遗留入口

- **频控**：生产装配真实 `QuotaBackend`（基线 `internal/bootstrap/wire_domains.go:159-161` 传 nil → `publisher.go:149-150` `NewQuotaLimiter(nil,nil)`）排入通知域下一批次；完成前 ARC-004:104 与发布说明必须写明"频控在生产装配为空操作，仅租户/渠道配置持久化"，并登记 OPEN，**不得宣称限流已生效**；
- **证据**：隔离 PG18 完成多 Worker 并发不重复投递、租约过期回收与 fencing、死信与重放幂等、attempts 预算、Reconciler 收敛五类用例，证据入 M1 包；`contracts/registries/slo.yaml` 通知分组与燃烧率由 SRE/产品裁决后登记（未批准前 ARC-007 只描述已有 11 指标）；
- **遗留 `/api/v1/messages/*`**：本发布冻结（不加能力、文档加 Legacy 标注与替代指引、权限点 `messages.email/sms/notification` 保留）；删除/重命名 API 属 AGENTS 不变量 10 的单独授权事项，须另立弃用公告与兼容窗口；
- **IA**：个人收件箱/偏好/绑定迁入账号中心通知锚点并保留顶栏铃铛（JD-07，见第 14 节）；管理三件套（投递台账/模板/策略）留在管理组。

## 13. DSAR 冲突簇（五态 vs 八态 / 双时钟 / 受理严谨性 / 验收证据 / IA）

1. **状态权威**：第 8 节五态为唯一现行模型；DES-008 八态改写为五态 + 未承诺扩展；状态机入册（J-15）。
2. **双时钟**：7 天 erase 冷静期（代码常量与前端门禁、中英文案已存在：`dsar-model.ts:110-161`、`zh-CN/common.json:2396-2405`）与 30 天 SLA 独立；产品+法务在评审会书面确认对外承诺范围（JD-06），确认前隐私文本只描述法定权利与 30 天响应，不新增"7 天可撤回"对外承诺；确认后统一回写 DES-008、PRIV/REQ、隐私告知、客服话术、AC-PRIV-002，并修正 `dsar.go:19` 失效引用 `design/privacy §3/§4`（该路径不存在，改指 DES-008 正确锚点）。
3. **受理与筛选（J-22）**：下迭代补齐受理最小集——主体选择器（接用户/联系人搜索，替代裸 UUID）、请求范围描述、合法依据、身份核验方式/核验人/时间、代理人授权证明位、SLA 到期展示；列表状态/类型/关键字筛选下推服务端（当前 `dsar-model.ts:211-231` 仅当前页过滤），完成前 UI 显式标注"仅筛选当前页"，操作手册要求线下留存核验证据。
4. **验收三层拆分（J-03）**：①工作台层（受理/状态迁移/冷静期门禁/审计）以组件 + 集成 + E2E 证据验收；②导出/复核层（证据包生成、擦除复核流程）对应 OPEN-DESIGN-07，按其 close_condition 补隔离库证据后关闭；③真实处置层（跨表匿名化/删除、派生数据、备份、对象存储）对应 F-SEC-004-01 残余，在备份/对象存储处置与验证完成前保持 open，SEC-004 与 REL-003 的矛盾状态以新证据新版本消除。
5. **IA（JD-07）**：DSAR 菜单从 `audit` 组迁至治理/合规区，标签统一"隐私请求（DSAR）"；按 `privacy:read`/`privacy:erase` 核对合规角色可见性（不依赖审计日志权限）；DES-008 §8、DES-009 §2、`docs/design/frontend/registry.md`（生成物）、`menu.tsx` 同 PR 对齐并过前端门禁（J-23）。

## 14. Provider 冲突簇（双注册表 / 五·七分区 / 探测状态词）

1. **权威分工（J-16）**：
   - `contracts/registries/provider-kinds.yaml`（128 kind，`kinds:` 段起于 :29，另有 `goth_types:` :163）是 **Provider 类型身份、路由与协议能力**的唯一源，对应 ADR-037；
   - `contracts/registries/provider-fields.yaml`（62 个字段族令牌、14 个顶层结构项）是 **动态表单字段/权限键**源，对应 ADR-043；它不得新增 kind 身份，只能引用已登记 kind 或显式声明 `ui-only` 字段族；
   - 新增交叉校验脚本/门禁：fields 引用的 kind 必须存在于 kinds，反之已登记 kind 若无字段族必须在豁免清单注明"配置由专属表单/代码承载"；先 warning 基线后 strict。
2. **详情页分区**：以代码 `web/src/pages/providers/ProviderDetailPage.tsx:262-282` 的 **七分区**（基本信息/凭据/字段配置/测试连接/能力与路由/用量与健康/危险区，具体名称以组件为准）为现行实现；DES-016"五分区"叙述在 M2 勘误批次改为七分区并加 as-of 锚点（PE-19）。
3. **测试连接与状态词**：保留"测试连接"与"保存"分离的交互（PE 正向资产）；探测七值结果（如 success/auth_failed/timeout/…）以前端联合类型与后端错误映射为准，UI/文档/注册表统一第 12.2 节状态词；`provider-kinds-registry.md` 等生成物不手改。
4. **IM/通知 Provider 与登录 Provider 同名能力**：通知渠道 Provider（短信/邮件/IM 机器人）与社交登录 Provider（goth/OIDC）在注册表中以族/域字段区分，术语表第 15 条统一，禁止在文档中合并为同一 Provider 体系。

## 15. SEC-005 安全文档簇冲突（权威层级 / 目标态混入 / 撤权矩阵）

1. **层级（JD-13）**：安全控制规格以 `docs/security/` 为唯一正文源——SEC-005 绑定生命周期、SEC-006 撤权传播矩阵、SEC-007 合规声明基线；SEC-001~004 是时点审计证据（冻结 + 追加）；ARC-005/006 保留架构风险与威胁视图，DES-003/008 保留设计方案，均以摘要 + 双向链接引用 SEC 正文；链接由文档门禁校验。
2. **SEC-005 建模**：执行第 11 节方案三与强制实施顺序；在 ADR/签署完成前，`issued→consumed|expired|revoked` 仅为 Target，不进入 `state-machines.yaml` 现行聚合、不生成前端类型、不建表。
3. **撤权与会话遗留**：SEC-006 §5.2/§7 与 REL-005 NEG-05 覆盖"撤销其他会话未级联 refresh family"（`revoke_other_sessions.go:13-54`、`sessions/sql.go:217-223`，OPEN-API-102）；在代码修复与隔离 PG 证据完成前，ARC-005/SEC-006/REL-005 均保持 open/NOT_VERIFIED 口径（J-27）；TOTP 步级防重放、公共发码端点用途绑定（OPEN-API-98）、DPoP 传播（OPEN-API-121）同样以 OPEN 项与 NEG 映射跟踪，不在文档宣称完成。
4. **合规声明**：SEC-007 是合规声明唯一基线；SEC-001~004 的审计发现与 REL-003/004 的测试结论不得直接改写 SEC-007 声明，须经安全 owner 评审 + 新版本 + 签署（AGENTS 不变量 9）。

---

# 第六部分 · 防漂移机制与开发执行约束

## 16. 文档与事实防漂移规则（落地到 ENG-001/ENG-006 与门禁）

1. **计数即生成**：表数、迁移版本、operations/paths、REQ/AC/OPEN 计数、覆盖率等易变数字，现在时语境必须引用生成物或写"截至 `<sha>`"；历史版本行中的旧值作为时点证据保留（J-28）。`check-doc-facts.sh` 扩拦截名单（165 表/V28/V33/780/565/280/230 等），存量入 known-red 基线后只降不升。
2. **版本秩序**：新版本行统一插入表头后首数据行，FM `version` 等于当前行版本；复合版本（如 V5.x 规范版本 + SemVer FM）在说明列书写；门禁增加 FM==当前行、版本唯一、日期单调、跳号说明断言（J-10）。
3. **基线语义**：ENG-001 定义 FM `baseline`（文档集冻结提交）与正文"证据基线 as-of"（取证提交/日期/命令）；`check-doc-ids.py` 校验 baseline 为可达 commit（完整 mirror 场景）或显式外部来源标注（J-02/J-26）。
4. **证据可复验**：受控文档中的 SHA 必须在发布 mirror bundle 可解析或带"外部工作区原始 SHA → 仓内等效提交/证据包"映射；仓外路径与 `.trae` 具体文件名不作为唯一证据锚点；发布证据包配 SHA256SUMS（J-05/JD-10）。
5. **追溯唯一机器源**：AC 正文不插入机器标签；L1↔L4 映射只存 `traceability.yaml`，生成 `traceability-code-map.md`；`verified` 状态必须有 evidence_refs 且与 REL 签署一致，未签署不得标 verified（J-13）。
6. **状态机覆盖**：新增状态枚举/Schema CHECK 必须同 PR 完成注册表登记与迁移边测试；Outbox/通知/DSAR 三个收敛模型作为第一批（J-16）。
7. **命名与缩写**：术语入 naming.yaml；DCR 歧义按 CLR/OAuth DCR 分离；新文档模板引用术语表（JD-09/JD-14）。
8. **过程件卫生**：仓库根只保留正式入口文件（README/AGENTS/CONTRIBUTING/SECURITY/CHANGELOG/LICENSE/Makefile/go.mod 等）；过程设计稿归 `.trae/documents/`；`artifacts/` 允许 md/校验和与小证据，大 bundle/制品走制品库/LFS 并登记 SHA256，历史大文件保留不删（JD-11/JD-10）。
9. **签署纪律**：任何 `approver: null`/draft 文档不得在发布材料中被表述为已批准；状态翻转必须有本人签署或评审纪要 + 版本行 + CHANGELOG；禁止代签（AGENTS 不变量 8/9，J-01/JD-17）。

## 17. 后续开发变更顺序（与 AGENTS §4.1 对齐）

| 变更类型 | 顺序（缺步不得进入下一步） |
|---|---|
| Schema/状态机 | 改 `contracts/schema/*.yaml` 与 `state-machines.yaml` → 生成迁移/回滚/类型/注册表 → 四方言与迁移门禁 → 代码常量/领域逻辑 → 测试与零差异 |
| API/权限/错误码 | 路由声明 + DTO → 错误码/权限/OpenAPI/环境变量注册表 → 生成与契约门禁 → Transport 错误 writer → 契约/E2E 测试 |
| 前端页面/IA | 同族页面与共享壳 → Controller/View 分离 → 语义宽度/选择器/i18n/help/registry → 前端四门禁 + 覆盖/接线/表单模式门禁 → 浏览器 E2E |
| 通知/DSAR 缺陷 | 隔离 PG 复现（核对 `current_database()`，禁用开发库）→ 最小修复 → 回归与状态机测试 → 文档按本终稿版本追加 → 证据入包 |
| 文档治理 | 授权范围确认 → 改受控正文/注册表 → 生成器与全量门禁 → 版本行 + CHANGELOG → 签署/纪要 |

**授权红线（AGENTS 不变量 10）**：删除/重命名 API、AC/需求/菜单/i18n key，改变安全默认值，重开已关闭决策，生产或共享开发库写操作，以及本文标注"待签署/待法务确认"的外部承诺，均须逐项单独确认；本文的收敛结论不构成这些动作的 blanket 授权。NCI（国家网络身份认证）仍仅为规划态，不得借本终稿落地任何端口、表、路由或前端入口（AGENTS §5/§7）。

## 18. 新冲突处理

后续若发现代码与本终稿冲突，按以下顺序裁决并回写本文件新版本（不就地产生第二份设计）：

1. 先判定事实类型（结构/接口 → contracts；运行行为 → 代码+测试；裁决理由 → ADR；流程 → ENG/AGENTS）；
2. 以权威源为准；若权威源本身错误，走对应变更流（Schema 流/API 流/ADR）修正，禁止在业务文档中私改数值；
3. 在 `05` 台账或 `04` 台账登记新编号、证据 SHA 与 close_condition；
4. 本终稿升版时保留版本记录与签署状态。

---

# 第七部分 · 证据索引（抽检锚点）

| 主题 | 锚点（基线 `3e27e98e`） | 来源报告 |
|---|---|---|
| 基线 SHA 与工作树 | `git rev-parse HEAD` = 3e27e98e2395993e8cb5ac480889d9768090617d（2026-12-24 复核） | 01/02/03 卷首 |
| DSAR 五态/冷却期/迁移守卫 | `internal/domain/privacy/dsar.go:21-25,33-45,146-205`；`web/src/pages/privacy/dsar-model.ts:85-96,110-161` | 01 PE-13/14；02 §4.5 |
| 通知 8 态/终态 | `internal/domain/notifications/delivery.go:23-46`；`contracts/schema/80_governance.yaml:855` | 02 ARCH-V3-01 |
| 通知绑定 4 态/部分唯一索引 | `contracts/schema/80_governance.yaml:601-610` | 02 §3.5 |
| 通知领取/租约/死信 | `internal/app/notifications/worker.go:37,246-249,293,580-590`；`internal/infra/mysql/notificationledger/sql.go:125,146` | 02 §2.1 |
| 频控空装配 | `internal/bootstrap/wire_domains.go:159-161`；`internal/app/notifications/publisher.go:149-150` | 02 ARCH-V3-01 |
| Outbox 双模型 | `contracts/registries/state-machines.yaml:287-311`；`internal/platform/outbox/outbox_status.go:20-80` | 02 ARCH-V3-03 |
| 状态机注册表覆盖 | `contracts/registries/state-machines.yaml` 39 聚合；无 dsar/notification/ticket 聚合（2026-12-24 `grep` 复核） | 03 V6；02 §3.5 |
| SEC-005 目标票据与三方案 | `docs/security/binding-lifecycle-security-spec.md:59-60,102,145-153` | 02 ARCH-V3-04 |
| 文档 ID/状态 | 122 份受控文档 front matter（本终稿第 2 节路径表已逐一核对 doc_id） | 03 §2.1 |
| 根过程件与 V35 | `internal/bootstrap/migrate.go:237-238`；根目录 4 md + 1 html | 02 ARCH-V4-03；03 V10 |
| 菜单 IA | `web/src/shared/.../menu.tsx:162-186,287-328`；`web/src/pages/.../infra-routes.tsx:146-147`；`web/src/pages/account/AccountPage.tsx:33-37` | 01 PE-10/16 |
| Provider 七分区 | `web/src/pages/providers/ProviderDetailPage.tsx:262-282`；`contracts/registries/provider-kinds.yaml:29,163` | 01 PE-19；02 ARCH-V2-09 |
| 会话撤销遗留 | `internal/app/auth/revoke_other_sessions.go:13-54`；`internal/infra/postgres/sessions/sql.go:217-223` | RL-X01；03 §5 |
| 报告/台账 | `01` PE-01~22/D1~D7；`02` ARCH 21 条/D-1~D-9；`03` V1~V12/N1~N12；`04` RL-001~034/C01~C06/X01~X04 | 全部 |

*本终稿由联合评审小组组长收敛；任何与受控权威源的冲突，按第 18 节处理。签署状态见 [07-signoff-sheet.md](./07-signoff-sheet.md)。*
