---
doc_id: GL-IAM-SEC-002
title: 信息安全审计
version: 1.1.0
status: draft
owner: 安全负责人
approver: null
baseline: e62079af
upstream:
- GL-IAM-SEC-000
downstream: []
related:
- docs/security/README.md
- docs/architecture/security-architecture.md
- docs/architecture/threat-model.md
- scripts/check-credential-masking.py
- scripts/check-permission-keys.py
- scripts/check-rls.sh
- scripts/check-provider-fields.py
- scripts/check-deprecated-permissions.py
- contracts/registries/permissions.yaml
- contracts/registries/open-items.yaml
classification: internal
---

# 信息安全审计

| 版本 | 日期 | 编制/修改角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.0.0 | 2026-12-19 | 安全负责人 | 建立信息安全审计的范围、证据入口与结论登记结构 | 待评审 |
| 1.1.0 | 2026-12-20 | 安全负责人（文档工程师代笔） | 按冻结基线 `F=e62079af` 执行脱敏、权限键、RLS 与目标测试审计，登记真实环境缺口 | 待评审 |

## 1. 范围与判据

对象：凭据与敏感字段的存储与传输、细粒度权限、认证与会话、租户隔离。判据见 [安全审计导航](../README.md) 第 2 节 SEC-002 行：无明文凭据落库；越权路径全部拒绝；会话撤销可验证。

## 2. 执行记录

执行环境：Linux、Go 1.27.5、Python 3；无 PostgreSQL/MySQL/Redis DSN、无真实 IdP/WebAuthn 认证器、无前端依赖。执行对象为 `docs/b0-security-final-review` 分支，代码树等于 `F=e62079af`。

| 检查项 | 命令 | 结果 | 等级 |
|---|---|---|---|
| 凭据脱敏 | `python3 scripts/check-credential-masking.py` | PASS：读接口凭据均 `XxxSet` + `XxxMasked` 或登记例外；30 个 allowlist 命中、19 条登记例外 | L3 |
| 权限键一致性 | `python3 scripts/check-permission-keys.py` | PASS：268 处权限声明可解析、未登记 key 0；26 个 mirror 前缀由基线覆盖，47 条基线条目，19 处不可判定 | L3 |
| 租户隔离（结构） | `bash scripts/check-rls.sh` | PASS：RLS 强制隔离检查全部通过，生成 SQL 含 41 条对 `guliangiam_app` 的 GRANT | L3 |
| 安全就绪度 | `python3 scripts/check-security-readiness.py` | PASS：已实现项均有验收锚点，无未登记状态 | L3 |
| Provider 权限键 | `python3 scripts/check-provider-fields.py`、`check-deprecated-permissions.py` | PASS：7 分区/16 类别；3 个 deprecated 键的 `replaced_by`/`kind_scope` 与 PEP 表一致 | L3 |
| 会话/认证目标测试 | `go test ./internal/domain/sessions ./internal/app/auth ./internal/transport/http/api/v1/auth ./internal/app/providers -count=1` | 全部 `ok` | L4 |
| 真实租户矩阵 | 真实 PG/MySQL 双租户 HTTP 读写与拒绝路径 | NOT_RUN：无 DSN/实例 | L5 缺失 |
| 会话撤销传播 | 双实例 Redis/DB 撤销、旧 Cookie/refresh 失效 | NOT_RUN：无 Redis/多实例环境 | L5 缺失 |
| 真实 IdP/WebAuthn | 外部 IdP、WebAuthn 认证器互操作 | NOT_RUN：无外部依赖 | L5/L6 缺失 |

## 3. 发现与整改

| 编号 | 等级 | 定位 | 复现 | 影响 | 整改/复验 | 关联 |
|---|---|---|---|---|---|---|
| F-SEC-002-01 | P1 | 真实数据库/Redis/IdP 环境 | 上述 NOT_RUN 项无 DSN 或外部依赖 | “越权路径全部拒绝”“会话撤销可验证”只能到 L3/L4，无法满足 SEC-002 判据 | 在隔离 PG/MySQL 与双实例 Redis 环境执行双租户/撤销矩阵，并接真实 IdP/WebAuthn；附命令、库名、退出码 | OPEN-API-102/105/108 |
| F-SEC-002-02 | P2 | `scripts/check-permission-keys.py` 的 mirror 前缀清单 | 门禁输出 26 个 mirror 未登记前缀（如 `agent`、`payment`、`token`、`user`） | 权限键镜像依赖基线覆盖，新增页面/路由可能绕过注册表词表；当前 PASS 不代表词表完整 | 逐项登记到 `permissions.yaml` 或明确 mirror 基线归属；复验未登记前缀为 0 | 权限注册表 |
| F-SEC-002-03 | P2 | `check-permission-keys.py` 的 19 处不可判定 | `ResourceFormPage.tsx` 的 `submitPermission.resource/permission` 等动态键 | 静态门禁无法判定实际提交的权限键，存在声明与运行期不一致风险 | 为动态组件补类型化/枚举约束或运行时断言；复验不可判定清单下降并留证 | 权限注册表 |
| F-SEC-002-04 | P2 | 会话撤销与权限缓存 | 目标测试仅覆盖单进程/仓储分支 | 多实例下旧 Cookie、refresh、权限缓存失效时序未证明 | 双实例 Redis/DB 撤销矩阵 + 旧 Cookie/refresh 401 断言；附真实 HTTP 证据 | OPEN-API-102/110 |

## 4. 结论

**不通过（当前证据范围）。** 脱敏、权限键、RLS 结构、安全就绪度与认证目标测试通过，未发现明文凭据落库或静态越权声明；但真实 PG/MySQL 双租户矩阵、双实例会话撤销、真实 IdP/WebAuthn 均未执行，无法满足“越权路径全部拒绝、会话撤销可验证”的判据。该结论是**运行期证据缺口**，不是已确认越权漏洞。

## 5. 未验证边界

- 真实 PostgreSQL/MySQL RLS、跨租户 HTTP、MySQL 无 RLS 的显式 organization 过滤未执行。
- Redis 多实例、会话缓存、refresh family、权限投影失效时序未执行。
- 外部 IdP、SAML/CAS/SCIM/LDAP、WebAuthn/Passkey 真实互操作未执行。
- 19 条凭据脱敏登记例外仅通过门禁白名单，未逐条做语义复核；不能把“allowlist 通过”写成“无泄露”。

## 6. 复审条件

补齐隔离数据库、双实例 Redis、真实 IdP/WebAuthn 与 19 条脱敏例外逐条复核后复审；权限键 mirror 前缀或 `kind_scope` 语义变化时同步复审。任何新增读接口凭据字段都必须先补 `XxxSet`/`XxxMasked` 与门禁证据。
