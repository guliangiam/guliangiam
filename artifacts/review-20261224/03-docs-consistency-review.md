# 03 · 文档完整性 / 一致性 / 可维护性专项评审（跨职能联合评审）

- 评审日期：2026-12-24（沙箱时区 +08:00）
- 评审角色：文档工程师（专项小组成员；只读评审，**未修改、未提交基线仓库任何受控文件**）
- **评审基线**：`/home/trae/iam-launch-20261223/bundles/push-final.bundle`（sha256 `4555c7686f491fdab85e7bf5580828c832cb7622714cd967ecb07fb1bc66f044`，与 bundle 旁 `.sha256` 一致），`refs/heads/develop` = **`3e27e98e2395993e8cb5ac480889d9768090617d`**（提交信息 `merge: 合入远端 develop 4d4e7c7（删除 .attachments 高校方案 txt）`）。
- **取证树**：从 bundle 克隆的只读工作树 `/home/trae/iam-launch-20261224/work/baseline`（分支 develop，HEAD=3e27e98e，核查结束 `git status --porcelain` 为 0 行）。本报告全部 `文件:行号` 均对应该树；**不要用交付工作区 `/workspace/guliangiam-cna4zff1`（HEAD `43f4ec2`，另一条旧快照线）按行号复核**。
- 复核的历史报告：
  - `/home/trae/iam-launch-20261223/02-docs-audit.md`（基线 `e3a221f`，27 项：B1-B2、H1-H7、M1-M10、L1-L8），本报告简称 **02 报告**；
  - `/home/trae/iam-launch-20261223/03-code-design-gap.md`（同基线 `e3a221f`，P0×8 / P1×12 / P2×8），本报告简称 **03 缺口报告**。
- 评审方法：①全量解析 `contracts/registries/doc-ids.yaml` 与 122 份 front matter；②实跑文档/追溯/错误语义门禁并记录真实退出码；③对 02 报告 27 项逐条在新基线重新取证；④对 03 缺口报告 P0/P1 项做代码侧状态抽查；⑤对 12-24 新增四份文档（REL-005、SEC-005/006/007）做专项完整性与交叉一致性审查；⑥主审对子代理取证的关键结论（技术决策同文矛盾、pnpm 版本、导航表、REL-005 全文、gen 脚本、迁移注册、错误语义门禁）逐条 Read/Shell 复核。
- 限制：未运行全量 `go test ./...`、前端构建/覆盖率与真实 PostgreSQL/Redis/E2E；这些证据引用自 `/home/trae/iam-launch-20261223/INTEGRATION-REPORT-20261224.md`（其最终 HEAD 为 `f984db58`，早于本基线合入的 #22~#25 文档/修复提交，引用时已注明）。本报告是**文档维度**结论，代码/测试事实仅用于判定"文档与代码是否一致"，不替代测试与安全专项报告。

---

# 一、总体结论

1. **结构治理层继续保持全绿，且在本基线修复了 02 报告唯一的代码侧阻断 B2。** 122 份受控文档与 `doc-ids.yaml` 一一对应（0 未注册、0 缺失、0 ID/路径交叉）；8 项文档门禁与 `gen_traceability.py --check`、`check-error-semantics.py`、`check-doc-facts.sh` 在本基线实跑全部 exit 0；02 报告 B2 的 V35 未注册与 9 个 400 语义站点已由 `a3f9ee64`/`e22cf588`（V35 注册与 DROP INDEX 限定符）和 `90dc2a85`/`c0f9bb91`（400→422 与字段级 details）修复，迁移门禁新增"文件集合↔切片注册集合双向对账"（`scripts/check-migrations.sh:535-551`），原门禁盲区已补。
2. **但 02 报告的文档侧问题在本基线几乎原样保留：27 项中仅 B2 完全关闭、L8 部分修复，其余 25 项（B1、H1-H7、M1-M10、L1-L7）全部仍 open 或待裁决。** 从 `e3a221f` 到 `3e27e98e` 的文档变更仅 17 个文件，其中 4 份是 12-24 新增的高校评审专项文档（REL-005、SEC-005/006/007），其余多为 front matter 上下游闭合与生成物刷新；02 报告点名的失实当前态段落（通知六篇、F7/F8 四份报告、280/230/165/V28/V33/780 计数簇、OPEN-API-126 旧单元格、幽灵 SHA 等）**没有任何一篇被升版纠正**。评估过的 `guliangiam-docs-fix-35b99c65.bundle`（34 个文档文件）因 4 处冲突且与 SEC/REL 追溯交叉被整合线跳过（见 INTEGRATION-REPORT §3），其有效内容需要文档工程师按本报告台账重新落地，不能直接合并。
3. **新基线出现一批新的完整性/可维护性问题（本报告编号 N1-N12）**，集中在：①12-24 四份新文档"注册了 doc_id、闭合了上下游"，但**未进入 `docs/README.md` 七阶段导航、未写 CHANGELOG、`doc-ids.yaml` 的 `updated` 时间戳停留在 2026-12-20**；②版本记录表秩序系统性失范（21 份 front matter version 与表末行不一致，含重复版本行、无说明跳号、22 处日期倒挂），而 `check_sdlc_docs.py` 只做子串存在性校验，门禁全绿但发现不了；③签署容器与责任倒置——122 份文档 `approver` 全为 `null`（另 1 个 `approver: null` 命中来自 `document-templates.md` 模板示例，合计 grep 123 行），TST-004 测试报告与 SEC-001~004 审计报告无签署/批准容器，新增 SEC-005/006/007 规格本身无签署章，反而是其下游 REL-005 带 6 行空白签署表；④导航孤儿在 DES-013 之外新增识别出 GOV-002、SEC-000 两个索引型孤儿，根 README 七阶段表没有"安全审计"阶段行。
4. **双向追溯"文档内"闭环已相当成熟，但"文档→代码/路由/表→测试/门禁→证据"的跨层映射尚未建立。** 现有 RTM（312 REQ / 258 AC / 47 ADR / 138 OPEN 锚点扫描）只回答"编号在哪些文档出现"；AC 块内 259 处"验证锚点"仍是自由文本，`open-items.yaml` 的 `code_reference` 是无存在性校验的长字符串；与此同时 78 个 Go/TS 代码或测试文件已在注释/标识中自然引用 AC 编号，是建设双向映射的现成种子。本报告第六章给出可落地的五层映射模型、`traceability.yaml` 扩展方案与五步实施计划。
5. **上线相关的文档结论维持 02 报告判定：文档如实记录了"未评审、未签署、验收 FAIL/NOT_VALIDATED"的真实项目状态，这不是造假，但发布决策链与复验证据在本基线仍未闭环（B1/H6，且新增 REL-005 同样为 draft/空白签署）。** 文档维度不具备把 draft 改 approved、把 FAIL 改写为 PASS 的授权；本报告只给整改台账与验证标准。

### 问题统计（本报告口径）

| 来源 | 阻断/待裁决 | 高 | 中 | 低 | 已关闭/部分关闭 |
|---|---|---|---|---|---|
| 02 报告 27 项复核 | B1、H3、H6、H7、M6 共 5 项待裁决 | H1、H2、H4、H5 共 4 项仍 open | M1-M5、M7-M10 共 9 项仍 open | L1-L7 共 7 项仍 open | B2 已修复；L8 部分修复 |
| 本次新发现 N1-N12 | 0 | 4（N1 导航/登记缺口、N2 版本秩序、N3 签署容器、N4 跨层追溯缺失） | 5（N5 RTM 口径、N6 迁移口径簇、N7 术语、N8 根目录/工件治理、N9 门禁断言、N10 新文档内容交叉） | 3（N11 品牌中文名、N12 模板双 approver 噪声等，见台账） | — |

> 等级定义沿用 02 报告：**阻断**=使候选基线不具备上线/验收条件或发布决策链缺失；**高**=受控文档与当前代码/契约直接冲突、证据链不可复验或 SDLC 关键治理缺失；**中**=局部过期、计数/元数据漂移、同文矛盾、覆盖缺口；**低**=文字、排序、导航、工具维护性。

---

# 二、评审覆盖与机器门禁实测

## 2.1 全量文档资产盘点（逐份解析结果）

- `docs/` 下 Markdown **156 份**；其中 **122 份**带可解析 YAML front matter（键名为 `doc_id`），34 份无 FM（`docs/traceability-matrix.md`、`docs/design/frontend/registry.md` 两个索引/生成物页 + `docs/generated/` 下 32 份生成物，生成物按 AGENTS 契约不手改）。
- `contracts/registries/doc-ids.yaml`：`version: 1`、`updated: '2026-12-20'`（`:13`）、`active:` **122 条**、`planned: []`；阶段码覆盖 GOV/BIZ/REQ/ARC/DBD/DES/ENG/TST/OPS/REL/SEC/ADR。
- 三方一致性（脚本化交叉核对）：注册 path 全部存在且 FM `doc_id` 一致 = **122/122**；docs 下有 FM 但未注册 = **0**；重复 id/path = **0**；FM `title` 与注册 title 不一致 = **0**。
- 家族分布（doc_id 段）：ADR 47 条（ADR-000 索引 + ADR-001~046 共 46 份决策）、ARC 9、BIZ 2、DBD 8、DES 17（DES-001~017）、ENG 8（含 ENG-007 映射到 `docs/GuliangIAM-开发规范.md`）、GOV 2、OPS 7、REL 5、REQ 5、SEC 8（SEC-000 + SEC-001~007）、TST 4，合计 122。
- FM 字段面：`owner` 空 0；`baseline` 空 0（取值分布 `e62079af`×114、`b1d9942`×4（REL-005/SEC-005/006/007）、完整 `9b93ddaf…`×3（DBD-008、DES-017、ADR-045）、完整 `1a8d1d94…`×1（ADR-046）；五个 SHA 均 `git cat-file -t` 可解析）；`classification` 空 0；`upstream` 空 49（46 ADR + GOV-001 + ENG-001，ADR 按自身编号治理允许）；`downstream` 空 59（46 ADR + 12 个非 ADR 叶子 + 计数差 1 为 ADR-000 索引口径）。
- 状态与批准：FM `status` = **draft×121 + in_review×1**（唯一 in_review 为 GL-IAM-DBD-008 `docs/database/notification-model-proposal.md:5`）；**122 份 `approver` 全部为 `null`**（`grep -rh '^approver:' docs` 另在 `docs/engineering/document-templates.md` 模板示例命中 1 行，共 123 行 null，非真实文档批准）；`docs/adr/ADR-*.md` 46 份全部 `status: draft`。

