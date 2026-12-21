---
doc_id: GL-IAM-ADR-037
title: Provider 双轨边界与统一注册入口封口
version: 1.0.1
status: draft
owner: 架构负责人
approver: null
baseline: e62079af
upstream: []
downstream: []
related: [contracts/registries/provider-kinds.yaml, contracts/registries/provider-fields.yaml, internal/app/providers/delegated.go, internal/app/providers/kind_routes.go, scripts/check-provider-kinds.py, web/src/shared/hooks/useProviderCategories.ts, internal/app/providers/ai_port.go, docs/adr/ADR-043-provider-fields-permission-keys.md]
classification: internal
---

# ADR-037：Provider 双轨边界与统一注册入口封口

| 版本 | 日期 | 角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.0.0 | 2026-12-13 | 架构负责人 | 以注册表为 kind 归属源并补充原生详情跨租户验证 | 待评审 |
| 1.0.1 | 2026-12-20 | 架构负责人 | 补入与 ADR-043 的双向交叉注记：kind 归属与字段/权限键分工 | 待评审 |

**决策状态：Current**——托管 kind 的专用控制台归属、统一入口 422 拒绝、前端创建收敛和一致性门禁存在；AI/支付原生 detail 的跨租户读取仍需按 `OPEN-API-105` 等剩余矩阵验证。

## 背景
统一 `/providers` 与 LDAP、验证码、Face ID 等专用子系统并存。若统一入口允许创建这些 kind，却写入专用运行时不读取的通用 providers 行，就会产生“配置成功但登录/验证不生效”的假配置。AI、支付等原生详情还涉及独立表和组合根，不能借统一注册中心绕过上下文边界。

## 决策
- LDAP、验证码族、Face ID 族等由专用子系统托管的 kind，其创建、kind 变更、激活、密钥轮换和连接测试只走专用控制台；统一入口保留 list/get/disable/delete 等历史行处置。
- 统一入口对上述写操作返回 422，错误元数据包含 `field=kind`、具体 value 和 `managedBy` 控制台路径；delete 仍要求先停用并满足路由保护。
- `contracts/registries/provider-kinds.yaml` 的 `managed_via`、`consumer_table` 是 kind 归属事实源；Go 拒绝集合、运行时 pending 路由和前端类别由 `scripts/check-provider-kinds.py` 对照，禁止多处漂移。
- 非托管 kind 的普通字段重命名等不扩大拒绝面；历史统一行不迁移、不删除。
- AI 原生明细经 `AIProviderPort` 委派，支付连接配置作为 provider-connection 例外；读取 detailId 必须再次校验组织与 provider 归属，不信任客户端提交的 ID。

## 理由与替代方案
保留专用表和认证链路可避免高风险迁移；封口统一写入口能消除无效配置。强制把所有 kind 迁入统一表会破坏 LDAP/MFA/Face ID 的运行时契约；完全隐藏历史行会让管理员无法停用或删除残留配置；只在前端隐藏选项可被直接 API 绕过。

## 后果
同一产品存在两个管理入口，导航和文档必须清楚说明归属。新增托管 kind 需同时改注册表、Go 映射、路由和前端类别，否则门禁失败。历史行的存在不代表仍可路由或应继续使用；脱敏回写还需区分掩码占位与新密钥。

## 验证证据
- 代码事实：`provider-kinds.yaml`、`delegated.go`、`kind_routes.go`、`useProviderCategories.ts`。
- 门禁复验：`python3 scripts/check-provider-kinds.py`。
- 应用/HTTP 复验：`go test ./internal/app/providers ./internal/transport/http/api/v1/providers -run 'Delegated|Managed|Provider|Detail|Tenant|Secret' -count=1`。
- 真实 MySQL Provider 已有创建/PATCH/脱敏/跨组织配置等登记证据，但新修复的原生 detailId 篡改路径仍需真实 MySQL HTTP 重放，不计入全矩阵完成。

## 与 ADR-043 的分工

本决策只回答 kind 归属与统一入口的写入口封口：哪些 kind 由专用子系统托管、哪些写操作必须以 422 拒绝、原生详情如何校验租户归属。统一入口内部的七分区、字段能力与 `provider-configs:*` 的 `kind_scope` 权限回退由 [ADR-043](ADR-043-provider-fields-permission-keys.md) 规定；新增托管 kind 必须同时满足两篇决策的注册表与门禁，不得只在其中一处登记。

## 复审条件
迁移专用运行时表、开放统一入口完整托管、新增 Provider 族或改变 AI/支付 detail 归属时复审。不得仅修改前端隐藏逻辑而缺少后端 422 和注册表一致性。
