# 01 · 产品体验合理性维度评审意见（跨职能联合评审专项小组）

| 项 | 内容 |
|---|---|
| 评审维度 | 产品体验合理性：开箱体验、权限感知空态、错误提示、引导流程、通知与 DSAR 等已落地能力在设计文档中的一致描述，以及设计 ↔ 实际页面行为的对齐 |
| 代码基线 | `/home/trae/iam-launch-20261223/bundles/push-final.bundle`，`develop` = `3e27e98e2395993e8cb5ac480889d9768090617d`（2026-12-24 13:39，merge 远端 `4d4e7c7`） |
| 证据根（只读 worktree） | `/tmp/iam-review-3e27e98e`（由 bundle fetch 后 `git worktree add --detach` 建立，评审期间未做任何写操作；所有 `路径:行号` 均对应该 worktree） |
| 文档规模 | `docs/` 下 156 份 Markdown / 37,808 行；其中带 `GL-IAM-*` doc_id 的受控文档 122 份（ADR 46、DES 17、ARC 9、REQ 5、SEC 8、REL 5、TST 4、OPS 7、ENG 8、DBD 8、BIZ 2、GOV 2） |
| 前端规模（基线实测/门禁复跑） | 路由 194、页面文件 178、菜单 9 组 / 75 子项、语言目录 14；`python3 scripts/check-frontend-coverage.py` 本评审实跑输出 `PASS: 路由、页面、菜单与《控制台设计》菜单表互相闭合` |
| 评审方式 | 核心 UX/控制台/验收/发布文档逐份通读 + 全量关键词扫描（DSAR/通知/空态/403/错误码/Tour/演示数据/冷静期等）+ 前端代码与注册表抽样核对 + 只读门禁复跑；未运行 Go/Playwright/真实 PG 测试，未启动服务做浏览器走查 |
| 证据分级 | 沿用 `docs/engineering/review-playbook.md` 的 L1 代码/契约事实、L2 测试证据、L3 文档自述、L4 目标设计、L5 外部输入、L6 待确认；每条意见尽量同时给出文档侧与实现侧证据 |
| 重要提醒 | `/workspace/guliangiam-pwanz5z7` 当前 HEAD 为 `43f4ec22`（较评审基线新，`docs`+`web/src` 有 91 文件差异），**本报告所有行号与结论以 `3e27e98e` 为准**，不得直接套用工作区行号 |

> 本报告只做审查与建议，不修改任何受控文档或代码。报告中的「问题」均为评审意见，等级判定服务于小组 Go/No-Go 裁决，不等同于线上缺陷或安全结论。

---

## 0. 结论摘要

- **本维度结论：有条件通过（偏紧）。** 设计体系完整、证据纪律总体良好：P0/P1 体验切片有独立编号（PDX 20 条、NOTIF 12 条）与目标 AC（§15/§16 共 28 条全部自标「目标验收，未执行」），核心体验资产（六步 Tour 与重放、Provider 分级探测、权限感知空态示范、DSAR 工作台、通知四页面、403/404/错误追踪面）在基线代码中真实存在且接线，未发现把目标设计伪造为 PASS 的系统性行为。
- 但存在 **4 项高等级问题**，集中在两类：①发布/验收/安全报告在同一基线树内状态自相矛盾且与新合并代码、注册表漂移，直接影响发布决策可信度（PE-01、PE-17）；②P0 开箱演示链路整体缺失、通知族「未批准排期却已上线菜单」、DSAR 状态机在文档/代码/注册表三处口径不一（PE-04、PE-09、PE-13）。
- 问题统计（共 21 项）：**严重 0、高 4、中 11、低 6**；另有 13 组跨文档口径冲突登记在 §3，7 个需小组共同裁决的争议点登记在 §6。
- 「有条件」的五项前置条件见 §5。若小组将 AC-PDX-001/002（演示开箱）、AC-PDX-004（统一状态体验）、AC-PRIV-001（DSAR 真机证据）作为本次发布硬门禁，则在证据补齐前，本维度对**发布候选**应转为「不通过」；对**设计文档本身的评审**维持「有条件通过」。

| 等级 | 编号 |
|---|---|
| 高 | PE-01、PE-04、PE-09、PE-13 |
| 中 | PE-02、PE-03、PE-06、PE-07、PE-10、PE-12、PE-14、PE-15、PE-16、PE-17、PE-18 |
| 低 | PE-05、PE-11、PE-19、PE-20、PE-21、PE-22 |

---

## 1. 评审覆盖与方法

### 1.1 逐份通读（全文或接近全文）

- `docs/design/ux/auth-branding-experience.md`（GL-IAM-DES-015，678 行）
- `docs/design/ux/profile-information-architecture.md`（GL-IAM-DES-014，522 行）
- `docs/design/ux/provider-unified-entry.md`（GL-IAM-DES-016，547 行）
- `docs/design/frontend/console.md`（GL-IAM-DES-009，312 行）
- `docs/design/frontend/registry.md`（无 doc_id 的生成注册表，248 行）
- `docs/adr/ADR-046-…p0p1-delivery-scope-and-closure-register.md`（138 行）、`docs/adr/ADR-045-…notification-channel-orchestration.md`（结构与 frontmatter）
- `docs/acceptance-criteria.md`（GL-IAM-REQ-005，3307 行；重点 §15 NOTIF、§16 PDX、AC-PRIV-001/002 与权限/错误相关 AC）
- `docs/requirements/functional.md`（GL-IAM-REQ-002）§20 NOTIF 族说明（:488）、§21 PDX 20 条（:490-519）
- `docs/release/acceptance-report.md`（GL-IAM-REL-003，197 行，全文）
- `docs/engineering/review-playbook.md`（GL-IAM-ENG-008，342 行，评审格式与证据分级）

### 1.2 专题核查（关键词全量扫描 + 选读段落 + 代码对照）

- 需求/非功能/数据：`docs/requirements/non-functional.md`（PRIV-001 等）、`docs/requirements/data.md`（DSAR 清理链路）、`docs/requirements/README.md`
- 设计：`docs/design/governance/identity-governance.md` §8 隐私/DSAR（:266-297）、`docs/design/infrastructure/notification.md`（GL-IAM-DES-017，902 行；frontmatter、章节目录、§10 两段式绑定）、`docs/design/iam/core.md`、`docs/design/refactor/{roadmap,doc-review-plan,static-baseline,blueprint}.md`
- 发布/测试/安全：REL-001/002/004/005、TST-001/002/003/004、`docs/security/audits/data.md`（SEC-004）、`docs/security/compliance-claims-baseline.md`（SEC-007）
- 注册表/生成物：`contracts/registries/open-items.yaml`（136 条）、`state-machines.yaml`、`provider-kinds.yaml`、`permissions.yaml`、`docs/generated/{state-machine-registry,open-item-registry,naming-registry,known-red-registry}.md`、`CHANGELOG.md` 顶部批次
- 前端实现：`web/src/app/router/*`、`web/src/app/layout/{AppShell,ResourceGate}.tsx`、`web/src/features/onboarding/*`、`web/src/features/navigation/menu.tsx`、`web/src/shared/ui/{StateView,GuidedTour,QueryErrorResult,ErrorTraceDetails,PermissionGuard,TestConnection*}`、`web/src/pages/{providers,invitations,notifications,privacy,account,users,settings}/*`、`web/src/shared/lib/server-error.ts`、`web/src/shared/api/{http.ts,paths.ts}`、`web/src/shared/i18n/locales/{zh-CN,en}/common.json`

### 1.3 覆盖限制（诚实声明）

- 46 篇 ADR 正文仅全文读 ADR-045/046，其余以索引与关键词覆盖；13 份数据库字典、`docs-archive/` 未逐字读；这与「逐份通读 docs 全部设计文档」的期望存在差距，本报告以「产品体验相关段落全覆盖 + 可追溯证据」替代字面逐行。
- 未启动后端/前端服务，未做真实点击、视口/主题/读屏走查；交互结论来自代码、单测文件名与文档自述，**不能替代 AC-PDX 要求的浏览器 E2E 与真实库证据**。
- 子代理参与了发布报告与文档广度扫描，其关键结论（REL 矛盾、计数漂移、F7/F8 提交祖先关系）均已由主审用 Read/Grep/Shell 复核；复核不到的内容未写入结论。

---

## 2. 评审意见清单（四维字段：等级 / 影响范围 / 建议与优先级 / 责任人 / 验证标准）

### A 组 · 发布口径与证据治理（影响产品决策与客户承诺）

#### PE-01 ｜高｜发布验收报告内部状态矛盾，且与基线代码/注册表漂移，Go/No-Go 证据不可直接引用

