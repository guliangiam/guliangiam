# 04 · 文档问题整改清单（可闭环台账）

- 台账日期：2026-12-24
- 所属专项：跨职能联合评审 · 文档完整性/一致性/可维护性维度
- 评审基线：bundle `push-final.bundle`（sha256 `4555c768…66f044`），`develop` = `3e27e98e2395993e8cb5ac480889d9768090617d`；取证树 `/home/trae/iam-launch-20261224/work/baseline`
- 配套报告：[03-docs-consistency-review.md](./03-docs-consistency-review.md)（证据与分析全文；本台账只放可执行条目与闭环字段）
- 历史台账来源：2026-12-23 `02-docs-audit.md`（B/H/M/L 共 27 项，基线 e3a221f）、`03-code-design-gap.md`（P0×8/P1×12/P2×8）。本台账"原编号"列保留追溯。

## 使用与闭环规则

1. 每条一个 Markdown 任务复选框（`- [ ]`）。**闭环时**：勾选为 `- [x]`，填写"闭环证据"（修复提交 SHA 或 PR、新版本号/版本表日期、门禁命令与结果、签署人/证据编号），并把"当前状态"改为 `已修复` 或 `已关闭（附理由）`。
2. 状态枚举：`open`（未动）/ `整改中` / `待裁决`（需负责人或评审会决策，如签署、批准、门槛口径、过程件处置）/ `已修复`（代码或文档已改且验证通过）/ `已关闭-证据`（复验/签署完成）/ `转登记`（转入 open-items/known-red/其他台账，本台账保留指针）。
3. 等级：**P0 阻断/发布决策链**；**P1 高（当前态失实或治理缺口）**；**P2 中（局部漂移/口径/工具）**；**P3 低（文字/排序/注释）**。
4. 建议时限按"工作日"计，自联合评审结论确认次日起算；P0 中依赖真实环境复验/评审会议的条目，时限为"组织与文档动作"时限，复验时间以环境就绪为准并在条目内记录阻塞原因。
5. 纪律（AGENTS.md 不变量 8/9/10 与 ENG-001）：文档工程师可执行经授权的**纯文档纠正批次**，但不得代签、不得把 draft 批量改 approved、不得把 FAIL 改 PASS、不得无证据关闭 open 项；涉及代码/Schema/迁移的修复由对应责任角色走代码 PR，本台账只跟踪文档一致性与映射。
6. 每条验证标准均可用仓库命令或明确证据复核；门禁命令默认在基线工作树根目录执行。

## 台账总览

| 分组 | 条目数 | 说明 |
|---|---:|---|
| P0 阻断/待裁决 | RL-001 ~ RL-006（6） | 发布签署、评审留痕、F7/F8 复验、覆盖率口径、DBD 状态裁决、根过程件处置 |
| P1 高 | RL-007 ~ RL-014（8） | 通知失实、旧计数、幽灵证据、新文档登记、版本秩序、签署容器、双向追溯、导航孤儿 |
| P2 中 | RL-015 ~ RL-028（14） | 状态/计数/baseline/版本引用/CHANGELOG/AI 映射/口径/术语/工件治理等 |
| P3 低 | RL-029 ~ RL-034（6） | 重复表、占位语、工具名单、注释、模板噪声 |
| 已复核关闭/部分关闭（不计待办） | RL-C01 ~ RL-C06（6） | B2、DSAR、通知 UI、SCIM 钳制、SSRF、entrypoint 转发 |
| 跨专项延续项 | RL-X01 ~ RL-X04（4） | 03 报告仍 open 的 P0-2/P0-5/P0-6/P0-7，由安全/代码台账主跟，本文档台账跟踪映射与验收挂载 |

---

# 一、P0 阻断 / 待裁决（6 条）

- [ ] **RL-001 发布四件套 + REL-005 的验收结论与签署闭环**
  - 原编号：02-B1；关联 RL-003、RL-012、RL-X01~X04
  - 问题：`docs/release/release-plan.md:5,7,89-95`（v1.0.2 draft/approver null/7 角色待签署）、`release-record.md:84,103`（Pending/未发布）、`acceptance-report.md:56,190`（不通过/46-46/F7F8 待修）、`delivery-validation-report.md:54,194`（FAIL+NOT_VALIDATED）、`negative-test-acceptance-ledger.md:5,7,168-180`（v1.0.0 draft/6 行签署全空）；REL-003/004/TST-004 未回链 REL-005。
  - 等级：**P0**（发布决策链缺失；当前文档如实反映未验收状态，非造假）
  - 责任角色：发布经理（主）；测试、安全、架构、DBA/SRE、业务校方代表；文档工程师负责材料组织与版本留痕
  - 建议时限：2 个工作日内召开评审并启动 NEG 证据复验；正式签署以复验完成时间为准（建议 ≤7 个工作日）
  - 验证标准：①REL-005 NEG-01~06 每行有证据等级、证据编号/CI 链接、执行人与日期；②REL-001~004 签署表有真实姓名/结论/日期，`approver` 由流程更新为批准角色（不得由文档工程师代填）；③REL-003/004 追加回链 REL-005 的版本行；④发布记录含不可变 digest（`release-plan.md:81` 附近要求）；⑤`python3 scripts/check_sdlc_docs.py --root docs` 与链接门禁仍 PASS。
  - 当前状态：**待裁决 / open**
  - 闭环证据：_（填写提交、版本号、签署记录编号）_

- [ ] **RL-002 受控文档批准体系与评审留痕（122 份 approver 全 null、46 份 ADR 全 draft）**
  - 原编号：02-H6；关联 RL-001、RL-012
  - 问题：122 份受控文档 FM `approver` 全部 `null`（grep 另在 `document-templates.md` 命中 1 个模板示例行，共 123）；`docs/adr/ADR-*.md` 46 份全部 `status: draft`；12-24 新增 REL-005/SEC-005/006/007 同为 draft/null，无独立评审纪要入库。
  - 等级：**P0**（流程与审计链；不要求一次性补签全部，按发布域优先）
  - 责任角色：各阶段 owner（架构/产品/DBA/域技术/测试/安全/SRE/发布经理），质量/PMO 组织评审；文档工程师维护台账
  - 建议时限：发布相关域（REL/TST/SEC/OPS/DBD/ARC）5 个工作日内完成分批评审；其余域按迭代重签计划（≤30 日）
  - 验证标准：①每批评审有纪要（入库受控位置或在 REL/版本记录中登记纪要编号）；②被批准文档 FM `status/approver` 与版本表评审列同步更新并追加版本行+CHANGELOG；③未批准文档保持 draft 且发布报告显式列未批准清单；④不出现批量无证据翻 approved 的提交（评审抽查 + git log 审查）。
  - 当前状态：**待裁决**
  - 闭环证据：_（分批清单、纪要链接、提交 SHA）_

