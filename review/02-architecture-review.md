# 02 · 技术架构可行性评审（跨职能联合评审专项）

| 项 | 值 |
|---|---|
| 评审维度 | 技术架构可行性（系统边界 / 模块职责 / 数据流 / 状态机 / ADR 与实现一致性 / 架构收敛） |
| 评审基线 | `push-final.bundle`（sha256 `4555c7686f491fdab85e7bf5580828c832cb7622714cd967ecb07fb1bc66f044`，已与同名 `.sha256` 核对一致）；bundle 仅含 `refs/heads/develop = 3e27e98e2395993e8cb5ac480889d9768090617d` |
| 只读取证检出 | `/home/trae/iam-launch-20261224/work/guliangiam`（由 bundle 克隆并 checkout `3e27e98e`，评审全程只读，未改代码/受控文档） |
| 行号口径 | 本报告全部 `路径:行号` 均相对上述基线检出（develop@3e27e98e，2026-12-24 合入）；**不要**与 `/workspace/guliangiam-cjo9h2yf`（另一检出，HEAD `43f4ec22`，2026-12-21）的行号混用 |
| 评审日期 | 2026-12-24 |
| 责任角色 | 架构师（本维度主审）；取证辅助：三个只读取证子代理，其新增条目已经主审抽查；关键新增结论（Outbox/Provider/错误 ADR 指针/绑定票据）已由主审回读基线文件复核 |
| 方法 | 全量 front matter 台账提取（架构 9 + ADR 46 + 数据库 8 + 设计 18）；契约/代码只读核验；主审实跑 `scripts/check-doc-ids.py`（PASS，122 条）与 `scripts/check_sdlc_docs.py --root docs`（PASS，75 份受控文档）；辅助取证实跑 `check-layers.sh`、`check-rls.sh`、`check-error-semantics.py`（均报告 PASS）；基线内 `git cat-file` 证据 SHA 解析；未跑 Go 全量测试/PG/E2E |

> 证据标签沿用仓库自身约定：`[代码事实]`/`[契约事实]`/`[实测证据]`/`[目标设计]`/`[待确认]`。本报告区分「文档如实标注为目标/待确认」（不算缺陷）与「以现在时/代码事实断言但已失实」（缺陷）。

---

## 0. 评审结论摘要（先给结论）

**总评：有条件可行（Conditional Pass）。** 架构主干成立——模块化单体 + ADR-039 有界上下文 + 声明式 Schema/迁移生成链 + 注册表/OpenAPI 生成物 + 分层与模块边界门禁，在基线代码与静态门禁层面是自洽且可演进的；通知可靠性内核（租约领取、fencing、死信、密钥子表、掩码 DTO、指标）已大规模落地，**代码整体领先于文档**。

但文档事实层存在系统性「**结构门禁全绿、语义事实漂移**」：

1. 前序审计（2026-12-23 `02-docs-audit.md`，基线 `e3a221f5`）点名的**通知域六处过期表述在 3e27e98e 原样仍在**（本报告 §2.1），且同类失实还存在于 ARC-004、ARC-007 两处（§3.1）。
2. **ADR 041/045 编号撞车、DBD-008 归属在结构层已修复并经门禁固化**（一 ID 一文件、doc-ids 122 条、ADR 索引/裁决齐全）；残留的是**语义层状态过期**（ARC-009 索引行、ADR-045/DES-017/DBD-008 正文现状段），不是编号错误（§2.2、§2.3）。
3. **REL-003/REL-004 仍为 `draft`/`approver: null`，版本已升至 1.17.0，但当前结论段冻结在 2026-12-20 的 FAIL 叙事**，F7/F8 修复代码已在基线但未在干净隔离环境复跑重签；旧计数 780/565 与实测 801/583 不符（§2.4）。
4. **幽灵证据 SHA `8df1442` 在指定基线完整历史中仍不可解析**，遍布 6 份受控文档 16 处；`.trae/documents/...` 不可分发证据路径在 15 份 docs 文件中出现，且已进入 `open-items.yaml` 闭合证据字段（§2.5）。
5. 46 份 ADR、9 份 ARC、8 份 DBD、18 份 DES **全部 `status: draft`、`approver: null`（全仓 123 个 approver 字段为空）**；front matter `baseline` 与正文取证基线存在至少 6 个不同 commit，「基线」语义未统一（§4.1）。
6. 架构级新风险：**DCR 缩写一义两词**（Decision Closure Register vs OAuth Dynamic Client Registration，均在受控 AC/ADR 中使用）；通知 8 态状态机未进入 `state-machines.yaml`；模块上下文权威清单散落在 ADR-039 散文、边界脚本硬编码与仓外 `.trae` 基线三处；根目录 4 份受 Git 跟踪的过程设计件与受控 ADR-046 并存。
7. 深查新增两处契约一致性风险：**Outbox `failed` 状态在 YAML/生成 Go/手写 Go/SQL CHECK 四处定义且迁移边已经语义漂移**；Provider kind 在 `provider-kinds.yaml`（128 项）与 `provider-fields.yaml`（62 个 kind 令牌，53 个交集）中存在重叠词汇，但缺少跨注册表外键/覆盖门禁。另在现行 Schema 声明源 `80_governance.yaml:617` 发现把通知决策误注为 ADR-041（应为 ADR-045）。

本维度**不给出代码级阻断**；但在「通知簇现状段勘误、REL-003/004 按 3e27e98e 重签或显式标注证据截止、幽灵证据处置、基线口径统一」完成前，**不建议将 `docs/` 文档集作为 3e27e98e 发布候选的真实状态对外签署**。

---

## 1. 基线事实台账（主审实测）

| 事实 | 基线实测值 | 取证方式 |
|---|---|---|
| Schema 声明表数 | **175** | `grep -h 'table_name:' contracts/schema/[0-9]*.yaml \| wc -l` |
| 结构迁移 | **V1–V35 共 35 个**，`internal/bootstrap/migrate.go:237-238` 注册 V34/V35 | `ls db/postgresql/V*.sql` |
| OpenAPI | **801** operationId / **583** paths | `grep -c operationId:`、`grep -cE '^  /' openapi/openapi.yaml` |
| doc-ids 登记 | **122**（ADR 47 含 ADR-000、DES 17、ARC 9、SEC 8、DBD 8、REL 5 等） | `contracts/registries/doc-ids.yaml` |
| SDLC 受控文档 | **75 份通过**；doc-id 七条断言通过 | 主审实跑两门禁，exit 0 |
| ADR 状态 | 46/46 `status: draft`；正文「决策状态」另有 Current/Target/Open 双轨 | front matter 提取 |
| 状态机注册表 | 39 个顶层聚合（orders…recon_items），**无 notification_deliveries / notification_channel_bindings** | `contracts/registries/state-machines.yaml` |
| 通知投递状态枚举 | 8 态：`pending/processing/sent/retry_wait/unknown/failed/dead/suppressed`（`contracts/schema/80_governance.yaml:855` CHECK）；绑定 4 态 `pending/verified/expired/revoked`（同文件 `:601`） | 只读 |
| 通知运行时 | worker 15s/批 50/单条 15s（`internal/app/notifications/worker.go:24-26`）；两段 `FOR UPDATE SKIP LOCKED`（`internal/infra/postgres/notificationledger/sql.go:125,146`）；默认 MaxAttempts=6（`internal/app/notifications/publisher.go:1022-1026`）；Reconciler 装配（`internal/bootstrap/runtime_notification.go:202,207`）；11 个指标（`internal/app/notifications/metrics.go`，`promauto.New*` 计数 11）；密钥子表（`internal/infra/postgres/notificationproviders/secrets.go:1-12`）；掩码 DTO（`internal/app/notifications/dto.go:27-28`） | 只读 |
| F7/F8 修复代码 | `internal/transport/http/middleware/uuid_param_guard.go`、`internal/app/privacy/consent_service.go`、`internal/app/actions/service.go:146`（F8 注释明示 500→404 翻译） | 只读 |
| Outbox 状态源 | YAML 5 态与迁移（`state-machines.yaml:287-311`）；生成码（`internal/domain/outbox/state_generated.go:12-64`）；手写兼容状态机（`internal/platform/outbox/outbox_status.go:22-76`）；SQL CHECK（`db/postgresql/V1__guliangiam_schema_init.sql:468`） | 只读比对 |
| Provider 双注册表 | `provider-kinds.yaml` 128 个具体 kind；`provider-fields.yaml` 62 个 family kind 令牌，二者交集 53；`check-provider-kinds.py` 不读取 `provider-fields.yaml`，`check-provider-fields.py` 只校验字段表与前端投影 | Python/YAML 实算 + 脚本检索 |

---

## 2. 此前审计已知漂移复验（任务指定核查项）

### 2.1 通知域「六处文档过期」——**复验结论：六处全部仍在（2026-12-24 基线未修）**

