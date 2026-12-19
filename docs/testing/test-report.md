---
doc_id: GL-IAM-TST-004
title: 测试执行报告
version: 1.2.0
status: draft
owner: 测试负责人
approver: null
baseline: e62079af
upstream:
- GL-IAM-TST-003
downstream:
- GL-IAM-REL-001
- GL-IAM-REL-003
related:
- docs/testing/test-plan.md
- docs/testing/test-case-matrix.md
- .github/workflows/ci.yml
- contracts/registries/known-red.yaml
- contracts/registries/open-items.yaml
- docs/release/delivery-validation-report.md
classification: internal
---

# 测试执行报告

| 版本 | 日期 | 编制/修改角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.0.0 | 2026-12-13 | 测试负责人 | 建立只记录真实命令、退出码、覆盖率和未验证边界的报告结构 | 待评审 |
| 1.0.1 | 2026-12-19 | 架构负责人 | 移除未入库的过程证据引用，改为文字说明 | 待评审 |
| 1.1.0 | 2026-12-20 | 测试负责人（文档工程师代笔） | 按 `F=e62079af` 重记本轮实际执行的门禁、构建与目标测试，登记 11 处错误语义失败和未执行范围 | 待评审 |
| 1.2.0 | 2026-12-20 | 测试负责人（文档工程师代笔） | 补入 E2E 首轮 42 例 37 通过/5 失败、Playwright 23/24 与 OpenAPI operation 覆盖 31/780=3.97% | 待评审 |

## 1. 报告状态与执行对象

**结论：不通过当前总门禁与 E2E 首轮。** `check-error-semantics.py` 在 `F=e62079af` 实测 11 处 400/422 语义不一致；HTTP E2E 42 例 37 通过/5 失败（F1–F5），Playwright 23/24，OpenAPI operation 覆盖 31/780=3.97%。真实数据库/MySQL 方言、备份恢复、性能与外部厂商未验证。文档门禁、Go 构建、结构/契约门禁与安全相关目标测试在本轮通过。

执行对象：分支 `docs/b0-security-final-review`，代码树等于 `F=e62079af`，最终交付 HEAD 为 `30378d7d`（docs-only）；本分支只追加文档/B0 重签，不改代码。原始输出保留在执行终端，本报告只记录命令、退出码与摘要，不引用历史报告或混合工作树结果。

| 项目 | 实际记录 |
|---|---|
| 候选版本 / tag | 未创建 |
| 代码基线 / 最终 HEAD | `e62079af` / `30378d7d` |
| 测试环境 | 本机 Linux、Go 1.27.5、Python 3；无本地 DSN/前端依赖。E2E 独立环境：Debian 13、PG 18.7、MySQL 8.4.13、Redis 8.0.2、Go 1.27.4、Node 22.23.4、pnpm 12.29 |
| 测试数据与隔离库 | E2E 使用 `guliangiam_e2e`（PG 18.7，V1–V33 + 种子 + data-enrich V2，非超级用户 `guliangiam_app`）；本机静态/目标测试无数据库写入 |
| 执行人 / 复核人 | AI 执行并记录；测试负责人/安全/DBA 复核待签署 |

## 2. 执行记录