- [ ] **RL-003 F7/F8 修复后四份报告当前态回写与独立复验（46/46、43/43 口径）**
  - 原编号：02-H1；关联 RL-019、RL-001
  - 问题：`docs/testing/test-report.md:50,130-131,156` 仍写 F7/F8 待修/保留 FAIL；`docs/release/acceptance-report.md:190`、`docs/release/delivery-validation-report.md:181,194`、`docs/security/audits/functional.md:106,121` 仍写待修与 E2E 43/43；四文件无 2026-12-23/24 版本行。代码侧修复锚点存在：`internal/app/privacy/consent_service.go:40`（F7）、`internal/app/actions/service.go:146`（F8），合并记录见 INTEGRATION-REPORT（56 个 DSAR 测试、422 修复）。
  - 等级：**P0**（验收结论与代码现状脱节；但旧报告作为历史时点证据不应直接改写，应追加新版本行）
  - 责任角色：测试负责人（主，隔离环境复跑）；文档工程师代笔；隐私/Actions 域 owner 配合缺陷说明
  - 建议时限：环境就绪后 3 个工作日内复跑并出报告；文档回写 2 个工作日
  - 验证标准：①隔离 PG（新建隔离库、核对 `current_database()`）复跑 API E2E 与 12 个 UUID 契约用例，记录被测 SHA（应 ≥ `3e27e98e` 或发布候选 SHA）、命令、退出码、产物路径；②TST-004/REL-003/REL-004/SEC-003 各追加新版本行，旧结论保留在历史行；③43/43、46/46、68.97% 等数字均带 as-of 日期/SHA；④若仍有失败，如实登记 open 项而非改口径。
  - 当前状态：**open（代码已修，文档待复验回写）**
  - 闭环证据：_（复跑报告路径、新版本号、提交）_

- [ ] **RL-004 测试覆盖率门槛口径裁决与 68.97% 一次性值治理**
  - 原编号：02-M6
  - 问题：`docs/testing/test-report.md:99,104` 将 80% 写为 Python 变更行覆盖率门槛且本轮未运行 coverage.py，`:104` 保留 538/780=68.97%；`acceptance-report.md:56,185`、`delivery-validation-report.md:54,105` 沿用；分母已变为 801 operationId/583 paths，F7/F8 后无同口径重扫；"operation 覆盖率 80%"门槛未在注册表/Makefile/CI 找到权威出处。
  - 等级：**P0**（Go/No-Go 量化判据无权威源，直接影响签署）
  - 责任角色：测试负责人 + 发布经理（裁决）；CI/工具 owner 落地统计；文档工程师回写
  - 建议时限：3 个工作日内完成口径裁决（门槛是否存在、分母分子定义、适用语言/范围）；重扫随 RL-003 复验批次
  - 验证标准：①裁决记录入库（会议纪要或 ENG-006/`contracts/registries` 条目），明确门槛数值、分母权威源（OpenAPI operationId 或路由声明）、统计命令与豁免基线（known-red）；②旧 68.97% 出现处均带 as-of 或移入历史版本行；③CI 产出可复现覆盖率/契约覆盖报告；④`check-doc-facts.sh`（RL-032）可拦截无口径现在时百分比。
  - 当前状态：**待裁决 / open**
  - 闭环证据：_（裁决编号、CI 报告、文档版本）_

- [ ] **RL-005 DBD-008 / ADR-045 / DBD-001 评审状态与"评审通过（DBA）"措辞矛盾裁决**
  - 原编号：02-H3、02-M9（FM 版本部分并入 RL-011）
  - 问题：`docs/database/notification-model-proposal.md:4-7` 为 v1.3.1 `in_review`/approver null；`docs/adr/ADR-045-notification-channel-orchestration.md:5,7` draft/null，但版本表 `:20` 保留"数据库评审通过（DBA）"；`docs/database/README.md:4` FM v1.0.3 而 `:49` 已有 1.0.4 行且写"数据库评审通过（DBA）"，与 `status: draft`/approver null 冲突。
  - 等级：**P0**（评审状态真实性；影响通知子系统发布范围裁决）
  - 责任角色：DBA/数据库负责人 + 架构负责人（联合裁决）；文档工程师改状态/措辞
  - 建议时限：2 个工作日内给出"正式评审通过并签署"或"仅补充意见已记录，改措辞"的裁决
  - 验证标准：①裁决后相关文档 FM `status/approver/version`、版本表评审列、ADR 状态三者一致；②若批准，ADR-045/DBD-008 按 ADR 治理升 accepted/approved 并登记评审纪要；③若不批准，"评审通过"改为"补充评审意见已记录，未最终批准"；④`check_sdlc_docs.py`、`check-doc-ids.py` PASS。
  - 当前状态：**待裁决**
  - 闭环证据：_（评审纪要、提交 SHA、新版本号）_

- [ ] **RL-006 仓库根未受控过程件处置 + fold 设计件风险横幅（含新入库 03-code-design-gap.md）**
  - 原编号：02-H7
  - 问题：git 跟踪的根目录过程件 `P0-P1-ARCHITECTURE-DESIGN-20261222.md`、`dev-baseline-fold-design-2026-12-21.md`（+同名 144069B `.html`）、`g3-isolation-c1-merge-review.md`，以及本基线新增的 `03-code-design-gap.md`（其 `:3-7` 自标 e3a221f 基线并引用仓外 `/workspace/guliangiam-vhrayzkj`、`/tmp` worktree）；`GL-IAM-REVIEW` 在 doc-ids 注册 0 条；`docs/adr/ADR-046-p0p1-delivery-scope-and-closure-register.md:31` 以裸文件名引用 P0-P1 件；fold 件 `:9` 仍以"链尾 V34、无 V35 对象"为前提，与基线 `internal/bootstrap/migrate.go:238` 已注册 V35 冲突，且无"未批准/已被超越/禁止直接执行"横幅。
  - 等级：**P0**（fold 件含可被误执行的迁移折叠操作指引，存在误操作风险；过程件污染发布仓）
  - 责任角色：架构负责人（处置裁决与横幅内容批准）；文档工程师（移动/归档/引用修正）；发布经理确认打包范围
  - 建议时限：**风险横幅 1 个工作日内**（先缓释）；整体处置（移 `.trae/documents/` 不入库或 `docs-archive/` 只读归档、ADR-046 引用改正式锚点）5 个工作日
  - 验证标准：①fold 件顶部有显著"历史过程稿/未获执行批准/V35 已正式注册（migrate.go:238）/禁止照此操作"横幅并注明替代权威源（ADR-022、ADR-046、`contracts/schema`）；②`git ls-files | grep -E '^[^/]+\.md$'` 根目录仅剩 AGENTS/README/CONTRIBUTING/SECURITY/CHANGELOG 等正式入口（过程件移出跟踪，保留本地或归档提交）；③ADR-046:31 等引用改为受控 doc_id/归档路径；④`check-docs-root.py` 扩展或新增仓库根卫生检查（RL-032 关联）；⑤bundle/制品不含过程件与 `.html` 旧快照（发布检查单核对）。
  - 当前状态：**待裁决 / open**
  - 闭环证据：_（处置提交、横幅截图/行号、门禁结果）_

---

# 二、P1 高（8 条）