| # | 位置（3e27e98e） | 文档现在时断言（摘要） | 代码/契约反证（主审核验） | 裁决 |
|---|---|---|---|---|
| 1 | `docs/adr/ADR-045-notification-channel-orchestration.md:23`；另 `:31`、`:91` | 「事件键策略、模板版本、**租约领取、退避/死信/重放**、频控、绑验证与指标**均未落地**」；「无 `FOR UPDATE SKIP LOCKED`、无租约、无 `available_at`…`calculateRetryDelay` 已定义但无调用方」 | 租约领取/回收 `notificationledger/sql.go:125,146`（SKIP LOCKED + owner/revision fencing）；退避 `available_at` 与 8 态含 `dead/retry_wait`（`80_governance.yaml:855,865-867`）；死信 `worker.go` finishDead 路径；指标 `metrics.go`（11 族）；DCR-02 自身在 `docs/architecture/technology-decisions.md:89` 承认「租约回收/fencing、worker/reconcile 测试已有代码事实」 | **失实（现状段）**。ADR 整体保持 Target/draft 可以成立（干净 PG18 并发与重放证据未补、IM 绑验证确未做），但「现状/代码事实」段须拆分已落地与未落地 |
| 2 | `docs/architecture/technology-decisions.md:131` 与同文件 `:89` | `:131` ADR-045 索引行：「租约/退避/死信、IM 绑验证**均为目标态**」；`:89` DCR-02：「V34 表、`FOR UPDATE SKIP LOCKED`、租约回收/fencing、worker/reconcile 测试**已有代码事实**」 | 同文件 1.2.0 版（`:31`，2026-12-22）更新了 DCR 台账但未回改索引行 | **同文件自相矛盾仍在**。且索引句把「IM 绑验证」（确为 Target）与租约/死信（已 Current）混为一句 |
| 3 | `docs/architecture/runtime-and-modules.md:81` | 「约 **30 秒**轮询、批量 **100**、单条 **10 秒**、重试上限 **3**｜**无租约、无 SKIP LOCKED**、无退避调度列…批次 60 秒上下文取消尾部并计失败」 | `worker.go:24-26` = **15s / 50 / 15s**；`sql.go:125,146` SKIP LOCKED；默认 attempts=6（`publisher.go:1022-1026`）；`worker.go` 单条独立超时，旧 60s 批次 ctx 缺陷已改（子代理取证 `worker.go:41-42` 注释，建议整改时复核） | **整行失实，可靠性结论被反转**：「多副本必然重复投递」不再成立（尚缺多副本压测证据） |
| 4 | `docs/architecture/security-architecture.md:112`（另见 `docs/architecture/threat-model.md:157-159`） | 以 `[代码事实]` 单段断言四件事：(a) `config` JSONB 仍可能存明文密钥；(b) 台账原样返回收件人；(c) Provider 审计 actor/ip/ua/request_id/trace_id 写空串；(d) IM 绑定无条件 `verified=true` | (a) **部分残留为真但表述过时**：写路径已分区，密钥只进 `notification_provider_secrets` 子表信封加密（`secrets.go:1-12`；V34 建表），仅「无子表行的历史 provider 继续读 config 明文」，未见回填 DML；(b) **失实**：`dto.go:27-28` 仅 `RecipientMasked/RecipientSet`，list 与 legacy 路径均返回掩码；(c) **对 CUD 失实**：`internal/app/notificationproviders/create.go:24-36`（`command.Actor.auditFields()` + `secretKeys` 审计）、update/delete 同样回填；测试连接等其余子路径未核实；(d) **仍为真**：`internal/app/usernotifications/preferences.go:178` `Verified: true` | **一段之内真伪混合且未标边界**，是最危险的过期类型（读者无法整体采信或整体否定）。须拆成四个子项分别给证据时点 |
| 5 | `docs/design/infrastructure/notification.md`（DES-017）`:812` 与 `:649`；关联 `:663`、`:134`、`:628-636` | `:812`「上述注册表与 Schema 变更**尚未实施，本文只提出提案**」；`:649`「上述指标与 SLO 当前**均未实现**」；`:663`「须登记 lifecycle 四个新增分组」；`:628-636` 指标表仅列 9 个 | `:866` 同文已写「通知表已在 `80_governance.yaml` 声明并生成 V34 迁移」；`80_governance.yaml` 有 10 张 `notification_*` 表；V34 含 CREATE TABLE、V35 为索引增量；`migrate.go:237-238` 注册；`metrics.go` 实有 11 个指标族且被 publisher/worker 调用；`lifecycle.yaml` 实有 5 个通知分组（子代理取证，建议复核 `:336-374`）；`slo.yaml` 确无通知分组（SLO 部分仍真） | **同文新旧段落并存、总括句失实**。应改为「已落地（结构/指标/租约）/未落地（SLO 组、干净 PG 并发与重放证据、IM 验证、频控生产后端）」分表 |
| 6 | `docs/database/physical-model.md:245`；另 `:176`、`:205` | 「通知…**尚未转写为 `contracts/schema/*.yaml` 声明，也未生成迁移**」；`:176`「基线 `b90e114`…结构 V1–V28」、`:205`「重放全部 PostgreSQL V1→V28」现在时指导 | 通知声明见 `contracts/schema/80_governance.yaml:601,814,855-867,890-945` 等；V34/V35 已生成并在 `migrate.go:237-238` 注册；当前 V1–V35 | **失实**。`:176/:205` 的 V1–V28 是 b90e114 时点叙述但未标 as-of，易被读成当前操作指引 |

**新增两处同类失实（前序六处之外，主审核验）**：

- `docs/architecture/data-flow-and-integration.md:104`：「该路径当前**缺少租约领取、幂等键与频控**」。核验：租约与请求级幂等键已落地（`publisher.go` 幂等键派生/命中、`notificationledger` 领取 SQL）；**频控需精确降级**——库内机制存在（`internal/app/notifications/limiter.go`、`policy.go`），但生产装配 `internal/bootstrap/wire_domains.go:159-161` 以 `nil,nil` 构造 Publisher，`publisher.go:149-150` 为 `NewQuotaLimiter(nil, nil)` 空后端，即「代码有、生产未真正生效」。
- `docs/architecture/observability.md:65`：「通知目前**没有**专门的指标与 SLO…只写结构化日志」。核验：11 个 prometheus 指标已存在并被调用；仅「SLO/燃烧率/看板未登记」仍真（`contracts/registries/slo.yaml` 无通知分组）。

### 2.2 ADR 编号撞车（041/045）——**复验结论：编号/归属问题已关闭；语义残留另计**

- 文件系统一 ID 一文件：`docs/adr/ADR-041-querykit-persistence-abstraction.md`（正文 `:21` 决策状态 Current/Target/Open，与 `internal/infra/{postgres,mysql}/querykit` 对应）与 `ADR-045-notification-channel-orchestration.md` 并存，无重号文件。
- 注册表正确：`contracts/registries/doc-ids.yaml:180-203` 两条 id/path/title 分别登记；全量 47 个 ADR id（含 ADR-000）与文件集合一致，`check-doc-ids.py` PASS。
- 治理闭环：`docs/adr/README.md:21-22`（1.1.0/1.2.0 版本记录）、`:87`（索引行 ADR-045=通知）、`:92`（明示「ADR-045 是通知重构决策…ADR-041 是 querykit…两者不得混号」）；`docs/adr/ADR-046-...md:51` 将编号治理列为「已裁决」；`docs/README.md` 版本表 1.0.7 行登记该裁决。
- 全仓检索未发现把「通知编排」称为 ADR-041 的**现在时错误归属**；仅存命中均为「当时误标/撞车/重编号/纠正」的合法历史叙述（如 `docs/adr/README.md:21`、`ADR-046:51`）。`docs/traceability-matrix.md:674` 的 `041` 行同时聚合两个 ADR 文件，是生成器反向链接产物，非归属错误。
- **残留**：ARC-009 `:131` 索引语义过期（见 §2.1 第 2 行）；ADR-045 正文现状段过期（第 1 行）。这是「状态没回写」，不是「编号仍撞车」。

### 2.3 DBD-008 归属与状态——**复验结论：归属正确，状态矛盾已大部分修复，正文仍有旧现状段**

- 归属正确：`doc-ids.yaml:276-280` 登记 GL-IAM-DBD-008 =《通知与多渠道触达数据模型（**数据库评审提案稿**）》→ `docs/database/notification-model-proposal.md`；DBD-006 = `gap-register.md`（`doc-ids.yaml:268-272`）。「DBD-006 通知」仅存在于合法重编号历史行（`docs/database/README.md:49`、DBD-008 版本表 `:46`）。
- 旧审计 H3 的「`status: in_review` 与版本表『数据库评审通过』矛盾」**已显式纠正**：DBD-008 front matter `version: 1.3.1 / status: in_review / approver: null`（`:4-7`）；版本表 `:47`（1.3.1，2026-12-22，W-04 编号裁决）明确「`approver: null` 与 `in_review` 未提供正式批准证据，标题和摘要中的『定稿』改为『评审提案稿』」；`:51` 声明「整体仍为 `in_review`、`approver: null`，不得表述为已经完成最终批准…结构事实源是 `contracts/schema/*.yaml`」。`:44` 的「数据库评审通过（DBA）」是 1.1.0 历史版本行，按受控文档 append-only 规则可保留。
- **残留问题**：
  1. `docs/database/README.md:4` front matter 仍为 `version: 1.0.3`，而版本表末行 `:49` 已是 `1.0.4`（2026-12-20）——front matter 与版本表不一致仍在；同文件 `:49`「DBD-008…定稿」措辞与 DBD-008 现行「提案稿」状态有语气冲突（历史行，建议加状态注记）。
  2. DBD-008 正文 `:705`（§12 验证边界）仍写「本轮只交付 schema 层…**没有 handler、worker、仓储与清理任务**，『已上线/已运行』…」，但基线已有完整 `internal/app/notifications/`（worker/reconcile/publisher/metrics/limiter 等 30+ 文件）、`internal/transport/http/api/v1/messages/` 与 V34/V35；全文未见 V35 说明（落地记录止于 V34，`:714-726` 附近）。
  3. DBD-008 `:703`「未做多副本真实并发领取压测（只在单连接验证 SKIP LOCKED 与 fencing）」与 ADR-045/DCR-02 的未关闭出口一致，属**诚实的未验证边界**，应保留。

### 2.4 REL-003/REL-004 状态——**复验结论：未重签，结论冻结于 12-20；与基线代码和文档计数均已脱节**

