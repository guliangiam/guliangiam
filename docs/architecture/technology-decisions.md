---
doc_id: GL-IAM-ARC-009
title: 技术选择理由与 ADR 索引
version: 1.3.0
status: draft
owner: 架构负责人
approver: null
baseline: e62079af
upstream:
- GL-IAM-ARC-001
downstream:
- GL-IAM-DES-001
related:
- docs/architecture/system-overview.md
- docs/architecture/resilience-and-multi-region.md
- docs/adr/README.md
- go.mod
- web/package.json
- contracts/schema/00_infra.yaml
- contracts/registries/slo.yaml
- contracts/registries/dr.yaml
classification: internal
---

# 技术选择理由与 ADR 索引

| 版本 | 日期 | 编制/修改角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.3.0 | 2026-12-24 | 文档工程师 | 同步 ADR-045 通知簇实现分层与 CLR 更名（原 DCR 关闭登记册；OAuth DCR 保持 RFC 7591 本义）；CLR-02 等未关闭项不写成已完成 | 待评审（07c 仅授权整改，非批准） |
| 1.0.0 | 2026-12-13 | 架构负责人 | 汇总当前技术取舍、重评触发器和 ADR-001 至 ADR-040 | 待评审 |
| 1.1.0 | 2026-12-20 | 架构负责人 | 索引新增通知渠道编排决策（当时文件误标 ADR-041，后续在 1.2.0 纠正为 ADR-045） | 待评审 |
| 1.2.0 | 2026-12-22 | 文档工程师 | 纠正 ADR-041/045 索引：ADR-041 唯一归属 querykit，通知编排归属 ADR-045；新增 ADR-046 与 Decision Closure Register，登记 P0/P1、Plan A C1–C5/G1–G5、ACR-11/12 的状态与时序 | 待评审 |

## 决策方法与适用范围

本页记录“为什么保留当前架构”，不复制旧技术选型文档中的外部评分、社区快照或未经复算的性能数字。技术选择按四项标准判断：是否保护租户与数据完整性、是否能以现有团队和运维能力长期维护、是否有可执行的迁移与回退路径、是否具备目标版本的真实测试证据。备选方案只有在明确触发条件出现时才重新评估，而不是因短期流行度更换。

`[代码事实]` 当前组合是 Go 模块化单体、Chi、React/TypeScript/Vite/Ant Design、PostgreSQL 主基线、MySQL 镜像方言、Redis 短状态、声明式 Schema 与版本化迁移、Casbin/ReBAC/RLS 分层授权和事务 Outbox。`[目标设计]` 独立 AI 数据面、按区域拆控制面/数据面、完整 KMS 托管与分区规模化属于演进方向，不是当前默认拓扑。

## 核心取舍与重评条件