- [ ] **RL-007 通知子系统六篇文档失实段落纠正（含 ARC-009 同文自相矛盾）**
  - 原编号：02-H2
  - 问题：`docs/adr/ADR-045-notification-channel-orchestration.md:23,31`（"均未落地/无 SKIP LOCKED、无租约、calculateRetryDelay 无调用方"）；`docs/architecture/technology-decisions.md:89` DCR-02 已承认"V34 表、SKIP LOCKED、租约回收/fencing、worker/reconcile 测试已有代码事实"，同文件 `:131` 索引行仍写"租约/退避/死信…均为目标态"；`docs/architecture/runtime-and-modules.md:81`（约 30 秒轮询/批量 100/单条 10 秒/"无租约无 SKIP LOCKED"）；`docs/architecture/security-architecture.md:112`（config JSONB 明文保存/原样返回/写空串）；`docs/design/infrastructure/notification.md:649,812`（指标 SLO 未实现/注册表与 Schema"尚未实施"）；`docs/database/physical-model.md:245`（"尚未转写 schema yaml、未生成迁移"，实际 V34/V35 已在）。
  - 等级：**P1**（受控当前态与代码/迁移直接冲突；代码证据：V34/V35 迁移、通知 worker/reconcile、`web/src/pages/notifications/NotificationListPage.tsx:23-25,94-102,343-420` 重试与尝试 UI 已接线）
  - 责任角色：架构负责人 + 通知域技术负责人（事实确认）；文档工程师代笔
  - 建议时限：3 个工作日（纯文档批次，事实点由域 owner 逐条确认）
  - 验证标准：①六篇均追加新版本行（不回改历史版本行），区分"已落地（挂代码/迁移/测试锚点）/部分落地/仍 Open（PG18 真实并发、死信重放、IM 两段绑定、频控阈值、SLO 分组）"；②technology-decisions.md 同文口径一致；③相关陈述可由 `internal/app/notifications/**`、`internal/infra/**/notification*`、`contracts/schema/80_governance.yaml`、V34/V35 SQL 复核；④`check-doc-links`/`check-doc-anchors`/`check_sdlc_docs` PASS；⑤CHANGELOG 文档条目（RL-021）。
  - 当前状态：**open**
  - 闭环证据：_（提交、版本号、owner 确认记录）_

- [ ] **RL-008 REQ 总纲旧计数 280/274/230 与需求导航缺族（H4 文档侧）**
  - 原编号：02-H4（生成器前缀部分转 RL-024/RL-031 工具批次）
  - 问题：`docs/requirements/README.md:60` 仍写"总计 280…stable-ids.json 274 条（P0 84/P1 166/P2 24）"；`:157` 把 AC/RTM 全量双向追溯列为待确认（实际 `check-ac-traceability`/`gen_traceability --check` 已 PASS：312 REQ/258 AC）；`:161` §9 导航枚举止于 EXT，缺 NOTIF/PDX 等族；`docs/release/acceptance-report.md:67,98`、`docs/testing/test-report.md:102` 的 280/230 属历史报告，随 RL-003 版本行处理，本条目负责 REQ 总纲当前态。
  - 等级：**P1**（入口文档计数失真，误导评审与优先级判断）
  - 责任角色：文档工程师（主）；产品负责人确认优先级口径（关联 RL-023 stable-ids）
  - 建议时限：2 个工作日（与 RL-024 同批）
  - 验证标准：①REQ-001 当前态计数改为引用 `docs/traceability-matrix.md` 生成物或加 as-of；②§9 导航族集合与 `docs/requirements/` 实际文件及 RTM 前缀一致（含 NOTIF/PDX/COV 等）；③"待确认"措辞更新为现状+残余缺口；④`python3 scripts/gen_traceability.py --check`、`check-doc-ac-anchors.py` PASS。
  - 当前状态：**open**
  - 闭环证据：_（提交、REQ-001 新版本号）_

- [ ] **RL-009 幽灵提交 SHA 8df1442、仓外证据路径与 `.trae/documents` 证据标注治理**
  - 原编号：02-H5、02-L5
  - 问题：`8df1442` 在 docs 出现 16 行/6 文件（`acceptance-report.md:185,193`、`delivery-validation-report.md:121,155,182,189,193`、`test-report.md:57,79,124,156`、`security/README.md:107`、`security/audits/functional.md:54,96`、`architecture/threat-model.md:180,187`），该基线 `git cat-file -t 8df1442` 不存在，且无 `bcceaaa7/cadcdca8` 来源映射；`delivery-validation-report.md:143`、`functional.md:60,113` 含 `/trae/shared/agv2_.../rerun-48579fea/` 仓外路径且无"仓外不可复验"标注；含 `.trae/documents` 具体路径/文件名的文档由 13 升至 15（如 `acceptance-report.md:56,185` 的 `openapi-126-audit-2026-12-20.{txt,json}`）。
  - 等级：**P1**（发布证据链不可复验；安全/验收报告引用悬空）
  - 责任角色：发布经理 + 安全/测试负责人（证据归档决策）；文档工程师统一标注与映射
  - 建议时限：5 个工作日（关键证据归档可与 RL-001 并行）
  - 验证标准：①每处 `8df1442` 要么替换为基线可达 SHA，要么补"原始 handoff 提交不在本仓 → 合入/等效提交 `<sha>`（见 `<证据文件>`）"映射说明（历史版本行可保留原文，在当前结论区或脚注统一映射）；②仓外路径处统一加"仓外过程证据，仓库内不可独立复验"标签，关键日志/JSON 脱敏后归档至 `artifacts/`（遵守 RL-027 大文件规则）或受控证据目录并在 REL-005 登记；③具体 `.trae/documents/...文件名` 改为"过程证据（未入库）+ 摘要 + 仓内锚点"，口径对齐 `negative-test-acceptance-ledger.md:164`；④grep 复核无未标注的不可解析证据路径。
  - 当前状态：**open**
  - 闭环证据：_（归档路径、SHA 映射表、提交）_

- [ ] **RL-010 12-24 新增四份文档的根导航、CHANGELOG 与 doc-ids 时间戳补登**
  - 原编号：本次新发现 N1
  - 问题：REL-005、SEC-005/006/007 均未进入 `docs/README.md:47-55` 七阶段导航（根 README 零命中；REL-005 连发布行 `:55` 都未收）；四份文件与四个 doc_id 在 `CHANGELOG.md` 零登记；`contracts/registries/doc-ids.yaml:13` `updated: '2026-12-20'` 早于新增条目日期，`scripts/gen_doc_ids.py:86` 保留旧值、`--check` 不校验时效。
  - 等级：**P1**（新交付物可达性与文档集变更治理）
  - 责任角色：文档工程师（主）；ENG 工具 owner 处理时间戳断言
  - 建议时限：2 个工作日
  - 验证标准：①根 README 可点击到达 REL-005 与 SEC 族（新增安全阶段行或在阶段 3/7 显式收录，方案与 RL-014 一致）；②CHANGELOG 增加 2026-12-24 文档集条目（四份新文档 + 本批评审台账位置说明）；③`doc-ids.yaml` updated 修正为实际变更日期，`gen_doc_ids.py`/`check-doc-ids.py` 增加"有新增 active 条目时 updated 不得早于条目日期"的校验（可先 warning 基线）；④`check-doc-links`、`check-docs-root`、`gen_doc_ids.py --check` PASS。
  - 当前状态：**open**
  - 闭环证据：_（提交、CHANGELOG 行、门禁输出）_

