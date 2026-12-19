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
| 1.6.0 | 2026-12-20 | 安全负责人（文档工程师代笔） | `48579fea` E2E 复跑 43/43、Playwright 24/24：F6 通过并关闭；`OPEN-API-126` 仍待 DB 数据清理；覆盖 4.23%（33/780）；结论仍不通过 | 待评审 |
| 1.7.0 | 2026-12-20 | 安全负责人（文档工程师代笔） | F6 DB 双层复验 PASS（PG/MySQL，旧版写入 1 行错位→备份→重存→删除，授权指纹不变、账本未动）；`OPEN-API-126` ①–④ 已执行但 ④ 缺仓库脚本、F1 指标不覆盖 shifted 形状，保持 open；结论仍不通过 | 待评审 |
| 1.8.0 | 2026-12-20 | 安全负责人（文档工程师代笔） | ④ 脚本已交付（`check-casbin-misaligned-policies.py`，默认只读、`--repair` 三重约束、`--restore-from`、库名守卫，15 单测 + 真实 PG 验证），待全栈合并；④ 证据按 A+B 归档（干净库 `misaligned_rows=0` + 再造错位行“发现→修复→验收”），g 行重存用 `pType:"g"`（无需 `--include-grouping`）；结论仍不通过 | 待评审 |

## 1. 范围与判据

对象：异常处理与错误响应契约、降级与熔断、故障恢复、迁移回滚、边界兼容。判据见 [安全审计导航](../README.md) 第 2 节 SEC-003 行：每类异常有确定响应；降级有开关与告警；故障恢复有演练记录。

## 2. 执行记录

执行环境：Linux、Go 1.27.5、Python 3、Node 22/pnpm 12；前端依赖已安装（`pnpm --dir web install --frozen-lockfile`）。审计基线为 `F=e62079af`，F6 修复提交为 `48579fea`；`48579fea` 只改修复代码、测试与 `OPEN-API-126` 注册表项，未改变本报告引用的审计范围。

| 检查项 | 命令 | 结果 | 等级 |
|---|---|---|---|
| 错误写入器 | `python3 scripts/check-errors.py` | PASS：错误体统一走 writer，无缺状态错误类型 | L3 |
| 错误语义 | `python3 scripts/check-error-semantics.py` | **PASS：0 处不一致**；11 处已改为 422 并补用例（`5146e76b`） | L3 |
| 生成物零差异 | `bash scripts/check-generated-zero-diff.sh` | **PASS：全部零差异**；初次 7 项为缺 `oxfmt` 假红，安装依赖后消失，真实漂移 0 | L3 |
| 迁移链 | `bash scripts/check-migrations.sh` | PASS：迁移链完整、账本单一写入者 | L3 |
| F1 DB 复验 | PG 18.7 + MySQL 8.4.13：4 类历史形状、`p` 4 元/`g` 2 元、`Enforce`；7 包 runner | PASS（`8df1442`）；修复前对照 `missing definition p2`/`invalid policy size 3`；providers 全 PASS | L5 |
| F6 DB 双层复验 | PG + MySQL：旧版 API 写入 1 行错位 → `pg_dump` + 快照备份 → 重存 → 删除；授权指纹比对、迁移账本核对 | **PASS（双层）**：错位行按预期授权重存后 `Enforce` 正确，删除后授权指纹不变，账本未动 | L5 |
| 回滚独立性 | `bash scripts/dev/check-rollback-independence.sh` | NOT_RUN：脚本要求 `DATABASE_URL`，本环境无实例 | L3 缺失 |
| 回滚方案 | `docs/operations/rollback.md` 的触发、应用回滚、数据库回滚、验证 | 结构完整；真实演练未执行 | L1–L2 |
| API/OpenAPI 契约 | `python3 scripts/check-api-contract.sh`、`bash scripts/check-openapi-contract.sh` | PASS：780 operations、565 paths、0 dangling | L3 |
| 故障注入 | Redis/DB/Outbox 超时、断连、重复回调 | NOT_RUN：无隔离实例 | L5 缺失 |
| E2E 复跑 | HTTP E2E 43 例（`/trae/shared/agv2_ea3d1b30adb87595f27d109131f747e299ad025a/e2e-handoff/rerun-48579fea/report.md`） | **43/43 通过**：F6 关闭（含 Enforcer 策略写入用例） | L5 |
| Playwright 复跑 | `auth.spec.ts` + `smoke.spec.ts` + `users.spec.ts` | **24/24 通过**（F5 关闭） | L5 |
| OpenAPI operation 覆盖 | `rerun-48579fea/openapi-coverage.json`：33 / 780 | **33/780 = 4.23%**（新增 F6 用例；不宣称 80%） | L5 |

E2E 首轮失败、修复与复跑状态（F1–F5 修复 `5146e76b`，F6 修复 `48579fea`；复跑 `rerun-48579fea`）：

