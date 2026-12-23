# 06 · 企微通讯录 Syncer 与 EduNexus 对接落地方案分析

> 性质：**只读落地方案分析**。本轮未修改代码、未提交、未运行构建/测试/迁移；所有结论基于指定基线的静态盘点。
>
> | 项 | 值 |
> |---|---|
> | 指定基线 | 最新 `origin/develop`（本轮先 `git fetch origin develop`） |
> | 基线 SHA | `b1d9942ef684180de1be3d06f6971deea2797b16` |
> | 提交信息 | `2026-12-24 00:01:43 +0800` · `merge: chore/release-artifacts release evidence for ac769b05` |
> | 最新结构迁移 | `db/postgresql/V35__notification_deliveries_notification_suppressions.sql`（下一结构版本为 V36，由声明生成，**不得手写**） |
> | 证据来源 | 临时只读 worktree `/tmp/giam-dev`（本地分支 `analysis/develop-readonly` 指向该 SHA）。本报告全部 `文件:行` 相对该 worktree / 该 SHA |
> | 工作区提示 | `/workspace/guliangiam-whux21cx` 的 HEAD 为 `43f4ec22`（`Develop (#11)`），与 `origin/develop` **无共同祖先**（独立上传快照），故其行号与本报告不对应，请勿混用 |
> | 参考材料 | `/home/trae/iam-launch-20261223/01-architecture-proposal-review.md`（基于更早的旧工作区快照，部分结论已被新基线推翻，见 §1.2） |
>
> **证据分级**：`[代码事实]` 直接读到的代码/SQL/契约文本；`[契约事实]` `contracts/`、`docs/adr/`、注册表中的声明（声明≠已验证运行）；`[推断]` 基于事实的架构判断或工作量估算；`[外部输入]` 企微/EduNexus 侧常识或待对方确认项。

---

## 0. 执行摘要（结论先行）

1. **企微 syncer 不是从零开始，也不建议另起 worker。** 基线已存在三层资产：企微登录 Provider（`internal/infra/idp/wecom_internal.go`、`wecom_third_party.go`）、通用目录同步框架与企微引擎（`internal/infra/syncer/`，13 种连接器）、以及完整的管理面（`internal/app/syncers/` + `internal/transport/http/api/v1/syncers/` + `web/src/pages/syncers/` + `syncers` 表 + 权限/审计/RLS）。**用户口径「保留 syncer、落在现有企业微信/provider 与 syncer 模块上扩展，不另起一套」与代码现状一致**。
2. **但现有企微同步链路存在一个致命断点和若干能力缺口，当前状态更像「可配置、可跑引擎单测」而非「可交付的通讯录同步」**：
   - 致命断点：企微引擎从 `config.ClientID/ClientSecret` 取 corpid/secret（`internal/infra/syncer/wecom_syncer.go:76-77`），而持久化模型 `domain.Syncer` 与 `domainToSyncerConfig` **没有这两个字段的映射**（`internal/domain/syncers/syncer.go:35-69`、`internal/app/syncers/operations.go:506-542`），`syncers` 表也无 client/agent/corp/secret 列（`contracts/schema/30_authz.yaml:757-884`，grep 无对应列）。HTTP/UI 建出来的 WeCom 同步器在运行时拿不到凭据，gettoken 必然失败 `[代码事实]`。
   - 能力缺口：**停用/离职不回写**（企微 `status` 字段解析后未消费，`wecom_syncer.go:55`，全文件无 `.Status` 使用）；**部门成员关系不落库**（部门只 upsert 成 groups，回调不带成员，`operations.go:376-488`）；**无调度接线**（`scheduler.go` 存在但 bootstrap 无 `NewScheduler/Start` 调用，仅能 `POST /syncers/{id}/run` 手动触发）；**无运行台账/失败重试**（只有 `last_sync_at`，逐用户错误仅在内存结果中；`retryableSyncError` 只有测试引用）；**身份命名空间与企微登录不一致**（同步写 `identity_type=external, provider_id="wecom"` 字面量，登录写 `identity_type=social, provider_id=<providers.id UUID>`，同一人会产生两条 identity，且唯一键不含 `organization_id`）。
3. **EduNexus「完美适配」不存在现成开关，但主干协议能力齐备**：GuliangIAM 可作为 OIDC Provider（9 个固定 claims、back-channel logout 已实现）、SCIM Server（Users/Groups CRUD+PATCH+过滤，DELETE=软停用+会话/令牌吊销）、SCIM 出站/JML（Joiner/Mover/Leaver 写 Outbox）、Webhook 事件外发（12 次退避+死信）、SCIM 对账 CLI 与报告表。**主要差距**：SCIM 入站缺 `Bulk`、`externalId` 幂等约束、教育属性（学号/院系）扩展；对账未运营化；SSF/CAEP 只有出站内核与表、无管理 API；真实 EduNexus 互操作属 L4 未验证；「EduNexus 作为人员权威源」按 ADR-030 复审条件**必须先做正式裁决**。
4. **三项必要性结论**：
   - **高校场景包：放弃产品化，保留轻量「项目交付配置包」**。仓内无任何高校领域模型/权限/菜单/i18n（`internal/`、`contracts/`、`web/src/` 搜「高校/教务/学籍」零命中）；唯一存量是开发脚本 `scripts/dev/casbin-tenant-ccbupt.sql`（头部自述直写库、绕缓存、需重启，**不能当生产场景包**）。EduNexus 本身承载教务/学籍，IAM 无需重复建设。
   - **DMZ/HA 成品：HA 对高校统一身份场景必要，但仓内没有成品，应作为「部署仓库 + 演练证据」交付，而非产品代码任务；DMZ 成品建议延后/放弃产品化**，优先复用校方既有 DMZ/网关/出网代理。根 `k8s.yaml` 只有 2 副本 Deployment+Service+PDB+HPA，无 Ingress/TLS/NetworkPolicy/PG/Redis/备份/迁移 Job；`dr.yaml` 的 RTO/RPO 是**目标不是实测**，备份恢复与切换未真实演练。
   - **PII 盲索引：对 EduNexus 本期不必要，建议延后**。对接主键是学工号/`externalId`/`userName`，不以证件号检索；且证件号不应由 EduNexus 推送（数据最小化）。**但必须纠正一个前提**：本仓**已经存证件号等低熵标识**——`user_profiles.id_card/passport_no/driver_license_no`（明文遗留列）与对应 `_sealed` 加密信封并存，且 profile upsert **仍在同时写明文列与密文列**（`internal/infra/postgres/users/repository_write.go:334-339`）；`identity_verifications` 也存 `id_number` 与 `_sealed`，并有盐化 SM3 的 `subject_ref`。全仓**不存在**盲索引/HMAC 检索列。当前更优先的合规动作是完成明文证件列封存回填与停写，而非新建盲索引。

---

# 1. 基线、方法与对参考报告的更正

## 1.1 基线核验 `[代码事实]`

- 本轮执行 `git fetch origin develop`，`origin/develop` = `b1d9942ef684180de1be3d06f6971deea2797b16`（fetch 后 `git rev-parse origin/develop` 实测）。
- 当前 `/workspace/guliangiam-whux21cx` 在 `trae/agent-a7ba5312da38c730` 分支，HEAD `43f4ec22`，`git merge-base` 与 `origin/develop` 无共同祖先，`git diff` 显示 1134 文件、约 50 万行删除——判断为**独立上传的快照仓**。为避免行号错位，分析在 `/tmp/giam-dev` 的只读 worktree（`git worktree add -b analysis/develop-readonly /tmp/giam-dev origin/develop`）中完成；未改动工作区文件、未提交。
- 迁移链：`db/postgresql/` 最大版本 **V35**；MySQL 方言目录仅 V1（独立方言基线，与本方案无关）。
- 结构变更路径（若后续批准实施）：改 `contracts/schema/*.yaml` → `python3 scripts/gen_schema.py` 生成 V36 与配对回滚/快照/四方言 → 过 `bash scripts/check-migrations.sh`、`python3 scripts/check-schema-parity.py`、`bash scripts/check-generated-zero-diff.sh`（AGENTS.md §4.1 Schema 流；门禁脚本均存在：`scripts/gen_schema.py`、`scripts/check-migrations.sh`、`scripts/check-generated-zero-diff.sh`）。

## 1.2 对 `01-architecture-proposal-review.md` 的事实更正

参考报告基于更早的旧工作区（其文内自述 V34 时代、`/workspace/guliangiam-0vs7ope7`），以下结论在 `b1d9942` 基线上**已过时**，本报告予以更新：

| 01 报告旧结论（大意） | b1d9942 基线实况 | 证据 |
|---|---|---|
| 未检索到企业微信/通讯录 syncer 实现，建议新建 | **已存在**企微通讯录引擎 + 通用 syncer 框架 + 管理 API/UI/表/权限/审计；但生产闭环未完成（见 §2） | `internal/infra/syncer/wecom_syncer.go:16-23`、`factory.go:17-46`、`internal/app/syncers/service.go`、`internal/transport/http/api/v1/syncers/routes.go:10-63` |
| 证件号等 PII 存储与盲索引情况不明 | 已有证件明文列 + `_sealed` 加密列 + IDV 盐化哈希 `subject_ref`；无盲索引 | `contracts/schema/20_identity.yaml:473-493,2450-2476`、`internal/app/idv/subject_ref.go:29-42` |
| SCIM 能力需重点评估 | SCIM Server 全量 CRUD/PATCH/过滤已在 PG 闭环（OPEN-API-43 已关闭），出站 JML、对账 CLI/报告表、SSF 内核均已存在 | `contracts/registries/open-items.yaml` OPEN-API-43；`internal/app/scim/service_user.go:303-331`；`internal/outbound/scim/jml.go:88-158` |
| （推断）SSF/CAEP 基本空白 | SSF receiver **表 + 出站投递内核 + MySQL/PG 仓储**已存在（OPEN-API-74 已关闭 MySQL 投递），缺的是管理 API 与真实互操作 | `contracts/schema/80_governance.yaml:1286-1301`、`internal/outbound/ssf/handler.go`、OPEN-API-74 |
| OIDC 登出能力弱 | back-channel logout 端点、服务与 discovery 标志已落地；front-channel 标志存在注释/赋值漂移待实测 | `internal/transport/http/api/v1/auth/routes.go:148`、`internal/app/auth/backchannel_logout.go`、`internal/app/auth/oidc_discovery.go:176-183` |