## 2.2 门禁实测（本基线工作树，真实退出码）

| 门禁 | 退出码 | 实测摘要 |
|---|---|---|
| `python3 scripts/check_sdlc_docs.py --root docs` | 0 | PASS：75 份 SDLC 受控文档（ADR/generated/RTM 按规则跳过） |
| `python3 scripts/check-doc-ids.py` | 0 | PASS：doc-ids 122 条，扫描文档 122 份，七条断言 |
| `python3 scripts/gen_doc_ids.py --check` | 0 | 122 active / 0 planned 零差异（**不校验 `updated` 时效**） |
| `python3 scripts/check-doc-links.py` | 0 | 625 个相对链接，0 断链 |
| `python3 scripts/check-doc-anchors.py` | 0 | 267 处章节引用可解析，无重复章节号 |
| `python3 scripts/check-doc-ac-anchors.py` | 0 | 21 前缀 / 258 AC 锚完整 |
| `python3 scripts/check-doc-reciprocity.py` | 0 | 122 份双向闭包，0 对豁免 |
| `python3 scripts/check-ac-traceability.py` | 0 | AC↔RTM 双向完备 |
| `python3 scripts/gen_traceability.py --check` | 0 | 312 REQ / 16 DESIGN / 258 AC / 47 ADR / 138 OPEN 锚点扫描，未定义引用 0，零差异 |
| `python3 scripts/check-doc-redlines.py` | 0 | 0 命中 |
| `python3 scripts/check-docs-root.py` | 0 | docs 根仅 4 份正式入口 |
| `python3 scripts/check-error-semantics.py` | 0 | `no semantic invalid_argument site remains … pending 0`（02 报告 B2-2 已关闭） |
| `bash scripts/check-doc-facts.sh` | 0 | 文档事实门禁通过（**旧数字拦截名单未扩充，见 N7/RL-32**） |
| `bash scripts/check-migrations.sh` | 0 | 迁移链完整；已含注册集合双向对账（`scripts/check-migrations.sh:535-551`） |
| `go test ./internal/platform/db/ -run TestEmbeddedMigrationSetPlansCleanly -count=1` | 0 | 旧红用例已转 PASS |
| `go test ./internal/bootstrap/ -run 'TestMigrationsDeclareContiguousStructureChainAndSingleDataBaseline|TestStructureSchemaFilesAreRegistered' -count=1` | 0 | 旧红用例已转 PASS |

未在本评审沙箱复跑：全量 `go test ./...`、`check-generated-zero-diff.sh`（依赖 `web/node_modules`）、前端四门禁与 `test:coverage`、真实 PG/Redis 类门禁。INTEGRATION-REPORT §5 记录合并树 `f984db58` 后端全量 497 包 ok、22 项生成零差异、前端 typecheck/lint/build 与 4 项前端门禁 PASS（覆盖率在 virtiofs 沙箱有 3 个超时型 flake，隔离复跑 37/37）；#22~#25 后续合并的文档/测试改动未再取得全量证据，属发布证据链待补项（并入 RL-01/RL-02）。

---

# 三、完整性核查（章节 / 版本记录 / 签署栏 / 导航 / 新文档）

## 3.1 必备元数据与章节：结构完整，门禁有效；但版本记录与签署是盲区

- ENG-001（`docs/engineering/document-control.md`，GL-IAM-ENG-001 v1.1.2）要求的 11 个 front matter 键、唯一 doc_id、SemVer、owner/approver 分离、可解析 baseline、六类证据标签、上下游闭包、related 路径存在、核心制品标题 token、不可裁剪内容等，由 `check_sdlc_docs.py`/`check-doc-ids.py`/`check-doc-reciprocity.py` 等固化，实测无结构性缺项；抽查 BIZ-001/002、REQ-002/003、DES-003/009、ADR-001/039、DBD-002/004、ARC-002 共 12 份，owner、related、版本表均齐备。
- **版本记录表 122/122 存在，但门禁只校验表头与"version 子串存在"**（`scripts/check_sdlc_docs.py:214-215`），不校验当前行位置、行序、日期顺序、跳号、FM version 与表内最高版本一致性。ENG-001 `:65` 仅规定"`version` 与正文版本表当前行必须一致"，未规定行序，导致"升序追加（当前行在末行）"与"降序前插（当前行在首行）"两种惯例并存。这是 N2 一类问题的工具根因。

## 3.2 N2：版本记录秩序失范清单（本次全量逐表比对）

> 说明：纯"降序前插"（FM=首行版本、末行为旧版）是惯例差异，不单列问题；下列为**实质性错误**（FM 落后、当前行插错位置、重复行、无说明跳号、日期倒挂）。

1. **FM 版本落后于自身版本表（硬冲突）**：GL-IAM-DBD-001 `docs/database/README.md:4` `version: 1.0.3`，而版本表 `:49` 已有 `1.0.4 | 2026-12-20` 行且评审列写"数据库评审通过（DBA）"；该行与 FM `status: draft`（`:5`）、`approver: null`（`:7`）及 DBD-008 仍 `in_review` 的状态形成三方张力（延续 02 报告 M9/H3，未修）。
2. **当前版本行被误插到第二行、表序错乱**：
   - GL-IAM-GOV-001 `docs/README.md:4` FM 1.0.7；版本表 `:34` 起顺序为 1.0.6 → **1.0.7（`:35`）** → 1.0.0…1.0.5，当前行不在表首/表尾任一惯例位置；
   - GL-IAM-DES-014 `docs/design/ux/profile-information-architecture.md:4` FM 1.2.0；表 `:38-40` 顺序为 1.1.1 → **1.2.0（`:39`）** → 1.1.0；
   - GL-IAM-DES-016 `docs/design/ux/provider-unified-entry.md:4` FM 1.1.0；表 `:34-35` 为 1.0.4 → **1.1.0（`:35`）** → 1.0.3。
3. **同一版本行重复三遍**：GL-IAM-DES-015 `docs/design/ux/auth-branding-experience.md:36-43`，1.1.0/1.2.0/1.3.0 在 `:36-38` 与 `:41-43` 整段重复追加；FM `:4` 为 1.3.3，表内却无 1.3.1-1.3.3 行（**FM 高于表内所有行**，与 DBD-001 方向相反）。
4. **无说明跳号**：GL-IAM-SEC-003 `docs/security/audits/functional.md:4` FM 1.10.0；版本表 `:36` 为 1.7.0、`:37` 直接 1.9.0，**缺 1.8.0 且无合并/跳号说明**（延续 02 报告 M5）。
5. **日期倒挂 22 处**：代表 `docs/README.md:36`（1.0.0@2026-12-13 行排在 1.0.7@2026-12-22 行之后）、`docs/design/auth/authentication.md:50-52`（1.1.0@12-24 前插后接 1.0.0@12-13）、`docs/design/ux/profile-information-architecture.md:40,42`、`docs/engineering/document-control.md:32-35`（1.1.2→1.1.1→1.0.0 后，1.1.0 被追加在末行，语义序断裂）、`docs/requirements/non-functional.md:27-28` 等。无晚于 2026-12-24 的未来日期，日期格式全部为严格 ISO `YYYY-MM-DD`（这两点健康）。
6. **复合版本值违反 SemVer 单值口径**：GL-IAM-ENG-007 `docs/GuliangIAM-开发规范.md:4` FM `version: 1.0.1`，版本表 `:46-47` 使用"1.0.0 / V5.0""1.0.1 / V5.1"双编号复合单元格；建议在 ENG-001 明确"FM 用 SemVer、规范正文版本号 Vx.y 放修改说明列"的映射规则。

## 3.3 签署栏：发布容器齐备但零签署；测试/安全证据型文档容器缺失（N3，延续 B1/H6）

- 全仓含真正签署/审批专章或签署表的受控文档仅 **5 份**：REL-001 `docs/release/release-plan.md:85-95`（7 角色全"待签署"）、REL-002 `docs/release/release-record.md:74-82`（Pending/待审批）、REL-003 `docs/release/acceptance-report.md:183-194`（6 行，结论预填"不予验收"但签署全空）、REL-004 `docs/release/delivery-validation-report.md:191-197`（**无签署专章标题**，仅有 5 行签署表，结论预填 FAIL/NOT_VALIDATED）、REL-005 `docs/release/negative-test-acceptance-ledger.md:168-180`（6 行**全空白**，`:170`、`:183` 明确评审前留空，属合规设计）。
- **应有而缺失**：
  - GL-IAM-TST-004 `docs/testing/test-report.md`（v1.17.0 测试执行报告，结论含"保留 FAIL"）**无签署/批准容器**，仅 `:60` 责任表一格"复核待签署"；
  - GL-IAM-SEC-001~004（`docs/security/audits/{code,information,functional,data}.md`）四份审计报告均无签署章，其中 SEC-003 结论仍为不通过、版本表存在跳号；
  - 新增 GL-IAM-SEC-005/006/007 三份安全规格（baseline `b1d9942`）均**无签署/批准章节**，形成"目标规格无批准位、其验收台账 REL-005 反而有 6 行签署位"的容器倒置；
  - OPS-007 `docs/operations/incident-response.md` 应急预案与 OPS-006 `docs/operations/rollback.md` 的生产审批动作仅有职责描述（`rollback.md:90`），无审批记录位（按裁剪原则可不设文档级签署，但建议保留生产操作审批留痕容器）。
- 判定：零签署与 REL-003/004 自陈 FAIL、REL-005"待验证"的真实状态**自洽**，文档没有造假；问题是七阶段准入/准出的**流程留痕载体不完整**，以及 B1 发布决策本身未闭环。关闭条件是真实评审/复验/签署，文档工程师不得代签或批量翻状态（ENG-001 `:57`、REL-005 `:43` 已写明此纪律）。