- **影响范围**：发布评审、客户验收口径、审计与签署链；产品/发布经理若直接引用 REL-003 结论，会得到同一份文档内互相冲突的事实。
- **证据（基线 3e27e98e）**：
  1. **OPEN-API-126 同一文档内「开放 / 已关闭」并存**：`docs/release/acceptance-report.md:133` 专项表写「**`OPEN-API-126` 保持 open（④ 缺脚本、无 `shifted_ptype` 指标）**」、`:171` 遗留表写「`OPEN-API-126` 开放」；同文件 `:56`、`:65`、`:172`、`:185` 又详细记述「A+B+C+D 已闭环、`closed: true`」。`docs/release/delivery-validation-report.md:125,:130,:142`、`docs/testing/test-report.md:129` 同样残留「保持 open/开放」。而唯一事实源 `contracts/registries/open-items.yaml:1413-1422` 为 `status: closed`/`closed: true`，生成件 `docs/generated/open-item-registry.md:155` 一致。
  2. **备份恢复「已演练/PASS」与「演练未执行」并存**：`acceptance-report.md:159` 备份恢复行实测结果标 **PASS**、结论列写「**已演练**」，但证据列是「待填写」；同文件 `:65` 同段又写「备份恢复演练未做」、`:185` 写「备份恢复演练未执行」；`test-report.md:88` 记「166 表行数/md5/账本/授权指纹比对 PASS」，`:147` 限定「PITR/异地恢复未演练」、`:156` 总结「备份恢复演练……未执行」。行级比对不等于恢复演练，「已演练」措辞构成过度声明。
  3. **F7/F8「待修」与修复已进入基线矛盾**：`acceptance-report.md:173-174`、`delivery-validation-report.md:157-158`、`test-report.md:130-131` 均写 F7（`GET /api/v1/privacy/consents` 500）、F8（不存在 UUID 返回 500/400 应 404）「待修」；但修复提交 `caacc9bb` 经 `git merge-base --is-ancestor` 验证**已是 HEAD 祖先**，且 `internal/transport/http/api/v1/actions/versions_contract_test.go:24` 存在「F8：……400/404 契约」测试，`CHANGELOG.md:476`（12-21 批次）记载修复与 46/46。报告冻结基线为 `F=e62079af`（`acceptance-report.md:60`），对该历史基线自述自洽，但在评审基线 `3e27e98e` 下已陈旧，报告未加「后续变更」附录。
  4. **多基线并存**：REL-001/002/003/004/TST-004 frontmatter 用 `e62079af`，REL-005 用 `b1d9942`，ADR-046 用完整 `1a8d1d94`，正文另出现 `48579fea/e7333a0a/9a88fe18/30378d7d` 等 SHA；`delivery-validation-report.md:143` 引用的仓外证据目录 `/trae/shared/agv2_*/rerun-48579fea/` 不在本基线（L6 待确认归档可达性）。
- **问题与建议**：这些报告自身结论是克制的（REL-003 `:56,:185` 与 REL-004 `:54,:189`、TST-004 `:156` 均为「不通过/FAIL」，且 `release-record.md:103` 如实保持「当前为**未发布**」、签署位全空），问题在于**同一受控文档未随 12-21/12-22 合并回更**，读者会抓到互相矛盾的句子。建议：①发布经理 + 测试负责人以 `3e27e98e` 为候选基线出「基线差异附录」，对 OPEN-126、备份、F7/F8、DSAR 四项逐条标注「历史基线结论 / HEAD 现状 / 复跑证据链接」；②把 `acceptance-report.md:159` 的「已演练」改为「隔离库行级一致性比对 PASS；恢复演练 NOT_RUN（见 AC-PDX-020）」；③F7/F8 在候选环境复跑 46 例 HTTP E2E 后再改状态，禁止仅凭代码祖先关系直接关闭。
- **优先级**：**P0**（发布评审前必须完成口径统一）。**责任人建议**：测试负责人（复跑）+ 发布/文档负责人（回改）+ DBA（备份措辞与证据）。
- **验证标准**：`grep -n "保持 open\|OPEN-API-126 开放" docs/release docs/testing` 在新附录/回改后 0 命中或均带历史基线限定；REL-003/004/TST-004 中备份/F7/F8/DSAR 状态与 `open-items.yaml`、真实复跑记录一一对应；评审小组能仅凭报告 + 附录回答「候选 SHA 上什么已验证、什么 NOT_RUN」。

#### PE-02 ｜中｜报告计数与 HEAD 注册表漂移，文档引用的规模数字易误导读者

- **影响范围**：发布说明、覆盖率决策、对外材料中的规模表述。
- **证据**：报告自称 OpenAPI 780 ops / 565 paths（`delivery-validation-report.md:89,118`、`test-report.md:72`，冻结基线 `e62079af`）；HEAD 实测 `CHANGELOG.md:474` 记载重生成结果为 **583 paths / 801 operations**，与当前 `openapi/openapi.yaml` 一致。受控文档 114 份/ADR 44 篇/AC 230 条（`delivery-validation-report.md:64-68,144`）在 HEAD 为 **122 doc-id、ADR 46、AC 258**（新增 NOTIF 8 + PDX 20）。仍一致的计数：14 语言目录、194 路由/178 页面/75 菜单/9 组（本评审复跑门禁 PASS）、156 份 Markdown。
- **建议**：所有规模数字在发布材料中统一标注「截至 `<sha>`」；以生成物（`docs/generated/*`、`registry.md`）为唯一现行口径，历史报告数字保留在版本沿革表即可，不在正文现在时段落重复。
- **优先级**：P1。**责任人**：文档负责人 + 发布经理。
- **验证标准**：REL 文档正文现在时计数均可由 `python3 scripts/gen_* --check` 与注册表复算；带日期/SHA 限定的历史数字允许保留。

#### PE-03 ｜中｜错误语义基线残留与「错误码单一源」目标存在未闭合缺口，需在体验评审中登记

- **影响范围**：错误提示一致性（PDX-004、FE 错误规范）、前端错误文案映射可信度。
- **证据**：`CHANGELOG.md:474`（2026-12-22 P0-4 批次）末尾自认「`check-error-semantics.py` 仍 exit 1，但 9 个 `invalid_argument`→400 站点全部为预存基线（`internal/app/notifications/{governance,publisher,render}.go` 8 个、`internal/app/privacy/consent_service.go` 1 个）……按范围纪律不在本批修改」；而 `docs/generated/known-red-registry.md:30` 仅 1 条且 `baseline_failures: 0`。两处基线口径是否同一体系需确认（L6）。规范要求见 `docs/GuliangIAM-开发规范.md:90-97`（不得为前端体验把错误统一改成 200/400）、ADR-042 错误码单一源。
- **建议**：测试/架构负责人确认该 9 处是否登记为 known-red 或开放项并给出修复批次；若属有意保留，在错误码注册表/known-red 中可追溯，避免前端按统一状态码设计后遇到例外。
- **优先级**：P1。**责任人**：架构 + 后端开发 + 测试。
- **验证标准**：`python3 scripts/check-error-semantics.py` 输出与 known-red/open-items 登记一致；9 处站点各有「保留原因 + 目标状态码 + 批次」。

---

### B 组 · 开箱体验与引导流程

#### PE-04 ｜高｜P0 开箱体验的「演示数据集 + 混合加载器 + 演示横幅」在基线无实现，首启空数据体验缺少设计承诺的抓手

- **影响范围**：新客户/评审/实施的第一次使用；ADR-046 把「P0 开箱体验」作为本批主题，PDX-001/002 为 P0 需求。
- **证据（文档侧）**：`docs/requirements/functional.md:498-499`（PDX-001 独立可选演示数据集与混合加载器、链式数据必须经真实接口/场景命令产生；PDX-002 确认短语、库名核对、compose demo profile、演示横幅与重置闸门）；`docs/acceptance-criteria.md:3028-3034` AC-PDX-001 状态明确「**目标验收，未执行；加载器与数据集尚待实现**」；`docs/design/frontend/console.md:296` 规定「本地/compose demo 环境横幅、初始化或空态中的『载入演示数据』入口、重置确认弹窗」；`docs/operations/deployment.md:381,390-399` 描述 `cmd/demo-scenarios` 与 demo 库边界（「本批只写入目标设计」）；ADR-046 的 Closure Register 中 DCR-11 为 proposed。
- **证据（实现侧，基线实测）**：仓库**不存在** `cmd/demo-scenarios/` 目录、不存在 `deploy/demo/`；`docker-compose.yml` 无 demo profile 相关条目；`web/src` 全量 grep `DEMO_MODE|demoMode|演示环境` **0 命中**。即：设计中的四个用户可见件（演示入口、进度、横幅、重置弹窗）均无对应前端代码。
- **现状中已具备的替代体验（应公允记录）**：种子管理员 + 强制改密 Banner（`web/src/app/layout/AppShell.tsx:589` 挂载 `PasswordChangeBanner`）、首次自动播放的六步 Tour（`AppShell.tsx:484`）、Provider/邀请两页的权限感知空态（见 PE-07）、22 个列表壳的错误/追踪展示（PE-06）。裸启动的「安全基线」符合 AGENTS §3/§4.3，但「开箱即可浏览一条完整业务链路」的产品目标未达成。
- **建议**：产品负责人在小组明确裁决——①若演示数据属于本次发布承诺：按 PDX-001/002 排期最小切片（建议优先「只读演示数据集 + 场景命令」，横幅/重置可后置），并在发布说明明确缺失；②若按 ADR-046 Plan A 时序延到 C2 后：在 REL-001 发布范围与客户交付清单中把 PDX-001/002 标为「未交付（P1/延后）」，避免销售/实施材料沿用「开箱演示」表述；③无论哪条路径，`console.md:296` 的页面契约表应加状态列或在 AC 台账保持「未执行」，防止设计被误读为已交付。
- **优先级**：**P0 范围裁决 / P1 实现**。**责任人**：产品（范围与对外口径）+ 全栈开发（加载器/场景命令）+ 文档（发布说明）。
- **验证标准**：裁决记录入 Decision Closure Register；若做：隔离 PG 库连续两次装载幂等、种子 V1/V2 与迁移账本零改动、链式数据可经 API/审计复验、demo profile 闸门与横幅仅非生产可见，对应 AC-PDX-001/002 由「目标验收」转为有真实证据的结论；若不做：REL-001/002 与对外材料一致标注延后。

