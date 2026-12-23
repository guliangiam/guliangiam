# P0/P1 架构设计：开箱体验批次、身份/入驻/审计/JIT 首批切片与已裁决设计收尾

| 项 | 值 |
|---|---|
| 文档 ID | GL-IAM-REVIEW-P0P1-ARCH-DESIGN-20261222（过程设计报告，非 SDLC 受控文档；不入 `docs/`，按 AGENTS §5 放工作区根并归档共享盘） |
| 版本 | v1.0（2026-12-22，架构负责人） |
| 状态 | 只读设计/待评审；**不构成代码、Schema、迁移、注册表或受控文档的实际修改** |
| 输入 | ① Casdoor 对标报告 `casdoor-product-benchmark.md`（L4）；② `P0-P1-DESIGN-INTAKE.md`（L4，含 DCR-01…10 与 26 项处置）；③ Plan A 折叠设计 `dev-baseline-fold-design-v1.1.md`（L4）；④ 本仓库工作区快照 `b3e758b8` 的 L1/L2/L3 复核 |
| 关联前置 | Phase 0 架构复审 v1.1（Conditional Pass，G1–G5 门；共享盘 `…/phase0-review/db-plan-a-fold-phase0-architecture-review-v1.1.md`，sha256 `eeced1e2…071f`） |
| 纪律声明 | 全程未改产品代码/受控文档、未 commit/push/merge；证据分级沿用 intake §0.1（L1 代码命令 / L2 契约注册表 / L3 受控文档 / L4 交接材料 / L5 未验证）。凡触 Schema、权限默认值、安全默认值、破坏性 API 删除者均显式标注「需单独批准」 |

---

## 0. 执行摘要：七条架构裁决（先给结论）

1. **总时序不变：先清障（G1–G5）→ 再折叠 C2 → 结构类 P0/P1 切片。** C1 归档、纯前端/文案/compose/测试修复与只读设计可以并行；任何 `contracts/schema/*.yaml`、`db/` 迁移、会引发 OpenAPI/生成物重生成的注册表增量，合并窗口排在 **C2 结构重基线完成之后**，或经架构+DBA 显式纳入重基线声明（默认不纳入，见 §8 泳道）。
2. **P0-1 演示数据机制裁决＝方案甲（独立可选数据集）＋混合加载器**，不选方案乙扩展 V1 种子；且数据集采用「静态主数据 SQL + 链式/状态数据走 API 场景脚本」的混合形态，不新增种子版本、不动不可变 V2、不进 `schema_migrations` 账本（专章 §5）。
3. **P0-2 Tour 不新建框架**：`web/src/shared/ui/GuidedTour/GuidedTour.tsx` 已存在（antd `Tour` 封装、localStorage 完成态），但全仓**零消费**；本批做配置化步骤、真实数据完成判定与顶栏重放入口。完成态 v1 用 localStorage 并在文档标注「非跨端」，不新增用户偏好表（§2-P0-2）。
4. **P0-3 先立 StateView 组件族与错误文案映射**：仓内已有 `ErrorAlert`、`QueryErrorResult`、`Loading/`、`GlobalErrorBoundary` 等零件但无统一空态/三态族；本批组装而非另造，纯表现层，不改错误码与 `WriteError` 契约（§2-P0-3）。
5. **P0-4 统一入口与测试连接的「后端主干已存在」**：`POST /api/v1/providers/{id}/test-connection`（权限 `providers:write`）、`internal/app/providers/test_connection.go` 与五种 `connection_capability.go` 模式已落地（L1）。本批是**安全加固、分级归因、未保存临时凭据测试裁决与 DES-016 批准闭环**，不是从零建端点（§6）。
6. **P0-5 Webhook/Slack/Teams 有条件并入本期，但合并排在 C2 之后**：三渠道要扩 `internal/domain/notifications/channel.go` 闭集与 `80_governance.yaml` 的 CHECK 枚举，属 Schema 声明层变更，按裁决不挤进折叠 C2，作为折叠后**首个 structure:V2 增量**；前置是先对已落地的通知可靠性内核（`notificationledger` 的 `FOR UPDATE SKIP LOCKED` 领取/租约回收/fencing、worker 退避/死信、15+6 个测试函数）做 AC-NOTIF 证据核验切片（§6）。
7. **文档 ID 歧义最终裁决（不能将错就错）**：
   - `GL-IAM-DBD-008` **正确归属就是通知数据模型**（`docs/database/notification-model-proposal.md`，v1.3.0 in_review），**与 Plan A 折叠无关**；折叠的结构权威是 **ADR-022 + GL-IAM-DBD-004（物理模型）+ `contracts/schema/` 终态 + 折叠设计 v1.1**。不存在「折叠 DBD-008」。
   - 通知 ADR 的**正确 ID 是 `GL-IAM-ADR-045`**；`GL-IAM-ADR-041` 的正确归属是 **querykit 持久层抽象**（`docs/adr/ADR-041-querykit-persistence-abstraction.md`，2026-12-20 首分配，CHANGELOG 与威胁模型/RTM 均可证）。当前仓库处于「同 ID 两文件 + 注册表错映」的半成品撞车状态，必须按 §4.2 清单纠正，不得把通知文件内部 ID 保留为 041。

**P1 不一次铺开 26 项**：本设计只冻结五个主题批次的**首批可实施切片**（P1-A 身份/会话、P1-B 入驻/访问策略/策略中心、P1-C 审计脱敏/取证、P1-D JIT 先 spec 后代码、B7 三语横切），其余进入波次表与观察池（§3）。

---

## 1. 架构师 L1 复核：相对 intake 的七项事实增量（影响设计）

> 下列均为本轮在 `/workspace/guliangiam-epzqj76c`（HEAD `b3e758b8`，工作树干净）直读得到，修正/细化了 intake 基于 L4 的若干前提。

### 1.1 ADR 编号撞车是「同 ID 两文件」，且 ID 门禁存在反向盲区

- `contracts/registries/doc-ids.yaml:180-183` 只有 `GL-IAM-ADR-041` 条目，其 `path: docs/adr/ADR-045-notification-channel-orchestration.md`；注册表**无** `GL-IAM-ADR-045` 条目（ADR 段到 044 后直接进入 DBD 段）。
- `docs/adr/ADR-045-notification-channel-orchestration.md:1-18` front matter 与 H1 **均自称 `GL-IAM-ADR-041` / `# ADR-041：…`**（v1.0.1 draft，baseline `9b93ddaf`）。
- `docs/adr/ADR-041-querykit-persistence-abstraction.md:1-21` front matter **同样是 `doc_id: GL-IAM-ADR-041`**（v1.0.0 draft，baseline `e62079af`）。
- `docs/adr/README.md:21,25,82,86` 已按「ADR-041=querykit、ADR-045=通知」列索引，并记载「通知线原 ADR-041 因编号撞车重编号」；但同文件 :90 残留「其关联设计为 DES-010 与 DBD-006」旧口径。
- `docs/architecture/technology-decisions.md:30,105` 残留「ADR-041 通知渠道编排」标签（链接已指向 ADR-045 文件）；`docs/design/infrastructure/notification.md:51` 版本表记录「DES-010→DES-017、ADR-041→ADR-045、V33→V34」的合并重编号；`CHANGELOG.md:477-478` 记录 2026-12-21 合并时声明「doc-ids（116 active）与追溯矩阵重新生成」，但当前快照的注册表/文件内部并未完成该重编号——**声明与现状不符，属合并遗漏**。
- `python3 scripts/check-doc-ids.py` 当前 **RC=0（116 条/116 份，七条断言通过）**。读码确认盲区：脚本以 `glob docs/**/*.md` 收集 `doc_id→path`（`check-doc-ids.py:40-56`），**同 ID 两文件时 dict 后写覆盖**；断言四只校验「注册表条目 path 上的文件 front matter 与登记 ID 一致」（登记 041→ADR-045 文件，该文件恰好自称 041，故通过），断言五只查「未登记的 doc_id」，**不查两个文件共用同一 doc_id，也不查登记 path 与文件实际 doc_id 的双向 1:1**。这是门禁缺陷，需随文档修复一并加固（§7 文档包 W-09）。

### 1.2 通知可靠性内核不是纯目标态：租约领取/回收/fencing 与大量单测已在代码中

- 领域闭集确为 8 渠道：`internal/domain/notifications/channel.go:5-34`（inapp/email/sms/wechat_official/wecom_app/dingtalk/lark/qq），无 webhook/slack/teams；CHECK 约束在 `contracts/schema/80_governance.yaml:650-664`（`notification_templates.channel`）。
- 投递状态机 `internal/domain/notifications/delivery.go:21-46` 含 `pending/processing/sent/retry_wait/unknown/failed/dead/suppressed` 与终态；`Delivery` 含 `Attempts/MaxAttempts/LeaseExpiresAt/DeadAt`。
- 基础设施 `internal/infra/postgres/notificationledger/sql.go:125-146` 已实现 `FOR UPDATE SKIP LOCKED` 领取、过期租约 `ReclaimExpired`（同样 SKIP LOCKED）、:173/:187 带 `locked_by + revision + status='processing'` 的 **fencing 确认**；`internal/app/notifications/worker.go:33-41,158-287` 实现两段式领取、回收、错误分类（dead/unknown/retry）与退避。
- 表已在终态 Schema：`80_governance.yaml:843-906`（`notification_deliveries` 租约列与 `ck_..._lease_pair`、部分租约索引；`notification_delivery_attempts` 的 `uq_..._delivery_attempt` 唯一键、错误分类 CHECK、org 索引）；迁移 `db/postgresql/V34__notification_channel_bindings_notification_channel.sql` 存在（即 CHANGELOG 所述撞车 V33 重编后的 V34）。
- 测试：`internal/app/notifications/worker_test.go` 15 个 `Test*`、`reconcile_test.go` 6 个；另有 `publisher_regression_test.go`、`quota_test.go`、`tenant_guard_test.go`、`seed_templates_test.go`、`mark_read_*` 等；`internal/infra/postgres/notificationledger/sql_test.go` 与仓储测试存在。**但未发现 `//go:build integration` 标签的通知 PG 并发/租约实跑测试**，且 worker 自述与 DES-017 §17「全部目标验收、未执行」的文档口径滞后于代码——AC-NOTIF-001…008 的真实证据仍需 G3/G4 干净 PG18 环境取得（L5 不变），不得仅凭单测宣称 AC 关闭。

### 1.3 Provider 统一入口与测试连接端点已存在，P0-4 是加固/分级而非新建

- 路由 `internal/transport/http/api/v1/providers/routes.go:73-80`：`POST /api/v1/providers/{id}/test-connection`，权限 `providers:write`。
- 用例 `internal/app/providers/test_connection.go:29-86`：校验可信 `organizationId` 后委托 unified 服务；邮件实现真实 SMTP 拨号/TLS/认证探测但不发信。
- 能力模式 `internal/app/providers/connection_capability.go:10-57`：`http_probe / smtp_auth / alibaba_sms_auth_probe / idv_auth_probe / structural_only`，按类别区分真实探测与仅结构校验，避免无上游 kind 假报成功。
- 前端统一列表 `web/src/pages/providers/ProvidersPage.tsx:141-147` 已聚合验证码/通知/人脸识别三类；`provider-kinds.yaml:70-74` **已存在 `slack` kind（`subsystem: legacy`）**，但该 slack 属社交/旧 Provider 体系，与 P0-5 拟新增的「通知渠道 slack」不是同一枚举面，需在设计中明确映射/复用关系，避免双轨（§6.4）。

### 1.4 GuidedTour 组件已存在但零消费；无统一 StateView 族

- `web/src/shared/ui/GuidedTour/GuidedTour.tsx`（含 `index.ts`）：封装 antd v6 `Tour`，props `{tourId, steps}`，localStorage 键 `guliangiam-tour-completed`（JSON 字符串数组，按 tourId 记忆），含步骤计数器；**全仓除自身目录外无任何 import/消费方**（grep L1）。
- `web/src/shared/ui/` 现有可组装零件：`ErrorAlert.tsx`（含 stories/test）、`QueryErrorResult.tsx`（含 test）、`Loading/`、`GlobalErrorBoundary.tsx`、`StateTag.tsx`、`AsyncSearchSelect` 等；**无** `StateView/EmptyState` 统一组件，空态目前散落在各 `CrudListPage`/表格内。
- i18n 为 14 语言目录（de/en/es/fr/ja/ko/pl/pt/ru/tr/uk/vi/zh-CN/zh-TW），四命名空间与 `shared/i18n/help/descriptions.json` 机制沿用 AGENTS 前端流。

### 1.5 种子已含 `demo-user` 合成演示行；compose 已内置 PG18/Redis8 与 dev profile

- `db/seeds/V1__guliangiam_seed_init.sql:47-92` 写内置组织/区域/租户身份/实例/应用与 built-in 管理员；**:94-149 已创建 `demo-user` 并填充 `user_profiles/user_credentials/user_collections/user_financials/user_mfa_methods/user_identities/custom_attribute_definitions`**，全部 `ON CONFLICT DO NOTHING` 幂等，使用合成占位数据。即「方案乙污染」的一个既成事实是：**所有 `-seed` 环境本来就会得到一个 built-in 组织内的 demo-user 个人资料演示行**；但不存在独立 `demo` 租户/组织，也没有应用/Provider/角色组/审计/通知/邀请等场景闭环。
- 种子镜像 `internal/bootstrap/seed_sql/V1__...sql` 由 `scripts/sync-seed-mirror.sh` 强制字节一致；`V2__admin_profile_enrich.sql` 为不可变 data-enrich；`internal/bootstrap/migrate.go:133-232` 按结构→data:V1→data:V2 顺序执行并写 `schema_migrations(kind,version)`。
- `docker-compose.yml`：`db` 服务 `postgres:18-alpine`（:69-94）、`redis` 服务 `redis:8-alpine`（:107-135）、`app`（:151 起，`AUTO_MIGRATE/AUTO_SEED` 默认值在 compose 内为 true，:185-189；生产应由 env/部署覆盖）、`app-dev` profile `dev`（:250-251）；数据卷 `guliangiam-pgdata` 等已声明。**当前无 `demo` profile、无 demo-init/seed 作业服务，Makefile 无 demo 目标。**

### 1.6 审计取证的存储现实：`records.metadata JSONB` 承载 diff，无独立请求/响应体列

