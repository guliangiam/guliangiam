---
doc_id: GL-IAM-SEC-003
title: 功能安全审计
version: 1.5.0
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
| 1.3.0 | 2026-12-20 | 安全负责人（文档工程师代笔） | 登记修复 HEAD `5146e76b`：F1–F5 与 11 处语义已修复，生成物零差异；DB/E2E 复验前结论仍为不通过 | 待评审 |
| 1.4.0 | 2026-12-20 | 安全负责人（文档工程师代笔） | E2E 复跑 42/42、Playwright 24/24，F1–F5 已关闭；新增 F6 P2（`enforcers/{id}/policies` 写入 p 行错位）待修；覆盖率仍 3.97%，结论不通过 | 待评审 |
| 1.5.0 | 2026-12-20 | 安全负责人（文档工程师代笔） | F6 已在 `48579fea` 修复（ptype 与 rule 分离），F1 残留关闭；新增 OPEN-API-126 数据清理；待 E2E/DB 复验 | 待评审 |

## 1. 范围与判据

对象：异常处理与错误响应契约、降级与熔断、故障恢复、迁移回滚、边界兼容。判据见 [安全审计导航](../README.md) 第 2 节 SEC-003 行：每类异常有确定响应；降级有开关与告警；故障恢复有演练记录。

## 2. 执行记录

执行环境：Linux、Go 1.27.5、Python 3、Node 22/pnpm 12；前端依赖已安装（`pnpm --dir web install --frozen-lockfile`）。审计基线为 `F=e62079af`，修复复验 HEAD 为 `5146e76b`；`5146e76b` 只改修复代码、测试与 DES-015/016 文档，未改变本报告引用的审计范围。

| 检查项 | 命令 | 结果 | 等级 |
|---|---|---|---|
| 错误写入器 | `python3 scripts/check-errors.py` | PASS：错误体统一走 writer，无缺状态错误类型 | L3 |
| 错误语义 | `python3 scripts/check-error-semantics.py` | **PASS：0 处不一致**；11 处已改为 422 并补用例（`5146e76b`） | L3 |
| 生成物零差异 | `bash scripts/check-generated-zero-diff.sh` | **PASS：全部零差异**；初次 7 项为缺 `oxfmt` 假红，安装依赖后消失，真实漂移 0 | L3 |
| 迁移链 | `bash scripts/check-migrations.sh` | PASS：迁移链完整、账本单一写入者 | L3 |
| F1 DB 复验 | PG 18.7 + MySQL 8.4.13：4 类历史形状、`p` 4 元/`g` 2 元、`Enforce`；7 包 | PASS（`8df1442`）；修复前对照 `missing definition p2`/`invalid policy size 3`；providers 全 PASS | L5 |
| 回滚独立性 | `bash scripts/dev/check-rollback-independence.sh` | NOT_RUN：脚本要求 `DATABASE_URL`，本环境无实例 | L3 缺失 |
| 回滚方案 | `docs/operations/rollback.md` 的触发、应用回滚、数据库回滚、验证 | 结构完整；真实演练未执行 | L1–L2 |
| API/OpenAPI 契约 | `python3 scripts/check-api-contract.sh`、`bash scripts/check-openapi-contract.sh` | PASS：780 operations、565 paths、0 dangling | L3 |
| 故障注入 | Redis/DB/Outbox 超时、断连、重复回调 | NOT_RUN：无隔离实例 | L5 缺失 |
| E2E 复跑 | HTTP E2E 42 例（`/trae/shared/agv2_ea3d1b30adb87595f27d109131f747e299ad025a/e2e-handoff/rerun-5146e76b/report.md`） | **42/42 通过**：F1–F5 关闭；新增 F6 | L5 |
| Playwright 复跑 | `auth.spec.ts` + `smoke.spec.ts` + `users.spec.ts` | **24/24 通过**（F5 关闭） | L5 |
| OpenAPI operation 覆盖 | `rerun-5146e76b/openapi-coverage.json`：31 / 780 | **31/780 = 3.97%**（持平；不宣称 80%） | L5 |

E2E 首轮失败、修复与复跑状态（修复提交 `5146e76b`；复跑 `rerun-5146e76b`）：

| ID | 首轮现象 | 修复 | 当前状态 |
|---|---|---|---|
| F1 | 非管理员管理面 503 `authorization engine unavailable`；根因 Casbin `p` 行元数与模型不齐（空 org/尾列），Enforce 报 `invalid policy size` | PG/MySQL 适配器按模型列位对齐、截断元数据尾列，未知 ptype 跳过并告警；补加载回归 | **已关闭**（42/42） |
| F2 | SSO-only 应用带 `applicationId` 口令登录仍 200 | 浏览器口令登录按 `DeriveSigninState` fail-close 403；RADIUS 保留 401 | **已关闭**（42/42） |
| F3 | 应用 `enableSignup=false` 注册仍 201 | 注册同时校验应用 `enableSignup`，关闭时 403；邀请码注册例外 | **已关闭**（42/42） |
| F4 | 未注册 `providerType` 静默落库 `kind=custom` | 写入闭集校验，未注册值 422（`field/value/allowed`）；历史读取兼容 | **已关闭**（42/42） |
| F5 | 身份概览 antd `Space direction` 弃用 | `Space orientation` | **已关闭**（24/24） |
| F6 | `POST /api/v1/enforcers/{id}/policies` 写入 `p` 行错位：`v0='p'`、动作丢失；按该接口授权的角色仍 403 | `48579fea` 已按 ptype 与 rule 分离写入（`AddNamedPolicy`/`AddNamedGroupingPolicy`），补 `service_casbin_test`；历史脏行由 `OPEN-API-126` 清理 | **已修复，待 E2E/DB 复验；OPEN-API-126 开放** |

