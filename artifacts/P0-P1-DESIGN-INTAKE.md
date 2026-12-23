# P0/P1 设计 Intake —— Casdoor 对标后续（开箱体验 + 已裁决设计收尾 + 成体系能力）

| 元数据 | 值 |
|---|---|
| 文档性质 | 设计 intake / 交接台账（**非受控 SDLC 文档**；本轮只做只读分析与方案清单，不改受控文档、不写产品代码） |
| 编制角色 | 产品原型师（Team Agent：`agv2_ed8fcf5be45060b3f2abcf8dd5531d67d511935f`） |
| 日期 | 2026-12-22 |
| 上游输入 | `casdoor-product-benchmark.md`（481 行 / 109158 B / sha256 `b299716e3651fbbf5ac7291e124a611d8d00679e0b884aa128e438509c3eb641`，下称"对标报告"） |
| 工作区快照 | guliangiam 本地分支 `trae/agent-655b549da79444b6`，HEAD `378c0b8 feat: update workspace`，**浅快照**（`.git/shallow` 仅含 `378c0b8`、`43f4ec2`），工作树干净 |
| 远端事实（L1，仅 ls-remote） | `origin/main = 43f4ec22900492abec31455e498849c7cb5909a0`；`origin/develop = 1a8d1d948ed8282809cdfba775ed89e681b80424`；两对象在本地浅快照中 `cat-file` 缺失，**与本地 HEAD 的拓扑/包含关系未验证** |
| Casdoor 只读基线 | 前轮记录 HEAD `78b8370`（本轮未复查；引用以对标报告 §8.1 证据为准） |
| 共享交接目录 | `/trae/shared/agv2_ed8fcf5be45060b3f2abcf8dd5531d67d511935f/casdoor-design/` |
| 下游接收人 | 架构师（评审与 ADR/DBD 增量裁决）、文档工程师（受控文档更新与生成物重生成）、全栈/测试工程师（切片实施与门禁） |

> 引用约定：仓库内路径一律为相对路径（如 `docs/adr/ADR-019-distributed-rate-limit.md`）；跨 Agent 的共享盘输入用 `/trae/shared/...` 绝对路径。本文不使用 `computer://`、`file://` 链接。

## 0. 证据分级、编号命名空间与纪律声明

### 0.1 证据分级（本文所有结论按此标注）

- **L1 代码/命令事实**：本轮在本地工作区直读文件、`git`/`ls`/`sha256sum` 等可复现命令得到。
- **L2 契约/注册表事实**：`contracts/schema/*.yaml`、`contracts/registries/*.yaml`、路由声明、生成注册表。
- **L3 受控文档事实**：`docs/` 下带 SDLC 身份的 ADR/DES/DBD/AC 等（**文档状态不等于实现状态**）。
- **L4 交接材料事实**：共享盘其他 Agent 的评审/设计/报告（只读输入，未经本轮独立复验）。
- **L5 未验证**：远端提交内容、真实 PG/Redis/GHA 运行证据、外部仓库 `ee/` 许可等；**不得当作已关闭/已验收**。

### 0.2 三套以上"F/G 编号"并存，严禁混用

本议题存在多套同名编号，Decision Closure Register（§2）已分别加命名空间：

1. **Phase 0 折叠准入门**：`G1–G5`（架构评审 v1.1 的 C2 结构重基线硬门）与缺陷 `F1`（=评审 F-01，scopeauthorizer 测试清理）、`F2`（DSAR 集成测试时钟），以及评审 v1.0 遗留 `F-03/F-04/F-06`（F-02 已改编号 F-06）。
2. **发布验收编号**：`docs/release/acceptance-report.md` 的 `F1–F8`（其中 F7/F8 在 1.15.0 仍 open；远端 develop 提交信息声称"P0 F7/F8/F1/F2 修复"，**L5 未验证**）。
3. **数据库接管计划编号**：`docs/database/db-takeover-plan.md` 的 `G1–G15`（如 G2 命名漂移 OPEN-API-122、G5 枚举 CHECK、G7 querykit 等）。
4. **文档评审门禁编号**：`docs/design/refactor/doc-review-plan.md` 第 320–378 行的文档门禁 `G1–G8`（文档治理用，与上面的工程门不是一回事）。

### 0.3 本轮不做的事（边界）

- 不修改 `docs/`、`contracts/`、`db/`、`internal/`、`web/` 任何受控/产品文件；不编辑生成物；不执行 `git add/commit/push`。
- 不扫描、探测 Casdoor 或任何 Casdoor 托管服务的漏洞（遵守 `/workspace/casdoor-2m5b6xeh/AGENTS.md` 最高优先级规则；Casdoor 仅作只读产品对标）。
- 不把规划、远端提交信息或历史报告表述为"已验收/已关闭"。开放项关闭仍须满足 `contracts/registries/open-items.yaml` 的 `close_condition` 与 AGENTS 不变量 9。
- 种子纪律、Schema 声明层纪律、租户可信、凭据脱敏、分层/模块边界等 AGENTS 不变量在本文所有建议中持续有效；凡触线项均显式标注"需单独批准/走正式裁决"。

---

## 1. P0 开箱体验批次（6 张可交付卡片）

> 范围来源：对标报告 §2 的 3 个"必须吸收"（D07/H01/I01）、跨切面 A4、§4 P0 清单与"与安全清障的关系"。卡片按"用户问题 → 目标结果 → 交互流程 → 验收标准 → 依赖 → 优先级/工作量"组织，可直接拆 issue。
>
> **与 Plan A 折叠的总协调（先读 §2 DCR-01）**：P0-1 的演示数据挂载、P0-4 的任何字段/注册表增量、P0-5 的新渠道/新事件/新表，凡涉及 `contracts/schema/`、`db/`、`contracts/registries/` 的变更，必须与折叠 C1–C5 切分协调：**归档提交 C1 可并行；结构重基线 C2 在 G1–G5 全绿前冻结，Schema 变更要么排在 C2 之后，要么经架构师/DBA 显式纳入重基线声明并重新生成全套迁移**。纯前端、文案、compose profile、文档与测试修复可先行。

### P0-1 评估者一键演示 profile + 合成演示租户/数据集（H01 + H13）

| 项 | 内容 |
|---|---|
| 用户问题 | 评估者/新开发 clone 后需自行准备 PostgreSQL/Redis、理解 `-migrate`/`-seed` 开关、空库裸启动 fail-fast，首次成功路径长；种子只覆盖内置管理员与最小目录，缺少"能点完一个真实 IAM 场景"的演示租户与业务数据（对标报告 H01/H13，L4；现有开关行为 L1 见 AGENTS §4.3） |
| 目标结果 | 一条命令（如 `docker compose --profile demo up` 或 `make demo`）在隔离本地环境拉起 PG18+Redis8+后端+前端，**显式**打开迁移与合成演示数据，启动日志输出可点击地址、演示账号与引导；与生产默认安全契约（默认不迁移/不种子、哨兵口令生产 fail-fast）完全不冲突 |
| 交互流程 | ① 评估者执行一条命令 → ② 容器内以非 superuser 迁移角色完成迁移、导入**显式批准的**演示数据集 → ③ 终端与登录页展示演示租户（如 `demo`）、管理员/普通用户两套合成账号（明显占位域名与口令，禁止真实个人信息）→ ④ 登录后进入 P0-2 引导 → ⑤ 提供 `make demo-reset`（仅本地 compose 卷，`ALLOW_SCHEMA_RESET=1` 显式确认）与一键清理 |
| 验收标准 | (a) 全新机器无外部依赖一次成功，启动日志含数据库名/开关来源/迁移与种子结果；(b) 演示数据全部合成、幂等、可重复 replay 两次不报错（参照 `scripts/dev/validate_schema_replay.sh`）；(c) 不新增种子版本、不修改不可变的 data-enrich V2（AGENTS 不变量 6）；(d) 生产配置路径下哨兵口令仍 fail-fast，demo 开关在 `APP_ENV=production` 不可用；(e) 四场景启动回归（空库拒绝/已初始化跳过/仅迁移/迁移+种子）仍 PASS；(f) 演示账号、口令不进入前端构建产物与截图外的公开文档？——允许出现在**本地演示文档与启动横幅**，但不得写入生产日志/API 响应（不变量 5） |
| 数据方案分叉（需裁决，二选一，**本轮不替架构师决定**） | **方案甲（推荐先评估）**：不新增种子版本，演示数据以独立的 `deploy/demo/`（或 `db/demo/`）**可选数据集**形式由 demo profile 显式加载，与正式种子链物理分离，需 DBA/文档工程师确认不违反"种子数据链只改 V1"的字面契约——这属于新挂载机制，需正式裁决并同步 AGENTS/文档；**方案乙**：扩展 `db/seeds/V1__guliangiam_seed_init.sql` 的演示覆盖面（仍在唯一允许编辑的种子文件内，改完跑 `sync-seed-mirror.sh` 与隔离库重放），但会让所有 `-seed` 环境都获得演示数据，需评估对测试与客户初始化的污染。H13 的"覆盖面"思路（组织/应用/用户/Provider/角色组/示例审计事件等最小闭环）两种方案都适用 |
| 依赖 | DCR-01 折叠排期（若涉 Schema）；DCR-03 通知表 V34 是否随折叠重基线处理需 DBA 明确（见 §2 DCR-02）；compose 现状 `docker-compose.yml` 的 backend/data、postgres、redis、app、app-dev 服务（L3 对标报告 H01） |
| 优先级/工作量 | **P0** / M（compose+启动编排 S-M；演示数据集设计与重放验证 M；裁决与文档 M） |

### P0-2 首次登录引导与控制台任务式 Tour（含空控制台）

| 项 | 内容 |
|---|---|
| 用户问题 | 首次登录的平台/租户管理员面对 68 个页面目录、约 941 条路由（对标报告口径，L4），不知道"先配什么"；现有系统缺少基于角色的首次任务路径与进度反馈 |
| 目标结果 | 首次登录（或空租户）出现可跳过的任务清单/Tour：改密（种子管理员 `need_update_password=true` 已强制）→ 创建/确认租户 → 配置身份源/Provider（衔接 P0-4）→ 配置登录注册策略 → 邀请首个成员 → 发送一封测试通知；每步可深链到对应真实表单，完成态由后端真实数据判定（不是纯前端假进度） |
| 交互流程 | 登录 → 强制改密（已有）→ 引导浮层/清单卡（可"稍后"，在顶栏保留入口）→ 每步：说明为什么需要、预计耗时、跳转目标、完成判定 → 全部完成或手动关闭后不再自动弹出；租户管理员与普通成员看到不同清单（成员侧引导完成个人资料/绑定 MFA/Passkey，衔接 E02/A26） |
| 验收标准 | (a) 进度判定基于真实资源存在性（组织/Provider/成员/策略/通知通道），刷新与换浏览器后状态一致；(b) 不新增无治理的用户偏好键——如需"tour dismissed"状态，复用既有用户偏好/UI 状态存储并在 `contracts/schema`/注册表登记（走 Schema 流），或先以 `localStorage` 实现并在文档标明"非跨端"；(c) 全部文案走 i18n 键与 `check-i18n-keys.py`，zh-CN/zh-TW/en 人工打磨，其余语言生成回退（衔接 G09）；(d) 无权限的步骤不展示或显示申请入口，不制造 403 死路；(e) 键盘可达、可关闭、`prefers-reduced-motion` 友好；(f) 前端门禁全绿（typecheck/lint/format/test/build、`check-ui-wiring.py`、`check-form-detail-patterns.py --strict`） |
| 依赖 | P0-1 的演示租户（引导的最佳载体）；P0-3 空态组件；DES-015 品牌/登录页与 DES-016 Provider 入口；现有控制台 IA 与菜单注册表（`web/src/pages/`、`contracts/registries/surfaces.yaml`） |
| 优先级/工作量 | **P0** / M（Tour 框架与 6–8 步内容；若需后端引导状态字段则 +S 且走 Schema 流） |

### P0-3 空态 / 加载态 / 错误三段文案专项（对标 A4，跨切面）

| 项 | 内容 |
|---|---|
| 用户问题 | 错误注册表与 `route.WriteError` 契约完善（L2/L3），但"错误码 → 用户能懂的发生了什么 → 下一步动作（自助/联系管理员/重试）"的映射未系统验收；列表/详情/表单空态样式与入口不统一；加载态与报错态偶有空白/永远 spinner |
| 目标结果 | ① 统一 `<StateView>`（empty/loading/error/forbidden/conflict）组件族与列表空态规范（主按钮=创建/引导/文档）；② Top 错误码三段文案清单（发生了什么/用户可做什么/是否需管理员，保留错误码与 trace/request id 可复制，**不为友好吞掉错误码**）；③ 错误文案与 i18n 门禁、help 描述源联动 |
| 交互流程 | 审计现有全部列表页/详情页/表单的三态（可复用 `.trae/documents/` 最新交互清单与 `audit_frontend_interactions.py`，若沙箱中该清单已随 `/workspace` 重建丢失，则以脚本重跑结果为准，L5）→ 建立错误码 Top 清单（从 `docs/generated/errors-registry.md` 与 `contracts/registries/errors.yaml` 生成，不手抄数值）→ 产品写 zh-CN 文案与动作映射 → 文档工程师入 i18n/help 源并生成 → 逐页替换裸文本/空白 |
| 验收标准 | (a) 所有列表页有空态且空态动作与该页权限一致（无创建权限时显示"联系管理员/查看文档"而非按钮 403）；(b) Top N 错误码（建议先覆盖登录/注册/MFA/Provider 测试/邀请/DSAR/限流 429 各场景）三语文案齐备，含 429 限流的等待与重试指引（衔接 ADR-019）；(c) 错误详情仍展示 code + request_id/trace_id 且可复制；(d) 无 TODO/TBD/"待补充"残留文案（AGENTS §4.2-10）；(e) `check-i18n-keys.py`、help 生成零差异、目标组件测试与 E2E 拒绝路径通过；(f) 不改变任何错误码、HTTP 状态与 `WriteError` 响应契约（纯表现层 + 文案） |
| 依赖 | 错误注册表生成物；i18n 四命名空间现状（en 约 1174 键，L4）；P0-2 Tour 复用同一空态组件 |
| 优先级/工作量 | **P0** / M（审计 S、组件 M、Top 文案 M、逐页替换 M-L 可分批） |

### P0-4 Provider 统一入口收尾 + 测试连接分级（D07 + D09，DES-016）

| 项 | 内容 |
|---|---|
| 用户问题 | DES-016 七分区统一入口（basic/credentials/dynamic/policy/user-mapping/auth-switches/test）与 `provider-fields.yaml` 字段驱动已落地（`a4b78f1`，L3；`provider-kinds.yaml` 128 kind 约 123 routable，L2/L4），但文档状态仍为 **v1.0.4 draft、approver: null**；128 kind 的字段渲染完整度、测试连接覆盖与错误归因分级未逐项验证（L5）；管理员配置社交/短信/邮件/验证码 Provider 时保存前不知道凭据/网络是否可用，失败后只得到模糊报错 |
| 目标结果 | ① DES-016 经评审批准（或出 v1.1 修订），入口/分区/权限键（ADR-037、ADR-043）与现状零差异；② 统一"测试连接"结果分级：**参数校验失败（字段级，不发请求）/ 网络不可达或超时 / 对端认证失败（401/403 类）/ 权限或资源不存在 / 限流 / 成功**，每级给可读原因与修复建议；③ 测试全程不回显明文 secret（只显示 Set/Masked 与本次填写值的临时态），测试动作写审计；④ SSRF 防护：出站目标校验（拒绝链路本地/元数据地址按安全裁决）、超时、重定向策略、并发与频控 |
| 交互流程 | 选择 kind（统一目录+分类+搜索）→ 七分区表单按 `provider-fields.yaml` 渲染 → 保存前前端+后端字段校验（DES-016 §8.5 已规定未注册 type 422 带 `field/value/allowed`）→ "测试连接"可在未保存时用临时凭据发起（或保存后测试，**方案需架构/安全裁决**：未保存测试不落审计主体？需定义请求级审计与不入库保证）→ 分级结果面板（错误码、对端状态、request_id、修复建议、文档链接）→ 保存 → 列表/详情状态可见 |
| 验收标准 | (a) 每种 routable kind 至少有渲染快照/契约测试覆盖字段闭集；不支持测试的 kind 显式标注"仅保存校验"而非假按钮；(b) 测试连接 API 进路由/权限/错误/OpenAPI 注册表并生成，错误经统一错误契约；(c) 安全用例：SSRF 地址拒绝、超时不挂起、响应与日志不含密钥、跨租户不可测他租户 Provider（可信租户+仓储过滤）；(d) 审计含 actor/ip/ua/request_id/trace_id 与结果分级，不含凭据；(e) 前端 `check-ui-wiring.py`、`check-form-detail-patterns.py --strict`、`gen_frontend_registry.py --check` 全绿；(f) DES-016 状态/版本/验收人在 DCR-05 闭环，文档与实现差异清零或登记 open-item |
| 依赖 | DES-016 评审；ADR-037/043；P0-3 错误文案分级；如新增测试结果存储/频控键则涉 Schema/注册表，与 DCR-01 折叠协调 |
| 优先级/工作量 | **P0** / M（kind 完整度核对 M；测试连接后端适配器按渠道数量递增，建议先覆盖邮件/SMS/通用 OIDC/OAuth 社交/HTTP Webhook；安全评审 M） |