- [ ] **RL-011 版本记录表秩序专项治理 + SDLC 门禁版本断言增强**
  - 原编号：本次 N2；含 02-M9、02-L3
  - 问题：21 份 FM version 与版本表末行不一致（降序前插与升序追加两种惯例并存）；硬伤包括：①`docs/database/README.md:4` FM 1.0.3 落后表 `:49` 的 1.0.4；②当前行误插第二行：`docs/README.md:34-35`（1.0.6→1.0.7）、`docs/design/ux/profile-information-architecture.md:38-39`、`docs/design/ux/provider-unified-entry.md:34-35`；③`docs/design/ux/auth-branding-experience.md:36-43` 1.1.0/1.2.0/1.3.0 重复三遍且 FM 1.3.3 高于表内全部行；④`docs/security/audits/functional.md:36-37` 1.7.0 直接跳 1.9.0 缺 1.8.0 说明；⑤22 处日期倒挂（代表 `docs/README.md:36`、`authentication.md:50-52`、`document-control.md:32-35`、`non-functional.md:27-28`）；⑥`docs/GuliangIAM-开发规范.md:4,46-47` SemVer 与 V5.x 复合值；⑦`docs/testing/test-strategy.md:51-54` 行序 1.0.3→1.0.0→1.0.1→1.0.2（02-L3）。根因：`scripts/check_sdlc_docs.py:214-215` 只做表头与 version 子串存在校验；ENG-001 `:65` 未规定行序。
  - 等级：**P1**（审计可追溯性与机器门禁盲区；批量纯文档修改需各 owner 确认语义）
  - 责任角色：文档工程师（批量规整与规则）；门禁工具 owner（断言）；各文档 owner 确认版本说明
  - 建议时限：规则+工具 3 个工作日；存量修复 2 个工作日（可随 RL-003/RL-007 批次合并）
  - 验证标准：①ENG-001 明确唯一行序惯例（建议新版本行统一插入表头之后的首数据行，或统一追加表尾，二选一）与复合版本字段写法；②`check_sdlc_docs.py` 增加断言：FM version 必须等于"当前行"版本、版本号唯一不重复、日期随版本序单调（允许同日）、跳号需在该行说明列注明；③存量例外登记 known-red 或一次性修复至 0；④DBD-001 FM 与表一致（RL-005 裁决后）、DES-015 重复行消除并补齐版本轨迹、SEC-003 跳号有说明；⑤门禁与 `gen_traceability --check` 全绿。
  - 当前状态：**open**
  - 闭环证据：_（规则版本、提交、门禁输出）_

- [ ] **RL-012 证据型文档签署/评审容器补齐（TST-004、SEC-001~004、SEC-005~007）**
  - 原编号：本次 N3
  - 问题：`docs/testing/test-report.md`（v1.17.0）无签署章（仅 `:60` 一格"复核待签署"）；SEC-001~004 四份审计报告与 SEC-005/006/007 三份新规格无签署/批准章节；而下游 REL-005 反带 6 行空签署表，容器倒置；OPS-006/007 生产审批留痕仅有职责描述。
  - 等级：**P1**（评审证据载体不完整；不要求此时签署，只要求容器与引用关系）
  - 责任角色：文档工程师（模板与容器）；测试/安全/SRE 负责人确认字段
  - 建议时限：3 个工作日
  - 验证标准：①ENG-001/ENG-002 规定"证据型文档可设独立签署表，或显式声明由下游 REL-005/发布签署统一承载（含锚点）"；②TST-004、SEC-001~007 每篇满足其一；③OPS-006/007 补生产操作审批记录位或引用 incident/rollback 工单系统字段；④新增容器不产生"已签署"误导（未签状态显式留空/待签）；⑤SDLC 门禁对核心制品标题 token 校验仍 PASS。
  - 当前状态：**open**
  - 闭环证据：_（提交、ENG 版本、受影响文档清单）_

- [ ] **RL-013 设计文档↔代码双向映射追溯机制建设（traceability.yaml + 生成器 + AC 锚点扩展）**
  - 原编号：本次 N4（机制项；方案全文见 03 报告第六章）
  - 问题：RTM 止于"编号↔文档文件"（312 REQ/258 AC/47 ADR/138 OPEN 锚点扫描），不到路由/表/代码/测试/门禁/证据；259 处 AC"验证锚点"为自由文本；`open-items.yaml` 的 `code_reference` 无存在性校验；78 个代码/测试文件已自然引用 AC 编号但无反向扫描；REL-005 NEG-01~06 仅映射到 AC，再下钻靠人工。
  - 等级：**P1**（根因型能力缺口，直接决定后续交付可审计性与 H1/H2 类滞后能否被 CI 拦截）
  - 责任角色：工具/全栈工程师（生成器与门禁，主）；文档工程师（schema/流程/生成物治理）；测试负责人（测试锚点）；各域 owner（映射内容）
  - 建议时限：按 03 报告 §6.7 五步，约 8-15 人日分期；第一批（NEG+P0 域）建议 5 个工作日内可用
  - 验证标准：①`contracts/registries/traceability.yaml` schema 评审通过并纳入 `gen_registry_md.py`/`check-registry-sync.py`；②`scripts/gen_traceability_map.py --check` 校验 route operationId、表名、代码路径/符号、测试函数、门禁脚本存在性，并生成 `docs/generated/traceability-code-map.md` 零差异接入 `check-generated-zero-diff.sh`；③REL-005 NEG-01~06 对应 AC 100% 有 L2-L4 映射或显式 waived+OPEN 编号；④新增 AC 无映射时 CI 增量失败（存量进 known-red 棘轮）；⑤证据状态与 REL-005 签署/evidence_refs 一致性校验（未签署不得 verified）；⑥RTM 前缀自动发现（RL-024）同步落地。
  - 当前状态：**open（方案已设计，待立项授权）**
  - 闭环证据：_（schema 版本、脚本/PR、生成物、CI 运行）_

- [ ] **RL-014 导航孤儿与七阶段安全入口（DES-013、GOV-002、SEC-000、ENG-002）**
  - 原编号：02-L4；本次新发现
  - 问题：`docs/design/refactor/doc-review-plan.md`（GL-IAM-DES-013）仅在 FM/版本记录文本出现，无正文可点击导航；`docs/registries/README.md`（GOV-002）无任何 README 入链；`docs/security/README.md`（SEC-000）无根 README 入链且七阶段表（`docs/README.md:47-55`）无安全审计阶段行；ENG-002 `document-templates.md` 未进开发配置导航（仅 `docs/README.md:91` 正文链接）。
  - 等级：**P1**（评审入口可达性；SEC 族是本次发布评审重点）
  - 责任角色：文档工程师
  - 建议时限：2 个工作日（与 RL-010 同批）
  - 验证标准：①三个孤儿均有 README 正文相对链接（DES-013 进 `docs/design/README.md` 文档地图或 refactor 索引）；②根 README 七阶段表可到达 SEC-000 与 SEC-005/006/007；③ENG-002 进入阶段 4 导航；④新增"入链覆盖"检查脚本或在 `check-doc-links` 增 orphan 模式（基线白名单清零）；⑤链接/锚点门禁 PASS。
  - 当前状态：**open**
  - 闭环证据：_（提交、门禁输出）_

---

# 三、P2 中（14 条）