01 报告中仍然成立的判断：外部系统作为身份权威需裁决（与 ADR-030 复审条件一致）、user_identities 缺租户内唯一约束的风险、部署/HA 与真实演练缺口、不得手写 DDL/种子版本等，本报告在新基线上重新取证后沿用。

---

# 2. 任务一 · 企微通讯录 Syncer 盘点与设计

## 2.1 现有能力盘点（按层）

### 2.1.1 企业微信相关模块全景 `[代码事实]`

| 部件 | 位置 | 已实现能力 |
|---|---|---|
| 企微内部应用**登录** Provider | `internal/infra/idp/wecom_internal.go:21-35,87-130,132-220` | `qrConnect`、`gettoken`、`getuserinfo`、`user/get`；code→UserID→姓名/邮箱/头像 |
| 企微第三方/代开发登录 | `internal/infra/idp/wecom_third_party.go:23-35,79-123,125-177` | `3rd_qrConnect`、`get_provider_token`、`get_login_info`（open_userid/userid） |
| Provider 注册表 | `contracts/registries/provider-kinds.yaml:43-44` | `wecom_internal`、`wecom_third` 均 `routable: true`（`subsystem: legacy`）；通知渠道另有 `wecom_app`（见 `internal/bootstrap/runtime_notification.go` 注册，03 报告已取证） |
| **通讯录同步引擎** | `internal/infra/syncer/wecom_syncer.go` | 见 §2.1.2 |
| 通用同步框架 | `internal/infra/syncer/engine.go:13-40` | `Syncer` 接口（`SyncUsers/SyncGroups/TestConnection`）、`SyncerConfig`（含 `EnableSync/SyncInterval/IsReadOnly/LastSyncAt/OnUserSynced/OnGroupSynced`） |
| 引擎工厂 | `internal/infra/syncer/factory.go:17-46` | `wecom` 已注册到 `GetEngine`（另有 dingtalk/lark/feishu/ldap/okta/azuread/google 等共 13 种） |
| 调度器（库内，未接线） | `internal/infra/syncer/scheduler.go:40-63` | 按 `SyncInterval` 生成 cron（默认 1h）、单次 5min 超时；**bootstrap 无调用方**（全仓 grep `syncer.NewScheduler/StartScheduler` 在 `internal/bootstrap` 无命中）`[代码事实]` |
| 应用服务 | `internal/app/syncers/`（`service.go`、`crud.go`、`operations.go`、`mapper.go`、`dto.go`、`audit_outbox.go`、`lock.go`） | CRUD、手动 run、连通性测试、UoW 事务、进程内互斥 + PG advisory lock、审计与 Outbox 嵌入 |
| 管理 API | `internal/transport/http/api/v1/syncers/routes.go:10-63` | `GET/POST /api/v1/syncers`、`GET/PUT/DELETE /{id}`、`POST /{id}/run`、`POST /{id}/test-connection` |
| 权限键 | `contracts/registries/permissions.yaml:84-87` | `syncers:read` / `syncers:write` / `syncers:admin`（DELETE 显式 PEP 覆盖）/ `syncers:run`（手动运行与测试） |
| 持久化表 | `contracts/schema/30_authz.yaml:757-896` | `guliangiam.syncers`：`organization_id`、`type/host/port/base_dn/username/password/...`、`sync_interval/field_mapping/column_mapping/is_enabled/is_read_only/last_sync_at/revision`；`uq_syncers_org_name`（:885）、`rls: true` |
| 凭据加密 | `internal/infra/postgres/syncers/repository.go:95-125` | `password`、`ssh_password` 以 AES-256-GCM 加密（`syncerEncryptedMapper` + 行级 AAD）；加密列注册表 `internal/platform/crypto/reencrypt_job.go:107-108`，门禁 `scripts/check-encrypted-columns.py:84,101` |
| 审计事件 | `contracts/registries/events.yaml:68` | `syncer.created/updated/deleted`、`syncer.user.created/updated`、`syncer.group.created/updated`、`syncer.sync_completed`（**无停用/解绑/回调事件**） |
| 前端 | `web/src/pages/syncers/`（`SyncersPage.tsx`、`SyncerCreatePage.tsx`、`SyncerDetailPage.tsx`、`useSyncerDetailPageController.ts`） | 列表/新建/详情；WeCom 复用 `syncer.userLabel.wecom`、`syncer.passwordLabel.wecom` 标签（`SyncerCreatePage.tsx:63,76`） |
| 身份落库 | `user_identities` 表 `contracts/schema/20_identity.yaml:652-716` | `provider_id VARCHAR(255)`（:660 附近）、`identity_type`（:665）、`subject`；唯一键 `uq_identity_provider_subject (identity_type, provider_id, subject)`（:708）；`rls: true` + 经 users 的 indirect 谓词（:701） |

### 2.1.2 企微引擎已实现的 API 与映射 `[代码事实]`

- access token：`GET qyapi.weixin.qq.com/cgi-bin/gettoken?corpid=&corpsecret=`，corpid/secret 取自 `config.ClientID/ClientSecret`（`wecom_syncer.go:60-107`，关键行 :76-77）；`config.APIURL` 可覆盖（测试/代理）。
- 部门列表：`/cgi-bin/department/list`，支持父部门 id（`wecom_syncer.go:300-352`）。
- 部门成员：先收集部门 ID，再按 `department_id` 调用户列表，逐部门拉取并按 `userid` 去重（`wecom_syncer.go:361-432`）。
- 用户同步主循环：支持 `LastSyncAt` 增量过滤（但代码注释提示企微 `modify_time` 口径不可靠，建议全量比对），默认映射 `userid→username`、`department→groups`、部门 `id→groupId`，支持 `AttributeMap` 自定义（`wecom_syncer.go:109-178,232-298`）。
- 部门同步：`OnGroupSynced` 回调 upsert，区分读写/只读模式（`wecom_syncer.go:180-221`）。
- HTTP 客户端使用 `ssrf.SafeHTTPClient`（`wecom_syncer.go:16-23`），具备 SSRF 基线防护。
- 测试：`internal/infra/syncer/syncer_test.go:150-181` 覆盖字段映射；OPEN-API-75（open/medium）记录含 Syncer 在内的 P10 批次已按官方手册做 httptest 契约校准，**真实企业微信租户联调证据缺失**（L4）。

### 2.1.3 应用层回写语义（同步结果如何落库）`[代码事实]`

入口 `Service.RunSyncerForOrganization`（`internal/app/syncers/operations.go:59`）：

1. 加载 syncer → 校验启用 → 进程内 `running` 互斥（:544-549）→ PG advisory lock `syncers:syncer:<id>`（:87-90，复用 DB-061 锁，多副本安全）。
2. `domainToSyncerConfig` 把领域对象转引擎配置（`operations.go:506-542`），随后 `engine.SyncUsers/SyncGroups`（:128-138）。
3. **无论是否存在逐用户失败，只要 SyncUsers 不返回硬错误，就推进 `last_sync_at` 并 `revision++`**（`operations.go:142-148`）；SyncGroups 的硬错误被吞进 `GroupSync.Errors`，不影响成功状态（:134-138）。
4. 用户回写 `createUserWriteBack`（`operations.go:179` 起）：
   - 先按 `GetByProviderIdentity(ctx, providerID="wecom", externalID=userid)` 查身份（:188）；
   - 命中则更新 profile（显示名/邮箱/手机等，:194-234 区间），**不改状态、不改 username、不维护部门**；
   - 未命中则按 `username`（默认即企微 userid）兜底查本地用户（:237 起），命中则补建 identity（`ProviderID: "wecom"`，:262）；
   - 仍无则创建**新的 active 用户**：`RegisterSource: "wecom"`（:322）、identity `IdentityType:"external", ProviderID:"wecom"`（:334-343），**不设密码/凭据**（无法直接密码登录，需走 SSO 或激活流程）。
5. 组回写 `createGroupWriteBack`（`operations.go:376`）：按名称匹配 upsert `groups`，**不写入组成员关系**。
6. 审计：运行结束嵌 `syncer.sync_completed`（`operations.go:155-159`）；CRUD 嵌 `syncer.created` 等（`internal/app/syncers/crud.go:72-85`）。

### 2.1.4 与企微登录身份的关系（关键一致性风险）`[代码事实]`

- 扫码登录成功后写 `user_identities`：`IdentityType: loginMethodSocial`（常量值为 social 类）、`ProviderID` 为 `providers` 行 ID（`internal/app/auth/social_login.go:712,771`；Provider 配置以 `provider.ID` 构造，见同文件 :124-127）。
- 通讯录同步写的是 `("external", "wecom", <userid>)`（`operations.go:262,338`、`wecom_syncer.go:156`）。
- 唯一键 `uq_identity_provider_subject (identity_type, provider_id, subject)` **不含 organization_id**（`20_identity.yaml:708`），而 `provider_id` 是自由 VARCHAR 而非指向 `providers.id` 的外键（`20_identity.yaml:660` 附近）。
- 推论 `[推断]`：
  - 同一企微成员先扫码、后同步（或反之）会得到**两条身份记录**，依赖 username 兜底才能合并到同一 `users` 行；一旦企微 userid 与平台 username 规则不一致或 username 被管理员修改，可能产生重复账号。
  - `"wecom"` 是跨租户字面量命名空间：SaaS 多组织各自有企业微信 corp，若不同 corp 出现相同 userid（如 `zhangsan`），会在全局唯一键上冲突；RLS 只隔离读，唯一约束是全局的。单高校单租户部署不触发，但产品化多租户必须解决。

## 2.2 缺口清单（对照任务要求的七个能力域）