### P0-5 通知高频外发渠道：通用 Webhook + Slack + Microsoft Teams（I01）

| 项 | 内容 |
|---|---|
| 用户问题 | 现有渠道闭集 8 种（inapp/email/sms/wechat_official/wecom_app/dingtalk/lark/qq，L2 `internal/domain/notifications/channel.go`），缺少海外/运维场景最常用的通用 HTTP Webhook、Slack、Teams；客户无法把安全事件、审批、DSAR、Webhook 投递失败等通知推进自己的 IM/SOAR |
| 目标结果 | 在 DES-017 渠道 SPI 与四层策略（L1 事件默认/L2 租户覆盖/L3 用户偏好/L4 必达）内新增三个渠道适配器，**不新建单层发送函数**；通用 Webhook 支持 URL、签名密钥、事件选择、自定义模板、重试与投递记录；Slack/Teams 走官方 Incoming Webhook/应用凭据的最小可用形态（具体能力边界以评审为准） |
| 交互流程 | 管理面"通知 Provider"新建 → 选 Webhook/Slack/Teams → 凭据分区（URL/token 加密、Set/Masked、测试发送，复用 P0-4 分级心智）→ 订阅事件选择（`contracts/registries/events.yaml` 与 `notification-events.yaml` 目录）→ 策略编排与必达标记 → 模板渲染与预览（DES-017 §5）→ 投递台账可查状态/尝试/下次重试/死信，支持手动重放（DES-017 §7/§15.1） |
| 验收标准 | (a) 新渠道进 `channel.go` 闭集/`provider-kinds.yaml`/权限/事件/错误注册表与生成文档，`check-registry-sync.py --strict`、OpenAPI 契约门禁通过；(b) 签名算法、时间戳防重放、密钥轮换与脱敏测试哨兵齐备；(c) 复用 claim/lease/backoff/dead/replay/幂等键语义——**注意**：DES-017 一期这些投递可靠性能力在文档中为目标态（L3，§17 明确"所有条目当前均为目标验收、未执行"），需先核实代码落地度（DCR-02），若台账/租约尚未落地，本卡片要么先做最小可靠投递并补齐 AC-NOTIF-003/004 测试，要么显式排在通知一期收尾之后；(d) SSRF/超时/响应大小限制；(e) 频控三维与必达语义不被新渠道绕过；(f) 前端通知 Provider/策略/模板/台账页面门禁与 i18n 全绿；(g) 不把 DES-017 §10 的第三方 IM 两段式绑定（二期）提前混入——Slack/Teams 工作区入站 Webhook 属于管理面 Provider，不是用户个人 IM 绑定，两者边界需在 DES 增补节写清 |
| 依赖 | DCR-02（DES-017/ADR-045/DBD-008 状态与 V34 表迁移排期，受 DCR-01 折叠影响）；P0-4 测试连接组件；可能的 `notification_deliveries` 等新表（DBD-008 v1.3.0 待评审，L3/L4） |
| 优先级/工作量 | **P0**（对标报告 I01 为"必须吸收"）/ M（每渠道 S-M；若投递台账一期未完成，整体升 L） |

### P0-6 发布证据与安全清障跟踪卡（不是新功能，是 P0 批次的放行前提）

| 项 | 内容 |
|---|---|
| 用户问题/背景 | 对标与文档评审期间发现若干"代码存在但证据不足/测试确定性红/远端声称已修但本地浅快照无法证实"的事项；若不先清账，P0 功能批次会建在未验证的基线之上 |
| 目标结果 | 形成可归档的证据链，使折叠 C2（DCR-01）与后续 P0/P1 开发有绿色基线；**本卡片只做修复与取证，不扩大范围** |
| 条目 | ① **G1/F1**：scopeauthorizer 集成测试清理用 `TRUNCATE … CASCADE`，canary 以无 TRUNCATE 权限的非超级用户运行会 fatal；修法为独立 test-only PR：有序 DELETE 或 owner DSN 清理池 + app-DSN 定向实跑留证，**不得 GRANT TRUNCATE、不得改权限 DDL/Schema**。② **G2/F2**：`TestACPRIV001_DSARLifecyclePostgres` 使用真实时钟且同循环立即推进 fulfilled，与 7 天冷静期（`CoolingWindow = 7*24*time.Hour`，`internal/domain/privacy/dsar.go`）冲突，干净库确定性红；修法注入 fake/mutable clock，保留冷静期内 409 负向断言，时钟推进 `CoolingWindow + ε` 后断言 Fulfilled；不得改弱窗口/生产语义、不得真 sleep。③ **G3**：全新隔离 PG18（迁移+种子）+ Redis8 干净环境 RC=0，先定向包后全量。④ **G4**：归档 `-tags=integration -count=1 -p=1 -timeout=1800s ./...` 完整日志与包/用例 pass/fail/skip 汇总，必需 AC 不得 SKIP 充数，FAIL 须修复或有书面批准的 known-red（不得静默调高 `known-red.yaml`）。⑤ **G5**：GHA 证据：required `PostgreSQL Integration Suite` run、`integration-canary.yml` dispatch/schedule run、分支保护 required check 设置证据（旧 F-05）。⑥ **发布 F7/F8 核实**：`GET /api/v1/privacy/consents` 500、12 个不存在 UUID 返回 500（应 404）、`actions/{id}/versions` 400/404 契约不统一——远端 develop `1a8d1d94` 提交信息声称"P0 F7/F8/F1/F2 修复"（L5），需 fetch 远端、比对提交、在干净环境复验后再决定关闭 `docs/release/acceptance-report.md` 与 open-items 对应条目。⑦ **DSAR E2E 走查证据**（对标报告 P0-6）：申请-受理-7 天冷却-导出/擦除评审-完成全链隔离环境证据回填。⑧ **ADR-019 限流开放项**：多实例一致性、断连演练、阈值校准、告警调优仍 open（DCR-03），P0-3/P0-5 的 429 与重试文案依赖其语义稳定 |
| 验收标准 | 每项有命令、日志路径（建议归档到共享盘与后续受控测试报告目录；过程材料不写入 `docs/` 根，AGENTS §5）、责任人与复验日期；所有"已修复"必须在本地可验证的提交/测试证据或可访问的 GHA URL 基础上记录，远端不可达则保持 open 并注明阻塞原因 |
| 依赖 | 隔离 PG18/Redis8 环境与非 superuser DSN 角色（`APP_DATABASE_URL`/`MIGRATION_DATABASE_URL`/角色变量，AGENTS §6）；G5 需仓库管理员的分支保护设置权限 |
| 优先级/工作量 | **P0**（G1/G2 为 C2 硬门；F7/F8 核实为 P0 缺陷）/ G1 S、G2 S-M、G3/G4/G5 M（环境与取证）、F7/F8 核实 S-M |

---

## 2. Decision Closure Register（已裁决/待收尾设计闭环登记册）

> 目的：把"已经做过裁决或已有正式草案、但实现/文档/证据尚未闭环"的事项逐项映射到**现有文档 ID、当前状态证据、真实缺口、待更新章节/生成物、验收人**。状态只按 L1–L5 证据填写；**所有 draft/approver:null/目标态/远端声称均不得登记为已关闭**。
>
> 角色命名沿用 `docs/design/refactor/doc-review-plan.md` 的评审分工：架构负责人、DBA/数据库评审、测试负责人、前端负责人、后端负责人、安全负责人、文档工程师、SRE/运维、产品（本 intake 编制角色）。具体人名以团队安排为准，本文不编造姓名。

### 2.1 登记总表

| DCR | 事项 | 权威文档/ID（当前状态） | 闭环判定要点 | 当前结论（证据级） | 主验收人 |
|---|---|---|---|---|---|
| DCR-01 | Plan A 开发期基线折叠（C1–C5，G1–G5 门） | ADR-022；折叠设计 `GL-IAM-REVIEW-FOLD-DESIGN-20261221 v1.1`（待评审裁决只读设计，L4）；Phase0 架构评审 v1.1 **Conditional Pass**（L4）；DBA 材料目录（L4） | G1–G5 全绿；C1 归档先于活动文件移动；折叠后活动集恰为 structure:V1 + data:V2；零差异与重放证据；标签与归档清单 | **未关闭**：C2 被 G1–G5 冻结；本轮未执行折叠（L1 工作树干净、无归档目录改动） | 架构负责人 + DBA + 测试负责人 |
| DCR-02 | 通知一期：渠道编排/模板/租约投递/频控/保留 | DES-017 `GL-IAM-DES-017 v1.0.4` **draft / approver:null**；ADR 文件 `docs/adr/ADR-045-…md` 内 doc_id **GL-IAM-ADR-041 v1.0.1 draft**（`doc-ids.yaml` 显式映射 041→该文件名；注册表无 GL-IAM-ADR-045 ID）；DBD-008 `GL-IAM-DBD-008 v1.3.0` **待评审**（通知模型，**非折叠文档**） | AC-NOTIF-001…008 有真实测试证据；V34 表迁移与折叠排期协调；DES/ADR 批准并升版；注册表/生成物同步 | **未关闭（Target 态）**：领域代码与 8 渠道闭集已存在（L1），但事件键/模板版本/租约/死信/频控/指标在 ADR-041 自述未落地，§17 明确 AC"均为目标验收、未执行"（L3） | 架构负责人 + 后端负责人 + DBA + 测试负责人 |
| DCR-03 | ADR-019 分布式限流与 Redis 故障语义 | `docs/adr/ADR-019-distributed-rate-limit.md` `GL-IAM-ADR-019 v1.1.0 draft`；`contracts/registries/env.yaml:414` 已登记 `RATE_LIMIT_REDIS_FAILURE_MODE` | 多实例一致性验证、Redis 断连演练、阈值校准、告警调优；draft 批准 | **部分裁决已落地、开放项未关闭**（L3+L2）：Redis+Lua、装配级本地回退、故障语义（readyz 200+degraded、业务 fail-close 429、启动不 fail-fast）已成文且环境变量已登记；Target/open 项仍在 | 架构负责人 + SRE + 测试负责人 |
| DCR-04 | Phase 0 缺陷 F1/F2 与准入门 G1–G5 | 评审 v1.1（L4）；F1=`F-01` scopeauthorizer 测试清理；F2=DSAR 测试时钟（评审新增 P0）；G3 干净环境、G4 全量证据、G5 GHA+分支保护 | 独立 test-only PR 修 F1/F2；干净 PG18+Redis8 全量 RC=0；日志/GHA/设置证据归档 | **未关闭（L4，本轮未复跑）**；注意与发布 F1–F8、db-takeover G1–G15、文档门禁 G1–G8 是不同命名空间（§0.2） | 测试负责人 + 后端负责人 + 仓库管理员 |
| DCR-05 | Provider 统一入口收尾与测试连接分级 | DES-016 `GL-IAM-DES-016 v1.0.4` **draft / approver:null**；ADR-037（注册表边界）、ADR-043（字段能力与权限键）；`provider-fields.yaml`（`a4b78f1` 落地，L3）、`provider-kinds.yaml` 128 kind（L2） | DES-016 批准；128 kind 渲染/字段闭集核对；测试连接分级与安全用例（SSRF/脱敏/审计）；OpenAPI/权限/错误登记 | **未完全关闭**：统一入口与字段注册表已落地（L2/L3），测试连接覆盖与错误分级未逐项验证（L5） | 产品 + 前端/后端负责人 + 安全负责人 |
| DCR-06 | 登录/注册品牌化与匿名登录配置投影 | DES-015 `GL-IAM-DES-015 v1.3.3`；ADR-044（品牌净化/CSP/对比度）；代码事实：匿名投影 `GET /api/v1/applications/by-client-id/{clientId}`（`internal/transport/http/api/v1/applications/chi.go:155`，L1） | DES-015 批准状态核对；`GET /applications/{id}/login-config`+ETag 是否实现核实；暗色 logo/favicon/多背景轮播等细项（D11）走 Schema 流；注入面 CSP 评审 | **部分落地**：`app_form_config` 18 列与 UiCustomization/LoginPreviewPanel 存在（L4 对标报告，需本轮复核）；login-config 聚合端点**未证实存在（L5）**，现有匿名投影为 by-client-id/by-slug 且有脱敏哨兵测试 | 前端负责人 + 安全负责人 + 架构负责人 |
| DCR-07 | 账号中心 IA 与字段级策略产品化 | DES-014 `GL-IAM-DES-014 v1.1.1`；`web/src/pages/account/` 10 分区（L1/L3）；自助 `PATCH /api/v1/auth/profile` 支持 title/affiliation 折叠字段（`internal/app/users/update_self_profile.go`，L1） | §12.2 字段策略端点/控制台编排（E02）裁决与实现；A26/E07 绑定自助与最后登录方式保护；A23/E06 会话可读化/踢出 | **IA 已落地、策略产品化未关闭**：字段策略端点仍为"建议"（L3）；绑定/会话细项未逐项验证（L5） | 产品 + 前端/后端负责人 + 安全负责人 |
| DCR-08 | 发布验收 F7/F8 与远端 develop 修复核实 | `docs/release/acceptance-report.md`（F1–F6 已关闭；F7 consents 500、F8 UUID 500/404 与 versions 契约在 1.15.0 open）；远端 `develop=1a8d1d94` 提交信息声称"P0 F7/F8/F1/F2 修复"（L1 ls-remote 拿到 SHA 与提交标题，但**对象本地缺失、内容未验，L5**） | fetch 比对 → 干净环境复现/复验 → 按证据更新验收报告与 open-items；不得仅凭提交信息关闭 | **未验证，禁止登记关闭**；另 operation 覆盖 68.97%（538/780）未达 80%（L4 历史报告） | 测试负责人 + 后端负责人 + 文档工程师 |
| DCR-09 | 数据库接管差距 G1–G15 与 OPEN-API-122 等 | DBD-007 `docs/database/db-takeover-plan.md`（G1–G15）；DBD-006 `docs/database/gap-register.md`；`contracts/registries/open-items.yaml` | 与折叠 C1–C5 合并处置：哪些差距在新 structure:V1 终态基线中已消化（如 M-003 差量 7 索引+1 冗余删除已纳入折叠声明，L4），哪些仍 open（G7 querykit、G9 MySQL 仓储、G10 错误映射、G12 外键索引使用证据等） | **进行中/未关闭**；折叠只重基线结构，不自动关闭运行/方言/证据类开放项；关闭须满足 close_condition（不变量 9） | DBA + 后端负责人 |
| DCR-10 | SDLC 文档评审计划与文档门禁 G1–G8 | `docs/design/refactor/doc-review-plan.md:320-378`（GOV/REQ/ARC/DBD/DES/ENG/TST/OPS/REL × 优先级/阶段/验收/门禁 G1–G8/责任人） | 本 intake §5 影响矩阵逐项落入该计划；受控文档更新走版本记录、注册表与生成物；`CHANGELOG.md` 记录文档集级变化 | **计划存在、执行状态未在本轮核对（L5）**；本文只产出更新清单，不代改 | 文档工程师 + 各文档 owner |

