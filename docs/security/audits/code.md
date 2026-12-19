---
doc_id: GL-IAM-SEC-001
title: 代码安全审计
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
- docs/architecture/security-architecture.md
- docs/architecture/threat-model.md
- tests/security/gosec-scan.sh
- scripts/check-api-params.py
- scripts/check-layers.sh
- scripts/check-dynamic-sql-allowlist.py
- contracts/security/sql-injection-registry.json
- contracts/registries/open-items.yaml
classification: internal
---

# 代码安全审计

| 版本 | 日期 | 编制/修改角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.0.0 | 2026-12-19 | 安全负责人 | 建立代码安全审计的范围、证据入口与结论登记结构 | 待评审 |
| 1.1.0 | 2026-12-20 | 安全负责人（文档工程师代笔） | 按冻结基线 `F=e62079af` 执行静态/结构/目标测试审计，登记扫描器缺失与 SQL 残留发现 | 待评审 |
| 1.2.0 | 2026-12-20 | 安全负责人（文档工程师代笔） | 补入修复 HEAD `5146e76b`：`gosec` 265 条均为既有基线、无新增；govulncheck/trivy/-race 仍未执行 | 待评审 |

## 1. 范围与判据

对象：后端 Go 代码、前端 TypeScript 代码、依赖供应链与动态 SQL 构造路径。判据见 [安全审计导航](../README.md) 第 2 节 SEC-001 行：高危 0；中危 0 或全部有处置记录；入参边界在 transport 层全覆盖。

不含：外部渠道（支付、短信、邮件、IdP）真实凭据联调，以及国家网络身份认证（NCI）规划态能力。证据等级沿用 L1 静态阅读、L2 契约/注册表、L3 自动化门禁、L4 单元/集成测试、L5 真实环境联调、L6 生产类环境。

## 2. 执行记录

执行环境：Linux、Go 1.27.5、Python 3、Node 22；无 `gosec`/`govulncheck`/`trivy`/`semgrep`，`web/node_modules` 缺失。执行对象为 `docs/b0-security-final-review` 分支，代码树等于 `F=e62079af`；本报告不把历史报告或工作树混合结果当作本轮证据。

| 检查项 | 命令 | 结果 | 等级 |
|---|---|---|---|
| Go 构建 | `go build ./...` | 退出 0 | L3 |
| 错误写入器 | `python3 scripts/check-errors.py` | PASS：无手写错误体、无缺状态错误类型 | L3 |
| 入参边界 | `python3 scripts/check-api-params.py` | PASS：30 个前端参数均被 108 个 handler 参数接受；分页/排序/过滤白名单一致 | L3 |
| 分层与 SQL 位置 | `bash scripts/check-layers.sh`、`python3 scripts/check-sql-location.py` | PASS：0 违规；SQL 仅存在 infra/platform 豁免点 | L3 |
| 模块边界 | `bash scripts/check-module-boundaries.sh --strict` | PASS：基线违规 0 | L3 |
| 动态 SQL 允许清单 | `python3 scripts/check-dynamic-sql-allowlist.py` | PASS：2 个残留点均已登记，未登记 0、过期 0 | L3 |
| 目标测试 | `go test ./internal/platform/errors ./internal/transport/http/route ./internal/transport/http/presenter ./internal/domain/sessions ./internal/app/providers ./internal/transport/http/api/v1/auth ./internal/infra/postgres/querykit ./internal/app/auth ./internal/app/users ./internal/app/applications -count=1` | 全部 `ok` | L4 |
| 静态扫描 | `bash tests/security/gosec-scan.sh` | PASS（`5146e76b`）：265 条均为既有 G115 等基线，新代码无新增 | L3 |
| 依赖漏洞 | `govulncheck ./...` | NOT_RUN：工具链语言版本不兼容 | L3 缺失 |
| 镜像扫描 | `trivy fs .` | NOT_RUN：环境无 `trivy` | L3 缺失 |
| 前端依赖审计 | `pnpm audit --audit-level=high` | PASS：0 漏洞 | L3 |

## 3. 发现与整改

| 编号 | 等级 | 定位 | 复现 | 影响 | 整改/复验 | 关联 |
|---|---|---|---|---|---|---|
| F-SEC-001-01 | P1 | 审计环境/CI 工具链 | `govulncheck` 语言版本不兼容；`trivy` 缺失；`-race` 无 C 编译器 | 仍无法证明依赖/镜像高危为 0，SEC-001 判据不能闭合 | `gosec` 已补跑（无新增）且 `pnpm audit` 0 漏洞；在兼容环境补跑 govulncheck/trivy/-race 并附报告；复验前不宣称通过 | SEC-001 判据；部分缓解 |
| F-SEC-001-02 | P2 | `internal/infra/dialect/postgres.go:65`、`internal/infra/dialect/mysql.go:76` | `python3 scripts/check-dynamic-sql-allowlist.py` 的 `residual_dynamic_sql` | upsert 子句生成器直接插值列名；当前入参为编译期列名列表，但 DSL 自身无运行时守卫 | 为 `QuoteIdentifier` 增加运行时白名单/格式校验，或把列名类型化为受校验值；复验 allowlist 条目可删除 | DBP-16（DBD-006） |
| F-SEC-001-03 | P2 | `internal/infra/mysql/**` 镜像仓储 | `check-dynamic-sql-allowlist.py` 与 DBD-006 DBP-15 | 多数 MySQL 包仍手写 SQL，未接入 `internal/infra/mysql/querykit`；谓词与占位符漂移会扩大注入/契约风险 | 按包迁移到共享语句模型并补真实 MySQL 回归；复验以 allowlist 仅剩 dialect 2 处为准 | DBP-15（DBD-006） |

## 4. 结论

**不通过（复验前）。** Go 构建、目标测试、入参边界、分层、SQL 位置、动态 SQL 门禁与 `gosec`（无新增）通过，`pnpm audit` 0 漏洞；但 `govulncheck`、`trivy` 与 `-race` 未执行，无法满足“高危 0、中危 0 或全部有处置记录”的完整判据。该结论是**证据不完整**，不是已确认存在高危漏洞。

## 5. 未验证边界

- gosec/govulncheck/trivy/pnpm audit 未运行；依赖供应链的已知漏洞状态未知。
- 未执行全量 `go test ./...`，仅执行安全相关目标包；未执行 `go vet ./...`。
- 未运行真实 PostgreSQL/MySQL、Redis、E2E 或外部渠道联调；运行期注入与越权只能到 L3/L4。
- 前端测试与构建未执行：`web/node_modules` 缺失，且本环境未安装依赖。

## 6. 复审条件

补齐上述扫描器与依赖审计、真实数据库/E2E 证据后复审；`DBP-15/16` 关闭或 allowlist 条目变化时同步复审。任何新增动态 SQL、放开标识符入口或引入新依赖，均须在本报告追加证据后再给出通过结论。