| 批次 | 命令 / 范围 | 退出码 | 通过/失败/跳过 | 备注 |
|---|---|---|---|---|
| Go 构建 | `go build ./...` | 0 | 通过 | 全包编译 |
| Go 目标测试 | `go test ./internal/platform/errors ./internal/transport/http/route ./internal/transport/http/presenter ./internal/domain/sessions ./internal/app/providers ./internal/transport/http/api/v1/auth ./internal/infra/postgres/querykit ./internal/infra/mysql/querykit ./internal/app/auth ./internal/app/users ./internal/app/applications -count=1` | 0 | 全部 `ok` | 安全/认证/querykit 目标包；非全量 |
| 错误契约 | `python3 scripts/check-errors.py` | 0 | 通过 | 统一 writer、错误类型状态 |
| 错误语义 | `python3 scripts/check-error-semantics.py` | 1 | **失败 11 处** | 见第 4 节；总门禁阻断 |
| 入参/权限/RLS/加密 | `check-api-params.py`、`check-permission-keys.py`、`check-rls.sh`、`check-encrypted-columns.py`、`check-lifecycle-coverage.py` | 0 | 通过 | 结构/注册表级 |
| 分层/模块/动态 SQL | `check-layers.sh`、`check-module-boundaries.sh --strict`、`check-dynamic-sql-allowlist.py`、`check-sql-location.py` | 0 | 通过 | 分层 0 违规；动态 SQL 2 条 allowlist |
| 迁移/契约 | `check-migrations.sh`、`check-api-contract.sh`、`check-openapi-contract.sh` | 0 | 通过 | 780 operations / 565 paths，0 dangling |
| 生成物零差异 | `check-generated-zero-diff.sh`（安装 `web` 依赖后） | 0 | 通过 | 初次 7 项因缺 `oxfmt` 假红；`pnpm --dir web install --frozen-lockfile` 后全部 PASS，真实漂移 0 |
| 文档门禁 | `check_sdlc_docs --root docs`、`check-doc-ids`、`check-doc-links`、`check-doc-anchors`、`check-doc-reciprocity`、`check-ac-traceability`、`gen_traceability --check`、`check-doc-redlines`、`check-doc-facts`、`check-gate-coverage` | 0 | 通过 | 69 份受控文档、114 条 doc-id、230 AC、465 链接 |
| 全量 Go 测试 | `go test ./... -count=1` | 未执行 | NOT_RUN | 时间与环境限制；仅目标包 |
| Go vet/race/覆盖率 | `go vet ./...`、`go test -race -cover ./internal/...` | 未执行 | NOT_RUN | 无结论 |
| 前端质量 | typecheck、lint、format:check、vitest、build | 未执行 | NOT_RUN | `web/node_modules` 缺失 |
| 数据库/迁移 | E2E：PG 18.7 `migrate up --seed`（V1–V33 + 种子 + data-enrich V2） | 0 | 通过（PG） | MySQL 仅安装未用于服务；replay/rollback/RLS 矩阵 NOT_RUN |
| 数据库回滚/并发 | 隔离库 rollback、RLS 双租户、并发写 | 未执行 | NOT_RUN | 无回滚/双租户脚本执行记录 |
| HTTP E2E | `node tests/e2e/http/api-e2e.mjs`（42 例） | 1 | **37 通过 / 5 失败** | F1–F5；报告 `e2e-handoff/report.md` |
| Playwright | `auth.spec.ts` 8/8；`smoke.spec.ts`+`users.spec.ts` 15/16 | 1 | 23/24 通过 | F5 触发控制台零错误断言 |
| OpenAPI operation 覆盖 | `openapi-coverage.py`：31/780 operations，109 次请求 | 0 | **3.97%** | 定向回归覆盖，不代表全量可用性 |
| 安全扫描 | gosec、govulncheck、trivy、pnpm audit | 未执行 | NOT_RUN | 工具/网络缺失 |
| 备份恢复/性能/外部互操作 | PITR、压测、IdP/支付/AI 上游 | 未执行 | NOT_RUN | 无环境 |

## 3. 覆盖率与需求追溯

| 指标 | 统计范围 | 实际值 | 门槛 | 结论 |
|---|---|---|---|---|
| Python 变更行覆盖率 | 本轮未运行 coverage.py | 未测量 | 80% | 不引用历史值 |
| Go 总覆盖率 | 本轮未加 `-cover` | 未测量 | 38% | 不宣称通过 |
| 前端单元覆盖率 | 本轮未运行 vitest | 未测量 | 无统一门槛 | 不宣称通过 |
| REQ→AC 映射 | `gen_traceability.py` | 280/280 REQ 有 AC；230 AC 双向完备 | 规格映射 | 只证明映射，不证明执行 |
| HTTP E2E 用例通过率 | 42 例 | 37 通过 / 5 失败 = 88.1% | 无 80% 门槛结论 | 用例级通过率；不等于 operation 覆盖 |
| OpenAPI operation 覆盖 | 31/780 operations | **3.97%** | 未达 80% | 明确未达成，不得宣称 80% |
| 实际 AC 执行率 | 需逐条关联命令与环境 | 未统计为通过 | 按候选范围 | 不能把矩阵行数当通过率 |

