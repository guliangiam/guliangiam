---
doc_id: GL-IAM-SEC-003
title: 功能安全审计
version: 1.2.0
status: draft
owner: 安全负责人
approver: null
baseline: e62079af
upstream:
- GL-IAM-SEC-000
downstream: []
related:
- docs/security/README.md
- docs/design/refactor/blueprint.md
- docs/architecture/threat-model.md
- docs/operations/rollback.md
- scripts/check-errors.py
- scripts/check-error-semantics.py
- scripts/check-migrations.sh
- scripts/dev/check-rollback-independence.sh
- contracts/registries/known-red.yaml
classification: internal
---

# 功能安全审计

| 版本 | 日期 | 编制/修改角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.0.0 | 2026-12-19 | 安全负责人 | 建立功能安全审计的范围、证据入口与结论登记结构 | 待评审 |
| 1.1.0 | 2026-12-20 | 安全负责人（文档工程师代笔） | 按冻结基线 `F=e62079af` 执行错误契约、迁移与回滚门禁，登记 11 处 400/422 语义不一致与真实回滚缺口 | 待评审 |
| 1.2.0 | 2026-12-20 | 安全负责人（文档工程师代笔） | 补入 E2E 首轮 42 例结果（37 通过/5 失败）与 F1–F5，更新结论和 OpenAPI operation 覆盖 3.97% | 待评审 |

## 1. 范围与判据

对象：异常处理与错误响应契约、降级与熔断、故障恢复、迁移回滚、边界兼容。判据见 [安全审计导航](../README.md) 第 2 节 SEC-003 行：每类异常有确定响应；降级有开关与告警；故障恢复有演练记录。

## 2. 执行记录

执行环境：Linux、Go 1.27.5、Python 3；无 PostgreSQL/Docker、无 `DATABASE_URL`、无 Redis/外部渠道。执行对象为 `docs/b0-security-final-review` 分支，代码树等于 `F=e62079af`。

| 检查项 | 命令 | 结果 | 等级 |
|---|---|---|---|
| 错误写入器 | `python3 scripts/check-errors.py` | PASS：错误体统一走 writer，无缺状态错误类型 | L3 |
| 错误语义 | `python3 scripts/check-error-semantics.py` | **FAIL：11 处语义校验仍以 `invalid_argument`(400) 返回** | L3 |
| 迁移链 | `bash scripts/check-migrations.sh` | PASS：迁移链完整、账本单一写入者 | L3 |
| 回滚独立性 | `bash scripts/dev/check-rollback-independence.sh` | NOT_RUN：脚本要求 `DATABASE_URL`，本环境无实例 | L3 缺失 |
| 回滚方案 | `docs/operations/rollback.md` 的触发、应用回滚、数据库回滚、验证 | 结构完整；真实演练未执行 | L1–L2 |
| API/OpenAPI 契约 | `python3 scripts/check-api-contract.sh`、`bash scripts/check-openapi-contract.sh` | PASS：780 operations、565 paths、0 dangling | L3 |
| 故障注入 | Redis/DB/Outbox 超时、断连、重复回调 | NOT_RUN：无隔离实例 | L5 缺失 |
| E2E 首轮 | HTTP E2E 42 例（报告 `/trae/shared/agv2_ea3d1b30adb87595f27d109131f747e299ad025a/e2e-handoff/report.md`，同目录 `http-e2e-results.json`/`openapi-coverage.json`） | **37 通过 / 5 失败**：F1–F5 | L5 |
| Playwright | `auth.spec.ts` 8/8；`smoke.spec.ts` + `users.spec.ts` 15/16（F5） | 23/24 通过 | L5 |
| OpenAPI operation 覆盖 | `openapi-coverage.json`：触达 31 / 780 个 operation | **31/780 = 3.97%** | L5 |

E2E 首轮失败明细：F1 非管理员访问任意管理面接口返回 503 `authorization engine unavailable`（P1，阻塞 Provider 权限键端到端验证）；F2 SSO-only 应用带 `applicationId` 的口令登录仍返回 200（P1）；F3 应用 `enableSignup=false` 时注册仍返回 201（P2，仅组织级开关生效）；F4 未注册 `providerType` 被后端 201 静默落库为 `kind=custom`（P2）；F5 `UserIdentitySummary.tsx:42` 仍用 antd `Space direction` 弃用 API（P2）。报告与逐例 JSON 见上述共享盘路径；本报告不以 37/42（HTTP 用例）或 23/24（Playwright）或 3.97%（operation 覆盖）宣称通过，也不宣称 80% 覆盖已达成。

`check-error-semantics.py` 的 11 处定位（均为“可解析、可绑定但语义不合法”却返回 400）：

```text
internal/app/users/update_profile.go:83   revision must be non-negative
internal/app/users/update_profile.go:317  verificationCode must prove exactly one changed email or phone
internal/app/users/update_profile.go:321  verificationChannel does not match the changed contact
internal/app/users/update_profile.go:326  verificationChannel does not match the changed contact
internal/app/verifications/mfa_code.go:28 verification type must be "email" or "phone"
internal/app/keys/validation.go:53        algorithm does not match the key material
internal/app/invitations/create_invitation.go:109 invitedBy must identify a user in the target organization
internal/app/mfa/radius.go:90             radius password must not exceed 128 bytes
internal/app/providers/validation.go:33   clientSecret and appSecret cannot be initialized together
internal/app/ldaps/validation.go:23       attributeName must be a bare LDAP attribute name
internal/app/ldaps/validation.go:40       filter must not contain a raw NUL byte
```