## 3.4 导航完整性：根七阶段表缺安全行；三个导航孤儿（N4-导航部分，延续 L4）

- `docs/README.md:47-55` 七阶段导航表共 41 个链接：商业 2、需求 6、架构 10、开发配置 7（**未收 ENG-002 `document-templates.md`**，仅 `:91` 正文链接）、测试 4、运维 7、发布 5 个位置中**仅列 REL-001~004 + CHANGELOG，未收 REL-005**（`:55`）。
- 安全阶段没有独立导航行：GL-IAM-SEC-000~007 共 8 份只能经 `docs/security/README.md`（SEC-000）子树到达，而 SEC-000 本身**没有任何 README 正文内链**（根 README 全文无 `security/` 链接）——SEC-000 是 markdown 内链口径下的索引型孤儿。
- GL-IAM-GOV-002 `docs/registries/README.md` 同样无任何 README 链接它，全 docs 唯一路径入链来自孤儿 DES-013。
- GL-IAM-DES-013 `docs/design/refactor/doc-review-plan.md`（v1.10.0）确认仍是 **basename 口径唯一孤儿**：仅在 `docs/README.md:14` front matter `downstream` 与 `:34` 版本记录文字、`docs/design/README.md:59-60` 版本表文字中出现，无正文可点击导航；refactor 目录无 README 索引。
- 12-24 四份新文档的导航现状：SEC-005/006/007 由 `docs/security/README.md:56-58,115-118` 收录并在 `:113-121` 新增"§7 专项规格与验收台账"（含 REL-005 跨域链接），质量良好；但 REL-005/SEC-005/006/007 **均未进入 `docs/README.md` 根导航**，根 README 对四个文件名/doc_id 零命中。

## 3.5 12-24 新文档专项审查（REL-005、SEC-005/006/007）

**值得肯定（建议作为后续专项文档模板）**：

- 四份 front matter 11 键完整、baseline 真实可解析（`b1d9942e` = `merge: chore/release-artifacts release evidence for ac769b05`）、上下游闭合（REQ-005/SEC-000/DES-003/DES-008/REQ-003 ↔ SEC-005/006/007 → REL-005），`check-doc-reciprocity` PASS。
- REL-005 `negative-test-acceptance-ledger.md` 明确"台账不是测试报告、不新增 AC 编号、不预填结果、不代签"（`:38-43`），NEG-01~06 全部映射**既有 AC**（如 `:49-54` 映射 AC-USER/SESSION/TOKEN/TENANT/RLS/IDEM/PROTO/COV 系列），并对 NEG-04 诚实标注"基线不存在 `/api/v1/lims/*`、`/api/v1/hrms/*` 路由，不存在可独立承载的逐号 IAM AC，不得虚构 AC 编号"（`:120`）；证据等级沿用 SEC 导航 L1-L6，证据归档与脱敏要求可执行（`:160-166`）。
- SEC-006 `revocation-propagation-matrix.md` 严格区分契约事实与目标 SLA：`:162` 数值统一引用 `lifecycle.yaml`/`short-lived-state.yaml`/`data.md`，`:163` 明确"slo.yaml 未登记撤权传播时延数值，不存在已登记 SLO"，`:164` 把高校方案"P95<5 分钟/高风险<30 秒"标注为`[外部输入]`候选而非产品承诺；S-13 按 SID 级联缺口保持"待动态验证"（`:137,140-143`），与代码侧抽查一致（`internal/app/sessions/revoke_other_sessions.go:13-54` 仅 `RevokeByUserExcept` + SSF + 审计，无 refresh family 撤销调用；PG 实现 `internal/infra/postgres/sessions/sql.go:217-223` 仅 UPDATE sessions 行；`refresh_tokens` 表无指向 sessions 的外键，family 撤销在 `internal/app/tokens/refresh_token.go` 自管——是否经会话活性间接收敛仍需动态取证，对应 03 报告 P0-2 与 OPEN-API-102 未关闭）。
- SEC-007 `compliance-claims-baseline.md:96-111` 主动固化 NCI 红线核查结论（基线无 NCI 端口/适配器/表/路由/前端入口）与"不得宣称已内置/已对接"纠偏表，与 AGENTS.md 不变量及本评审只读检索一致。

**问题（计入 N1/N3/N10）**：

1. 四份均**未写 CHANGELOG**（`CHANGELOG.md` 对四文件名与四个 doc_id 命中均为 0；`:472-473` 的 2026-12-24 条目只记 SSRF/type-safety 等代码修复），与 AGENTS.md §2 不变量 8"文档集级变化写入 CHANGELOG"及 ENG-001 `:63` 不符。
2. `contracts/registries/doc-ids.yaml:13` `updated: '2026-12-20'` 早于新增条目的 2026-12-24；`scripts/gen_doc_ids.py:86` 对已存在 `updated` 值原样保留（仅缺失时填今天），`--check` 不校验时效——时间戳失真且工具无门禁。
3. REL-005 `related` 引用 `artifacts/04-security-review.md`（`:26`）与 SEC-005 引用 `artifacts/04-security-review.md`、`scripts/dev/casbin-tenant-ccbupt.sql`：两路径在基线**存在且被 git 跟踪**（`artifacts/04-security-review.md` 已入库），链接门禁 PASS；但 `artifacts/` 同时入库了多个 126MB 级 bundle（如 `artifacts/ci-gates-fixes-63e203aa.bundle`、`db-fold-clean-20261221T205258Z.bundle` 及证据目录），缺少入库规则（见 N8）。
4. REL-005 与 REL-003/004/TST-004 目前**零双向引用**：REL-005 `:21-23,189-190,201-203` 以正向链接引用了三份旧报告，但 REL-003/004/TST-004 正文（v1.17.0，末版本行停在 2026-12-20）没有回链 REL-005；`check-doc-reciprocity` 只管 FM `upstream/downstream`（REL-005 FM `:21-23` 列了相关文件但未声明为 upstream doc_id），正文级"验收文档关系"闭包无门禁。读者从旧验收报告无法发现新台账。
5. SEC-005/006/007 为高校场景目标规格，但其 `owner` 均为"安全负责人（文档工程师代笔）"、无业务/校方责任人字段；REL-005 签署表有"业务/校方代表"行（`:179`），规格本身却无校方策略输入的版本/来源登记位（SEC-006 `:48,164` 的外部 SLA 仅行文标注），后续重签时建议补"外部输入登记"小节。

---

# 四、一致性核查（同一事实的表述 / 计数 / 状态 / 日期 / 术语 / 边界）

## 4.1 02 报告 27 项在新基线的逐条复核结论

> 完整证据（含 file:line 与实跑输出）见配套台账 `04-doc-remediation-ledger.md`；本节给复核总表与关键变化。