### 2.2 重点行展开：缺口、待更新章节与验收动作

#### DCR-01 Plan A 开发期基线折叠（最高优先级，阻塞结构类 P0/P1）

- **已裁决内容（L4，来自共享盘评审 v1.1 与折叠设计 v1.1，架构师需复核后作为正式输入）**：用户已选择方案 A"开发期基线折叠"，确认无生产库应用 V1–V34；目标活动链仅 `structure:V1`（由 14 个 `contracts/schema/*.yaml`、175 表终态重新冻结，含已批准 M-003 差量：7 个 FK 支撑索引新增、1 个冗余索引删除）+ `data:V2`（合并旧种子 V1、data-enrich V2、V31/V32 数据效果）；旧链与半注册 V35 证据先归档至 `db/archive/dev-baseline-fold-20261221/`（保留相对路径、`SHA256SUMS`、`FOLD-MANIFEST.yaml`、`RESTORE.md`、账本导出），打注解标签 `pre-dev-baseline-fold-20261221`；提交切分 C1–C5，**归档提交先于活动文件移动**。
- **准入门（评审 v1.1 Conditional Pass）**：G1–G5（见 DCR-04）全部满足前不得开始 C2 结构重基线提交；C1（archive-only）可并行。
- **关键技术风险（L4，需在实施前复验）**：
  1. 旧账本识别错误码 `LEGACY_PRE_FOLD_LEDGER_DETECTED` 必须前置于 checksum drift/pending 判断；`ALLOW_CHECKSUM_DRIFT` 不得放行纪元不匹配；`ALLOW_SCHEMA_RESET` 未在 `contracts/registries/env.yaml` 登记（仅 open-items 散文出现），拟新增 `CONFIRM_BASELINE_FOLD`、`EXPECT_DATABASE_NAME`，须走 `check-registry-sync.py --strict` + `gen_env_vars.py`。
  2. 编号口径：保留 `(kind, version)` 双链账本；新纪元 structure 基线 V1（下一 structure 迁移为 structure:V2）；data 纪元合并基线沿用终端版本号 data:V2（新纪元无 data:V1）。
  3. V31/V32 结构迁移内 DML 在空库旧链重放可能 0 行，需数据等价矩阵实测（行数/关键策略/管理员凭据/种子幂等）。
  4. 折叠后旧二进制不兼容新账本，反向不支持；回滚靠蓝绿或 `pg_dump -Fc`，**未演练不得宣称可回滚**。
  5. 非生产 `ALLOW_CHECKSUM_DRIFT` 隐式默认（`internal/platform/db/migrate.go:188-200`，L1 行号可能随快照漂移，以函数为准）。
- **编号澄清（本轮 L1 核对）**：用户任务表述为"Plan A 折叠 ADR-022/DBD-008"。但当前本地快照 `contracts/registries/doc-ids.yaml:268` 中 **GL-IAM-DBD-008 是"通知与多渠道触达数据模型"**（路径 `docs/database/notification-model-proposal.md`），且 Phase0 评审 v1.1 全文未出现 DBD-008 引用（grep 0 命中）。折叠的结构权威是 **ADR-022（声明式 Schema/迁移）+ 折叠设计/Phase0 评审（GL-IAM-REVIEW-FOLD-DESIGN-20261221）+ DBA 接管材料**（`/trae/shared/agv2_77cc8ee28a9ff72574e7f8202cb726ba2d6f8b87/db-hardening-20261221/`，含 `PLAN-A-IMPACT-INVENTORY.md`、`V35-DELTA-SUMMARY.md`、`MIGRATION-CONSOLIDATION-PLAN.md`、`M003-M004-REMEDIATION-TICKETS.md`、bundle 与 30 份日志）。"折叠 DBD-008"可能是旧编号记忆或口误（DBD 通知模型经历 DBD-006→DBD-008 重编号）。**请架构师/文档工程师在评审时确认是否存在另一份折叠 DBD 未进入本快照；在确认前本 intake 不把 DBD-008 列为折叠决策文档。**
- **待更新章节/生成物（只列清单，本轮不改）**：ADR-022 增补"开发期基线纪元折叠"裁决节（或新 ADR 并登记 doc-ids）；`docs/database/` 迁移/物理/逻辑模型与字典（`gen_database_dictionary.py`）；`db/postgresql/`、`internal/bootstrap/schema_sql/` 生成物零差异；`contracts/schema/*.yaml` 终态快照与 history；`contracts/registries/env.yaml` + `.env.example`；`open-items.yaml`/`known-red.yaml` 证据化更新；`CHANGELOG.md`；`docs/traceability-matrix.md`（`gen_traceability.py`）；折叠归档目录与 FOLD-MANIFEST；发布/回滚/运行手册（`docs/operations/`）的折叠与回滚演练记录。
- **验收人**：架构负责人（裁决与 C 切分）、DBA（V35 差量、归档清单、等价矩阵、回滚演练）、测试负责人（G1–G5 与 AC）、文档工程师（ID/版本/RTM/CHANGELOG）。

#### DCR-02 通知一期（DES-017 / ADR-041 文件名 ADR-045 / DBD-008）

- **文档身份注意**：文件 `docs/adr/ADR-045-notification-channel-orchestration.md` 的 front matter 与正文标题均为 **ADR-041**，`doc-ids.yaml:180-183` 显式把 `GL-IAM-ADR-041` 映射到该路径，注册表中**不存在 `GL-IAM-ADR-045`**。这可能是"文件序号按创建顺序、文档 ID 按 ADR 裁决序号"的有意安排，也可能违反 document-control 编号一致性——**请文档工程师按 `docs/engineering/document-control.md` 裁定**；在裁定前引用一律写"ADR-041（文件名 ADR-045）"，不要自行重命名受控文件。
- **一期范围（DES-017 §15.1，L3）**：统一 `NotificationPublisher` 与 `/messages/*` 委托化（一期保留路由与权限点，内部改 Publish + 可信租户 + 台账 + 审计，OpenAPI 标 **deprecated**；**二期才删 API，删除属破坏性变更需单独批准**，§11/§15.2）；L1–L3 渠道策略 + 必达标记；模板实体/版本/发布与 inapp/email/sms 渲染；Provider 优先级/权重/健康与凭据分区；claim/lease/backoff/dead/replay/幂等；频控三维；审计与 PII 掩码；指标/SLO；保留分组进 `lifecycle.yaml`（90/30/≥365 天，DBD-008 §8-Q7）。
- **验收基线（§17）**：AC-NOTIF-001…008（四层计划确定性、locale 模板、并发领取零重复、退避/死信/重放、频控与 Redis 故障、凭据掩码、IM 绑定验证、管理审计与指标）。文档自述"所有条目当前均为目标验收、未执行"。
- **本轮已存在的实现面（L1，勿重复设计）**：`internal/domain/notifications/`（channel/template/policy/delivery/notification/ports/repository）、`notification-events.yaml`、`internal/app/notifications/worker.go`、`internal/app/usernotifications/publish.go`、`internal/app/notificationproviders/`、`internal/app/messages/service.go`、`internal/infra/notification/factory.go`、`internal/bootstrap/runtime_notification.go`；前端 `web/src/pages/notifications/` 与 `notification-providers/`。**实现完成度（尤其 lease/dead/replay/模板版本/频控）必须以代码与测试实测为准，不能以目录存在判定完成。**
- **与 P0-5（Webhook/Slack/Teams）的关系**：新渠道是 DES-017 SPI 的增量，不得绕过一期可靠性与策略层；若 AC-NOTIF-003/004 对应的领取/租约/死信在当前代码缺失或被 G 门阻塞，P0-5 排期后移或先补可靠性内核（架构师裁决切片）。
- **待更新**：DES-017 升版批准（approver）、§10/§15.2 与新增 Webhook/Slack/Teams 管理面 Provider 的边界说明（管理面入站 Webhook ≠ 用户 IM 绑定）；ADR-041 状态与编号裁定；DBD-008 评审状态与 V34 迁移（注意与 DCR-01 折叠后的迁移纪元/编号协调——**V34 在折叠新纪元始料中如何呈现必须由 DBA 确认**）；`events.yaml`/`notification-events.yaml`/`provider-kinds.yaml`/`permissions.yaml`/`lifecycle.yaml`/`env.yaml` 与生成物；OpenAPI deprecated 标注；AC-NOTIF 证据回填 `docs/acceptance-criteria.md` 与测试报告；`docs/traceability-matrix.md`。
- **验收人**：架构负责人（渠道 SPI/事件键/分期）、后端负责人与测试负责人（AC 与并发/幂等测试）、DBA（DBD-008/V34/保留策略/RLS）、安全负责人（凭据、签名、SSRF、PII）、前端负责人（台账/死信重放页面属二期管理面，避免提前承诺）、文档工程师（编号与版本）。

#### DCR-03 ADR-019 限流（v1.1.0 draft）

- **已裁决（L3）**：Redis+Lua 分布式限流、请求错误拒绝、装配级本地回退已存在；v1.1.0 裁决 Redis 故障语义：`/healthz`/`/livez`/`/readyz` 状态码不变（readyz 200 + degraded，仅 DB 不可用才 503）、业务 fail-close 返回 429、启动不 fail-fast；新变量 `RATE_LIMIT_REDIS_FAILURE_MODE=reject|local` 已登记 `env.yaml:414`；`/metrics` 不在恒 200 集合（token `METRICS_SCRAPE_TOKEN`，401 为预期）。
- **缺口（文档自列 Target/open）**：多实例一致性验证、Redis 断连演练、阈值校准、告警调优；ADR 仍 draft、approver 未在本轮核对（请文档工程师补状态证据）。
- **关联工作**：P0-3 的 429 文案/Retry-After 引导、P0-5 Webhook 出站重试与入站限流、G3/G4 集成环境 Redis8。
- **待更新/验收**：演练报告与阈值基线进入运维文档/告警注册表（`contracts/registries/slo.yaml`、`limit.yaml`）；ADR 批准升版；开放项按 close_condition 关闭。验收人：架构负责人 + SRE + 测试负责人。

#### DCR-04 Phase 0 门 G1–G5 与 F1/F2（C2 硬门）

- **F1（=评审 F-01，P1 测试基建）**：`internal/platform/scopeauthorizer` 集成测试清理使用 `TRUNCATE … CASCADE`；canary 以非超级用户 `guliangiam_app`（无 TRUNCATE 权限）运行时 `t.Fatal`。修法限定 test-only：有序 DELETE（尊重 FK/RESTRICT）或 owner DSN 清理池 + app-DSN 定向实跑留证。禁止 GRANT TRUNCATE、禁止改权限/DDL/Schema 来"让测试过"。
- **F2（评审新增，C2 级 P0）**：`TestACPRIV001_DSARLifecyclePostgres`（`internal/.../privacy_ac_integration_test.go:43` 附近）使用真实 `clock.SystemClock{}`，同一测试循环内立即把 6 类请求推进到 fulfilled（:87-95）；与 AC-PRIV-002 的 7 天冷静期冲突：`CoolingWindow = 7*24*time.Hour`（`internal/domain/privacy/dsar.go:40,188-191`），窗口内推进返回 409 `cooling window is still open…`（dsar.go:167-173；`dsar_service.go:132-135` 直接传 `Clock.Now()`）。干净库也确定性红，预清理（仅 DELETE dsar_events/dsar_requests）无法修复。修法：注入仓内已有的 fixedClock/fakeClock 范式，保留冷静期内 409 负向断言，推进 `CoolingWindow + ε` 后断言 Fulfilled；不改生产窗口、不弱化语义、不真 sleep，也不建议 SQL 回写 `cooling_until`。
- **G3**：全新隔离 PG18（迁移+种子）+ Redis8 干净环境 RC=0；先跑 F1/F2 所属包与 P0-4 六个夹具包定向，再全量；禁止复用旧脏库；执行前 `SELECT current_database()` 核对目标，禁止指向开发库。
- **G4**：归档 `go test -tags=integration -count=1 -p=1 -timeout=1800s ./...` 完整日志与包级/用例级 pass/fail/skip 汇总；必需 AC 不得 SKIP 充数；FAIL 修复或取得书面批准处置并同步 `known-red.yaml`（不得静默调高基线）。
- **G5**：GHA 证据三件：① PR required check `PostgreSQL Integration Suite`（job `postgres-integration`）run URL；② `integration-canary.yml` 一次 dispatch/schedule run；③ 分支保护中 postgres-integration 为 required check 的设置页链接/截图（旧 F-05 无法由 bundle 自证远端设置）。
- **编号冲突提示**：评审 v1.0 的 F-02（证据缺口）在 v1.1 改编号 **F-06**；另有 F-03/F-04 细节本轮未提取，实施前应通读 `/trae/shared/agv2_8e3b497a4e78b1e738268ffab9524738d7379bb3/phase0-review/db-plan-a-fold-phase0-architecture-review-v1.1.md`（45434 B，sha 以共享文件为准）。若 F1/F2 经批准放入折叠分支，必须在 `FOLD-MANIFEST.yaml` 单列，且不得夹带 `contracts/schema/`、`db/`、checksum、生产 `.go` 变更（F2 若注入 clock 涉及生产代码构造函数则需架构师确认切分边界——摘要显示 dsar_service 已支持传 clock，优先测试侧注入）。
- **验收人**：测试负责人主责，后端负责人配合，架构负责人批准例外，仓库管理员提供 G5 设置证据。

#### DCR-05 Provider 统一入口（DES-016 + D09）

- **已落地（L1/L2/L3）**：`web/src/pages/providers/ProvidersPage.tsx`、`ProviderDetailPage.tsx`、`provider-create-adapters.ts`、`internal/app/providers/unified_registry.go`、`provider-fields.yaml`（`a4b78f1`）、`provider-kinds.yaml`（128 kind）、DES-016 v1.0.4 七分区与 §8.5 写入闭集 422。
- **缺口（L5）**：DES-016 仍 draft/approver:null；128 kind 逐类字段渲染与七分区完整度未全量核对；"测试连接"分区的实际能力、错误分级、SSRF/超时/审计/不回显密钥未验证；Provider 编辑页内嵌申请帮助/setup 指引（对标报告提及 Casdoor `ee/mcptools/setup.go`，**ee 目录许可与可参考程度 L5 未核实，禁止直接复制代码**）。
- **待更新**：DES-016 批准版（含测试连接分级契约与审计/安全节）；如新增测试端点/权限点/错误码/频控键，同步 `routes`、`permissions.yaml`、`errors.yaml`、`events.yaml`、`env.yaml` 与 OpenAPI/前端 registry；`docs/acceptance-criteria.md` 增 Provider 测试连接 AC；`docs/traceability-matrix.md`。
- **验收人**：产品（交互与文案）、前端/后端负责人、安全负责人（SSRF/凭据/审计）、测试负责人。

#### DCR-06 / DCR-07 摘要

- **DCR-06 品牌/登录页**：DES-015 v1.3.3 + ADR-044（净化/作用域/CSP/对比度）为现行设计；`app_form_config` 18 列与登录预览面板的具体覆盖度需前端负责人按代码复核（L4 对标数据需 L1 复验）；聚合配置端点 `GET /api/v1/applications/{id}/login-config`+ETag 未证实，已存在的是匿名 `by-client-id/{clientId}` 投影（`internal/transport/http/api/v1/applications/handler.go:186-215`，含 `public_projection_test.go` 脱敏哨兵）。D11 细项（暗色 logo、favicon、多背景/轮播等）若进入批次，走 Schema 声明层 + 生成迁移，并先过 HTML/JS/CSS 注入面安全评审（CSP、预览沙箱、审计）。验收：前端 + 安全 + 架构。
- **DCR-07 账号中心**：DES-014 v1.1.1 的 10 分区与 `web/src/pages/account/` 已落地；自助资料更新走 `PATCH /api/v1/auth/profile`（`update_self_profile.go` 的 `addFolded` 支持 title/affiliation）；§12.2 字段级可见/可改/校验策略端点仍是建议（对应 E02）。任何字段策略必须**服务端强制**，不能仅前端隐藏。第三方绑定（A26/E07）需"至少保留一种验证方式/最后登录方式保护"的服务端规则与锁号恢复预案；会话（A23/E06）踢出必须与 token 撤销、缓存/会话存储一致（参照 ADR-040 会话 Cookie 凭据与内部主键分离）。验收：产品 + 前后端 + 安全。