- 两文 front matter 均为 `version: 1.17.0 / status: draft / approver: null / baseline: e62079af`（`docs/release/acceptance-report.md:1-9`、`docs/release/delivery-validation-report.md:1-9`）；版本表 1.1→1.17 的日期**全部为 2026-12-20**，属同日密集追记。
- REL-003 当前结论段 `acceptance-report.md:56`：「**当前验收结论：不通过（当前证据范围），不予验收**…F7（`GET /api/v1/privacy/consents` 500）与 F8（12 个不存在 UUID 返回 500 应 404），待修复复验」；最终结论 `:185` 仍为「不通过（待 F7/F8 修复复验、覆盖决策、备份恢复、多方言/Redis 与扫描）」，同段引用幽灵 SHA `8df1442`；签署表 `:189,:193` 仍「待签署」。
- REL-004 `delivery-validation-report.md:54`：「**最终结论：FAIL + NOT_VALIDATED（待 F7/F8 复验…保留 FAIL）**」；`:89` 与 `:118` 仍写「**780 operations、565 paths**」，而基线实测 **801/583**；`:105` 覆盖口径 538/780=68.97% 为 12-20 时点值。
- 代码侧：F7/F8 修复已在基线（`uuid_param_guard.go`、`consent_service.go`、`actions/service.go:146`）；ADR-046 `:51` 与 ARC-009 `:95`（DCR-08）均记载「基线 `1a8d1d94` 含声称修复的提交，但本批未在干净 PG/隔离环境复跑」。即：**代码已修 ≠ 验收已闭环**，REL 不回写本身符合「无证据不签 PASS」纪律；问题是文档没有任何 12-21/24 的追加版本或「证据截止 e62079af，未随 3e27e98e 更新」的显式水印，读者无法判断其时效。
- 下游计划件也脱节：`docs/design/refactor/doc-review-plan.md:247-248` 仍写「REL-003 1.0.0 draft / REL-004 1.0.1 draft」，`:265` 称 REL-003「当前结论『待验收』」；而两文实为 1.17.0 且结论为「不通过/FAIL」。该计划 `:243-248` 漏登已存在的 REL-005（`docs/release/negative-test-acceptance-ledger.md`，doc-ids 已登记 GL-IAM-REL-005）。

### 2.5 证据 SHA 不可解析——**复验结论：`8df1442` 仍为幽灵引用；证据可移植性问题扩大**

- 在基线 clone（含 bundle 全部可达历史）执行 `git cat-file -t 8df1442` → **Not a valid object name**；`git rev-list --all` 无前缀对象。同段引用的 `e62079af、b90e114、9b93ddaf、1a8d1d94、30378d7d、5146e76b、48579fea、e7333a0a、9a88fe18、983e9b5` 均可解析为 commit。
- `8df1442` 出现于 **6 份受控文档 16 处**：`docs/architecture/threat-model.md:180`（另 `:187` 附近复评行）、`docs/release/acceptance-report.md:185,193`、`docs/release/delivery-validation-report.md`、`docs/security/README.md`、`docs/security/audits/functional.md`、`docs/testing/test-report.md`；加 `CHANGELOG.md` 共 7 个文件。它被用作「F1 的 PG/MySQL 真实库复验 PASS（7 包，`8df1442`）」的**证据提交**，但未标注外部仓库/证据包位置，发布审计链不可独立复验。不能排除它是外部 DB 复验工作区 SHA（主审未核实），但在指定基线内不可解析即构成证据链缺口。
- `.trae/documents/...` 路径引用：`docs/` 下 **15 个文件**命中（含 release 3 份、security 2 份、refactor 4 份、`threat-model.md`、`gap-register.md`、`review-playbook.md`、`docs/README.md`、生成的 `docs/generated/open-item-registry.md` 等）。`docs/README.md:39`（GOV-001 版本表 1.0.3，2026-12-19）自身规则即「明确 `.trae` 过程证据不随仓库分发，**禁止作为可解析路径引用**」；`open-items.yaml:1419`（已关闭的 OPEN-API-126 `current_disposition`）仍把归档证据写成 `.trae/documents/openapi-126-audit-2026-12-20.{txt,json}` 与备份 `.sql`，并由生成器传播到 `docs/generated/open-item-registry.md`。
- 架构边界脚本同样引用仓外基线：`scripts/check-module-boundaries.sh:4`（依据 `.trae/documents/iam-extraction-A-roadmap.md`）与 `:7`（冻结清单「见 `.trae/documents/iam-extraction-A-baseline.md`」），而真正生效的上下文包硬编码在脚本 `:8-24`。
- 附带发现：`CHANGELOG.md` 中大量 7–12 位短 SHA（主审脚本枚举 350 个反引号短 SHA，其中 281 个在单 ref bundle 不可解析，绝大多数在 CHANGELOG）。主要原因推测是 squash/PR 合并后特性分支源提交不在 develop 祖先链；若以 bundle 作为发布归档基线，CHANGELOG 的提交引用需要完整镜像或改用可达 merge commit/PR 链接，否则归档不可独立审计。

---

## 3. 逐域架构核查

### 3.1 `docs/architecture/`（ARC-001～009，9 份）

| ID/文件 | 版本/状态 | 核查结论 |
|---|---|---|
| ARC-001 `README.md` | 1.2.0/draft | 导航与事实源分层（`:75-85`）设计正确；但 front matter `baseline: e62079af`（`:8`）与正文 `:73`「三份优先证据…共同基线为 `b90e114e…`，核查时工作树存在未提交改动」**双基线并存**；`:67` 写「DCR-01…10」与 ARC-009 `:88-97` 十条一致（数量无误，但 DCR 命名见 §4.3）；`:85`「旧 `docs/architecture/` 仅用于查找线索」指向当前目录自身，系重写残留歧义 |
| ARC-002 `system-overview.md` | 1.0.2/draft | `:105` 仍写「**165 张声明表**」（标 `[实测证据]` 但无日期），基线为 175；且该行**违反 ARC-001 `:79` 自定规则**「架构文档…不复制全量字段或表数」。建议删数字或改引用生成字典 |
| ARC-003 `runtime-and-modules.md` | 1.1.1/draft | `:81` 通知行失实（§2.1-3）；`:55` HTTP 不宣称优雅排空的表述与代码口径一致，标签诚实；`:59-66` 模块六组与 `internal/` 基本相符，但顶层 `internal/outbound/{providerlogout,scim,ssf}` 未在模块表提及（遗漏，非冲突） |
| ARC-004 `data-flow-and-integration.md` | 1.1.1/draft | `:104` 通知路径「缺少租约/幂等/频控」过期且未区分频控后端未装配（§2.1 补充项）；`:106` 事件/Outbox 边界表述与 ADR-017/008 一致 |
| ARC-005 `security-architecture.md` | 1.1.1/draft | `:112` 混合过期（§2.1-4）；`:116` 残余风险映射 OPEN-API-108/110/107/109/94/105/106/39/96/78 与注册表治理方式正确；区域驻留默认 observe 等表述与 ARC-008 一致 |
| ARC-006 `threat-model.md` | **1.19.1**/draft | 版本号畸高（12-20 一天内追 19 版）；`:155-161` 威胁表存在**整行重复**（「密钥与备份」「供应链与运维」各重复一次，子代理取证，建议整改前复核）；`:169-198` 约 30 行回填审计编年史（`:180` 单段逾千字，含 8df1442、`.trae` 路径、780 覆盖等），与 `:171` 自称「只保留回填位置与发现编号，不复制报告正文」相悖，且与 REL-003/TST-004/`docs/security/audits/` 重复。**建议瘦身**：威胁模型只留资产/DFD/STRIDE/残余风险，流水外移 |
| ARC-007 `observability.md` | 1.1.1/draft | `:65` 通知指标失实（§2.1 补充项）；`:75` OTel 无 OTLP exporter 与 `internal/platform/telemetry` 现状一致；`cache.yaml`/`limits.yaml` 未被本套 ARC 引用但正文讨论缓存/限流（子代理取证），事实源表可补 |
| ARC-008 `resilience-and-multi-region.md` | 1.0.1/draft | 未发现重大失实；`:83` 区域驻留「observe 只记录不阻断…不得宣称强制驻留」是标签规范的正面样例；DR 数值让给 `dr.yaml` 的分工合理 |
| ARC-009 `technology-decisions.md` | 1.2.0/draft | `:88-97` DCR-01～10 台账信息密度高且多数带代码事实；`:131` ADR-045 索引行与 `:89` 矛盾（§2.1-2）；ADR-001～046 索引齐全 |

### 3.2 `docs/adr/`（46 份 + ADR-000 导航）

- **状态双轨已定义但需读者教育**：`docs/adr/README.md:27-30` 明确「front matter `status: draft` 只表示尚待元数据评审；正文『决策状态』独立使用 Current/Target/Open」；但 46 份全部 `approver: null`，意味着**没有任何 ADR 存在真实批准记录**，包括正文标 Current 的 ADR-001～044。架构决策事实上在靠代码与门禁背书，而非签署治理——发布审计时这会被解读为「决策未批准」，建议小组确认是否对已落地 ADR 组织一次集中追认。
- `docs/adr/README.md:30` 写「`baseline: 983e9b5` 是本次取证基线」，但其自身 front matter（`:8`）为 `baseline: e62079af`——**同一文件两个基线 commit**（983e9b5 在基线可解析）。
- **ADR-039 边界裁决与代码门禁一致**：上下文三分（IAM Core / AI / Commerce + Shared/HUB）、两条必切直连边（`app/orders→domain/payments`、`app/providers→domain/aigateway`）、窄 UoW（`internal/app/uow/{ai,commerce}`）均有对应实现与 `scripts/check-module-boundaries.sh --strict`；ADR-039 `:22` 正确保持「物理拆分另需新 ADR，当前不得宣称可直接拆库拆服务」。架构可行性在模块化层面证据较强。
- **边界清单的 SSOT 分散**（架构级问题）：ADR-039 散文 + `check-module-boundaries.sh:8-24` 硬编码冻结包清单 + 脚本注释引用的仓外 `.trae/documents/iam-extraction-A-{roadmap,baseline}.md`（`:4,:7`）三处定义同一组边界；脚本是实际执行源但不可由评审对象仓库内的受控数据复核。建议收敛为 `contracts/registries/module-contexts.yaml`（或在现有注册表中新增），脚本读取该清单，ADR 只保留裁决理由。
- ADR-046 是当前最新的范围/时序/关闭册裁决（P0/P1、Plan A C1–C5/G1–G5、ACR-11/12、DCR 摘要），其 `:31` 自认依据根目录过程件 `P0-P1-ARCHITECTURE-DESIGN-20261222.md` 建立；但 ADR-045/046 front matter `upstream/downstream: []`，结构化上下游缺失（子代理取证），追溯依赖 `related` 与正文链接。