| ID | 首轮现象 | 修复 | 当前状态 |
|---|---|---|---|
| F1 | 非管理员管理面 503 `authorization engine unavailable`；根因 Casbin `p` 行元数与模型不齐（空 org/尾列），Enforce 报 `invalid policy size` | PG/MySQL 适配器按模型列位对齐、截断元数据尾列，未知 ptype 跳过并告警；补加载回归 | **已关闭**（43/43） |
| F2 | SSO-only 应用带 `applicationId` 口令登录仍 200 | 浏览器口令登录按 `DeriveSigninState` fail-close 403；RADIUS 保留 401 | **已关闭**（43/43） |
| F3 | 应用 `enableSignup=false` 注册仍 201 | 注册同时校验应用 `enableSignup`，关闭时 403；邀请码注册例外 | **已关闭**（43/43） |
| F4 | 未注册 `providerType` 静默落库 `kind=custom` | 写入闭集校验，未注册值 422（`field/value/allowed`）；历史读取兼容 | **已关闭**（43/43） |
| F5 | 身份概览 antd `Space direction` 弃用 | `Space orientation` | **已关闭**（24/24） |
| F6 | `POST /api/v1/enforcers/{id}/policies` 写入 `p` 行错位：`v0='p'`、动作丢失；按该接口授权的角色仍 403 | `48579fea` 按 ptype 与 rule 分离写入（`AddNamedPolicy`/`AddNamedGroupingPolicy`），补 `service_casbin_test`；E2E 复跑落库 `ptype=p`、`v0=<角色>`、`v1=built-in`、`v2=captcha-providers`、`v3=read`，未 `/reload` 即同 kind 200 / 跨 kind 403；DB 双层复验 PASS（旧版错位行→备份→重存→删除，授权指纹不变）；历史脏行仍由 `OPEN-API-126` 清理 | **已关闭（E2E + DB 双层）；`OPEN-API-126` 保持 open** |

F1 残留状态：`48579fea` 已补 MySQL `padPolicyRule` 单测、未知 ptype 跳过/尾列截断 Prometheus 指标，并把 `adapter.go:406` 弯引号改回 `v2=''`，三项代码残留关闭；但 `shifted_ptype` 形状仍不被现有加载指标覆盖（指标只统计未知 ptype 与尾列截断，不区分 `v0` 被 ptype 占位的错位行），该指标已交由全栈待办，随 `OPEN-API-126` 保持 open。F6 历史错位 `p` 行不会随升级消失：`OPEN-API-126` ①–④ 已在真实库执行（旧版写入 1 行 `p|p|f6probe|users|read`、`pg_dump`+快照备份、按预期授权重存、删除），授权指纹不变、迁移账本未动；④ 的核查/修复脚本 `check-casbin-misaligned-policies.py` 已由数据库工程师交付（默认只读、`--repair` 三重约束、`--restore-from`、库名守卫；15 单测 + 真实 PG 验证），patch/bundle 在共享盘 `db-openapi126/`，尚待全栈合并并补一次真实执行记录，故不关闭。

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
| F-SEC-003-01 | P1 | 11 处应用校验 | `check-error-semantics.py` 11 处 400 | 改为 422 并补用例；门禁 0，E2E 43/43 | **已关闭** |
| F-SEC-003-02 | P1 | 迁移回滚与真实重放 | `check-rollback-independence.sh` 无 `DATABASE_URL` | 隔离 PG 执行 V1→V33 重放、回滚与二次启动 | 未执行 |
| F-SEC-003-03 | P2 | Redis/DB/Outbox 故障路径 | 无隔离实例，未注入 | Redis 不可用、DB 断连、重复回调、worker 争用 | 未执行 |
| F-SEC-003-04 | P1 | 管理面授权引擎（F1） | 非管理员任意管理面 503 | Casbin p 行按模型对齐；PG/MySQL 同修 + 加载测试；E2E 43/43 + DB 复验 PASS（`8df1442`） | **已关闭** |
| F-SEC-003-05 | P1 | 认证策略（F2） | SSO-only 口令登录 200 | `DeriveSigninState` fail-close 403；复跑通过 | **已关闭**（43/43） |
| F-SEC-003-06 | P2 | 注册开关（F3） | `enableSignup=false` 注册 201 | 应用级开关 403；邀请码例外；复跑通过 | **已关闭**（43/43） |
| F-SEC-003-07 | P2 | Provider 类型（F4） | 未注册 kind 静默 custom | 闭集校验 422；复跑通过 | **已关闭**（43/43） |
| F-SEC-003-08 | P2 | 身份概览（F5） | antd `Space direction` 告警 | `Space orientation`；Playwright 24/24 | **已关闭** |
| F-SEC-003-09 | P2 | Enforcer 策略写入（F6） | `POST /api/v1/enforcers/{id}/policies` 生成 `v0='p'` 且动作丢失；按该接口授权的角色仍 403 | `48579fea` 改为 ptype/rule 分离并使用命名策略写入；E2E 43/43 验证落库列位与同 kind 200/跨 kind 403；DB 双层复验：旧版 `p\|p\|f6probe\|users\|read` → `Enforce=false`，新版 `p\|f6probe\|built-in\|users\|read` → `Enforce=true`；历史脏行转 `OPEN-API-126` | **已关闭（E2E + DB 双层）；`OPEN-API-126` 保持 open** |
| OPEN-API-126 | P2 | F6 历史错位 `p` 行数据清理 | 旧版接口已写入的错位行不会被 `48579fea` 修正 | 真实库执行 ①旧版写入 1 行错位 → ②`pg_dump`+快照备份 → ③按预期授权重存 → ④删除；授权指纹不变、迁移账本未动。④ 脚本 `check-casbin-misaligned-policies.py` 已交付（默认只读、`--repair` 三重约束、`--restore-from`、库名守卫；15 单测 + 真实 PG 验证），patch/bundle 见共享盘 `db-openapi126/`，**待全栈合并并补一次执行记录**；F1 `shifted_ptype` 指标待全栈、脚本未接 CI；④ 证据将按 A+B 归档（干净库 `misaligned_rows=0` + 再造错位行“发现→修复→验收”完整 transcript），g 行重存用 `pType:"g"`，不需要 `--include-grouping` | **open（待合并 + A+B 证据）** |