## 3. 发现与整改

| 编号 | 等级 | 定位 | 复现 | 影响 | 整改/复验 | 关联 |
|---|---|---|---|---|---|---|
| F-SEC-003-01 | P1 | 上表 11 处应用校验 | `python3 scripts/check-error-semantics.py` | 客户端无法区分“报文畸形”与“改一个字段可成功”，错误契约不一致；总门禁失败 | 将语义校验改为 `NewWithMeta(CodeUnprocessableEntity, …, meta)` 或枚举闭集；逐条补 422 回归，复验门禁退出 0 | AC-API-001/002 |
| F-SEC-003-02 | P1 | 迁移回滚与真实重放 | `check-rollback-independence.sh` 无 `DATABASE_URL` | 回滚脚本只证明静态配对，不能证明真实库可回滚；DBP-12 仍开放 | 在隔离 PG 执行 V1→V33 重放、V2→V33 down 回滚与二次启动；附库名、退出码、耗时 | DBP-12（DBD-006） |
| F-SEC-003-03 | P2 | Redis/DB/Outbox 故障路径 | 无隔离实例，未执行故障注入 | 降级开关、租约回收、重放与告警行为未验证；不能证明故障可恢复 | 按威胁模型“纵深防御”矩阵注入 Redis 不可用、DB 断连、重复回调、worker 争用；附真实环境日志 | OPEN-API-106 |
| F-SEC-003-04 | P1 | 管理面授权引擎（F1） | E2E：非管理员访问管理面返回 503 `authorization engine unavailable` | 授权引擎不可用时管理面整体不可用；fail-close 正确但可用性/降级未达预期，非管理员无法完成被授权操作 | 定位 503 触发条件（nil/Enforce 错误、策略加载、缓存）；补授权引擎故障的降级/告警与可复现回归，确认非管理员被 403 而非 503（或按设计明确 503 的适用范围） | AC-PERM-001/002；SEC-003 F1 |
| F-SEC-003-05 | P1 | 认证策略（F2） | E2E：SSO-only 组织使用口令登录仍返回 200 | 组织认证策略未被登录路径强制执行，可能绕过 SSO-only 安全默认值 | 在口令登录入口校验组织 `sso_only`/认证策略并拒绝 403/422；补 SSO-only 正负 E2E，确认协议登录不受误伤 | AC-AUTH-005/010；SEC-003 F2 |
| F-SEC-003-06 | P2 | 注册开关（F3） | E2E：应用 `enableSignup=false` 时注册返回 201 | 注册开关未在服务端强制，可能产生非预期账号与数据 | 在注册用例/路由双重校验 `enableSignup`，关闭时返回 403/404；补开关关闭的 E2E 与审计断言 | AC-AUTH-007；SEC-003 F3；SEC-004 F3 |
| F-SEC-003-07 | P2 | Provider 类型（F4） | E2E：未注册 `providerType` 被静默归为 `custom` | 未登记类型绕过注册表校验，可能落入错误字段/权限/托管分支 | 未注册类型应返回 422 而不是默认 `custom`；补 provider kind/type 负向 E2E，保留已登记 `custom` 的显式用例 | AC-PROV-001；SEC-003 F4 |
| F-SEC-003-08 | P2 | 身份概览（F5） | E2E：antd `Space direction` 弃用告警 | 前端依赖弃用 API，后续升级可能破坏布局/交互；当前不影响安全判据 | 按 antd 6 的 `orientation`/`vertical` 迁移，补组件与视觉回归；复验 E2E 无该告警 | SEC-003 F5 |

## 4. 结论

**不通过。** 错误写入器、迁移链与 OpenAPI 契约通过，但 `check-error-semantics.py` 实测 11 处 400/422 语义不一致；E2E 首轮 42 例仅 37 通过，F1/F2 两个 P1 失败分别暴露授权引擎 503 与 SSO-only 口令登录仍成功，F3/F4 为注册开关与 Provider 类型校验缺口；OpenAPI operation 覆盖仅 31/780 = 3.97%。真实数据库回滚与故障注入仍未执行，不能证明“每类异常有确定响应、故障恢复有演练记录”。

## 5. 未验证边界

- 真实 PostgreSQL 迁移重放、锁等待、回滚与二次启动未执行；`check-rollback-independence.sh` 未运行。
- Redis 不可用、DB 断连、Outbox 毒消息/租约接管、双 worker 竞争未注入。
- E2E 仅 HTTP 42 例 + Playwright 24 例、31/780 operations（3.97%），未覆盖全部页面/语言/视口；F1–F5 未复验。证据：`/trae/shared/agv2_ea3d1b30adb87595f27d109131f747e299ad025a/e2e-handoff/{report.md,http-e2e-results.json,openapi-coverage.json}`。

## 6. 复审条件

11 处错误语义修正并补 422 回归、F1–F5 修复并复验 E2E 后复审；隔离库回滚与故障注入补齐后复审。错误码新增、删除或状态变更必须同步 `errors.yaml`、Go 常量、前端生成物与 OpenAPI，不得只改一侧；E2E 必须扩到 31/780 之外的模块，未达 80% 时不得声明覆盖达标。