#### PE-05 ｜低｜Tour「6 步深链到真实路由」的规格措辞与实现不完全一致；跳过/降级缺真机证据

- **影响范围**：首次管理员引导的预期管理与验收口径；不影响主流程可用性。
- **证据**：`docs/acceptance-criteria.md:3000` 附近 AC-PDX-003 与 `console.md:297` 要求「6 步深链到真实路由；路由不存在、权限不足、目标未渲染时可跳过并记录；完成态以真实数据/接口判定」。实现 `web/src/features/onboarding/tour-steps.tsx` 中管理员步骤共 6 个气泡，但**带 `ctaTo` 的深链为 5 个**（`:46 /settings`、`:59 /providers`、`:72 /settings#settings-section-security`、`:84 /invitations/new`、`:97 /providers?category=Notification`），首步为欢迎气泡无目标路由；`/settings` 在两步中重复。目标锚点真实存在（`web/src/pages/settings/SettingsPage.tsx:84` `id="settings-section-security"`），类别参数被消费（`ProvidersPage.tsx:173-175`）。重放与完成态符合设计：`ConsoleOnboardingTour.tsx:29-55`（tourId 分流、`resetTour` 重放、顶栏帮助图标 `data-testid="onboarding-help/replay"`），`useOnboardingProgress.ts` 以真实列表数据生成完成芯片，localStorage 键 `guliangiam-tour-completed` 语义与 `console.md:297` 一致。
- **建议**：文档把「6 步深链」精确为「6 个步骤（其中 5 个带路由 CTA，首步为欢迎）」或给首步补概览锚点；AC-PDX-003 补三类降级（无权限路由、目标缺失、窄视口）的 Playwright 证据（当前仅有组件/单测：`ConsoleOnboardingTour.test.tsx`、`TourStepBody.test.tsx`）。
- **优先级**：P2。**责任人**：产品原型师/前端 + 文档。
- **验证标准**：AC-PDX-003 在 1440 与 390 视口跑通自动播放、重放、跳过、真实数据芯片；文档措辞与 `tour-steps.tsx` 步骤数逐一对齐。

---

### C 组 · 权限感知空态、错误提示与状态一致性

#### PE-06 ｜中｜统一加载/空/错组件的页面覆盖率低，PDX-004「九类状态一致体验」尚停留在组件与试点页

- **影响范围**：178 个页面中绝大多数详情/表单/自定义工作台的错误与空态一致性；用户在 409/412/429/5xx/超时时的可恢复性。
- **证据**：组件资产齐全——`shared/ui/StateView/{StateView,EmptyState}.tsx`、`QueryErrorResult.tsx`（16 个非测试文件引用）、`ErrorAlert.tsx`、`StateView/ErrorTraceDetails.tsx:24-25`（展示 `requestId`/`traceId`）、`shared/lib/server-error.ts`（服务端字段错误映射、保留输入）、`ResourceListCard/ResourceListCard.tsx:523-528`（错误 Alert + `ErrorTraceDetails`，被 22 个列表页使用）。但直接消费 `StateView`/`EmptyState` 的页面**仅** `pages/providers/ProvidersPage.tsx` 与 `pages/invitations/InvitationsPage.tsx`（其余命中为组件自身与 `ResourceListCard`）；`console.md:298` 与 AC-PDX-004（`acceptance-criteria.md:3036` 之后）要求覆盖「加载、空、无权限、404、409/412、429、5xx、超时、部分失败」且保留 code/requestId，状态标注仍为「目标验收，未执行」（§15-16 区间共 28 处）。
- **建议**：前端负责人基于 `check-ui-wiring.py`（CHANGELOG 记载 329 页面模块）出「状态覆盖矩阵」，把 178 页面按列表/详情/表单/工作台分类，优先在高频旅程（用户、组织、应用、邀请、通知模板、DSAR、订单）补齐 QueryErrorResult/EmptyState/字段错误回填；将 PDX-004 拆为可验证的页面级子 AC，避免「组件存在」被等同于「体验统一」。
- **优先级**：P1。**责任人**：前端开发 + 产品（验收矩阵）+ 测试（E2E）。
- **验证标准**：关键旅程每页可演示加载/空/403/404/4xx/5xx 六态；故障注入或 mock 下 requestId/traceId 可见且可复制；AC-PDX-004 有浏览器与组件测试证据后再改状态。

#### PE-07 ｜中｜权限感知只实现了「空列表 + 无创建权」的一半，非空列表下无权限用户看不到「为什么不能新建/如何申请」的持久说明

- **影响范围**：只读角色（审计员、合规、客服）在 Provider 等管理页的体验；减少「按钮消失但无解释」的困惑与支持工单。
- **证据**：DES-016（`docs/design/ux/provider-unified-entry.md:100-105` 附近）要求无统一创建权限时「不渲染禁用按钮（避免必 403 死路），顶部展示说明性提示指向权限申请流程」。实现 `ProvidersPage.tsx:275-298` 在**列表为空**时正确区分：有权限显示主创建按钮（`:286-289`），无权限显示 `emptyState.contactAdmin` 次级文案（`:292-295`），符合「不渲染必 403 按钮」；但行内/工具栏写操作普遍使用 `<PermissionGuard ... fallback={null}>`（如 `:455,:467-479`），当列表**非空**且用户无写权限时，创建入口与操作列直接消失，页面顶部没有对应的「只读模式 + 申请权限」说明。同类模式仅在邀请页复用，未形成跨页统一组件。
- **建议**：抽取统一的 `PermissionAwareNotice`/只读横幅模式（权限点 + 申请/联系管理员文案 + 可选深链），在 Provider、通知、DSAR、用户/角色等写权限受限页面挂载；与产品确认「权限申请流程」当前是否有真实落点（工单 `/tickets` 或 IGA 访问申请），没有落点时文案应说「联系管理员」而不是承诺不存在的自助流。
- **优先级**：P1。**责任人**：产品（文案与申请路径）+ 前端（统一组件）。
- **验证标准**：用只读角色走查 9 个菜单组的代表页面：每个被隐藏的主动作在页面上有可感知解释；文案指向的申请路径真实可达；补充权限矩阵 E2E（对照 `acceptance-criteria.md:664-682,724-730` 的 403/fail-close 契约）。

#### PE-08 ｜低｜（核对通过项，保留基线）401/403/404/字段错误/追踪 ID 的基础体验闭环真实存在，文档描述基本属实

- **证据**：401 清理会话引导登录（`shared/api/http.ts:360`）、403 事件兜底（`http.ts:389`，`AppShell.tsx:202` 注释）；路由级无权限渲染 `<Result status="403" .../>`（`AppShell.tsx:598`）；未知路由有通配兜底 `{ path: "*", element: <RouterErrorElement /> }`（`app/router/system-routes.tsx:24`），`RouterErrorElement` 区分 404 与意外错误并使用 i18n 文案（`app/router/shared.tsx:49-65`）；服务端字段错误可映射回表单并保留输入（`server-error.ts:54-120`）；错误详情展示 requestId/traceId（`ErrorTraceDetails.tsx:24-25`）；Vite 端口 7101 与 `console.md:280` 一致（`web/vite.config.ts:150-153`，strictPort 注释与 WebAuthn origin 约束吻合）；14 语言目录与 `console.md:62,227` 一致。
- **残余差距**：上述能力缺少端到端走查证据（PDX-004 未执行），且 `ErrorAlert` 在页面层 0 直接引用（主要走 `QueryErrorResult`/ResourceListCard），组件存在多套并存的收敛空间。

---

### D 组 · 通知能力（DES-017 / ADR-045 / NOTIF AC）

#### PE-09 ｜高｜通知族在「需求未批准排期、设计仍 draft、ADR draft」状态下，四个管理页面与菜单已上线，发布范围口径冲突