| 能力域 | 现状 | 缺口 | 证据分级 |
|---|---|---|---|
| 成员创建 | 可创建 active 无密码用户 + external 身份；有 username 兜底合并 | `register_source="wecom"` 为自由文本（`users.register_source` 是 TEXT，仅注释枚举，未见 CHECK 约束，`20_identity.yaml:61-65` 附近）；无激活/通知/设密串联；创建与身份写入虽在 UoW 内，但与登录身份可能分裂 | `[代码事实]`+`[推断]` |
| 成员更新 | 更新 profile 基础字段 | 不改 username、不改状态、不更新部门成员关系；自定义字段映射落库范围有限；`last_sync_at` 推进后增量失败用户无补偿 | `[代码事实]` |
| 成员停用 | **无**。企微成员 `status`（1 已激活/2 已禁用/4 未激活/5 退出企业，语义为 `[外部输入]` 企微官方定义，需以官方文档复核）被反序列化（`wecom_syncer.go:55`）但全文件无消费；全量拉取后「本次未出现的用户」也不做离职 diff | 需新增：停用/离职判定（状态字段 + 缺失比对两种来源）、停用动作（建议复用 `IsForbidden=true` + 会话/令牌吊销同事务，SCIM DELETE 已有成熟范式 `service_user.go:303-331`）、误禁用熔断（拉取失败/部门不全时禁止批量停用） | `[代码事实]`+`[推断]` |
| 组织映射 | 部门列表 → `groups` upsert（名称/外部 ID） | 不维护部门→成员；不持久化 `parentid/order` 层级；无部门停用/删除策略；企微部门与平台「组织（租户）」是两个概念，不能把部门映射成 `organizations` | `[代码事实]` |
| 身份映射 | `user_identities` + username 兜底 | 与登录身份命名空间不一致（§2.1.4）；唯一键无 org 维度；无「解绑企微」专用流程（仅有通用身份替换/删除：`PUT /api/v1/users/{id}/identities`（`users/routes.go:134`）、`DELETE /api/v1/users/{id}/identities/{identityId}`（:198）、自助 `DELETE /api/v1/auth/identities/{identityId}`（:596））；无解绑审计语义与同步游标清理 | `[代码事实]` |
| 幂等 | 单轮内按 userid 去重；回写先查 identity 再查 username；advisory lock 防并发 | 无跨轮次持久化游标/外部 ID 映射表（靠 identity 表隐式承担）；重复执行安全但「更新/停用」幂等规则不完整；全局唯一键的多租户冲突（§2.1.4） | `[代码事实]` |
| 失败重试 | 引擎收集逐用户 `Errors/Failed`，整批不中断；advisory lock | 错误不落库（无 sync_runs/sync_errors 表，`syncers` 只有 `last_sync_at`）；`retryableSyncError`（`operations.go:551-560`）**仅被测试引用**，生产路径无重试/退避；无死信/告警；部分失败仍推进时间戳 | `[代码事实]` |
| 审计 | CRUD + 运行完成 + 用户/组 upsert 有事件 | 无停用、解绑、回调接收、批量失败事件；审计 meta 目前只放 ID/名称/org（`crud.go:81-85`、`operations.go:160-165`），做法正确（不含手机号/证件明文），新增事件应保持 | `[代码事实]` |
| 凭据配置（额外致命项） | 表有加密的 `password/ssh_password`；前端有 WeCom 用户名/密码标签 | 引擎要的是 `ClientID/ClientSecret`（corpid/secret），domain/DTO/表均无对应通道，`domainToSyncerConfig` 不映射 → **UI/API 建的 WeCom syncer 运行时凭据为空**；也无 `agentid`、通讯录 secret 与应用 secret 区分、回调 Token/EncodingAESKey、可见范围/部门选择等配置 | `[代码事实]` |
| 实时性（额外缺口） | 仅手动 run + 库内未接线的 cron | 无企微「通讯录变更回调」（`change_contact`）接收端点：全仓 grep `change_contact/contact/change` 在 `internal/` 零命中；无回调签名校验/去重/重放保护 | `[代码事实]` |

## 2.3 设计方案：扩展现有模块，不另起一套

### 2.3.1 目标架构（推荐方案 A：单体内扩展）

```
企微管理后台 ──(通讯录变更回调, 可选 P2)──▶ transport: wecom callback 端点（签名+AES 校验、幂等去重）
企微 OpenAPI ◀── HTTPS(ssrf.SafeHTTPClient / 可配代理)── internal/infra/syncer/wecom_syncer.go（扩展）
                                                              │ SyncUsers/Groups 回调
                                                              ▼
                         internal/app/syncers（现有 UoW/审计/Outbox/advisory lock）
                                                              │
              ┌───────────────────────────────────────────────┼──────────────────────────────┐
              ▼                            ▼                            ▼
   user_identities（统一命名空间）  users/user_profiles      groups + 成员关系（group_users）
              │                                                                            │
              └──────────────▶ 停用复用 IsForbidden + 会话/令牌吊销（同 SCIM DELETE 范式）◀──┘
管理面：现有 /api/v1/syncers + web/src/pages/syncers（扩展 WeCom 专用字段与运行记录页）
调度：bootstrap 接线现有 infra/syncer/scheduler.go（多副本由 advisory lock 保证单实例执行）
```

**不建议独立 worker/独立服务**的理由 `[推断]`：同步回写强依赖现有 UoW、仓储、审计嵌入、advisory lock 与加密 mapper，另起 worker 会复制整套组合根与租户上下文；当前同步是分钟/小时级低频任务，主进程内嵌调度 + DB 锁足够。只有当校方网络要求「连接器必须落在 DMZ、主平台不直接出网」时，才演进为**方案 B：DMZ 轻量 connector**（见 §2.3.6、§4.2）。

### 2.3.2 凭据与配置：先桥接、后归一

- **P1 最小桥接（不加列）**：对 `type=wecom` 明确约定复用现有加密列——`username` 存 corpid（映射到 `SyncEngineConfig.ClientID`）、`password` 存通讯录 secret（映射到 `ClientSecret`），在 `domainToSyncerConfig`（`operations.go:506-542`）按类型补 `ClientID=s.Username`、`ClientSecret=s.Password`，并在 WeCom 前端表单把标签/校验/帮助文案改为「企业 ID（CorpID）」「通讯录同步 Secret」，隐藏无关的 host/baseDN 字段。该方案**零结构变更**，立即打通致命断点。
  - 注意：现有 `password` 已在加密列注册表与 mapper 保护内（`repository.go:95-125`），不要新增明文字段。
- **P2 归一（需要 schema 变更时走声明流）**：给 `syncers` 增加 `provider_id UUID NULL`（关联 `providers.id`，复用 `wecom_internal` 的 corpid/secret 与 token 能力）、`agent_id VARCHAR(64)`、`extra_config JSONB`（回调/可见范围/停用策略等非密钥配置）；secret 仍只存 providers 加密列或 syncers 加密列，禁止入 `extra_config`。改 `contracts/schema/30_authz.yaml` 的 `syncers` 表定义 → 生成 V36 → 过迁移/零差异/四方言门禁。
  - RLS：`syncers` 已是 direct 类（含 `organization_id` 且 `rls: true`，`30_authz.yaml:757` 起），加列不改变隔离分类；若新增独立表（如 `sync_runs`），必须含 `organization_id` + `rls: true` + 谓词，并满足 `contracts/registries/tenant-isolation.yaml:5-14` 与 `scripts/check-tenant-isolation.py:11-13` 的分类规则（direct/indirect/self_scoped/platform_scoped/global）。
  - 不建议把企微部门建成 `organizations`（租户）：部门是租户内组织结构，映射到现有 `groups`/部门关系即可，避免污染租户隔离顶层。

### 2.3.3 身份映射统一（建议 P1 内解决，至少先止血）

- 短期止血：同步写身份时，`provider_id` 不再使用全局字面量 `"wecom"`，改为引用该租户的 `providers.id`（P1 桥接期可在 `syncers` 配置中存 provider 引用或用 `type+org` 解析），使扫码登录与通讯录同步落在同一 `(identity_type, provider_id, subject)` 命名空间；`identity_type` 取值需与登录侧常量对齐（现状 `social` vs `external` 不一致，需在 app 层统一裁决，建议复用同一 provider 身份类型）。
- 冲突处理顺序保持「identity 精确匹配 → 租户内 username/externalId 兜底 → 新建」，并在新建前增加**租户内**冲突检查，避免全局唯一键跨租户误伤。
- 中期（schema 变更，P2）：评估把唯一键调整为租户内唯一（如 `(organization_id, identity_type, provider_id, subject)` 的部分唯一索引，参照 users 已有的 `uq_users_org_username_active`、`uq_user_profiles_email_active`（`20_identity.yaml:532`）模式）。**必须先做存量重复盘点**——OPEN-API-109 已记录「存量重复会让 V31 唯一索引创建失败并整笔回滚」的同类教训，不得直接加索引。
- 解绑：复用现有通用身份删除端点（`users/routes.go:198`、`auth/routes` 自助 :596），在 syncer 详情页提供「解绑企微身份」操作时，复用 `users:write`/本人身份权限与现有审计；不新增平行解绑表。若产品要求「解绑后下次同步不再自动绑定」，需要在 `user_identities` 增加抑制标记（如 `link_state` 已有状态机与 CHECK 约束，优先扩展状态而非加表；变更走 schema 声明）。

### 2.3.4 停用/离职、组织与成员

- **停用判定双来源** `[推断]`：①企微 `status∈{2,5}`（语义以官方文档复核）→ 停用；②全量比对时「上一轮在册、本轮消失」且连续 N 轮（建议 2）缺失 → 标记待停用/停用。
- **安全熔断**：当部门列表/成员列表 API 失败、返回数低于上轮阈值（如 <50%）或单部门拉取不完整时，**只更新成功部分，禁止执行批量停用**；该轮标记 `partial/failed` 并告警。这是防止企微接口分页/权限异常导致全员误禁用的关键。
- **停用动作复用 SCIM 范式**：`IsForbidden=true` + `RejectLastActiveAdminDeactivation` 保护最后管理员 + 同事务吊销会话/刷新令牌 + 审计 `user.updated{deactivated:true,source:"wecom_syncer"}`（范式见 `internal/app/scim/service_user.go:303-331`）；不要物理删除用户（审计/外键/留痕要求）。
- **部门成员**：在组回写中把企微 `department` 列表转为 `groups` 成员关系（现有 group→users 关联，SCIM Group 写入已示范 `group.Users = members`，`internal/app/scim/service_group.go:102-108,142-148`）；成员值必须映射为本地 `users.id`（经 identity/username 解析），解析失败的进入错误清单，不写悬挂关系。部门层级 `parentid` 可存入 groups 的现有层级字段或 `properties` JSONB（先核表结构，避免加列）。
- 不建议做 IAM→企微的反向写（改企微组织/成员）：本期定位为「企微为源、IAM 为落地」的单向入站同步，反向写会引入企微管理员权限与一致性双向问题。

### 2.3.5 幂等、重试、运行台账与调度