### 3.3 `docs/database/`（DBD-001～008，8 份）

| ID/文件 | 版本/状态 | 核查结论 |
|---|---|---|
| DBD-001 `README.md` | 1.0.3/draft | 版本表末行 1.0.4（`:49`）未回写 front matter；双基线（FM `e62079af` vs 正文 `:158` b90e114，后者主审沿用前审与子代理取证，建议整改时复核行号）；文档地图职责清晰 |
| DBD-002 `conceptual-model.md` | 1.0.1/draft | 未发现结构性冲突；租户=organization 的概念说明在 `:157` 附近（子代理取证），可作为术语表素材 |
| DBD-003 `logical-model.md` | 1.1.1/draft | 1.1.1 仅补 DBD-008 downstream，无正文语义变更（版本表 `:38`） |
| DBD-004 `physical-model.md` | 1.1.1/draft | `:176,:205,:245` 三处过期（§2.1-6）；迁移链权威应明确让给 `migrate.go` 与生成字典 |
| DBD-005 `persistence-portability.md` | 1.0.4/draft | `:179-181` 通知台账方言边界以 `[目标设计]` 书写，标签正确；多方言能力边界与 OPEN-API-105/106/112 口径一致 |
| DBD-006 `gap-register.md` | 1.4.0/draft | §2 `:58-71` 是标注 `be8bde2` 复核的**时点快照**（165 表/2174 列/V1–V33/账本 35 单元），章节自带时点不算造假；但文档 version 已到 1.4.0 且无「当前结构事实以 schema 为准（175/V35）」水印，读者易把快照当现状。`:197` 复验入口仍写「V1→V33 真实重放」；`:203` 前瞻「users 视图化…先扩展…（含 **V34** 及回滚）」的版本号已被通知迁移占用——**下一个可用结构版本是 V36**，该前瞻编号指代错误；`:213-221` 残留第二张止于 1.2.4 的旧版本表（权威表在 `:32-42` 止于 1.4.0），建议删除 |
| DBD-007 `db-takeover-plan.md` | 1.1.0/draft | 接管计划全篇验收阈值停在 2026-12-19 审计：`:47`（165/2174/326/267/123）、`:84`（20/165 软删）、`:117`（V1–V33 33 脚本）、`:149-160`（165 表系列门禁）、`:217,:235,:274`（验收仍写 V1→V33 连放两次/165 等价）；无「已被 DBD-006 1.4.0/ADR-046/V34/V35 部分接替或关闭」标识。作为**历史接管方案**可保留，但应加状态头指向当前差距册与迁移账本 |
| DBD-008 `notification-model-proposal.md` | 1.3.1/in_review | 见 §2.3：状态治理已修复，`:705` 等实现现状段过期、缺 V35 说明 |

### 3.4 `docs/design/`（DES-001～017，18 份 + 1 个生成物）

- **DES-017 通知设计**：见 §2.1-5。其 `:861-866` 对未跑 PG 并发/厂商联调有诚实声明，是同一文档内「新段落诚实、旧总括句过期」的混合状态。
- **DES-013 导航孤儿仍未完全修复**：`docs/design/README.md:81-87` 文档地图从 DES-012 直接跳到 DES-016/014/015/017，**独缺 DES-013**（`doc-review-plan.md`）；其 front matter downstream 列表（`:27-33`，子代理取证）同样跳过；`docs/README.md:14` 仅在 front matter 列 DES-013，正文七阶段导航（约 `:51`）只链「重构设计三件套」。doc-ids 注册与 SDLC 门禁虽 PASS（门禁不强制正文地图行），人读导航仍断。
- **refactor 四件（DES-010 static-baseline / DES-011 blueprint / DES-012 roadmap / DES-013 doc-review-plan）整体处于「程序已结束、文档未结项」状态**：四份均 draft、baseline `e62079af`，且**全文 0 处引用 ADR-046**（ADR-046 已承接 P0/P1 时序与 Decision Closure Register）；AGENTS.md 日常契约引用的是 `docs/engineering/review-playbook.md` 而非这四件。其中 DES-013 的批次状态与 REL 实际版本全面脱节（§2.4）；DES-010 是 `9b93dda` 时点快照（索引/V32 期数字已被生成物取代）；DES-011 的目标架构多数已落成 ADR-041～044 与代码，继续与 ADR 并存有双源风险；DES-012 的排期权威已被 ADR-046 取代。建议统一加「历史过程件，现行权威为 ADR-046/对应 DES/ADR」头并转入归档候选（详见 §5.1）。
- **新安全三件套带来的双源苗头**：SEC-005 绑定生命周期规格、SEC-006 撤权传播矩阵、SEC-007 合规声明基线（均 v1.0.0/draft，baseline `b1d9942`，已登记 doc-ids `:476-486`）。它们与 `docs/design/auth/authentication.md`（DES-003 §8/§9）、`docs/design/governance/identity-governance.md`（DES-008 撤权段，子代理取证 `:260-262` 有矩阵内容但正文未链 SEC-006）、ARC-005/006 存在主题重叠。目前靠 front matter downstream 与「仅登记导航、不改结论」声明维持分工，**建议小组裁决权威层级并在正文段补唯一源指针**，否则下一迭代会出现两份传播时限/绑定状态枚举。
- **SEC-005 是诚实的「文档先行」目标契约，不是当前实现漂移**：`docs/security/binding-lifecycle-security-spec.md:51` 明确本批不改 Schema/契约/门禁；`:102` 给出目标票据状态机 `issued → consumed | expired | revoked`；`:145-153` 并列三种未决建模（扩展 `user_identities.link_state`、新增票据/关系状态机、票据状态机与既有身份行组合）。基线 `state-machines.yaml` 无 binding ticket 聚合、Schema 175 表无票据表。架构风险在于实施前若不先裁决 SSOT 归属，容易制造平行身份状态机或绕过 ADR-022 生成链。
- **NCI 边界保持完好（正面）**：`authentication.md:66` 明确 AUTH-077～080 NCI 规划不在当前实施范围，`:203` 明示「当前未发现实现…不得新增 NCI 端口、路由、表或前端入口」；基线 `internal/app/networkidentity`、NCI 适配器目录不存在；ADR-046 范围表同样排除。与 AGENTS §5/§7 一致。
- `docs/design/frontend/registry.md` 是 `gen_frontend_registry.py` 生成物（文件头禁手改，9 分组/75 导航项），无 doc_id 属正常；DES-009 与该生成物分工正确。
- 除通知簇外，对其余 design 文档做过期标记扫描（`尚未实施/均未实现/待实施/TODO`）**未发现成规模失实**；本报告未逐行复核 18 份全文，结论限于标记扫描与抽样。

### 3.5 `contracts/` 与 `openapi/`

- **契约治理是本仓最强的一环**：122 doc-ids、75 SDLC 文档门禁实跑 PASS；Schema→DDL/迁移/回滚/字典、路由→OpenAPI、注册表→生成物的方向在 AGENTS 不变量 1/7 与 ADR-012/022/042 中明确；基线 Git 工作树干净，未见手改生成物痕迹。
- **状态机覆盖缺口（架构级）**：`state-machines.yaml` 已登记 39 个聚合（含 sessions/tokens/outbox/idempotency_keys/access_lifecycle/tenant_identity 等），但**通知投递 8 态与绑定 4 态未登记**，而 Schema CHECK（`80_governance.yaml:601,855`）已固化枚举。后果：状态枚举出现「SQL CHECK / Go 常量 / 文档表格」多源，`gen_domain_constants.py`/`check-registry-sync.py` 虽引用该注册表，但是否强制「所有 CHECK 状态列必须入册」未见对应门禁（建议核实并补规则）。
- **事件双注册表是有意联邦，不是重复**：`notification-events.yaml:1-30` 头注释明确其为通知目录 L1 权威，且 `event_type` 必须同时在 `events.yaml` 登记、由 `check-registry-sync.py` 校验，未登记键发布器拒绝（422）。建议在术语表/ARC-004 说明二者分工（events=事件名总账；notification-events=通知渠道策略目录）。
- **Outbox 状态机存在「字符串集合一致、迁移语义不一致」的多源漂移**：`state-machines.yaml:291-309` 与生成码 `state_generated.go:52-64` 允许 `pending→dead`、`processing→failed`、`failed→pending/dead`，但不允许 `processing→pending`；手写 `internal/platform/outbox/outbox_status.go:63-76` 允许 `processing→pending/dead/failed`，却把 `failed` 作为无出边的兼容终态，且 `pending` 不能直接到 `dead`。SQL CHECK（`V1__guliangiam_schema_init.sql:468`）只约束状态集合，不约束迁移。该手写 `TryTransition` 在基线中仅见自身测试调用，运行期迁移主要由仓储 SQL 承担，因此当前更像治理/复用陷阱而非已证实线上故障；但生成零差异门禁不覆盖手写迁移表，后续复用者可能得到互相冲突的合法性判断。
- **Provider kind 身份与 UI 字段族存在重叠词汇但缺交叉门禁**：`provider-kinds.yaml:26-28` 自称 kind 身份/路由唯一映射源，`check-provider-kinds.py` 与 Go `identityKinds`、`kind_routes.go` 对拍；`provider-fields.yaml:28-39` 又在字段能力族中声明 `kinds` 线索。实测 128 个具体 kind 与 62 个字段 kind 令牌有 53 个交集，但 `check-provider-kinds.py` 不读取字段表，`check-provider-fields.py` 只对拍前端投影和 category。二者职责可区分（运行时身份/路由 vs UI 字段分区），但 kind 引用缺少外键式子集、覆盖或显式豁免规则，新增/改名时需双改且不会被交叉门禁发现。
- **现行 Schema 声明源残留错误 ADR 指针**：`contracts/schema/80_governance.yaml:617` 注释写「通知与多渠道触达（DBD-008 定稿，DES-017 / ADR-041）」；ADR-041 已唯一归属 querykit，通知决策应为 ADR-045。该注释不进入生成物，`history/active/V34/V35` 快照中的同文可作为历史快照保留，但现行声明源应随通知勘误批次修正。
- **OpenAPI 措辞张力（低）**：`openapi/openapi.yaml:4` summary 写「Target-state IAM HTTP API」，而 `:7-9` description 写「documents all implemented endpoints. Auto-generated from routes.go to ensure 100% alignment」。同一文件「目标态」与「全部已实现」两种语气并存；实际门禁 `scripts/check-openapi-contract.sh`、`check-api-contract.sh` 保证与路由声明一致，建议 summary 改为「generated from implemented route declarations；target-state 设计见 docs」。
- 注册表内部边界总体清楚：`tenant-isolation.yaml`/`lifecycle.yaml`/`short-lived-state.yaml`/`outbox.yaml`/`dr.yaml`/`slo.yaml` 各有专责；`naming.yaml:218-219` 已裁决 `organizationId/organization_id/org_id` 三层命名，但**没有统一业务术语表**（tenant vs organization、通知 vs 消息见 §4.3）。