| 02 编号 | 新基线状态 | 复核要点（基线 3e27e98e） |
|---|---|---|
| B1 发布四件套 draft/零签署/FAIL | **仍 open（待裁决）** | REL-001 `release-plan.md:5,7,89-95`、REL-002 `release-record.md:84,103`、REL-003 `acceptance-report.md:56,190`、REL-004 `delivery-validation-report.md:54,194` 措辞与行位基本未变；REL-005 加入后仍 5 份发布文档零真实签署，且旧四文未引用 REL-005 |
| B2 迁移链/错误语义红灯 | **已修复（代码+门禁）** | V35 已注册 `internal/bootstrap/migrate.go:238`；两个旧红 Go 测试实跑 PASS；`check-error-semantics.py` exit 0；`check-migrations.sh` 新增注册集合双向对账。**文档侧 CHANGELOG 未登记该修复（转入 RL-20/M8）** |
| H1 F7/F8 已修但四份报告仍写"待修/43-43" | **仍 open** | `test-report.md:50,130-131,156`、`acceptance-report.md:190`、`delivery-validation-report.md:181,194`、`functional.md:106,121` 均无 12-23/24 升版行（四文件 `2026-12-2[34]` 命中 0）；代码修复锚点仍在（`consent_service.go:40`、`actions/service.go:146`） |
| H2 通知子系统六篇失实 + ARC-009 同文矛盾 | **仍 open** | `ADR-045-...md:23,31`（"均未落地/无 SKIP LOCKED"）、`technology-decisions.md:89`（DCR-02 承认代码事实）vs `:131`（索引行仍写"均为目标态"）、`runtime-and-modules.md:81`、`security-architecture.md:112`、`notification.md:649,812`、`physical-model.md:245` 原样保留。复核补充（避免过度判定）：段落并非逐字未动——`security-architecture.md:112` 首句已更新 access_token 字段加密，仅同段后半（config JSONB 明文/收件人原样返回/审计 actor 等写空串/IM 绑定无条件 `verified=true`）保留；ADR-045:31 引用的是旧 worker `ListPendingRetries` SQL，而新组件 `internal/infra/postgres/notificationledger/sql.go` 已使用 `SKIP LOCKED`、V34 已建 `notification_deliveries/notification_delivery_attempts` 与租约列（`db/postgresql/V34__notification_channel_bindings_notification_channel.sql:281,358`），文档未区分"旧通知 worker"与"新投递台账组件"，这是同文矛盾与读者误判的直接来源 |
| H3 DBD-008/ADR-045 状态与"评审通过"措辞矛盾 | **待裁决** | DBD-008 `:4-7` 仍 in_review/null；ADR-045 `:5,7` draft/null 而版本表 `:20` 保留"数据库评审通过（DBA）"；DBD-001 `:4` 仍 1.0.3 而 `:49` 有 1.0.4"评审通过"行 |
| H4 280 REQ/230 AC 旧计数、导航漏 NOTIF/PDX、生成器前缀 | **仍 open** | `requirements/README.md:60`（280/274/P0 84…）、`:157`（追溯仍列待确认）、`:161`（§9 导航止于 EXT）；`acceptance-report.md:67,98`、`test-report.md:102`（280/230）；RTM 生成物 `traceability-matrix.md:22,24` 为 312/258；`gen_traceability.py:493` 前缀串仍为旧 21 族（缺 NOTIF/PDX，实际 REQ 前缀统计行也未列 NOTIF/PDX，见 4.2） |
| H5 幽灵 SHA 8df1442 与仓外证据路径 | **仍 open（次数 17→16）** | `grep -rn 8df1442 docs` = 16 行/6 文件（`acceptance-report.md:185,193`、`delivery-validation-report.md:121,155,182,189,193`、`test-report.md:57,79,124,156`、`security/README.md:107`、`functional.md:54,96`、`threat-model.md:180,187`），该树 `git cat-file -t 8df1442` 仍 Not a valid object；无 `bcceaaa7/cadcdca8` 来源映射；`/trae/shared/agv2_...` 仓外路径 3 处（`delivery-validation-report.md:143`、`functional.md:60,113`）；含 `.trae/documents` 具体路径的文档由 13 升至 15 |
| H6 全量零批准/ADR 全 draft/无纪要 | **待裁决（数量随新文档上升）** | 122 份 FM approver 全 null；46 ADR 全 draft；新增 REL-005/SEC-005/006/007 同样 draft/null；无独立评审纪要入库 |
| H7 仓库根未受控过程件 + 折叠 Runbook 风险 | **待裁决（过程件增至 4 份 md + 1 html）** | git 跟踪的根目录过程件：`P0-P1-ARCHITECTURE-DESIGN-20261222.md`、`dev-baseline-fold-design-2026-12-21.md`（+同名 144KB html）、`g3-isolation-c1-merge-review.md`，以及**新增** `03-code-design-gap.md`（即 03 缺口报告被复制进仓库根，其 `:3-7` 自标 e3a221f 基线并引用仓外 `/workspace/guliangiam-vhrayzkj`、`/tmp` worktree）；`GL-IAM-REVIEW` 在 doc-ids 注册 0 条；`ADR-046-...md:31` 仍以裸文件名引用 P0-P1 件；fold 件已升 v1.1 但无"未批准/禁止直接执行/已被 V35 注册超越"横幅，其 `:9` 仍以"链尾 V34、无 V35 对象"为前提，与基线 V35 已注册冲突 |
| M1 OPEN-API-126 同文状态打架 | **仍 open（范围收窄为 8 处当前态汇总单元格 + 历史行指引）** | 专用明细行与签署行已更新为关闭：`acceptance-report.md:172`（整行 A+B+C+D 证据 +"**已关闭（`closed: true`）**"）、`:192-193`，`delivery-validation-report.md:163,181,193`，`functional.md:102,111`，`test-report.md:39,148`，与 `open-items.yaml:1413-1414`（`status: closed`）一致；但同一批长表格/结论段的当前态单元格仍残留"保持 open/开放"短语共 **8 处**：`acceptance-report.md:133`（行尾"④ 缺脚本、无 shifted_ptype 指标"）、`:171`，`delivery-validation-report.md:125`（与 acceptance:133 同段旧文本）、`:130`（FAIL 结论段"故保持 open"）、`:142`（状态矩阵"OPEN-API-126 开放"），`functional.md:73,101`（同一单元格内"已关闭（E2E+DB 双层）；OPEN-API-126 保持 open"自相矛盾），`test-report.md:129`。另：`threat-model.md:188-192` 复评时间线与各文档版本记录表（如 `acceptance-report.md:42-45`）中的"保持 open/开放"属追加式历史记录，且 threat-model `:198` 已有 A+B+C+D 闭环行，不应改写；如易混淆可在历史行末加"后续已于 `e7333a0a` 关闭，见 :198"指引 |
| M2 旧计数簇（165 表/V28/V33/780/565/230） | **仍 open** | `system-overview.md:105`（165 张）、`gap-register.md:71,197`、`db-takeover-plan.md:47,84,117,276`、`physical-model.md:176,205`、`operations/deployment.md:342`、`delivery-validation-report.md:89,118`（780/565）、`design/refactor/roadmap.md:137`（780 operation 分母与 80% 目标原文）、`design/refactor/doc-review-plan.md:120,330`（780/230）、`security/audits/data.md:45`（165）；基线实测 175 表、V1~V35 共 35 个迁移、801 operationId/583 paths |
| M3 front matter baseline 与编写基线脱节/双基线 | **仍 open** | 114×e62079af 等 5 类分布；四处现在时双基线未消：`database/README.md:8` vs `:158`（b90e114）、`physical-model.md` FM vs `:176`、`development-environment.md:46`（带 caveat）、`adr/README.md:8` vs `:29`（983e9b5）；"未随当前基线重签"仍仅见于 `document-control.md:59` 规则文本 |
| M4 REL-001 pnpm 版本事实错误 | **仍 open** | `release-plan.md:81` 仍写"主 CI 固定 **12.18.0**、packageManager 声明 **12.29.0**"；实测 `.github/workflows/ci.yml:40` `FRONTEND_PNPM_VERSION: "12.29.0"`、`web/package.json:83` `"packageManager": "pnpm@12.29.0"`，仅 `.github/workflows/release.yml:56,101` 固定 pnpm 10 属实 |
| M5 SEC-003 跳号/43-43/交叉引用过期 | **仍 open** | `functional.md:36-37` 缺 1.8.0；`:106` 仍 E2E 43/43；`security/README.md:104,107` 仍 43/43 与覆盖 4.23%；`acceptance-report.md:129` 引用"SEC-003 1.7.0"而实际 FM 1.10.0（注：SEC-000 自身已升 1.11.0 并新增 §7） |
| M6 80% 覆盖率门槛口径与 68.97% 一次性值 | **待裁决** | `test-report.md:99,104`、`acceptance-report.md:56,185`、`delivery-validation-report.md:54,105` 沿用 538/780=68.97%；分母已变 801 且 F7/F8 后未同口径重扫；operation 覆盖率 80% 门槛的批准出处仍未在注册表/Makefile 找到 |
| M7 AC-PDX-003/005/006 时态错位 | **仍 open（微调）** | `acceptance-criteria.md:3106` AC-PDX-006 仍写"**新增**端点/env/错误码/权限或审计事件必须走 W-10/W-14"；PDX-003（`:3056`）、PDX-005（`:3084`）状态仍"目标验收，未执行"，未补存量实现锚点（仅 PDX-003 状态语新增"不新增用户偏好表"） |
| M8 CHANGELOG 漏 V35/error-semantics 修复 | **仍 open** | `grep -c V35 CHANGELOG.md` = 1，唯一命中 `:472` 是 SSRF 条目对修复前红态的叙述；`a3f9ee64/e22cf588/90dc2a85/c0f9bb91` 四个修复 SHA 与 9 站点 400→422 均无产品变更条目 |
| M9 DBD-001 FM 1.0.3 落后版本表 1.0.4 | **仍 open** | `docs/database/README.md:4` vs `:49`（详见 N2-1） |
| M10 AI 网关映射"待核定"/stable-ids.json 仓外 | **仍 open** | `acceptance-criteria.md:2604` §13 标题仍"REQ 映射待核定"；`stable-ids.json` 全树不存在；`requirements/README.md:60` 仍引其 274 条优先级；`test-strategy.md:108` 仍称"旧 stable-ids.json"；NOTIF/PDX 未入优先级口径 |
| L1 DBD-006 重复旧版本表 | **仍 open** | `gap-register.md:213-221` 第二张表止于 1.2.4，主表 `:32-42` 已至 1.4.0 |
| L2 REQ-001/REQ-004 无落点占位语 | **仍 open** | `requirements/README.md:39` 同短语重复两次；`requirements/data.md:35` 句尾"版本库外过程证据（未纳入仓库） §1" |
| L3 TST-001 版本行乱序 | **仍 open** | `test-strategy.md:51-54` 仍 1.0.3→1.0.0→1.0.1→1.0.2（按新口径属行序惯例问题，见 N2） |
| L4 DES-013 导航孤儿 | **仍 open** | 见 §3.4（并新增 GOV-002/SEC-000 两个孤儿识别） |
| L5 `.trae/documents` 路径标注不一致 | **仍 open（13→15 个文档）** | 具体文件名仍写入证据格（如 `acceptance-report.md:56,185` 的 `openapi-126-audit-2026-12-20.{txt,json}`）；REL-005 `:164` 给出了合规写法范例（"过程性排查记录写入 `.trae/documents/` 或被版本管理接纳的证据目录"，不写具体分发路径），可作为批量整改口径 |
| L6 `gen_traceability.py:493` 前缀硬编码 | **仍 open** | 该行仍为 21 个旧族，缺 NOTIF/PDX；`--check` 只校验生成物零差异 |
| L7 手写易变计数根因未治理 | **仍 open** | `check-doc-facts.sh` 未扩充旧数字/无 as-of 现在时计数拦截；280/230/165/V28/V33/780/565/12.18.0 均仍在 |
| L8 `docker-entrypoint.sh` 注释失实 | **部分修复** | 命令字转发已修（`docker-entrypoint.sh:19-21,88-95` 兼容前导 `migrate` 并 shift）；但 `:7-8` 头注释仍称"APP_ENV != production 时自动迁移/播种"，与 `:111-123` 非生产仍需 `AUTO_MIGRATE/AUTO_SEED` 真值（默认 false）不符 |

## 4.2 本次新发现的一致性/口径问题