#### DCR-08 发布验收 F7/F8（远端声称修复未验证）

- 本地浅快照无法 `cat-file 1a8d1d94`；`git ls-remote` 仅证明远端分支当前指向该 SHA。**下一步（建议切片 0）**：在有网络的完整克隆中 `git fetch origin develop main --tags`，核对 `1a8d1d94`、`43f4ec2`、本地 `378c0b8` 三者拓扑（merge-base/包含关系），审阅 F7/F8/F1/F2 对应 diff 与测试，再在隔离环境复验：`GET /api/v1/privacy/consents`（分页/空数据不再 500）、不存在 UUID 统一 404 错误契约、`actions/{id}/versions` 400/404 语义。复验通过后由测试负责人/文档工程师更新 `docs/release/acceptance-report.md` 与 open-items（附提交 SHA 与证据）；不通过则保留 open 并把修复纳入 P0 切片。operation 覆盖 68.97%→80% 差距（历史 L4）由测试负责人核实现状后决定是否登记专项。

---

## 3. P1 成体系能力：26 项"建议吸收"全量处置

### 3.1 处置总表（26/26 全部有结论）

> 结论定义：**include** = 纳入本 intake 的 P1 设计路线并给出批次；**defer** = 方向认可但本轮不展开详细设计/不排期，进入观察池（启动需新证据或客户需求）；**exclude** = 明确不吸收（有效诉求并入其他项）。
>
> "首批代码重构"指 §6 的切片 0–2 + P0 卡片批次（折叠清障与开箱体验），不含其后的 P1 主题批次。重复主题（A03=C04、A23=E06、A26=E07）共享一个设计，但每个 ID 在本表与 §3.3 都有独立结论。

| # | ID | 功能点（对标报告第 5 章） | 结论 | 归属批次 | 优先级/工作量（对标） | 进入首批代码重构 |
|---|---|---|---|---|---|---|
| 1 | A02 | 自助注册与注册项编排 | **include** | B1 身份认证与注册编排 | P1 / M | 否 |
| 2 | A03 | 邀请码配额/正则/次数 | **include** | B2 入驻与组织策略（主设计） | P1 / M | 否 |
| 3 | A07 | 图形/行为验证码渠道 | **include** | B1 身份认证与注册编排 | P1 / M | 否（Provider SPI 可与 P0-4 测试连接复用） |
| 4 | A23 | 多设备会话/IP/UA/踢出/并发 | **include** | B1 会话安全（与 E06 合并） | P1 / M | 否 |
| 5 | A26 | 第三方账号绑定/解绑 | **include** | B3 账号中心（与 E07 合并） | P1 / M | 否 |
| 6 | B05 | 权限申请/审批/过期 JIT | **include** | B4 JIT 授权与审批留痕（先 spec/ADR 增量） | P1 / L | 否 |
| 7 | B06 | 应用访问控制（IP/邮箱域/独占/会话上限） | **include** | B2 入驻与组织策略 | P1 / M | 否 |
| 8 | B09 | 授权决策审计与审批留痕 | **include** | B4（随 B05） | P1 / M | 否 |
| 9 | C04 | 成员邀请入驻 | **include** | B2（=A03 的控制台/入驻视角） | P1 / M | 否 |
| 10 | C05 | 组织级策略聚合视图 | **include** | B2 | P1 / M | 否 |
| 11 | C06 | 组织品牌与主题 | **defer** | B5 品牌主题批次（P2，与 D11/G10 合并） | P2 / M | 否 |
| 12 | D09 | Provider 测试连接分级 | **include** | **P0-4** | **P0** / M | **是（P0 卡片）** |
| 13 | D11 | 登录/注册页品牌细项 | **include** | B5 品牌与登录页 | P1/P2 / M | 否 |
| 14 | D12 | 应用配置导入/导出（脱敏） | **defer** | B9 配置搬运观察池 | P2 / M | 否 |
| 15 | E01 | 个人资料查看/编辑（Casdoor 1431 行大表单复用方式） | **exclude** | 有效动作并入 E02/DCR-07 | — / 无 | 否 |
| 16 | E02 | 字段级可见/可改/校验策略产品化 | **include** | B3 账号中心 | P1 / M | 否 |
| 17 | E06 | 登录会话与设备 | **include** | B1（=A23 账号中心视角） | P1 / M | 否 |
| 18 | E07 | 第三方账号绑定 | **include** | B3（=A26） | P1 / M | 否 |
| 19 | F01 | 操作审计双栏取证视图 | **include** | B6 审计与安全运营 | P1 / M | 否（审计脱敏哨兵若 P0-6 取证必需可另批小 PR，需批准） |
| 20 | F04 | 审计脱敏双策略 + 哨兵 | **include** | B6（可提前为兼容小步） | P1 / S-M | 否 |
| 21 | F09 | 安全态势看板 | **include** | B6 | P1 / M | 否 |
| 22 | G09 | i18n 术语细度（en/zh-CN/zh-TW 先行） | **include** | B7 i18n 与文案（P0-3 已含首批三语错误/空态文案） | P1/P2 / M | 部分（仅 P0-3 范围内文案，无独立代码重构） |
| 23 | G10 | 主题/品牌定制工具（令牌编辑/双栏预览/导出） | **defer** | B5 品牌主题批次（P2） | P2 / M | 否 |
| 24 | H06 | 备份与恢复产品化 | **include（先核实后实现）** | B8 运维韧性 | P1 / M | 否 |
| 25 | H13 | 初始化示例数据覆盖面 | **include** | **P0-1** + B2 演示数据演进 | P1 / M | **是（随 P0-1；数据集挂载机制需裁决）** |
| 26 | J10 | MCP 网关审批/变更记录/回滚交互 | **defer** | B10 AI 上下文交互观察池（ADR-034 边界） | P1 / L | 否 |

**统计**：include 21 个 ID（其中 D09/H13 进入 P0 首批，G09 部分随 P0-3）、defer 4（C06/D12/G10/J10）、exclude 1（E01 本体，诉求并入 E02）。

### 3.2 逐项设计卡片

> 每张卡片给出：设计要点 / 关键交互 / 数据与 API 影响 / 文档落点 / 依赖 / 风险 / 优先级与工作量 / 首批判定。现有实现只引用本轮或前轮到证据，未核实的标 L5。

#### B1 批次：身份认证、注册编排与会话安全

**A02 自助注册与注册项编排 — include，B1，P1/M，不进 P0 首批**

- 设计要点：借鉴 Casdoor `SignupItems/SigninItems` 的"字段项编排 + 显隐/必填/校验/顺序 + 实时预览"模式，**不搬其宽 JSON 与运行时解释器**；G 已有 `app_signin_config.enable_signup`、`signin_items JSONB` 与前端 `auth-signin-items.ts` 默认 12 原子（L4，需 L1 复核字段闭集与服务端校验）。编排必须服务端强制：前端隐藏不等于可提交。
- 交互：应用/组织级注册策略编辑器（拖拽排序、开关、必填、正则/同意项/邮箱域）→ 右侧登录/注册页实时预览（复用 LoginPreviewPanel 思路）→ 保存前差异摘要与影响提示（"关闭邮箱验证将允许未验证邮箱注册"）→ 发布/版本（若配置无版本表，先记录审计与变更前后快照，版本化另立开放项）。
- 数据/API：优先复用现有 `app_signin_config`/组织策略 JSONB；若需注册项实体级版本/复用模板，走 Schema 声明层新增表（排在 DCR-01 折叠 C2 之后或纳入重基线协调）；注册提交端点按编排做服务端校验并补错误码（注册表 + OpenAPI 生成）。
- 文档落点：`docs/requirements/functional.md` 注册编排需求；`docs/acceptance-criteria.md` 增 AC（编排生效、绕过前端直调被拒、停用注册后端点行为、租户可信）；DES-015 或新 DES 注册编排节；`contracts/registries/`（errors/events/permissions 视端点而定）；traceability 与 RTM 重新生成。
- 依赖：DCR-01 排期；P0-3 错误/空态文案；A07 验证码渠道；B2 的邮箱域/一次性邮箱策略（B06）。
- 风险：注册滥用与机器人流量（需验证码/频控/风控联动，ADR-019、ADR-027 自适应认证 OPEN-API-108 不得被本项替代）；租户隔离与跨租户配置篡改；JSONB 策略演进的兼容读取。
- 验收：绕过 UI 的 API 负向测试、配置发布前后注册流程 E2E、i18n 与前端门禁；工作量 M（编辑器与预览 M，服务端校验与测试 M）。

**A07 图形/行为验证码渠道 — include，B1，P1/M，不进首批**

- 设计要点：按 Provider SPI 与 `provider-kinds.yaml` captcha 类扩展海外常见厂商（hCaptcha、Cloudflare Turnstile、Altcha 等；现有 captcha kind 数以注册表为准，L2），借鉴 Casdoor 多适配器与 Always/Dynamic/InternetOnly 触发规则；动态触发必须与风险决策（失败次数、IP 信誉、频控）对齐，不在本项自创风控引擎。
- 交互：Provider 目录新增 captcha 类型 → 凭据/站点密钥分区（复用 DES-016 七分区与 P0-4 测试连接分级）→ 注册/登录/发码/敏感操作场景勾选触发策略（始终/失败 N 次后/风险信号）→ 前端按类型渲染小组件，失败可重试并给可读错误（P0-3）。
- 数据/API：渠道配置入 Provider 注册表与凭据加密（Set/Masked）；校验在服务端完成（站点 secret 不出后端）；可能新增校验错误码与审计事件（注册成功/失败、验证码失败）；触发策略字段若需持久化走 Schema 流。
- 文档落点：DES-016 captcha 分区实例；认证设计 `docs/design/auth/authentication.md` 验证码与风险节（注意 NCI 边界不变量：本项不涉及国家网络身份认证）；env/provider-kinds/permissions/events 注册表与生成物；AC 增补绕过/重放/超时/降级用例。
- 依赖：P0-4 测试连接与错误分级；ADR-019 频控；ADR-027/OPEN-API-108 风险策略边界（只对接既有风险信号，不宣称 step-up 已闭环）。
- 风险：外部服务隐私合规与可达性（需降级路径：厂商故障时按策略 fail-close 或降级到既有验证码，安全默认值变更需单独批准）；SSRF（服务端校验请求）；密钥泄漏；验证码绕过测试必须在真实浏览器/E2E 覆盖。
- 工作量：每渠道 S-M（适配器+前端组件+测试），动态规则 M。

**A23 / E06 登录会话与设备管理 — include，B1，P1/M，不进首批**

- 设计要点：数据模型已有会话/登录记录与 `app_signin_config.enable_signin_session`、并发/独占相关字段（B06 核对）；本项主要是**查询投影可读化 + 踢出闭环**，不新建会话体系。借鉴 Casdoor SessionInfo（IP/UA/最后活跃/过期）卡片模式；UA 解析、粗略地点（IP 地理库需合规与数据源裁决，可先只展示 IP/UA 原文）、当前设备标记。
- 交互：账号中心"登录会话/设备"分区（E06 视角）+ 管理面会话页（A23 视角）：设备卡片列表、当前会话徽标、单条退出、退出其他所有会话（二次确认，说明后果）、并发上限/空闲超时策略提示；管理面对指定用户/租户的会话查询与强制下线（权限点 + 审计）。
- 数据/API：复用现有会话表/token 撤销机制；若缺查询投影（设备名/最后活跃），优先读模型/视图或只读 DTO，避免写冗余列；新增/完善 `GET` 会话列表与 `DELETE` 会话/全部其他会话端点（路由、权限、错误、OpenAPI 登记）；踢出必须让 access token 失效或经缓存/黑名单校验（与 ADR-040 会话主键、token 撤销一致性；短 token TTL + 撤销传播延迟需在 AC 写明）。
- 文档落点：DES-014 账号中心会话分区；`functional.md` 会话管理；`acceptance-criteria.md` 踢出/并发/跨租户拒绝/撤销传播 AC；console.md 列表与确认模式；权限注册表与 RTM。
- 依赖：ADR-040；B06 的 MaxSessions/ExclusiveSignin 策略字段核对；P0-3 空态与确认文案。
- 风险：踢出不一致（会话列表删除但 token 仍可用）造成虚假安全感；误踢管理员导致锁号（最后一个有效会话保护）；IP 地理数据合规；跨租户越权查询（可信租户 + 仓储 organization_id 过滤，MySQL 无 RLS）。
- 工作量：M（投影与前端 M，撤销一致性与测试 M）。

#### B2 批次：入驻邀请、访问策略与组织策略聚合

**A03 / C04 邀请码配额/正则/次数 + 成员邀请入驻 — include，B2，P1/M，不进首批**

- 设计要点：**在现有严谨状态机上扩展，不替换**。`internal/domain/invitations/invitation.go` 当前字段仅 ID/TenantID/Email/Code/RoleIDs/GroupIDs/Status（四态）/InvitedBy/时间戳/ExpiresAt（L1），**无** Quota/UsedCount/IsRegexp/Application 作用域；Casdoor `Invitation{Code,IsRegexp,Quota,UsedCount,Application}` 为借鉴模式（L4，只读对标，不复制代码）。扩展方向：邀请类型（单邮箱/码池/正则通用码）、配额与已核销计数、有效期、角色/组绑定、核销幂等与并发安全、撤销/过期状态保持。
- 交互：管理面"邀请"页两个标签——① 定向邀请（现有：邮箱+角色/组+有效期，发送邀请邮件走 DES-017 通知）；② 邀请码（生成码/码池、配额 N 次、可选正则模式说明、绑定角色/组、有效期、已用/剩余、停用/复制/分享）；受邀落地页：登录/注册后输入码或邮件 token → 预览将加入的组织/角色（敏感角色需审批，衔接 B05）→ 接受 → 进入 P0-2 新成员引导。
- 数据/API：Schema 流新增列/表（如 `max_uses`、`used_count`、`code_mode`、`pattern`、`application_id` 可选、版本/乐观锁或原子 UPDATE ... WHERE used_count<max_uses）；并发核销必须数据库层约束（行锁/条件更新/唯一核销记录），不能只靠应用计数；新增邀请码 CRUD/核销/列表端点、权限点、错误码（配额用尽/码失效/正则不匹配/邮箱不匹配/跨租户）、审计事件与通知事件；与折叠 C2 排期协调（DCR-01）。
- 文档落点：邀请/租户入驻需求（functional.md 对应章节）与 AC（并发核销不超发、正则边界、过期、撤销、跨租户、邮件邀请兼容）；DES 新增"邀请与入驻编排"或并入组织/用户 DES；`contracts/schema/20_identity.yaml`（以实际域文件为准）+ 生成迁移/回滚/字典；events/permissions/errors 注册表；OpenAPI 与 RTM。
- 依赖：DCR-01 折叠；DCR-02 通知发送（邀请邮件）；B05 审批（高权角色可选）；P0-1 演示租户（邀请流程最佳演示脚本）。
- 风险：并发超发（必须条件更新 + 集成测试）；正则码被枚举/滥用（熵、速率限制 ADR-019、失败审计、可停用）；配额与租户套餐计量（metering/quota_gate）边界——邀请配额不等于商业订阅配额，需明确不与 Commerce 域耦合（ADR-039）；邮箱注入/邀请钓鱼（模板受信链接、域名校验、审计）。
- 工作量：M（Schema+核销并发与测试 M，控制台与落地页 M，通知联调 S）。

**B06 应用访问控制（IP/邮箱域/独占/会话上限）— include，B2，P1/M，不进首批**

