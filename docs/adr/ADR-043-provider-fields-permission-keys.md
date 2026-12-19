---
doc_id: GL-IAM-ADR-043
title: Provider 字段能力注册表、七分区与 kind 作用域权限键
version: 1.0.0
status: draft
owner: 架构负责人
approver: null
baseline: e62079af
upstream: []
downstream: []
related: [contracts/registries/provider-fields.yaml, contracts/registries/provider-kinds.yaml, contracts/registries/permissions.yaml, internal/app/providers/delegated.go, internal/app/providers/unified_registry.go, internal/transport/http/api/v1/auth/provider_config_permissions.go, web/src/shared/lib/provider-fields.ts, web/src/shared/hooks/useProviderCategories.ts, web/src/shared/lib/provider-source-access.ts, scripts/check-provider-fields.py, scripts/check-provider-kinds.py, scripts/check-deprecated-permissions.py, docs/design/ux/provider-unified-entry.md, docs/adr/ADR-037-provider-registry-boundary.md]
classification: internal
---

# ADR-043：Provider 字段能力注册表、七分区与 kind 作用域权限键

| 版本 | 日期 | 角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.0.0 | 2026-12-20 | 架构负责人 | 固化统一入口七分区、`provider-fields.yaml` 单源、`kind_scope` 权限键回退与 ADR-037 分工 | 待评审 |

**决策状态：Current/Target/Open**——七分区页面骨架、`provider-fields.yaml` 注册表、前端投影与一致性门禁已存在；`provider-configs:*` 统一权限键与旧键 `kind_scope` 回退已接线；字段级控件/必填/密级、单写入路径与旧键退场仍属 Target；通知类统一创建受 `OPEN-FE-09` 约束。

## 背景

Provider 曾有统一入口 `/providers/new`，但详情页与写入路径仍按身份、验证码、人脸识别、通知分成四套，字段定义、凭据清理与权限键各自维护。结果是“入口统一、字段未统一”：新增类别可能落到无分区、无凭据清理的静默分支，旧权限键也可能跨 kind 生效。

ADR-037 已决定哪些 kind 只能走专用控制台（`managed_via`），以及统一入口对托管 kind 的写操作返回 422。本决策补上统一入口内部的字段能力、七分区呈现和权限键收敛，二者是同一注册边界的两面。

## 决策

1. **七分区固定**：统一入口与详情页按 `basic → credentials → dynamic → policy → user-mapping → auth-switches → test` 的顺序呈现；不适用分区在导航中置灰而不是隐藏，避免类别切换时清单抖动。
2. **字段能力单一源**：`contracts/registries/provider-fields.yaml` 声明每个族的类别、kind 线索、七分区可用性与切换类别时必须清空的凭据字段；`web/src/shared/lib/provider-fields.ts` 是唯一运行时投影，页面与 hook 只读投影。
3. **三方一致性门禁**：`scripts/check-provider-fields.py` 逐项比对注册表、运行时投影与 `useProviderCategories.ts` 的类别目录；分区顺序、每族七分区声明、类别归属唯一性和凭据清理清单任一漂移即失败。kind 归属仍由 `provider-kinds.yaml` 与 `check-provider-kinds.py` 约束，不由字段注册表重复声明。
4. **权限键按 kind 收敛**：验证码、人脸识别、通知三类供应商配置使用统一键 `provider-configs:{read,write,delete}`；旧键 `captcha-providers`/`face-id-providers`/`notification-providers` 保留为 deprecated 别名，并在 `permissions.yaml` 声明 `kind_scope`、`replaced_by` 与弃用时间。
5. **PEP 先统一后回退**：`buildAuthorizationCandidates` 先展开统一键候选，再按请求路径首段的 kind 展开旧键候选；kind 无法确定时不展开旧键（fail-close 403）。因此旧键不能跨 kind 生效，统一键也不能借旧键绕过 scope。
6. **兼容窗口双向可读**：路由 `x-permission` 已切到统一键；前端在兼容窗口内同时接受旧键与 `provider-configs:*`，身份提供商仍只认 `provider:*`。旧键条目不删除，直到兼容窗口结束并有退场证据。
7. **Target：字段级注册表与单写入路径**：在分区级能力之上补字段级控件、必填、密级与校验器；专用端点内部委托统一服务与 `NativeStore` 端口，专用页面只保留类型特有面板。字段级声明落地前，禁止前端新增按 kind 的分支。