- **影响范围**：发布范围冻结、客户对「通知平台」完整性的预期、产品/架构治理权威。
- **证据（文档侧）**：`docs/requirements/functional.md:488` 明确：NOTIF 族由 DES-017 提出，「该族当前为 `[目标设计]`，`status` 仍为 `draft`，**须由产品负责人确认编号与优先级后方可进入实现排期**」；`docs/design/infrastructure/notification.md:5` frontmatter `status: draft`（version 1.1.0，approver 空）；`docs/adr/ADR-045-…md:5` 同为 `status: draft`。
- **证据（实现侧）**：菜单 `web/src/features/navigation/menu.tsx:300-327` 在 `admin` 组下挂载 `/notifications`、`/notification-deliveries`、`/notification-templates`、`/notification-policies` 四个入口；路由 `app/router/infra-routes.tsx:146-147` 分别指向 `NotificationInboxPage`（670 行，个人收件箱 + 偏好 + 绑定 Tabs）与 `NotificationListPage`（580 行，管理投递台账），另有模板页 522 行、策略页 264 行、策略编辑器 291 行、模板抽屉 730 行、偏好面板 309 行，合计约 4,313 行页面代码；后端 `internal/app/notifications/*`、`internal/app/usernotifications/*`、`internal/infra/postgres/notifications/*` 在 DES-017 frontmatter `related` 中被列为既有实现锚点。
- **问题**：这不是「代码造假」——页面真实可用且 CHANGELOG 记录了多批通知工作；问题是**治理时序倒挂**：需求文档写明「先产品确认再排期」，而实现与菜单已随 develop 到达评审基线，且 AC-NOTIF-001…008（`acceptance-criteria.md:2908-3022`）全部「目标验收，未执行」。发布候选若保留菜单，等于在未完成验收与批准的情况下对外呈现完整通知控制台；若隐藏，则已投入的页面与文档入口需要统一处置。
- **建议**：小组争议点（见 §6-D2），产品负责人牵头三选一并留痕：①追认排期与优先级（补批准、把 DES-017/ADR-045 推进到评审后状态，列明 P0/P1 边界）；②保留入口但加「预览/能力建设中」标识并在发布说明区分已验证（站内信、SMTP/短信 Provider 配置）与未验证（可靠投递内核、Webhook/Slack/Teams、IM 两段绑定）；③在发布构建中移除/权限隐藏四个入口，待 AC-NOTIF 验收后开放。禁止维持「菜单全量可见 + 文档自称未排期」的默认状态。
- **优先级**：**P0 裁决**；若选②/③，改动为 P1。**责任人**：产品（范围/批准）+ 架构（ADR 状态）+ 前端（入口标识/开关）+ 测试（AC-NOTIF 证据）。
- **验证标准**：REL-001 范围、`functional.md` NOTIF 说明、DES-017/ADR-045 状态、菜单可见性四者一致；AC-NOTIF-001/004/005/007 等 P0 条目按所选范围执行或显式标注不纳入。

#### PE-10 ｜中｜个人通知入口的 IA 归属与 DES-014 账号中心规划不一致，个人偏好/绑定藏在「管理」菜单组

- **影响范围**：普通用户（非管理员）管理自己的通知偏好与会话的可发现性；DES-014 承诺的账户中心 IA 完整性。
- **证据**：实现把个人收件箱 `/notifications`（`NotificationInboxPage.tsx:364-385` 的「通知偏好」「渠道绑定」Tabs）与三个**管理面**页面（投递/模板/策略）一同放在 `admin` 菜单组（`menu.tsx:287-328`，组标签 `nav.admin`）；而 DES-014 的账号中心 IA 规划包含通知偏好/接触点分组（`docs/design/ux/profile-information-architecture.md` §3/§5 的账户中心分区），实际 `web/src/pages/account/AccountPage.tsx:33-37` 只有 5 个锚点：`profile / realname / logins / security / sessions`，**无通知锚点**（目录下有 `AccountConsentsSection`、`AccountContactBindingSection` 等 12 个分区文件，但通知偏好不在其中）。`console.md:84` 的分组表又把 `notifications` 划入「治理/支持」行。
- **建议**：产品/IA 负责人裁决个人通知的归属（账号中心内锚点 vs 独立顶栏铃铛/收件箱），并让菜单分组、DES-014、DES-009 §2.1、`registry.md` 生成表四处一致；管理面三件套（投递/模板/策略）与个人收件箱在导航上分组展示，避免普通用户在「管理」组里找不到自己的偏好。
- **优先级**：P1（影响上线后的支持成本，不阻断主流程）。**责任人**：产品原型师 + 前端 + 文档。
- **验证标准**：非管理员角色登录后能在 ≤2 次点击内到达本人通知偏好与绑定；菜单/路由注册表零差异门禁通过；DES-014 账户中心锚点表与 `AccountPage.tsx` 一致或登记明确偏差。

#### PE-11 ｜低｜IM 渠道绑定在页面上为诚实的「二期开放」占位，但缺少统一的「规划中」视觉与对外口径

- **证据**：`NotificationInboxPage.tsx` 渠道绑定 Tab 渲染说明「企业微信/公众号等 IM 渠道绑定验证将在二期开放；当前外部通知使用个人资料中已验证的邮箱与手机号」（约 `:597-605`），文案已入 i18n（`zh-CN/common.json:1292`、`en/common.json:1292`，键 `notificationAdmin.imBindingPhaseTwo`），与 DES-017 §10「两段式绑定」（`notification.md:518-570`）及 AC-NOTIF-007（未执行）方向一致；`CHANGELOG.md:474` 亦明确「Webhook/Slack/Teams 渠道实现属 C2 后 S10/S11，本批未做」，`contracts/registries/provider-kinds.yaml:73` 仅见 `slack` 的 legacy/routable 登记。
- **问题**：占位本身是好的（没有假表单），但该 Tab 与其他可操作 Tab 视觉权重相同，也没有「规划中/Phase 2」徽标或预计时点；管理员可能尝试寻找配置入口。
- **建议**：加「规划中」Tag 与统一的能力状态说明组件；在 DES-017 §10 与发布说明中使用同一套渠道状态词（已支持/仅结构/规划中/未联调）。
- **优先级**：P2。**责任人**：产品 + 前端 + 文档。
- **验证标准**：渠道矩阵（DES-017 §6.1）、Provider 注册表、页面徽标与发布说明四者状态一致；无「可提交但必定失败」的绑定表单。

#### PE-12 ｜中｜通知可靠性 P0 证据（PDX-007）与 Webhook/Slack/Teams（PDX-008/009）未完成，发布材料不得把通知作为整体成熟能力宣称

- **证据**：PDX-007/008/009 需求见 `functional.md:504-506`，AC-NOTIF-001…008 与 AC-PDX-007…009 在 `acceptance-criteria.md:2908-3022` 全部未执行；ADR-046 `:133` 自认「未运行干净 PostgreSQL 18 并发/恢复演练、未复跑 F7/F8、未做外部短信/邮件/IM/Webhook 联调……」。文档侧对缺口是诚实的（如 `functional.md:488`、`CHANGELOG.md:474` 未验证边界段）。
- **建议**：发布说明按子能力分层表述：①站内信/通知偏好（代码 + 组件测试存在）；②邮件/短信 Provider 配置与模板（既有能力，真实上游未联调）；③租约/死信/幂等可靠性内核（待 PG18 隔离证据）；④Webhook/Slack/Teams 与 IM 两段绑定（C2 后/二期）。每层对应 AC 与 OPEN 项，不合并宣称。
- **优先级**：P1（措辞与验收门禁）。**责任人**：产品 + 测试 + 架构。
- **验证标准**：REL-001/002 与对外话术通过评审小组逐条核对；PDX-007 需多 worker 并发不重复、租约回收、fencing、死信重放幂等的真实 PG18 证据后方可关闭。

---

### E 组 · DSAR / 隐私权利体验

#### PE-13 ｜高｜DSAR 状态机在设计文档（八态）、代码/前端（五态）、状态机注册表（缺失）三处口径不一

