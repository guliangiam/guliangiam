# 07 · 联合评审签署表（三角色）

| 项 | 内容 |
|---|---|
| 评审名称 | 谷梁 IAM 发布候选四维联合评审（产品体验 / 技术架构 / 开发可落地 / 文档可维护） |
| 评审日期 | 2026-12-24 |
| 评审基线 | 代码树 `/home/trae/iam-launch-20261224/work/baseline`，`develop` = **`3e27e98e2395993e8cb5ac480889d9768090617d`**（已 `git rev-parse HEAD` 复核，工作树干净） |
| 输入文件（只读） | [01-product-experience-review.md](./01-product-experience-review.md)、[02-architecture-review.md](./02-architecture-review.md)、[03-docs-consistency-review.md](./03-docs-consistency-review.md)、[04-doc-remediation-ledger.md](./04-doc-remediation-ledger.md) |
| 收敛产物 | [05-joint-review-record.md](./05-joint-review-record.md)（四维评分、35 项合并清单 J-01~J-35、17 条待裁决 JD-01~JD-17、Go/No-Go 结论）、[06-unified-design-plan.md](./06-unified-design-plan.md)（文档地图、术语表、边界职责、状态机与四冲突簇终稿） |
| 当前总体结论 | **发布签署：NO-GO（证据复验、签署链与 P0 裁决未闭环）；整改与统一设计开发：GO（有条件，以本表三角色签署及评审会裁决为生效前提）**——详见 [05] 第 4 节 |
| 签署纪律 | ①本表仅三行角色签署位，不预填姓名、不代签、不使用电子印章图片；②每位签署人须本人填写姓名、结论与日期；③"待签署"不代表反对，仅表示签署动作尚未发生；④签署只覆盖各行"确认范围"，发布、法务、DBA、安全等其他批准仍在 REL-001~005、SEC-005/006/007、OPS 等既有受控容器中完成，不以本表替代（[05] J-01/J-12/JD-17）；⑤签署后如基线 SHA 变化或 [06] 出现新版本，须重新确认 |

---

## 签署行（共三行）