- **N5 RTM"开放项 138"统计口径误导**：`docs/traceability-matrix.md:26` 统计行写"开放项 **138**"，但同一生成器扫描日志为"OPEN: 138 个锚点"（**出现次数**口径，docs 内 OPEN 编号总出现 630 次），去重后唯一 OPEN 编号 = **136**，与 `open-items.yaml` 注册总数 136 完全一致（脚本化双向集合差为 0：docs 引用未注册 0、注册未被 docs 引用 0）；其中 `status: open` **44** 条、closed 92 条。统计行标签"开放项"把 92 条已关闭项也计入 138，且与 RTM 自身去重口径、注册表状态均不同源，容易在发布评审中被误读为"138 个未闭风险"。建议统计行拆成"OPEN 锚点出现次数 / 唯一编号 / 其中 open / closed"四列，或改标签为"OPEN 引用锚点（含已关闭历史引用）"。
- **N6 迁移数量口径簇在 V35 落盘后产生新撞义**：基线磁盘事实 = `db/postgresql/V1__…V35__….sql` **35 个**前向迁移（`internal/bootstrap/schema_sql/` 嵌入副本同为 35），V35 已注册执行链；但文档群并存四种口径：①`db-takeover-plan.md:117`"V1–V33 共 33 个前向脚本"（其 FM baseline `e62079af` 当时属实，属时点证据但现在时未标注）；②同文件 `:141`"migrate verify PASS：35 个迁移单元"（含 data V1/V2 账本单元），同篇 33 与 35 并列无脚注；③`gap-register.md:71`"V1–V33（33 前向）…账本 35 单元"；④`notification.md:901`"本批不手填 **V35**"中的 V35 本是"假设的下一个版本号"（该文 baseline `9b93ddaf` 时 V35 尚不存在），基线已有真实 `V35__notification_deliveries_notification_suppressions.sql`，占位编号与真实迁移撞义，读者无法判断该禁令指向。建议统一加"截至 `<SHA>/<日期>`，当前 V1–V35；历史时点数值保留并加 as-of"，并把 notification.md 的占位改为"下一个可用版本号（写作时为 V35，当前已被占用，以生成器分配为准）"。
- **N7 术语不统一（账号/账户 + 中英文品牌）**：
  - "账号/账户"在 10 份受控文档同文混用（账号 37 文件/140 次、账户 17 文件/74 次）；典型为 GL-IAM-DES-014 标题与 H1 用"**账户**中心"（`profile-information-architecture.md:3,34`）而同文版本记录 `:38,40` 用"**账号**属性"；`acceptance-criteria.md` 账号×11/账户×4（`:40` vs `:766`）。建议在 ENG-001 或术语表固定：登录凭据主体用"账号（account/credential）"、资源与资料实体用"账户/用户资料（user profile）"，并给一次性替换对照表（纯文档批次，需各域 owner 确认语义，不可全局 sed）。
  - 中文品牌名"谷梁"在 `docs/` 零出现（仅 `GuliangIAM` 15 文件/27 次），而根 `AGENTS.md:1` 标题使用"谷梁IAM"；建议在术语表登记"谷梁IAM = GuliangIAM（文档正文统一 GuliangIAM，中文叙述可写'谷梁 IAM'）"，避免未来中文名分叉。
  - 高歧义组"租户/组织、tenant/organization"（租户 102 文件/975 次、组织 83 文件/442 次）在规范层已有双层定义（`AGENTS.md:46` 可信租户、`docs/GuliangIAM-开发规范.md:123-125`），未发现会导致错误实现的冲突；建议术语表显性固化"**租户=隔离边界（tenant/organization 可信解析后的 organization_id），组织=租户内树结构单位**"，消除 ADR-010 `:28`"可信组织/租户维度"这类并列读法。
- **N10 新文档内部交叉小缺口**：REL-005 `:49` NEG-01 映射 `AC-COV-005`、NEG-06 映射 `AC-COV-013/015` 等 COV 前缀 AC，门禁 `check-doc-ac-anchors` 实测通过（锚点存在），但 COV 族在 RTM 统计前缀行（`traceability-matrix.md:23`）未被枚举（与 NOTIF/PDX 同类的前缀枚举过期，并入 RL-06/RL-31）；SEC-006 `:140` 出现"固化 L4/L5 测试"但未给测试函数锚点（机制落地后由映射补齐，见第六章）。
- **N12 模板噪声**：`docs/engineering/document-templates.md` 含 2 个 `approver:` 行（真实 FM 示例 + 模板内示例），导致全仓 approver 计数 123 与受控文档数 122 不一致；建议模板内示例值用 `approver: <null 或 批准后填写>` 占位并被 `check_sdlc_docs` 计入白名单，避免统计口径噪声。

## 4.3 系统边界与权责一致性（未发现违规表述）

按 AGENTS.md 不变量与 ADR-039 上下文边界专项核查，**未发现 docs 现行表述与契约冲突**：

1. **启动/迁移/种子**：全部文档一致强调默认关闭、flag>env>default、seed 隐含 migrate、生产哨兵拒绝、完整性严格默认（`GuliangIAM-开发规范.md:107`、`ADR-021:30`、`system-overview.md:88`、`configuration-management.md:82,128`、`development-environment.md:77,101,108`、`deployment.md:87,245,295`）；Compose 的 `AUTO_MIGRATE=true` 被明确标注为开发便利层，与裸服务默认值分层说明，不构成矛盾。
2. **生成物禁令**：未发现建议手改 `db/postgresql`、`schema_sql`、前端生成类型的表述；`ADR-022:31` 与 `notification.md:901` 立场正确（后者仅 V35 措辞过期，见 N6）。
3. **种子纪律**：未发现建议新增种子版本；`physical-model.md:183` 与 `ADR-046:91` 正确陈述 V2 data-enrich 历史例外与不可变约束。
4. **NCI 红线**：DES-003 `docs/design/auth/authentication.md:63,200`、AGENTS.md、`docs/README.md:87`、SEC-007 `:96-111` 均保持"仅规划（AUTH-077~080）、未获批准不落地"；只读检索 `internal/`、`web/src/`、`contracts/`、`db/` 无 NCI 端口/适配器/表/路由/注册表条目或前端入口（与 02 报告 §6 一致，本基线仍成立）。
5. **分层/SQL 边界与上下文边界**：`runtime-and-modules.md:61-66` 重述 IAM 控制面 / AI / Commerce 三上下文与平台豁免边界，与 ADR-039、AGENTS.md 不变量 2 一致；未发现 app/transport/domain 写 SQL 的文档指引。
6. **权责矩阵**：ENG-001 `:41-53` 的阶段责任角色（GOV 架构/BIZ 产品/REQ 产品+测试/ARC 架构/DBD 架构+DBA/DES 域技术/ENG 研发/TST 测试/OPS SRE/SEC 安全/REL 发布经理）与 AGENTS.md §4.1 能力矩阵、本次 REL-005/SEC 新文档的"文档工程师代笔、责任角色不变"署名方式一致；未发现文档工程师角色越权代签或代裁决的文本。

---

# 五、03 缺口报告复核：代码-设计差距在新基线的状态（文档视角）

> 03 报告基线同为 `e3a221f`。下表复核其 P0 八项与重点 P1 在 `3e27e98e` 的代码状态，用于判定哪些"差距叙述"已被后续修复超越、文档必须同步。判定基于只读命令/读码，未运行动态测试。

| 03 编号 | 新基线状态 | 代码证据（3e27e98e） | 对文档的影响 |
|---|---|---|---|
| P0-1 DSAR/隐私控制台缺失 | **已修复（前端重建）** | `web/src/pages/privacy/` 存在 10 个文件：`DsarListPage.tsx`、`DsarDetailDrawer.tsx`、`DsarCreateModal.tsx`、`DsarRejectModal.tsx`、`EraseReviewModal.tsx`、`useDsarConsoleController.ts`、`dsar-model.ts` 及测试（合并提交 `5c6a1f62`/`f984db58`，INTEGRATION-REPORT 记 7 端点+56 测试） | 03 报告 §10"❌ 前端缺失"与 REL/TST 当前态叙述已过期；但 REL-003/004/TST-004 未升版回写（H1 同类），隐私控制台也未进入 DES-009 前端 registry 叙述的人工复核（registry 为生成产物，194 路由已含） |
| P0-2 撤销其他会话未级联 refresh family（待证+补） | **仍 open（待动态验证）** | `internal/app/sessions/revoke_other_sessions.go:13-54` 仅 `RevokeByUserExcept`+SSF+审计；PG `sessions/sql.go:217-223` 仅 UPDATE sessions；`refresh_tokens` 无 sessions 外键、family 状态机在 `internal/app/tokens/refresh_token.go` 自管；`OPEN-API-102` 仍 open（`:1159-1163`，残余为特殊入口 E2E） | REL-005 NEG-05（`:127-141`）与 SEC-006 §5.2 已把 S-13/SID 级联正确登记为待验证；文档侧无需改结论，但 03 报告若被引用应标注"待证状态延续，验收容器已建（REL-005）" |
| P0-3 SCIM 深分页/边界 | **部分修复** | limit 钳制已落地：`internal/app/scim/sort.go:10-11` `scimMaxCount = 100`、`:80-94` 超限归一，回归 `internal/app/scim/pagination_boundary_test.go:31`；**keyset 深分页未做**，`OPEN-API-89` 仍 open（`:980-986`，severity 已降 low，明确 OFFSET>10000 性能项与游标裁决前置） | 03 报告 P0-3 的"limit 上限+回归"部分已闭环；"offset 上限或 keyset"转入 OPEN-API-89；SCIM 契约文档（DES-004）下次重签应补 count tooMany 与 100 上限语义 |
| P0-4 SSRF allowlist 产品化 | **大部分修复，OPEN-API-119 保持 open** | 提交 `1bd8e89b`（S-02/S-03/S-04）：`ssrf.CheckDestination/IsIPAllowed/AllowlistRuntimePrivateTargets`、新 env `RUNTIME_ALLOW_PRIVATE_TARGETS`、注册网段 `runtime.private_targets`（元数据 CIDR 恒阻断）；MCP 扫描/RADIUS/SMTP/Syslog/AI Gateway 统一收口；`OPEN-API-119:1324-1333` 仍 open，列明真实靶场、其余 SDK 链、`enableProxy` 授权裁决未完成 | SEC-005/006 与安全报告引用 SSRF 时应同步 2026-12-24 收口事实；OPEN-API-119 不关闭的决策有充分证据，文档应保持其 open 口径（当前一致） |
| P0-5 TOTP 步级防重放持久化 | **仍 open** | `grep last_used_step/last_totp/totp_last contracts/schema/` 0 命中；`20_identity.yaml` 仍仅 `totp_secret` | 03 报告 §2 该差距叙述仍成立；REL-005 NEG-02 重放类用例依赖的 AC-IDEM 不覆盖 TOTP 步级持久化，建议在 SEC-005 或 OPEN 项中显式挂接（若已有 OPEN 编号则补映射，避免台账漏项） |
| P0-6 公共发码用途/挑战绑定 | **仍 open** | `OPEN-API-98` 仍 `status: open`（含④公共发码端点无用途绑定）；未见用途令牌契约 | 03 报告 P0-6"安全评审不通过则降级 P1"的条件仍有效；文档侧 AC-PDX/SEC 规格未发现新增对应用例，建议台账补登 |
| P0-7 DPoP 传播 refresh/client_credentials | **仍 open** | `OPEN-API-121` 仍 open（注册表状态） | 03 报告判定延续；DES-003/ADR-014 的 DPoP Target/Open 口径无需改成已实现 |
| P0-8 通知死信/尝试前端接线 | **已修复（已接线）** | `web/src/pages/notifications/NotificationListPage.tsx:23-25` 导入 `listNotificationAttempts/retryNotificationDelivery`；`:94-102` attempts 查询与带原因 retry mutation；`:343-346,382-383,420` 尝试次数列、"查看尝试"按钮与抽屉 | 03 报告 §8"需核验页面是否已接线，缺则补"的疑问可关闭；但 02 报告 H2 所指通知**设计/审计文档**失实段落仍未更新（代码先行、文档滞后的典型） |
| P1-1 MFA per-type 强制 / P1-2 Step-up 矩阵 / P1-3 邮箱归一 / P1-4 跨租户票据面 / P1-5 Casbin 投影 / P1-6 审计锚定 / P1-7 回执抑制 / P1-8 SSF 管理面 / P1-9 ReBAC 规模化 / P1-10 Provider kind 收敛 / P1-11 E2E+CSRF / P1-12 多方言调度 | **未发现批量关闭证据**；OPEN-API-98/108/109/94/110/111/39/81/78/105/106/112 等抽查均仍 open，open 项总数由 03 报告时的 36 升至 **44**（总条目 136，closed 92；新增含高校评审与 12-24 复核登记） | `contracts/registries/open-items.yaml` 全量 walk 统计 | 03 报告 P1/P2 清单作为启动就绪评估仍基本有效；**注意 open 数量上升不是退化**：02 报告时期注册表为 116 唯一 id（M1 口径），03 报告为 136 条/36 open，本基线 136 条/44 open，新增开放项主要来自安全/高校专项主动登记，应在发布报告中解释口径，避免被误读为质量回退 |