- 设计要点：先做 schema 盘点避免重复：`app_network_config` 已承载网络限制（L4，需 L1 复核），组织级邮箱域拦截/一次性邮箱开关/IP 白名单/独占登录/会话上限分散在 identity/authz schema；本项是**策略能力核对 + 分组化配置 UX + 阻断原因可读化**，不新增第二套策略引擎。
- 交互：应用与组织两个层级的"访问条件"分组编辑器（网络：IP/CIDR 白名单、可信代理；身份：允许/阻断邮箱域、阻断一次性邮箱；会话：并发上限、独占登录、空闲/绝对超时）→ 继承/覆盖关系预览（组织默认 → 应用覆盖）→ 保存影响提示 → 登录被阻断时展示明确原因与申诉/联系管理员动作（P0-3 三段文案，不泄漏过细网络信息给终端用户，管理员视图可见细节）。
- 数据/API：优先复用现有字段；缺口走 Schema 声明层；策略评估在认证/会话签发链路服务端强制执行并补决策审计（与 B09/F01 审计事件一致）；IP 匹配必须基于可信代理链（`X-Forwarded-For` 信任跳数配置），防止伪造绕过；错误码区分 IP 不允许/邮箱域不允许/会话上限/独占冲突。
- 文档落点：functional.md 访问策略；AC（伪造 XFF 绕过、CIDR 边界、租户隔离、覆盖优先级、独占踢旧会话语义）；console.md 分组表单与帮助；安全架构/威胁模型更新；注册表与 RTM。
- 依赖：A23/E06 会话能力；A02 注册邮箱策略；安全负责人评审可信代理模型；DCR-01 排期。
- 风险：代理头误信导致 IP 白名单绕过（高安全风险，必须有测试与部署文档）；策略锁定管理员（需豁免/break-glass 与审计，豁免角色要单独批准）；独占登录语义在多设备场景的用户投诉（文案与可配置）。
- 工作量：M（盘点与服务端测试 M，UX M）。

**C05 组织级策略聚合视图 — include，B2，P1/M，不进首批**

- 设计要点：**只做只读聚合 + 分组导航 + 深链编辑，不合并 Casdoor 式 80 字段宽表**（对标 R12 明确排除宽表结构）。把密码策略、MFA、会话、注册/登录、品牌、语言、导航、访问控制、通知偏好等分散策略按"安全 / 登录与注册 / 会话与设备 / 品牌与本地化 / 通知"分组呈现，显示当前值、来源（平台默认/组织/应用覆盖）、继承与覆盖关系、最近变更（审计链接）。
- 交互：组织"策略中心"页：左分组导航 + 右策略卡（每项：当前值摘要、来源徽标、"编辑"深链到既有表单、影响说明、合规标签）；顶部"与平台默认差异/与应用覆盖关系"视图；不提供全局大表单保存，避免绕过各域校验。
- 数据/API：新增只读聚合端点（或 BFF 用既有领域查询组合，遵守分层：transport/app 编排，不写 SQL）；权限点控制可见分组（如品牌管理员不应看到密钥/网络策略）；聚合不得跨租户泄漏，平台默认行 RLS/作用域按既有租户模型（参照 DCR-02 平台默认行 RLS 口径）。
- 文档落点：DES 组织策略中心（可作为新 DES 或并入 console.md 信息架构）；functional.md；AC（权限分组、来源准确性、深链、租户隔离）；console.md 导航与页面清单；权限注册表与前端 registry。
- 依赖：B06/A02/D11/G09 等策略项的现有表单；审计变更记录（F01）；DCR-01 不阻塞只读端点（若无 Schema 变更）。
- 风险：聚合端点成为跨域耦合点（保持只读编排、不引入跨域写事务）；策略来源语义不清误导管理员（来源必须由代码事实支持，无法判定标"未知"而不是猜）；性能（缓存/批量查询，避免 N+1）。
- 工作量：M（聚合端点 M，页面 M，来源映射核对 M）。

#### B3 批次：账号中心自助闭环

**E02 字段级可见/可改/校验策略产品化 — include，B3，P1/M，不进首批**

- 设计要点：把 Casdoor `AccountItem{Name,Visible,ViewRule,ModifyRule,Regex,Tab}` 的产品模式落到 G 的 DES-014 §12.2 建议端点；**服务端强制字段策略**（可见性、可改性、正则/长度、分区归属），前端按策略渲染而非自行隐藏；策略作用域先做租户/应用两级，平台默认行与租户覆盖的优先级需架构裁决（参照通知 L1/L2 覆盖模式，但不照搬其表结构）。
- 交互：管理员在组织策略中配置"账号字段矩阵"（字段 × 可见/可编辑/必填/校验规则/所在分区）+ 实时预览；用户账号中心按矩阵渲染，只读字段展示值与原因（如"由目录同步，不可修改"），校验错误内联且与服务端错误码一致；变更对既有数据的兼容性检查（收紧正则可能使存量资料不合规——只在编辑该字段时校验，还是批量治理，需明确）。
- 数据/API：字段策略实体（Schema 流，排在折叠后或纳入协调）；扩展自助 `PATCH /api/v1/auth/profile` 的服务端字段裁决（已有 addFolded 折叠字段基础，L1）；管理端策略 CRUD 端点 + 权限点；读接口不得借策略端点泄漏敏感字段元数据之外的值；审计策略变更。
- 文档落点：DES-014 §12.2 由"建议"升为正式设计并补状态；functional.md 字段策略；AC（绕过前端 PATCH 受限字段被拒、正则服务端生效、租户隔离、平台默认回退、审计）；console.md 矩阵编辑器；schema/权限/错误/OpenAPI/RTM 生成物。
- 依赖：DCR-07；DCR-01；P0-3 表单错误体系；A26 绑定字段纳入同一矩阵。
- 风险：策略配置错误导致用户无法自救（需"最后管理员/关键字段"保护与配置校验预览）；规则引擎过度设计（首批只做声明式字段矩阵，不做任意脚本）；与 SCIM/目录同步字段冲突（同步源权威优先）。
- 工作量：M（Schema+服务端裁决 M，矩阵编辑器与预览 M，测试 M）。

**A26 / E07 第三方账号绑定/解绑 — include，B3，P1/M，不进首批**

- 设计要点：在现有 `application_provider_bindings` 与账号中心 ContactBindingSection 基础上补自助闭环；借鉴 Casdoor 绑定表单项与社交回调自动绑定模式，但必须有 G 自己的安全规则：绑定需 OAuth/OIDC 回调证明所有权（或现有验证流程），解绑需二次确认与重新认证（step-up 语义与 OPEN-API-108/ADR-027 对齐，不在本项自造 step-up 框架）。
- 交互：账号中心"第三方账号"分区：已绑定列表（提供商、账号标识脱敏、绑定时间）、绑定新账号（走标准授权跳转）、解绑（说明后果：该登录方式将不可用；若为最后一种验证方式则阻止或引导先设置密码/MFA）；社交登录回调时的"自动绑定到同邮箱已验证账号"必须有邮箱已验证前提，否则走显式确认/合并流程，防止账号合并劫持。
- 数据/API：复用/完善绑定表与唯一约束（provider + external subject 唯一、租户范围）；绑定/解绑端点、错误码（最后验证方式、邮箱未验证冲突、已被其他账号绑定、跨租户）、审计与通知事件（"新绑定/解绑"安全通知，走 DES-017）；解绑后令牌/会话处理策略。
- 文档落点：DES-014 绑定分区；认证设计社交登录节；functional.md；AC（最后方式保护、邮箱劫持场景、回调 state/PKCE、跨租户、审计通知）；权限/事件/错误注册表与 RTM。
- 依赖：P0-4 Provider 入口与测试；E02 字段矩阵；DCR-02 安全通知；安全负责人评审账号合并风险。
- 风险：**账号合并/误解绑可致锁号或账号劫持（高风险）**；社交提供商邮箱可被用户篡改（必须验证）；解绑后活跃会话处置；与 SCIM 置备账号的归属冲突。
- 工作量：M（服务端规则与安全测试 M，前端 M，回调联调按 Provider 数量递增）。

**E01 个人资料查看/编辑（Casdoor 模式）— exclude（本体），有效动作并入 E02/DCR-07**

- 排除理由：Casdoor `AccountPage.tsx` 仅 6 行直接渲染约 1431 行的管理端 `UserEditPage` self 模式（对标 R6，L4），管理视角字段与自助任务混杂、可写性靠运行时 accountItems 显隐，属 IA 债与维护成本；G 的 DES-014 独立账号中心 10 分区 + Controller/View 分离更可维护（L1/L3）。
- 仍要吸收的部分：**字段策略产品化（E02）与分组/正则/菜单方向**已单独立项；资料编辑的具体字段缺口（title/affiliation 等已支持，L1）按 E02 矩阵盘点补齐，不搬巨型表单、不复制其代码（Apache-2.0 复用需署名且经架构/法务确认，本轮默认"借鉴模式重新实现"）。
- 结论处置：总表保留 E01=exclude；在 functional/AC 与 DES-014 评审记录中写明"不吸收 self 复用模式，诉求由 E02 承接"，避免后续重复立项。

#### B4 批次：JIT 授权与审批留痕（L，先 spec 后代码）

**B05 权限申请/审批/过期 JIT — include，B4，P1/L，不进首批**

- 设计要点：在现有 `tickets` 工单域、authz（Casbin 运行模型 + scopeauthorizer）、outbox 与审计之上长"申请—审批—授予—到期回收"闭环，**不新建独立权限引擎**；对标 Casdoor `Permission{Submitter,Approver,ApproveTime,State,ExpireTime}` 的状态机与审批通知模式（L4），但审批流要支持最小两级与租户可配，且审批人不得审批自己的提权申请（职责分离）。ADR-025（IGA JIT 访问生命周期）为既有裁决锚点，实施前需核对其 Target 态与 open-items。
- 交互：用户在权限目录/应用/角色页点"申请权限"（理由、时长、范围）→ 工单与审批时间线（待审批/批准/拒绝/撤回/已授予/已过期/已回收）→ 审批人收到通知（DES-017）并在控制台批准/拒绝（必填理由）→ 批准后按有效期写入授权（带 `valid_from/expires_at` 或等价时效策略）→ 到期由回收作业自动撤销并通知；临期可续期（重新走审批或按策略）；我的权限页展示即时/限时授权与剩余时间。
- 数据/API：复用 tickets + authz；若缺时效授权字段/回收作业，走 Schema 流与 outbox 定时作业（受 DCR-01 排期与 OPEN-API-105/106 调度/Outbox 故障恢复边界约束）；申请/审批/撤销/续期端点与权限点、状态机注册表（`state-machines.yaml`）、错误码、事件、审计；授权评估链路必须识别时效（过期即无效，不能只靠回收作业删除作为唯一防线——评估时也要判到期时间，防作业故障）。
- 文档落点：**先产出 JIT spec/ADR 增量（架构+安全评审）**，再改 functional.md/AC（越权审批、自批禁止、到期失效、回收幂等、租户隔离、审计不可篡改）；ADR-025 状态更新；DES 工单/授权联动；schema/state-machine/events/permissions 注册表、OpenAPI、RTM。
- 依赖：DCR-01；DCR-02 通知；B09 审计留痕；scopeauthorizer 与 Casbin 双验（参照发布 F6 授权指纹复验经验）；OPEN-API-105/106 调度与 Outbox 恢复。
- 风险：**越权审批/提权（最高安全风险）**；回收作业失败导致残留权限（需评估期时效判定 + 对账 + 告警）；审批洪泛与职责分离配置；跨租户工单泄漏；与静态角色/组/SCIM 授权的优先级与冲突解释。
- 工作量：L（spec/评审 S-M，Schema/状态机/作业 L，前端 M，安全与集成测试 L）。

**B09 授权决策审计与审批留痕 — include，B4（随 B05），P1/M，不进首批**

- 设计要点：借鉴审批时间线与决策理由字段；所有 JIT 决策（申请理由、审批人、决定、理由、授予范围与时效、回收触发）写入不可被租户管理员篡改的审计链（沿用审计域/ADR-031 边界，MySQL 审计链边界见 ADR-031 与 open-items）；与 F01 双栏取证视图共用事件模型。
- 交互：工单详情审批时间线；审计详情中按授权对象过滤、查看前后值 diff、trace 跳转；审批导出/合规报告入口（若现有审计导出能力不足，登记开放项而非临时造接口）。
- 数据/API：审计事件 schema 增量（决策快照 JSONB、理由、审批关系）走 Schema 流；审计查询端点复用现有 records/audit 路由与权限；敏感字段脱敏（F04）。
- 文档落点：AC-JIT 审计条目；审计架构/威胁模型；events/errors 注册表；traceability。
- 依赖：B05；F01/F04；审计链防篡改与保留策略（DES-017 保留表可参考但不混用）。
- 风险：审计中写入过多 PII/凭据；租户管理员篡改/删除审计（追加写与隔离）；跨域事件一致性（outbox）。
- 工作量：M（随 B05 分摊）。

#### B5 批次：品牌与登录注册体验细项

**D11 登录/注册页品牌细项（暗色 logo/多背景/favicon 等）— include，B5，P1/P2/M，不进首批**

- 设计要点：G `app_form_config` 已有 18 列（custom_css、custom_header、form_css(_mobile)、form_side_html、背景图(_mobile)、form_offset、header/footer_html、signin/signup/page_html、custom_js、terms/privacy 等，L4 需 L1 复核），大部分能力已对齐；本项只补缺口细项：暗色模式 logo、favicon、多背景/轮播、移动端差异化、预览与发布一致性。**不引入第二套主题运行时**（与 C06/G10 同原则，遵循 AntD6 token 与 ADR-044 净化/CSP/对比度）。
- 交互：UiCustomization Tab 增补字段与上传（走现有文件/资源存储，不存 base64 大字段入业务表，除非现有设计如此）→ LoginPreviewPanel 明暗/桌面/移动双栏预览 → 保存前安全检查（HTML/JS/CSS 净化、CSP 违规提示、对比度警告、外链白名单）→ 发布后登录页与错误页/邮件中的品牌一致（邮件品牌属 DES-017 模板，另计）。
- 数据/API：缺口字段走 `contracts/schema` 声明层 + 生成迁移（DCR-01 后）；匿名投影端点（by-client-id）增补字段时必须重新过 `public_projection_test.go` 脱敏哨兵，**不得把 custom_js 管理态配置泄漏到无需该字段的公开 DTO 之外**；favicon/资源走受控资源端点与缓存。
- 文档落点：DES-015 升版（字段清单以 schema 字典为准，不手抄）；ADR-044 净化与 CSP 验收节；functional.md/AC（XSS 净化、CSP、匿名投影不泄漏密钥、暗色/移动渲染、租户隔离）；console.md；schema/OpenAPI/RTM。
- 依赖：DCR-06 现状复核；安全负责人对 custom_js/HTML 注入面的评审（**custom_js 风险最高，建议默认平台级开关、租户不可用或需显式授权——安全默认值变更需单独批准**）；P0-3 登录错误文案。
- 风险：存储型 XSS（最高）；品牌资源用于钓鱼（可信租户域名与 CSP frame-ancestors）；对比度不达无障碍标准；多背景轮播的性能与版权（必须内置合成/已授权素材）。
- 工作量：M（字段与预览 M，安全净化/CSP/测试 M）。

**C06 组织品牌与主题 — defer（B5/P2），不进首批**

- 结论：方向认可（组织级 ThemeData 对照 G theme-editor 与 DES-015），但优先 D11 的登录页闭环与 G10 预览工具整合，避免组织/应用两级品牌重复建设；启动前需前端负责人复核 `web/src/pages/theme-editor/` 与组织编辑页现有能力并登记缺口 open-item。设计要点/交互/影响同 D11/G10 原则：AntD6 token、两级继承预览、净化与 CSP、Schema 流；无新独立端点前不排期。

**G10 主题/品牌定制工具（令牌编辑/双栏预览/导出）— defer（B5/P2），不进首批**