| 决策域 | 选择与收益 | 主要代价 | 何时重评 |
|---|---|---|---|
| 模块化单体 | 本地事务、统一组合根、低网络复杂度，适合 IAM 强一致写与多域共用身份 | 包边界可能被绕过，独立扩缩容和故障隔离有限 | 单域负载/发布冲突持续影响 SLO，且跨域 FK、异步契约、数据所有权和独立迁移已解开 |
| 无 ORM、手写 SQL | 可精确控制租户谓词、锁、UPSERT、RETURNING 与索引 | 重复扫描代码和双方言维护成本高 | SQL 重复导致持续缺陷，且新方案能保留显式事务、租户与 sqlmock/真实库测试 |
| PostgreSQL 基线 | RLS FORCE、事务 GUC、SKIP LOCKED、JSONB、约束和审计链能力完整 | 运维需承担 PG 高可用、备份、连接池和版本验证 | 目标客户强制其他数据库，且实机迁移、RLS 等价、升级账本、备份恢复与性能证据成立 |
| MySQL 镜像 | 满足特定部署需求并复用领域端口 | 无同等 RLS，部分 worker/能力仅 PG，SQL 与证据需独立维护 | 无明确项目需求时冻结扩张；开放项 105/106 未闭环前不承诺全能力等价 |
| Redis 非事实源 | 提供共享缓存、限流、nonce、额度与撤销广播 | 故障时各组件降级语义不同，多副本一致性复杂 | Redis 成为可用性瓶颈，或需要跨区域复制/更强配额一致性时评估替代存储与同步协议 |
| 事务 Outbox | 业务、审计和事件同库提交，避免双写；无需引入消息中间件 | 轮询延迟、至少一次投递、消费者幂等与毒消息运维 | 吞吐/延迟超过轮询能力，或需要事件流重放、多订阅者与长期日志时评估 Kafka 等平台，但不得改变同事务边界 |
| Casbin + ReBAC + RLS | 端点策略、关系授权与数据库隔离逐层兜底 | 策略投影、缓存、tuple 求值和跨层故障语义复杂 | ReBAC 通配/大规模关系/ Zookie 成为实际需求且自研评测不达标时，评估 OpenFGA 等专用引擎；替换须保留 PEP fail-close 与租户边界 |
| 声明式 Schema | 结构单一来源，四方言渲染、FK/生命周期/零差异门禁 | 生成器复杂，声明通过不等于真实库执行，历史迁移不可手改 | 声明模型无法表达必要数据库特性时扩展生成器，而非直接编辑生成物 |
| 前端 Query + Zustand | 服务端缓存、重试和失效与会话/UI 状态分离 | query key 必须含租户与资源版本，页面仍需处理 412/部分失败 | 页面状态持续跨路由共享或流式服务端状态成为主需求时，评估专门数据层；不全局重写技术栈 |
| AI 同进程嵌入 | 复用 IAM、租户、密钥、审计和数据库，交付成本低 | 流式连接、上游故障和配额可能与管理面竞争资源 | ADR-034 的真实拓扑指标持续越界，并完成协议解耦、独立 worker、容量与回滚验证 |
| 区域桶目标 | 身份数据区域自治，控制面只保存路由元数据 | 控制面、数据迁移、驻留和密钥主权成本高 | 有明确合规/客户区域需求；先关闭 OPEN-API-78/39 并完成故障与恢复演练 |

## ADR 索引（001–020）

状态摘自 [ADR README](../../docs/adr/README.md) 与各文件头；`Current/Target` 混合状态必须阅读正文，不能压缩成“全部完成”。

| ADR | 决策 | 状态提示 |
|---|---|---|
| [ADR-001](../../docs/adr/ADR-001-modular-monolith.md) | [模块化单体优先](../../docs/adr/ADR-001-modular-monolith.md) | Current |
| [ADR-002](../../docs/adr/ADR-002-postgresql-source-of-truth.md) | PostgreSQL 作为身份事实源 | Current |
| [ADR-003](../../docs/adr/ADR-003-casbin-tenant-boundary.md) | Casbin 与租户边界分工 | Current |
| [ADR-004](../../docs/adr/ADR-004-pkce-s256.md) | Authorization Code + PKCE S256 | Current |
| [ADR-005](../../docs/adr/ADR-005-port-interfaces.md) | 端口接口隔离基础设施 | Current |
| [ADR-006](../../docs/adr/ADR-006-no-orm.md) | pgx/raw SQL 而非 ORM | Current |
| [ADR-007](../../docs/adr/ADR-007-uuidv7.md) | 应用层 UUIDv7 主键 | Current/Target：MySQL 显式 ID 等仍有目标项 |
| [ADR-008](../../docs/adr/ADR-008-outbox.md) | Outbox 与幂等 worker | Current/Target：杀进程、重复投递与恢复演练 |
| [ADR-009](../../docs/adr/ADR-009-kms-vault.md) | KMS/Vault 根密钥托管 | Current/Target：真实 KMS 与轮换故障演练 |
| [ADR-010](../../docs/adr/ADR-010-redis-cache.md) | Redis 仅作可重建缓存 | Current/Target：故障演练与用途 TTL 复核 |
| [ADR-011](../../docs/adr/ADR-011-time-partitioning.md) | 高增长表时间分区 | Current/Target：Advisor 已有，实际分区启用与归档待取证 |
| [ADR-012](../../docs/adr/ADR-012-openapi-source.md) | OpenAPI 与字段级契约生成 | Current/Target：路由骨架与字段级链不能混同 |
| [ADR-013](../../docs/adr/ADR-013-session-state-machine.md) | 会话状态机与固定防护 | Current |
| [ADR-014](../../docs/adr/ADR-014-token-binding.md) | DPoP 与 mTLS 令牌绑定 | Current/Target：跨实例重放演练与轮换重绑 |
| [ADR-015](../../docs/adr/ADR-015-key-version-rotation.md) | 密钥版本与轮换状态机 | Current/Target：写入方与轮换调度未完成 |
| [ADR-016](../../docs/adr/ADR-016-rls-tenant-isolation.md) | PostgreSQL RLS 多租户隔离 | Current/Target：具体剩余证据以正文与 OPEN 为准 |
| [ADR-017](../../docs/adr/ADR-017-domain-events.md) | 领域事件与 Outbox 一体 | Current/Target：投递与 schema 兼容演练 |
| [ADR-018](../../docs/adr/ADR-018-unified-idempotency.md) | 统一管理面幂等 | Current/Target：按文件头与验证证据识别剩余项 |
| [ADR-019](../../docs/adr/ADR-019-distributed-rate-limit.md) | Redis + Lua 分布式限流 | Current/Target：多实例与 Redis 故障演练 |
| [ADR-020](../../docs/adr/ADR-020-slo-error-budget.md) | SLO 与错误预算 | Current/Target：看板和连续 L1/L2 测量 |