- **幂等**：以企微 `userid` 为外部键，所有写操作保持「先查后写 + 唯一约束兜底 + 冲突映射」（参考 `mapUserWriteConflict` 对 `uq_identity_provider_subject` 的处理，`internal/infra/postgres/users/repository_write.go:343-364`）；一轮同步可安全重放。
- **P1 运行台账（建议新增一张表，走声明流）**：`guliangiam.sync_runs`（或 `syncer_runs`）：`id/organization_id/syncer_id(FK CASCADE)/trigger(manual|scheduled|callback)/status(running|succeeded|partial|failed)/users_created/users_updated/users_deactivated/groups_*/error_summary JSONB/started_at/finished_at/revision`；如需逐条错误，再加 `sync_run_items`（或先用 `error_summary` JSONB 截断存储，避免过度设计）。两表均 direct RLS。配套：
  - 权限沿用 `syncers:read`（看运行记录）/`syncers:run`（手动触发），无需新键；若新增「停用确认/批量处置」动作再评估新键并登记 `permissions.yaml` + 路由 `Permission` + OpenAPI 生成 + 前端 registry/i18n 门禁（AGENTS §4.1）。
  - 新审计事件建议：`syncer.user.deactivated`、`syncer.user.unlinked`、`syncer.callback.received`（仅记录元数据与去重 ID，不记通讯录 payload 中的手机号等明文）；在 `contracts/registries/events.yaml:68` 的 `syncer` 列表登记，并在同一 UoW 内 `embedAuditEvent`（范式 `operations.go:150-170`、`internal/app/syncers/audit_outbox.go`）。
- **重试语义**：同步器是拉取型批处理，建议**整轮可重放、单用户错误隔离**：网络/5xx/限流（企微返回 errcode 45009 频控等，`[外部输入]`）按指数退避重试 3 次（可让 `retryableSyncError` 真正接入或在企微 client 内实现），4xx/配置错误不重试；失败用户进入 run 错误清单，下轮全量自然补偿。**不建议**为此引入重型死信队列——Outbox/死信是领域事件外发设施（`contracts/registries/outbox.yaml:33-42`），不要与同步拉取台账混用。
- **调度**：在 bootstrap 接线现有 `internal/infra/syncer/scheduler.go`（按各 syncer 的 `sync_interval` 注册 job），多副本并发由现有 PG advisory lock（`operations.go:87-90`）保证只有一个实例执行；调度循环需随服务优雅关闭，并暴露运行指标（最近成功时间/计数）。独立 `cmd/*-worker` 不是必需（主进程内嵌即可，参考 deployment.md:331 对主进程已含部分调度器的说明）。
- **回调（P2，可选但推荐）**：新增**公开无登录态**端点（如 `/api/v1/integrations/wecom/contact-callback`），使用企微回调签名 + EncodingAESKey 解密 + `MsgSignature/Timestamp/Nonce` 校验，按 `MsgId/ChangeType+UserID+Time` 做幂等去重（可复用短期状态表/Redis，先查 `contracts/registries/short-lived-state.yaml` 现有设施），回调只做「标记脏 + 触发增量/全量同步」，不在请求内做重活；该端点走协议面/公开面路由分类与限流，**不使用 `syncers:run` 管理权限**，但必须验签、限 body 大小、记审计（不含敏感明文）。

### 2.3.6 独立 worker / DMZ connector 的取舍

- **方案 A（推荐）**：主应用内嵌调度 + 现有 syncer 栈，适合校园内网直连企微 API（经校园出网代理）。
- **方案 B（仅在网络强制时）**：若校方安全策略要求「只有 DMZ 区能出网到 `qyapi.weixin.qq.com`，应用区不能直连」，再新增 `cmd/contact-connector`（参考 `cmd/outbox-worker` 独立命令形态与 deployment.md:331 的部署说明）部署在 DMZ，通过拉取平台任务/回传结果与主区交互。此时仍**复用 `internal/infra/syncer/wecom_syncer.go` 的 API/映射代码**，只把编排与存储交互改为远程契约，避免「另起一套同步逻辑」。是否需要属于 §4.2 的部署裁决项。

### 2.3.7 Schema / 注册表 / 迁移 / RLS 检查单（实施时）

1. 结构变更只改 `contracts/schema/30_authz.yaml`（syncers 及新运行表）或对应域 yaml，跑 `scripts/gen_schema.py` 生成 **V36** 与 `db/rollback/` 配对回滚，更新快照与四方言；**禁止手改 `db/postgresql/*.sql`、`internal/bootstrap/schema_sql/*.sql` 与前端生成类型**（AGENTS 不变量 1）。
2. 新表必须 `organization_id` + `rls: true` + 谓词；分类与 `contracts/registries/tenant-isolation.yaml` 对齐，过 `check-tenant-isolation.py`。
3. 新权限键（如确需）同步 `contracts/registries/permissions.yaml`、路由声明 `Permission`、OpenAPI 生成、前端 registry/i18n（`gen_frontend_registry.py --check`、`check-i18n-keys.py`、`check-ui-wiring.py`）。
4. 新审计事件登记 `contracts/registries/events.yaml`；凭据类字段进加密列注册表 `scripts/check-encrypted-columns.py` 与 `internal/platform/crypto/reencrypt_job.go`。
5. 验证：`go build ./... && go vet ./... && go test ./internal/app/syncers/... ./internal/infra/syncer/... ./internal/transport/http/api/v1/syncers/...`、`bash scripts/check-layers.sh`、`bash scripts/check-module-boundaries.sh --strict`、`bash scripts/check-migrations.sh`；真实 PG 集成测试用**隔离库** `POSTGRES_TEST_DSN` 串行（`-p=1`），禁止指向开发库（AGENTS §6）。

## 2.4 P1/P2 切片与人日估算

> 以下为架构师粗估 `[推断]`，单位人日，含设计微调、编码、单元/集成测试与门禁自修；**不含**真实企业微信联调等待、校方网络/账号准备与前端视觉走查的日历时间。建议实施前用 task breakdown 校准 ±30%。

### P1 — 「真实企微租户可手动/定时跑通，且不会误删人」（约 11–18.5 人日）

| # | 切片 | 主要改动 | 估算 |
|---|---|---|---|
| W1 | 凭据断点桥接 | `domainToSyncerConfig` 按 wecom 映射 ClientID/Secret；WeCom 表单字段语义/校验/帮助文案；连通性测试走通 gettoken | 0.5–1.5 |
| W2 | 创建/更新/身份合并闭环 | 统一 provider 命名空间止血；identity→username→新建链路在 PG 集成测试覆盖；多租户冲突用例 | 1.5–2.5 |
| W3 | 停用/离职 + 安全熔断 | status/缺失双来源判定、阈值熔断、`IsForbidden`+会话令牌吊销复用、最后管理员保护、审计事件 | 2–3 |
| W4 | 部门与成员关系 | 部门 upsert 层级保留、成员解析与 group 关联、失败清单 | 1.5–2.5 |
| W5 | 运行台账 | `sync_runs`(+可选 items) schema 声明→V36 生成、仓储、run 详情 API、前端运行记录/错误展示 | 2.5–4 |
| W6 | 调度接线与可观测 | bootstrap 接 scheduler、advisory lock 多副本验证、指标/最近状态、优雅关闭 | 1–2 |
| W7 | 测试与门禁 | httptest 契约扩充（token 失效/分页/频控/残缺部门）、PG 集成（隔离库）、前端 typecheck/lint/test、schema/权限/i18n 门禁 | 2–3 |
| 合计 |  |  | **11–18.5** |

### P2 — 实时性、运营化与产品化（约 15–25 人日，含外部联调）

| # | 切片 | 估算 |
|---|---|---|
| W8 | 企微通讯录变更回调（验签/AES/去重/脏标记/限流/审计） | 2–3 |
| W9 | 凭据归一到 `providers`（`syncers.provider_id/agent_id/extra_config`，数据迁移与双读兼容） | 2–3 |
| W10 | 解绑/冲突管理 UI、`link_state` 抑制、租户内唯一索引存量清理与迁移 | 2–3 |
| W11 | 失败重试/告警/对账视图（run 错误重放、与 §3 对账能力复用） | 2–4 |
| W12 | 真实企业微信租户 L4 联调（通讯录 secret、可见范围、频控、回调、离职场景）与验收脚本 | 3–5（依赖外部账号/网络） |
| W13（条件触发） | DMZ connector（方案 B）独立命令与部署清单 | 3–6 |

---

# 3. 任务二 · EduNexus 连接器：对接边界、契约缺口与分期

## 3.1 对接边界与推荐拓扑

EduNexus 是本公司高校业务系统（教务/学籍/开通编排），建议定位为**人员权威源与业务系统（RP + SCIM Client + 事件消费方）**，GuliangIAM 定位为**统一身份/认证/粗授权与审计面（OP + SCIM Server + 事件供给方）**：

```
① 登录：EduNexus ──OIDC Authorization Code(+PKCE)──▶ GuliangIAM（OP：discovery/JWKS/id_token/userinfo/back-channel logout）
② 入站开通：EduNexus 编排 ──SCIM 2.0 Users/Groups(HTTPS+Bearer)──▶ /scim/v2（创建/更新/PATCH/停用/组成员）
③ 撤权事件：GuliangIAM ──Outbox→Webhook(HMAC)/SSF(CAEP)──▶ EduNexus（user.deactivated / session.revoked / role.*）
   或反向：EduNexus 离职/毕业流程 ──SCIM PATCH active=false / DELETE──▶ GuliangIAM（推荐主路径，同步强一致）
④ 对账：EduNexus 导出 expected-state JSON ──scim-reconcile（CLI/cron）──▶ GuliangIAM/下游 diff 报告
⑤ 企微：作为另一个身份源/通知与登录通道，经 §2 syncer 并入同一 IAM 身份；不与 EduNexus 互写
```

**职责边界建议** `[推断]`：学号/工号、院系、学籍状态、课程/成绩等业务数据留在 EduNexus；GuliangIAM 只存登录标识、联系方式（最小化）、账号状态、角色/组与认证凭据。**不要让 EduNexus 直连 GuliangIAM 数据库或共享用户表**；所有集成走 OIDC/SCIM/Webhook 契约，便于升级、审计与多租户隔离。

**权威源裁决（前置治理项）**：ADR-030 文末「复审条件」明确——「引入新的供给协议、自动修复策略、HR 权威源……将外部系统设为身份权威、删除本地租户边界或跳过 SoD 必须重新裁决」（`docs/adr/ADR-030-scim-outbound-jml-provisioning.md:46` 附近）。EduNexus 作为人员权威源属于该触发条件，**实施前需要书面裁决**：冲突字段谁为准、IAM 本地可编辑字段范围、毕业/离职/调岗/转学的状态映射、停用与会话吊销口径、是否允许自动修复。