- 结论：defer 到 B5 后期或独立体验批次；借鉴"令牌编辑、明暗双栏实时预览、复制 CSS/JSON、导出/导入"模式，不引入 Casdoor ThemeData 运行时。依赖 D11/C06 字段稳定与设计 token 规范；风险是生成 CSS 与 CSP/净化冲突、导出文件被篡改导入（导入需 schema 校验，与 D12 共用差异预览）。启动条件：有明确客户需求或 theme-editor 现状审计完成（AGENTS 不变量 9）。

#### B6 批次：审计取证与安全运营可视化

**F01 操作审计双栏取证视图（请求/响应/diff）— include，B6，P1/M，不进首批**

- 设计要点：在现有 records/操作日志页（`web/src/pages/audit/OperationLogsPage.tsx`、AuditFilterBar）与审计域上增强详情取证：左请求（方法/路径/查询/头白名单/请求体脱敏）、右响应（状态码/耗时/响应体脱敏）+ 变更前后 diff；借鉴 Casdoor Record 字段集（Organization/ClientIp/User/Method/RequestUri/Action/Object/Response/StatusCode/Detail）但不搬其无脱敏明文存储（R4/F04）。
- 交互：列表快捷筛选（状态码、操作者、对象类型、时间、trace/request id）→ 详情抽屉/页面双栏 → diff 视图（JSON/字段级）→ 一键复制 trace/request id 供排障 → 敏感字段显示"已脱敏"而不是空白；大数据量详情按需加载，列表不拖大字段。
- 数据/API：审计查询端点扩展投影（若请求/响应体已留存则只读；未留存则需审计写入侧先补——涉 Schema/保留策略，走 DCR-01 协调与 DBD 保留登记）；详情端点严格权限（审计管理员）与租户隔离；所有审计读取本身可记审计（防窥探，按合规要求裁决）。
- 文档落点：functional.md 审计取证；AC（授权、跨租户 404、脱敏、大字段分页、trace 关联）；console.md 详情模式；审计架构/ADR-031；errors/permissions 注册表与 RTM。
- 依赖：F04 脱敏先行或同批；B09 决策事件；P0-6 审计可取证性核验（对标 P0-5）。
- 风险：**审计详情成为二次泄漏源**（密钥/PII/个人数据）；请求体留存与最小化/保留合规冲突；篡改风险；MySQL 审计链能力边界（ADR-031、OPEN-API 项）。
- 工作量：M（详情与 diff 前端 M，投影/留存与脱敏 M，测试 M）。

**F04 审计脱敏双策略 + 哨兵 — include，B6（可提前为兼容小步），P1/S-M，不进 P0 首批但允许搭车**

- 设计要点：借鉴"字段名策略（password/secret/token/authorization/cookie 等键名，递归）+ 内容正则策略（密钥形态、Bearer、卡号/手机号/邮箱等）"双保险，输出统一占位（如 `***MASKED***` + 可选 `XxxSet/Masked` 语义）；G 已有凭据脱敏契约与 `check-credential-masking.py` 门禁，本项把同一纪律扩展到审计请求/响应体、错误日志与投递台账（DCR-02 AC-NOTIF-006）。
- 交互：管理员无直接配置（策略为平台级注册表/代码闭集）；安全/文档角色维护脱敏规则注册表与哨兵测试；审计详情展示脱敏结果；不需要普通用户界面。
- 数据/API：新增/完善脱敏器与测试哨兵（典型密钥形态、嵌套 JSON、数组、大小写变体、URL query、multipart 边界）；若规则入 `contracts/registries`（如新 mask-rules.yaml）需登记并生成文档；不改审计表结构（除非历史明文需要回填评估——**禁止在未批准情况下做数据回填/更新**）。
- 文档落点：安全架构/凭据脱敏说明；`docs/generated` 相应注册表（若新增）；AC 脱敏哨兵；CHANGELOG（门禁基线变化须附证据）。
- 依赖：无硬依赖，可独立小 PR；若与 P0-6 审计取证核验合并，需测试负责人确认范围，不扩大 G1/G2 折叠分支。
- 风险：过度脱敏使审计失去取证价值（保留字段类型/长度/指纹而非原值的策略需评审）；正则误伤/漏判；历史审计明文的处置需合规裁决（只登记 open-item，不擅自清洗）。
- 工作量：S-M。

**F09 安全态势看板 — include，B6，P1/M，不进首批**

- 设计要点：借鉴 Casdoor 安全看板指标分组（用户/策略/应用/证书/登录/近期事件）与 30 天趋势的**信息架构**，不搬其聚合 SQL；G 已有 recharts 依赖与 system-info 页（L4），优先做"安全运营首页"：MFA/Passkey 覆盖率、失败登录与锁定、验证码/限流触发、Provider/证书/密钥到期、Webhook/通知投递失败与死信、高危审计事件、DSAR 待办与超期风险。
- 交互：卡片+趋势图+下钻（点击指标跳到既有审计/用户/通知/证书列表并带筛选）；时间范围与租户切换（平台管理员可看跨租户汇总，租户管理员只看本租户，**跨租户聚合必须在服务端按 scope 授权**）；空数据态引导（P0-3）；大屏/对比度/响应式。
- 数据/API：只读聚合端点（app 层编排，infra 聚合查询，遵守 SQL 分层）；大数据量用缓存/物化/预聚合（需 Schema/作业时走评审，不允许在看板请求里做全表扫描）；指标口径登记到 `contracts/registries/slo.yaml`/事件注册表，避免前后端口径不一致；复用 `/metrics` 与现有指标（ADR-019）而非另造。
- 文档落点：console.md 看板 IA；functional.md；AC（scope 隔离、口径一致、下钻筛选、空态、性能预算）；可能新增 DES 安全看板或并入审计 DES；RTM/权限注册表。
- 依赖：F01/F04（事件质量与脱敏）；DCR-02 投递指标；DCR-03 限流指标；P0-1 演示数据让看板有内容（演示租户价值）。
- 风险：跨租户聚合泄漏（最高，必须 scopeauthorizer + 集成测试）；聚合慢查询影响生产库（只读副本/缓存/限流）；指标"看起来安全"但口径错误（每个指标需定义与证据查询）；证书/密钥到期数据源核对。
- 工作量：M（指标口径与聚合 M，看板前端 M，测试 M）。

#### B7 批次：i18n 术语与文案细度

**G09 i18n 术语细度（en/zh-CN/zh-TW 人工打磨）— include，B7，P1/P2/M，部分随 P0-3 先行**

- 设计要点：G 前端 14 语言、en 约 1174 键/四命名空间、help 描述源与生成器、`check-i18n-keys.py`（L4）；Casdoor 键量大（en 3109 叶子键）部分源于功能面差异，**不盲目追平键数、不复制其 JSON 结构**（Apache-2.0 署名与许可边界，借鉴术语清单）。先做 en/zh-CN/zh-TW 三语真实语义与术语表（IAM 术语统一：租户/组织、应用、提供商、授权、同意、脱敏、冷静期等），其余 11 语言由 help/语言生成器回退英语并记录未翻译覆盖（AGENTS §4.2-10）。
- 交互：无新用户功能；产品+文档工程师建立术语表与文案评审流；在语言切换下走查 P0 流程（登录/引导/Provider/邀请/错误/空态）与 B1–B6 新页面；键命名与 help 源遵循现有生成链路，不手改生成物。
- 数据/API：无；可能新增 i18n 检查脚本基线或术语表文件（属工程资产，放 `web/src/shared/i18n/` 既有结构或 scripts，需前端负责人确认；不新增受控文档除非文档治理要求）。
- 文档落点：`docs/design/frontend/console.md` 或 i18n 相关规范增补术语与回退规则；CHANGELOG；check-i18n/help 生成零差异。
- 依赖：P0-3 错误/空态文案（第一批语料）；各 P1 页面交付时同步键（DoD）。
- 风险：机器翻译质量损害专业可信度；三语键不同步导致门禁红；术语与受控文档中文版不一致。
- 工作量：M（持续批次，按页面分摊）。

#### B8 批次：运维韧性与演示数据

**H06 备份与恢复产品化 — include（先证据核对，后代码），B8，P1/M，不进首批**

- 设计要点：对标报告在 `scripts/` 未发现 backup/restore 命名脚本，但 `docs/operations/backup-and-dr.md`、`rollback.md`、`runbook.md` 等受控文档存在（L4），**不能据此断言无备份能力**（可能由运维流程/deploy/承担，L5）。第一步是只读核对：现有文档承诺的 RPO/RTO、PG `pg_dump`/WAL/PITR 方案、Redis 数据可重建性、配置/密钥（KMS/信封加密密钥）备份、迁移账本与 `db/archive` 折叠归档的备份；第二步才是产品化：备份脚本（若缺）、恢复演练 runbook 与记录、备份状态/失败告警（接 F09/SLO）。
- 交互：管理员/运维侧无控制台必需；可选"备份状态"只读卡片（最近成功备份、WAL 归档、演练日期），但**不在产品内提供一键恢复**（高风险操作，恢复必须走运维流程与显式授权）。
- 数据/API：脚本放 `scripts/dev/` 或 `deploy/`（按仓库约定），不得包含固定凭据；若新增状态表/指标走注册表；备份产物加密与保留。
- 文档落点：`docs/operations/backup-and-dr.md`、`rollback.md`、`incident-response.md` 更新（以实测演练为证据，禁止把未演练方案写成已验证）；`docs/release/test-report` 或运维演练记录（受控交付物）；env/脚本门禁；RTM。
- 依赖：DCR-01 折叠前后的备份/标签/归档策略；SRE/DBA；隔离环境演练（**禁止在任务中执行破坏性恢复到共享/开发库**）。
- 风险：备份不可恢复（未演练等于无备份）；密钥丢失导致加密数据不可解；恢复覆盖错库（必须 `SELECT current_database()` 核对与维护 DSN 隔离，参照 AGENTS §6）；脚本凭据泄漏。
- 工作量：M（核对 S，脚本/自动化 M，演练与文档 M）。

**H13 初始化示例数据覆盖面 — include，P0-1 + B2，P1/M，随 P0-1 进入首批（挂载机制需裁决）**

- 设计要点：借鉴 Casdoor `init_data.json.template` 20 类实体各 1 条的"最小闭环覆盖面"（组织/应用/用户/Provider/角色/组/示例审计/Webhook 等；其商业/AI 实体不借鉴）。G 受种子纪律强约束：唯一可编辑种子 `db/seeds/V1__guliangiam_seed_init.sql`、禁止新增种子版本、data-enrich V2 不可变（AGENTS 不变量 6）。因此演示数据集的**挂载机制本身是需要裁决的设计点**（见 P0-1 方案甲/乙），内容上必须全合成（示例公司、`+8613800000000`、`DEMO...` 占位风格，沿用 OPEN-API-88 已批准的合成占位口径），不得含真实个人信息/可用外部 Provider 密钥。
- 交互：`make demo`/compose profile 加载 → 演示租户（如 `demo`）含：1 个演示组织、2–3 个示例应用（OIDC/SAML 示例）、若干用户与角色组、1 个邮件/日志型 Provider（不依赖真实外部服务）、示例策略、若干审计/通知/工单数据（让 F09/B05/P0-2 有内容）、可重放的演示场景脚本。
- 数据/API：若独立 demo 数据集（方案甲），需定义目录、加载器、幂等与清理；若扩展 V1 种子（方案乙），改后必须 `sync-seed-mirror.sh`、隔离库两次 replay、启动四场景回归；无论哪种都不得改已应用迁移与 V2。
- 文档落点：演示数据集说明（建议 `docs/operations/` 或部署文档的 demo 节，经文档工程师确定位置；过程性清单不入 `docs/` 根）；CHANGELOG；AC：demo 一键成功、replay 幂等、生产禁用、无真实 PII（哨兵扫描）、与正式种子链边界。
- 依赖：P0-1 裁决；DCR-01（折叠后 data:V2 基线与新 data 纪元）；P0-2/F09/B05 的演示内容需求。
- 风险：演示数据被误用于生产（profile/环境双保险 + 显著横幅）；演示账号弱口令（仅本地、随机或固定文档口令且生产 fail-fast，沿用 §3 口令纪律）；数据集腐化（纳入 CI 重放）；种子镜像门禁失败。
- 工作量：M（机制裁决与实现 M，数据内容 M，重放验证 M）。

#### 观察池（defer）

**D12 应用配置导入/导出（脱敏）— defer，B9 配置搬运池，P2/M，不进首批**

- 设计要点（先给方向，不展开实施）：租户间/环境间搬运应用配置；导出必须剔除 client secret/密钥/回调中的敏感凭据并显式列出已脱敏字段；导入做 JSON Schema/注册表校验、错误定位、差异预览、冲突策略（跳过/覆盖/新建）与审计；可与 G10 主题导出共用序列化/校验框架。
- 数据/API：复用应用配置聚合读模型；导入端点为批量写，需事务边界、权限点（应用管理员 + 可能的平台特性开关）、速率/大小限制；不导入用户数据与凭据。
- 文档落点：应用管理 DES/console.md；AC（脱敏、非法配置拒绝、跨租户、审计、大文件）；OpenAPI/权限/错误注册表。
- 依赖：DCR-01；应用配置字段字典稳定；安全评审（批量篡改/越权）。
- 启动条件：明确客户环境迁移需求或开放项证据（不变量 9）。

**J10 MCP 网关审批/变更记录/回滚交互 — defer，B10 AI 上下文交互池，P1/L，不进首批**

- 设计要点：**只借鉴 Casdoor MCP 审批粒度、参数可见、变更记录与回滚交互**（对标 J10，L4），在 G 既有 mcpservers/aigateway/llm_api_keys/gateway 域与 **ADR-034（AI 网关部署拓扑）、ADR-039（IAM/AI/Commerce 有界上下文）** 边界内设计；不把 AI/Agent 宽表合并进 IAM 核心（对标 R8）。
- 交互（未来 spec 要点）：MCP 工具调用前的策略判定与人工审批（调用方、工具、参数摘要、数据范围、时效）；审批队列/通知（DES-017）；配置变更时间线与 diff；可回滚到上一已批准版本（配置版本化，不代表数据回滚）；全程审计（B09/F01 模式）。
- 数据/API：AI 上下文自有表/服务；IAM 侧只提供身份、授权、审计、通知能力，不把 LLM/向量/Agent 运行时纳入 IAM 域；提示注入与越权风险下，**审批不替代鉴权**，工具最小权限与出站控制先行。
- 文档落点：AI 网关自有 DES/ADR（ADR-034 增量或新 ADR）；与 IAM 的集成契约；AC 与威胁模型。
- 依赖：AI 域负责人立项；B05/B09 审批与审计模式可复用；OPEN-API-108 step-up 边界。
- 启动条件：AI 网关客户需求与安全评审通过；本 intake 不排期、不写代码。

### 3.3 重复 ID 的独立结论索引（防漏项）

| 主设计 ID | 重复/同主题 ID | 独立结论 |
|---|---|---|
| A03（邀请码） | C04（成员邀请入驻） | 同一设计的管理面与入驻流程两侧；**两者均 include/B2**；C04 验收额外覆盖受邀成员落地页与 P0-2 引导衔接 |
| A23（管理面会话） | E06（账号中心会话） | 同一会话能力的两个视角；**均 include/B1**；E06 走自助权限（仅本人），A23 走管理权限（需权限点与审计） |
| A26（账号绑定） | E07（第三方绑定） | 同一绑定/解绑闭环；**均 include/B3**；A26 偏管理与回调，E07 偏账号中心自助 |
| E01 | E02 | E01 本体 **exclude**（不搬 1431 行 self 大表单）；其有效诉求由 **E02 include/B3** 与 DCR-07 承接 |

---

## 4. 明确不吸收项与排除理由（不进入设计与代码范围）

> 对标报告决策统计为 133 个功能点行：必须吸收 3、建议吸收 26、可选观察 50、不吸收 54（L4，以报告 §5 为准）。本节只列与本项目边界最相关、需要在 intake 阶段就明确排除的类别；**54 项的逐项证据与理由不在本文复制，架构师/文档工程师需要时查对标报告 §3（R1–R12）与 §5.1–5.10 决策列**。排除不是永久关闭：若未来有正式客户需求与架构裁决，可重新立项并走开放项流程。