- **影响范围**：隐私合规流程的可审计性、AC-PRIV-001 验收基准、客服/合规角色的操作预期；属于「同一能力多份事实」的典型产品口径冲突。
- **证据**：
  1. **设计侧**：`docs/design/governance/identity-governance.md:268` 描述状态机为「submitted、验证、处理中、**等待外部依赖、部分完成**、完成、拒绝/**例外**等实际状态，具体枚举以代码和注册表为准」——即至少 8 个状态名，且把权威让渡给代码/注册表。
  2. **代码侧（后端）**：`internal/domain/privacy/dsar.go:21-25` 仅 5 态：`received / verifying / in_progress / fulfilled / rejected`；迁移规则见 `:146-169`（终态不可逆、rejected 必填理由、erase 冷静期特例）。
  3. **代码侧（前端镜像）**：`web/src/pages/privacy/dsar-model.ts:29-35` 同为 5 态；迁移表 `:90-96`（`received→verifying`；`verifying→in_progress|rejected`；`in_progress→fulfilled|rejected`），并在 `:133-161` 实现冷静期门禁。
  4. **注册表侧**：`contracts/registries/state-machines.yaml` 的机器清单（orders/payments/subscriptions/transactions…）**没有 DSAR**；对 `docs/generated/state-machine-registry.md` 做大小写不敏感 `dsar|privacy` 检索 **0 命中**。这与 AGENTS 不变量 7（状态机等契约登记须同步生成物）及 DES-008「以注册表为准」的自述不符。
- **建议**：产品 + 架构 + 合规负责人先做**状态模型裁决**，二选一：①以代码五态为现行事实：修订 DES-008 §8 的状态枚举与术语（submitted→received、完成→fulfilled 等），把「等待外部依赖/部分完成/例外」明确为未来扩展并登记 OPEN 项，同时把 DSAR 状态机补录入 `state-machines.yaml` 并重生成注册表；②若八态是合规目标：补实现与迁移（含「部分失败不得关闭请求」的操作语义，`docs/requirements/data.md:139,165` 已有要求），更新前端门禁与 AC-PRIV-001。无论选哪条，状态图、前端 `BASE_TRANSITIONS`、注册表、AC 四处必须同 PR 对齐（AGENTS 不变量 1/7）。
- **优先级**：**P1（裁决 P0）**。**责任人**：产品（合规流程语义）+ 架构（状态机/注册表）+ 开发（对齐）+ 文档。
- **验证标准**：`python3 scripts/gen_registry_md.py --check`（或对应状态机生成器）零差异；DES-008、`state-machine-registry.md`、`dsar.go`、`dsar-model.ts` 四者枚举/迁移一致；AC-PRIV-001 用真实库验证所选状态机（当前 `contracts/registries/open-items.yaml:793-800` OPEN-DESIGN-07 称该 AC 已在隔离库通过，见 PE-17）。

#### PE-14 ｜中｜擦除「7 天冷静期」是代码硬常量且前端有完整门禁文案，但设计/需求正文未描述，AC 仍保留「若无实现」的过时假设

- **影响范围**：数据主体的撤回权告知、客服处置预期、隐私对外承诺；产品文案与实际行为可能不一致。
- **证据**：后端 `internal/domain/privacy/dsar.go:37-40` 注释「默认 7 天，符合 AC-PRIV-002」，`CoolingWindow = 7 * 24 * time.Hour` 为硬常量；冷静期迁移与冲突错误见 `:154-169`（期外撤回返回 409 `cooling window has ended...`）。前端门禁 `dsar-model.ts:110-161`（`coolingOpen/coolingEnded/eraseOnly`），中文文案存在于 `web/src/shared/i18n/locales/zh-CN/common.json:2396-2405`（「冷静期尚未结束，暂不能处置擦除」「擦除冷静期持续至 {{until}}（剩余 {{remaining}}）……」）。但 `docs/design/governance/identity-governance.md:266-297`（§8）未写 7 天窗口；`docs/requirements/non-functional.md:135,139` 与 `docs/requirements/data.md:113,139` 只规定 **30 天处置目标**；`docs/acceptance-criteria.md:2570` AC-PRIV-002 仍写「**若当前无冷静期实现，保留缺口**而不是以 OAuth consent 测试替代」，`:2574` 要求专门实现/测试证据。另：`dsar.go:37` 注释引用「design/privacy §4」，但 `docs/design/` 下**不存在 privacy 文档**（实际章节是 DES-008 §8），为失效引用。
- **建议**：①产品 + 法务确认 7 天撤回窗口是否为正式对外规则（注意区分「30 天处置 SLA」与「7 天擦除冷静期」两个时钟），确认后写入 DES-008 §8、PRIV 需求与隐私告知模板；②把 AC-PRIV-002 的条件句更新为「实现已存在（锚点 `dsar.go`/`dsar-model.ts`），待真实工作流证据」，并补冷静期内撤回、期外二次确认的 E2E；③修正代码注释中的失效文档路径（代码修改不在本评审执行，登记给开发）。
- **优先级**：P1。**责任人**：产品 + 法务/隐私负责人 + 文档 + 开发。
- **验证标准**：隐私告知/帮助文案、DES-008、AC-PRIV-002、代码常量四者的天数与语义一致；冷静期撤回/期外阻断/审计有集成或 E2E 证据；无失效文档引用。

#### PE-15 ｜中｜DSAR 受理表单缺少身份核验、合法依据、请求范围与代理人授权要素，且要求裸输主体 UUID；列表筛选仅在客户端进行

- **影响范围**：合规受理的严谨性（错误主体/错误类型请求）、客服操作效率、大数据量下的可用性。
- **证据**：新建弹窗 `web/src/pages/privacy/DsarCreateModal.tsx:51-97` 仅有三个字段：主体类型（`user/contact`，`dsar-model.ts:18`）、`subjectId` 手工输入框（`:68-84`，placeholder 为通用 ID 提示，无用户选择器/搜索）、请求类型（六类：access/rectify/freeze/erase/portability/withdraw_consent，`dsar-model.ts:20-27`，与 PRIV-001 六类权利一致）。而 DES-008 `identity-governance.md:268` 要求「请求创建时核验主体、租户、**合法处理依据、请求范围和身份；代理人请求还需授权证明**」。列表侧 `dsar-model.ts:211-231` 注释自承「The list endpoint itself only accepts page/pageSize」，状态/类型/主体/关键字筛选均为**当前页客户端过滤**。
- **问题**：后端可能承担部分校验（本评审未深入 app 层），但 UI 层没有受理证据录入位，运营人员无法在工作台记录核验过程；裸 UUID 输入易产生不可恢复的错误请求；客户端筛选在 DSAR 量增长后会漏筛。
- **建议**：产品 + 合规设计受理表单最小集（主体选择器接用户/联系人搜索、请求范围描述、核验方式与核验人、合法依据、代理人/授权证明附件位、SLA 到期展示）；筛选/关键字下推到列表端点或明确「仅当前页」提示；在未补齐前，操作手册要求合规角色线下留存核验证据。
- **优先级**：P1（合规严谨性）/ P2（性能）。**责任人**：产品 + 合规 + 前端/后端开发。
- **验证标准**：受理一条代理人擦除请求可在 UI 完成主体选择、核验记录与授权附件（或明确的线下流程提示）；筛选条件在服务端分页下结果正确；AC-PRIV-001 的「身份核验、scope、状态」步骤有对应页面/API 证据。

#### PE-16 ｜中｜DSAR 菜单归属「审计」组、标签「隐私 DSAR」中英混排，与治理域设计和合规角色心智不匹配

- **证据**：菜单 `menu.tsx:162-186` 将 `/privacy/dsar` 放在 `audit` 组（与登录日志、操作日志、会话、Token 并列），标签键 `nav.privacyDsar` 的中文值为「**隐私 DSAR**」、英文「Privacy DSAR」（`zh-CN/common.json:1250`、`en/common.json:1250`）；DES-008 将 DSAR 放在「身份治理与企业身份」的隐私章节（`identity-governance.md:266` 起，且 `:311` 把 DSAR 逾期列入治理运维看板）；`console.md:84` 的 IA 分组表把 `privacy` 与 iga/risk/tickets 同列「治理/支持」。后端权限是独立的 `privacy:erase` 合规角色（`docs/generated/permissions-registry.md:465`、`contracts/registries/permissions.yaml:338`）。
- **建议**：IA 裁决 DSAR 归属（审计组中的「合规取证」语义也成立，但需在 DES-009/DES-008 写明理由并同步 `registry.md`）；中文导航建议统一为「隐私请求（DSAR）」等用户可理解术语，并在帮助文案解释 DSAR，避免缩写直接面对行政/客服用户；菜单按 `privacy:read/erase` 权限与角色可见性核对（合规角色可能不在审计日志权限组）。
- **优先级**：P2。**责任人**：产品原型师 + 文档 + 前端。
- **验证标准**：菜单归属在 DES-009 §2、DES-008 §8、`registry.md`、`menu.tsx` 一致；合规角色登录可见且仅见授权动作；i18n 键通过 `check-i18n-keys.py`。

#### PE-17 ｜中｜DSAR 验收状态跨文档冲突：SEC-004/REL-003 记「未执行/不通过」，开放项 OPEN-DESIGN-07 已关闭并称 AC-PRIV-001 隔离库通过

- **证据**：`docs/security/audits/data.md:49`（DSAR 删除/导出 `NOT_RUN：无数据库/E2E`，L5 缺失）、`:56`（F-SEC-004-01 P1）、`:64`（审计结论「不通过……DSAR 删除/导出……未执行」）；`docs/release/acceptance-report.md:126`（「DSAR、驻留、删除/导出 | 未验收 | 无真实 DB/E2E」）、`:179`（F-SEC-004-01/02 未执行）；`docs/security/README.md:105` 索引同步标「不通过」。另一方面 `contracts/registries/open-items.yaml:793-800` **OPEN-DESIGN-07 `status: closed`**，close_condition 称「AC-PRIV-001 集成用例在隔离库通过、导出端点与擦除双轨裁决实现」，`code_reference` 含 `internal/bootstrap/privacy_ac_integration_test.go`——该文件在基线**确实存在**；`docs/acceptance-criteria.md:2552-2562` AC-PRIV-001 为常规 AC，无执行状态位；`docs/testing/test-case-matrix.md:62,79` 仍把 DSAR 用例标「待分配」。
- **问题**：时间线可以解释（SEC-004/REL 冻结于 12-20 的 `e62079af`，OPEN-DESIGN-07 关闭证据可能来自后续合并；OPEN-DESIGN-07 也明确「实际跨表删除执行仍按运营流程单独实施，不属于本项关闭条件」），但评审基线树内读者无法判断 DSAR 到底验证到什么程度；且「请求工作台状态机/导出/擦除裁决」与「真实跨表删除执行/备份/派生数据」是两层，报告混用一个「DSAR 未验收」标签会过度否定已有证据，OPEN 项关闭叙述又可能让读者误以为端到端权利履行已验收。
- **建议**：测试 + 安全 + 合规在 `3e27e98e` 复跑 `privacy_ac_integration_test.go` 与 AC-PRIV-001/002，按三层拆分结论：①工作台/状态机/审计；②导出证据包/擦除复核（OPEN-DESIGN-07 范围）；③真实跨表匿名化/删除、派生/备份/对象存储（F-SEC-004-01 残余）。结果回写 SEC-004、REL-003 附录、TST 矩阵与 OPEN 项。
- **优先级**：**P0 复跑 / P1 回改**。**责任人**：测试 + 安全负责人 + DBA。
- **验证标准**：三层各有 commit-SHA 绑定的证据（命令、隔离库名、结果）；`test-case-matrix.md` 用例不再「待分配」；SEC-004 结论与 OPEN-DESIGN-07 状态不再矛盾。

---

### F 组 · 跨文档事实一致性与文档质量

#### PE-18 ｜中｜DES-014 自身就 revision 冲突状态码矛盾：UXF08 写 409，同文多处与代码为 412（缺失为 428）

- **证据**：`docs/design/ux/profile-information-architecture.md:487` 验收项「UXF08 | `revision` 冲突返回 **409** 并展示重新加载入口，保留本地输入」；同文档 `:42`（版本记录「412 冲突字段呈现」）、`:289-290`（`useProfileMutation`/`managed-profile` 的「412 冲突呈现」）、`:406`（「A 收到 **412** 后表单回到最新快照」）均为 412。实现侧 `internal/transport/http/api/v1/users/handler.go:197` 注释「A missing revision fails with **428** and a stale one with **412** (DES-014)」，`internal/transport/http/api/v1/users/request.go:238,280` 同口径；前端 `managed-profile.ts` 有 `UserRevisionJumpError` 与 412 差异字段处理。规范基线见 `docs/GuliangIAM-开发规范.md:90-97`（409/412/428 各有语义，不得混用）。
- **建议**：将 UXF08 更正为「缺失 revision→428、过期 revision→412 并展示差异/重新加载；执行中同键冲突等幂等场景才用 409」，并补一条 AC 状态码断言；排查 DES-014 其他章节是否还有 409 误用。
- **优先级**：P1（事实性错误，会误导前端错误分支与测试）。**责任人**：文档/产品原型师 + 后端确认。
- **验证标准**：`grep -n "409" docs/design/ux/profile-information-architecture.md` 仅剩正确语境；前后端契约测试锁定 428/412/409 边界；`check-openapi-contract.sh` 通过。

#### PE-19 ｜低｜DES-016 同文分区数量矛盾：一处「固定五项」，另一处「固定七项」，实现为七项

- **证据**：`docs/design/ux/provider-unified-entry.md:70`「新建与编辑共用同一详情壳，分区导航**固定五项**且不随类型抖动」（标注代码事实）；`:113`「左侧锚点导航，**固定七项**，按类别置灰不可用项而不隐藏」。实现 `web/src/pages/providers/ProviderDetailPage.tsx:262-282` 的 `sectionNavItems` 为 7 项：`basic / credentials / dynamic / policy / user-mapping / auth-switches / test`，锚点 `:624,:710,:736,:762,:796,:805,:894` 齐全。
- **建议**：把 `:70` 改为七项（或说明「五主分区 + 两条件/测试分区」的口径并在两处统一），避免开发按五项裁剪。
- **优先级**：P2。**责任人**：文档/产品原型师。
- **验证标准**：DES-016 分区清单与 `ProviderDetailPage.tsx` 七锚点、`registry.md` 交互描述一致。

#### PE-20 ｜低｜DES-015 版本表重复登记三个版本，且一条「实现注记」已被后续代码修复却未回改

- **证据**：`docs/design/ux/auth-branding-experience.md:36-38` 与 `:41-43` 重复出现 `1.3.0 / 1.2.0 / 1.1.0` 三行（两版 1.3.0 的修改说明文字还不同：后块缺少「目标态注册表……按（待建）标注，避免写成既有路径」的限定），违反 `docs/engineering/document-control.md` 的版本记录唯一性要求。另 `:252` 实现注记称「现有 `PasswordLoginEnabled()` 对空数组返回 `false`……落地时改为单一派生函数（空数组视为允许）」；但基线代码 `internal/domain/applications/signin_methods.go:42` 的 `PasswordLoginEnabled` 已应用空=允许语义，且存在锁定测试 `internal/domain/applications/signin_state_test.go:154` `TestApplicationPasswordLoginEnabled_TreatsEmptyAsAllowed`，DES-015 自身 `:36` 的 1.3.1 版本记录也记载该派生已落地——注记成为过时陈述。
- **建议**：合并版本表重复块（保留信息更完整的 1.3.0 行，按文档治理流程升补丁版本）；删除或更新 `:252` 注记为「已由 `DeriveSigninState`/`PasswordLoginEnabled` 实现并锁定测试」。
- **优先级**：P2。**责任人**：文档工程师 + 产品原型师。
- **验证标准**：`python3 scripts/check_sdlc_docs.py --root docs` 与文档版本表门禁通过；读者按注记能找到现行代码锚点。

#### PE-21 ｜低｜release-plan 记载的 CI pnpm 版本与实际工作流不符

- **证据**：`docs/release/release-plan.md:81` 写「release 作业固定 pnpm 10、主 CI 固定 **12.18.0**、`packageManager` 声明 **12.29.0**」；实际 `.github/workflows/ci.yml:40` 为 `FRONTEND_PNPM_VERSION: "12.29.0"`（`:86,:377,:503` 引用），12.18.0 仅见于 nightly 工作流（子代理核查 `nightly-db.yml:54`，建议主审复用前复核）；`web/package.json:81-83` engines `node >=24.0.0`、packageManager `pnpm@12.29.0`。另 `docs/testing/test-report.md:58` 记录 E2E 环境 Node 22.23.4，与仓库 engines/CI Node 24 不一致（L6 待确认是否为外部 E2E 镜像有意固定）。
- **建议**：更正 release-plan 的版本叙述并说明三处版本（release.yml pnpm10 / CI 12.29.0 / 夜间作业）的用途；记录 E2E Node 版本差异的风险与结论。
- **优先级**：P2。**责任人**：发布/CI 负责人 + 文档。
- **验证标准**：release-plan 版本表与 `.github/workflows/*`、`package.json` 一致；Node 版本差异有明确裁决。

#### PE-22 ｜低｜84 处 `t("key", "中文内联默认值")` 与大量 tsx 中文常量，使 11 个回退语言存在「缺键即露中文」风险

- **证据**：对 `web/src/pages,features,app` 的 `.tsx` 统计：259 个文件含 CJK 字符（多数为注释/测试，如 `Web3LoginPanel.tsx:81`、`MenuSearch.tsx:55`）；其中形如 `t("…", "中文…")` 的**内联中文兜底**有 **84 处**。已抽查的高曝光文案实际键存在（如 `NotificationInboxPage.tsx` 绑定说明的 key `notificationAdmin.imBindingPhaseTwo` 在 `zh-CN/common.json:1292` 与 `en/common.json:1292` 均有真实译文），因此当前不是显性故障；但 `console.md:227` 要求「新增文案至少维护三种源语言真实语义，其他语言按生成流程回退……不得用相同占位文本冒充本地化」，内联默认值会在键缺失或命名空间加载失败时绕过键治理直接显示中文（ResourceGate 只保证 resource 命名空间加载，`app/layout/ResourceGate.tsx:15-37`）。
- **建议**：前端 lint 限制新增内联中文兜底（允许英文 fallback 或要求键存在）；结合 help/i18n 生成器清理存量 84 处；对 11 个英文回退语言记录未翻译覆盖（CHANGELOG P0-4 已对 provider 25 键做此记录，可推广）。
- **优先级**：P2。**责任人**：前端 + i18n 负责人。
- **验证标准**：`pnpm --dir web lint` 增加规则后无新增；`check-i18n-keys.py` 与语言覆盖率报告显示每个用户可见键在 zh-CN/zh-TW/en 有真实语义；切到 de/ja 等语言走查无中文漏出（除明确回退记录外）。

---

## 3. 跨文档产品口径冲突台账（任务第 2 点专项）

> 每条给出两侧文档 ID + 行号与实现/契约仲裁；详细处置见对应 PE。

| # | 冲突主题 | 口径 A（出处） | 口径 B / 仲裁事实（出处） | 仲裁建议 | 关联 |
|---|---|---|---|---|---|
| C1 | revision 冲突状态码 | DES-014 `:487`：**409** | DES-014 `:42,:289,:406` + 代码 `users/handler.go:197`、`request.go:238,280`：**428 缺失 / 412 过期** | 以代码与开发规范为准，改 UXF08 | PE-18 |
| C2 | Provider 详情分区数 | DES-016 `:70`：**五项** | DES-016 `:113` + `ProviderDetailPage.tsx:262-282`：**七项** | 统一为七项 | PE-19 |
| C3 | DSAR 状态枚举 | DES-008 `identity-governance.md:268`：submitted/验证/处理中/等待外部依赖/部分完成/完成/拒绝/例外（≈8 态） | 代码 `privacy/dsar.go:21-25` + 前端 `dsar-model.ts:29-35`：**5 态**；`state-machines.yaml`/`state-machine-registry.md` **未登记 DSAR** | 产品+架构裁决五态补登记或补实现八态 | PE-13 |
| C4 | DSAR 验收状态 | SEC-004 `audits/data.md:49,:56,:64`、REL-003 `:126,:179`、TST 矩阵 `:62,:79`：NOT_RUN/待分配/不通过 | OPEN-DESIGN-07 `open-items.yaml:793-800`：**closed**，称 AC-PRIV-001 隔离库通过；测试文件存在 | 分三层复跑后统一（工作台/导出裁决/真实删除） | PE-17 |
| C5 | OPEN-API-126 状态（REL 文档内部） | REL-003 `:133,:171`、REL-004 `:125,:130,:142`、TST `:129`：保持 open/开放 | REL-003 `:56,:65,:172,:185` 与 `open-items.yaml:1413-1422`、`open-item-registry.md:155`：**closed** | 报告加基线附录并回改现在时表格 | PE-01 |
| C6 | 备份恢复「演练」 | REL-003 `:159`：PASS + 「**已演练**」（证据列待填写） | REL-003 `:65,:185`、TST `:147,:150,:156`：仅 166 表行级比对 PASS；**恢复演练/PITR/异地未执行** | 改措辞，AC-PDX-020 补真实 `pg_dump -Fc` 演练 | PE-01 |
| C7 | F7/F8 处置 | REL-003 `:173-174`、REL-004 `:157-158`、TST `:130-131`：待修 | 修复提交 `caacc9bb` 为 HEAD 祖先；`versions_contract_test.go:24` 有 F8 契约测试；`CHANGELOG.md:476` 称 46/46 | 候选环境复跑后回改，禁止仅凭祖先关系关闭 | PE-01 |
| C8 | NOTIF 排期与上线 | `functional.md:488`、DES-017 `:5`、ADR-045 `:5`：目标设计/draft，须产品确认后排期 | 四个通知页面 + 菜单（`menu.tsx:300-327`、`infra-routes.tsx:146-147`，约 4.3k 行）与后端已在基线 | 产品追认/加预览标识/隐藏，三选一 | PE-09 |
| C9 | 通知偏好 IA 归属 | DES-014 账号中心 IA 含通知/接触分组；`console.md:84` 将 notifications 列入治理/支持 | `AccountPage.tsx:33-37` 仅 5 锚点无通知；个人收件箱与管理三件套同在 `admin` 组（`menu.tsx:287-328`） | IA 裁决后四处同步 | PE-10 |
| C10 | DSAR 菜单归属 | DES-008 `:266-311`：治理/隐私工作台；`console.md:84`：治理/支持 | `menu.tsx:162-186`：位于 `audit` 组，标签「隐私 DSAR」 | 写明归属理由或迁移，并统一术语 | PE-16 |
| C11 | 擦除冷静期口径 | PRIV-001（`non-functional.md:135`）/`data.md:113`：仅 30 天处置目标；AC-PRIV-002 `:2570`「若当前无冷静期实现」 | `dsar.go:37-40` **7 天硬常量**；`dsar-model.ts:110-161`；`common.json:2396-2405` 完整文案 | 法务/产品确认 7 天并回写文档与 AC | PE-14 |
| C12 | CI pnpm 版本 | `release-plan.md:81`：主 CI 固定 12.18.0 | `.github/workflows/ci.yml:40`：12.29.0；`package.json` packageManager 12.29.0 | 更正发布文档 | PE-21 |
| C13 | 规模计数基线 | REL-004/TST：780 ops/565 paths、114 文档、44 ADR、230 AC（`e62079af`） | HEAD：801/583（`CHANGELOG.md:474`）、122 doc-id、46 ADR、258 AC；194/178/75 前端计数门禁 PASS | 所有数字绑定 SHA，现行值以生成物为准 | PE-02 |

补充观察（不构成冲突但需小组注意）：ADR-046 `:133` 写「未复跑 F7/F8……**也未执行前端 E2E**」，而 TST-004 `:83` 记载 Playwright 24/24 通过——两者批次与范围不同（ADR-046 指 PDX 新切片 E2E），但字面并读易误判，建议在 ADR/报告中注明「既有 auth/smoke/users 规格 24 例已跑；PDX 新旅程 E2E 未跑」。

---

## 4. 已核对一致、值得保留的产品体验资产（正向证据）

1. **引导闭环真实可用**：六步 Tour 按管理员/成员分流（`ConsoleOnboardingTour.tsx:29-31`），首次自动播放、帮助图标重放（`:48-55`，`AppShell.tsx:484`），完成芯片来自 `useOnboardingProgress` 真实数据；localStorage 仅作本设备提示，与 `console.md:297`、PDX-003 一致。
2. **Provider 统一入口与分级探测落地质量高**：七分区详情壳与 DES-016 `:113` 一致；七值分级 `ok/field_validation_failed/unreachable_timeout/upstream_auth_failed/upstream_forbidden_or_not_found/rate_limited/unsupported_structural_only` 与「仅结构不得算成功」在 `CHANGELOG.md:474`、`shared/api/iam/provider-extended.ts`、`provider-probe-presentation.ts`、`ProviderProbeAlert.tsx` 中有实现与单测；未保存表单临时凭据端点 `POST /api/v1/providers/test-connection` 与已保存端点分离（`shared/api/paths.ts:344-346`），护栏（SSRF、超时、体上限、双桶频控、审计脱敏）记录完整，符合 PDX-005/006 的设计意图（真实上游联调仍 NOT_RUN）。
3. **权限感知空态样板正确**：`ProvidersPage.tsx:275-298` 区分「筛选无结果」与「无数据」，无创建权时不渲染必 403 按钮而给联系管理员文案；邀请页同构，符合 DES-016 §3.2 与 AC 的 403/fail-close 方向。
4. **错误可恢复性基建齐备**：字段级服务端错误回填并保留输入（`server-error.ts`）、错误追踪 ID 展示（`ErrorTraceDetails.tsx:24-25`）、ResourceListCard 统一错误面（`:523-528`）、401/403/404 分流与兜底页（`http.ts:360,389`、`AppShell.tsx:598`、`system-routes.tsx:24`、`shared.tsx:49-65`）。
5. **DSAR 控制台不是纯 mock**：六类请求、五类状态、冷静期门禁、导出资格、擦除双轨复核/拒绝理由/逾期判定均有纯函数与弹窗（`privacy/dsar-model.ts`、`DsarCreateModal.tsx`、`DsarDetailDrawer.tsx`、`EraseReviewModal.tsx`、`DsarRejectModal.tsx`），后端路由与 `privacy_ac_integration_test.go` 存在；i18n 键中英文齐全。
6. **通知用户面完整**：收件箱、偏好、渠道绑定三 Tab（`NotificationInboxPage.tsx:364-385`）、管理投递/模板/策略四页均接真实 API 与 React Query，模板抽屉/策略编辑器具备完整表单规模；占位文案诚实（PE-11）。
7. **文档纪律与诚实度总体良好**：28 条 NOTIF/PDX AC 全部标注「目标验收，未执行」；REL-003/004、TST-004 总结论为不通过/FAIL 且禁止把 44/46 写成全量通过；`release-record.md:103` 保持「未发布」、签署与 digest 全空；未发现伪造签署或版本；前端生成注册表与菜单/路由/磁盘文件门禁在本评审实跑 PASS。
8. **开发体验一致性细节**：Vite strictPort 7101 与文档一致且注释说明 WebAuthn origin fail-closed（`vite.config.ts:150-153`）；强制改密 Banner 挂载于壳层（`AppShell.tsx:589`），与 AGENTS §3 哨兵/强制改密流程衔接。

---

## 5. 本维度结论与放行前置条件

**结论：有条件通过（偏紧）。**

设计文档对产品体验的思考深度（视觉令牌、IA、状态矩阵、权限空态、错误恢复、隐私合规边界）明显高于一般存量项目，且核心设计大多能在基线代码找到对应实现；未发现「设计写一套、代码完全相反且文档谎称完成」的恶性问题。当前主要风险是**证据与口径治理**而非设计方向：发布报告互相矛盾、P0 开箱演示缺失、通知治理倒挂、DSAR 状态机三处不一。这些问题不解决，跨职能小组无法对「产品体验是否达到发布标准」给出单一答案。

转为正式「通过」需满足以下五项条件（建议写入小组纪要）：

1. **证据口径统一（对应 PE-01/PE-17/C4-C7）**：测试/安全/DBA 以候选 SHA（建议即 `3e27e98e` 或明确的发布候选 SHA）复跑 F7/F8、DSAR 三层证据、备份恢复演练，并由文档负责人给 REL-003/004、TST-004、SEC-004 出「基线附录」，消除同文档现在时矛盾；OPEN 项状态与报告一致。
2. **P0 范围裁决（PE-04/PE-09/PE-12）**：产品负责人书面确认演示数据（PDX-001/002）、通知族（NOTIF/PDX-007-009）在本次发布中的「交付 / 预览 / 延后」身份，并同步 REL-001、菜单可见性与对外话术。
3. **DSAR 模型与体验补齐裁决（PE-13/14/15/16）**：状态机权威枚举落注册表并四源对齐；7 天冷静期与 30 天 SLA 经法务/产品确认后回写文档；受理表单核验要素与 IA 归属给出整改批次。
4. **关键旅程体验证据（PE-05/06/07）**：至少对登录→强制改密→Tour→首个 Provider/邀请、只读角色权限空态、通知偏好、DSAR 受理四条旅程补浏览器/E2E 与多视口证据，把 AC-PDX-003/004 从「未执行」推进到有结论（通过或登记缺陷）。
5. **事实性文档错误修正（PE-18/19/20/21/22）**：走正常文档 PR 修正 409/412、五/七项、版本表重复、过时注记、pnpm 版本等硬错误；本评审不代改受控文档。

若小组将「演示数据开箱」「统一状态覆盖全部 P0 页面」「DSAR 端到端真实删除证据」列为发布硬门禁，则在条件 1/3/4 的证据补齐前，本维度对**发布候选**的结论应为 **不通过**；对**设计资产本身**维持「有条件通过」，因其问题可经文档回改与范围裁决闭环，不需要推翻设计体系。

---

## 6. 需小组共同确认的争议点

- **D1（开箱范围）**：PDX-001/002 演示数据集/加载器/横幅在基线零实现，但 ADR-046 的 Plan A 时序允许 Schema 相关切片 C2 后实施；纯前端演示入口与只读场景脚本是否应在发布前补齐？「开箱体验 P0」是否包含可浏览的演示业务链，还是仅指首启引导 + 空态 + 强制改密？（产品/架构/发布经理；关联 PE-04）
- **D2（通知治理倒挂）**：NOTIF 族需求文档写明「产品确认编号与优先级后才进入排期」，但四页面已随 develop 到达候选基线且 AC 全未执行；发布时保留全量菜单、加「预览」标识，还是按权限/构建开关隐藏？已投入的约 4.3k 行前端与后端能力如何在 REL-001 中计数？（产品/架构/前端；关联 PE-09/12，C8）
- **D3（DSAR 状态机权威）**：以代码五态为准回改 DES-008 并补注册表，还是承认 DES-008 的「等待外部依赖/部分完成/例外」为合规目标态并排期补实现？「部分失败不得关闭 DSAR」（data.md:139）在五态模型下应由 `in_progress` + 失败子记录还是独立 `partially_completed` 态承载？（产品/架构/合规；关联 PE-13，C3）
- **D4（DSAR 与通知的 IA 归属）**：DSAR 归「审计」组（现状）还是「治理」组（DES-008/console.md 叙述）？个人通知偏好应进账号中心还是维持独立收件箱 + 顶栏入口？`admin` 菜单组同时容纳个人 `/account`、`/notifications` 与管理员工具是否需要拆分「个人区/管理区」？（产品原型师/前端；关联 PE-10/16，C9/C10）
- **D5（冻结报告 vs 滚动合并）**：REL/TST/SEC 报告以 `e62079af` 为冻结基线且结论为 FAIL，而候选基线已到 `3e27e98e`（含 F7/F8 修复、Provider 分级、OPEN-DESIGN-07 证据等后续合并）。评审应「承认历史报告的当时结论、要求另出候选 SHA 复验报告」，还是「直接回改现有受控报告为 HEAD 现状」？这决定文档治理流程与签署方式。（发布经理/文档/测试；关联 PE-01/17，C4-C7）
- **D6（冷静期是否为对外承诺）**：代码中 7 天擦除冷静期是产品决策还是开发自定常量？是否适用于所有法域/所有请求类型（当前仅 erase 且 in_progress 后）？对外隐私告知、客服话术与 DES/PRIV 文档由谁负责同步？（产品/法务；关联 PE-14，C11）
- **D7（错误语义基线与前端容错边界）**：`check-error-semantics.py` 残留 9 个 `invalid_argument→400` 站点（notifications 8、privacy consent 1，CHANGELOG:474）与 known-red 注册表 `baseline_failures: 0` 的口径如何统一？前端是否需要为这些例外维护额外状态码分支，还是要求后端在本批收敛到 422/409 契约？（架构/后端/测试；关联 PE-03）

---

## 附录 A · 本报告使用的关键证据锚点（基线 `3e27e98e`）

- 文档：`docs/requirements/functional.md:488,490-519`；`docs/acceptance-criteria.md:2552-2574,2908-3022,3024-3302`；`docs/design/frontend/console.md:62,84,105,207,227,280,296-298`；`docs/design/frontend/registry.md:11,33`；`docs/design/ux/profile-information-architecture.md:42,258,289-290,406,487`；`docs/design/ux/provider-unified-entry.md:70,100-113`；`docs/design/ux/auth-branding-experience.md:36-43,252`；`docs/design/governance/identity-governance.md:266-311`；`docs/design/infrastructure/notification.md:5,518-570`；`docs/adr/ADR-045-…md:5`；`docs/adr/ADR-046-…md:75,133`
- 发布/测试/安全：`docs/release/acceptance-report.md:56,60,65,126,133,159,171-174,185,189-194`；`docs/release/delivery-validation-report.md:89,118,125,130,142,157-158`；`docs/release/release-record.md:103`；`docs/release/release-plan.md:81`；`docs/testing/test-report.md:83,88,129-131,147,150,156`；`docs/security/audits/data.md:49,56,64`
- 契约/注册表：`contracts/registries/open-items.yaml:793-800,1413-1422`；`contracts/registries/state-machines.yaml`（无 DSAR）；`contracts/registries/permissions.yaml:338`；`docs/generated/open-item-registry.md:155`；`docs/generated/permissions-registry.md:465`
- 前端：`web/src/app/router/router.tsx:50-77`、`system-routes.tsx:14,24`、`shared.tsx:49-65`、`infra-routes.tsx:146-147`；`web/src/app/layout/AppShell.tsx:484,589,598`、`ResourceGate.tsx:15-37`；`web/src/features/navigation/menu.tsx:162-186,287-328`；`web/src/features/onboarding/{ConsoleOnboardingTour.tsx:29-55,tour-steps.tsx:46-97}`；`web/src/pages/providers/ProvidersPage.tsx:173-175,275-298,455-479`、`ProviderDetailPage.tsx:262-282`；`web/src/pages/notifications/NotificationInboxPage.tsx:364-385,597-615`；`web/src/pages/privacy/{dsar-model.ts:18-231,DsarCreateModal.tsx:51-97}`；`web/src/pages/account/AccountPage.tsx:33-37`；`web/src/shared/ui/StateView/ErrorTraceDetails.tsx:24-25`；`web/src/shared/lib/server-error.ts:54-120`；`web/src/shared/api/http.ts:360,389`；`web/vite.config.ts:150-153`；`web/src/shared/i18n/locales/{zh-CN,en}/common.json:1250,1292,2396-2405`
- 后端：`internal/domain/privacy/dsar.go:21-40,146-169`；`internal/domain/applications/signin_methods.go:42`；`internal/domain/applications/signin_state_test.go:154`；`internal/transport/http/api/v1/users/handler.go:197`、`request.go:238,280`；`internal/transport/http/api/v1/actions/versions_contract_test.go:24`
- 批次自述：`CHANGELOG.md:474`（2026-12-22 P0-4：七值探测、25 个 i18n 键、193 路由时点、9 处错误语义基线、未验证边界）
- 本评审复跑命令：`python3 scripts/check-frontend-coverage.py` → PASS（194/9/75/178）；`git merge-base --is-ancestor caacc9bb HEAD` → 是；`git grep`/`ripgrep` 全量关键词扫描（DSAR、冷却/cooling、DEMO_MODE、409/412/428、五项/七项、OPEN-API-126 等）

*报告完成时间：2026-12-24；评审基线只读 worktree 保留于 `/tmp/iam-review-3e27e98e` 供小组复核（临时目录，可能被沙箱回收；持久证据以 bundle `push-final.bundle` 与本报告引用的 SHA/行号为准）。*
