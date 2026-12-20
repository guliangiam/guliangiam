---
doc_id: GL-IAM-SEC-004
title: 数据安全审计
version: 1.4.0
status: draft
owner: 安全负责人
approver: null
baseline: e62079af
upstream:
- GL-IAM-SEC-000
downstream: []
related:
- docs/security/README.md
- docs/requirements/data.md
- docs/architecture/threat-model.md
- scripts/check-encrypted-columns.py
- scripts/check-lifecycle-coverage.py
- scripts/check-credential-masking.py
- contracts/registries/lifecycle.yaml
- contracts/registries/open-items.yaml
classification: internal
---

# 数据安全审计

| 版本 | 日期 | 编制/修改角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.0.0 | 2026-12-19 | 安全负责人 | 建立数据安全审计的范围、证据入口与结论登记结构 | 待评审 |
| 1.1.0 | 2026-12-20 | 安全负责人（文档工程师代笔） | 按冻结基线 `F=e62079af` 执行加密列、生命周期与脱敏审计，登记 DSAR/备份/默认策略缺口 | 待评审 |
| 1.2.0 | 2026-12-20 | 安全负责人（文档工程师代笔） | 补入 E2E F3：应用关闭注册仍创建账号/数据，登记数据安全交叉发现 | 待评审 |
| 1.3.0 | 2026-12-20 | 安全负责人（文档工程师代笔） | F3 已在 `5146e76b` 修复（应用 `enableSignup=false` 返回 403），待 E2E 复验；DSAR/备份仍不通过 | 待评审 |
| 1.4.0 | 2026-12-20 | 安全负责人（文档工程师代笔） | E2E 复跑 42/42，F3 关闭；DSAR/备份/默认策略仍未验证，结论不通过 | 待评审 |

## 1. 范围与判据

对象：数据采集、存储、传输、销毁、保留策略与合规。判据见 [安全审计导航](../README.md) 第 2 节 SEC-004 行：每个 PII 字段有密级与保留期；删除请求链路可执行可审计。

## 2. 执行记录

执行环境：Linux、Python 3；无 PostgreSQL/MySQL、无对象存储、无备份恢复环境。执行对象为 `docs/b0-security-final-review` 分支，代码树等于 `F=e62079af`。

| 检查项 | 命令 | 结果 | 等级 |
|---|---|---|---|
| 加密列 | `python3 scripts/check-encrypted-columns.py` | PASS：33 个默认条目、5 个 provider 回填、2 个 sealed payload、8 个 PII sealed 映射、33 个 mapper 包，Schema 列可解析 | L3 |
| 生命周期覆盖 | `python3 scripts/check-lifecycle-coverage.py` | PASS：Schema 165 表 / 命中类别 62 表全部覆盖 / 其余 103 表按 `default_policy` / 策略组 2 个 | L3 |
| 凭据脱敏 | `python3 scripts/check-credential-masking.py` | PASS：读接口凭据均掩码或登记例外；30 个 allowlist 命中、19 条例外 | L3 |
| 字段分级 | `contracts/schema/*.yaml`、`docs/requirements/data.md` | 结构声明存在；未逐字段人工复核密级与保留期 | L2 |
| E2E 注册数据面 | 复跑 `rerun-5146e76b`：`enableSignup=false` 注册 403 | 通过；F3 关闭 | L5 |
| DSAR 删除/导出 | 删除请求链路、导出清单与审计 | NOT_RUN：无数据库/E2E | L5 缺失 |
| 备份加密/PITR | 备份加密、恢复演练、跨区域复制 | NOT_RUN：无对象存储/部署环境 | L5 缺失 |

## 3. 发现与整改

| 编号 | 等级 | 定位 | 复现 | 影响 | 整改/复验 | 关联 |
|---|---|---|---|---|---|---|
| F-SEC-004-01 | P1 | DSAR 删除/导出链路 | 无数据库与 E2E，未执行删除请求 | 无法证明“删除请求链路可执行可审计”；软删除、级联、审计留存与导出清单未验证 | 在隔离 PG/MySQL 执行删除/导出闭环：请求、审批、级联/匿名化、审计记录、对象存储清理；附真实 HTTP 与 DB 证据 | AC-DATA-001/003 |
| F-SEC-004-02 | P1 | 备份加密、PITR、跨区域 | 无备份环境，未执行恢复 | 备份被解密/篡改、恢复不可用与跨区域保留无法验证 | 按 `docs/operations/backup-and-dr.md` 执行加密备份、恢复演练、PITR 与跨区域副本核对；附命令与恢复点 | OPEN-API-39；OPS-003 |
| F-SEC-004-03 | P2 | `contracts/registries/lifecycle.yaml` 的 `default_policy` | `check-lifecycle-coverage.py` 显示 103 表按默认策略 | 默认策略不等于逐字段密级/保留期；PII 可能藏在未分类表 | 对 103 表做字段级抽查，登记例外或补类别；复验不以“表级默认”替代字段级结论 | 生命周期注册表 |
| F-SEC-004-04 | P2 | 19 条凭据脱敏登记例外 | `check-credential-masking.py` 的 allowlist | 例外可能覆盖真实敏感字段，门禁通过不等于无泄露 | 逐条例外复核理由与读路径，能掩码的移出 allowlist；复验例外数量与理由 | 凭据脱敏 |
| F-SEC-004-05 | P2 | 应用注册开关（E2E F3） | `POST /api/v1/auth/signup` 在 `enableSignup=false` 时仍 201 | 关闭注册的组织/应用仍可能写入新账号与个人资料，形成非预期 PII 采集 | 已在 `5146e76b` 服务端强制应用级 `enableSignup`（403，邀请码例外）；E2E 复跑 42/42 | SEC-003 F3；AC-AUTH-007；**已关闭** |

## 4. 结论

**不通过（数据权利/灾备未验证）。** 加密列、生命周期覆盖与凭据脱敏的静态/结构门禁通过；E2E 复跑 42/42，F3 应用级注册开关已关闭。但 DSAR 删除/导出、备份加密/PITR、跨区域保留仍未执行，103 表依赖默认策略、19 条脱敏例外未逐条复核，无法满足“每个 PII 字段有密级与保留期、删除链路可执行可审计”的判据。

## 5. 未验证边界

- 真实 PostgreSQL/MySQL 的字段级分类、保留期执行、删除级联与审计留存未验证。
- 对象存储、备份加密、恢复演练、PITR、跨区域复制未验证。
- 导出清单、DSAR 审批与数据主体请求的真实流程未执行。
- 103 表默认策略与 19 条脱敏例外只做了门禁层核对，未做逐字段语义审计。

## 6. 复审条件

补齐 DSAR/备份恢复真实环境证据、103 表字段级抽查与 19 条脱敏例外复核后复审。新增 PII/加密列、删除策略、保留期或跨区域复制变化时同步复审；不得用表级默认策略替代字段级结论。