- [ ] **RL-015 OPEN-API-126 旧"保持 open"单元格与注册表 closed 状态同步**
  - 原编号：02-M1
  - 问题：注册表 `contracts/registries/open-items.yaml:1413-1414` 已为 `status: closed`，各报告明细行也已关闭（`acceptance-report.md:172` 整行 A+B+C+D 证据+"已关闭（`closed: true`）"、`:192-193` 签署表"均已关闭"；`delivery-validation-report.md:163,181,193`；`security/audits/functional.md:102` 明细行 + `:111` 结论；`testing/test-report.md:39` 版本行 + `:148` 正文），但 **8 处"当前态"汇总单元格仍残留旧结论**：`release/acceptance-report.md:133`（F6 表尾"OPEN-API-126 保持 open（④ 缺脚本、无 shifted_ptype 指标）"）、`:171`（"OPEN-API-126 开放"）；`release/delivery-validation-report.md:125`（同 :133 旧尾段）、`:130`（FAIL 结论段"故保持 open"）、`:142`（状态矩阵"OPEN-API-126 开放"）；`security/audits/functional.md:73` 与 `:101`（F6 行状态格"已关闭（E2E+DB 双层）；OPEN-API-126 保持 open"，与同文件 :102/:111 自相矛盾）；`testing/test-report.md:129`（F6 行尾"OPEN-API-126 开放"）。注意：各文档版本记录表（如 `acceptance-report.md:42-45`、`functional.md:36-38`、`test-report.md:36-39`）与 `architecture/threat-model.md:188-192` 复评时间线中的"保持 open/开放"属**追加式历史记录**，且 threat-model `:198` 已有闭环行，不应改写；如读者易混淆，可在 :188-190 等历史行或其小节末加"后续已于 e7333a0a 关闭，见 :198"指引，而非修改历史表述。
  - 等级：**P2**
  - 责任角色：文档工程师（按注册表改当前态；历史版本行保留）；隐私/通知 owner 提供关闭证据指针
  - 建议时限：1 个工作日（随 RL-003 报告升版一并处理）
  - 验证标准：当前态章节与 yaml 一致并引用关闭提交/证据；历史版本记录不改写；`check-doc-facts`/open-items 注册表同步门禁 PASS。
  - 当前状态：**open**
  - 闭环证据：_（提交、文档新版本行）_

- [ ] **RL-016 易变计数簇加 as-of 限定或改引生成物（165 表 / V28/V33 / 780/565 / 230）**
  - 原编号：02-M2
  - 问题：`architecture/system-overview.md:105`（165 张表）；`database/gap-register.md:71,197`、`database/db-takeover-plan.md:47,84,117,276`、`database/physical-model.md:176,205`、`operations/deployment.md:342`（V1–V28/V33、33 前向）；`release/delivery-validation-report.md:89,118`、`design/refactor/roadmap.md:137`、`design/refactor/doc-review-plan.md:120,330`（780 operations/565 paths/230 AC）；`security/audits/data.md:45`（165 表）。基线实测：schema 声明 175 表、`db/postgresql` V1–V35 共 35 个迁移、OpenAPI 801 operationId/583 paths、AC 258。
  - 等级：**P2**（历史时点章节保留，但现在时句子必须可对账）
  - 责任角色：文档工程师 + DBA/发布经理确认数值口径
  - 建议时限：5 个工作日（随各域重签）
  - 验证标准：①现在时计数统一改为引用 `docs/generated/database/<domain>.md`（`gen_database_dictionary.py` 按域生成物）、`openapi/openapi.yaml`、RTM 等生成物，或加"截至 `<sha>/2026-12-xx`"限定；②历史报告/版本记录中的旧值保留且明确为时点证据；③`check-doc-facts.sh` 扩充规则（RL-032）后无未豁免命中；④数据库字典/OpenAPI 零差异门禁 PASS。
  - 当前状态：**open**
  - 闭环证据：_（提交、规则白名单）_

- [ ] **RL-017 front matter baseline 与编写基线脱节、四处"双基线"标注**
  - 原编号：02-M3
  - 问题：122 份 baseline 分布为 e62079af×114、b1d9942×4、9b93ddaf×3、1a8d1d94×1（均可解析，但多数文档内容已引用更晚事实）；四处现在时双基线：`docs/database/README.md:8` vs `:158`（b90e114）、`physical-model.md` FM vs `:176`、`engineering/development-environment.md:46`（带 caveat）、`adr/README.md:8` vs `:29`（983e9b5）；"未随当前基线重签"仅见于 `document-control.md:59` 规则。
  - 等级：**P2**
  - 责任角色：文档工程师 + 各文档 owner
  - 建议时限：随 RL-002 重签批次，10 个工作日内统一处理
  - 验证标准：①重签文档 baseline 更新到发布候选 SHA 并追加版本行；②暂不重签文档在显著位置标注"内容取证基线 `<sha>`，当前基线 `<sha>`，差异见 CHANGELOG/git log"；③双基线段落说明二者关系（编写取证 vs 结构核对）；④`check-doc-ids` baseline 可解析断言保持 PASS。
  - 当前状态：**open**
  - 闭环证据：_（重签清单、提交）_

- [ ] **RL-018 REL-001 pnpm 版本事实修正（12.18.0 → 12.29.0 双 12.29）**
  - 原编号：02-M4
  - 问题：`docs/release/release-plan.md:81` 写"主 CI 固定 12.18.0、packageManager 声明 12.29.0"；实测 `.github/workflows/ci.yml:40` 为 `FRONTEND_PNPM_VERSION: "12.29.0"`、`web/package.json:83` 为 `"packageManager": "pnpm@12.29.0"`；仅 `.github/workflows/release.yml:56,101` 固定 pnpm 10 属实。
  - 等级：**P2**（发布可复现性说明失实，可能误导发布经理排查方向）
  - 责任角色：发布经理/运维（事实确认）；文档工程师修改
  - 建议时限：0.5 个工作日
  - 验证标准：该句改为"主 CI 与 packageManager 均为 pnpm 12.29.0；release 作业固定 pnpm 10，发布前核对 lockfile/产物一致性"；REL-001 追加版本行；链接/事实门禁 PASS。
  - 当前状态：**open**
  - 闭环证据：_（提交、REL-001 版本）_

- [ ] **RL-019 SEC-003 版本跳号说明、43/43 与 REL-003 交叉引用版本修正**
  - 原编号：02-M5（执行复验部分在 RL-003）
  - 问题：`docs/security/audits/functional.md:4` FM 1.10.0，版本表 `:36` 1.7.0 后 `:37` 直接 1.9.0（缺 1.8.0 说明）；`:106` 仍 E2E 43/43；`docs/security/README.md:104,107` 沿用 43/43 与覆盖 4.23%；`docs/release/acceptance-report.md:129` 引用"SEC-003 1.7.0"而实际 1.10.0。
  - 等级：**P2**（数字复验归 RL-003；本条目处理版本轨迹与交叉引用）
  - 责任角色：安全负责人 + 文档工程师
  - 建议时限：1 个工作日（跳号说明/引用修正）；43/43 更新随 RL-003
  - 验证标准：①补 1.8.0 行或在 1.9.0 行注明合并/跳号原因；②REL-003 引用版本与 FM 一致（生成交叉引用检查或纳入 RL-011 断言）；③SEC-README 覆盖百分比带 as-of 与计算口径。
  - 当前状态：**open**
  - 闭环证据：_（提交、新版本行）_

- [ ] **RL-020 AC-PDX-003/005/006 时态错位与存量实现锚点**
  - 原编号：02-M7
  - 问题：`docs/acceptance-criteria.md:3106` AC-PDX-006 仍写"**新增**端点、env、错误码、权限或审计事件必须走 W-10/W-14 契约同步"（相关端点/env 已存在）；PDX-003（`:3056`）、PDX-005（`:3084`）状态仍"目标验收，未执行"，未补 onboarding tour/providers 测试连接等存量锚点。
  - 等级：**P2**
  - 责任角色：产品负责人 + 前端/Providers 域 owner；文档工程师
  - 建议时限：2 个工作日
  - 验证标准：①AC-PDX-006 改为"变更**既有**端点/env/事件须同步 W-10/W-14，新增对象同样适用"；②PDX-003/005 补存量代码/页面锚点并保留"未执行验收"状态（实现存在 ≠ 验收通过）；③`check-doc-ac-anchors`、`check-ac-traceability` PASS；④状态说明不与 REL-005/REL-003 冲突。
  - 当前状态：**open**
  - 闭环证据：_（提交、AC 版本行 1.3.x）_