- `contracts/schema/60_audit.yaml:1-80`：`guliangiam.records` 列含 `actor_id/action/resource_type/resource_id/ip/user_agent/surface/request_id/trace_id/metadata JSONB/chain_id/chain_seq/prev_hash/entry_hash` 等；**没有** request_body/response_body 专用列。F01 双栏取证首期应基于 `metadata`（变更 diff、风险分等）+ request_id/trace_id 关联；若产品坚持留存完整请求/响应体，属于**新增 Schema 列 + 留存/加密/最小化合规评审**，排 C2 后 structure:V2，不得在 P1-C 首期假设其已存在。

### 1.7 env 登记缺口与 Plan A 拟名一致，且 `ALLOW_SCHEMA_RESET` 确未登记

- `contracts/registries/env.yaml:227-248` 有 `AUTO_MIGRATE/AUTO_SEED/BOOTSTRAP_ADMIN_PASSWORD/BOOTSTRAP_INTEGRITY_STRICT`；全文 grep **无** `ALLOW_SCHEMA_RESET / CONFIRM_BASELINE_FOLD / EXPECT_DATABASE_NAME`（与 Plan A v1.1 §13 待确认项一致）。
- Plan A v1.1 已给出折叠重置脚本口径（:434-447, :515-520, :616）：`ALLOW_SCHEMA_RESET=1` + `CONFIRM_BASELINE_FOLD=DEV-BASELINE-FOLD-20261221` + `EXPECT_DATABASE_NAME=<精确库名>`，生产拒绝、先 `pg_dump -Fc`、核对 `current_database()`。本设计不重复定义，仅在 §8 把该 env 登记列为 Plan A C5 文档/注册表闭环的一部分（不由 P0-1 演示机制代为登记）。

---

## 2. P0 六张卡架构方案

> 每卡统一给出：架构方案 / 数据 / API / 权限与多租户 / 依赖与时序 / 可实施切片 / 验收。工作量为架构师粗估（S≤0.5 人日，M≈1–3 人日，L>3 人日），以团队估算为准。所有「新增注册表/生成物」动作默认在 C2 冻结窗口外合并（§8）。

### 2.1 P0-1 评估者一键演示 profile 与合成演示租户/数据集（H01+H13）

**架构方案（裁决摘要，完整论证见 §5）**

采用**方案甲：独立可选演示数据集 + 专用加载器**，并做混合形态切分：

- **静态主数据**（组织、用户、profile、应用、角色/组、Provider 配置、策略、邀请码等）放 `deploy/demo/dataset/01_master_data.sql`（或 `db/demo/`，最终位置由文档工程师按仓内 `deploy/` 约定确认；架构师倾向 `deploy/demo/`，因为它不是迁移也不是种子链），全部固定 UUID/业务键子查询、`ON CONFLICT DO NOTHING` 幂等，风格沿用 OPEN-API-88 已批准合成占位（示例公司 / `+8613800000000` / `DEMO000000000000` / `*.example.test`）。
- **链式/派生/状态机数据**（审计链 `records`+hash 链、outbox、`notification_deliveries/attempts`、工单、DSAR、会话）**禁止裸 SQL 插入**：由 `cmd/demo-scenarios`（或 `scripts/dev/demo_scenarios.sh` 驱动真实 HTTP 登录与操作）在服务起来后通过既有 API/用例产生，保证哈希链、RLS、状态机与审计嵌入完整。首批只安排 5 个脚本场景：① demo 管理员登录+改密提示；② 创建示例应用/OIDC 客户端；③ 邀请一名成员并接受；④ 触发一次测试通知（站内信+日志/邮件型 Provider）；⑤ 产生若干审计/策略事件。
- **一键编排**：`docker-compose.yml` 新增 `demo-init` 一次性服务（`profiles: ["demo"]`，镜像复用 backend target 或 `postgres:18-alpine`+psql，`depends_on: app service_healthy`），顺序为「等待迁移/种子完成（复用 app 启动日志或健康检查）→ 加载 master_data → 运行 demo-scenarios」；根 `Makefile` 新增 `demo`（`docker compose --profile demo up`）与 `demo-reset`（**仅** `docker compose --profile demo down -v` 重建本地卷，等价全新机器；不做在线 DELETE 重置脚本，避免误连共享库）。
- **双保险安全边界**：加载器与 `DEMO_MODE` 运行时横幅均拒绝 `APP_ENV=production`；加载器要求 `CONFIRM_DEMO_LOAD=DEMO-20261222` 且 `current_database()` 名匹配允许后缀（`_demo/_dev/_verify` 或 compose 默认库名），并打印库名/角色/来源；`DEMO_MODE=true` 时前端顶栏显示「演示环境」横幅（该变量登记 env.yaml，见 §7 W-14）。
- 现有 V1 内 `demo-user` **本批不迁移、不删除**：它服务于用户详情表单联调且已在种子链/镜像/测试中；demo 租户使用**新的固定 UUID 账号**（如 `demo.admin` / `demo.member`，口令仅本地 compose 文档与启动横幅展示，复用开发哨兵 `Guliang@2026` 或 compose 变量 `DEMO_ADMIN_PASSWORD` 注入，生产哨兵 fail-fast 逻辑不受影响）。把旧 demo-user 迁入 demo 数据集属于动种子链，留到 C5 后单独裁决并走 replay，不在本批。

**数据影响**：不新增表/列（只消费 175 表终态既有实体）；不改 `contracts/schema`、不新增迁移、不改 `db/seeds/V1` 与不可变 V2、不写 `schema_migrations`；演示数据集是「迁移+种子之后」的可选 DML，由独立加载器记账（可在 `deploy/demo/.demo-applied` 本地卷或 demo 专用表记录版本——**若要建 demo 专用表则触 Schema，默认不建**，幂等由 ON CONFLICT 保证）。

**API 影响**：无新 API；场景脚本复用既有 auth/applications/invitations/providers/notifications 端点。仅新增 compose/Makefile/加载器入口（`cmd/demo-scenarios` 属运维工具二进制，分层上只做 HTTP 客户端编排，不 import internal 实现写 SQL）。

**权限/多租户**：demo 数据全部归属新建 `demo` 组织（固定 `organization_id` 与业务键 `demo` slug），INSERT 显式写 `organization_id`（AGENTS 不变量 4），并以迁移/owner 角色加载（RLS 绕过仅限维护 DSN，脚本打印角色）；场景脚本以 demo 管理员真实登录态走 API，验证租户隔离；不得在 built-in 组织内追加 demo 业务数据（既有 demo-user 维持现状）。

**依赖与时序**：
- 不依赖 C2：数据集只使用 V34 已存在的表与列（工作区当前链），**但** C2 折叠会把活动链换成 structure:V1+data:V2；因此 demo 数据集的 CI 重放验证需在 C3/C4 折叠完成后对新链再跑一次（数据集 SQL 若引用了被折叠调整的对象需同步——预期零调整，因为终态 catalog 等价）。
- 最佳载体时序：可先交付 compose+加载器骨架（C1 并行），完整 5 场景在 P0-4/P0-5 测试连接与通知内核证据核验后补齐。
- 与 G3/G4 共用隔离 PG18+Redis8 环境，但 demo 库与 G 门测试库**分库**，禁止用 demo 库跑全量 `-p=1` 集成测试（集成夹具会 TRUNCATE 业务表）。

**切片**：
- P0-1a（S）：`deploy/demo/` 目录约定 + `master_data.sql` 第一批（组织/2 用户/角色组/3 应用/1 日志型 Provider）+ 加载器守卫（production 拒绝、库名/确认变量、幂等）+ compose `demo-init` 与 `make demo`。
- P0-1b（S-M）：5 个 API 场景脚本 + 启动横幅/演示账号输出 + `make demo-reset`。
- P0-1c（S）：隔离库两次 replay 幂等、四场景启动回归不受影响、合成数据哨兵扫描（无真实手机号/邮箱/密钥形态）；折叠后新链复跑登记。

**验收**：① 全新机器 `make demo` 一条命令成功，日志含 PG18/Redis8、数据库名、迁移/种子/demo 加载结果与演示账号；② 数据集连续加载两次 RC=0 且行数不翻倍（幂等对账 SQL 归档）；③ `APP_ENV=production` 下加载器与 `DEMO_MODE` 均 fail-fast/不可用；④ `make demo-reset` 仅操作 compose 命名卷，不接受任意 DSN 的 destructive 提示；⑤ 四场景启动脚本仍 PASS；⑥ 演示口令/密钥不进前端 bundle 与生产日志（`pnpm build` 产物 grep 哨兵）；⑦ 不新增种子版本、V2 字节不变、`sync-seed-mirror.sh` 与 check-migrations RC=0；⑧ 折叠后在 structure:V1+data:V2 上新链复跑成功（C4 证据的一部分）。

### 2.2 P0-2 首次登录引导与控制台任务式 Tour（含空控制台）

**架构方案**