## 3.2 现有契约对照（可直接复用 vs 需新增/调整）

### 3.2.1 OIDC Provider（EduNexus 作为 RP 接入登录）

| 能力 | 现状与证据 | EduNexus 适配结论 |
|---|---|---|
| Discovery | `internal/app/auth/oidc_discovery.go:108-184` 构建文档；HTTP 入口 `internal/transport/http/api/v1/auth/oidc_discovery.go:14-17`；well-known 装配 `internal/transport/http/api/v1/wellknown/chi.go` | 标准 `/.well-known/openid-configuration` 可用；issuer 生产必须配 `ISSUER_URL`（`wellknown/chi.go:250-260`）`[代码事实]` |
| 授权模式 | 授权码 + PKCE（S256，`oidc_discovery.go:165-167`）、设备流端点（:170）、introspect/revoke（:167-168） | 满足服务端 Web 应用接入；secret 存储/轮换已有 `POST /api/v1/applications/{id}/client-secret/rotate`（`applications/routes.go:53-55`） |
| Claims | 固定 9 个：`sub/username/name/email/email_verified/phone_number/phone_number_verified/picture/org`（`oidc_discovery.go:153-163`，测试断言数量 9：`oidc_discovery_test.go:50-51`） | **无 roles/groups/学号/院系 claim**。建议这些留在 EduNexus 或经 SCIM/角色接口获取；如确需 token 内角色，需新增 claim 映射（契约+代码+测试+文档同步），属定制项 |
| 登出 | back-channel logout 已实现并宣布：端点 `/api/v1/auth/backchannel-logout`（`auth/routes.go:148`）、服务 `internal/app/auth/backchannel_logout.go`、discovery 标志 `backchannel_logout_supported/session_supported=true`（`oidc_discovery.go:180-181`）；`end_session_endpoint` 指向 `/api/v1/auth/logout`（:169） | EduNexus 可订阅 back-channel logout token 实现单点登出；标准 RP-Initiated Logout 的 `post_logout_redirect_uri` 参数支持需实测确认 `[推断]` |
| 漂移风险 | 注释称「`frontchannel_logout_supported` stays unannounced（仍为 Target）」（`oidc_discovery.go:176-179`），但同结构体 `FrontchannelLogoutSupported: true` 且 JSON tag 为 `omitempty`（:73-74,182-183）→ 实际 discovery JSON **很可能会宣布该能力** | `[代码事实]` 注释与赋值矛盾，联调时以真实 discovery 响应为准并提 issue/修正；EduNexus 不应依赖 front-channel iframe 登出 |
| 多租户 | OIDC application 绑定 organization；discovery 支持按 application 维度（`GetOIDCDiscoveryByApplication`，`wellknown/chi.go:28-29`） | 单高校单组织：建一个 EduNexus 应用即可；多校 SaaS：按组织/应用隔离 |

### 3.2.2 SCIM 入站（EduNexus → GuliangIAM 开通/变更/停用）

| 项 | 现状（证据） | 差距/风险 |
|---|---|---|
| 端点全集 | `/scim/v2/Users`、`/Groups` 的 GET/POST/PUT/PATCH/DELETE + `ServiceProviderConfig/ResourceTypes/Schemas`（`internal/transport/http/api/v1/scim/routes.go:5-135`） | **无 `/Bulk`、无 `/Me`**；开学季批量账号需 EduNexus 分批并发或我方补 Bulk（P2） |
| 认证/租户 | 仅 `/scim/v2` 子树挂 `BearerTokenAuth`（`scim/chi.go:18,86`）；校验前先绑定 org 作用域（:52-59）；token 按该组织 applications 的可用 client secret 校验（`internal/app/applications/scim_token.go:12-24`，含翻页修正 INC-BE-02） | SCIM 凭证 = OAuth 应用 client secret（无独立长效 SCIM token 模型）；密钥轮换会同时影响 OAuth 与 SCIM，需在对接手册说明；一个凭证绑定一个 organization |
| 过滤/分页/排序 | 属性白名单含 `userName/externalId/displayName/name.*/emails.value/phoneNumbers.value/active/meta.*`（`internal/app/scim/filter.go:99-116`，externalId :102、phone :107）；DB 操作符 `eq/ne/sw/ew/co`（`internal/infra/postgres/scim/filter.go:9-68`）；排序映射 `internal/app/scim/sort.go:13-64`（OPEN-API-87 已关闭静默忽略排序问题） | 深翻页仍为 OFFSET（OPEN-API-89 open/low，`startIndex>10000` 线性变慢）；EduNexus 全量对账应配合 `count` 分页与增量 `filter=meta.lastModified ge ...`（需验证 ge 支持范围）`[推断]` |
| 创建与幂等 | POST 先按 `userName` 查存在 → 409 `username_conflict`（`service_user.go:117-124`）；创建在 UoW 内并可发 JML（:131-135 区间） | **`externalId` 无唯一约束、无 upsert 幂等**：EduNexus 重试同一 POST（网络超时后）会收到 409，需 EduNexus 改为「先 GET externalId → 再 POST/PUT」或我方增加 `(organization_id, external_id)` 唯一约束 + ON CONFLICT 幂等（schema 变更，注意存量重复盘点，参照 OPEN-API-109 教训） |
| 字段映射 | 标准 SCIM User：userName/displayName/name/emails/phoneNumbers/active/title/locale/timezone/externalId（`internal/infra/syncer/scim_syncer.go:24-83` 模型；PATCH 支持 active/username/displayName/name/emails/phoneNumbers，`internal/app/scim/service_patch.go:75-182`） | **无 enterprise 2.0 扩展**（grep `enterprise` 在 `internal/app/scim/` 零命中）：学号/院系/工号无标准落点。建议：学号/工号 → `userName` 或 `externalId`；院系/班级 → Groups；确需扩展属性再做自定义 schema 扩展（契约+过滤+持久化+测试，P2） |
| 开通形态 | SCIM 建号写 `status=active`、`IsForbidden=!active`（`service_user.go:177-178` 附近）；无密码字段处理（PATCH 不支持 password） | EduNexus 推送的账号默认无本地密码：若师生走 OIDC/企微/短信激活则 OK；若需要初始密码，需要补「邀请/激活链接」编排（现有 invitations 能力需另查并串联）`[推断]` |
| 停用/删除 | `DELETE` = 软停用：`RejectLastActiveAdminDeactivation` 保护（:316）、`IsForbidden=true`（:321）、同事务审计 `user.updated{deactivated:true,source:"scim"}`（:326-330），注释明确同事务做 session/token 吊销（:300-302） | 正好满足 EduNexus 离职/毕业撤权主路径；需在真实 PG 与令牌/会话缓存层验证吊销即时性（OPEN-API-102 记录会话活性以 DB 为准、双实例撤销已验证，剩余专项 E2E） |
| 组与成员 | Group 创建/PUT 写入 `group.Users` 成员值（`service_group.go:102-108,142-148`） | 成员 `value` 需为本地 SCIM user id；代码未见成员存在性校验，可能产生悬挂关系，需补集成测试；PATCH 组成员增删（Add/Remove members）需逐项验证 |
| 错误契约 | SCIM 专用 `WriteSCIMError/WriteSCIMErrorWithType`（AGENTS §2.3；`handler.go` 统一走 SCIM 错误响应） | EduNexus 侧应按 SCIM `status/scimType/detail` 做差异化重试（409/422 不重试，429/5xx 退避） |
| 兼容性证据 | OPEN-API-43（closed/high）：SCIM 用户写路径在**真实 PostgreSQL** 跑通 POST/PUT/PATCH/DELETE、跨租户 404、并发 409、DELETE 副作用；MySQL 为 sqlmock 等价覆盖 | 这是仓储/API 级证据，**不是与 EduNexus 真实系统的互操作证据**；EduNexus 侧 SCIM 客户端行为（属性、分页、PATCH 语义、重试）必须联调（L4） |

### 3.2.3 出站、撤权事件与对账

- **JML 出站供给**：`internal/outbound/scim/jml.go:88`（Joiner：`user.created` + `role.member.added`）、`:111`（Mover：角色增减）、`:140-141`（Leaver：`user.deactivated` + 全角色 `role.member.removed`，Handler 自动构造 `active=false` PATCH）；出站 client `internal/outbound/scim/client.go:73-123` 按 Outbox 语义处理 4xx/5xx/重试/死信。若 EduNexus 只作为入站权威，这套出站可用于未来向其他下游（如教务以外的业务系统）供给。
- **Outbox 可靠性**：统一 `max_attempts: 12`（`contracts/registries/outbox.yaml:33-35`），超限入 `outbox_dead_letters` + 审计 + 告警（:41-42）；`410 Gone` 立即死信（:63）；分区保序。Webhook 管理面已存在：表 `guliangiam.webhooks`（`contracts/schema/20_identity.yaml:1877`，订阅事件 `events` :1909、签名密钥 `secret` :1929）、路由 `/api/v1/webhooks`（`internal/transport/http/api/v1/webhooks/routes.go:10-31`，权限 `webhooks:read/write`）。
- **可订阅的生命周期事件**（`contracts/registries/events.yaml`）：`user.created/updated/deleted`、`user.identity.created/deleted/replaced`、`session.revoked` 等（:40-101 区间），以及 syncer/scim 相关事件。EduNexus 可通过 Webhook 订阅停用/撤权事件，消费端必须验签并按 event_id 幂等去重（Outbox 是 at-least-once；`dedup_scope` 是生产侧聚合维度，不替代消费端去重）`[推断]`。
- **SSF/CAEP**：`ssf_receivers` 表（`contracts/schema/80_governance.yaml:1286-1301`，含 org+name 唯一键）、出站 `internal/outbound/ssf/handler.go`（会话撤销/凭据变更类 CAEP 事件）、OPEN-API-74 已关闭 MySQL 投递。**但 `internal/transport/http` 下没有 receiver 管理路由（grep 零命中）**，即无法通过管理 API/UI 配置 EduNexus 的 SSF receiver；本期建议直接用成熟的 HMAC Webhook，SSF 作为 P2 标准增强（补 CRUD API + 注册/验证流 + 真实互操作）。
- **对账**：`cmd/scim-reconcile/main.go:44-159` 读取 expected-state JSON，`FetchAndReconcile` 拉取下游 Users/Groups 并 diff（匹配键 externalId 或大小写不敏感 userName；下游只读多余属性不算 drift，`internal/outbound/scim/reconcile.go:49-109`）；报告写入 `guliangiam.scim_reconciliation_reports`（插入/查询见 `internal/infra/postgres/scim/reconciliation_report_repository.go:15,25,31`，租户事务写入 :47-94）；支持 `-list/-dry-run`，有 drift 非零退出。**缺口**：是 CLI 而非应用内调度；expected-state 需 EduNexus 导出适配；报告不含自动修复；报告保留期/清理策略需与 `docs/requirements/data.md` 的保留要求对齐（本次未展开行号）。