- [ ] **RL-021 CHANGELOG 补登本批代码修复与文档集变更（V35 注册、422、SSRF、DSAR、通知 UI、type-safety/race）**
  - 原编号：02-M8；关联 RL-010
  - 问题：`grep -c V35 CHANGELOG.md` 唯一命中 `:472` 是 SSRF 条目对修复前红态的叙述，非 V35 注册修复条目；`a3f9ee64/e22cf588/90dc2a85/c0f9bb91/1bd8e89b/5c6a1f62` 等修复无独立产品变更条目；12-24 四份新文档与本评审报告未登记。
  - 等级：**P2**（发布说明与审计轨迹）
  - 责任角色：发布经理（CHANGELOG 审核）；文档工程师/各修复 owner 提供条目
  - 建议时限：1 个工作日（随 RL-010）
  - 验证标准：CHANGELOG 按 Keep a Changelog 分类补登"修复/安全/变更/文档"，每条含提交 SHA 或 PR 号、影响面与兼容性；`check-registry-sync`/文档门禁不受影响；发布说明由 CHANGELOG 生成时无遗漏（与 `07-release-signoff-list.md` 核对，如该清单在发布工作区维护）。
  - 当前状态：**open**
  - 闭环证据：_（CHANGELOG 版本段、提交）_

- [ ] **RL-022 DBD-001 front matter 版本与版本表 1.0.4 对齐**
  - 原编号：02-M9
  - 问题：`docs/database/README.md:4` `version: 1.0.3`，版本表 `:49` 已有 1.0.4（2026-12-20）。
  - 等级：**P2**（并入 RL-005 裁决与 RL-011 工具断言；单列以保留原审计编号闭环）
  - 责任角色：DBA/文档工程师
  - 建议时限：0.5 个工作日（裁决后立即）
  - 验证标准：FM version=1.0.4 或按裁决回退/重写版本表；`check_sdlc_docs` 新版本断言 PASS。
  - 当前状态：**open**
  - 闭环证据：_（提交）_

- [ ] **RL-023 AI 网关 §13"REQ 映射待核定"与 stable-ids.json 优先级口径**
  - 原编号：02-M10
  - 问题：`docs/acceptance-criteria.md:2604` §13 标题仍为"AI 网关验证场景（REQ 映射待核定）"；`stable-ids.json` 全树不存在；`docs/requirements/README.md:60` 仍引用其 274 条优先级（P0 84/P1 166/P2 24）；`docs/testing/test-strategy.md:108` 仍称"旧 stable-ids.json…只用于编号与语义核对"；NOTIF/PDX 未入优先级口径。
  - 等级：**P2**（AI 网关为 ADR-039 独立上下文，映射不确定会影响验收范围）
  - 责任角色：AI 网关域 owner + 产品负责人（核定映射与优先级权威源）；文档工程师
  - 建议时限：5 个工作日（需一次域评审）
  - 验证标准：①§13 标题与正文映射到真实 REQ 编号或显式登记为规划态并挂 open 项；②优先级口径改由 `contracts/registries`/RTM 生成或在 REQ 注册表落字段，删除对不存在文件的现在时引用（历史说明保留）；③NOTIF/PDX 优先级补登；④`gen_traceability --check` PASS。
  - 当前状态：**待裁决 / open**
  - 闭环证据：_（域评审记录、提交）_

- [ ] **RL-024 RTM 统计行"开放项 138"口径拆分 + 生成器前缀自动发现**
  - 原编号：本次 N5；含 02-L6、02-H4 工具部分
  - 问题：`docs/traceability-matrix.md:26` 写"开放项 **138**"（=扫描锚点出现次数，`gen_traceability.py` 日志"OPEN: 138 个锚点"），去重 OPEN 编号为 136（与 `open-items.yaml` 一致，其中 open 44/closed 92）；标签易被误读为 138 个未闭风险。`scripts/gen_traceability.py:493` 前缀串硬编码 21 旧族，缺 NOTIF/PDX（实际还应覆盖 COV 等 AC/REQ 族枚举）；`--check` 只校验生成物零差异。
  - 等级：**P2**（工具与统计可信度）
  - 责任角色：工具 owner + 文档工程师
  - 建议时限：2 个工作日（与 RL-008、RL-013 同批）
  - 验证标准：①统计行区分"OPEN 引用锚点次数 / 唯一编号 / 其中 open / closed"或改标签为"OPEN 引用（含已关闭历史引用）"；②REQ/AC 前缀从需求表格与 AC 标题自动发现，`--check` 断言枚举与实际集合一致；③生成物零差异、未定义引用 0；④不改变 REQ/AC 编号定义模型。
  - 当前状态：**open**
  - 闭环证据：_（脚本提交、新生成物、测试）_

- [ ] **RL-025 迁移数量口径簇统一 + notification.md"V35"占位撞义修正**
  - 原编号：本次 N6
  - 问题：基线磁盘为 V1–V35 共 35 个结构迁移且 V35 已注册（`internal/bootstrap/migrate.go:238`）；但 `db-takeover-plan.md:117`（33 前向）与 `:141`（35 账本单元）同篇并陈、`gap-register.md:71` 同类解释分散、`notification.md:901`"本批不手填 V35"的 V35 原为未来占位，现与真实 `V35__notification_deliveries_notification_suppressions.sql` 撞义。
  - 等级：**P2**
  - 责任角色：DBA + 通知域 owner；文档工程师
  - 建议时限：2 个工作日
  - 验证标准：①统一口径脚注："截至 `<sha>` 结构迁移 V1–V35（35 个前向脚本），账本单元含 data V1/V2；历史 V1–V33 表述为 e62079af 时点"；②notification.md 占位改为"下一个可用版本号以生成器分配为准（写作时占位 V35，该号现已被通知索引迁移占用）"；③`check-migrations.sh` 与数据库字典零差异保持 PASS。
  - 当前状态：**open**
  - 闭环证据：_（提交、版本行）_

- [ ] **RL-026 术语统一：账号/账户、租户/组织、GuliangIAM/谷梁IAM**
  - 原编号：本次 N7、N11
  - 问题："账号/账户"在 10 份受控文档同文混用（代表 `docs/design/ux/profile-information-architecture.md:3,34` vs `:38,40`；`acceptance-criteria.md:40` vs `:766`）；"租户/组织"有被读成同义词的并列表述（`ADR-010:28`、`ADR-039:28`）；中文品牌名"谷梁"在 docs 零出现而 `AGENTS.md:1` 使用"谷梁IAM"。
  - 等级：**P2**（无证据显示导致错误实现，属可维护性/用户文档一致性）
  - 责任角色：产品负责人（术语裁决）+ 文档工程师；IAM/UX 域 owner 确认语义
  - 建议时限：5 个工作日（术语表先行；正文替换随各域重签，不做无审阅全局 sed）
  - 验证标准：①ENG-001 或独立术语表登记：账号（登录凭据/account）vs 账户/用户资料（profile）、租户（隔离边界，可信 organization_id 解析）vs 组织（租户内树结构）、GuliangIAM/谷梁 IAM 品牌写法；②10 个混用文件有 owner 确认的替换 PR；③新增文档模板引用术语表；④不产生链接/锚点断裂。
  - 当前状态：**open**
  - 闭环证据：_（术语表版本、替换 PR 列表）_