### 3.6 `internal/` 关键实现抽查

- **分层与 SQL 驻留**：`scripts/check-layers.sh`（含 app/transport/domain 非测试 SQL 字面量基线 0 规则，`:191-205`）与 `check-module-boundaries.sh --strict` 构成可执行架构约束；辅助只读取证实跑 `check-layers.sh`、`check-rls.sh`、`check-error-semantics.py` 均报告 exit 0/PASS（主审采信其输出并抽查关键规则），但主审未执行 `go build/vet/test`。另发现 `check-layers.sh:24` 注释称「except app/syncers which has known legacy」，脚本内未见对应排除实现，属陈旧注释。
- **模块边界门禁的可复现性仍有缺口**：`check-module-boundaries.sh` 的事实源是实时 `go list` 全图，豁免硬编码在脚本中且无入库基线/豁免文件；默认 report 模式恒 exit 0，只有 `--strict` 阻断。辅助代理在沙箱两次运行 `go list` 均超过 300 秒，A/B 传递依赖违规实数未核实；本次仅静态直连抽查 `app/orders→domain/payments`、`app/providers→domain/aigateway` 为 0 命中。该限制不推翻 ADR-039 静态边界结论，但说明发布归档应保存门禁输出或提供离线/超时降级的依赖图快照。
- **通知写路径与装配**：统一 Publisher（收件箱/台账/审计同事务，`internal/bootstrap/wire_domains.go:158-161`）+ 主进程 Worker + Reconciler（`runtime_notification.go:202-207`）+ 遗留 `/api/v1/messages/*` 同步直发（`internal/app/messages/service.go:20-69`，仍经工厂但不经台账）**四条入口并存**的问题在 ARC-004:104 已被点名，DES-017 Q12 尚未裁决 `/messages` 下线（子代理取证 `notification.md:840` 附近）。
- **可靠性机制已越过文档描述的旧时代**：SKIP LOCKED 两段领取、租约回收、fencing、死信、掩码、密钥子表、11 指标均在；但**生产频控后端为空实现**（`wire_domains.go:159-161` 传 nil → `publisher.go:149-150`），且无干净 PG18 多副本并发/租约/死信/重放证据（DCR-02 未关闭、DBD-008 `:703` 自陈）。架构可行性判断：**机制可行，运行证据不足**，不得宣称多副本生产就绪。
- **F7/F8 修复在代码中**（见 §1 表），但 REL-003/004 要求的隔离库复跑与签署未发生。

---

## 4. 架构级根因与跨切面问题

### 4.1 「基线」语义失控与全员未签署

- front matter `baseline` 与正文取证基线并存至少 6 个 commit：`e62079af`（绝大多数 FM）、`b90e114`（DBD-004、ARC-001:73、DBD-001 正文）、`be8bde2/0104e13`（DBD-006:58、DBD-007:60、DES-013）、`9b93ddaf`（ADR-045/DES-017/DBD-008 FM）、`1a8d1d94`（ADR-046 FM）、`b1d9942`（SEC-005～007），ADR-000 正文还出现 `983e9b5`。`baseline` 字段到底表示「文档集冻结 F」「取证代码提交」还是「审计快照提交」无统一定义（`docs/engineering/document-control.md` 应有规则，建议小组复核执行情况）。
- 全部受控文档 draft、approver null（123 个空字段）。文档诚实但治理上等于**全员待评审**；建议发布前区分「元数据评审」（可批量）与「技术/安全批准」（需真实角色签署），避免用 draft 状态掩盖代码已在运行的事实。

### 4.2 门禁保证「结构闭合」，不保证「陈述时效」

现有门禁强在 ID/链接/锚点/双向引用/生成物零差异/SDLC 元数据；但**没有任何门禁校验叙述性现在时陈述与当前代码/计数一致**，于是 165→175、780→801、30s/100→15s/50、「无 SKIP LOCKED」→已有等漂移全部绿灯。建议为计数型与机制型陈述引入两类机制（详见 §5.3）。

### 4.3 术语与边界模糊清单（需统一术语表）

1. **DCR 一义两词（建议优先裁决）**：ARC-009 `:88-97` 与 ADR-046（`:3,:31,:129`）的 DCR = **Decision Closure Register（决策关闭登记册，DCR-01～10）**；而 `docs/acceptance-criteria.md:366-380,2816-2826` 与 `docs/design/protocol/protocols.md` 的 DCR = **OAuth 2.0 Dynamic Client Registration（RFC 7591/7592）**。同一受控文档集、同一缩写、两个架构含义，且 AC 中 DCR 是可测协议能力。`contracts/registries/naming.yaml` 未收录 DCR。建议将决策关闭登记册改名为 **Closure Register（CLR/DCREG）** 或在所有出现处写全称并禁用裸 DCR 缩写（涉及 ADR-046、ARC-001/009、ADR 索引等受控修改，需小组授权）。
2. **通知/消息四名并存**：通知投递台账（`notification_deliveries`/`notifications` 遗留表）、站内信实体（`user_notifications`）、遗留 HTTP `/api/v1/messages/*`（权限 `messages.email/sms/notification`）、AI 网关 LLM `/messages`（`internal/transport` aigateway 路由）。建议术语表固定「通知（Notification，渠道投递域）/站内信（Inbox Message）/遗留消息 API（Legacy Messages API，冻结待退）/LLM 消息（Chat Message）」。
3. **租户/organization**：代码与 API 用 organization/tenantctx 双轨（`TrustedOrganizationID`、tenant 解析），文档用「租户=organization_id」；`naming.yaml` 已裁决三层字段命名，但缺概念映射条目。
4. **状态标签粒度**：`[代码事实]` 段常混合多个子主张（典型 ARC-005:112），建议规范要求「一段一事实 + 证据提交/日期」，复合段拆子项。

### 4.4 过程件与受控件边界

- Git 跟踪的仓库根过程 md：`03-code-design-gap.md`、`P0-P1-ARCHITECTURE-DESIGN-20261222.md`、`dev-baseline-fold-design-2026-12-21.md`（及同名 `.html`）、`g3-isolation-c1-merge-review.md`。其中 P0-P1 文件头自称「非 SDLC 受控文档；不入 `docs/`，按 AGENTS §5 放工作区根并归档共享盘」——但 AGENTS §5 的原文是「不把过程报告/审计快照写入 `docs/` 根目录；过程证据写入 `.trae/documents/`」，**并未授权把过程设计件提交到 Git 仓库根**；这些文件已被跟踪并随 bundle 分发。
- `dev-baseline-fold-design-2026-12-21.md` 描述的「方案 A 开发期基线折叠（最终活动链只保留 V1 init + V2 seed，含删除/重写已应用迁移）」是**破坏性、需单独显式批准**的方案；ADR-046 DCR-01（ARC-009:88）显示 C2 折叠仍冻结于 G1–G5 清障。该文件留在仓库根容易被误读为「已批准路线」。建议小组确认其状态后移入归档目录（`docs-archive/` 只读区或 `.trae/documents/`），仓库根只保留 README/CONTRIBUTING/AGENTS/CHANGELOG/SECURITY 等正式入口。
- 仓外共享盘证据（`/home/trae/iam-launch-20261223/evidence/` 等）与 `.trae/` 证据在团队沙箱可访问，但**不在产品仓库/bundle 内**；发布归档（bundle）与证据归档必须配对（见裁决点 D-3）。

### 4.5 契约注册表内部仍有「同源多表」与「生成覆盖不到手写语义」缺口

- **状态枚举的字符串集合已被生成链覆盖，但迁移语义没有完全覆盖**：`gen_domain_constants.py` 可从 `state-machines.yaml` 生成枚举与骨架迁移，SQL CHECK 由 Schema 生成；但 `internal/platform/outbox/outbox_status.go`、`internal/domain/sessions/state_machine.go` 等手写状态机独立维护迁移表，生成器不做双向等价校验。Outbox 已出现 YAML/生成码与手写迁移边不一致（§3.5），说明「生成文件零差异」不能证明「所有运行期状态机一致」。
- **Provider 事实被拆成身份/路由表与 UI 字段表后，缺少引用完整性门禁**：`provider-kinds.yaml` 与 `provider-fields.yaml` 各自有门禁，但二者对 kind 的交集没有外键约束、覆盖矩阵或显式豁免；Go 常量、SQL CHECK、两个 YAML 与前端投影实际构成更多源。该问题目前未造成已证实故障，但新增 Provider/kind 或调整字段族时容易漂移。
- **目标型安全规格会预先引入新状态概念**：SEC-005 的票据状态机尚是 Target，不应与现行 `state-machines.yaml` 混写；但实施前必须先决定其与 `user_identities_merge`、`link_state` 的关系，并把「新 ADR → 声明 Schema/状态机 → 生成 → 契约登记 → 测试」作为强制顺序，避免安全文档先行演变成平行事实源。

---

## 5. 统一架构收敛建议

### 5.1 文档处置清单（合并 / 拆分 / 废弃 / 重写 / 归档）