## 3.3 兼容性与风险清单

1. **权威源/字段冲突未裁决**（ADR-030 复审条件，`docs/adr/ADR-030-...md:46`）——治理阻塞项，见 §3.1、§5。
2. **externalId 无幂等约束 + 无 Bulk**：EduNexus 开学季批量重试可能产生 409/重复；需在 EduNexus 客户端实现 GET-then-PUT 幂等，或我方补约束/upsert 与 Bulk（建议 P1 至少做幂等约束评估与客户端约定）。
3. **属性模型不匹配教育场景**：无 enterprise 扩展、无 groups 层级/院系语义、无学号字段；用 userName/externalId/groups 承载，避免一期改 Schema 过大。
4. **真实互操作未验证（L4）**：现有证据为 httptest + 真实 PG 仓储集成；EduNexus 的 SCIM/OIDC 实现（若用第三方 IDaaS/中台套件）的过滤方言、PATCH 路径、分页、批量、时间格式、token 方式均需契约测试与联调。
5. **账户安全存量项可能影响匹配规则**：邮箱大小写变体（OPEN-API-109 open）、手机号无租户内唯一约束且存在共享手机号（OPEN-API-116 open/high）。若 EduNexus 用手机/邮箱作为匹配键，需先确认数据质量与歧义 fail-closed 行为；**建议以学工号/externalId 为首选键**。
6. **数据库/信创边界**：MySQL 组合根与 Outbox 锁仍有 OPEN-API-105/106（open/high）；GaussDB/openGauss、KingbaseES 仅 PG 复用部分适配（OPEN-API-112 open/high）。高校私有化若选 PostgreSQL 18 基线风险最低；若校方要求信创库/MySQL，必须把对应开放项纳入交付风险，不能宣称等价。
7. **SCIM 凭证形态**：复用 application client secret，轮换影响面需在运维手册明确；建议为 EduNexus 建独立 application 与独立 secret，最小权限。
8. **撤权即时性**：软停用 + 同事务吊销在 PG 路径有证据（OPEN-API-43、OPEN-API-102），但多实例缓存/Redis 会话、MFA/令牌链路仍建议做一次双实例撤权 E2E（参考 AGENTS §6 E2E 口径）。
9. **OIDC claim 不足与登出漂移**：角色/院系 claim 需定制；front-channel 标志注释/赋值矛盾需修正或验证（§3.2.1）。
10. **网络与 SSRF**：EduNexus 回调/Webhook 目标若为校园内网地址，受 OPEN-API-119 严格私网探测策略影响（默认禁止回环/RFC1918，显式 `PROVIDER_ALLOW_PRIVATE_TARGETS=true` 放开并审计）；Webhook/连接器出站到内网需提前规划 allowlist 与代理。

## 3.4 失败重试语义与数据最小化（对接约定建议）

**入站 SCIM（EduNexus → IAM）** `[推断]`：

- 语义：同步 HTTPS；EduNexus 对 `400/401/403/404/409/422` 不做盲目重试（409 转 GET 核对/人工），对 `429/5xx/网络超时` 指数退避（如 1/2/4/8min，最多 5–8 次，带抖动）；以 `externalId`/`userName` 作为幂等键，避免依赖 `Idempotency-Key` 头（仓内未见该头支持）。
- 状态编排：离职/毕业优先 `PATCH {"op":"Replace","path":"active","value":false}`（或 DELETE），不要删除历史；调岗走 group 成员变更（Mover）。
- 批量：一期用受控并发（如 5–10）逐请求；二期需要时再评估 `/Bulk`。

**出站事件（IAM → EduNexus）**：

- 复用 Outbox at-least-once、12 次退避、死信与告警（`outbox.yaml:33-42,63`）；EduNexus 必须验 HMAC 签名、按事件 ID/聚合版本幂等消费，失败返回非 2xx 触发重投，`410` 表示永久退订。
- 若 EduNexus 需要标准 CAEP 会话/凭据事件，P2 再启用 SSF receiver 管理面；一期 Webhook 订阅 `user.updated`（停用）、`session.revoked`、`role.member.removed` 即可覆盖撤权通知。

**数据最小化**：

- SCIM 映射与 OIDC claims **均不含证件号**（`internal/app/scim/` 与 scim transport grep `id_card/IdCard` 零命中；claims 仅 9 个基础字段）`[代码事实]`。
- 建议 EduNexus 推送最小字段集：`userName`（统一账号/学工号）、`externalId`（学工号/工号）、`displayName`、必要的 `emails`、可选 `phoneNumbers`、`active`、院系/班级 Groups；**不推送身份证/护照号、家庭住址、生物特征**。证件号只在 GuliangIAM 实人认证（IDV）等明确场景由用户本人提交（见 §4.3）。
- 对账报告含用户标识与差异明细，属于 PII 处理物：落库走现有 RLS 表，导出文件加密传输、限定保留期、访问审计；不要把报告发到无访问控制的共享目录 `[推断]`。

## 3.5 分期与工作量

> 口径同 §2.4：我方（GuliangIAM 侧）粗估 `[推断]`，不含 EduNexus 团队开发量、校方环境与真实联调日历；EduNexus 侧工作量需对方架构师评估。

### P0 · 裁决、环境与契约对齐（约 3–5 人日，可与企微 P1 并行）

- 权威源与字段/状态/冲突裁决文档（ADR-030 触发）、单/多租户形态、应用与密钥规划、网络策略（EduNexus→IAM 443；IAM→EduNexus Webhook/代理/私网 allowlist）、测试租户与隔离 PG 库、契约样例（SCIM/OIDC/Webhook 事件）。

### P1 · 登录 + 开通 + 撤权主闭环（我方约 11.5–19.5 人日）

| 切片 | 估算 |
|---|---|
| OIDC RP 接入联调：client/redirect/PKCE/claims/userinfo/back-channel logout；修正/验证 front-channel 漂移 | 2–4 |
| SCIM 用户/组推送联调 + 幂等方案（GET-then-PUT 约定；若做 `(org,external_id)` 约束与 upsert 另加 schema/迁移/存量盘点 2–3 人日，可列 P1.5） | 4–6 |
| 停用/离职/调岗 + 会话令牌吊销 E2E（含双实例缓存验证） | 1.5–2.5 |
| Webhook 事件订阅 + HMAC 验签 + EduNexus 消费幂等（我方提供事件目录/签名文档/联调支持） | 2–4 |
| 契约/集成/E2E 测试与门禁（隔离 PG、SCIM 负向、OIDC 流程、前端如需要的应用配置微调） | 2–3 |

### P2 · 运营化、标准化与规模场景（我方约 17–30 人日）

| 切片 | 估算 |
|---|---|
| 对账运营化：EduNexus expected-state 导出适配、cron/调度、报告页面/告警、保留策略 | 4–6 |
| `/Bulk`、深分页游标、enterprise/教育自定义属性扩展（按真实报文按需） | 3–8 |
| SSF/CAEP receiver 管理 API/UI + 注册验证 + 互操作 | 5–8 |
| 真实 EduNexus 环境 L4 联调、开学季压测/限流、演练与验收报告 | 5–8（强依赖外部） |

---

# 4. 任务三 · 三项必要性逐项分析

## 4.1 高校场景包

### 4.1.1 仓内真实存量 `[代码事实]`

- `internal/`、`contracts/`、`web/src/` 全量检索「高校/教务/学籍」**零命中**；`EduNexus/edunexus` 在仓内（代码/契约/文档/前端）**零命中**。
- 唯一领域痕迹：`scripts/dev/casbin-tenant-ccbupt.sql`（北京邮电大学世纪学院示例）。其头部明确：
  - 高校角色统一 `ccbupt_` 前缀、dom 固定 `ccbupt`（:4-8）；
  - 「本仓库无 `/api/v1/lims/*`、`/api/v1/hrms/*` 路由，高校域角色先映射到 IAM 现有人员/网关/支付/审计资源；行级数据范围（DEPT/SELF）由业务层闭包表裁剪」（:15-18）；
  - 「直接写库绕过运行期 EnforceCache，执行后需重启服务」（:11-13）；
  - 幂等 upsert、用法为手工 `psql -f`（:19-23）。
  - **结论**：它是一次性开发/交付脚本，不是可安装的「场景包」，不能作为生产初始化机制直接复用。
- 种子只有 `db/seeds/V1__guliangiam_seed_init.sql`（内置组织/管理员/通用角色），且 AGENTS 不变量 6 禁止新增种子版本；不存在租户模板/行业包注册机制（grep tenant/organization template 未见产品化设施）`[推断]`。
- 输入材料：基线中存在 1 个被 git 跟踪的附件 `.attachments/file_l2i5c1kumspekl-.../高校信息化建设 ·....txt`（产品设计输入，非运行代码）。

### 4.1.2 对 EduNexus 的必要性与替代方案

- **不必要做产品化高校场景包** `[推断]`：教务/学籍/院系/课程等核心领域由 EduNexus 承担；IAM 的价值是通用身份、认证、协议、审计，不应内置高校业务实体（否则与 EduNexus 职责重叠、双写冲突，且违背 §3.1 的边界）。
- 真正需要的「场景化」内容是**项目交付配置包**（轻量、可版本化、不进核心 Schema）：
  1. 一个高校租户初始化 runbook：组织、管理员、EduNexus OIDC 应用 + SCIM 凭证、企微 provider/syncer、Webhook、角色与 Casbin 策略模板（可把 `casbin-tenant-ccbupt.sql` 的思路产品化为**经 API/种子外的交付脚本**，但不得新增种子版本、不得绕过缓存写入生产）；
  2. 字段/状态映射表（学工号↔userName/externalId、院系↔Groups、毕业/离职↔停用）；
  3. 验收用例集（开通/调岗/离职/登录/对账/撤权）与运维手册（密钥轮换、限流、备份、日志脱敏）。
- 若未来出现**第二个高校客户**且配置重复度高，再抽象为可安装场景包（注册表 + 模板 + 前端向导），届时按 SDLC 立 ADR 与契约。

### 4.1.3 成本/风险与建议

