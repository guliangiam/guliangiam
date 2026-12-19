---
doc_id: GL-IAM-ADR-042
title: 错误码单一源：注册表、生成物与写入器边界
version: 1.0.0
status: draft
owner: 架构负责人
approver: null
baseline: e62079af
upstream: []
downstream: []
related: [contracts/registries/errors.yaml, internal/platform/errors/errors.go, internal/transport/http/route, internal/transport/http/presenter, scripts/check-errors.py, scripts/check-registry-sync.py, scripts/check-error-response.sh, scripts/gen_error_codes.py, web/src/generated/error-codes.ts, docs/generated/errors-registry.md, docs/design/refactor/blueprint.md]
classification: internal
---

# ADR-042：错误码单一源：注册表、生成物与写入器边界

| 版本 | 日期 | 角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.0.0 | 2026-12-20 | 架构负责人 | 固定 errors.yaml 唯一源、应用/协议双命名空间、writer 绕过门禁与回滚顺序 | 待评审 |

**决策状态：Current/Target**——`errors.yaml`、统一错误写入器、`check-errors`/`check-error-response`/`check-registry-sync` 与前端生成物已形成当前约束；Go 常量仍为手写并由门禁对齐，按注册表生成 Go registry 属 Target，尚未完成。

## 背景

错误响应曾出现第三种形态：handler 用 `route.WriteJSON` 手写 `{"error": …}`，既没有 `requestId`/`traceId`，又发明了不属于任何注册表的 code，前端只能落到通用失败文案。另一条泄漏路径是 handler 自定义错误类型只实现 `Error() string`，没有 `HTTPStatus()` 或 `ProtocolCode()`，经 `route.WriteError` 时退化成 500。协议面（OAuth/SCIM/SAML/CAS）又必须返回各自 RFC 定义的错误体，不能套用管理面信封。

因此需要同时约束三件事：错误码从哪里来、响应体由谁写、Go/前端/文档如何不漂移。

## 决策

1. **`contracts/registries/errors.yaml` 是唯一错误码事实源**：`application` 与 `protocol` 是两个命名空间，不得混用；新增应用错误码必须同时声明 HTTP 状态、分类、场景与可重试性，`discipline` 节保留 400/422 分界和禁用字面量。
2. **管理面/认证面只经统一写入器**：应用错误使用 `route.WriteError`；OAuth/OIDC 使用 `WriteOAuthError`/`WriteProtocolError`/`WriteResourceError`；SCIM 使用 `WriteSCIMError`/`WriteSCIMErrorWithType`。禁止在 handler 内手写错误 JSON；第三方回调必须返回渠道规定文本体时，逐文件登记豁免与理由。
3. **错误类型必须可判定状态**：handler 包内实现 `Error() string` 的类型必须同时提供 `HTTPStatus() int` 或 `ProtocolCode() string`，否则 `check-errors.py` 失败；不得用 500 兜底掩盖本应是 4xx 的拒绝。
4. **注册表与代码双向对齐**：`check-registry-sync.py` 比对 `errors.yaml` 的 `application` 节与 `internal/platform/errors/errors.go` 的 `Code` 常量；缺失即失败，多余为告警但必须解释。协议面只校验登记存在，因为协议错误码由协议适配层按 RFC 处理。
5. **生成物禁止手写**：`scripts/gen_error_codes.py` 从 `errors.yaml` 生成 `web/src/generated/error-codes.ts`；`docs/generated/errors-registry.md` 由注册表生成器渲染。生成物与源不一致时，零差异门禁失败。
6. **Target：生成 Go registry**：按 `errors.yaml` 生成 Go 常量与状态映射（蓝图标记的生成文件待建），替换手写常量；在生成器落地前，继续以“手写 `errors.go` + 双向门禁”作为过渡，不允许两侧各自新增。
7. **错误元数据最小化**：`details` 只放字段名、稳定枚举、当前值与合法边界等可公开信息；内部错误标识、SQL、堆栈与上游响应只留在服务端错误链和日志，不进入响应。

## 状态与回滚

- **Current**：注册表、统一 writer、绕过检测、Go/前端同步与生成物零差异均已接线；`check-errors.py` 的豁免仅保留支付回调文本体，`check-error-response.sh` 的豁免限于协议端点与 204/二进制响应。
- **Target**：Go 常量生成、协议节状态映射与注册表校验扩展；完成前不得宣称“错误码完全生成”。
- **回滚**：错误码变更必须同时回滚 `errors.yaml`、Go 常量/状态映射、前端生成物与 OpenAPI 枚举；只回滚一侧会让 `check-registry-sync.py` 或 `gen_error_codes.py --check` 立即失败。回滚不改变运行时兜底策略：未登记 code 仍按 `internal` 处理并记录日志，不把未知 code 直接回显给客户端。
- 若生成器本身不可用，回退到手写 `errors.go` 并保留双向门禁；不得为恢复构建而删除门禁、放宽 `check-errors.py` 豁免或手改生成物。

## 理由与替代方案

- **只保留 Go 常量**：前端与 OpenAPI 会复制第二份词表，新增 code 时总有一侧漏改；注册表作为源可以把“声明—生成—门禁”串起来。
- **只保留 YAML、运行时反射读取**：启动期解析与热更新会引入额外故障面，也无法让编译器发现拼写错误；生成常量更适合静态检查。
- **允许每个 handler 自写错误体**：短期灵活，长期产生未登记 code、缺失关联 ID 和前端不可判定的形态，正是本决策要消除的缺陷。
- **协议面也套管理信封**：会破坏 OAuth/SCIM 客户端兼容性；因此采用独立命名空间与独立 writer，而不是统一成一种 JSON。

## 后果

- 新增错误码的改动面固定为“注册表 → Go 常量 → 前端生成物 → 文档/OpenAPI”，评审可以逐项核对。
- 协议面保留多套 writer，阅读 handler 时必须先判定 surface；豁免清单需要持续审计，不能把“已豁免”当作“已安全”。
- 错误元数据仍可能携带资源标识或字段值，是否构成信息泄露取决于具体端点；这属于 SEC-002/SEC-003 的审计范围，不在本 ADR 内先行结论。

## 验证证据

- 代码事实：`contracts/registries/errors.yaml` 的 `application`/`protocol`/`discipline` 节；`internal/platform/errors/errors.go` 的 `Code` 常量与 `codeToHTTPStatus`；`internal/transport/http/route` 的 writer 族；`internal/transport/http/presenter` 的信封渲染。
- 门禁复验：`python3 scripts/check-errors.py`、`bash scripts/check-error-response.sh`、`python3 scripts/check-registry-sync.py --strict`、`python3 scripts/gen_error_codes.py --check`。
- 结构复验：`python3 scripts/gen_registry_md.py --check` 保证 `docs/generated/errors-registry.md` 与注册表一致。
- 应用/传输复验：`go test ./internal/platform/errors ./internal/transport/http/route ./internal/transport/http/presenter -count=1`；新增/修改错误码时补对应 handler 的负向用例。

## 复审条件

改变错误信封、拆分或合并命名空间、引入新的协议面 writer、将 Go registry 改为生成、调整 `details` 可公开字段，或新增 writer 豁免时复审。删除错误码、改变已有 code 的 HTTP 状态或语义属于公开契约变更，须单独批准并同步 OpenAPI、前端与验收条件。