| 动作 | 对象 | 理由与处置要点 | 责任角色 | 前置 |
|---|---|---|---|---|
| 重写（勘误，不改变裁决） | ARC-003:81、ARC-004:104、ARC-005:112、ARC-007:65、ARC-002:105、ARC-009:131；ADR-045:23/31/91 现状段；DES-017:649/812 及 §13.1；DBD-004:176/205/245 | 按本报告 §2.1 证据拆「已落地（带 file:line/commit）/未落地（Target 出口）」；计数删除或改引用生成字典；统一加证据 as-of | 架构负责人 + 文档工程师 + 通知域研发 | 本报告评审确认；属向后兼容文档修复，建议按 AGENTS 不变量 10 授权范围执行 |
| 小修重签 | DBD-001 front matter 1.0.3→1.0.4+；DBD-006 删重复版本表（:213-221）、§2 加 as-of 水印、修 :203 的 V34 前瞻为 V36；DBD-008 补 1.4.0 实现状态/V35/修正 :705；ARC-001/ADR-000 双基线；ARC-006 删重复行 | 元数据与现状一致性 | DBA/架构/文档工程师 | 无 |
| 拆分/瘦身 | ARC-006 `threat-model.md`：审计编年史（:169-198 等）外移至 REL/TST/`docs/security/audits/`，威胁表只留资产/DFD/STRIDE/残余风险；ARC-005 与 SEC-005/006/007 建立「控制视图（ARC）vs 规格与审计（SEC）」层级 | 消除 ARC/SEC/REL 三源重复 | 安全负责人 + 架构负责人 | 裁决点 D-7 |
| 加状态头/归档候选 | `docs/design/refactor/` DES-010～013：统一加「重构程序已结项，排期/关闭权威迁至 ADR-046；本件保留为历史过程设计」；DES-013 修复 `docs/design/README.md:81-87` 地图缺行或随归档移除导航 | 程序件与现行决策分离；修导航孤儿 | 架构负责人 | 裁决点 D-4 |
| 加历史标识 | DBD-007 接管计划、REL-003/004（如不立即重签） | 时点报告保留原貌 + 显著水印「证据截止 e62079af/2026-12-20，基线 3e27e98e 之后代码变更见 CHANGELOG/ADR-046」；**禁止回改历史版本表**，新结论以追加版本承载 | 发布负责人 | 裁决点 D-1 |
| 移出仓库根 | `P0-P1-ARCHITECTURE-DESIGN-20261222.md`、`dev-baseline-fold-design-2026-12-21.md(.html)`、`g3-isolation-c1-merge-review.md`、`03-code-design-gap.md` | 过程件归 `.trae/documents/` 或 `docs-archive/`；破坏性折叠方案需保留可追溯但不得在根目录呈现为现行路线 | 架构师 + 发布负责人 | 裁决点 D-4（折叠方案本身需单独批准） |
| 合并/建术语表 | 以 `contracts/registries/naming.yaml` 扩展 glossary 段（推荐，机器可读、可加门禁）或新增 `docs/architecture/glossary.md`（二选一，勿双建） | 统一 DCR、租户/organization、通知/站内信/遗留消息/LLM 消息、基线/as-of 等术语 | 架构负责人 + 文档工程师 | 裁决点 D-2 |
| 不建议合并 | DBD-008 不并入 DBD-004；SEC-005/006/007 不并入 ARC-005；notification-events.yaml 不并入 events.yaml | 评审提案稿/物理模型、安全规格/架构视图、事件总账/渠道目录职责不同，合并会模糊权威源 | — | — |

### 5.2 建议的单一事实源（SSOT）清单（目标态）

| 事实类型 | 唯一权威源 | 生成物/引用方 | 当前缺口 |
|---|---|---|---|
| 表/列/索引/RLS/迁移 | `contracts/schema/*.yaml`（ADR-022） | `db/postgresql`、回滚、schema_sql、数据库字典、四方言 | 无（链路最强）；文档仍手抄 165 等数字 |
| 路由/API | `internal/transport/**/routes.go` 路由声明（ADR-012） | `openapi/openapi.yaml`、前端契约 TS | 文档手抄 780/565 |
| 错误码 | `contracts/registries/errors.yaml`（ADR-042） | `internal/platform/errors`、错误注册表文档 | 通知域错误码 0 登记（子代理取证） |
| 枚举状态机 | `contracts/registries/state-machines.yaml` 为状态/迁移权威；Schema CHECK 负责合法值集合；手写状态机若保留须以 `codegen:false` 指认并接受迁移等价门禁 | `gen_domain_constants.py`、`state_generated.go`、SQL CHECK、前端联合类型 | 通知投递/绑定状态未入册；Outbox YAML/生成码与手写迁移边不一致；手写状态机无双向比对 |
| Provider kind 身份/路由 | `contracts/registries/provider-kinds.yaml`（运行时 kind 身份、subsystem、managed_via） | `internal/app/providers/kind.go`、`kind_routes.go`、`check-provider-kinds.py` | 与 `provider-fields.yaml` 的 kind 词汇缺外键/覆盖门禁；Go/SQL 枚举仍需生成或双向校验 |
| Provider UI 字段能力 | `contracts/registries/provider-fields.yaml`（family/category/sections/字段投影） | `web/src/shared/lib/provider-fields.ts`、`check-provider-fields.py` | 不应反向成为 kind 身份/路由权威；kind 引用需回链 provider-kinds |
| 事件名 | `events.yaml`（总账）+ `notification-events.yaml`（通知渠道 L1 策略，须回登总账） | `catalog_generated.go`、校验门禁 | 需术语说明分工 |
| 权限点/环境变量/SLO/DR/开放项 | `contracts/registries/{permissions,env,slo,dr,open-items}.yaml` | 对应生成文档与 `.env.example` | ARC 文档引用不全（cache/limits） |
| 有界上下文/模块边界 | **建议新增** `contracts/registries/module-contexts.yaml`（取代脚本硬编码 + 仓外 .trae 基线） | `check-module-boundaries.sh --strict`、ARC-003/ADR-039 引用 | 当前三源 |
| 架构决策 | `docs/adr/ADR-NNN-*.md`（裁决与状态） | ARC-009 仅索引/摘要 | ADR 全部未签署；ARC-009 索引行漂移 |
| 架构现状叙述 | ARC-002～008（带 as-of 与证据标签；计数用生成片段） | 导航 ARC-001 | 无时效门禁 |
| 验收/测试/发布证据 | REL/TST/SEC 审计 + 归档证据包（SHA256 清单、完整 bundle/镜像） | RTM、开放项关闭证据 | 幽灵 SHA、`.trae` 路径、证据未随 bundle 归档 |
| 文档身份/元数据 | `contracts/registries/doc-ids.yaml` + front matter | SDLC/RTM/注册表生成 | baseline 语义不统一 |

### 5.3 防漂移机制建议（按性价比排序）

1. **计数/枚举生成片段**：在 ARC/DBD/REL 文档中用类似前端注册表的 `<!-- GENERATED:table-count -->…<!-- /GENERATED -->` 标记块注入 175、V35、801/583 等，门禁校验零差异；叙述文字不得裸写计数（先消除 §2/§3 全部过期数字的复发土壤）。
2. **证据引用门禁**：新增检查——受控文档中反引号 7–40 位 SHA 必须可在指定归档镜像解析，或必须与外部证据包路径+SHA256 配对；`.trae/documents/...` 作为**可解析证据链接**（非规则性提及）时告警，白名单仅保留 AGENTS/脚本/engineering 中的路径规则说明。
3. **状态机覆盖门禁**：扫描 `contracts/schema/*.yaml` 中所有 `CHECK ... status IN (...)`，要求在 `state-machines.yaml` 有对应聚合或显式豁免登记。
4. **baseline 字段语义收口**：document-control 明确 `baseline` = 文档集冻结提交（全集统一），审计/取证提交放正文「证据基线（as-of）」段；门禁校验 front matter baseline 必须是可达 commit（当前 `e62079af` 等均可解析，成本低）。
5. **通知簇单一状态登记点**：DCR-02 + DES-017 §差距台账作为通知落地状态唯一登记处，ARC-003/004/005/007、ADR-045、DBD-004 只保留链接与一句话状态，避免六处重复改六处漏五处。
6. **注册表交叉引用与手写状态机等价门禁**：① 为 `provider-fields.yaml` 的 `kinds` 建立到 `provider-kinds.yaml` 的引用校验（允许显式 UI-only 令牌清单）；② 对 `codegen:false` 的手写状态机登记权威 Go 文件，解析其状态集合与迁移边并和 YAML/SQL CHECK 做差异报告，先以告警基线固化 Outbox 等已知差异，再逐步收敛；③ 边界门禁增加离线依赖图/基线文件与报告归档，避免 `go list` 超时或默认 report 模式 exit 0 造成「已执行」误判。

---

## 6. 四维评审意见清单

> 四维：**V1 边界与模块化**；**V2 事实一致性与单一事实源**；**V3 状态/数据流与可靠性**；**V4 治理、证据链与可演进性**。
> 等级：高（发布前应闭环或显式风险接受）/ 中（本迭代修复或登记 OPEN）/ 低（择机清理）。优先级 P0=发布阻断级文档/证据项，P1=本迭代，P2=后续迭代。