- 产品化场景包（行业权限点/菜单/i18n/模板引擎/测试/门禁/文档）粗估 **15–30 人日** `[推断]`，且带来长期维护与「行业模型与通用 IAM 耦合」风险。
- 项目交付配置包粗估 **2–4 人日**（主要是整理现有脚本 + runbook + 映射/验收清单）`[推断]`。
- **建议：放弃（本期不做）产品化高校场景包；保留并规范化「EduNexus+企微项目交付配置包」**，存放于部署/交付仓库或 `scripts/dev/` 并标注非生产自动执行；任何权限/菜单/i18n 新增仍走 AGENTS 注册表与门禁，不能以「场景包」名义绕过。

## 4.2 DMZ + HA 成品

### 4.2.1 仓内真实成熟度 `[代码事实]`/`[契约事实]`

**部署清单（根 `k8s.yaml`）**：仅 4 类资源——`Deployment`（:18，`replicas: 2` :25）、`Service`（:136）、`PodDisruptionBudget`（:154）、`HorizontalPodAutoscaler`（:166）。**无** Ingress、TLS/cert-manager、NetworkPolicy、ConfigMap/Secret、迁移 Job、PostgreSQL/Redis StatefulSet、备份 CronJob（grep `^kind:` 仅上述四类）。

`docs/operations/deployment.md` 明确：

- 缺口：Ingress/HTTP→HTTPS/TLS（:299）、NetworkPolicy 与完整 Secret/ConfigMap 清单（:302）等；
- 「不得把根清单直接 `kubectl apply` 后视为生产就绪……缺少 NetworkPolicy/Secret 同步/迁移 Job 时不得宣称完成生产安全验收」（:311）；
- 「主进程包含会话清理、Outbox、审计链、AI 健康探测以及部分 Commerce/LDAP 调度器；独立 `cmd/outbox-worker`、`cmd/reencrypt-worker`、`cmd/scim-reconcile` 等需要单独部署和监控」（:331）；
- 网络与入口（DNS/LB/Ingress/TLS/WAF/可信代理 CIDR/出站依赖）被列为待外部输入（:71）。

**HA/灾备**：

- `contracts/registries/dr.yaml:7-22` 登记三档目标：L1 RTO `<1m`/RPO `0`、L2 `<5m`/`<5m`、L3 `<4h`/`<15m`——**均为目标值**。
- `docs/operations/backup-and-dr.md` §1 原文：「这些数值是目标，不是实测承诺。截至本稿，本轮未执行真实数据库备份、恢复、PITR、跨区切换或对象存储恢复；真实 RTO/RPO……均为未验证」（:39 附近）。
- 仓内**无** Patroni/repmgr/流复制编排、Redis Sentinel/Cluster、HAProxy/Keepalived 成品（在 `deploy/`、`scripts/` 下 find 零命中）；`deploy/` 仅有 `alertmanager-rules.yml` 与 `release/` 目录。
- 已有备份/演练脚本资产：`scripts/operations/backup.sh`（01 报告引用）、`scripts/release/rehearse_v1_restore.py`（本轮确认存在）；是否满足校方 RTO/RPO 需隔离环境实测。

**DMZ/出网管控**：

- 无「DMZ 连接器/gateway」参考架构或成品（grep DMZ/egress/connector 未见部署形态）；
- 有应用层 SSRF 防护：企微引擎使用 `ssrf.SafeHTTPClient`（`wecom_syncer.go:16-23`）；Provider 连接测试默认禁止回环/RFC1918，显式 `PROVIDER_ALLOW_PRIVATE_TARGETS=true` 才放开且写审计（OPEN-API-119 open/medium）；
- Go HTTP 客户端默认尊重 `HTTP_PROXY/HTTPS_PROXY/NO_PROXY` 环境变量 `[推断]`，但 `SafeHTTPClient` 的代理/私网校验组合需在校园代理环境实测；`contracts/registries/env.yaml` 是否登记专用出网代理变量本轮未逐一核对，实施前应查注册表（AGENTS 不变量 7）。

### 4.2.2 对 EduNexus/高校场景的必要性判断

- **HA：必要，但买/集成优先于自研成品** `[推断]`。高校统一身份在选课、开学、考试、迎新期间是关键路径，双副本应用（已具备）+ 单库无自动故障转移 + 未演练备份，不足以支撑 L1/L2 目标。但 PG 高可用（Patroni/流复制/连接切换）、Redis 哨兵、备份/PITR、演练属于部署与运维工程，不应在本仓产品代码中「造一套 HA 成品」。
- **DMZ：视校方网络制度而定，多数高校可复用既有设施，不必由 IAM 项目交付 DMZ 产品** `[推断]`。典型形态：校园 DMZ 的 Nginx/Ingress/WAF 终结 TLS 并反代到内网 K8s；出网经校园正向代理访问 `qyapi.weixin.qq.com` 与 Webhook 目标。只有当校方要求「主动拉取企微的组件必须位于 DMZ、应用区禁止出网」时，才需要 §2.3.6 的方案 B 轻量 connector。

### 4.2.3 替代方案、成本与建议

| 主题 | 建议方案 | 成本/风险 `[推断]` | 结论 |
|---|---|---|---|
| 入口/TLS/WAF | 复用校方 LB/Ingress + 证书（或 cert-manager）+ WAF；补 NetworkPolicy、Secret 管理、迁移 Job 到**部署仓库** | 约 4–8 人日补齐清单与联调；证书/域名/网络为外部依赖 | **保留为上线门禁**（参考发布检查单），不作为本仓代码特性 |
| PG HA/备份 | 优先校方既有 PG 高可用/RDS；否则 Patroni+流复制+HAProxy（或云 RDS），`pg_basebackup`+WAL/PITR，定期用 `rehearse_v1_restore.py` 在隔离库演练并留证据 | 部署+演练约 6–12 人日；HA 软件栈增加运维复杂度；RTO/RPO 以实测更新 `dr.yaml` 证据（注册表数值变更需证据，AGENTS 不变量 9） | **保留（必要），以部署仓库+演练报告交付**；目标档位建议高校按 L2/L3 务实选择，不必盲目追求 L1 |
| Redis HA | 哨兵/集群或校方缓存服务；明确会话/限流/分布式锁在故障切换时的降级（OPEN-API-76 记录 captcha 等降级策略） | 2–4 人日 | 保留，随部署环境交付 |
| DMZ/出网 | 校方正向代理 + 现有 SSRF 防护 + 私网目标 allowlist/审计；必要时方案 B connector | 代理配置 1–2 人日；connector 3–6 人日（条件触发） | **DMZ 成品：延后/放弃产品化**；connector 仅在网络强制时立项 |
| 多副本 worker | 主进程内嵌调度 + advisory lock（syncer 已具备锁）；独立 outbox/reencrypt/scim-reconcile 按需单独部署监控（deployment.md:331） | 纳入部署清单与监控告警，1–3 人日 | 保留，避免「重复部署多个定时任务」 |

## 4.3 PII 盲索引（Blind Index / HMAC 检索）

### 4.3.1 本仓当前到底存了哪些低熵标识（关键事实）

**证件类（已存在，且加密机制分层）** `[代码事实]`：

- `guliangiam.user_profiles`（`contracts/schema/20_identity.yaml`）：
  - `email`（:435）、`phone`（:442）为明文列；
  - `id_card`（:473，明文遗留列）、`id_card_sealed`（:476，v2 加密信封）；
  - `passport_no`（:480）、`passport_no_sealed`、`driver_license_no`、`driver_license_no_sealed`（同表 :480 之后）；
  - 注释明确 `_sealed` 列「NULL = legacy plaintext row remains」（:2475 同类注释亦适用于此迁移语义）。
- 写入路径**目前仍双写**：`updateProfileTx` 先 `sealProfileDocuments(...)` 生成三个密文信封（`repository_write.go:334-337`），随后 `queryUpsertUserProfile` 的参数**同时包含明文 `profile.IDCard/PassportNo/DriverLicenseNo`（第 18–20 个参数）与三个 sealed 信封（第 28–30 个参数）**（`repository_write.go:339`；SQL 列清单 `internal/infra/postgres/users/sql.go:277-313`）。即加密信封已上线，但明文列尚未停止写入。
- 加密列权威注册表包含 `user_profiles.id_card_sealed/passport_no_sealed/driver_license_no_sealed`、`identity_verifications.id_number_sealed/raw_result_sealed/session_token` 等（`internal/platform/crypto/reencrypt_job.go:75-124`，引用在 :88-105 区间），并有 `scripts/check-encrypted-columns.py` 一致性门禁；历史明文封存命令 `cmd/migrate/pii_sealed_backfill.go`（dry-run/verify/max-failures，要求当前密钥）。
- `guliangiam.identity_verifications`（`20_identity.yaml:2450`）：
  - `subject_ref VARCHAR(64)`，注释「De-identified subject reference (salted SM3 hex of the claimed ID number); never plaintext PII」（:2465）；
  - `id_number VARCHAR(128)`（:2471，注释 PII encrypted at rest）、`raw_result JSONB`（:2474）；
  - `id_number_sealed`（:2475）、`raw_result_sealed`（:2476）。
- `subject_ref` 算法（`internal/app/idv/subject_ref.go:29-42`）：取 `config.EncryptionKeyCurrent()` 为 key → `salt = SM3(key + "|guliangiam:idv:subject-ref:v1")` → `SM3(salt || trim(idNumber))` 的 hex；调用点 `internal/app/idv/flow.go:102,378`。**它本质上是「绑定应用密钥的确定性哈希」，具备部分盲索引特征，但用途是 IDV 去标识引用：没有独立 pepper、没有数据库索引/唯一约束、没有轮换协议，不能直接等同于可检索盲索引。**

**登录/联系标识**：

- `email/phone` 在 `user_profiles` 为明文（:435,442）；email 有活跃部分唯一索引 `uq_user_profiles_email_active`（:532，冲突映射 `repository_write.go:349,362-364`）；登录按 `LOWER(email)` 匹配（OPEN-API-109 记录大小写变体风险）。
- 手机号**无**租户内唯一约束，且允许共享手机号（OPEN-API-116 open/high）。
- `users.external_id TEXT`（`20_identity.yaml:16-18`，注释为 SSO IdP subject）在 users 表定义中**未见唯一索引**；`user_identities` 唯一键见 §2.1.4。

**盲索引/HMAC 检索现状**：全仓检索 `blind_index/blind index/search_hash/lookup_hash/deterministic`（internal/contracts/scripts）**无盲索引列或工具**；`hmac` 命中均为 webhook 签名、relay state、ETag、支付回调等用途，与 PII 检索无关 `[代码事实]`。