## Closure Register（CLR 关闭登记册，2026-12-22 以 DCR 名回写，2026-12-24 更名）

> 术语（JD-09）：本登记册现称 **CLR（Closure Register，关闭登记册；原 DCR，Decision Closure Register）**，行编号 CLR-01…CLR-10（原 DCR-01…DCR-10）；仓内 **DCR 裸缩写仅保留给 OAuth 动态客户端注册（RFC 7591/7592）**，两者无关。

本节是 P0/P1 架构设计的受控闭环登记，不替代 `contracts/registries/open-items.yaml`，也不提前关闭 AC 或开放项。状态口径：**未关闭**表示缺实现/测试/批准证据；**已裁决**表示产品或架构方向已记录，但实施与验收仍按对应 AC/开放项执行。

| 编号 | 主题 | 当前裁决/状态 | 剩余证据或下一步 |
|---|---|---|---|
| CLR-01 | Plan A 折叠 C1–C5、G1–G5 | 未关闭；C2 仍冻结于 G1–G5 清障；P0/P1 Schema 需求不搭车折叠；仓库根折叠过程稿已加「被 V35 超越、禁止直接执行」横幅（J-08） | 完成 G1–G5、C2 重基线、C5 三变量与折叠演练；三变量随 W-13/C5 登记 |
| CLR-02 | 通知一期 | 未关闭；8 渠道、V34/V35 通知结构、`FOR UPDATE SKIP LOCKED`、租约回收/fencing、死信、11 指标、worker/reconcile 测试已有代码事实；频控生产为空操作装配（J-07/J-09 勘误） | 干净 PG18 并发、租约、死信、重放证据；频控生产装配与 AC；DES-017 §23/ADR-045 保持 draft，本项不关闭 |
| CLR-03 | ADR-019 Redis/Lua 限流 | 未关闭；Redis/Lua、故障语义和 env 已落地 | 多实例、断连演练、阈值、告警和故障注入证据 |
| CLR-04 | F1/F2/G1–G5 | 未关闭；注意 Phase0 的 F1=scopeauthorizer 测试清理、F2=DSAR 可控时钟，与发布验收 F1–F8 不同编号体系 | 测试确定性、清理隔离库与 G3/G4 证据 |
| CLR-05 | Provider 测试连接 | 未关闭；端点、用例和五种能力模式已存在 | 分级契约、未保存临时凭据测试、SSRF/超时/频控/审计加固、DES-016 批准、128 kind 矩阵 |
| CLR-06 | 品牌与登录配置 | 部分落地；`login-config` 聚合端点仍未证实 | D11/G10 排 B5/P2；不得把分散配置页宣称为聚合完成 |
| CLR-07 | 账号中心 | IA 已落地；字段策略产品化、会话踢出、绑定保护未关闭 | P1-A1/A3、绑定保护与字段策略矩阵 |
| CLR-08 | 发布 F7/F8 | 未关闭；基线 `1a8d1d94` 含声称修复的提交，但本批未在干净 PG/隔离环境复跑 | 完整克隆、隔离 PG/Redis、F7/F8 复跑与发布验收报告更新 |
| CLR-09 | 数据库接管 G1–G15 | 进行中；折叠只重基线结构，不自动关闭运行、方言或证据项 | 按 DBD/open-items 逐项复验，不批量关闭 |
| CLR-10 | 文档门禁 G1–G8 | 2026-12-24 第一批文档纠错落地 DSAR 状态机登记、通知簇勘误、CLR 术语、幽灵 SHA 映射、版本秩序与导航补全；W-10…W-15 随实现/运维交付 | 跑 doc-ids/SDLC/links/anchors/ac-anchors/reciprocity/facts/RTM/生成物 9 门禁；W-10/W-11/W-13/W-14 不抢跑 |
| ACR-11 | 演示数据机制 | **已裁决**：方案甲＝独立可选数据集 + 混合加载器；静态主数据与真实接口场景链分离 | compose `demo` profile、demo-init、安全闸门、`make demo`/`demo-reset` 与 W-12/W-14 |
| ACR-12 | P0-5 范围与身份 | **已裁决**：Webhook/Slack/Teams 并入 P0，C2 后首个 `structure:V2`；管理面通知 Webhook ≠ 用户个人 IM 绑定 | P0-5a 证据、渠道枚举/结构变更、契约注册表和真实外部联调 |