**对两份历史审计总体仍成立部分的判定**：

- 02 报告：方法论、门禁实测、27 项中的 25 项文档侧问题在本基线**全部仍成立**（本报告第三/四章逐项重新取证，行号已更新到 3e27e98e）；其"结构治理健康、语义时效欠债、发布决策链缺失"的总体结论不仅仍成立，且因 12-24 新增文档未走导航/CHANGELOG/签署完整流程而新增了治理债。
- 03 报告：主链路"纯缺失很少、最后一公里与安全语义深度为主"的总体判断仍成立；其 8 个 P0 中 **P0-1、P0-8 已修复，P0-3、P0-4 部分/大部分修复，P0-2、P0-5、P0-6、P0-7 仍 open**；P1/P2 未见批量关闭。03 报告自身作为仓库根未受控过程件（H7/N8）被跟踪进 bundle，其 `:5` 关于旧工作区路径与"无共同祖先"的提示是 e3a221f 时点事实，当前读者需以本报告基线说明为准。

---

# 六、设计文档 ↔ 代码双向映射追溯机制设计（任务 4）

## 6.1 现状资产与断点

```
[文档层] doc_id(122) ── FM upstream/downstream 闭包 ── doc-ids.yaml
   │  （文档↔文档，已闭环，check-doc-reciprocity PASS）
   ▼
[编号层] REQ-xxx(312) / AC-xxx(258) / ADR-NNN(47) / OPEN-*(136)
   │  RTM(gen_traceability.py)：编号 ↔ 出现于哪些 docs 文件（已闭环）
   │  AC 块"验证锚点"259 处：自由文本命令（无结构、无存在性校验）
   ▼
[契约层] contracts/schema/*.yaml（175 表）、registries/*.yaml（29 个注册表）
   │  open-items.yaml code_reference：长字符串列代码路径（无校验、无反向索引）
   │  路由事实：transport 各模块 routes.go + OpenAPI 801 operationId/583 paths（生成）
   ▼
[代码层] internal/**、web/src/**（78 个 go/ts/tsx 文件已自然出现 AC 编号，如
   │  internal/app/auth/logout.go、step_up.go 与若干 *_test.go）
   ▼
[测试/门禁层] go test 函数、tests/e2e、scripts/check-*.py|sh（门禁清单散落在
      AGENTS.md §6、ENG-006、verify-docs.sh、ci.yml，无 AC/REQ 维度的映射）
   ▼
[证据层] CI 运行、隔离 PG 重放、REL/TST/SEC 报告、REL-005 签署表（非机器可读）
```

**三个断点**：①RTM 止于文档文件，不到代码/路由/表；②AC"验证锚点"与 `code_reference` 是非结构化文本，无法做存在性与双向漂移校验；③测试/门禁/运行证据没有以 AC/REQ/NEG 为键的登记，REL-005 的 NEG-01~06 目前只映射到 AC，再往下的"由哪个测试/命令/环境执行"仍靠人工读自由文本。

## 6.2 目标：五层双向映射模型（L0-L4）

| 层 | 键 | 权威源（单一事实） | 映射方向 |
|---|---|---|---|
| L0 文档条目 | `GL-IAM-*-NNN` + 章节锚点 | `doc-ids.yaml` + 各文 FM | doc_id ↔ doc_id（已有） |
| L1 需求/验收/决策 | REQ/AC/ADR/OPEN/NEG | `docs/requirements/**`、`acceptance-criteria.md`、ADR 文件、`open-items.yaml`、REL-005 | 编号 ↔ 文档（已有，扩展 NEG 入生成器） |
| L2 契约与结构 | route operationId/METHOD+path、表名、权限/事件/错误/env key | OpenAPI（路由声明生成）、`contracts/schema/*.yaml`、`contracts/registries/*.yaml` | L1 ↔ L2（**新建**） |
| L3 代码 | Go 包/文件/函数、TS 页面/组件、迁移版本 | 仓库代码（路径存在性 + 符号扫描） | L2 ↔ L3（**新建**） |
| L4 测试/门禁/证据 | 测试函数、E2E 用例、`scripts/check-*`、CI job、证据报告/签署 ID | 测试代码、脚本目录、CI workflow、受控证据文档 | L1/L2 ↔ L4（**新建**，证据状态只读引用 REL/TST/REL-005，不替代签署） |

双向查询目标（示例）：

- 从 `AC-SESSION-004` 下钻：定义（acceptance-criteria.md 行号）→ 关联 REQ/SEC-006/NEG-05 → 路由 `/api/v1/sessions/current/revoke-others`（operationId）→ 代码 `revoke_other_sessions.go:13`、`sessions/sql.go:217` → 测试 `revoke_other_sessions` 相关 `*_test.go` 与 E2E 编号 → 门禁 `check-ac-traceability` → 证据状态"待验证（REL-005 NEG-05 未签署）"。
- 从代码文件/路由反查：该路由承载哪些 AC/REQ、是否有权限点/事件/OpenAPI 登记、被哪些测试与 NEG 覆盖、证据是否在有效期。

## 6.3 扩展点一：`doc-ids.yaml` 与 doc_id 体系（向后兼容的可选键）

当前条目仅 `id/stage/title/path` 四键，`gen_doc_ids.py` 与 `check-doc-ids.py` 的七断言建立在该最小 schema 上。建议**不把代码映射塞进 doc-ids**（避免注册表膨胀与职责混淆），仅增加两个可选治理键：

```yaml
- id: GL-IAM-REL-005
  stage: REL
  title: 上线验收台账……
  path: docs/release/negative-test-acceptance-ledger.md
  evidence_status: pending        # 可选：draft 文档的证据状态摘要，枚举 pending/partial/verified/waived，真实签署后由流程更新
  maps_ref: contracts/registries/traceability.yaml#REL-005  # 可选：指向 L1-L4 映射文件
```

配套修复（N1 工具根因）：`gen_doc_ids.py` 在 active 条目新增/删除时自动 bump 顶层 `updated`（或由 `check-doc-ids.py` 增加"updated ≥ 最新条目日期"断言，存量先写基线再开启）；`gen_doc_ids.py:86` 不应无条件保留过期 `updated`。

## 6.4 扩展点二：新建 `contracts/registries/traceability.yaml`（L1↔L4 机器映射）

建议结构（以 AC/NEG 为主键，允许 REQ/ADR/OPEN 段）：

```yaml
version: 1
updated: '2026-12-24'
# 每条映射只做"引用与定位"，不复制 AC 文本、不复制代码实现；
# 所有引用由 scripts/gen_traceability_map.py --check 校验存在性。
ac_mappings:
  - ac: AC-SESSION-004
    requirement: SESSION-004
    docs: [docs/acceptance-criteria.md#AC-SESSION-004, docs/security/revocation-propagation-matrix.md]
    routes:
      - { method: POST, path: /api/v1/sessions/current/revoke-others, operation_id: revokeOtherSessions }
    tables: [sessions, session_credentials, refresh_tokens]
    code:
      - internal/app/sessions/revoke_other_sessions.go#Service.RevokeOtherSessions
      - internal/infra/postgres/sessions/sql.go#queryRevokeUserSessionsExcept
    tests:
      - { pkg: ./internal/app/sessions/, name: TestRevokeOtherSessions, level: L4 }
      - { file: tests/e2e/http/api-e2e.mjs, case: session-revoke-others, level: L5 }
    gates: [check-ac-traceability.py, check-doc-ac-anchors.py]
    evidence:
      ledger: GL-IAM-REL-005#NEG-05
      status: pending          # pending/verified/waived；不得手填 verified，须有 evidence_ref
      evidence_refs: []        # 受控证据文档版本+章节或 CI 制品 URL（脱敏）
```