F1 残留状态：`48579fea` 已补 MySQL `padPolicyRule` 单测、未知 ptype 跳过/尾列截断 Prometheus 指标，并把 `adapter.go:406` 弯引号改回 `v2=''`，三项代码残留关闭。F6 的历史错位 `p` 行不会随升级消失，登记 `OPEN-API-126`（核查 `v0='p'` → 备份 → 按预期授权重存 → 以 `Enforce` 结果验收），由数据库工程师在真实库执行，未关闭前不计数据面通过。

`check-error-semantics.py` 原 11 处定位（均已改为 422）：

```text
internal/app/users/update_profile.go:83/317/321/326
internal/app/verifications/mfa_code.go:28
internal/app/keys/validation.go:53
internal/app/invitations/create_invitation.go:109
internal/app/mfa/radius.go:90
internal/app/providers/validation.go:33
internal/app/ldaps/validation.go:23/40
```

## 3. 发现与整改

| 编号 | 等级 | 定位 | 首轮复现 | 整改/复验 | 状态 |
|---|---|---|---|---|---|
| F-SEC-003-01 | P1 | 11 处应用校验 | `check-error-semantics.py` 11 处 400 | 改为 422 并补用例；门禁 0，E2E 42/42 | **已关闭** |
| F-SEC-003-02 | P1 | 迁移回滚与真实重放 | `check-rollback-independence.sh` 无 `DATABASE_URL` | 隔离 PG 执行 V1→V33 重放、回滚与二次启动 | 未执行 |
| F-SEC-003-03 | P2 | Redis/DB/Outbox 故障路径 | 无隔离实例，未注入 | Redis 不可用、DB 断连、重复回调、worker 争用 | 未执行 |
| F-SEC-003-04 | P1 | 管理面授权引擎（F1） | 非管理员任意管理面 503 | Casbin p 行按模型对齐；PG/MySQL 同修 + 加载测试；E2E 42/42 + DB 复验 PASS（`8df1442`） | **已关闭**（保留 F1 残留） |
| F-SEC-003-05 | P1 | 认证策略（F2） | SSO-only 口令登录 200 | `DeriveSigninState` fail-close 403；复跑通过 | **已关闭**（42/42） |
| F-SEC-003-06 | P2 | 注册开关（F3） | `enableSignup=false` 注册 201 | 应用级开关 403；邀请码例外；复跑通过 | **已关闭**（42/42） |
| F-SEC-003-07 | P2 | Provider 类型（F4） | 未注册 kind 静默 custom | 闭集校验 422；复跑通过 | **已关闭**（42/42） |
| F-SEC-003-08 | P2 | 身份概览（F5） | antd `Space direction` 告警 | `Space orientation`；Playwright 24/24 | **已关闭** |
| F-SEC-003-09 | P2 | Enforcer 策略写入（F6） | `POST /api/v1/enforcers/{id}/policies` 生成 `v0='p'` 且动作丢失；按该接口授权的角色仍 403 | `48579fea` 已改为 ptype/rule 分离并使用命名策略写入；补回归测试；历史脏行转 `OPEN-API-126` 清理 | 已修复，待 E2E/DB 复验 |

## 4. 结论

**不通过（F6 复验/OPEN-API-126/覆盖决策前，保留 FAIL）。** F1–F5 已通过 E2E 42/42、Playwright 24/24 与 F1 的 PG/MySQL DB 复验关闭；F6 已在 `48579fea` 修复（ptype 与 rule 分离，命名策略写入），F1 残留（MySQL `padPolicyRule` 单测、加载指标、注释）关闭；但 F6 修复后 E2E/DB 未复验，历史错位 `p` 行仍待 `OPEN-API-126` 清理，真实数据库回滚、Redis/DB/Outbox 故障注入未执行，`govulncheck`/`trivy`/`-race` 未执行，operation 覆盖仍 3.97%。

## 5. 未验证边界

- E2E 复跑 42/42、Playwright 24/24 已通过；但 operation 覆盖仍 31/780=3.97%，F6 修复后未重跑且现有用例未覆盖该接口，不能据此判断全量接口。
- F6 历史错位 `p` 行仍待 `OPEN-API-126` 在真实库核查/备份/重存，未关闭前数据面不能算通过。
- 修复后的 E2E 证据：`/trae/shared/agv2_ea3d1b30adb87595f27d109131f747e299ad025a/e2e-handoff/rerun-5146e76b/{report.md,http-e2e-results.json,openapi-coverage.json}`。
- 真实 PostgreSQL 迁移重放、锁等待、回滚与二次启动未执行；`check-rollback-independence.sh` 未运行。
- Redis 不可用、DB 断连、Outbox 毒消息/租约接管、双 worker 竞争未注入。
- `govulncheck` 因工具链语言版本不兼容未执行；`trivy` 未执行；`-race` 因环境无 C 编译器未执行。

## 6. 复审条件

F6 修复后重跑 HTTP E2E/Playwright 并断言“接口授权→Enforce 通过”，完成 `OPEN-API-126` 数据核查/清理后复审；F1–F5 的 42/42 与 24/24 需保持，11 处 422 回归稳定，`check-error-semantics`/`check-generated-zero-diff` 保持 0；补齐隔离库回滚与故障注入后复审。`govulncheck`/`trivy`/`-race` 需在兼容环境补跑；E2E operation 覆盖仍为 3.97%，未达 80% 不得声明覆盖达标。