P0/P1 与 Plan A 的先后顺序、排除项和 ACR 细节以 [ADR-046](../../docs/adr/ADR-046-p0p1-delivery-scope-and-closure-register.md) 为准；本节只做闭环登记。

## ADR 索引（021–046）

| ADR | 决策 | 状态提示 |
|---|---|---|
| [ADR-021](../../docs/adr/ADR-021-environment-variable-semantics.md) | 环境标识与密钥变量语义统一 | Current |
| [ADR-022](../../docs/adr/ADR-022-declarative-schema-versioned-migration.md) | 声明式 Schema 与版本化迁移 | Current/Target：迁移证据与出口条件见正文 |
| [ADR-023](../../docs/adr/ADR-023-multi-dialect-abstraction.md) | 多方言与 MySQL 镜像边界 | Current：PG 唯一产品库，MySQL 不承诺等价 |
| [ADR-024](../../docs/adr/ADR-024-rebac-relation-tuple-authz.md) | ReBAC 关系元组与兼容 API | Current/Target：非完整 OpenFGA，性能/Zookie 证据受限 |
| [ADR-025](../../docs/adr/ADR-025-iga-jit-access-lifecycle.md) | IGA/JIT 与到期回收 | Current/Target：Campaign 演练和导出校验待补 |
| [ADR-026](../../docs/adr/ADR-026-workload-identity-federation.md) | Workload Identity 联邦 | Current/Target：JWKS 轮换与门禁证据 |
| [ADR-027](../../docs/adr/ADR-027-adaptive-auth-continuous-eval.md) | 自适应认证与持续评估 | Current/Target：决策联动、上游 RISC 与定标 |
| [ADR-028](../../docs/adr/ADR-028-multi-level-org-domain-federation.md) | 多级组织与域名联邦 | Current/Target：组织移动剩余矩阵见 OPEN-API-107 |
| [ADR-029](../../docs/adr/ADR-029-identity-actions-sandbox.md) | Identity Actions WASM 沙箱 | Current/Target：全触发点与逃逸验收 |
| [ADR-030](../../docs/adr/ADR-030-scim-outbound-jml-provisioning.md) | 出站 SCIM 与 JML 编排 | Current/Target：调和、死信和全链路回归 |
| [ADR-031](../../docs/adr/ADR-031-region-residency-sm-crypto-audit-chain.md) | 区域驻留、国密能力位与审计链 | Current/Target：控制面、多区域演练与独立验证为 Target |
| [ADR-032](../../docs/adr/ADR-032-frontend-controller-view-separation.md) | 前端 Controller/View 分离 | Current：存在样例，不代表所有页面完成同构迁移 |
| [ADR-033](../../docs/adr/ADR-033-face-id-provider-spi.md) | Face ID Provider SPI 位置 | Current |
| [ADR-034](../../docs/adr/ADR-034-aigateway-deployment-topology.md) | AI 网关同进程与独立数据面 | Current/Target：当前拓扑策略 Stub 固定 embedded |
| [ADR-035](../../docs/adr/ADR-035-payment-channel-spi.md) | 支付 ChannelGateway SPI | Current |
| [ADR-036](../../docs/adr/ADR-036-scope-aware-rls-hybrid.md) | Scope-aware RLS C1 精确跨租户 | Current：B/C2 多租户集合仍暂缓 |
| [ADR-037](../../docs/adr/ADR-037-provider-registry-boundary.md) | Provider 双轨与统一注册边界 | Current |
| [ADR-038](../../docs/adr/ADR-038-access-token-subject-model.md) | access_tokens Principal 模型 | Target：非用户主体完整授予链不能视为已交付 |
| [ADR-039](../../docs/adr/ADR-039-iam-bounded-contexts-control-plane.md) | AI/Commerce 有界上下文 | Current/Target：模块边界已落地，物理拆分不是既定承诺 |
| [ADR-040](../../docs/adr/ADR-040-session-cookie-credential-hash.md) | Cookie 随机凭据与会话 ID 分离 | Current：特殊登录入口 E2E 见 OPEN-API-102 |
| [ADR-041](../../docs/adr/ADR-041-querykit-persistence-abstraction.md) | querykit 持久层抽象 | Current/Target/Open：列表/计数同源、批量写入与方言边界，见 DBD-006 |
| [ADR-042](../../docs/adr/ADR-042-error-code-single-source.md) | 错误码单一源 | Current/Target |
| [ADR-043](../../docs/adr/ADR-043-provider-fields-permission-keys.md) | Provider 字段与权限键 | Current/Target/Open |
| [ADR-044](../../docs/adr/ADR-044-branding-sanitization-scope.md) | 租户品牌定制 | Target/Open |
| [ADR-045](../../docs/adr/ADR-045-notification-channel-orchestration.md) | 通知渠道编排与租约投递 | Target 决策 + 分段实现现状（2026-12-24 勘误）：租约/`SKIP LOCKED`/退避/死信/11 指标与密钥子表机制已落地（可靠性验证中），事件键全量治理、模板版本迁移、频控生产装配、IM 两段绑定与外部渠道联调仍为 Target/Open；唯一详细现状见 DES-017 §23 与 ADR-045 1.1.0，DBD-008 仍 in_review |
| [ADR-046](../../docs/adr/ADR-046-p0p1-delivery-scope-and-closure-register.md) | P0/P1 范围、CLR（原 DCR）关闭登记册与时序裁决 | Target/Open：文档裁决已登记，实施与 AC 证据未完成 |

## 新增或替代 ADR 的规则

出现以下情况应新增 ADR，而不是只修改架构正文：改变模块/数据库/部署拓扑，改变租户或授权决策顺序，引入新的一致性或事件语义，更换主数据库/消息平台/身份协议基础库，改变密钥主权或审计信任根，正式接受区域、性能或兼容边界。新 ADR 必须写明背景、决策、理由、后果、替代方案、验证证据和复审条件；被替代关系在新 ADR 与索引中明确，不复用旧编号。

`[待确认]` 任何“支持生产高可用、完整多区域、无限扩展、零信任所有操作或通过特定合规认证”的对外表述，都需要对应环境证据和责任人签署。技术选择本身不等于这些承诺已经兑现；开放项能否关闭仍以 `contracts/registries/open-items.yaml` 的 close condition 和可复现证据为准。