约束建议：

1. **生成优于手写**：routes/operationId 从 `openapi/openapi.yaml` 反查存在；tables 从 `contracts/schema/*.yaml` 的 `table_name` 集合校验；code 路径与 `#Symbol` 用 Go AST/TS 符号扫描校验（第一期可先只校验文件存在，符号校验列第二期）；tests 用 `go test -list .`/测试函数正则与 E2E case id 校验；gates 校验 `scripts/` 下脚本存在。
2. **证据状态不由映射文件自证**：`status: verified` 必须带 `evidence_refs`（REL/TST 版本行、CI run、隔离库报告），且校验器与 REL-005 签署表/`approver` 状态做一致性检查（台账未签署时不允许映射标 verified）；`waived` 必须挂 open-items/风险接受编号与到期日（沿用 REL-005 `:170,185` 规则）。
3. **NEG 编号纳入生成器**：REL-005 的 `NEG-01~06` 目前是文档内编号，建议在 `traceability.yaml` 设 `neg_mappings` 段并让 `gen_traceability.py` 识别 `NEG-\d{2}` 锚点（或在 REL-005 稳定后纳入 doc-ids/AC 锚点门禁），防止台账编号被复制漂移。
4. 生成物：新增 `docs/generated/traceability-code-map.md`（由映射 + 扫描结果生成的只读矩阵，按域分组），接入 `check-generated-zero-diff.sh` 与 `verify-docs.sh`；**受控文档只保留概念与人工裁决，全量映射表放生成物**，避免 122 份文档再次出现手写计数漂移（L7 根因）。

## 6.5 扩展点三：RTM 与 AC 锚点的渐进改造

- **RTM（gen_traceability.py）**：
  1. 修复 `:493` 前缀硬编码：改为从 `docs/requirements/**` 表格首列自动发现 REQ 族（当前应发现含 NOTIF/PDX 的实际族集合），`--check` 增加"统计前缀枚举 == 实际族集合"断言（同时解决 H4/L6/N10 的 COV/NOTIF/PDX 漏枚举）；
  2. 统计行 OPEN 口径拆分（N5）；
  3. RTM 增加可选列/分区"代码映射数/测试映射数/证据状态"，数据来自 `traceability.yaml`，未建立映射的 AC 显式列在"未映射"区，而不是让矩阵看似完备。
- **AC 锚点（acceptance-criteria.md）**：保留 Given/When/Then 与自由文本"验证锚点"（可读性），新增**机器可解析尾行**（不破坏现有 markdown 渲染与 `check-doc-ac-anchors`）：
  ```
  <!-- trace: routes=POST /api/v1/...; tables=sessions; tests=./internal/app/sessions/TestXxx; gates=check-ac-traceability -->
  ```
  或第一期直接以 `traceability.yaml` 为唯一机器源、AC 内不增加行内标签，避免双写。**推荐后者**：AC 是需求事实源，映射是治理数据，分离后映射演进不需要升 AC 版本。
- **代码→AC 反向锚定（利用 78 个存量文件）**：先写只读扫描器统计代码注释/测试名中的 `AC-XXX`（如 `internal/app/auth/logout.go` 已出现 `AC-AUTH-008`），产出"代码引用但 AC 未定义"（反向漂移）与"AC 无任何代码/测试引用"（覆盖空白）两份基线；再约定新代码用 `// @ac AC-XXX`、测试用 `TestAC_XXX_...` 或测试头注释登记，存量随 touched 文件渐进归一，**不做大规模无价值重命名**。

## 6.6 与现有门禁/注册表的接线

| 现有机制 | 复用/扩展方式 |
|---|---|
| `check-doc-ac-anchors.py`（258 AC 锚） | 扩展校验 `traceability.yaml` 中 AC 必须存在于 AC 文件；NEG 段校验 REL-005 |
| `check-ac-traceability.py`（AC↔RTM 双向） | 增加第三向：AC↔traceability 映射（第一期 warning，基线建立后 strict） |
| `check-registry-sync.py --strict`（29 注册表/代码引用） | 把 `traceability.yaml` 纳入注册表同步与 `gen_registry_md.py` 投影；复用其"注册表↔代码"双向校验框架 |
| `open-items.yaml` 的 `code_reference` | 不废弃；映射文件以 `open_id` 外键引用，校验 `code_reference` 路径存在性（先 warning 存量长字符串），关闭项必须有提交/证据 SHA（顺带治理 H5 幽灵 SHA：校验引用 SHA 在当前 Git 对象库可达或登记 `imported_from` 来源映射） |
| `check-permission-keys.py`、`check-frontend-coverage.py`（194 路由/75 菜单/178 页面） | route/前端页面映射直接消费其扫描结果，避免重复造扫描器 |
| `check-generated-zero-diff.sh`、`verify-docs.sh`、`.github/workflows/ci.yml` | 新生成物零差异与新门禁按既有模式接入；`RUN_CODE_CHECKS=1` 段增加 traceability 校验 |
| `known-red.yaml` | 映射缺口基线（未映射 AC、失效 code_reference）按既有棘轮机制登记，只降不升，**不得为让门禁绿而放宽**（AGENTS.md 不变量与 INTEGRATION-REPORT §6.3 纪律） |

## 6.7 落地步骤（建议分期，每期独立可验收）

1. **步骤 1（约 1-2 PD，文档工程师+工具 owner，纯只读+规范）**：在 ENG-001/ENG-002 增补"代码映射与证据层级"章节与 `traceability.yaml` schema 草案；冻结 NEG/证据状态枚举；盘点存量（259 验证锚点文本、136 条 code_reference、78 个含 AC 引用的代码/测试文件、801 operationId、175 表、全部 check 脚本），产出缺口基线报告（本报告即其输入之一）。
2. **步骤 2（约 2-3 PD，工具/全栈工程师）**：实现 `scripts/gen_traceability_map.py`（存在性校验 + `docs/generated/traceability-code-map.md` 生成 + `--check`），接入 `gen_registry_md.py` 与 zero-diff；先以 warning 模式跑全量，缺口写入 `known-red.yaml` 基线。
3. **步骤 3（约 3-5 PD，各域 owner + 文档工程师代笔）**：按"发布相关性优先"补映射——第一批 REL-005 NEG-01~06 对应 AC（会话/撤权/SCIM/幂等/租户）与 03 报告 P0 项（DSAR 已修、通知 UI 已修、SSRF、SCIM 分页、撤权级联待证、TOTP/DPoP/发码绑定）；映射补登与代码修复/测试同 PR，避免再次出现"代码已修、文档与映射过期"（H1/H2 的根因）。
4. **步骤 4（约 2-4 PD，测试负责人）**：测试锚点归一（`@ac` 注释/测试命名/E2E case id 表），在 CI 增加"新增 AC 必须有 L4 及以上映射或显式 waived"的增量门禁（存量走基线）；REL-005 证据与映射文件 `evidence_refs` 对齐，支撑签署。
5. **步骤 5（约 1-2 PD，文档工程师）**：ENG-001 升版发布规范、更新 `document-templates.md` 与 PR 模板（勾选"映射/注册表/CHANGELOG/版本记录"）；RTM 生成器前缀自动发现与 OPEN 口径修复（RL-06/RL-23/RL-31 合并实施）；对 122 份文档 owner 做一次 30 分钟培训并记录。

**主要风险与对冲**：①映射腐化 → `--check` 零差异 + CI 增量门禁；②形式主义勾选（有映射无证据）→ evidence 状态与 REL-005 签署/证据等级绑定，自动化不替代签署；③双写漂移 → 机器源唯一（traceability.yaml + 生成物），AC 内不增加机器标签；④跨角色协同冲突（文档工程师与架构/DBA/全栈同时改文件）→ 按 AGENTS.md 角色边界，映射文件结构由工具 owner 维护、映射内容由各域 owner 提供，文档工程师不代填代码事实。

---

# 七、四维评审意见清单（文档可维护性为主）

> 四维：**C 完整性 / K 一致性 / M 可维护性 / T 可追溯性**。每条给出等级、范围、建议、优先级、责任角色、验证标准；可勾选闭环版见配套 `04-doc-remediation-ledger.md`。