| ID | 维 | 等级 | 问题与证据（基线行号） | 影响范围 | 修改建议 | 优先级 | 责任角色 | 验证标准 |
|---|---|---|---|---|---|---|---|---|
| ARCH-V2-01 | V2 | 高 | 通知六处过期表述仍在：ADR-045:23/31/91；ARC-009:131 vs :89；ARC-003:81；ARC-005:112；DES-017:649/812；DBD-004:245 | 架构/安全/数据库/设计四套文档对同一域口径冲突，误导上线可行性判断 | 按 §2.1 分「已落地/未落地」勘误重签；计数与机制改为引用代码/契约 | P0（文档发布验收） | 架构负责人+通知域研发+文档工程师 | 旧措辞（30 秒/批量 100/无 SKIP LOCKED/尚未实施/未生成迁移等）grep 归零或仅存于带日期历史版本表；`check_sdlc_docs.py`、`check-doc-ids.py` PASS；抽 10 条断言逐条对代码复核 |
| ARCH-V2-02 | V2 | 高 | REL-003/004 v1.17.0 仍 draft/FAIL，结论冻结 12-20：acceptance-report.md:56/185；delivery-validation-report.md:54/89/118（780/565 vs 实测 801/583）；F7/F8 代码已修未复跑 | 发布验收与对外签署；读者误判当前候选质量 | 隔离 PG18+Redis 干净环境复跑 F7/F8、E2E 与覆盖，追加 1.18+ 版本；若本批不重签则加「证据截止」水印并登记 OPEN | P0 | 发布负责人+测试负责人+SRE | 新证据归档（命令/DSN 库名核对/报告 SHA256）；REL 结论四态之一且有签署位；计数由生成片段注入 |
| ARCH-V4-01 | V4 | 高 | 幽灵 SHA `8df1442` 不可解析，6 文档 16 处（threat-model:180、acceptance:185/193 等）；`.trae` 证据路径 15 个 docs 文件且入 open-items.yaml:1419 | 审计链可复验性、发布归档完整性 | 定位外部证据库并补全限定引用（仓库 URL+完整 SHA），或把证据 transcript/备份纳入归档包并改引用；建证据 SHA/路径门禁（§5.3-2） | P0 | 发布负责人+配置管理员+DBA | 归档内 `git cat-file`/文件哈希全部可验；新增门禁对基线 exit 0 或白名单豁免有据 |
| ARCH-V3-01 | V3 | 中高 | 通知投递 8 态/绑定 4 态未入 state-machines.yaml（对照 80_governance.yaml:601/855）；频控生产后端为空（wire_domains.go:159-161→publisher.go:149-150）；多副本并发/租约/死信/重放无干净 PG18 证据（DCR-02、DBD-008:703） | 状态机多源、多副本投递可靠性与限流承诺 | 补状态机注册与 CHECK 覆盖门禁；装配真实 QuotaBackend 或在文档明确「频控未生效」；补隔离环境并发/故障注入证据后再关闭 DCR-02 | P1 | 通知域研发+DBA+测试 | `check-registry-sync`/新门禁 PASS；DCR-02 关闭条件满足（并发不重投、死信/重放演练记录）；slo.yaml 补通知分组 |
| ARCH-V1-01 | V1 | 中 | 模块边界清单三源：ADR-039 散文、check-module-boundaries.sh:8-24 硬编码、仓外 .trae 基线（脚本 :4/:7）；脚本默认 report 模式恒 exit 0、无入库豁免/基线，辅助环境 `go list` 两次 >300s，传递违规实数未复核；`check-layers.sh:24` 陈旧 syncers 注释 | 边界治理的可评审性、门禁可复现性与归档可复制性 | 新增 module-contexts.yaml 作为上下文包权威，脚本读取；ADR-039 引用注册表；豁免/违规基线入库，增加离线依赖图或超时降级与报告归档；清理陈旧注释 | P1 | 架构负责人+平台工程 | `check-module-boundaries.sh --strict` 读取新源后仍 PASS；干净环境可复现门禁或使用归档报告；注册表纳入 doc/registry 门禁 |
| ARCH-V4-02 | V4 | 中 | baseline 语义混乱（6+ commit 并存；ARC-001:8 vs :73；ADR-000 正文 :30 vs FM）；46 ADR/全部受控文档 approver 空 | 文档时效判定与决策批准治理 | document-control 收口 baseline/as-of 定义；对已落地 ADR 组织集中追认或明确「代码背书+事后追认」计划 | P1 | 架构负责人+文档工程师+各 ADR owner | 门禁校验 FM baseline 可达且全集语义一致；追认记录或 OPEN 登记 |
| ARCH-V2-03 | V2 | 中 | DCR 缩写双义：ARC-009:88-97/ADR-046 的关闭登记册 vs AC:366-380/2816-2826 的 OAuth DCR；naming.yaml 未收 | 跨职能沟通、AC 检索与未来自动化追溯 | 术语表裁决（建议关闭登记册改 CLR/DCREG 或强制全称），统一替换受控文档 | P1（改名涉及受控修改，需授权） | 架构负责人+文档工程师 | 术语表条目；全仓裸 DCR 按新语义唯一；链接/RTM 门禁 PASS |
| ARCH-V4-03 | V4 | 中 | 根目录 4 份被 Git 跟踪的过程设计件（含未批准的破坏性折叠方案 dev-baseline-fold）；refactor DES-010～013 与 ADR-046 脱节且 DES-013 导航孤儿（design/README.md:81-87） | 现行路线被误读、文档导航断裂 | 过程件移出仓库根/归档；refactor 四件加结项头；补 DES-013 地图行或随归档移除 | P1 | 架构负责人+文档工程师 | `check-docs-root.py` 与 doc-ids/SDLC PASS；仓库根无未授权过程 md；导航链接 200/锚点门禁 PASS |
| ARCH-V2-04 | V2 | 中 | DBD-001 FM 1.0.3 vs 版本表 1.0.4（:4/:49）；DBD-006 重复版本表（:213-221）、:203 V34 前瞻已被占用；DBD-007 验收阈值停留 V33/165（:47/:117/:274 等）；DBD-008:705 现状过期、缺 V35 | 数据库文档时效与版本指引错误（可能误导迁移操作） | 版本回写/删重复表/加 as-of 与历史标识；前瞻版本改 V36；DBD-008 补实现状态 | P1 | DBA+文档工程师 | 版本一致性检查（可加脚本）；迁移指引与 migrate.go:236-238 一致；check-migrations.sh PASS |
| ARCH-V2-05 | V2 | 中 | ARC-006 威胁模型编年史化、重复行（:155-161）、与 :171 自定纪律相悖；ARC-005/SEC-005/006/007/DES-003/008 主题重叠且正文缺唯一源指针 | 安全文档多源、维护成本与漂移风险 | ARC-006 瘦身外移；裁决 SEC 与 ARC/DES 层级，撤权矩阵/绑定规格以 SEC 为正文权威，DES/ARC 留摘要+链接 | P1 | 安全负责人+架构负责人 | 唯一源指针检查；重复段删除；SEC/DES 双向链接门禁 PASS |
| ARCH-V2-06 | V2 | 中 | DES-017 内部计数不一致：指标表 9 个（:628-636）vs 代码 11 族；lifecycle 四组（:663）vs 注册表 5 组；:134 G-15 过期 | 设计文档与契约/代码细节漂移 | 按 metrics.go/lifecycle.yaml 重生成表格；差距台账逐条核 | P2 | 通知域研发+文档工程师 | 表格与注册表/代码一致性审查；相关生成或测试 PASS |
| ARCH-V3-02 | V3 | 中 | `/messages` 四入口并存、遗留同步直发不经台账（ARC-004:104；messages/service.go；DES-017 Q12 未裁决下线）；通知/消息术语混淆 | 渠道决策不统一、审计与幂等缺口 | 裁决遗留 Messages API 冻结/退时间表与权限处置；术语表区分四类消息 | P1 | 架构负责人+通知域研发+产品 | ADR/DES 增补裁决；路由清单与权限注册表一致；下线（如裁决）走单独 API 删除授权 |
| ARCH-V3-03 | V3 | 中 | Outbox 状态机四源且迁移边漂移：`state-machines.yaml:291-309`/`state_generated.go:52-64` 允许 `pending→dead`、`failed→pending/dead`、不允许 `processing→pending`；手写 `outbox_status.go:63-76` 允许 `processing→pending/dead/failed` 且 `failed` 无出边；SQL 仅约束值集合（V1:468） | 未来复用手写状态机时合法性判断冲突；生成门禁不能覆盖手写迁移语义；当前运行期风险未证实 | 先确认运行期实际迁移以仓储 SQL 为准；以 YAML 为权威修正 `failed` 兼容终态/迁移边，或在 YAML 显式标注兼容模型；为 `codegen:false` 手写状态机补双向差异门禁 | P1 | 架构负责人+平台工程+消息可靠性 owner | YAML/生成码/手写 Go/SQL 四者状态集合与迁移边差异为 0 或有显式兼容豁免；`go test ./internal/platform/outbox ./internal/domain/outbox` PASS |
| ARCH-V3-04 | V3 | 中 | SEC-005:51/102/145-153 绑定票据为 Target 契约，目标态 `issued → consumed / expired / revoked` 未入 state-machines.yaml，无票据表；三种建模方案未裁决 | 实施时可能形成平行身份状态机、绕过 Schema 生成链或导致二次迁移 | 下一迭代先出 ADR 裁决 link_state 扩展/独立票据状态机/组合方案，再走 Schema→生成→状态机→契约→测试；本批不把 Target 当现状缺陷 | P1（实施前） | 安全负责人+架构负责人+身份域研发 | 新 ADR 批准；状态机/Schema/迁移/前端类型/测试同变更；SEC-005 与 ADR/DES 双向链接 PASS |
| ARCH-V4-04 | V4 | 中 | CHANGELOG 大量短 SHA 在单 ref bundle 不可解析（枚举 281/350）；发布归档仅有 develop 单 ref bundle | 发布归档独立审计能力 | 归档完整镜像（含 PR refs）或提供 SHA→merge commit/PR 映射；证据包与 bundle 配对发布 | P1 | 配置管理员+发布负责人 | 干净环境仅持归档即可解析全部引用；归档校验和清单 |
| ARCH-V2-07 | V2 | 低 | ARC-002:105 手抄 165 表（实测 175）且违反 ARC-001:79 不抄表数规则；REL-004:89/118 手抄 780/565 | 数字过期复发 | 改生成片段或删除裸数字 | P1（随 ARCH-V2-01 同批） | 文档工程师 | 生成片段零差异门禁 |
| ARCH-V2-08 | V2 | 低 | openapi.yaml:4 summary「Target-state」与 :7-9「all implemented/100% alignment」语气冲突；ARC-001:85「旧 docs/architecture」自指歧义；internal/outbound 未入 ARC-003 模块表；ARC 未引用 cache/limits 注册表 | 读者理解成本、导航完整性 | 措辞修正与模块表补行；事实源表补 cache/limits | P2 | 架构负责人+文档工程师 | 评审通读；链接/锚点门禁 PASS |
| ARCH-V2-09 | V2 | 中低 | Provider kind 双注册表重叠：provider-kinds 128 项 vs provider-fields 62 个 kind 令牌、交集 53；两检查脚本互不交叉，Go/SQL 另有枚举源 | 新增/改名 Provider 时字段族、路由、CHECK 可能漂移 | 明确 provider-kinds 为身份/路由权威，provider-fields.kinds 做引用校验或维护 UI-only 豁免清单；Go 常量/CHECK 纳入生成或双向比对 | P2 | 平台工程+Provider 域研发+前端 | 交叉引用门禁 PASS；kind 新增变更同时覆盖路由、字段投影、CHECK 与文档 |
| ARCH-V2-10 | V2 | 低 | 现行 Schema 声明源 `contracts/schema/80_governance.yaml:617` 误写「ADR-041」，通知决策应为 ADR-045；历史快照中的同文可保留 | 误导后续 Schema 维护者追溯到 querykit ADR | 随通知文档勘误批次改现行声明源注释；不手改生成物与 history 快照 | P1（随 ARCH-V2-01） | 通知域研发+Schema 维护人 | `grep -R "DBD-008 定稿.*ADR-041" contracts/schema/*.yaml` 归零；`check-generated-zero-diff` 不因注释变更误报（注释不进入生成物） |
| ARCH-V4-05 | V4 | 低 | ADR-045/046 front matter upstream/downstream 为空，结构化追溯依赖正文 related | RTM 与双向闭包完整性 | 补结构化上下游（可由现有 related 转换） | P2 | 文档工程师 | `check-doc-reciprocity`/SDLC 门禁保持 PASS |
| ARCH-V1-02 | V1 | 低 | 模块化单体内部 app 域 60+，通知等域已形成 app/domain/infra/transport 完整纵切，但跨域直接引用（如 notifications 被 bootstrap/messages 共用）缺依赖方向度量基线 | 长期模块化衰减风险 | 在现有 boundary 门禁外增加 app 域间依赖矩阵快照与趋势基线（不急于拆服务） | P2 | 架构负责人+平台工程 | 依赖矩阵生成脚本与基线入库；`check-module-boundaries.sh --strict` 不退化 |