### 4.1 商业化与资金类（对应对标 R7/R8，AGENTS ADR-035/ADR-039）

- **不吸收**：Casdoor 的产品商店/购物车/市场、商品（Product）、套餐（Plan/Pricing）、订单（Order）、支付渠道页面全家桶、订阅（Subscription）生命周期、优惠券（Coupon）、组织/用户余额与虚拟货币（`OrgBalance/UserBalance/BalanceCredit/BalanceCurrency`、`object/pp/` balance 渠道、`transaction*`）等。
- **理由**：① 领域不匹配——G 商业上下文已有自己的套餐/订单/支付/订阅/优惠券/交易对账与用量计量（metering、quota_gate、pay_recon_items）设计与 ADR-035 支付 SPI、ADR-039 有界上下文，不与 IAM 核心混表；② 资金合规——余额/储值/虚拟货币涉及储值牌照、对账与审计要求，Casdoor 模式不能直接用于生产；③ 维护成本与许可边界（其 `ee/` 商业目录许可未核实，L5）。
- **可借鉴的唯一例外**：结账/套餐对比/支付状态页的**交互模式**可在 Commerce 上下文内参考（对标报告 P2 观察项），但不进入本次 P0/P1 IAM 设计，也不复制代码。

### 4.2 AI/LLM/Agent/向量类（对应对标 R8，AGENTS ADR-034/ADR-039）

- **不吸收进 IAM 核心**：Casdoor 的 Agent/A2A、模型管理宽表、向量/Embedding、AI 应用编排等合并进 IAM 库表与页面的做法。
- **理由**：有界上下文与维护成本；G 已有独立 AI 网关域（mcpservers/aigateway/llm_api_keys/gateway）与 ADR-034 部署拓扑。
- **例外**：J10（MCP 审批/变更/回滚**交互**）以 defer 方式在 B10 观察池保留（§3.2），仅借鉴交互，不引入 Agent/向量数据模型；提示注入、越权与审批不替代鉴权的边界不变。

### 4.3 架构基线类（对标 R1–R5、R10、R12，属既有裁决，不再讨论回潮）

- **R1 SQLite 内嵌库**：不吸收。PG18 是唯一产品与升级基线，MySQL 独立方言，GaussDB/openGauss、KingbaseES 仅 PG 复用部分适配且真实兼容未核实（OPEN-API-112）；"零外部依赖体验"由 P0-1 的 compose demo profile 解决。
- **R2 xorm `Sync2` 启动自动 DDL**：不吸收。坚持 ADR-022 声明式 Schema→生成迁移→账本校验和→配对回滚→重放门禁与 `-migrate` 显式开启（AGENTS 不变量 1/6、§4.3）。
- **R3 Provider 单表多态 + 1997 行/91 分支巨型编辑页**：不吸收结构；G 的 128 kind 注册表 + DES-016 七分区 + provider-fields 是已裁决的替代架构（DCR-05），只吸收"类型覆盖心智"与测试连接体验（D09 已 include 为 P0）。
- **R4 明文客户端密钥列/PreviousClientSecret 宽列**：不吸收。沿用多密钥、信封/KMS 加密、`XxxSet/XxxMasked`、`check-credential-masking.py` 与 ADR-009 密钥治理；轮换宽限用多密钥与失效时间表达。
- **R5 粗粒度布尔管理员鉴权（IsGlobalAdmin/IsAdminOfOrganization…）**：不吸收。沿用 Casbin 运行模型 + scopeauthorizer + 可信租户 + RLS（MySQL 显式 organization_id 过滤）+ 权限注册表；继续补拒绝路径测试。
- **R10 复活 password/implicit/id_token/token 旧 grant 到控制台/DCR/discovery**：不吸收。`grant-types.yaml` 显式 `console:false,dcr:false,discovery:false`，活跃 6 grant；保持 OAuth 2.1/BCP 方向。
- **R12 组织级约 80 字段宽表**：不吸收结构；C05 只做只读策略聚合视图与深链编辑，各策略域表与注册表保持单一事实源。

### 4.4 其他明确排除/不直接引用

- **R6 账号中心复用 1431 行管理大表单**：见 E01=exclude，有效诉求由 E02 承接。
- **R9 低代码 Form/Flow/Entry/Integration 套件整体迁入**：不整体吸收；G 已有 forms/entries/actions 相关域按既有规划演进，仅观察"触发器—步骤—运行历史"编排 UX。
- **R11 直接以 Casdoor 外部 SDK 仓库作为本项目 SDK**：不引用（版本/许可/维护状态 L5）；多语言 SDK 基于自有 OpenAPI（路由声明生成，ADR-012/022）生成并做兼容性测试。
- **NCI（国家网络身份认证）**：遵守 AGENTS §5 与不变量——仅规划态（AUTH-077～080），未获显式指令前不在代码/契约/注册表/前端落地；本 intake 所有身份类建议（A02/A07/A26 等）均不构成 NCI 落地授权。
- **Casdoor ee/ 目录代码与素材**：许可边界未核实（L5），默认不复制、不移植；所有"借鉴"均指产品模式与交互，在 G 自有架构上重新实现；i18n 术语参考需保留 Apache-2.0 署名合规评估（由文档/法务确认）。

---

## 5. 文档影响矩阵（只出更新清单，本轮不修改受控文档）

> 规则：可生成事实（全量字段、路由、错误码、环境变量、注册表数值）不手写，改 `contracts/`/代码后跑生成器与零差异门禁；每份 SDLC 受控文档更新必须带版本记录、责任角色、状态与上下游引用；文档集级变化写入 `CHANGELOG.md`（AGENTS 不变量 7/8）。下表"时机"对应 §6 切片。

### 5.1 需求、验收与前端设计

| 文档（仓库相对路径） | 预计更新点（清单，非已批准文案） | 触发项 | 时机 | 责任角色 |
|---|---|---|---|---|
| `docs/requirements/functional.md` | 注册项编排、验证码渠道、会话/设备管理、邀请码模式、访问策略、组织策略中心、字段策略、绑定自助、JIT 申请审批、审计取证/看板、备份状态、demo 体验、首次引导等需求条目与 FE 编号（现有 FE-012 可折叠侧栏在 :352，注意编号沿用不冲突） | A02/A03/A07/A23/A26/B05/B06/C05/E02/F01/F09/H06/H13/P0-1/P0-2 | 各主题批次立项时 | 产品 + 文档工程师 |
| `docs/acceptance-criteria.md` | 为上述每项与 P0 卡片补 AC（含负向/拒绝/租户隔离/脱敏/并发/幂等/降级）；通知 AC-NOTIF-001…008 证据状态回填（DES-017 §17 指向本文档 §15）；DSAR AC-PRIV-001/002 与 F2 修复证据；AC-FE-012（:1833）等既有条目联动 | 全部 include 项 + DCR-02/04/08 | 随实现同批，禁止提前写"已通过" | 测试负责人 + 文档工程师 |
| `docs/design/frontend/console.md` | 新增/修订：统一 StateView 空态/加载/错误规范、Tour 引导规范、Provider 测试连接交互、策略中心 IA、字段矩阵编辑器、会话卡片、绑定流程、审计双栏详情、安全看板、demo 入口；§8 表单宽度/帮助规范继续适用；FE-001/004/010/012/013（:59）对齐 | P0-2/P0-3/P0-4、B1–B6 | P0 批次先出交互增补 | 产品 + 前端负责人 |
| `docs/design/ux/profile-information-architecture.md`（DES-014） | §12.2 字段策略由"建议"转正式设计；会话/绑定分区与 E06/E07/A23/A26 对齐；状态升版与 approver | E02/A23/A26 | B1/B3 | 产品 + 前端负责人 |
| `docs/design/ux/auth-branding-experience.md`（DES-015） | 登录配置聚合端点（login-config/ETag 若裁决要做）、D11 细项（暗色 logo/favicon/多背景）、预览与 CSP 净化验收；与匿名 by-client-id 投影的关系 | D11/D09 间接 | B5 | 前端 + 安全 |
| `docs/design/ux/provider-unified-entry.md`（DES-016） | 批准 v1.0.4 或出 v1.1；补测试连接分级契约、SSRF/超时/审计/不回显密钥、未保存测试的审计边界、128 kind 完整度核对结果 | D09/P0-4/A07 | 切片 3 优先 | 产品 + 前后端 + 安全 |
| `docs/design/infrastructure/notification.md`（DES-017） | 批准与状态；Webhook/Slack/Teams 管理面 Provider 与二期个人 IM 绑定边界；§15 分期是否调整（新渠道插入一期还是 1.5 期）；AC 证据 | I01/P0-5（虽不在 26 项内，但是 P0） | 切片 3/4，依赖 DCR-02 核实 | 架构 + 后端 + 文档 |

### 5.2 架构、ADR、DBD

| 文档 | 更新点 | 触发 | 时机 |
|---|---|---|---|
| `docs/adr/ADR-022-*.md` | 增补"开发期基线纪元折叠"裁决（纪元编号、归档、旧账本错误码、env 确认变量），或新增专门 ADR 并在 `doc-ids.yaml` 登记 | DCR-01 | 切片 2 前完成裁决 |
| `docs/database/notification-model-proposal.md`（DBD-008） | 评审状态、与折叠后迁移纪元/V34 呈现的协调、Webhook 渠道是否需要增量表/字段、保留分组与 `lifecycle.yaml` | DCR-02/P0-5 | 切片 2/3 |
| `docs/database/db-takeover-plan.md`（DBD-007，G1–G15）、`gap-register.md`（DBD-006） | 折叠后哪些 G 项被终态基线消化、哪些保留（G7/G9/G10/G12 等），逐项附证据；OPEN-API-122 命名漂移 | DCR-09 | 切片 2 后 |
| `docs/adr/ADR-019-distributed-rate-limit.md` | v1.1.0 批准；多实例/断连演练/阈值/告警证据回填；与 Webhook 出站重试、429 文案关系 | DCR-03/P0-3/P0-5 | 切片 3–4 |
| `docs/adr/ADR-025-*.md`（IGA JIT） | Target 态核对与 JIT 批次裁决（时效授权、回收作业、评估期判定、职责分离） | B05/B09 | B4 spec 阶段 |
| `docs/adr/ADR-027-*.md`（自适应认证）、`contracts/registries/open-items.yaml`（OPEN-API-108） | 验证码动态触发/绑定重认证只对接既有风险/step-up 规划，不替代其闭环；状态按证据更新 | A07/A26 | B1/B3 |
| `docs/adr/ADR-034`、`ADR-035`、`ADR-037`、`ADR-039`、`ADR-040`、`ADR-043`、`ADR-044`、`ADR-041`（文件名 ADR-045） | 分别对应 AI 边界/JIT 支付边界/Provider 注册表/上下文边界/会话主键/Provider 权限键/品牌净化/通知编号裁定；仅在对应批次变更时升版，**不为本 intake 批量改 ADR** | 各批次 | 按批次 |
| 可能新增 DES/ADR | 邀请与入驻编排、组织策略中心、安全看板、demo 数据集挂载机制、JIT spec（优先复用现有 ID，新增必须登记 `doc-ids.yaml` 与版本记录） | A03/C05/F09/H13/B05 | 立项评审时 |

### 5.3 注册表、Schema、生成物与治理

| 位置 | 更新点 | 门禁/生成物 |
|---|---|---|
| `contracts/schema/*.yaml`（如 `20_identity.yaml`、`30_authz.yaml`、`80_governance.yaml` 等，以实际域为准） | 邀请码配额/模式、字段策略、会话投影（优先只读）、审计留存增量、JIT 时效、品牌细项、Webhook 配置等——**全部在 DCR-01 折叠 C2 之后或显式纳入重基线**；demo 数据集不属结构 schema | `python3 scripts/gen_schema.py`；`check-migrations.sh`、`check-schema-parity.py`、`check-generated-zero-diff.sh`；生成 `db/postgresql/`、`internal/bootstrap/schema_sql/`、`db/rollback/` 与前端类型；禁手改生成物 |
| `contracts/registries/permissions.yaml` | 邀请码管理、策略中心分组、会话强制下线、绑定管理、JIT 审批、审计详情/看板、导入导出、Webhook 管理等权限点 | `gen_registry_md.py --check`、前端 `gen_frontend_registry.py --check`、`check-openapi-contract.sh` |
| `contracts/registries/events.yaml`、`notification-events.yaml` | 邀请核销、绑定/解绑、JIT 申请/审批/回收、Webhook 投递、看板指标等事件与通知策略（L1–L4、必达、频控） | 事件/通知生成物、`check-registry-sync.py --strict` |
| `contracts/registries/provider-kinds.yaml`、`provider-fields.yaml` | hCaptcha/Turnstile/Altcha、Webhook/Slack/Teams 等 kind 与字段；测试连接能力标记 | `check-provider-kinds.py`、provider 注册表生成物、DES-016 同步 |
| `contracts/registries/env.yaml` | 折叠确认变量（`CONFIRM_BASELINE_FOLD`、`EXPECT_DATABASE_NAME` 为 DBA 拟名，待裁决）；demo profile 变量；验证码/看板/备份相关变量（按需） | `gen_env_vars.py` 重生成 `.env.example`，`check-registry-sync.py --strict` |
| `contracts/registries/errors.yaml` | 邀请配额/正则、绑定最后方式、访问控制阻断、Provider 测试分级、JIT 审批/时效、导入校验等错误码 | `docs/generated/errors-registry.md`、`route.WriteError` 契约、错误码单一源 ADR-042 |
| `contracts/registries/state-machines.yaml`、`lifecycle.yaml`、`slo.yaml`、`limit.yaml`、`known-red.yaml`、`open-items.yaml`、`doc-ids.yaml` | 邀请码/JIT 状态机；通知/审计保留分组；看板与投递 SLO；限流阈值；known-red 基线（不得静默调高）；开放项按 close_condition 证据关闭；新文档 ID 与 ADR-041/045 编号裁定 | 对应 `docs/generated/*-registry.md` 与 `gen_traceability.py`；关闭开放项必须附证据 |
| `openapi/openapi.yaml`（生成段） | 所有新/改端点（会话、邀请码、字段策略、JIT、聚合看板、Provider 测试、Webhook、导入导出）；`/messages/*` 委托化后标 deprecated | 路由声明生成；`check-openapi-contract.sh`；Scalar 预览 |
| `docs/traceability-matrix.md`、`docs/generated/`（registry/database 字典等 20 个生成文件） | 需求—设计—代码—测试—注册表追溯；数据库字典随 schema 重生成 | `gen_traceability.py --check`、`gen_database_dictionary.py --check`、`gen_registry_md.py --check`、`check_sdlc_docs.py --root docs`、`verify-docs.sh` |
| `CHANGELOG.md` | 每个切片/批次的文档集级与能力变化、门禁基线调整（必须附证据）、折叠与纪元变更 | 文档门禁 |
| `docs/release/acceptance-report.md` | F7/F8/F1/F2 远端核实与复验结果；operation 覆盖率现状；P0/P1 批次验收记录（正式测试报告走 `docs/release/test-report`，过程材料放 `.trae/documents/` 或共享盘，不入 `docs/` 根） | 证据齐备才更新状态 |
| `docs/operations/{deployment,runbook,backup-and-dr,rollback,incident-response}.md` | demo profile、折叠顺序与回滚演练、Redis 断连演练、备份恢复演练、Webhook 出站运维 | `verify-docs.sh`；演练证据 |
| `web/src/shared/i18n/`（四命名空间 + help `descriptions.json` 与生成语言） | P0 错误/空态/Tour 与各批次 zh-CN/zh-TW/en 文案；help 源更新后 `gen-help-locales.py` | `check-i18n-keys.py`、help 零差异、前端全套门禁 |
| `AGENTS.md`（工作区操作契约） | **仅当**裁决改变种子数据集机制、折叠纪元契约或启动开关语义时，在同一变更中同步修订（如 demo 数据集挂载、新 env 变量、§4.3 开关表）；本轮不动 | 与代码/注册表同批评审 |

### 5.4 影响矩阵使用注意