| 角色 | 确认范围 | 确认依据（文件 / SHA / 关键锚点） | 签署状态 | 签署人姓名 | 个人结论（同意 / 有保留同意 / 不同意）与保留项编号 | 签字与日期 |
|---|---|---|---|---|---|---|
| **产品原型师** | 确认 [01] 产品体验评审（PE-01~PE-22、C1~C13、D1~D7）的问题与证据归属；确认 [05] 中产品侧合并项 **J-04、J-06、J-07、J-15、J-21、J-22、J-23、J-24、J-31、J-32、J-33** 与待裁决 **JD-03、JD-04、JD-06、JD-07** 的推荐口径；确认 [06] 第二部分术语表（产品/IA 相关条目）、第 12 节通知域分层与 IA、第 13 节 DSAR 产品口径、第 14 节 Provider 交互状态词、第 16 节体验相关防漂移规则可作为后续设计与前端开发依据；知晓发布 NO-GO 中产品侧前置条件（演示数据范围裁决、通知追认与标识、关键旅程 E2E 证据、DSAR 受理与 IA） | 报告：`01-product-experience-review.md` 全文（结论 §0、问题 §2、正向资产 §4、放行条件 §5、裁决点 §6）。收敛件：`05` §1 产品体验行、§2 上述 J 编号、§3 上述 JD 编号、§4；`06` §2 文档地图、§3 术语表、§12-§14、§17 前端变更顺序。代码锚点（SHA `3e27e98e`）：`web/src/features/onboarding/tour-steps.tsx`、`web/src/features/navigation/menu.tsx:162-186,287-328`、`web/src/app/router/infra-routes.tsx:146-147`、`web/src/pages/account/AccountPage.tsx:33-37`、`web/src/pages/privacy/dsar-model.ts:85-161,211-231`、`web/src/pages/privacy/DsarCreateModal.tsx:51-97`、`web/src/pages/notifications/NotificationInboxPage.tsx:597-605`、`web/src/pages/providers/ProviderDetailPage.tsx:262-282`；需求源 `docs/requirements/functional.md:488-499`、`docs/acceptance-criteria.md:2570,3028-3034` | **待签署** | （留空，本人填写） | （留空；如有保留请引用 J/JD 编号） | 签字：__________　日期：____-__-__ |
| **架构师**（联合评审小组组长） | 确认 [02] 架构评审（ARCH-V1/V2/V3/V4 共 21 条、已验证控制、D-1~D-9）的技术判断；对 [05] 四维评分与联合结论、35 项合并清单及 **JD-01~JD-17 全部推荐选项**的技术一致性负责；确认 [06] 全文作为统一设计终稿的技术基线——SSOT 文档地图、术语表、ADR-039 上下文与分层边界、DSAR/通知/Outbox/SEC-005 四组状态机收敛、通知域/DSAR/Provider/SEC-005 四冲突簇方案、M0-M5 迁移步骤与变更顺序；确认本次仅新增 05/06/07 三文件、未改代码与受控文档；知晓 JD-08 错误语义以基线复跑 exit 0 收敛、Outbox 采用不改运行行为的兼容登记方案、SEC-005 保持 Target 不得提前落地 | 报告：`02-architecture-review.md` 全文（总体结论 §0、已核实事实 §1、代码领先文档清单 §2、根因 §3、治理问题 §4、建议 §5、问题总表 §6、未验证边界 §7、裁决点 §8、结论 §9）。收敛件：`05` 全文；`06` 全文。代码/契约锚点（SHA `3e27e98e`，2026-12-24 组长只读复核）：`internal/domain/privacy/dsar.go:21-45,146-205`、`internal/domain/notifications/delivery.go:23-46`、`internal/app/notifications/worker.go:37,246-249`、`internal/bootstrap/wire_domains.go:159-161`、`internal/platform/outbox/outbox_status.go:20-80`、`contracts/schema/80_governance.yaml:601-610,814-870`、`contracts/registries/state-machines.yaml`（39 聚合；outbox `:287-311`；无 dsar/notification/ticket 聚合）、`docs/security/binding-lifecycle-security-spec.md:59-60,102,145-153`、`internal/bootstrap/migrate.go:237-238`；基线核验：`git rev-parse HEAD` = `3e27e98e2395993e8cb5ac480889d9768090617d` | **待签署** | （留空，本人填写） | （留空；如有保留请引用 J/JD 编号） | 签字：__________　日期：____-__-__ |
| **文档工程师** | 确认 [03] 文档一致性评审（V1~V12、N1~N12、02 报告 27 项复核、五层追溯模型）与 [04] 整改台账（RL-001~RL-034、RL-C01~C06、RL-X01~X04）的台账完整性；确认 [05] 中文档/治理类合并项 **J-01、J-02、J-05、J-08~J-14、J-18、J-25、J-26、J-28、J-29、J-34、J-35** 与待裁决 **JD-01、JD-02、JD-09~JD-17** 的处置路径；确认 [06] 第一部分文档地图（保留/合并/归档/重写/新增与目标目录）、M0-M5 迁移步骤、第 16 节防漂移规则可作为文档整改与门禁立项依据；确认 122 份受控文档 doc_id/路径映射已经基线 front matter 逐一核对；承诺执行中不手改生成物、不代签、不把 draft/FAIL 无证据翻转为 approved/PASS，历史报告只追加版本不回改 | 报告与台账：`03-docs-consistency-review.md` 全文（总体结论 §一、门禁实测 §2、元数据 §3、台账复核 §4、专项 §5、五层模型 §6、问题清单 §7、结论 §8）；`04-doc-remediation-ledger.md` 全文（RL-001~034 主表、C01~C06 复核、X01~X04、使用规则）。收敛件：`05` §1 文档可维护行、§2 上述 J 编号、§3 上述 JD 编号；`06` §1-§4、§16、§17。基线事实（SHA `3e27e98e`）：122 份受控文档 front matter（含 `docs/README.md:47-55`、`docs/engineering/document-control.md:65,214-215`、`scripts/check_sdlc_docs.py:214-215`、`scripts/gen_doc_ids.py:86`）；`contracts/registries/doc-ids.yaml:13`；根过程件 4 md+1 html；`docs-archive/pre-sdlc-20261213/` 只读约束（AGENTS.md §5） | **待签署** | （留空，本人填写） | （留空；如有保留请引用 J/JD/RL 编号） | 签字：__________　日期：____-__-__ |

---

## 签署说明

1. **生效条件**：三行均为"同意"或"有保留同意"（保留项有明确 J/JD/RL 编号与处置期限）后，[06-unified-design-plan.md](./06-unified-design-plan.md) 作为后续开发与文档整改唯一依据生效；任一角色"不同意"时，对应范围退回联合评审会复议，[05] 第 4 节的双结论（发布 NO-GO / 整改 GO）中"整改 GO"仅在无否定签署且按 M0 执行的前提下维持。
2. **未包含的批准**：本表不包含发布经理、测试负责人、安全负责人、DBA/SRE、产品/法务对 JD-03（演示范围）、JD-06（冷静期对外承诺）、J-03/J-04/J-20（复验与演练证据）、J-27/RL-X（安全遗留）的批准；这些必须分别落入 REL-001~005、TST-004、SEC-005/006/007、OPS-003/006/007 与 OPEN 项系统，签署状态同样保持"待签署/待验证"，不得由本表推定。
3. **证据真实性**：本批文件引用的所有 `文件:行号` 与命令结果来自四份输入报告及组长在 `3e27e98e` 干净检出上的只读抽检；未执行 go test、真实 PG18/Redis、前端构建或浏览器 E2E，未验证边界已在 [05] 第 5 节与 [06] 对应条目登记。
4. **变更与重签**：基线 SHA 变化、[06] 升版、JD 裁决被评审会推翻或证据复验结论变化时，本签署表对应行须重新确认；旧签署记录随版本保留，不得覆盖。
5. **文件纪律**：本次联合收敛只新增 `05-joint-review-record.md`、`06-unified-design-plan.md`、`07-signoff-sheet.md` 三个文件，未修改 `/home/trae/iam-launch-20261224/review/` 内任何既有文件、受控文档或基线代码；本文件签署位在本人手写/电子签署前一律为"待签署"。

---

*文件编号：07（联合评审收敛包之三）｜生成日期：2026-12-24｜基线：`3e27e98e`｜状态：待三角色签署*