- 复用并启用既有 [GuidedTour.tsx](file:///workspace/guliangiam-epzqj76c/web/src/shared/ui/GuidedTour/GuidedTour.tsx)，不引入新 Tour 库；在其上加薄封装 `ConsoleOnboardingTour`（步骤注册表 + 完成判定 hook + 顶栏重放入口）。
- **步骤内容（管理员，6 步，全部深链真实路由）**：① 欢迎与租户切换说明 → ② 完成/确认组织资料（组织页）→ ③ 配置身份源/Provider（衔接 P0-4 统一入口，优先邮件/OIDC 这类可无外部依赖完成的项）→ ④ 配置登录注册策略（认证策略页）→ ⑤ 邀请首个成员（邀请页，衔接 P1-B1 之前先用现有定向邀请）→ ⑥ 发送测试通知（通知 Provider/测试连接）。改密为既有强制流程（`need_update_password=true`），不重复造步骤，只在 Tour 前置说明。
- **完成判定必须来自真实数据**：新增 `useOnboardingProgress` hook，并行调用既有列表/详情 API（organizations 资料完整性、providers 数量、invitations/members 数量、auth 策略存在性、通知通道/最近测试结果），产出每步 `done/todo/forbidden`；**不允许**用「用户点过下一步」作为完成。无权限的步骤显示「需管理员权限/申请入口」或对普通成员替换为成员清单（完善资料、绑定 MFA/Passkey——绑定动作本身随 P1-A3，本批只放入口与说明，未交付项不放假按钮）。
- **完成态存储**：v1 沿用 GuidedTour 既有 localStorage 机制（按 `tourId`：`console-admin-v1` / `console-member-v1`），在 Tour 卡片与文档明确标注「仅本浏览器、非跨端」；顶栏帮助菜单提供「重新开始引导」（清除对应 tourId）。**不新增用户偏好表/列**；跨端 dismissed 状态待 P1-A 账号偏好切片或独立 Schema 增量再走 Schema 流。
- 可访问性：antd Tour 自带键盘/关闭；遵循 `prefers-reduced-motion`（关闭动画）、焦点陷阱与 Esc；无权限步骤不渲染可点击死链。

**数据/API**：零新增；仅消费现有 GET 列表端点（需在实现前用 `surfaces.yaml`/路由声明确认每个判定调用的准确路径与权限，禁止凭记忆写 URL）。若某步所需聚合判定会产生 N+1，允许新增**只读 BFF 聚合端点** `GET /api/v1/console/onboarding-progress`（app 层编排既有查询，不写 SQL、不跨域写），但该端点涉路由/权限/OpenAPI 注册表，**默认先做前端并行调用版本**；只有当请求数 >6 或性能评审不通过时，才把聚合端点列入 C2 后切片（走 API 流 + 生成 OpenAPI）。

**权限/多租户**：所有判定调用走 client 既有可信租户头/cookie，不接受 query `organizationId`；403 步骤降级为申请/联系管理员；聚合端点（若做）必须经 scopeauthorizer 与仓储 org 过滤并补跨租户拒绝测试。

**依赖与时序**：纯 `web/` 改动 + i18n，**C2 前后均可合并**（不触契约生成物时）；最佳内容载体是 P0-1 demo 租户；P0-3 StateView 先行或同批（Tour 空控制台卡片复用）。

**切片**：P0-2a 启用 GuidedTour + 管理员 6 步静态骨架与 i18n 键（zh-CN/zh-TW/en 人工，其余回退）；P0-2b `useOnboardingProgress` 真实判定 + 权限降级 + 顶栏重放；P0-2c 成员版清单（只含已交付动作，未交付项标「即将提供」且不可点——或本批不发布成员 tourId，避免假入口）+ 组件测试/关键 E2E。

**验收**：① 新 demo 管理员首次登录自动播放，跳过/关闭后不自动弹，顶栏可重放；② 每步完成态与后端真实资源一致（造数/删数后刷新状态翻转），换浏览器 localStorage 重置但**进度本身**仍由真实数据决定；③ 无权限账号不出现 403 死路；④ 三语键齐备、`check-i18n-keys.py` 与 help 生成零差异；⑤ 键盘/Esc/焦点/reduced-motion 检查通过；⑥ `pnpm --dir web typecheck/lint/format:check/test/build`、`check-ui-wiring.py`、`check-form-detail-patterns.py --strict`、`gen_frontend_registry.py --check` 全绿；⑦ 不新增无治理偏好键（localStorage 键沿用既有 `guliangiam-tour-completed`，不另发明）。

### 2.3 P0-3 空态/加载态/错误三段文案与统一 StateView 组件族（A4 跨切面）

**架构方案**

- 在 `web/src/shared/ui/` 新增（组装式，非新设计语言）`StateView/` 组件族：`StateView`（状态机 `loading|empty|error|forbidden|conflict|success`）+ `EmptyState`（必需 `title/description/primaryAction?/secondaryAction?/docLink?`，动作按权限渲染）+ 复用/收口现有 `ErrorAlert`、`QueryErrorResult`、`Loading`、`GlobalErrorBoundary`；统一错误详情区展示 `code` + `requestId/traceId`（可复制），**禁止友好文案吞掉错误码**。
- **错误码→三段文案映射**：数据源只从生成物 `docs/generated/errors-registry.md` 与 `contracts/registries/errors.yaml` 提取 Top 清单（不手抄码值）；首批场景：登录失败/锁定、注册校验、MFA、Provider 测试连接、邀请核销、DSAR 冷静期 409、限流 429（含 `Retry-After` 等待/重试指引，衔接 ADR-019）、跨租户 404/403、5xx。映射实现为前端 i18n 资源 `errors.<code>.title/body/action` + 通用兜底；后端 `WriteError` 契约零改动。
- **空态治理**：以 `audit_frontend_interactions.py` 重跑结果与 `.trae/documents/` 最新交互清单为台账，逐页替换裸「暂无数据」/空白/永转 spinner；列表空态主按钮遵循「有创建权限→创建；无权限→联系管理员/查看文档」，不得渲染必然 403 的按钮。
- 文案流程：产品给 zh-CN 语义 → 文档工程师入 i18n 源与 `shared/i18n/help/descriptions.json` → 生成/校验；zh-CN/zh-TW/en 人工打磨，其余 11 语言回退英语并记录覆盖率（AGENTS §4.2-10）。

**数据/API/权限**：无契约变化；动作显隐使用前端既有权限 hook/registry（`gen_frontend_registry.py` 产物），但**仅为体验隐藏，服务端授权不变**。

**依赖与时序**：纯前端+i18n，**可立即开始、与 C1/C2 并行**；建议作为 P0-2/P0-4/P1 各批的共用前置先合组件族与 Top 错误文案。

**切片**：P0-3a StateView 组件族 + 单测/Storybook + 两个试点页（建议 providers 列表、invitations 列表）；P0-3b Top 错误码三语映射与 requestId 可复制组件；P0-3c 按页面台账分批替换（每批 ≤10 页，配 `check-ui-wiring`/交互审计回归），先核心链路（登录/注册/Provider/邀请/审计/通知台账）。

**验收**：① 全部一级列表页有空态且动作与权限一致（以交互审计脚本+人工双签）；② Top 错误场景三语文案齐备，429 有等待指引，错误码与 ID 可复制；③ 无 TODO/TBD/「待补充」残留；④ i18n/help 生成零差异，前端全门禁绿；⑤ 不改变任何错误码、HTTP 状态与响应体（后端 `go test` 错误契约相关包零改动通过）；⑥ 拒绝路径 E2E（错误登录、403、404、429 mock/真实）通过。

### 2.4 P0-4 Provider 统一入口收尾与测试连接分级（D07/D09，DES-016）

**架构方案（现状优先，不重复造）**

- 既有主干：统一 `/providers` 列表/详情、`POST /providers/{id}/test-connection`（`providers:write`）、五种能力探测模式、`provider-fields.yaml` 七分区字段驱动、`provider-kinds.yaml` 128 kind。本卡只做四件事：**(A) 结果分级契约统一；(B) 未保存临时凭据测试的架构裁决与实现；(C) SSRF/超时/响应/频控/审计安全加固；(D) DES-016 批准与 kind 覆盖核对。**
- **(A) 分级**：在 test_connection 用例与 DTO 中把结果归一为 `ok | field_validation_failed | unreachable_timeout | upstream_auth_failed | upstream_forbidden_or_not_found | rate_limited | unsupported_structural_only`，每级携带可读 `summary/reasonCode?/upstreamStatus?/requestId` 与修复建议键（前端走 P0-3 文案）；**不新增错误码语义**，优先复用 `platform/errors` 既有码并在 `errors.yaml` 补缺（若必须新增错误码，走注册表+生成，排在 C2 后或与折叠窗口协调）。
- **(B) 未保存测试裁决（架构师决定）**：**支持未持久化临时凭据测试，但用独立集合级端点** `POST /api/v1/providers/test-connection`（body：`kind` + 非密配置 + 本次填写的 secret 字段），与既有 `{id}` 端点并存：
  - 临时 secret **只存在于请求上下文与内存探测，不入库、不写日志、不进审计明文**；审计记录 `provider.test_unsaved` 事件，仅含 actor/org/ip/ua/request_id/trace_id/kind/结果分级/目标 host（URL query 与 userinfo 脱敏），不含配置体；
  - 保存后的 `{id}/test-connection` 审计 `provider.test_saved`，引用 provider 资源 ID；
  - 两个端点都要求 `providers:write` 与可信租户；未保存端点**不接受** `id`/已存密文引用以外的跨租户资源；DTO 校验复用 DES-016 §8.5 未注册 type 422（`field/value/allowed`）。
  - 备选「只允许保存后测试」不采纳：会迫使管理员先落无效凭据（违背凭据卫生与体验对标），但临时端点必须有下面 (C) 的强约束。
- **(C) 出站安全护栏（集中在 infra 探测层，所有 http_probe 渠道共用）**：
  - SSRF：解析目标 host 后拒绝 loopback/link-local（含云元数据 `169.254.169.254`、IPv6 链路本地）/多播/未指定地址；RFC1918 私网默认拒绝，仅非生产且显式 `PROVIDER_PROBE_ALLOW_PRIVATE_NETWORK=true`（**新 env，登记 env.yaml；生产强制 false 并在配置校验 fail-fast**）；重定向 ≤1 跳且每跳重新做 host 校验；
  - 超时：连接 3s、总时长 8s（可经 env 调整但设硬上限）；响应体上限 1MiB（只读取必要状态/错误片段）；
  - 频控：per-actor 与 per-tenant 双桶（默认 10 次/分钟、并发信号量每租户 2），复用 ADR-019 限流中间件/Redis，不另造；超限返回标准 429 + `Retry-After`；
  - TLS：默认校验证书；允许跳过校验仅非生产且审计标记（不新增生产开关默认值放松——若要加 `insecure_skip_verify` 字段，沿用 Provider 既有凭据分区治理并需安全评审）。
- **(D) 覆盖与文档**：对 128 kind 做「字段闭集渲染快照/契约测试 + 能力模式标注」矩阵；`structural_only` 的 kind 在 UI 显式标「仅保存校验」，不渲染假「测试成功」。DES-016 升 v1.1.0（或评审批准 v1.0.4→approved）写入上述两级测试契约、临时凭据审计与 SSRF 节，关闭 DCR-05。

**数据**：默认**零 Schema 变更**（测试结果不持久化；审计走既有 `records.metadata`）。若产品要求「测试历史/最近测试状态」列表，再单独立 Schema 增量（C2 后 structure:V2），本批不做。

**权限/多租户**：两端点 `providers:write`；保存端点经 unified registry 的 org 过滤（L1 已有 `organizationId` 校验），补跨租户测试用例（A 租户 id 不得在 B 租户探测）；审计嵌入同一事务/Outbox 既有模式。

**依赖与时序**：
- 纯后端护栏/分级重构与前端测试面板**不触 Schema**，可在 C2 前以独立 PR 推进，但**涉及 errors/permissions/env/OpenAPI 注册表与生成物的 PR 需与 C2 生成窗口错峰**（建议在 G1/G2 修复 PR 之后、C2 冻结前若来不及合入，则整体排 C5 后）；
- P0-5 渠道适配器复用本卡的探测护栏与分级面板；P0-3 文案先行。

**切片**：P0-4a 分级枚举+DTO 归一+已存端点错误归因（含 SMTP/HTTP probe 单测）；P0-4b 集合级临时测试端点+审计+OpenAPI/权限/错误登记；P0-4c SSRF/超时/响应上限/频控护栏+安全用例（恶意地址、重定向、超大响应、超时、跨租户、密钥不落日志）；P0-4d 前端测试面板（未保存/已保存两态、Set/Masked、分级建议、requestId）+ kind 覆盖矩阵与 DES-016 闭环。

**验收**：① 每种 routable kind 有渲染快照或契约测试，不支持探测者显式标注；② 两端点进路由/权限/错误/OpenAPI 注册表且 `check-openapi-contract.sh`、`check-registry-sync.py --strict` 绿；③ 安全用例全过（SSRF 拒绝清单、私网开关生产强制、超时不挂起、响应截断、日志/审计无 secret、跨租户 404）；④ 审计含 actor/ip/ua/request_id/trace_id/分级且不含凭据；⑤ 前端 `check-ui-wiring`/`check-form-detail-patterns --strict`/`gen_frontend_registry --check` 绿；⑥ DES-016 批准或 v1.1 与实现零差异，差异项登记 open-item（不得在文档宣称已验证 128 kind 全量实连——无外部账号，L5 保持）。

### 2.5 P0-5 通知高频外发渠道：通用 Webhook + Slack + Teams（I01）

**架构方案与范围裁决（详见专章 §6）**

- **结论：并入本期 P0 范围，但分两段交付，且代码合并在 C2 之后**：先做「通知可靠性内核证据核验 + 最小补强」（P0-5a，不触 Schema），再做三渠道 SPI 增量（P0-5b/c，触渠道枚举与 CHECK，作为折叠后 structure:V2 首个迁移）。不允许绕过 DES-017 策略/台账/租约层新建单层发送函数。
- 三渠道均作为**管理面通知 Provider**（工作区入站 Webhook/应用凭据），**不是** DES-017 §10 的用户个人 IM 两段式绑定（二期边界，不提前混入）。
- 通用 Webhook：URL + HMAC 签名密钥（`X-Guliang-Signature: t=<ts>,v1=<hmac_sha256(secret, ts+"."+body)>`）+ 时间戳防重放窗口（默认 300s）+ 事件选择 + 可选自定义 JSON 模板（转义/注入防护）+ 复用 `notification_deliveries/attempts` 的 claim/lease/backoff/dead/replay/幂等；密钥 Set/Masked、双密钥轮换重叠期。
- Slack：Incoming Webhook URL 或 Bot Token + channel；消息用 Block Kit 适配，保留纯文本 fallback；复用 `provider-kinds.yaml` 既有 `slack` kind 行并把其 `subsystem` 语义从「仅 legacy 社交」扩展/映射为通知 Provider 能力（具体改 `provider-kinds.yaml` 注册表，属 L2 变更，走注册表流；**不删旧 slack 社交能力**，避免回退）。
- Teams：Power Automate/Incoming Webhook（Workflows URL）+ Adaptive Card 最小形态 + 文本 fallback。
- 出站安全与 P0-4c 共用同一 SSRF/超时/响应/频控护栏；Webhook 接收端是客户自建系统，私网地址需求（客户内网 SOAR）与 P0-4 的「默认拒绝私网」不同——通知 Webhook 作为**租户显式配置的出站目标**，允许私网但必须：租户级开关 + 审计 + 元数据地址仍硬拒绝 + 不跟随重定向到非允许 host（最终策略由安全负责人在评审定，架构默认：链路本地/元数据始终拒绝，RFC1918 需租户 `allow_private_webhook` 显式开启且仅非 Commerce 租户？——此项标注**需安全评审批准**，不得由开发自行放松）。

**数据**：① 渠道闭集扩展：`channel.go` SupportedChannels + `80_governance.yaml` 所有 channel CHECK（templates/deliveries/events preferences 等逐处 grep 对齐）+ 生成四方言 DDL/回滚；② 不新增投递表（复用 V34 十表与 attempts 唯一键）；③ Provider 配置/密钥复用 `notification_provider_secrets` 与 config JSONB（DBD-008 已设计）；若需要每渠道消息格式版本字段，优先 config JSONB 版本键，避免加列。
**API/权限**：复用通知 Provider CRUD、测试发送（P0-4 分级）、模板预览、投递台账与重放端点（若台账/重放端点尚缺，列为 P0-5a 盘点结果，缺口按 API 流补并登记）；新权限点（若重放/死信管理需独立权限）进 `permissions.yaml` 与前端 registry。
**多租户**：Provider/模板/策略/台账全部 org 过滤 + RLS；平台默认行 `organization_id IS NULL` 哨兵列策略沿用 DBD-008 v1.3.0 已评审口径；Webhook 密钥经信封加密（复用 `recipient_enc`/secret 子表同一加密纪律）。
**依赖时序**：DCR-02 证据核验（AC-NOTIF-001…008 现状）→ G1–G5/C2 → structure:V2 渠道枚举迁移 → 三适配器 → 前端。P0-4 护栏先行。

**切片**：P0-5a 可靠性内核核验切片：在干净 PG18 跑通知 worker/reconcile 相关测试 + 新增一个 `//go:build integration` 的并发领取零重复/租约回收/死信重放测试（测试代码可在 C2 前合，作为 G4 资产），产出 AC-NOTIF 证据矩阵与缺口清单；P0-5b Schema 声明 + 枚举/注册表/生成物（C2 后）+ Webhook 适配器（签名/防重放/轮换/模板）；P0-5c Slack/Teams 适配器与前端 Provider/模板/台账页接线；P0-5d 三渠道 E2E（用本地 HTTP 桩接收，不打真实外部服务；真实 Slack/Teams 联调保持 L5 并登记 open-item）。

**验收**：见 §6.5（与 §6 专章一致），核心：注册表/OpenAPI/零差异门禁绿；签名/防重放/轮换/脱敏哨兵齐备；并发不重复、退避死信重放复用既有语义且有 PG 实证；SSRF/超时/大小限制；三维频控与必达不被绕过；不回退 inapp/email/sms 与 `/messages/*` 一期能力；不混入个人 IM 绑定二期。

### 2.6 P0-6 发布证据与安全清障跟踪卡（放行前提，非功能）

**架构方案**：本卡是台账与取证卡，架构师侧把 intake P0-6 八项纳入统一门控视图，避免多套 F/G 编号混用（命名空间隔离沿用 intake §0.2）：

| 条目 | 架构师处置 | 门控 |
|---|---|---|
| ① G1/F1 scopeauthorizer TRUNCATE | 按 Phase0 评审 v1.1 §3.2：独立 test-only PR，有序 DELETE 或 owner 清理池 + app-DSN 实证；禁止 GRANT TRUNCATE/改 DDL | C2 硬门 |
| ② G2/F2 DSAR 时钟 | 按 v1.1 §3.4：测试侧注入可控时钟（dsar service 已支持传入 clock，无需改生产构造），保留冷静期 409 负向断言 + `CoolingWindow+ε` 正向 | C2 硬门 |
| ③ G3 干净库 | 全新隔离 PG18（迁移+种子）+Redis8，分库（测试库/demo 库隔离），执行前 `SELECT current_database()` | C2 硬门 |
| ④ G4 全量 `-p=1` | 归档完整日志与 pass/fail/skip 汇总；必需 AC 不允许 SKIP 充数；known-red 不静默调高 | C2 硬门 |
| ⑤ G5 GHA 三件 URL + 分支保护 | required `postgres-integration` run、canary dispatch run、保护设置证据 | C2 硬门 |
| ⑥ 发布 F7/F8 远端声称核实 | 在完整克隆 fetch `1a8d1d94` 等对象（本沙箱浅克隆无对象，L5），比对拓扑/diff，干净环境复验 consents 500、UUID 500→404、`actions/{id}/versions` 契约；证据齐前 `docs/release/acceptance-report.md` 与 open-items 不关闭（不变量 9） | P0 缺陷门，不阻塞 C1，但阻塞发布验收 |
| ⑦ DSAR E2E 走查 | 申请-受理-7 天冷却（测试时钟/可控时间）-导出/擦除评审-完成全链隔离证据，与 F2 修复同批设计 | G4 证据子集 |
| ⑧ ADR-019 限流开放项 | 多实例一致性、Redis 断连、阈值、告警仍 open（DCR-03）；P0-3/P0-4/P0-5 的 429 文案与重试只依赖其错误语义稳定，不依赖演练关闭；演练与阈值为 SRE 后续 | 不阻塞 P0 合并，阻塞生产就绪声明 |

**交付物**：一份持续更新的证据台账（建议测试负责人维护于 `.trae/documents/` 或共享盘，过程材料不入 `docs/` 根），每项含命令、日志路径（sha256）、run URL、责任人、复验日期；架构师不代跑、不代关闭。

---

## 3. P1 首批可实施切片（五个主题批次，不铺开 26 项）

### 3.1 批次总表与准入时序

| 批次 | 主题（intake ID） | 首批切片（本设计冻结范围） | 契约/Schema 触面 | 与 C2/G 门时序 |
|---|---|---|---|---|
| **P1-A** | B1 身份账号：A02 注册编排、A23/E06 会话、A26/E07 绑定（A07 验证码随 P0-4 后） | A1 会话可读化+踢出闭环；A2 注册项服务端编排加固；A3 账号字段策略最小矩阵（可选，排后） | A1 主要复用既有 sessions 路由/表，可能补 DTO/错误码；A2 复用 `app_signin_config.signin_items` JSONB；A3 触新实体=structure:V2 | A1/A2 可在 C2 前做**只读盘点+测试+不触 Schema 的修复**；合并窗口与 C2 错峰；A3 必须 C2 后 |
| **P1-B** | B2 入驻策略：A03/C04 邀请码、B06 访问控制、C05 策略中心 | B1 邀请码配额/核销（Schema）；B2 访问策略盘点+阻断原因；B3 只读策略中心聚合（无 Schema 可先行） | B1 触 `20_identity.yaml` 邀请表/新表+权限/错误/事件；B2 优先复用 `app_network_config` 等；B3 只读 BFF | B3 可 C2 前；B1/B2 的 Schema 增量 C2 后 structure:V2 |
| **P1-C** | B6 审计：F04 脱敏、F01 双栏取证、F09 态势看板 | C1 审计脱敏双策略哨兵（独立小 PR）；C2 审计详情双栏（基于 metadata+trace）；C3 安全态势只读看板 | C1 可纯代码/注册表；C2 默认不增列（metadata）；C3 只读聚合，缓存/物化另议 | C1 立即并行（但不得搭车 G1/G2 折叠分支）；C2/C3 建议 C2 后，依赖 P0-3 组件 |
| **P1-D** | B4 JIT：B05 申请审批过期、B09 决策审计；B8 H06 备份核实 | D0 **先产出 JIT spec/ADR-025 增量并过安全评审（不写代码）**；D1 时效授权+状态机+评估期判定+回收作业（C2 后）；D2 决策审计时间线；D3 备份恢复只读核对+隔离演练 | D1 触 authz/tickets Schema、state-machines、events、env/调度（OPEN-API-105/106）；D3 脚本/runbook 无 Schema | D0 现在即可开始设计；D1–D3 全部 C2 后；D3 可与 C 系列并行 |
| **B7 横切** | G09 i18n 三语术语 | 随 P0-3 建立 en/zh-CN/zh-TW 术语表与评审流；每个 P1 切片 DoD 含三语键 | 无 | 全程并行 |

**明确不在首批**：A07 验证码多厂商（等 P0-4 护栏与分级稳定，作为 P1-A4）；E02 完整字段矩阵编辑器（P1-A3，先服务端裁决最小集）；D11/C06/G10 品牌主题（B5/P2）；D12 配置搬运、J10 MCP 审批交互（观察池）；26 项中的 defer/exclude 维持 intake §3/§4 结论，本设计不复活。

### 3.2 P1-A 身份账号主题切片卡

- **P1-A1 会话可读化与踢出闭环（A23/E06，M，不新增会话体系）**
  - 架构：复用 `internal/transport/http/api/v1/sessions/routes.go` 既有 `auth.session:read/write` 端点（L1 已存在列表/创建/撤销路由）与 ADR-040；先做端点能力盘点（是否已有「列出当前用户会话」「撤销指定会话」「撤销其他会话」及对应 DTO 字段 IP/UA/lastActive/过期），缺什么补什么，**不新建会话表**；设备名只做 UA 解析展示，不引入 IP 地理库（合规/数据源未裁决）。
  - 关键不变量：踢出必须让 access token 在 TTL 内失效或经撤销缓存/黑名单校验，AC 写明传播延迟与短 TTL 策略；最后一个有效会话/管理员会话保护（防误踢锁号）；管理面踢出需对应权限点+审计，自助仅本人（仓储 org+subject 过滤，MySQL 无 RLS 显式过滤）。
  - 验收：跨租户/跨用户拒绝测试、撤销后 token 行为测试、并发会话上限（若 B06 字段存在）、前端账号中心设备卡与管理面会话页复用 P0-3 状态组件。
- **P1-A2 注册项服务端编排加固（A02，M，无 Schema 优先）**
  - 架构：以 `app_signin_config.signin_items` JSONB + 前端 `auth-signin-items.ts` 12 原子为现状（实现前 L1 复核字段闭集与服务端是否已强制）；本切片目标是**服务端按编排强制显隐/必填/正则/同意项/邮箱域**，而非新编辑器；若现状编辑器已可用则只补「保存影响提示」与服务端校验缺口。
  - 数据：不加表；JSONB 演进保持兼容读取（缺省回退默认 12 原子）。注册端点错误走既有错误契约，新增码才登记 errors.yaml。
  - 安全：关闭邮箱验证/放宽校验的配置变更写审计；注册滥用联动 ADR-019 限流与既有验证码（不替换风控，不实现 A07 新厂商）；绕过 UI 直调 API 的负向集成测试为必需验收。
- **P1-A3 字段级账号策略最小矩阵（E02，M，C2 后）**：仅做「租户级字段 × visible/editable/required/regex」声明式实体（无脚本引擎），扩展 `PATCH /api/v1/auth/profile` 服务端裁决（已有 addFolded 基础），矩阵编辑器复用 ResourceFormPage 同族；SCIM/目录同步字段以同步源为权威；存量数据采用「编辑该字段时校验」策略，不做批量回填。完整 E02 产品化（应用级覆盖、实时预览）留后续波次。
- **P1-A4（后置）**：A07 验证码渠道接 P0-4 SPI/探测/分级，动态触发只消费既有风险信号（ADR-027/OPEN-API-108 不被替代）。

### 3.3 P1-B 入驻与组织策略主题切片卡

- **P1-B1 邀请码配额/模式/核销（A03/C04，M，C2 后 structure:V2）**
  - 现状：`internal/domain/invitations/invitation.go` 仅 ID/TenantID/Email/Code/RoleIDs/GroupIDs/Status/InvitedBy/时间戳/ExpiresAt，无 Quota/UsedCount/模式/应用作用域（intake L1，实施时复核）。
  - 架构：扩展邀请实体（`code_mode=email|code|pattern`、`max_uses`、`used_count`、可选 `pattern`、可选 `application_id`、revision 乐观锁）；核销用**条件 UPDATE … WHERE used_count<max_uses** 或独立 `invitation_redemptions` 唯一记录保证并发不超发（推荐独立核销表，天然幂等键 `(invitation_id, subject_id)` 唯一，且能审计每次核销）；码熵与枚举防护（速率限制、失败审计、可停用）；正则码仅允许安全锚定模式（长度上限、拒绝灾难性回溯，用 RE2/Go regexp 线性语义）。
  - API：邀请码 CRUD/核销/列表 + 权限点 + 错误码（配额用尽/码失效/模式不匹配/邮箱不匹配/跨租户）+ 事件（invitation.created/redeemed/revoked/quota_exhausted）与邀请邮件走 DES-017（不新造发信）；受邀落地页衔接 P0-2 引导；敏感角色邀请接 P1-D 审批（本期可先保留「高权角色仅管理员可发」规则）。
  - 边界：邀请配额是业务入驻语义，**不与 Commerce 套餐计量/quota_gate 耦合**（ADR-039）。
- **P1-B2 访问控制盘点与阻断可读化（B06，M）**：先做 Schema/代码盘点（`app_network_config` 网络限制、组织邮箱域/一次性邮箱开关、IP 白名单、独占登录、会话上限、超时的真实字段与评估点），产出「已实现/缺口/冲突」矩阵；本切片交付分组化配置 UX（不新建第二套策略引擎）+ 认证链路阻断原因码与 P0-3 文案；**安全专项**：可信代理链 `X-Forwarded-For` 信任跳数配置与伪造绕过测试、CIDR 边界、break-glass 豁免（需单独批准且审计）、独占登录踢旧会话语义。
- **P1-B3 组织策略中心只读聚合（C05，M，可 C2 前）**：只读 BFF 编排既有域查询（transport/app 层，不写 SQL），按「安全/登录注册/会话设备/品牌本地化/通知」分组，展示当前值+来源（平台默认/组织/应用覆盖，来源必须由代码事实支持，不能判定标「未知」）+深链编辑+最近审计链接；**不做全局大表单保存**；按权限点分组可见（品牌管理员不见网络/密钥策略）；补 scope 隔离与 N+1/性能测试。该端点若新增路由/OpenAPI，合并窗口与 C2 错峰。

### 3.4 P1-C 审计与安全运营主题切片卡

- **P1-C1 审计脱敏双策略+哨兵（F04，S-M，可立即并行）**：字段名递归策略（password/secret/token/authorization/cookie 等，大小写/嵌套/数组/URL query/multipart 变体）+ 内容正则策略（密钥形态/Bearer/卡号/手机号/邮箱）双保险，统一 `***MASKED***` 占位并保留类型/长度/指纹；扩展既有 `check-credential-masking.py` 哨兵到审计 metadata、错误日志与通知 attempts；规则优先代码闭集，若新增 `mask-rules.yaml` 则登记注册表并生成。**不回填历史明文**（只登记 open-item，回填需单独批准）。该小 PR 独立于 G1/G2，禁止塞进折叠分支。
- **P1-C2 审计双栏取证（F01，M，C2 后优先）**：详情抽屉/页面左请求（方法/路径/查询/头白名单/body 脱敏）右响应（状态/耗时/body 脱敏）+ metadata diff 字段级视图 + trace/request id 一键复制；首期数据源＝`records.metadata` 与 trace 关联（§1.6），列表不拉大字段、详情按需加载；审计读取本身记审计（防窥探，具体合规口径由安全/产品定）；详情端点严格审计管理员权限+org 隔离，跨租户返回 404。完整请求/响应体留存若经合规批准，作为 structure:V2 列增量（加密、保留期、最小化），不在首期默认。
- **P1-C3 安全态势看板（F09，M，C2 后）**：只读聚合端点（app 编排/infra 查询，遵守 SQL 分层与模块边界），指标组：MFA/Passkey 覆盖、失败登录/锁定、验证码/限流触发、Provider/证书/密钥到期、通知投递失败/死信、高危审计、DSAR 超期；指标口径登记注册表（slo/events），复用 `/metrics` 与 ADR-019 指标，不另造；服务端按 scope 决定跨租户汇总（平台管理员）vs 本租户，**跨租户聚合必须 scopeauthorizer + 集成测试**；大数据量用缓存/预聚合（需 Schema/作业时另评审，禁止看板请求全表扫）；下钻带筛选跳既有列表；空态用 P0-3。

### 3.5 P1-D JIT 与运维韧性主题切片卡（先 spec 后代码）

- **P1-D0 JIT spec/ADR 增量（B05/B09，S-M，现在可开始的纯设计）**：核对 ADR-025 Target 态与 open-items（OPEN-API-105/106 调度/Outbox 恢复），产出状态机（申请→审批→已授予→使用中→到期/回收/撤回/拒绝）、两级审批与租户可配、**审批人不得审批自己提权（职责分离，服务端强制）**、时效授权模型、评估期到期判定（过期即无效，回收作业只是清理而非唯一防线）、通知（DES-017）、审计事件模型（决策快照 JSONB/理由/审批关系，不可被租户管理员篡改，沿用 ADR-031 审计链边界与 MySQL 能力边界）、与静态角色/组/SCIM 优先级冲突解释、break-glass。经架构+安全评审后才进入 D1。
- **P1-D1 JIT 闭环实现（L，C2 后）**：复用 `tickets` 工单域 + authz/Casbin + scopeauthorizer + outbox；Schema 增量（时效字段/授权记录/审批关系）走 structure:V2 与状态机注册表；回收为 outbox 定时作业并受 OPEN-API-105/106 约束；幂等回收、对账、告警；AC 必须含越权审批/自批禁止/到期失效/回收幂等/跨租户/审计防篡改。
- **P1-D2 决策审计时间线（B09，M，随 D1）**：工单详情审批时间线 + 审计详情按授权对象过滤/前后值 diff/trace 跳转；与 P1-C2 共用事件与脱敏模型。
- **P1-D3 备份恢复核实（H06，M，只读核对先行）**：先核对 `docs/operations/backup-and-dr.md`/`rollback.md`/`runbook.md` 承诺的 RPO/RTO、pg_dump/WAL/PITR、Redis 可重建性、KMS/信封密钥备份、迁移账本与 `db/archive` 折叠归档备份；再在**隔离环境**做一次真实 `pg_dump -Fc` 恢复演练并归档记录（禁止对共享/开发库执行破坏性恢复；执行前 `SELECT current_database()`）；产品内不提供一键恢复；演练通过前文档不得宣称可回滚（与 Plan A C4 回滚演练证据合并机会）。

---

## 4. Decision Closure Register：架构师更新与编号歧义最终裁决

> 原 DCR-01…10 在 intake §2（L4 交接材料，本任务未被授权改写该共享文件）。本章是架构师侧正式关闭/推进记录；**建议文档工程师将本章结论回写为 DCR v1.1（或在受控 DCR 载体建立后落入），但不直接覆盖他代理 intake 原件**。状态只按本轮 L1/L2/L3 证据更新；未取得运行证据的项保持未关闭。

### 4.1 DCR-01…10 架构师状态更新

| DCR | 架构师更新（2026-12-22） | 与 intake 结论的差异/增量 |
|---|---|---|
| DCR-01 折叠 C1–C5/G1–G5 | **维持未关闭，C2 仍冻结于 G1–G5**。本设计确认：P0/P1 的 Schema 类需求（邀请码、字段矩阵、JIT、审计 body、通知渠道枚举）全部排在 C2 后 structure:V2，**不申请塞进重基线**，保证折叠「只重基线、不扩范围」；C1 归档可与本设计 P0-2/3、P1-C1/D0 并行。Plan A env 三变量（`ALLOW_SCHEMA_RESET/CONFIRM_BASELINE_FOLD/EXPECT_DATABASE_NAME`）登记归 Plan A C5 文档包（W-13） | 无放松；补充了 P0/P1 对折叠的「零 Schema 搭车」承诺 |
| DCR-02 通知一期 | **部分实现事实更新（L1）**：租约领取/回收/fencing、退避/死信、attempts 唯一键、V34 十表、worker/reconcile 21 个测试函数已在快照；DES-017 §17「均为目标态未执行」与 ADR-045 文件自述已**滞后于代码**。但 AC-NOTIF-001…008 缺干净 PG18 并发实证，**DCR 不关闭**；新增 P0-5a 证据核验切片为 P0-5 前置；编号按 §4.2 纠正为 ADR-045 | 从「代码基本未落地」修正为「内核已落地、证据与文档状态滞后」；不改变 Target 验收口径 |
| DCR-03 ADR-019 | 维持：Redis+Lua/故障语义/env 已落地，多实例/断连/阈值/告警 open；P0-3/P0-4/P0-5 仅依赖 429 错误语义，不等待演练关闭 | 无 |
| DCR-04 F1/F2/G1–G5 | 维持未关闭；架构师 Phase0 v1.1 已给 F2 确定性静态核验与 G1–G5 定义；本设计把 F1/F2 修复排入**最优先 test-only 切片**，并明确 P0-5a 通知集成测试可作为 G4 资产但不得替代 F1/F2 | 新增与 P0-5a 的资产关系 |
| DCR-05 Provider 入口 | **现状上修（L1）**：test-connection 端点、用例、五种能力模式、统一前端页已存在；缺口收敛为「分级契约统一 + 未保存临时测试端点（本设计裁决做）+ SSRF/频控/审计加固 + DES-016 批准 + 128 kind 矩阵」 | 从「能力未验证」细化为具体四件事与端点级方案（§2.4/§6） |
| DCR-06 品牌/登录 | 维持部分落地；本轮未复核 `login-config` 聚合端点，保持 L5；D11 仍排 B5/P2，不进本批 | 无 |
| DCR-07 账号中心 | 维持 IA 已落地、策略产品化未关闭；本设计给出 P1-A1/A2/A3 首批切片，A3 明确 C2 后 | 排期与切片化 |
| DCR-08 发布 F7/F8 | 维持**禁止凭远端提交信息关闭**；本沙箱为单提交浅快照（`b3e758b8`），无 `1a8d1d94` 对象；需完整克隆 fetch 后按 P0-6⑥ 复验 | 无 |
| DCR-09 数据库接管 G1–G15 | 维持进行中；折叠只重基线结构，不自动关闭运行/方言/证据类 open；P1-B2/B1/D3 与 G7/G12 等差距的对应在实施时逐项对账，不批量关闭 | 无 |
| DCR-10 文档门禁 G1–G8 | 本设计 §7 给出可执行文档变更包（W-01…W-15），但**不代改**；其中 W-09 为 check-doc-ids 盲区加固（同 ID 两文件必须 fail） | 新增门禁缺陷证据（§1.1） |
| **ACR-11（新增）** | **演示数据机制裁决**：方案甲+混合加载器（§5），关闭 intake P0-1 的甲/乙分叉；AGENTS 不变量 6 的适用解释需文档工程师落入 AGENTS/文档（W-12），属「新挂载机制」正式裁决记录 | 新增 |
| **ACR-12（新增）** | **P0-5 范围与身份裁决**：Webhook/Slack/Teams 并入 P0、C2 后首个 structure:V2；管理面入站 Webhook ≠ 用户 IM 绑定；不回退一期三渠道与 `/messages/*`（§6） | 新增 |

### 4.2 两处编号歧义的最终正确 ID 与纠正原则

**歧义一：DBD-008 是不是 Plan A 折叠文档？——不是。**

- 正确事实（L2+L3）：`GL-IAM-DBD-008` = 《通知与多渠道触达数据模型（数据库评审定稿）》，`docs/database/notification-model-proposal.md`，front matter v1.3.0 / `status: in_review` / `approver: null`（注意：注册表 title 已写「数据库评审定稿」，与文档 `in_review` 状态和 `approver:null` 不一致——需 DBA 二选一闭环：补评审批准并升 `approved`，或把注册表 title 的「定稿」措辞改回中性，W-04）。
- Plan A 折叠的权威文档组合：ADR-022（声明式 Schema/版本化迁移）＋ `GL-IAM-DBD-004`《物理数据模型、索引约束、存储与迁移》（`docs/database/physical-model.md`，doc-ids :252-255）＋ `contracts/schema/*.yaml` 终态 ＋ 折叠设计 v1.1 ＋ Phase0 评审 v1.1。折叠产物（归档目录、FOLD-MANIFEST、新 structure:V1/data:V2 账本）是工程交付物，不需要也不应该冒用 DBD-008 编号；若文档工程师认为需要一份「折叠实施 DBD」，应**新分配 ID（DBD 段下一个空号，先登记 doc-ids.yaml 再写文件）**，不得把 DBD-008 改义（document-control：ID 不复用、不改义）。

**歧义二：ADR-045 文件内部 ID 为什么是 ADR-041？正确 ID 是什么？——通知 ADR 正确 ID 为 `GL-IAM-ADR-045`；`GL-IAM-ADR-041` 保留给 querykit。**

裁决理由（按 document-control §37-56「doc_id 稳定、唯一、不复用不改义；doc-ids.yaml 唯一事实源；ID 先登记后使用」）：

1. **先占事实**：CHANGELOG 2026-12-20 条目（:514, :550）与 `docs/adr/README.md:20` v1.0.1 版本行证明 ADR-041…044 已分配给 querykit/错误码/Provider 字段/Brand 四篇；`ADR-041-querykit` 文件、threat-model（:25,:186）、RTM（:615,:634 等）均以 ADR-041 引用 querykit。
2. **合并裁决事实**：CHANGELOG 2026-12-21 条目（:478）明确记录「develop 已占用 ADR-041..044…通知新文档顺延为 **ADR-045**、DES-017、DBD-008，全部引用、目录 README、doc-ids.yaml 与追溯矩阵重新生成」；README :21/:86、DES-017 版本表、functional.md、acceptance-criteria.md、platform.md 等多数现行引用也已使用 ADR-045 指向通知文件。
3. **当前错误是合并遗漏而非「有意双号制」**：doc-ids.yaml 的 ADR-041 条目被错误覆盖为通知路径（querykit 条目从注册表消失）、ADR-045 文件 front matter/H1 未完成重编号、technology-decisions 残留旧标签；且 check-doc-ids 因 §1.1 盲区给出假绿。「文件名按创建序、ID 按裁决序」的双号解释**不成立也不应制度化**——document-control 要求 ID 与登记 path 一致、一文档一 ID。
4. **不采纳「将错就错把通知留 ADR-041、querykit 改 ADR-046」**：那会让已随 2026-12-20 文档集发布并被 threat-model/RTM/CHANGELOG 引用的 ADR-041 发生语义改写，违反 ID 稳定/不改义，且与 2026-12-21 合并裁决和多数引用方向相反，纠正面更大。

**目标终态**：

- `GL-IAM-ADR-041` → `docs/adr/ADR-041-querykit-persistence-abstraction.md`（恢复注册表 path/title；文件无需改 ID）。
- `GL-IAM-ADR-045` → `docs/adr/ADR-045-notification-channel-orchestration.md`（**修正文件 front matter `doc_id` 与 H1 为 ADR-045**，版本表追加纠正记录并升版，如 1.0.1→1.0.2，状态仍 draft）。
- 注册表新增 `GL-IAM-ADR-045` 条目，恢复 `GL-IAM-ADR-041` 条目 querykit 内容；ADR 段连续 001…045。
- 新决策（JIT、Webhook 安全等）需要 ADR 时使用下一个空号 **GL-IAM-ADR-046**（已确认 `docs/adr/ADR-04[6-9]*` 不存在），先登记后写。

---

## 5. 专章：P0-1 演示数据机制裁决（ACR-11）

### 5.1 裁决：采用「方案甲：独立可选演示数据集 + 专用加载器」，并采用混合数据形态

**结论（目标设计/架构裁决）**：不扩展 `db/seeds/V1__guliangiam_seed_init.sql` 来承载完整 demo 业务租户和场景数据；新增一套**与正式种子链分离、默认不执行、仅本地/演示 Compose profile 触发**的可选演示数据集与加载器。静态主数据走可审阅 SQL/清单，审计哈希链、Outbox、通知投递、工单、DSAR、会话等状态机/链式数据由场景命令经真实服务接口产生，禁止裸插伪造链式记录。

这不是新增「种子版本」：演示数据集不进入 `db/seeds/`、不写入 `schema_migrations(kind=data)`、不改变 `V1 init + V2 data-enrich` 账本，也不改变 `-seed` 的正式语义。它是**演示环境的数据装载器（demo fixture/dataset loader）**，工程位置建议为 `deploy/demo/`（数据集与 Compose 覆盖文件）+ `cmd/demo-load` 或等价的开发运维命令；最终目录在实施 PR 中按仓库结构落地，但不得放入 `db/seeds/` 冒充产品种子。

### 5.2 为什么不选方案乙（继续向 V1 追加 demo 租户）

1. **违反种子链稳定边界与变更成本**：AGENTS.md 不变量 6 明确 `db/seeds/V1__guliangiam_seed_init.sql` 是唯一种子源，修改后必须同步镜像、隔离库重放两次并跑启动场景；完整演示数据会显著扩大该文件和每次种子重放成本。
2. **污染所有 `-seed` 环境**：CI、集成测试、启动四场景、客户初始化和开发者本地库都会获得 `demo` 组织、演示工单/审计/通知等业务行；集成测试存在 `TRUNCATE` 全业务表和 `-p=1` 共享 DSN 约束，demo 数据会增加租户计数、搜索、审计和断言噪声。
3. **与 Plan A 折叠范围冲突**：Plan A v1.1 的目标是把当前结构基线折叠为新的 `structure:V1`，并保留 `data:V2` 历史数据富化语义；C2 前再扩大 V1 种子会把「重基线」与「演示产品化」耦合，影响等价矩阵、校验和账本和回滚演练。
4. **既有 `demo-user` 不是继续扩张的理由**：V1 种子已在 built-in 组织内包含历史 `demo-user` 及 profile/credentials/collections/financials/mfa/identities/custom attrs（L1，`db/seeds/V1__guliangiam_seed_init.sql:94-149`，均为 `ON CONFLICT DO NOTHING`）。这是既成历史数据，本批**不迁移、不删除、不扩写**；若未来要把它迁入独立 demo 组织，属于动正式种子链，需在 C5 后单独批准、重放并更新镜像。
5. **安全与可重置语义不同**：正式种子负责内置组织、管理员和最小可启动数据；演示数据要求一键装载/重置、合成身份、场景化业务流和明显 DEMO 标记。二者生命周期、确认机制和清理方式不同，不应共用默认启动路径。

### 5.3 目标架构与组件

```text
docker compose --profile demo up
  ├─ db (postgres:18) / redis:8
  ├─ app (AUTO_MIGRATE/AUTO_SEED 仅在本地 compose 默认值中开启)
  └─ demo-init (one-shot, profiles=[demo], depends_on app healthy)
       ├─ 1. 环境与目标库安全闸门
       ├─ 2. 应用正式迁移/种子状态校验（不替代 app -migrate/-seed）
       ├─ 3. 幂等装载 deploy/demo/dataset/*.sql 静态主数据
       └─ 4. 运行 demo-scenarios：经 API/应用用例生成动态业务数据
```

| 组件 | 架构要求 |
|---|---|
| 数据集清单 | 建议 `deploy/demo/dataset/manifest.yaml` 记录数据集 ID、版本、兼容结构基线（C2 前兼容 V34；C2 后在新 `structure:V1 + data:V2` 链复验）、文件 sha256、必需确认短语；清单是演示资产，不是 `contracts/schema` 结构事实源 |
| 静态主数据 | 组织/租户、演示管理员与普通成员、示例应用、角色/组、品牌/登录配置、少量 Provider 占位配置、通知模板样例等；全部使用业务键子查询或稳定业务键，不依赖易变自增 ID；每条插入 `ON CONFLICT DO NOTHING` 或等价幂等 upsert，禁止先 DELETE 全表 |
| 动态场景数据 | 登录/会话、审计链、Outbox、通知 delivery/attempt、工单/审批、DSAR、Webhook 投递、邀请核销等必须通过真实 API/app 用例产生，确保 hash、revision、租约、状态机和审计字段合法；场景命令可重复运行，按业务键跳过已完成场景 |
| Compose | 新增 `demo-init` one-shot 服务并设置 `profiles: ["demo"]`；普通 `docker compose up` 不启动它。新增 `make demo` 与 `make demo-reset`（或脚本），reset 只操作本地 compose 命名卷 |
| 前端演示标识 | `DEMO_MODE=true` 时显示不可误认的顶部/登录页 DEMO 横幅与合成数据提示；`DEMO_MODE` 是运行时展示开关，不是授权边界，不能替代后端环境闸门 |
| 凭据 | 演示账号口令仅用于本地/一次性演示环境；可由 `DEMO_ADMIN_PASSWORD`/`DEMO_USER_PASSWORD` 注入，缺省值必须是明显的本地合成口令且不得用于 `APP_ENV=production`；禁止写入前端 bundle、API 响应、日志、截图外的真实文档 |

### 5.4 数据、API、权限与多租户影响

- **组织/租户**：建议使用独立组织业务键 `demo` 与独立演示租户/身份实例（如 `demo-main`，最终以现有 organizations/tenant identities 模型的必填键为准），与 `built-in` 组织物理隔离；所有演示业务表行带该 `organization_id`，仓储与 RLS/scopeauthorizer 行为和真实租户一致。
- **账号**：至少两类合成身份——平台/租户管理员与普通成员；普通成员用于 Tour、个人资料、MFA/Passkey 引导和受限视角。不得复用真实邮箱、手机号、证件号、地址；沿用已批准的合成占位口径：`*.example.test` 邮箱/域名、`+8613800000000`、`DEMO000000000000`、「示例公司/示例地址」。
- **API**：演示装载器优先调用现有管理面 API/app 用例，不新增公开「填充演示数据」HTTP 端点；避免在生产进程中暴露破坏性重置接口。若实现内部 `cmd/demo-load`，它是运维命令而非对外 API。
- **权限**：场景脚本使用合成管理员凭据登录并经过正常鉴权；不得为 demo-loader 增加超级用户绕过、RLS 旁路或新的生产权限点。数据库静态装载可使用本地维护 DSN，但应用运行时仍使用非 superuser 服务角色。
- **审计**：演示数据装载和场景操作应产生正常审计记录，动作名建议 `demo.dataset.load`/`demo.scenario.run`（仅非生产命令），但该动作不应成为生产注册表中的可授权权限点；如注册表要求登记命令类审计事件，按 events 注册表流程登记。
- **存储与重置**：`make demo-reset` 的安全实现是 `docker compose --profile demo down -v` 后重新 `up`，仅删除本机 Compose 命名卷；**不提供**通用 `DELETE FROM ...` 重置脚本去连接共享开发库/生产库。若提供 SQL reset，必须额外要求精确 `EXPECT_DATABASE_NAME`、非 production 环境和交互式确认，且默认不随应用启动执行。

### 5.5 安全闸门与环境变量

建议的命令行/环境闸门（变量名在实施前由 env 注册表评审最终确认，W-14）：

1. `APP_ENV` 不得为 `production`；若为 production，loader 立即 fail-fast。
2. 必须设置 `CONFIRM_DEMO_LOAD=DEMO-20261222`（或 manifest 中版本化确认值），防止误执行。
3. 连接后先 `SELECT current_database()`，数据库名必须匹配演示库白名单/后缀（如 `guliangiam_demo`、`*_demo`），不匹配则退出。
4. `DEMO_MODE=true` 仅控制横幅/演示体验；loader 不得仅凭该变量跳过确认。
5. 演示 Provider 的外部 URL 默认指向本地 mock/示例域名；如允许真实 Slack/Teams/Webhook，必须由使用者显式提供自己的测试 URL，数据集不得内置他人 URL/token。
6. 日志只记录数据集版本、业务键、场景名和结果计数；不记录口令、secret、Webhook URL 中的 token、完整 DSN。

### 5.6 与 Plan A / C1–C5 的兼容和排期

- **C2 前可做**：方案裁决、`deploy/demo/` 结构设计、静态数据集清单审阅、Compose profile 与 demo-init 原型（不触碰结构迁移和种子链）。但完整可运行演示数据集建议在 C2 冻结后按新基线复验，避免在旧 V34→折叠 V1 期间重复迁移校验和账本适配。
- **C1**：只归档历史文件，不移动/删除 demo 相关活动文件；C1 归档不得包含凭据或未脱敏客户数据。
- **C2**：演示数据集**零 Schema 搭车**。若发现演示场景缺表/缺列，先登记为 C2 后 `structure:V2` 需求，不塞入折叠重基线。
- **C3/C4**：折叠执行器、2 units、旧链负例、四场景和回滚演练不依赖 demo profile；demo 库必须与 G3/G4 集成测试库、Plan A 折叠演练库分库，避免 `TRUNCATE`/reset 互相破坏证据。
- **C5 后**：在新 `structure:V1 + data:V2` 链上重放正式种子，再运行 demo-loader；补充 demo 快速开始文档、截图/演示脚本与重置说明。

### 5.7 验收标准（架构侧）

1. 干净环境执行 `make demo`（或等价一条命令）后，app healthy、正式迁移/种子账本完整、demo 组织与两类合成账号可登录，登录后进入 P0-2 Tour。
2. 再次执行 demo-loader 不产生重复组织、重复账号、重复审计链或重复场景工单；静态插入与动态场景均幂等。
3. `make demo-reset` 仅清理本地 Compose 卷；对非白名单库、`APP_ENV=production`、缺少确认短语的调用均拒绝且无写操作。
4. 演示库不被 `POSTGRES_TEST_DSN` 集成测试共享；G3/G4 可在独立隔离库 `-p=1` 重放。
5. V1/V2 种子文件、`schema_migrations` 折叠账本和 `db/postgresql` 生成迁移不因 demo 机制产生非预期 diff；`check-generated-zero-diff.sh`、`check-migrations.sh`、`sync-seed-mirror.sh` 通过。
6. 全仓搜索无真实个人信息/真实 token；演示口令不进入前端构建产物和 API 响应；`check-credential-masking.py` 通过。

---

## 6. 专章：Provider 统一入口与 P0-5 通知渠道范围裁决（ACR-12）

### 6.1 先纠正一个架构事实：仓内已存在两套相关但不同的能力

本轮 L1 复核发现，P0-4 与 P0-5 不能按「从零新增 Provider/Webhook」设计：

1. **统一 Provider 与测试连接主干已存在**：`POST /api/v1/providers/{id}/test-connection` 已在 [providers/routes.go](file:///workspace/guliangiam-epzqj76c/internal/transport/http/api/v1/providers/routes.go#L73-L80) 声明，权限 `providers:write`；[test_connection.go](file:///workspace/guliangiam-epzqj76c/internal/app/providers/test_connection.go#L29-L86) 已实现 SMTP 拨号/TLS/认证探测等；能力模式见 [connection_capability.go](file:///workspace/guliangiam-epzqj76c/internal/app/providers/connection_capability.go#L10-L57)。统一前端页 [ProvidersPage.tsx](file:///workspace/guliangiam-epzqj76c/web/src/pages/providers/ProvidersPage.tsx#L141-L147) 已聚合验证码、通知和人脸识别。
2. **通用业务 Webhook 子系统也已存在**：[webhooks/routes.go](file:///workspace/guliangiam-epzqj76c/internal/transport/http/api/v1/webhooks/routes.go#L6-L82) 已有 `/api/v1/webhooks` CRUD、events、replay、delete，权限点为 `webhooks:read/write/admin`；`guliangiam.webhooks` 表含 URL、方法、事件、headers、secret、重试、超时等字段（[20_identity.yaml](file:///workspace/guliangiam-epzqj76c/contracts/schema/20_identity.yaml#L1877-L2008)）；`contracts/registries/outbox.yaml` 已规定 Outbox、HMAC 签名、±5 分钟防重放、重试/死信和 SSRF 规则。
3. **通知中心渠道闭集仍是 8 种**：[channel.go](file:///workspace/guliangiam-epzqj76c/internal/domain/notifications/channel.go#L5-L34) 为 `inapp/email/sms/wechat_official/wecom_app/dingtalk/lark/qq`，没有 `webhook/slack/teams`；通知投递已有独立的 `notification_deliveries`、`notification_delivery_attempts`、租约、fencing、退避和死信模型。

因此，P0-5 的架构任务不是「再建一个通用 Webhook 表和 Outbox」，而是**明确通知中心 Webhook/Slack/Teams 与既有业务事件 Webhook、DES-017 通知 SPI、ADR-045 渠道编排之间的边界并补齐增量**。

### 6.2 P0-4 Provider 统一入口：本批做什么

**裁决：并入 P0，作为 P0-5 的前置体验与连接能力；不推翻现有 `/providers` 聚合页和 `/providers/{id}/test-connection`。**

目标架构分四层：

1. **Domain 能力闭集**：在现有 `http_probe/smtp_auth/alibaba_sms_auth_probe/idv_auth_probe/structural_only` 基础上，按 Provider kind 声明可测试级别：
   - `credential_probe`：能在不发送业务消息的情况下验证认证/握手（SMTP AUTH、SMS 鉴权探测、OAuth/OIDC discovery 等）；
   - `network_probe`：只能验证 DNS/TCP/TLS/URL 可达；
   - `send_test`：必须向用户指定测试目标发送一条真实测试消息（Slack/Teams/邮件/短信），结果含外部请求 ID（若有）；
   - `structural_only`：仅校验必填字段/格式，禁止前端把它展示成「连接成功」，只能显示「配置格式有效，尚未验证外部连通性」。
2. **App 用例**：保存态测试复用 `TestProviderConnection(id)`；新增**未保存临时配置测试**用例，接收表单草稿但只在内存中使用 secret，不写 providers、不写审计明文、不写日志、不进 OpenAPI 示例。审计仅记录 `provider.test_unsaved` 与脱敏 host/kind/结果分级/错误类别。
3. **Transport/API**：
   - 保留 `POST /api/v1/providers/{id}/test-connection`（`providers:write`，已保存 Provider）。
   - 建议新增集合级 `POST /api/v1/providers/test-connection`（路由注册时注意与 `{id}` 路由优先级，避免被当成 id），权限同样为 `providers:write`；请求体包含 kind、非密配置和一次性 secret/测试目标，响应只返回 `status/level/latency_ms/categories/masked_target/request_id`。
   - 测试发送不得返回完整 secret、Authorization 头、第三方 token 或包含凭据的 URL；Slack/Teams 的 incoming URL token 必须脱敏为 host + path 指纹。
4. **Frontend**：Provider 列表/表单统一使用「测试连接」按钮 + 分级结果 Alert；保存前测试与保存后测试使用同一结果组件；按钮 loading、禁用重复提交、429 显示 Retry-After，错误文案遵循 P0-3。

**安全护栏（必须与功能同 PR 或先于功能）**：

- 出站探测统一走 SSRF 策略：云元数据地址、loopback、link-local、`0.0.0.0`、非常规地址默认硬拒绝；RFC1918 私网默认拒绝，仅非生产可通过显式 env（建议 `PROVIDER_PROBE_ALLOW_PRIVATE_NETWORK=true`）放宽并记录告警；生产不得放宽。
- 禁止自动跟随重定向；如实现允许，最多 1 跳且对新主机重新执行全部 IP/Scheme/端口校验；解析后固定连接 IP，防 DNS rebinding。
- 超时建议连接 3s、总时长 8s、响应体上限 1 MiB；测试邮件/短信必须显式指定测试收件人，不得向 Provider 默认或组织全部成员发送。
- 按 actor + tenant + kind 做频控（复用 ADR-019/现有限流器，具体阈值登记 `limit.yaml`/env），防止把探测端点变成 SSRF 或短信轰炸放大器。
- `structural_only` 与真实成功在 UI 上必须视觉区分；不得用「成功」一词描述仅格式校验。

**依赖与验收**：DES-016 需完成评审/批准或升版写入上述契约（W-06）；`provider-kinds.yaml`/`provider-fields.yaml`、权限、错误码、OpenAPI 与前端 registry 同步（W-10）。验收至少覆盖：SMTP 成功/认证失败/超时、临时 secret 不落库不泄漏、SSRF 拒绝矩阵、私网开关仅非生产、频控 429、跨租户 Provider ID 返回 404、前端分级文案。

### 6.3 P0-5 是否并入本期：并入，但分三段交付

**裁决：P0-5 并入本期 P0 范围；不得因 C2 Schema 冻结而整体推迟，但必须拆成 C2 前可完成的可靠性/设计段与 C2 后的渠道实现段。**

| 分段 | 时机 | 内容 | 是否依赖 C2 |
|---|---|---|---|
| **P0-5a 通知可靠性与既有 Webhook 资产核验** | 立即，C2 前 | 补干净 PG18 下通知 worker 并发领取、租约回收、fencing、attempt 唯一键、退避/dead/replay、频控与 Redis 故障的 `//go:build integration` 测试；核对既有 `/webhooks` + outbox HMAC/SSRF/重试能否复用；形成渠道 SPI 增量设计 | 否，且可作为 G4 证据资产 |
| **P0-5b 通用 Webhook 通知渠道** | C2 后首个 `structure:V2` 波次 | 在 DES-017 SPI 内新增 `webhook` 通知渠道、通知目标/绑定、模板、签名、测试发送、投递台账和重放；明确与既有业务事件 Webhook 的引用/边界 | 是（渠道 CHECK/绑定配置可能需 Schema） |
| **P0-5c Slack + Teams 渠道** | P0-5b 稳定后同波次或紧随其后 | 官方 Incoming Webhook/Workflow 最小形态：加密 URL、消息模板、测试发送、错误分类、重试/死信、脱敏与审计；不做完整 Slack App 双向交互 | 是（复用 P0-5b 绑定/密钥/台账） |

### 6.4 通用 Webhook、Slack、Teams 的目标架构与复用边界

#### 6.4.1 与既有业务事件 Webhook 的关系

既有 `/api/v1/webhooks` 解决的是「业务领域事件 → 外部订阅 URL」：它有 `webhooks` 订阅配置、`webhook_events`、Outbox 聚合类型 `webhook`、HMAC 签名和独立重放。通知中心解决的是「通知事件 → 用户/管理员可见消息或外部 IM 消息」：它有四层策略、模板、用户偏好、必达标记、`notification_deliveries` 和 attempts。

两者在本期**不合并表、不强行统一 API**，避免把稳定的 Outbox/事件订阅模型改造成通知偏好模型。推荐关系：

- 通用通知 Webhook 作为 DES-017 的一个 **channel adapter**，投递记录落在 `notification_deliveries/attempts`，复用通知 worker 的租约、退避、死信和重放。
- 通知 Webhook 的 URL/secret **可引用**现有 `guliangiam.webhooks` 资源（例如绑定中保存 `webhook_id` 并校验同租户），以复用端点管理、密钥轮换和 SSRF 策略；但通知消息信封、模板、事件选择和投递状态仍归通知域。
- 对纯领域事件订阅（如用户创建、审计事件、Outbox 集成），继续使用现有 `/api/v1/webhooks` 与 Outbox，不要求用户改走通知模板。
- 若实施时发现引用关系导致双份 secret/双份重试语义难以维护，可在 C2 后的设计评审中选择「通知渠道绑定仅保存 `webhook_id`，由通知 app 用例读取端点配置」；**不得**在未评审前新建第三套 endpoint/secret/retry 表。

#### 6.4.2 Slack/Teams

- Slack/Teams 是通知渠道适配器，不是新的社交登录 Provider 能力。`provider-kinds.yaml:73` 中既有 `slack`（`subsystem: legacy`）表示旧社交/Provider 体系中的 Slack kind；该条目**保留且不得删除或改义**。通知 Slack 渠道应通过 `subsystem: notifications` 的渠道/绑定模型或明确的 kind 映射共存；若复用 unified providers 存 incoming URL，则在 `provider-kinds.yaml` 增加/扩展通知子系统归属，必须通过 `check-provider-kinds.py` 的代码↔注册表一致性门禁。
- 最小形态只支持官方 Incoming Webhook URL 或 Workflow URL；URL 作为加密敏感配置保存，读接口返回 `Set/Masked`，不回显完整 path token。
- Slack 消息使用 Block Kit 基础模板；Teams 使用 Adaptive Card/Workflow 接受的 payload。模板渲染失败归为不可重试的配置错误，不得发出半条消息。
- 外部返回 4xx（除 408/429）按不可重试/配置错误处理，410 标记目标失效，429/5xx/网络超时进入通知退避；具体分类复用 delivery error category，不另造状态机。

### 6.5 数据/API/权限/多租户影响

- **Schema（C2 后）**：
  - 扩 `notification_templates.channel` 与 delivery 相关 CHECK 闭集，加入 `webhook/slack/teams`；这是结构变更，必须改 `contracts/schema/80_governance.yaml` 并生成四方言 DDL/回滚，禁止手改 V34。
  - 优先复用 V34 已存在的 `notification_channel_bindings`/provider secret 相关结构；若缺少 Webhook 事件选择、模板映射、`webhook_id` 引用或加密配置，再在 C2 后 `structure:V2` 中加可空列/新表。不能为了赶 C2 把这些需求塞入折叠。
  - 既有 `webhooks` 表的 secret 存储/掩码若不符合现行凭据标准，应作为独立安全加固 PR 评估；不得在 P0-5 中静默迁移历史明文。
- **API**：
  - 通知策略/模板/绑定管理继续走通知路由族：读 `notifications:read`，写/测试/重放 `notifications:write`；模板仍使用 `notification-templates:read/write`，策略使用 `notification-policies:read/write`。
  - 业务 Webhook 管理继续使用 `webhooks:read/write/admin`；删除/敏感操作维持 `webhooks:admin`。
  - 新增端点、请求/响应 DTO、错误码、OperationID 必须先更新路由声明/OpenAPI/权限/错误注册表并通过 `check-openapi-contract.sh`，不得先写前端调用再补契约。
- **多租户**：所有绑定、模板、delivery、webhook endpoint 查询均使用 `TrustedOrganizationID`/tenantctx 与显式 `organization_id` 过滤；跨租户读取返回 404，不返回 403 以避免存在性泄漏。平台默认通知模板/渠道与租户覆盖沿用 DES-017 四层策略和 RLS 口径。
- **安全**：出站 URL 执行 §6.2 SSRF；入站 Webhook 如后续支持第三方回调，必须使用签名校验、时间戳/重放缓存、公开面限流和独立错误响应；本期 P0-5 不要求实现 Slack/Teams 双向入站命令。
- **审计**：渠道创建/轮换/删除/测试发送/重放/死信处置均记审计；secret 只记 Set/Masked/指纹，审计 metadata 执行 P1-C1 脱敏。

### 6.6 不回退一期能力

**明确禁止以「统一到 Webhook/Slack/Teams」为由下线、废弃或弱化一期 `inapp/email/sms` 与既有 `/messages/*`、通知模板、策略、投递台账能力。**

- `inapp` 仍是最终兜底渠道；四层策略、用户偏好和必达标记继续有效。
- 既有站内信/邮件/短信 API、路由、权限点、OpenAPI 与前端页面保持兼容；若未来决定废弃旧 `/messages/*` 路径，只能先在 OpenAPI 标 `deprecated` 并给出迁移期，删除属于破坏性 API 变更，需单独用户批准（AGENTS 不变量 10），本任务不授权。
- DES-017 的 IM 个人账号两段式绑定（用户个人微信/IM 授权等）与本期管理面 Slack/Teams/Webhook 通知 Provider **不是同一范围**：前者是用户身份/绑定与 OAuth/回调证明，后者是租户管理员配置的出站通知目标。不得用管理面 Webhook 配置替代个人 IM 绑定验收。

### 6.7 P0-4/P0-5 验收标准

1. 已保存与未保存 Provider 测试均有明确分级，`structural_only` 不显示为外部连接成功；临时 secret 不落库、不进日志/审计明文/OpenAPI 示例。
2. SSRF、DNS rebinding、重定向、超时、响应大小、频控、跨租户与审计用例通过；安全负责人确认私网策略。
3. P0-5a 在干净 PG18 + Redis8 上证明通知 worker 并发领取不重复、租约过期可回收、fencing 阻止旧 worker 提交、attempt 唯一键生效、退避/dead/replay 可复验；证据归档到 `.trae/documents/` 或测试负责人指定位置。
4. `webhook/slack/teams` 渠道经 DES-017 SPI 发送，不新增绕过策略/模板/审计的单层发送函数；通知 delivery 与 attempts 可查状态、下次重试、错误分类和手动重放。
5. 既有 `/api/v1/webhooks` 业务事件订阅与 HMAC/Outbox 能力不回归；`AC-WEBHOOK-001` 相关测试与 `check-registry-sync.py --strict` 通过。
6. 一期 `inapp/email/sms`、`/messages/*`、模板/策略权限和 OpenAPI 保持兼容；前端 14 语言 key 与 help 生成门禁通过。
7. Slack/Teams 真实联调若缺少测试工作区，可标记为「mock/契约测试通过、真实外部联调未验证」，不得关闭对应 open-item 或宣称生产可用。

---

## 7. 文档变更包：给文档工程师的可执行清单（先不直接改）

> 以下是**待执行变更包**，不是已完成事实。文档工程师实施时必须遵守 document-control：先登记 ID/路径，再改正文；可生成事实（路由、权限、错误码、环境变量、Schema 字典、RTM、registry Markdown、OpenAPI、前端类型）一律改注册表/声明层后跑生成器，禁止手改生成物。所有 `version`/`status`/`approver` 必须由真实评审/批准证据驱动；本架构报告不得替文档负责人编造批准人或批准日期。

| 编号 | 文件/位置 | 章节/对象 | 动作 | ID/版本/状态建议 | RTM/AC/生成物影响 | 前置与注意 |
|---|---|---|---|---|---|---|
| **W-01** | [doc-ids.yaml](file:///workspace/guliangiam-epzqj76c/contracts/registries/doc-ids.yaml#L180-L183) | `GL-IAM-ADR-041`/`GL-IAM-ADR-045` 条目 | 恢复 ADR-041 → `docs/adr/ADR-041-querykit-persistence-abstraction.md`；新增 ADR-045 → 通知渠道编排文件；保持一 ID 一 path | 注册表本身按仓库流程升版；不新分配 ADR-041 | RTM、`gen_traceability.py`、`check-doc-ids.py`、文档链接门禁 | 必须与 W-02 同 PR，避免注册表与 front matter 短暂不一致 |
| **W-02** | [ADR-045-notification-channel-orchestration.md](file:///workspace/guliangiam-epzqj76c/docs/adr/ADR-045-notification-channel-orchestration.md#L1-L18) | front matter `doc_id`、H1、版本记录表 | `GL-IAM-ADR-041`→`GL-IAM-ADR-045`，标题 ADR-041→ADR-045；追加纠正记录（合并漏改，不改决策语义） | 文件当前 1.0.1 draft；建议追加后 **1.0.2 draft**；只有真实架构评审批准后才能 `approved` 并填 approver | RTM 中 ADR-045 标题/路径；通知 AC 上下游 | 不得把通知 ADR 改号为 041；不得改 querykit 文件 ID |
| **W-03** | [ADR README.md](file:///workspace/guliangiam-epzqj76c/docs/adr/README.md#L21-L90)、[technology-decisions.md](file:///workspace/guliangiam-epzqj76c/docs/architecture/technology-decisions.md#L30-L105)、[notification.md](file:///workspace/guliangiam-epzqj76c/docs/design/infrastructure/notification.md#L51) 及全仓引用 | ADR-041/045、DES-010/017、DBD-006/008 标签 | 全仓检索并区分：querykit=ADR-041；通知编排=ADR-045、DES-017、DBD-008；清理「ADR-041 通知」「DES-010 现行」「DBD-006 通知模型」等旧口径；历史 CHANGELOG/归档不改写 | 各受控文档按自身版本规则追加纠错版本，不做无记录全局替换 | 链接/锚点/RTM/SDLC 门禁；历史记录保留当时事实 | `docs-archive/` 只读；CHANGELOG 历史条目不得回改，只在新条目说明纠正 |
| **W-04** | [doc-ids.yaml](file:///workspace/guliangiam-epzqj76c/contracts/registries/doc-ids.yaml#L268-L271)、[notification-model-proposal.md](file:///workspace/guliangiam-epzqj76c/docs/database/notification-model-proposal.md) | DBD-008 title 与文档状态 | 二选一闭环：① DBA 正式评审通过后，文档升 `approved`、填 approver/版本；② 暂无批准，则把注册表 title 中「定稿」改为「提案/评审稿」等中性措辞 | 当前文档 v1.3.0 `in_review`/`approver: null`；不得虚构批准 | 数据库字典、RTM、DBD 状态统计 | DBD-008 **不得改义为 Plan A 折叠 DBD**；折叠若需 DBD 须新分配 DBD 空号 |
| **W-05** | [notification.md / DES-017](file:///workspace/guliangiam-epzqj76c/docs/design/infrastructure/notification.md) | 现状、§17 AC 证据、新增 Webhook/Slack/Teams 边界、个人 IM 绑定边界 | 把已落地的 8 渠道、V34 表、worker 租约/fencing/attempts、测试函数与「缺 PG18 并发证据」分开写；补 ACR-12：管理面三渠道与用户 IM 两段式绑定不同；明确不回退 inapp/email/sms | 当前 `GL-IAM-DES-017` v1.0.4 draft；建议内容升 **1.1.0 draft**（范围新增），批准状态以评审为准 | AC-NOTIF-001…008 证据状态；新增 AC-NOTIF-WEBHOOK/SLACK/TEAMS；RTM、help/i18n 后续 | 不得把代码存在写成 AC 已关闭；真实 PG 证据由测试负责人提供 |
| **W-06** | `docs/design/**` 中 DES-016 Provider 设计（实施前定位最新路径） | 测试连接分级、未保存临时测试、SSRF、频控、审计 | 写入 P0-4 目标契约：saved/unsaved 两端点、四级 probe、临时 secret 不入库、错误分级、私网策略、超时/响应上限、权限与审计事件 | DES-016 版本/状态由文档负责人核对现状后按 SDLC 升级；未评审保持 draft | 新增 Provider AC 与 OpenAPI/错误码/权限 RTM | 安全负责人需评审 SSRF/频控；不得在文档中写真实 token 或生产密钥 |
| **W-07** | [functional.md](file:///workspace/guliangiam-epzqj76c/docs/requirements/functional.md)、[acceptance-criteria.md](file:///workspace/guliangiam-epzqj76c/docs/acceptance-criteria.md)（路径以仓库实际为准） | P0-1…P0-6、P1 首批 A/B/C/D 切片 | 增加/修订需求与 AC：demo loader 安全闸门、Tour 完成判定、StateView 空态/错误、Provider 测试、通知三渠道、F1/F2/G 门证据、邀请码、字段策略、审计脱敏/取证、JIT、备份演练 | 需求/AC 文档按受控版本升版；不得直接把目标态标为已验收 | `gen_traceability.py`、RTM 锚点、AC 覆盖率、前端 registry/测试映射 | 每条 AC 必须有验证方法；未执行外部联调保持 open |
| **W-08** | [CHANGELOG.md](file:///workspace/guliangiam-epzqj76c/CHANGELOG.md) | Unreleased/文档集级变更 | 记录 ADR-041/045 编号纠正、DBD-008 状态口径、ACR-11/12 架构裁决、新增文档包；明确「设计裁决」不等于代码/AC 完成 | 遵循 Keep a Changelog 与仓库现有格式 | 发布说明、SDLC 文档集级变化 | 不记录假的测试通过、GHA 成功、Schema 已迁移或开放项关闭 |
| **W-09** | [check-doc-ids.py](file:///workspace/guliangiam-epzqj76c/scripts/check-doc-ids.py#L40-L56) 及其测试 | doc_id→path 映射、双向 1:1、重复 ID | 修复字典覆盖盲区：同一 `doc_id` 被两个文件声明必须失败；注册表 path 与文件 front matter 双向一致；未登记文件/登记文件缺失均失败；补重复 ID、错 path、未登记文件夹具测试 | 脚本工具变更，不涉及 SDLC 文档 ID | 文档门禁、CI | 属测试/工具改进，可独立 PR；不得为当前错误加白名单 |
| **W-10** | [provider-kinds.yaml](file:///workspace/guliangiam-epzqj76c/contracts/registries/provider-kinds.yaml)、`provider-fields.yaml`、`permissions.yaml`、`events.yaml`/通知事件注册表、`errors.yaml`、OpenAPI、前端 registry | P0-4/P0-5 契约包 | 登记通知渠道 kind/子系统、测试端点、权限复用或新增、审计/领域事件、错误码；运行生成器与同步门禁 | 注册表 `version` 按各文件现有规则升级 | OpenAPI、errors-registry、权限/前端 registry、RTM、i18n/help | 新增权限点必须同步种子/角色策略与测试；不得只改 YAML 不跑生成 |
| **W-11** | [80_governance.yaml](file:///workspace/guliangiam-epzqj76c/contracts/schema/80_governance.yaml#L650-L664) 及通知绑定 Schema | channel CHECK、绑定/加密配置、可能的 webhook 引用 | 仅在 C2 冻结后改声明层；新增 `webhook/slack/teams` 与所需可空列/表；生成四方言 DDL/回滚/字典/快照 | 新结构迁移编号由 C2 后迁移序列决定，不手填 V35 抢占 | `gen_schema.py`、`check-migrations.sh`、schema parity、DB 字典、零差异 | 禁止手改 `db/postgresql/V34__...sql`；MySQL/Gauss/Kingbase 能力边界按 ADR-023/open-items 标注 |
| **W-12** | 运维/部署文档（建议 `docs/operations/` 下 demo/quickstart 或 deployment 章节）；AGENTS.md 种子章节是否补解释由用户/架构另行批准 | demo profile、demo-init、reset、安全边界、合成数据 | 写清一条命令、卷重置、环境变量、禁止生产、与正式种子/V1/V2 的区别、演示账号来源；若要在 AGENTS.md 增加「可选 demo 数据集不是种子版本」的契约解释，需用户明确批准后由文档工程师修改 | 新运维文档需分配 SDLC ID 并进入 doc-ids；AGENTS.md 不是普通文档，修改需任务授权 | RTM、部署检查清单、verify-docs、链接门禁 | 本任务只读，不直接改 AGENTS.md；不得把 demo 机制写成 `-seed` 默认行为 |
| **W-13** | [env.yaml](file:///workspace/guliangiam-epzqj76c/contracts/registries/env.yaml#L227-L248) 与 `.env.example` | Plan A 折叠三变量 | 登记 `ALLOW_SCHEMA_RESET`、`CONFIRM_BASELINE_FOLD`、`EXPECT_DATABASE_NAME` 的用途、生产限制、默认值与确认短语；运行 env 生成器 | env 注册表按现有 version 规则 | `gen_env_vars.py`、`check-registry-sync.py --strict`、零差异、部署文档 | 与 Plan A C5 同批；不得在 C2 前把折叠执行器混入产品功能 PR |
| **W-14** | `env.yaml`、`.env.example`、演示/Provider 文档 | 本批运行时变量 | 登记 `DEMO_MODE`、`CONFIRM_DEMO_LOAD`、`DEMO_ADMIN_PASSWORD`/`DEMO_USER_PASSWORD`（如采用）、`PROVIDER_PROBE_ALLOW_PRIVATE_NETWORK`，以及通知 Webhook 可能的超时/频控变量（若不固定在注册表） | 同上 | env 生成物、安全扫描、部署文档 | 所有密钥类变量只在 `.env.example` 放占位；默认值必须安全 |
| **W-15** | DES-014（账号字段/会话）、ADR-025（JIT）、console.md、[backup-and-dr.md](file:///workspace/guliangiam-epzqj76c/docs/operations/backup-and-dr.md) 等 | P1 首批主题 | 按 §3 切片补正式设计：A1/A2/A3、B1/B2/B3、C1/C2/C3、D0/D1/D3；每份文档补 ID/版本/状态/上下游/版本记录 | JIT 新 ADR 使用 **ADR-046**（若确需新 ADR）；DES 版本按 SDLC 升版；演练记录用受控测试/验收文档 | functional/AC/RTM、console 页面/路由/help 覆盖、open-items 证据 | 未演练不得关闭备份/回滚 open；未安全批准不得落地 JIT 代码 |

### 7.1 文档工程师执行顺序建议

1. **先做 W-01/W-02/W-09**：纠正 ID 与门禁盲区，避免后续 RTM 继续传播错误。
2. **再做 W-03/W-04/W-08**：清理引用、状态口径和 CHANGELOG，形成可审查的「编号纠正 PR」。
3. **W-05/W-06/W-07/W-10 可并行起草**，但状态必须是 draft/待评审；不要在 C2 前合并 Schema 相关 W-11。
4. **W-13/W-14 随实现 PR/Plan A C5 落地**，env 注册表与生成文件同 PR。
5. **W-12/W-15 随 P0-1、P1 切片交付**，文档中的命令、截图、AC 必须与真实实现/测试证据一致。

---

## 8. 代码切片、门禁与 Plan A C1–C5/G1–G5 编排

### 8.1 总顺序：先绿色基线与无 Schema 快赢，C2 后再开结构波次

| 泳道 | 现在（C2 前，可并行） | C2 准入门 | C2/C3/C4/C5 | C2 后首批 |
|---|---|---|---|---|
| **Plan A 折叠** | C1 archive-only；C2 差异盘点和冻结准备；不移动活动文件 | G1–G5 全绿 + PG18/Redis8 证据 + GHA/分支保护 URL | C2 重冻结 structure:V1/data:V2；C3 执行器；C4 两 units/legacy 负例/四场景/回滚演练；C5 文档/CHANGELOG | 新结构增量从 `structure:V2` 开始 |
| **P0-6 清障** | F1 有序 DELETE/test cleanup；F2 注入可控 clock；P0-5a 通知集成测试；F7/F8 完整克隆复验 | F1/F2 合并且目标测试确定性 RC=0；全量 `-p=1` 日志汇总 | 折叠演练库与测试库分离；保留 G3/G4 证据 | 不把清障测试资产改写成生产 Schema 变更 |
| **前端 P0-2/P0-3** | 启用现有 GuidedTour；StateView/EmptyState/QueryErrorResult 统一；三语真实文案与 14 语言回退 | 前端 typecheck/lint/format/test/build、i18n/UI wiring/help 门禁通过 | 与折叠无 Schema 冲突，可独立发布 | Tour 后端完成态若需持久化，C2 后再评用户偏好表 |
| **P0-4/P0-5** | P0-4 安全护栏、错误分类、未保存测试端点设计/实现（若不新增结构）；P0-5a 测试；W-05/W-06/W-10 草稿 | 不得新增未登记路由/错误/env；OpenAPI/权限/注册表同步 | 不把渠道 CHECK/绑定表塞入 C2 | P0-5b/c：`webhook/slack/teams`、绑定/模板/台账/重放 |
| **P0-1 Demo** | ACR-11 已裁决；可做 compose profile/demo-init 原型与静态数据集审阅 | 不碰 V1/V2 种子、不写 schema_migrations；安全闸门评审 | C5 后在新链复验 demo loader | `make demo`/`demo-reset`、合成场景、演示文档 W-12 |
| **P1** | P1-C1 脱敏哨兵；P1-D0 JIT spec/ADR-046；P1-B3 只读策略中心 BFF 设计；P1-D3 备份恢复只读核对 | 无未批准 Schema/安全默认变更；脱敏不得破坏审计取证 | 备份恢复可与 C4 回滚演练合并证据，但不能互相替代 | A1/A2、B1 邀请码、B2 访问控制、B3 策略中心、C2/C3、D1 时效授权 |

### 8.2 建议代码/测试切片（每个切片独立可回滚）

1. **S0 / P0-6-F1（test-only，S）**：修复 `scopeauthorizer` 测试清理，使用有序 `DELETE` 或 owner 级 cleanup pool；禁止给 `guliangiam_app` 加 TRUNCATE、禁止改 DDL/RLS 来迁就测试。
2. **S1 / P0-6-F2（test-only，S-M）**：为 DSAR lifecycle 测试注入可控 clock；保留 7 天冷静期内 409 断言和超窗后成功断言；不得改弱生产 cooling window。
3. **S2 / P0-5a（测试，M）**：新增通知 PG 集成测试（build tag 与隔离 DSN）：并发 SKIP LOCKED 领取、过期租约回收、revision/fencing、attempt 唯一键、retry/dead/replay；输出日志和测试报告路径。
4. **S3 / P0-3（前端，S-M）**：新增/统一 StateView 与空态/错误态；接入现有 `ErrorAlert`、`QueryErrorResult`、`GlobalErrorBoundary`；不新增依赖，不做全局大重构。
5. **S4 / P0-2（前端，M）**：消费现有 `GuidedTour`，实现管理员/成员两套步骤；本地 `localStorage` 仅作「不再提示」，完成态以真实列表/接口数据判定；先不新增后端偏好表。
6. **S5 / P1-C1（后端+脚本，S-M）**：审计/日志/通知 attempts 脱敏双策略与哨兵；独立 PR，避免与折叠、通知渠道功能混杂。
7. **S6 / P0-4a（后端，M）**：Provider 测试分级、临时测试端点、SSRF/频控/审计与 DTO；若新增 env/错误码/权限/OpenAPI，必须同 PR 走 W-10/W-14。
8. **S7 / P0-4b（前端，S-M）**：Provider 表单/列表测试连接按钮、分级结果、429/超时/SSRF 错误文案、i18n/help。
9. **S8 / Plan A C1（文档/归档，S）**：仅按 Plan A v1.1 移动/归档明确清单内文件并留 manifest；不得移动活动路由、契约、脚本引用文件。
10. **S9 / Plan A C2–C5（折叠专项，L）**：抽 M-003 索引 hunk、重冻结 structure:V1/data:V2、执行器、两 units、legacy 负例、四场景、PG18 重放、回滚演练、env 登记与 CHANGELOG；与产品功能 PR 错峰，避免生成迁移冲突。
11. **S10 / P0-5b（C2 后，L）**：通知 Webhook 渠道 SPI、Schema 声明、绑定/密钥/模板、签名/SSRF、投递/重放、OpenAPI/权限/前端。
12. **S11 / P0-5c（C2 后，M）**：Slack/Teams adapter 与模板、测试发送、错误分类、前端渠道表单；依赖 S10。
13. **S12 / P1 主题批次（C2 后按 B1/B2/B6/B4-B8）**：
    - B1：账号/会话/注册/字段策略（A1→A2→A3，A3 需 Schema）；
    - B2：邀请码→访问控制→只读策略中心（邀请码需 Schema，策略中心可先 BFF）；
    - B6：脱敏→审计详情→安全看板（C1 可提前，C2/C3 随后）；
    - B4/B8：JIT spec→Schema/状态机/授权评估/回收作业→审计时间线；备份恢复演练穿插 C4/C5。
14. **S13 / P0-1 Demo（C5 后完整落地，M）**：demo profile、demo-init、静态数据集、场景命令、reset、横幅与文档；C2 前只做不接触种子链的原型和评审。

### 8.3 哪些可以并行，哪些必须等 C2

**C2 前可并行**：F1/F2、P0-2、P0-3、P1-C1、P1-D0、P1-D3 只读核对、P0-5a、P0-4 不涉及 Schema 的代码/安全加固、W-01…W-09 文档/门禁纠正、Plan A C1 归档。

**必须等 C2 Schema 冻结/折叠完成**：通知渠道 CHECK 与绑定表变更、邀请码配额/核销表、账号字段策略实体、JIT 时效授权/审批/回收状态、审计请求/响应体留存列、任何新的结构迁移和四方言生成物。

**必须等 G1–G5 满足后才能开始 C2**：F1/F2 未确定性修复、干净 PG18/Redis8 全量 `-p=1` 证据缺失、GHA required/canary URL 与分支保护证据缺失时，不得宣布折叠基线绿色，也不得用「本地大概通过」替代 G3/G4/G5。

### 8.4 门禁选择

- 后端功能：`go build ./... && go vet ./... && go test ./...`，目标包测试；`check-layers.sh`、`check-module-boundaries.sh --strict`。
- Schema/迁移：`check-migrations.sh`、`check-schema-parity.py`、`check-generated-zero-diff.sh`、隔离 PG18 重放；禁止对开发库执行 reset。
- 契约：`check-openapi-contract.sh`、`check-registry-sync.py --strict`、`gen_frontend_registry.py --check`、`check-doc-ids.py` 与 W-09 新门禁。
- 前端：`pnpm --dir web typecheck/lint/format:check/test:coverage/build`、`check-i18n-keys.py`、`check-ui-wiring.py`、`check-form-detail-patterns.py --strict`、help 零差异。
- 安全：`check-rls.sh`、`check-credential-masking.py`、SSRF/跨租户/越权/频控测试；审计读取与脱敏回归。
- 折叠/种子：`sync-seed-mirror.sh`、`validate_schema_replay.sh`、`verify_startup_scenarios.sh`、Plan A 三确认环境变量和精确库名校验。

---

## 9. 风险、未验证边界与证据附录

### 9.1 本报告的未验证边界

1. 本轮为**只读架构设计**：未启动 PG18/Redis8，未运行全量 Go/前端测试，未执行迁移、折叠、demo loader 或 Slack/Teams 真实联调；相关运行结论除引用仓库内已有测试/配置外均为 L4/L5。
2. 工作区是单提交浅快照（HEAD `b3e758b8475dedf850601d1465a33004f64d3313`），无法在本地验证远端提到的 `1a8d1d94` 修复；F7/F8 必须完整克隆 fetch 后复验，不能凭提交信息关闭。
3. Casdoor `ee/` 目录的许可证、代码可借鉴程度和素材版权未做法律核验；本报告只吸收产品信息架构/交互模式，不复制其代码、图标或文案。
4. 通知 worker 已有测试函数和 PG 模型不等于 AC-NOTIF-001…008 已关闭；仍缺干净 PG18 并发、租约、死信、Redis 故障和频控的归档证据。
5. 128 个 Provider kind 未逐类做真实连接验证；`structural_only` 不得对外表述为连接成功。
6. 私网 Webhook 放宽、审计请求/响应体留存、JIT 回收/调度、跨租户安全看板聚合均涉及安全/合规/SRE 风险，需要专门评审；本报告给出的是目标架构和最小切片，不是批准生产默认放开。
7. 本报告放在工作区根目录是用户明确要求的过程/设计交付；它不是受控 SDLC 文档，也不应写入 `docs/` 根目录或替代 W-01…W-15 的正式变更流程。

### 9.2 关键 L1 证据索引（以当前快照为准，行号可能随后续提交漂移）

- 文档 ID 撞车：`contracts/registries/doc-ids.yaml:180-183,268-271`；`docs/adr/ADR-045-notification-channel-orchestration.md:1-18`；`docs/adr/ADR-041-querykit-persistence-abstraction.md:1-21`；`scripts/check-doc-ids.py:40-56`。
- 通知渠道与可靠性：`internal/domain/notifications/channel.go:5-34`；`internal/domain/notifications/delivery.go:21-46`；`internal/app/notifications/worker.go:33-41,158-287`；`internal/infra/postgres/notificationledger/sql.go:125-187`；`contracts/schema/80_governance.yaml:650-664,843-906`。
- 既有业务 Webhook：`internal/transport/http/api/v1/webhooks/routes.go:6-82`；`contracts/schema/20_identity.yaml:1877-2008`；`contracts/registries/outbox.yaml:51-111`。
- Provider：`internal/transport/http/api/v1/providers/routes.go:73-80`；`internal/app/providers/test_connection.go:29-86`；`internal/app/providers/connection_capability.go:10-57`；`web/src/pages/providers/ProvidersPage.tsx:141-147`；`contracts/registries/provider-kinds.yaml:70-74`。
- 种子/Compose：`db/seeds/V1__guliangiam_seed_init.sql:47-149`；`internal/bootstrap/seed_sql/V2__admin_profile_enrich.sql`（不可变）；`internal/bootstrap/migrate.go:133-232`；`docker-compose.yml:69-135,151-251`。
- 前端资产：`web/src/shared/ui/GuidedTour/GuidedTour.tsx`；`web/src/shared/ui/ErrorAlert.tsx`；`web/src/shared/ui/QueryErrorResult.tsx`；`web/src/shared/i18n/locales/`（14 语言目录）。
- 审计与环境：`contracts/schema/60_audit.yaml:1-80`；`contracts/registries/env.yaml:227-248`；Plan A v1.1 `:194,:434-447,:616,:832`。

### 9.3 关联交付物

- Phase0 架构复审 v1.1：工作区 `.trae/documents/phase0-review-20261221/phase0-architecture-review-v1.1.md`；共享盘 `phase0-review/db-plan-a-fold-phase0-architecture-review-v1.1.md`；sha256 `eeced1e2783327389a5c62888d6e5f8f1abed1b5a27e5effce76c6395de4071f`。
- 输入：Casdoor 产品对标报告、P0/P1 Design Intake（含 DCR-01…10）、Plan A v1.1，均为只读输入；本报告不覆盖上述文件。

### 9.4 建议下一轮

1. 用户/架构负责人先批准 ACR-11、ACR-12 与 W-01…W-15 文档包优先级。
2. 测试/后端立即领取 S0/S1/S2；文档工程师领取 W-01/W-02/W-09。
3. 前端领取 S3/S4；安全负责人评审 S6 的 SSRF/频控/审计契约。
4. C2 冻结后再开放 S10/S11/S12 与 W-11，避免折叠和结构增量互相污染。

---

**报告结束。本文件仅为架构设计与变更建议；未修改产品代码、受控文档、注册表或生成物，未执行 commit/merge/push。**