| # | 维度 | 等级 | 范围（文件:行/对象） | 建议 | 优先级/时限 | 责任角色 | 验证标准 |
|---|---|---|---|---|---|---|---|
| V1 | C | 阻断（流程） | REL-001~005、REL-003/004 FAIL/NOT_VALIDATED、122 份 zero-approver（B1/H6/N3） | 组织真实发布/验收/安全/测试评审；按 REL-005 台账补 NEG 证据与签署；未签署前保持 draft/null，禁止改结论 | P0；评审组织 2 个工作日内启动，证据按 REL-005 各 NEG 依赖 | 发布经理（主）、测试/安全/架构/DBA-SRE/业务校方 | REL-003/004/005 签署表有本人姓名/结论/日期/证据编号；`grep -c '^approver: null' docs` 随批准下降且每次变更有版本行+CHANGELOG；REL-005 每条 NEG 有状态与证据 |
| V2 | K | 高 | 通知六篇失实 + ARC-009 同文矛盾（H2，`ADR-045:23,31`、`technology-decisions.md:89,131`、`runtime-and-modules.md:81`、`security-architecture.md:112`、`notification.md:649,812`、`physical-model.md:245`） | 纯文档纠正批次：拆分"已落地代码事实（挂文件/迁移锚点 V34/V35）"与"仍 Open（PG18 并发/死信重放、IM 两段绑定、频控阈值、SLO 分组）"；同步消除 `:89` vs `:131` 矛盾；历史版本行不回改、追加新版本行 | P1；建议 3 个工作日 | 架构负责人+通知域技术负责人（文档工程师代笔） | 六篇 FM 升版且版本表追加 2026-12 行；新增/修改陈述均可在 `internal/app/notifications`、`80_governance.yaml`、V34/V35 迁移找到锚点；check-doc-* 全绿；CHANGELOG 登记 |
| V3 | K | 高 | F7/F8 与 46/46、43/43 旧结论（H1/M5，TST-004、REL-003/004、SEC-003、SEC-000） | 隔离环境独立复跑 API E2E 与 12 个 UUID 契约后追加新版本行；复跑前把当前态措辞改为"代码已在 `1a8d1d94` 及后续修复并有自测/CHANGELOG 证据，待独立复跑关闭"；补 SEC-003 1.8.0 行或跳号说明；修正 REL-003 `:129` 对 SEC-003 的过期版本引用 | P1；复跑+改文档 5 个工作日（依赖隔离 PG/CI） | 测试负责人（主）、安全负责人、文档工程师 | TST/REL/SEC 新版本行含被测 SHA、命令、退出码、产物路径；43/43、46/46、68.97% 均带 as-of SHA/日期；交叉引用版本与 FM 一致 |
| V4 | C/M | 高 | 12-24 四新文档的导航/CHANGELOG/时间戳（N1，REL-005、SEC-005/006/007、`docs/README.md:47-55`、`doc-ids.yaml:13`） | 根 README 发布行补 REL-005、安全阶段（可在架构表后新增"安全审计"行或在阶段 3/7 显式收纳 SEC 族）；补 CHANGELOG 文档集条目；修正 `updated` 并给 gen/check 加时效断言 | P1；2 个工作日 | 文档工程师（主）、ENG 工具 owner | `check-doc-links` 可从根 README 点击到达 4 份新文档；CHANGELOG 有 2026-12-24 文档条目；`gen_doc_ids.py --check` 增加时间戳断言后 PASS；`check-docs-root` 仍 PASS |
| V5 | M | 高 | 版本记录秩序与门禁盲区（N2/M9/L3，21 份 FM-末行不一致、重复行、跳号、22 处日期倒挂） | ENG-001 明确行序规则（建议统一"新版本行追加在表首"或"表尾"一种）；修复 DBD-001 FM→1.0.4、DES-015 重复三行并补 1.3.1-1.3.3 轨迹、GOV-001/DES-014/016 当前行错位、SEC-003 跳号说明；给 `check_sdlc_docs.py` 增 FM version==当前行、版本唯一、日期非倒挂断言（存量先基线） | P1；规则+工具 3 PD，批量修文档 2 PD | 文档工程师+门禁工具 owner | 新断言在基线零例外或带 known-red 基线；`check_sdlc_docs.py` 与 `gen_traceability.py --check` 全绿；每份文档 FM version 与版本表当前行可机器对账 |
| V6 | T | 高 | 跨层双向追溯缺失（N4-追溯，第六章） | 落地 `traceability.yaml` + `gen_traceability_map.py` + 生成物；先覆盖 REL-005 NEG 与 P0 域；RTM 前缀自动发现与 OPEN 口径修复 | P1/P2；五步约 8-15 PD（见 §6.7） | 文档工程师+工具 owner+各域 owner+测试负责人 | 新门禁 `--check` 接入 zero-diff；AC→route/table/test 映射在 NEG-01~06 全覆盖且引用存在；CI 增量拦截无映射新增 AC；证据状态与签署一致 |
| V7 | K | 中 | 计数/基线/版本事实簇（H4/M2/M3/M4/M8/M10/N5/N6） | 易变计数改引生成物或加 as-of；修正 pnpm 12.29.0 事实；消除四处现在时双基线或加"未随当前基线重签"标注；CHANGELOG 补 V35/422 条目；AI §13 映射核定或登记 OPEN；stable-ids 归档/废弃说明；RTM OPEN 口径拆分；V35 占位措辞修正 | P2；建议 5-10 个工作日（可随重签批次） | 文档工程师（主）、DBA/发布经理/AI 域 owner/工具 owner | 每份被改文档新版本行；`grep` 旧数字在"现在时语境"0 命中（历史版本行/as-of 豁免）；`check-doc-facts.sh` 扩充名单后 PASS；CHANGELOG 与 git log 可对账 |
| V8 | K | 中 | 状态矛盾与旧证据（M1/H5/L5，OPEN-API-126 单元格、8df1442 幽灵 SHA 16 处、仓外路径、15 个 .trae 文档） | 当前态单元格改为 closed（历史版本行不动或加"已被取代"）；补 `8df1442 → bcceaaa7/cadcdca8` 来源映射或在引用处标注"原始 handoff 提交不在本仓，合入件为 X"；仓外证据统一标注"仓外过程证据，仓库内不可复验"，关键证据归档 `artifacts/` 受控目录或 `docs/evidence/`；以 REL-005 `:164` 写法替换具体 `.trae` 文件路径 | P2；5 个工作日 | 文档工程师+发布/安全负责人 | `grep 8df1442 docs` 每处带映射或不可复验标注；`check-doc-links.py` 扩展仓外路径规则（可选）；OPEN-API-126 文档状态与 yaml 一致；无新增不可解析证据路径 |
| V9 | C/M | 中 | 签署容器与导航孤儿（N3/N4-导航/L4，TST-004、SEC-001~004、SEC-005~007、DES-013、GOV-002、SEC-000） | 为测试报告/安全审计报告/新安全规格补签署或评审记录容器（可引用 REL-005 签署位而不重复建表，在 ENG-001 规定"证据型文档可由下游验收台账统一承载签署"）；design README 补 DES-013 链接；根/域 README 补 SEC-000、GOV-002 入链；ENG-002 纳入开发配置导航 | P2；3-5 个工作日 | 文档工程师+测试/安全负责人 | 每份证据型文档有签署容器或显式引用 REL-005 对应行；三个孤儿在 README 有可点击入链；链接/锚点门禁 PASS |
| V10 | M | 中 | 根目录过程件与 artifacts 治理（H7/N8，4 md+html 根文件、`artifacts/*.bundle` 与证据目录） | 裁决：过程件移至 `.trae/documents/`（不入库）或 `docs-archive/` 只读归档；需留痕的折叠裁决转为正式 ADR/受控文档并修正 ADR-046 `:31` 裸引用；fold 件在处置前加"未批准/已被 V35 注册超越/禁止直接执行"显著横幅；制定 `artifacts/` 入库规则（大体积 bundle 不入库，证据以校验和+外部制品位置登记，或经 LFS/发布制品库存放） | P1（fold 横幅为 1 个工作日内的风险缓释）；整体 5-10 工作日 | 架构负责人（裁决）+文档工程师+发布/SRE | `git ls-files` 根目录仅剩正式入口；fold 横幅存在且与 migrate.go V35 事实一致；`check-docs-root.py` 扩展覆盖仓库根或新增根卫生门禁；artifacts 规则写入 ENG-001/ENG-006 |
| V11 | K | 中 | 术语与 AC 时态（M7/N7，AC-PDX-003/005/006、账号/账户 10 文件、租户/组织） | AC-PDX 改"变更既有能力"时态并补存量实现锚点（providers 测试连接、onboarding tour）；术语表增补 account/profile、tenant/organization、GuliangIAM/谷梁IAM 条目与替换指引 | P3；随各域重签，10 个工作日 | 产品+文档工程师+前端/IAM 域 owner | AC 文本与代码锚点一致且 AC 门禁 PASS；术语表升版；抽查 10 个混用文件有 owner 确认记录（不做无审阅全局替换） |
| V12 | M | 低 | 工具/文字/注释项（L1/L2/L3/L8/N12，重复版本表、重复占位语、entrypoint 注释、模板双 approver） | 删除 DBD-006 重复旧表或改为完整镜像；替换 REQ-001/004 无落点占位语；修正 `docker-entrypoint.sh:7-8` 注释为"AUTO_* 真值才执行（默认 false）"；模板 approver 占位规范化并计入门禁白名单 | P3；3 个工作日 | 文档工程师（文档项）+运维/全栈（entrypoint 注释） | 对应 grep 不再命中；`check_sdlc_docs`/`check-doc-facts`/shell 注释审查 PASS；代码注释修改走代码 PR（文档工程师只提 issue/建议，不越权改代码） |

---

# 八、本维度结论

1. **文档体系的"骨架"（ID 注册、双向闭包、链接锚点、AC/RTM 追溯、注册表同步、红线）在 `3e27e98e` 基线依然健康且全部实测 PASS，12-24 新增的 REL-005/SEC-005/006/007 体现了很高的治理自觉（证据分级、不代签、不虚构 AC、外部输入显式标注、NCI 红线加固），应作为后续专项文档的模板。**
2. **"血肉"（当前态、计数、版本、签署、导航、证据路径）存在系统性滞后与门禁盲区：02 报告 27 项在代码侧阻断 B2 已修复的同时，25 项文档问题原样保留，且新增 N1-N12。文档与代码的主要风险已从"文档结构不合规"转为"代码连续交付（V35、422、SSRF、DSAR 前端、通知 UI、type-safety、race 修复）后文档当前态与跨层追溯没有同批跟进"。**
3. **上线判断（文档维度）**：不建议以当前文档集支撑正式 go/no-go 签署——不是因为文档失实造假，而恰是因为 REL-003/004 仍如实保持 FAIL/NOT_VALIDATED、REL-001/002/005 与全部受控文档零签署、NEG-01~06 全部"待验证"、发布证据（隔离 PG 全链重放、前端权威覆盖率、E2E、外部沙箱）未闭环。建议按 `04-doc-remediation-ledger.md` 的 P0/P1 项先做"证据闭环 + 发布/安全/测试评审 + 签署"，纯文档纠正批次（V2/V4/V5/V8）可与证据复验并行，不占关键路径但必须在发布记录中留痕。
4. **机制建议**：立即立项第六章的双向映射与门禁增强（`traceability.yaml` + 生成器 + RTM 前缀/口径修复 + SDLC 版本断言），把"代码变更必须同批更新映射/CHANGELOG/版本行"从口头纪律变为 CI 增量门禁，是消除 H1/H2/M2/M8 同类问题反复发生的根因措施。
5. 本报告与 `04-doc-remediation-ledger.md` 为只读评审产出：除报告文件本身外，未修改、未提交基线仓库任何文件；所有"建议动作"的执行授权、状态翻转与签署均归台账指定责任角色与评审流程。