### 4.3.2 对 EduNexus 的必要性

- **本期不必要，建议延后** `[推断]`：
  1. EduNexus 对接的首选键是学工号/工号（`userName`/`externalId`）与 SCIM/身份映射，**不按身份证号查人**；
  2. 数据最小化要求 EduNexus **不推送证件号**（§3.4），证件号仅在 IDV 实名等场景由本人提交，量级与查询模式不同；
  3. 现有 `subject_ref` 已满足 IDV 记录的去标识关联需求，短期没有「密文证件号等值检索/租户内证件唯一」的产品需求。
- **什么情况下需要重新评估（触发条件）**：
  - 业务要求「按身份证号查重/找回账号/实名认证唯一化」；
  - 合规要求 `user_profiles` 证件明文列彻底加密且不得保留可检索明文，而登录/查重又需要等值查询；
  - 多个高校/政务场景要求同一自然人跨系统匹配。
- **若未来实施，设计要点（预留，不在本期落地）**：
  1. 规范化（去空格/统一大写/证件类型前缀）后计算 `HMAC-SHA256(独立 PEPPER, normalized_id)`，新增 `id_card_bidx CHAR(64)` 与 `(organization_id, id_card_bidx)` 唯一/普通索引；**PEPPER 独立于字段加密密钥**，经 env/密钥管理注入并登记 `contracts/registries/env.yaml` 与 crypto 注册表；
  2. 支持密钥版本（`bidx_version` 或双索引列）以轮换：轮换期双写/重算，校验后切换，参照现有 reencrypt 作业模式（`internal/platform/crypto/reencrypt_job.go`）；
  3. 走 Schema 声明 → 生成迁移 V{N} + 回滚 + 存量回填脚本（先盘点重复，避免重蹈 OPEN-API-109 唯一索引失败）；
  4. 改造查询/登录/唯一约束/审计脱敏与测试；05 号报告 `05-db-design-security.md:227` 已预警「加密后不能直接保留普通等值索引，需 HMAC/盲索引或 tokenization，并同步改造登录、查找、唯一约束和迁移回填」。粗估 **8–15 人日** `[推断]`（含回填/双索引/轮换与门禁）。

### 4.3.3 比盲索引更优先的 PII 动作（建议纳入交付安全清单）

1. **完成证件明文列封存**：验证 `cmd/migrate/pii_sealed_backfill.go` 在隔离库的 dry-run/verify/回填，随后停止 `queryUpsertUserProfile` 对明文 `id_card/passport_no/driver_license_no` 的写入（`repository_write.go:339`），评估下线明文列的迁移版本（属于结构变更，走 ADR/声明/迁移链，且已应用迁移受账本不可变约束——AGENTS 不变量 6 类比的迁移治理要求，历史迁移不可编辑）。粗估验证+停写 **1–3 人日** `[推断]`，但下线列的迁移需单独评审。
2. **审计/日志脱敏**：新增 syncer/scim/webhook 代码时保持审计 meta 不含手机/证件明文（现有 syncer 审计是好范例）；沿用 `scripts/check-credential-masking.py` 与响应掩码契约。
3. **手机号治理**：OPEN-API-116 的共享手机号与重置/OTP 风险比盲索引更直接影响账号安全，应在高校上线前明确是否收紧。
4. **密钥可恢复性**：`docs/operations/backup-and-dr.md` 已强调数据库备份必须与字段加密密钥/JWT 密钥环/HMAC Pepper 的独立恢复配套，否则密文不可解。

---

# 5. 待裁决决策清单（建议提交用户/校方/产品确认）

| # | 决策项 | 影响 | 建议默认 |
|---|---|---|---|
| D1 | 是否正式裁决 **EduNexus 为人员权威源**及字段冲突/状态映射（ADR-030 复审条件） | 决定 SCIM 入站、Webhook、对账与人工编辑边界 | 裁决通过后进入 P1；以 EduNexus 为源，IAM 侧身份字段只读 |
| D2 | 企微离职策略：自动停用 vs 仅标记待人工确认；缺失比对轮次与熔断阈值 | 误禁用风险、运营工作量 | 双来源判定 + 连续 2 轮缺失 + 阈值熔断；首批先「标记+审计」观察，再开自动停用 |
| D3 | 企微凭据归属：syncers 独立加密 secret（P1 桥接）vs 复用 `providers.wecom_internal`（P2 归一） | Schema 变更与登录/同步密钥是否共用 | P1 桥接零迁移；P2 随 provider_id 归一 |
| D4 | 多租户形态：单高校单组织 vs EduNexus 服务多校 | SCIM token→org、identity 唯一键、SSF/Webhook 规划 | 单校单组织；多校时再做租户内唯一键与凭证隔离 |
| D5 | 网络形态：校园直连出网代理 vs DMZ connector | 是否立项方案 B 与部署清单 | 先用校方代理 + SSRF 防护；强制 DMZ 时再做 connector |
| D6 | HA 档位（dr.yaml L1/L2/L3 目标）与 RTO/RPO 实测责任、备份演练窗口 | 部署架构（PG HA/Redis/备份/PITR）与验收 | 高校统一身份建议 L2/L3；上线前完成一次隔离恢复演练并回填证据 |
| D7 | 证件 PII 是否进入本项目数据流；明文证件列封存计划 | 是否触发盲索引与合规整改 | EduNexus/企微同步均不推送证件；优先封存现有明文列，盲索引延后 |
| D8 | 开学季批量规模与 EduNexus SCIM 客户端能力（Bulk/分页/PATCH/重试/鉴权） | 是否需要 P1.5 幂等约束或 P2 Bulk/扩展属性 | 对方提供契约样例与规模数据后校准工作量 |
| D9 | 前端/管理面范围：是否需要企微同步运行记录/冲突处理 UI、EduNexus 对账报告页 | 前端工作量与门禁（registry/i18n/ui-wiring） | P1 提供最小 run 记录与错误展示；对账页放 P2 |

---

# 6. 证据边界与未验证事项

1. 本报告为**静态只读分析**：未运行 `go build/test`、前端门禁、迁移生成与真实 PG/企微/EduNexus 联调；所有 `文件:行` 基于 `origin/develop` SHA `b1d9942`（worktree `/tmp/giam-dev`），行号会随演进漂移，实施时以函数/符号名与注册表 ID 为准（AGENTS §8 亦要求不依赖易漂移行号）。
2. 证据分级已在各条标注。`[契约事实]`（注册表/ADR/dr 目标值）**不等于运行验证**：尤其 dr.yaml RTO/RPO、OPEN 项状态、provider-kinds 的 `routable` 与真实互操作。
3. 明确的**未验证边界**：
   - 真实企业微信通讯录 API（频控、权限范围、回调加解密、离职成员口径）与真实 EduNexus SCIM/OIDC 实现；
   - `SafeHTTPClient` 在校园正向代理下的行为、Webhook 到内网的 SSRF 例外；
   - SCIM Group 成员悬挂引用、PATCH members 增删、`meta.lastModified` 过滤等细节；
   - front-channel logout 实际 discovery JSON（注释与赋值矛盾，`oidc_discovery.go:176-183`）；
   - 备份/PITR/切换的真实 RTO/RPO（仓内自述未演练）；
   - MySQL/信创库边界（OPEN-API-105/106/112）与本方案默认 PostgreSQL 18 基线的差异。
4. 本轮产物仅本分析文档；未修改 `/tmp/giam-dev` 与 `/workspace/guliangiam-whux21cx` 的任何代码，未执行 git commit/push。临时 worktree 与分支 `analysis/develop-readonly` 为分析用途保留在本地仓库元数据中，可由父 Agent/用户决定清理（`git worktree remove /tmp/giam-dev`）。

---

## 附：本报告引用的关键事实源索引

- 企微引擎/框架：`internal/infra/syncer/wecom_syncer.go`、`engine.go`、`factory.go`、`scheduler.go`、`adapter.go`
- 同步应用层：`internal/app/syncers/{service,crud,operations,mapper,dto,audit_outbox,lock}.go`
- 同步传输/前端：`internal/transport/http/api/v1/syncers/routes.go:10-63`、`web/src/pages/syncers/`
- 身份/用户 Schema：`contracts/schema/20_identity.yaml`（users :16-18；user_profiles :435-532；user_identities :652-716；webhooks :1877-1929；identity_verifications :2450-2476）
- 同步器 Schema：`contracts/schema/30_authz.yaml:757-896`；加密 `internal/infra/postgres/syncers/repository.go:95-125`、`internal/platform/crypto/reencrypt_job.go:107-108`
- 权限/事件/隔离：`contracts/registries/permissions.yaml:84-87`、`events.yaml:68`、`tenant-isolation.yaml:5-14,41-67`
- SCIM：`internal/transport/http/api/v1/scim/{routes.go,chi.go,handler.go}`、`internal/app/scim/{filter.go,sort.go,service_user.go,service_group.go,service_patch.go}`、`internal/app/applications/scim_token.go:12-24`
- OIDC/登出：`internal/app/auth/oidc_discovery.go:108-184`、`internal/transport/http/api/v1/auth/{oidc_discovery.go,routes.go:148,backchannel_logout.go}`
- 出站/对账/SSF：`internal/outbound/scim/{jml.go:88-158,client.go:73-123,reconcile.go:49-109}`、`cmd/scim-reconcile/main.go:44-159`、`internal/infra/postgres/scim/reconciliation_report_repository.go:15-94`、`contracts/schema/80_governance.yaml:1286-1301`
- 部署/灾备：`k8s.yaml:18-166`、`docs/operations/deployment.md:299-335`、`docs/operations/backup-and-dr.md`（§1 未验证声明）、`contracts/registries/dr.yaml:7-22`
- 高校痕迹：`scripts/dev/casbin-tenant-ccbupt.sql:1-24`
- PII/盲索引：`internal/app/idv/subject_ref.go:29-42`、`internal/app/idv/flow.go:102,378`、`internal/infra/postgres/users/repository_write.go:328-364`、`internal/infra/postgres/users/sql.go:277-313`、`cmd/migrate/pii_sealed_backfill.go`、`scripts/check-encrypted-columns.py`
- 开放项：`contracts/registries/open-items.yaml` OPEN-API-43/74/75/87/89/102/105/106/109/112/116/119
- 架构裁决：`docs/adr/ADR-030-scim-outbound-jml-provisioning.md`（复审条件，文末）