## 与 ADR-037 的关系

- ADR-037 回答“哪些 kind 属于专用子系统、统一入口允许哪些写操作”，其判据是 `provider-kinds.yaml` 的 `managed_via`/`consumer_table` 与 422 拒绝。
- ADR-043 回答“统一入口内部如何按七分区渲染、字段能力从哪里来、权限键如何按 kind 收敛”，其判据是 `provider-fields.yaml` 与 `permissions.yaml` 的 `kind_scope`。
- 两者共同构成注册边界：ADR-037 封住错误归属的写入口，ADR-043 防止统一入口内部字段与权限再次分叉；新增托管 kind 必须同时通过两套门禁。

## 理由与替代方案

- **只在前端按 kind 写条件分支**：可被直接 API 绕过，且字段清理规则会散落在组件中；注册表 + 门禁把约束前移到契约层。
- **把所有 kind 合并进一张物理表**：会破坏 LDAP/MFA/Face ID 的专用运行时契约，迁移风险远高于收益；当前保留专用表，由注册表描述能力。
- **一次性删除旧权限键**：会使现有自定义角色在无提示的情况下丢权；采用 `kind_scope` 别名与兼容窗口，旧键只在命中 kind 时回退。
- **权限键按类别无限拆分**：会让同一动作的授权碎片化；统一键加 `kind_scope` 回退在兼容性与最小权限之间取平衡。

## 后果

- 新增类别必须同时改注册表、投影、类别目录与权限声明，漏改会被门禁拦截；页面不再允许“无分区”的静默分支。
- 旧键仍在内置角色策略与自定义策略中存在，管理员需要理解统一键与别名的差异；兼容窗口结束前不能宣称权限键已完全收敛。
- 字段级能力尚未声明，前端仍可能以组件内规则补充校验；这些规则必须在字段级注册表落地时迁回契约。

## 验证证据

- 代码/契约事实：`provider-fields.yaml` 的 `sections_order` 与 `families`；`provider-fields.ts` 的 `PROVIDER_FIELD_FAMILIES`；`useProviderCategories.ts` 的 `PROVIDER_CATEGORY_CATALOG`；`permissions.yaml` 的 `provider-configs:*` 与 deprecated 旧键；`provider_config_permissions.go` 的候选展开与 fail-close；`provider-source-access.ts` 的兼容窗口判定。
- 门禁复验：`python3 scripts/check-provider-fields.py`、`python3 scripts/check-provider-kinds.py`、`python3 scripts/check-deprecated-permissions.py`。
- 应用/传输复验：`go test ./internal/transport/http/api/v1/auth -run 'ProviderConfig|Permission' -count=1`、`go test ./internal/app/providers -count=1`、`pnpm --dir web test --run src/shared/lib/provider-fields.test.ts src/pages/providers`。
- 设计对照：`docs/design/ux/provider-unified-entry.md` 的七分区与状态矩阵；`docs/design/refactor/blueprint.md` §6 的字段注册表与单写入路径目标。

## 复审条件

新增 Provider 族或类别、改变七分区顺序、引入字段级注册表、合并/拆分权限键、结束旧键兼容窗口、改变 `managed_via` 归属或允许统一入口写入新 kind 时复审。删除旧权限键或改变 `kind_scope` 语义属于安全默认值变更，须单独批准并附真实 PG/MySQL HTTP 正负矩阵。