- [ ] **RL-027 `artifacts/` 入库规则与大体积 bundle/证据文件治理**
  - 原编号：本次 N8
  - 问题：`artifacts/` 被 git 跟踪多个约 126MB 的 bundle（`ci-gates-fixes-63e203aa.bundle`、`ci-gates-r2-d31b5624.bundle`、`ci-gates-r3-0a2549c.bundle`、`db-fold-clean-20261221T205258Z.bundle`）及证据目录；同时 REL-005/SEC-005 已开始引用 `artifacts/04-security-review.md` 等受控证据，入库价值与仓库体积/发布克隆成本缺少规则。
  - 等级：**P2**（仓库可维护性；不删除历史证据，先立规则）
  - 责任角色：发布/SRE + 架构负责人；文档工程师登记证据索引
  - 建议时限：5 个工作日
  - 验证标准：①ENG-001/ENG-006 或 `artifacts/README.md` 明确：证据 md/校验和可入库，bundle/制品/日志默认走制品库或外部存储并在 `artifacts/SHA256SUMS` 登记位置与哈希；②现有大文件给出保留/LFS/移除跟踪（保留历史）方案与仓库体积评估；③REL-005 证据引用路径与规则一致；④发布打包排除非交付 artifacts 规则写入部署/发布文档。
  - 当前状态：**待裁决 / open**
  - 闭环证据：_（规则提交、制品库位置、体积对比）_

- [ ] **RL-028 REL-005 与 REL-003/004/TST-004 正文双向引用及 COV 等新前缀枚举**
  - 原编号：本次 N10
  - 问题：REL-005 `:21-23,189-190,201-203` 正向引用旧报告，但 REL-003/004/TST-004 无回链（FM reciprocity 只管 doc_id 元数据，正文级验收文档关系无门禁）；REL-005 使用的 AC-COV-* 前缀未在 RTM 前缀行枚举。
  - 等级：**P2**
  - 责任角色：文档工程师 + 测试负责人
  - 建议时限：1 个工作日（回链随 RL-003 升版；前缀随 RL-024）
  - 验证标准：旧报告新版本行增加 REL-005 台账链接与"以台账为逐项勾选容器"说明；RTM 前缀自动发现覆盖 COV/NEG；`check-doc-anchors`/`check-doc-reciprocity` PASS。
  - 当前状态：**open**
  - 闭环证据：_（提交）_

---

# 四、P3 低（6 条）

- [ ] **RL-029 DBD-006 重复旧版本表删除/镜像化**
  - 原编号：02-L1
  - 问题：`docs/database/gap-register.md:213-221` 第二张版本表止于 1.2.4，主表在 `:32-42` 已至 1.4.0。
  - 等级：**P3**｜责任：文档工程师/DBA｜时限：0.5 工作日
  - 验证标准：删除重复表或改为由主表生成的完整镜像；`check_sdlc_docs`/锚点门禁 PASS。
  - 当前状态：**open**｜闭环证据：_（提交）_

- [ ] **RL-030 REQ-001/REQ-004 无落点占位语替换**
  - 原编号：02-L2
  - 问题：`docs/requirements/README.md:39` 同短语"版本库外过程证据（未纳入仓库）"重复两次且无落点；`docs/requirements/data.md:35` 句尾同类占位。
  - 等级：**P3**｜责任：文档工程师/产品｜时限：0.5 工作日
  - 验证标准：替换为责任角色+证据类型+归档位置（或按 RL-009 统一标签）；`check_sdlc_docs` 占位/TODO 红线 PASS。
  - 当前状态：**open**｜闭环证据：_（提交）_

- [ ] **RL-031 TST-001 版本表行序规整**
  - 原编号：02-L3（并入 RL-011 工具与规则批次）
  - 问题：`docs/testing/test-strategy.md:51-54` 顺序 1.0.3→1.0.0→1.0.1→1.0.2。
  - 等级：**P3**｜责任：文档工程师/测试负责人｜时限：随 RL-011
  - 验证标准：符合 ENG-001 新行序规则；FM version 与当前行一致。
  - 当前状态：**open**｜闭环证据：_（提交）_

- [ ] **RL-032 `check-doc-facts.sh` 旧计数拦截名单扩充 + 仓库根卫生门禁**
  - 原编号：02-L7；关联 RL-006、RL-016
  - 问题：`scripts/check-doc-facts.sh` 对 `280|230|165` 等旧数字零命中拦截；本基线旧值仍在；仓库根过程件无门禁（`check-docs-root.py` 只覆盖 `docs/` 根）。
  - 等级：**P3（工具维护性；但其拦截的问题为 P2）**｜责任：工具 owner/文档工程师｜时限：2 工作日
  - 验证标准：①脚本维护"无 as-of/非历史版本行的现在时易变计数"规则与白名单（历史报告/版本表豁免），覆盖 280/230/165/V28/V33/780/565/12.18.0；②新增仓库根受控文件白名单检查（或扩展 check-docs-root）；③在当前基线跑出的存量命中全部有对应 RL 编号的白名单/基线，不静默放宽；④接入 `verify-docs.sh`/CI。
  - 当前状态：**open**｜闭环证据：_（脚本 PR、基线文件）_

- [ ] **RL-033 `docker-entrypoint.sh:7-8` 自动迁移注释与实际默认值对齐**
  - 原编号：02-L8（参数转发已修复，注释残余）
  - 问题：头注释仍写"auto when … or `APP_ENV != production`"；实际 `docker-entrypoint.sh:111-123` 非生产也以 `need_migrate=false` 起步，仅 `AUTO_MIGRATE/AUTO_SEED` 真值才执行（默认 false）；转发逻辑 `:19-21,88-95` 已正确处理前导 `migrate` 字。
  - 等级：**P3（代码注释；按角色边界由运维/全栈改代码 PR，文档工程师只提建议）**｜时限：0.5 工作日
  - 验证标准：注释改为"仅显式 flag 或 AUTO_MIGRATE/AUTO_SEED 真值执行，默认关闭"；shell 注释与 `--help`/`docs/operations/deployment.md` 启动开关表一致；entrypoint 相关测试 PASS。
  - 当前状态：**open**｜闭环证据：_（代码 PR 链接）_

- [ ] **RL-034 `document-templates.md` 双 `approver:` 示例导致统计噪声与占位规范**
  - 原编号：本次 N12
  - 问题：`docs/engineering/document-templates.md` 含 2 个 `approver:` 行（真实 FM 示例 + 模板示例），使全仓 `grep '^approver: null'` 为 123 而受控文档为 122。
  - 等级：**P3**｜责任：文档工程师+工具 owner｜时限：0.5 工作日
  - 验证标准：模板示例使用明确占位（如 `approver: <批准后填写，草稿为 null>`）并被 `check_sdlc_docs`/统计脚本白名单识别；统计脚本只统计 `doc-ids.yaml` active 文档；输出受控文档批准率口径。
  - 当前状态：**open**｜闭环证据：_（提交）_

---

# 五、已复核关闭 / 部分关闭项（证据留痕，无需重复整改）