## 4. 缺陷、跳过与重测

`check-error-semantics.py` 的 11 处失败（均为语义校验返回 400，规范要求 422）：

```text
internal/app/users/update_profile.go:83/317/321/326
internal/app/verifications/mfa_code.go:28
internal/app/keys/validation.go:53
internal/app/invitations/create_invitation.go:109
internal/app/mfa/radius.go:90
internal/app/providers/validation.go:33
internal/app/ldaps/validation.go:23/40
```

| 编号 | 关联 | 严重度 | 状态 | 修复/批准 | 复验 |
|---|---|---|---|---|---|
| F-SEC-003-01 | AC-API-001/002；错误契约 | P1 | 未修复，总门禁阻断 | 改为 422 或枚举闭集；不得放宽断言 | 补 11 条 422 回归 |
| F-SEC-003-04（E2E F1） | 管理面权限 | P1 | 未修复，阻塞 | 非管理员管理面 503 `authorization engine unavailable` | 定位 auth middleware 并补 403/降级回归 |
| F-SEC-003-05（E2E F2） | 登录策略 | P1 | 未修复 | SSO-only 应用口令登录仍 200 | 后端按应用登录态 fail-close |
| F-SEC-003-06（E2E F3） | 注册开关 | P2 | 未修复 | `enableSignup=false` 仍 201 | 服务端强制应用级开关；SEC-004 交叉 |
| F-SEC-003-07（E2E F4） | Provider 类型 | P2 | 未修复 | 未注册 `providerType` 静默 `custom` | 未注册类型 422 |
| F-SEC-003-08（E2E F5） | 身份概览 UI | P2 | 未修复 | antd `Space direction` 弃用告警 | 改 `orientation` 并复验 |
| F-SEC-003-02 | DBP-12；迁移回滚 | P1 | 未执行 | 隔离 PG replay/rollback | 附库名/退出码 |
| F-SEC-001-01 | 安全扫描 | P1 | 未执行 | CI 安装 gosec/govulncheck/trivy | 附报告 |

所有 SKIP、条件跳过、未运行和环境阻塞均在第 2 节标为 NOT_RUN；未计入通过。

## 5. 未验证边界

- 真实 MySQL 8.4.13 方言、国产数据库版本矩阵、PG 回滚/RLS 双租户/并发；E2E 仅证明 PG 18.7 迁移+种子可启动。
- 前端 typecheck/lint/format/test/build 未执行；E2E 仅 HTTP 42 例 + Playwright 24 例，operation 覆盖 3.97%，视觉/无障碍/多视口未跑。
- 外部 IdP、SAML/CAS/SCIM/LDAP、WebAuthn、支付、短信、AI 上游、KMS/HSM。
- 性能/容量/SLO、多实例故障、滚动排空、备份恢复/PITR、生产冒烟。
- gosec/govulncheck/trivy/pnpm audit 与 SBOM/镜像签名。
- `OPEN-API-*` 中未满足 close condition 的项目保持开放，不因本报告关闭。

## 6. 测试结论

**不通过（当前总门禁与 E2E 首轮）。** 已执行项通过，但 11 处错误语义失败为确认阻断；生成物零差异在安装 `web` 依赖后全部 PASS（初次 7 项为 `oxfmt` 缺失假红，真实漂移 0）；E2E 42 例 37 通过/5 失败、Playwright 23/24、operation 覆盖 3.97%，F1/F2 为 P1；MySQL 方言、回滚/RLS、备份恢复、全量前端与扫描器仍未执行。不能给出“通过”或“有条件通过”，也不宣称 80% 覆盖已达成。须由测试负责人依据 TST-001 出口准则复核；自动化结果、真实环境验收与责任人签署三者独立，本报告不替代验收或风险接受。