**已验证有效的控制（不列为问题，供小组建立信心）**：① ADR 041/045 与 DBD-008 编号/归属修复经 doc-ids/SDLC 门禁固化；② 声明式 Schema→V34/V35 生成链与 migrate.go 注册一致，无手改生成物；③ `check-doc-ids.py`（122 条）、`check_sdlc_docs.py`（75 份）基线实跑 PASS；④ NCI（AUTH-077～080）规划边界在 DES-003、ADR-046 与代码目录中一致保持；⑤ ADR-039 上下文边界有真实 import 图门禁与窄 UoW 落地；⑥ 通知可靠性内核（租约/fencing/死信/掩码/密钥子表/指标）与 F7/F8 修复在代码中存在；⑦ ARC-008 等文档的目标/待确认标签与 OPEN 映射总体诚实；⑧ 前端注册表等生成物零差异机制成熟。

---

## 7. 覆盖说明与未核实边界

- 已逐份提取 9 ARC + 46 ADR + 8 DBD + 18 DES 的元数据并通读关键文件全文/重点段；contracts 29 个注册表与 14 个 schema 顶层文件做了结构盘点与定点核验；`internal/` 重点抽查通知域、Outbox/Provider 契约、bootstrap 装配、边界/分层脚本、F7/F8 修复。
- 三个只读取证子代理分别参与 ARC、DES/DBD、ADR/契约/代码边界扫描；其新增条目凡未被主审亲验行号者，本报告已用「子代理取证」标注（如 threat-model 重复行 :155-161、DES-008:260-262、lifecycle 分组数、ARC 版本表行序、边界门禁 `go list` 超时）。Outbox 迁移差异、Provider 交集计数、`80_governance.yaml:617` 错误指针、SEC-005 目标状态机已由主审回读文件或运行只读 Python 复核。
- **未执行**：主审未运行 `go build/vet/test`、真实 PostgreSQL/MySQL/Redis 重放、前端门禁、浏览器 E2E、备份恢复与 race/扫描器；辅助代理实跑的 shell/python 只读门禁结果已在文中标注。本报告运行期结论以静态代码事实、门禁输出和 DCR/REL 既有未关闭项为准。
- 全部行号基于 `/home/trae/iam-launch-20261224/work/guliangiam` @3e27e98e；该检出为评审临时克隆，交付物以本报告与共享盘副本为准，克隆可在评审后清理。

---

## 8. 需跨职能小组共同确认的架构裁决点

1. **D-1 时点报告 vs 活文档策略**：REL-003/004、TST-004、ARC-006 审计编年史、DBD-006/007 快照是否统一采用「冻结时点 + 追加版本 + 显著 as-of 水印」，禁止回写历史；以及 front matter `baseline` 与正文证据基线的语义定义和门禁化。需发布负责人、测试、DBA、架构共同确认。
2. **D-2 DCR 命名裁决**：Decision Closure Register 是否改名为 CLR/DCREG 以消除与 OAuth DCR（RFC 7591/7592，AC-TOKEN-013、AC-APP-002）的同缩写冲突；改名涉及 ADR-046、ARC-001/009、AC 与 RTM，属受控文档修改，需明确授权与门禁回归。
3. **D-3 证据链归档口径**：幽灵 SHA `8df1442` 的来源认定（外部 DB 复验工作区？）与勘误责任；`.trae/documents/`、共享盘证据与发布 bundle 的配对归档方案（完整 mirror bundle 或证据包 + SHA256 清单）；OPEN-API-126 等已关闭项证据是否允许保留仓外指针。需配置管理员/发布/DBA/安全确认。
4. **D-4 过程件与 Plan A 折叠方案去向**：根目录 4 份跟踪过程 md 与 refactor DES-010～013 的归档/结项方式；**`dev-baseline-fold-design-2026-12-21.md` 的破坏性迁移折叠（只留 V1 init + V2 seed）是否仍是批准路线**——ADR-046 DCR-01 显示 C2 冻结中，需产品/架构/DBA 明确其状态，避免被下一棒误执行。
5. **D-5 通知域状态口径与关闭证据**：确认 ADR-045（Target/draft）、DES-017、DBD-008（in_review）与已落地代码的关系表述范式（机制 Current + 出口 Target 的分段状态）；明确 DCR-02 关闭所需的干净 PG18 多副本并发、租约回收/fencing、死信/重放、频控后端装配、IM 两段式验证的环境、责任角色与时间窗；确认遗留 `/api/v1/messages/*` 的冻结/退时间表（Q12）。
6. **D-6 状态机与契约覆盖强制级别**：通知投递/绑定枚举补登记的责任与版本；SEC-005 绑定票据三方案（扩展 `link_state`／独立票据状态机／组合模型）的 ADR 裁决顺序；Outbox `failed` 应以 YAML 迁移模型为准还是明确保留为手写兼容终态；「Schema CHECK 状态列必须在 state-machines.yaml 入册（或显式豁免）」以及 YAML↔手写 Go 迁移边等价检查是否升级为 CI 门禁。
7. **D-7 安全文档簇权威层级**：SEC-005/006/007 与 ARC-005/006、DES-003/008、`docs/security/audits/` 的分工（建议：ARC=架构风险视图、DES=设计、SEC=控制规格/专项矩阵与审计、REL/TST=执行证据），以及撤权传播矩阵、绑定状态机的唯一正文源与双向引用要求。
8. **D-8 SSOT 收敛与生成片段授权**：是否批准新增 `module-contexts.yaml`、术语表扩展 `naming.yaml`、文档计数生成片段及对应门禁（涉及注册表/生成器/脚本变更，按 AGENTS 需走契约登记与生成链）。
9. **D-9 发布基线与验收基线关系**：本次架构评审基线为 develop@3e27e98e（push-final.bundle），而 REL-003/004 冻结于 `e62079af`、DCR-08 指向 `1a8d1d94`；需发布负责人确认发布候选到底以哪个 commit 为准、3e27e98e 之后是否还允许文档/代码混线，以及 F7/F8 在干净环境复跑与 REL 重签的截止时间。

---

## 9. 本维度结论

**技术架构可行性维度结论：有条件通过（Conditional Pass）。**

架构的**结构与代码可行性成立**：模块化单体边界（ADR-039）、声明式 Schema/迁移生成链（ADR-022）、OpenAPI/注册表生成体系（ADR-012/042）、分层与模块边界可执行门禁、Outbox/幂等/租约等可靠性模式，以及通知域在基线中已经落地的投递内核，构成可演进、可测试、可审计的工程底座；未发现需要推翻重来的架构级缺陷，也未发现 NCI 等越界落地。

但**文档与证据的可行性不满足当前发布签署要求**：前序审计的通知域六处漂移全部未修，REL-003/004 与证据链（幽灵 SHA、仓外路径）处于未重签/不可独立复验状态，ADR 全员未批准、基线语义失控、DCR 术语撞车、状态机/Provider/模块边界 SSOT 存在缺口；深查还发现 Outbox 手写状态机与 YAML/生成码的迁移语义不一致。上述问题不改变代码架构方向，也未证实为运行期线上故障，但会使跨职能评审、发布验收与后续运维基于互相冲突的事实。建议将 §6 中 ARCH-V2-01/02、ARCH-V4-01 作为**本维度发布前必须闭环或由责任人书面风险接受**的三项 P0；ARCH-V3-03 应在本迭代完成语义核对并登记兼容/收敛方案，其余按 P1/P2 纳入收敛计划；§8 的九个裁决点需小组（架构、安全、DBA、测试、发布、产品）共同确认后，由统一架构收敛改动批次执行，本评审不直接修改任何代码或受控文档。