- [x] **RL-C01（原 02-B2）迁移链 V35 注册与错误语义红灯 —— 已修复**
  - 证据：`internal/bootstrap/migrate.go:238` 注册 `{Kind: db.KindStructure, Version: 35, Name: "notification_deliveries_notification_suppressions", ...}`；`go test ./internal/platform/db/ -run TestEmbeddedMigrationSetPlansCleanly -count=1` 与 `go test ./internal/bootstrap/ -run 'TestMigrationsDeclareContiguousStructureChainAndSingleDataBaseline|TestStructureSchemaFilesAreRegistered' -count=1` 本评审实跑均 ok；`python3 scripts/check-error-semantics.py` exit 0（pending 0）；`bash scripts/check-migrations.sh` exit 0，`scripts/check-migrations.sh:535-551` 新增注册集合↔磁盘文件双向对账。修复提交：`a3f9ee64`/`e22cf588`（V35 与 DROP INDEX 限定符）、`90dc2a85`/`c0f9bb91`（9 处 400→422 + 字段 details）。残余文档登记问题转 RL-021。

- [x] **RL-C02（原 03-P0-1）DSAR/隐私控制台前端缺失 —— 已修复（代码），文档回写转 RL-003/RL-010**
  - 证据：`web/src/pages/privacy/` 下 `DsarListPage.tsx`、`DsarDetailDrawer.tsx`、`DsarCreateModal.tsx`、`DsarRejectModal.tsx`、`EraseReviewModal.tsx`、`useDsarConsoleController.ts`、`dsar-model.ts`、`DsarStatusTag.tsx` 及测试/模型测试共 10 文件；合并 `5c6a1f62`（INTEGRATION-REPORT 记 7 端点 + 56 测试）。注意：实现存在不等于 REL-005 NEG/验收已签署，验收状态仍以 RL-001/RL-003 为准。

- [x] **RL-C03（原 03-P0-8）通知死信/尝试前端接线 —— 已修复（代码），文档失实转 RL-007**
  - 证据：`web/src/pages/notifications/NotificationListPage.tsx:23-25`（attempts/retry API 导入）、`:94-102`（查询与带原因 retry mutation）、`:343-346`（attempts/maxAttempts 列）、`:382-383,420`（查看尝试按钮与抽屉）。

- [x] **RL-C04（原 03-P0-3）SCIM 列表 limit 上限 —— 部分修复；深分页转 OPEN-API-89**
  - 证据：`internal/app/scim/sort.go:10-11` `scimMaxCount = 100`、`:80-94` 超限归一；`internal/app/scim/pagination_boundary_test.go:31` 边界回归。未完成：OFFSET 深翻页 keyset/上限裁决，`contracts/registries/open-items.yaml:980-986` OPEN-API-89 保持 open（severity low，含游标形态前置裁决）。

- [x] **RL-C05（原 03-P0-4）出站 SSRF 收敛 —— 大部分修复；OPEN-API-119 按证据保持 open**
  - 证据：提交 `1bd8e89b`（S-02/S-03/S-04）：`internal/platform/ssrf` 统一闸门、`RUNTIME_ALLOW_PRIVATE_TARGETS`、注册网段 `runtime.private_targets`（元数据/链路本地恒阻断），覆盖 MCP 内网扫描、RADIUS UDP、SMTP/Syslog、AI Gateway；`open-items.yaml:1324-1333` 列明真实网络靶场、其余 SDK 链、`enableProxy` 授权裁决未完成，关闭条件未满足故不关闭（符合 AGENTS.md 不变量 9）。

- [x] **RL-C06（原 02-L8 代码部分）entrypoint 命令字转发 —— 已修复；注释残余转 RL-033**
  - 证据：`docker-entrypoint.sh:19-21` 兼容说明、`:88-95` 前导 `migrate` shift 转发 `up [--seed]`。

---

# 六、跨专项延续项（03 缺口报告仍 open 的 P0，本台账只跟踪文档映射/验收挂载）

- [ ] **RL-X01（原 03-P0-2）撤销其他会话的 refresh family 级联与 SID 传播 —— 仍 open（待动态验证）**
  - 现状证据：`internal/app/sessions/revoke_other_sessions.go:13-54` 仅 `RevokeByUserExcept`+SSF+审计；`internal/infra/postgres/sessions/sql.go:217-223` 仅 UPDATE sessions；`refresh_tokens` 无 sessions 外键，family 撤销在 `internal/app/tokens/refresh_token.go` 自管；`OPEN-API-102` 仍 open（`open-items.yaml:1159` 起）。
  - 文档侧动作：确认 REL-005 NEG-05（`:127-141`）与 SEC-006 §5.2/§7 已覆盖；在 RL-013 映射中建立 AC-SESSION/AC-RISK 到代码/测试的链路；动态复验前不得在文档宣称"级联已修复"。
  - 责任：会话/认证域 owner + 测试/安全｜验证：隔离 PG 会话+refresh 链路用例、REL-005 NEG-05 证据与签署。

- [ ] **RL-X02（原 03-P0-5）TOTP 步级防重放持久化 —— 仍 open**
  - 现状证据：`grep last_used_step/last_totp/totp_last contracts/schema/` 0 命中；`contracts/schema/20_identity.yaml` 仅 `totp_secret`。
  - 文档侧动作：在 SEC-005/REL-005 或 open-items 中确认对应条目与 NEG/AC 挂载（若缺 OPEN 编号，由安全 owner 登记，文档工程师同步映射）；不得在验收文档记为已通过。
  - 责任：认证域 owner + 安全。

- [ ] **RL-X03（原 03-P0-6）公共发码端点用途/挑战绑定 —— 仍 open**
  - 现状证据：`OPEN-API-98` 仍 `status: open`（含④公共发码无用途绑定）。
  - 文档侧动作：REL-005 负向测试族与 AC 映射补挂（如归入 NEG-02 凭据/验证码重放类）；RL-013 建立 code_reference 存在性校验。
  - 责任：认证域 owner + 安全。

- [ ] **RL-X04（原 03-P0-7）DPoP 传播至 refresh/client_credentials —— 仍 open**
  - 现状证据：`OPEN-API-121` 仍 open；ADR-014/DES-003 保持 Target/Open 口径（当前一致，无需改文档为已实现）。
  - 文档侧动作：RL-013 映射时关联 ADR-014 与 OPEN-API-121；复验后再走文档状态更新。
  - 责任：认证/令牌域 owner。

---

# 七、台账维护与本维度结论

1. 本台账与 `03-docs-consistency-review.md` 同批交付，路径：`/home/trae/iam-launch-20261224/review/04-doc-remediation-ledger.md`；只读评审，未改动基线仓库受控文档。
2. 建议联合评审会先对 **RL-001~RL-006 的"待裁决"项**形成会议结论（批准/驳回/补证据/定责任人与日期），再由文档工程师按授权批量执行 RL-007~RL-034 中的纯文档项；所有状态翻转必须有本台账要求的证据。
3. 闭环率统计口径：P0/P1 条数以评审会确认的基线为准；`已修复` 与 `已关闭-证据` 计入闭环，`待裁决` 不计入文档工程师可独立闭环范围；`转登记` 项须附目标台账/OPEN 编号。
4. **本维度总结论**：骨架治理（ID/闭包/链接/AC/RTM/门禁）健康且本基线修复了 B2 代码红灯；但文档当前态、签署与跨层追溯是上线前主要文档风险。建议"证据复验 + 评审签署（RL-001~005）"与"纯文档纠正批次（RL-007~012、RL-014~034）"并行，根因能力建设（RL-013/RL-024/RL-032）纳入下一轮迭代；在 RL-001 签署闭环前，发布文档维持"未验收/未发布"的如实状态是正确的，不应为追求形式上的全绿而翻状态。