- 本表是**更新计划**，不是已完成事实；任何文档状态升为"已批准/已关闭"都要以评审记录、测试证据或正式裁决为准（AGENTS 不变量 8/9）。
- 三套 G/F 编号在更新 `doc-review-plan.md` 门禁表、验收报告与折叠材料时必须加命名空间（§0.2），建议文档工程师在 RTM 中增加"编号命名空间"说明列或锚点。

---

## 6. 实施切片、顺序与验收门禁（不要一次铺开 26 项）

### 6.1 切片总览

| 切片 | 目标 | 主要内容 | 与 Plan A 折叠关系 | 建议周期口径 |
|---|---|---|---|---|
| **切片 0：核实与清账** | 消除 L5 关键不确定性 | 完整克隆 fetch 远端；核对 `378c0b8`/`43f4ec2`/`1a8d1d94` 拓扑；核实 F7/F8/F1/F2 远端修复与测试；盘点 DES-014/015/016/017 与通知 AC 代码落地度；核对 `app_form_config`/`app_network_config`/会话/绑定现状字段；通读 Phase0 评审 v1.1 与 DBA 材料 | 为折叠与 P0 排期提供事实 | 第 0 迭代前段（只读） |
| **切片 1：测试清障 PR** | 修复确定性红测试，满足 G1/G2 | F1 scopeauthorizer 清理改有序 DELETE/owner DSN；F2 DSAR 注入 fake clock 并保留 409 负向断言；均为 test-only（F2 若需生产构造函数微调需架构批准） | G1/G2 是 C2 硬门；修复可在折叠分支外独立 PR | 第 0 迭代 |
| **切片 2：Plan A 折叠（架构/DBA 主导）** | 开发期基线重冻结 | C1 archive-only（可与切片 1/3 并行）→ G3 干净环境 → G4 全量证据 → G5 GHA/分支保护证据 → C2 结构重基线 → C3–C5 种子/账本/文档/镜像与门禁；数据等价矩阵与回滚演练 | 本切片即 DCR-01 本体；**C2 前冻结一切 Schema 变更** | 第 0–1 迭代，按架构/DBA 节奏 |
| **切片 3：P0 开箱体验** | 6 张 P0 卡片（§1） | 顺序建议：P0-3（纯前端/文案，零 Schema，可最早）→ P0-4 核对收尾与测试连接 → P0-1+H13 裁决与 demo profile/数据集 → P0-2 Tour → P0-5 视通知内核证据插入；P0-6 证据贯穿全程 | P0-3/P0-2 前端可与 C1/C2 并行；P0-1/P0-4/P0-5 涉 Schema/注册表的部分排在 C2 后或显式纳入重基线 | 1–2 个迭代（对标报告 P0 口径） |
| **切片 4：P1 身份与账号** | B1 + B3 | A02、A07、A23/E06；E02、A26/E07 | 在折叠后基线开发，避免迁移冲突 | 1–2 迭代 |
| **切片 5：P1 入驻与组织策略** | B2 | A03/C04、B06、C05、H13 演示数据演进 | 邀请码等 Schema 变更走新纪元 structure:V2+ | 1 迭代 |
| **切片 6：P1 审计与运营** | B6 + B7 持续 | F04（可提前小步）、F01、F09；G09 三语打磨随各批 | 审计留存若涉 Schema 同走 Schema 流 | 1–2 迭代 |
| **切片 7：P1 授权与韧性** | B4 + B8 | B05/B09（先 spec/ADR 增量与安全评审，L）；H06 备份核对→脚本→演练 | JIT 时效字段/作业与 outbox 调度受 OPEN-API-105/106 约束 | 1–2 迭代（可拆分） |
| **观察池按需** | B5/B9/B10 | D11 可在切片 3 后提前到 B5 首项（品牌细项）；C06/G10、D12、J10 按客户证据立项 | 均需独立 spec/裁决 | P2/按需 |

> 排序理由：① 先证据后开发（切片 0–2），避免在未验证远端状态与被冻结的结构基线上堆叠工作；② P0 中零 Schema/纯前端与文案项先行，快速改善首次体验；③ 身份/账号批次复用已有会话、绑定、Profile、Provider 资产，风险可控且体验收益直接；④ 邀请/策略批次依赖折叠后稳定迁移链与通知邮件；⑤ JIT 工作量与安全风险最高，必须 spec 先行，不进入首批；⑥ 品牌、导入导出、AI 交互属增强/观察项，不与 P0 抢资源。

### 6.2 每切片统一验收门禁（按变更类型取最小集，详见 AGENTS §6）

1. **通用后端**：`go build ./... && go vet ./... && go test ./...`；`bash scripts/check-layers.sh`；`bash scripts/check-module-boundaries.sh --strict`。
2. **真实 PG 集成**：隔离新建库 + 非 superuser 角色，`POSTGRES_TEST_DSN`/`APP_DATABASE_URL`/`MIGRATION_DATABASE_URL` 显式指向并 `SELECT current_database()` 核对；共享 DSN 时 `-p=1` 串行；G3/G4 按 DCR-04 归档完整日志与汇总。
3. **Schema/迁移**：`check-migrations.sh`、`check-schema-parity.py`、`check-generated-zero-diff.sh`；种子变更加 `sync-seed-mirror.sh`、`validate_schema_replay.sh`（两次 replay）、`verify_startup_scenarios.sh` 四场景。
4. **契约/注册表**：`check-registry-sync.py --strict`、`check-openapi-contract.sh`、`gen_env_vars.py`、`gen_frontend_registry.py --check`；权限/错误/事件/状态机/ID 同步登记。
5. **前端**：`pnpm --dir web typecheck && pnpm --dir web lint && pnpm --dir web format:check`；`pnpm --dir web test --run`、`test:coverage`、`build`；`check-i18n-keys.py`、help 生成零差异、`check-ui-wiring.py`、`check-form-detail-patterns.py --strict`、`check-frontend-coverage.py`。
6. **文档/治理**：`python3 scripts/check_sdlc_docs.py --root docs`、`gen_registry_md.py --check`、`gen_traceability.py --check`、`gen_database_dictionary.py --check`；`SQL_CHECK_DSN=... RUN_CODE_CHECKS=1 bash scripts/verify-docs.sh`；`CHANGELOG.md` 与版本记录齐备。
7. **E2E（需要时）**：真实后端 + 隔离库 + 显式测试限流覆盖，`ENABLE_E2E=true`、`E2E_USERNAME=admin`、`E2E_PASSWORD` 使用测试口令（禁止使用生产口令/真实凭据）。
8. **安全专项**：租户隔离与拒绝路径、凭据脱敏哨兵、SSRF、可信代理、CSP/净化、并发核销/幂等、最后验证方式保护、审计不可篡改——每项在对应卡片已列 AC，测试负责人不得让必需 AC 以 SKIP 充数。
9. **提交卫生**：本轮不提交；后续实施时提交按切片拆分（如折叠 C1–C5、test-only PR、功能 PR 分离），不 `--no-verify`、不 push 远端除非用户明确要求；离开 Git 仓库时保持有效本地分支，不遗留 detached HEAD。

### 6.3 建议的首批范围（给团队助理/父 Agent 的一句话版本）

- **立即（只读/协调）**：架构师评审本 intake 与共享盘折叠 v1.1/Phase0 v1.1/DBA 材料；文档工程师裁定 ADR-041/045 编号与 DBD-008 引用歧义；测试/后端执行切片 0 核实与 F1/F2 修复。
- **第一批可落地产品项（折叠并行/之后）**：**P0-3 错误+空态+引导文案专项**、**P0-4 Provider 统一入口收尾与测试连接分级（D09）**、**P0-1+H13 一键 demo profile 与合成演示数据集（挂载机制先裁决）**、**P0-2 首次登录 Tour**；**P0-5 Webhook/Slack/Teams 视通知一期 AC 落地证据排期**。
- **第一批 P1 主题（P0 后）**：B1（注册编排/验证码/会话设备，A02/A07/A23/E06）与 B3（字段策略/第三方绑定，E02/A26/E07）。
- **明确不在首批**：B05/B09 JIT（L，spec 先行）、品牌细项与主题工具（B5）、导入导出（D12）、MCP 审批（J10）、备份产品化代码（H06 先做只读核对与演练）、全部不吸收项（§4）。

---

## 7. 外部输入、交接与未验证边界

### 7.1 共享盘输入（架构师/文档工程师后续直接读取；这些是共享盘绝对路径，不是工作区链接）

| 输入 | 绝对路径 | 用途 |
|---|---|---|
| 对标报告（本 intake 上游，已复制） | `/trae/shared/agv2_ed8fcf5be45060b3f2abcf8dd5531d67d511935f/casdoor-design/casdoor-product-benchmark.md` | 133 功能点决策、26 项清单、R1–R12、证据索引与未验证边界 |
| 本 intake 共享副本 | `/trae/shared/agv2_ed8fcf5be45060b3f2abcf8dd5531d67d511935f/casdoor-design/P0-P1-DESIGN-INTAKE.md` | 本文 |
| 折叠正式设计 v1.1（+HTML） | `/trae/shared/agv2_8e3b497a4e78b1e738268ffab9524738d7379bb3/fold-design/dev-baseline-fold-design-v1.1.md`（同名 `.html` 同目录） | DCR-01 C1–C5、新纪元编号、归档与账本 |
| Phase0 架构评审 v1.1（v1.0 同目录） | `/trae/shared/agv2_8e3b497a4e78b1e738268ffab9524738d7379bb3/phase0-review/db-plan-a-fold-phase0-architecture-review-v1.1.md` | Conditional Pass、G1–G5、F1/F2/F-06 |
| DBA 硬化材料目录 | `/trae/shared/agv2_77cc8ee28a9ff72574e7f8202cb726ba2d6f8b87/db-hardening-20261221/` | `PLAN-A-IMPACT-INVENTORY.md`、`V35-DELTA-SUMMARY.md`（sha256 `6cbbee08cb2b8beda9d35f0aab3b2ac401b9f0140bd3dddc2ab3eb6fe0f9594a`）、`MIGRATION-CONSOLIDATION-PLAN.md`、`M003-M004-REMEDIATION-TICKETS.md`、`CHANGE-MANIFEST-draft.md`、bundle 与 `logs/` |
| 其他团队交接（只读参考） | `/trae/shared/agv2_c1bbee…/p0/p0-develop.bundle`、`…/notification-refactor/*.bundle`、`…/integration/final-release-pushed.bundle`；`/trae/shared/agv2_a1aafc…/integration/docs-security*.bundle`；`/trae/shared/agv2_ea3d1b…/e2e-handoff/report.md` | 可能含远端修复/通知重构/E2E 证据；使用前必须在隔离环境核验 bundle 内容与签名/来源，不直接合并 |

### 7.2 给架构师的交接问题清单（需裁决）

1. Plan A 折叠与 DBD 编号：确认"折叠 DBD-008"是否为误记（当前 DBD-008=通知模型）；确认折叠是增补 ADR-022 还是新 ADR；`CONFIRM_BASELINE_FOLD`/`EXPECT_DATABASE_NAME` 变量命名与 `ALLOW_SCHEMA_RESET` 登记缺口如何处理。
2. 折叠纪元中通知 V34（DBD-008）的呈现：随旧链归档后在新 structure:V1 终态中直接包含通知表，还是保留独立 V2+ 迁移；DCR-02 通知一期 AC-NOTIF-001…008 的真实落地度与 P0-5 渠道插入时机（一期内/1.5 期/二期）。
3. P0-1 演示数据机制：方案甲（独立 `deploy/demo`/`db/demo` 可选数据集 + 新加载机制，需修订 AGENTS 种子契约）还是方案乙（扩展唯一允许的 `db/seeds/V1`，所有 `-seed` 环境获得演示数据）；或第三种 compose 初始化容器方案。
4. P0-4 未保存凭据测试连接的审计与不入库边界、SSRF 出站允许列表策略。
5. JIT（B05）是否复用 tickets + authz 时效字段、回收作业与评估期判定的责任边界（OPEN-API-105/106）。
6. 品牌 custom_js 的租户可用性默认值（安全默认值变更需单独批准）。

### 7.3 给文档工程师的交接动作

1. 按 §5 矩阵建立文档更新任务并挂到 `doc-review-plan.md` 既有 G1–G8 门禁与责任人；不要在本 intake 之外手抄注册表数值。
2. 裁定并处理 ADR-041（文件名 ADR-045）/ADR-045 ID 缺号的一致性；核对 `doc-ids.yaml` 与 document-control 编号规则。
3. 所有 DCR 状态保持"未关闭/目标态"直到证据到位；远端 `1a8d1d94` 的 F7/F8/F1/F2 在 fetch 复验前不得写入验收报告为已修复。
4. 本文件是过程交接物，**不放入 `docs/` 受控目录**；工作区根与共享盘、`artifacts/` 三副本交付（见 §7.4）。

### 7.4 交付物与校验

| 副本 | 路径 | sha256 | 行数 |
|---|---|---|---|
| 工作区可见根（规范名） | `/workspace/P0-P1-DESIGN-INTAKE.md` | 以交付回复实测值为准（文件自哈希无法自包含于自身内容） | 659 |
| 工作区可见根（用户示例小写名，同内容副本） | `/workspace/p0-p1-design-intake.md` | 与规范名副本同内容、同 sha256 | 659 |
| 注册工作区持久副本 | `/workspace/guliangiam-m27pyg25/artifacts/P0-P1-DESIGN-INTAKE.md` | 三处副本 `sha256sum` 必须一致，实测值见交付回复 | 659 |
| 共享盘副本 | `/trae/shared/agv2_ed8fcf5be45060b3f2abcf8dd5531d67d511935f/casdoor-design/P0-P1-DESIGN-INTAKE.md` | 同上；架构师可用 `sha256sum` 复验 | 659 |
| 上游对标报告共享副本 | `/trae/shared/agv2_ed8fcf5be45060b3f2abcf8dd5531d67d511935f/casdoor-design/casdoor-product-benchmark.md` | `b299716e3651fbbf5ac7291e124a611d8d00679e0b884aa128e438509c3eb641` | 481 |

> 持久性说明：本沙箱 `/workspace` 根目录已在 2026-12-21 21:50 与 2026-12-22 00:11 两次随环境重建被清空（`guliangiam-m27pyg25/artifacts/` 与共享盘存活）。因此本交付采用"工作区根可见副本 + artifacts 持久副本 + 共享盘交接副本"三处备份；若工作区根链接失效，以 artifacts 与共享盘副本为准（sha256 一致即同一版本）。

### 7.5 未验证边界汇总（禁止当作已验收事实）

1. 远端 `develop=1a8d1d94`/`main=43f4ec2` 与本地 `378c0b8` 的拓扑及 F7/F8/F1/F2 修复内容（仅 ls-remote 与提交标题，L5）。
2. Phase0 评审 v1.1、折叠设计 v1.1、DBA 材料均为共享盘 L4 输入，本轮未独立复跑其命令/日志，未执行折叠。
3. DES-017 通知一期 AC-NOTIF-001…008 的代码落地度（文档自述未执行）；DES-016 128 kind 测试连接完整度；DES-015 login-config 聚合端点；`app_form_config`/`app_network_config` 字段明细（L4 待 L1 复核）。
4. G1–G5 当前满足度、GHA run 与分支保护设置、真实 PG18/Redis8 全量集成结果（本轮未运行）。
5. H06 现有备份脚本/演练能力（仅知 `scripts/` 未见命名文件，可能由 `deploy/` 或运维流程承担）。
6. Casdoor `ee/` 目录、外部 SDK、第三方厂商条款与许可（L5）；所有 Casdoor 引用均为只读产品对标，未对任何 Casdoor 服务进行扫描或探测。
7. 本文工作量（S/M/L）为产品侧相对估算，需架构师/全栈工程师结合折叠排期与代码现状校准；不构成工期承诺。

---

*本 intake 由产品原型师角色于 2026-12-22 编制，仅做设计 intake 与交接台账：未修改 guliangiam 产品代码与受控文档，未执行 git add/commit/push；Casdoor 仓库保持只读。*