## 4. 结论

**不通过（`OPEN-API-126` 合并/执行记录、备份恢复与覆盖决策前，保留 FAIL）。** F1–F6 已通过 E2E 43/43、Playwright 24/24 与 DB 复验关闭：F6 为 E2E + DB 双层 PASS（PG/MySQL 旧版 `p|p|f6probe|users|read` → `Enforce=false`，新版 `p|f6probe|built-in|users|read` → `Enforce=true`；错位行备份后重存、删除后授权指纹不变、账本未动）。但 `OPEN-API-126` 仍开放（①–④ 已执行，④ 脚本已交付、待全栈合并，证据按 A+B 归档；F1 `shifted_ptype` 指标待全栈、脚本未接 CI），备份恢复演练未执行，Redis 未启动导致 Redis/DB/Outbox 故障注入缺失，GaussDB/KingbaseES 未验证，`govulncheck`/`trivy`/`-race` 未执行，operation 覆盖仅 4.23%。

## 5. 未验证边界

- E2E 复跑 43/43、Playwright 24/24 已通过，F6 关闭（E2E + DB 双层）；但 operation 覆盖仅 33/780=4.23%，未达 80%，不能据此判断全量接口。
- `OPEN-API-126` ①–④ 已在真实库执行并验证授权指纹不变、账本未动；④ 脚本已交付但未合入仓库、A+B 证据未归档（干净库 `misaligned_rows=0` + 再造错位行 transcript），`shifted_ptype` 指标待全栈、脚本未接 CI，未关闭前数据面不计通过。
- DB 复验只覆盖 F1 加载与 F6 双层用例，7 包 runner 为定向范围；备份仅做 `pg_dump`+快照，恢复演练未执行。
- 修复后的 E2E 证据：`/trae/shared/agv2_ea3d1b30adb87595f27d109131f747e299ad025a/e2e-handoff/rerun-48579fea/{report.md,http-e2e-results.json,openapi-coverage.json}`。
- 真实 PostgreSQL 迁移重放、锁等待、回滚与二次启动未执行；`check-rollback-independence.sh` 未运行；备份恢复演练未做。
- Redis 未启动，Redis 不可用、DB 断连、Outbox 毒消息/租约接管、双 worker 竞争未注入。
- GaussDB/openGauss、KingbaseES 未验证；MySQL 仅覆盖 F1/F6 定向用例，非全矩阵。
- `govulncheck` 因工具链语言版本不兼容未执行；`trivy` 未执行；`-race` 因环境无 C 编译器未执行。

## 6. 复审条件

F6 已由 E2E 43/43 + DB 双层复验关闭，不再作为复审前置；`OPEN-API-126` ④ 脚本已交付，完成全栈合并、按 A+B 归档证据（干净库 `misaligned_rows=0` + 再造错位行“发现→修复→验收”）、落地 `shifted_ptype` 指标并接入 CI 后复审数据面。E2E 43/43 与 Playwright 24/24 需保持，11 处 422 回归稳定，`check-error-semantics`/`check-generated-zero-diff` 保持 0；补齐备份恢复演练、Redis/DB/Outbox 故障注入与 GaussDB/KingbaseES 验证后复审。`govulncheck`/`trivy`/`-race` 需在兼容环境补跑；E2E operation 覆盖仅 4.23%（33/780），未达 80% 不得声明覆盖达标。
