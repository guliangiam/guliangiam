---
doc_id: GL-IAM-SEC-003
title: 功能安全审计
version: 1.0.0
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
- docs/operations/rollback.md
- scripts/check-errors.py
- scripts/check-error-semantics.py
- scripts/dev/check-rollback-independence.sh
classification: internal
---

# 功能安全审计

| 版本 | 日期 | 编制/修改角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.0.0 | 2026-12-19 | 安全负责人 | 建立功能安全审计的范围、证据入口与结论登记结构 | 待评审 |

## 1. 范围与判据

对象：异常处理与错误响应契约、降级与熔断、故障恢复、迁移回滚、边界兼容。判据见 [安全审计导航](../README.md) 第 2 节 SEC-003 行：每类异常有确定响应；降级有开关与告警；故障恢复有演练记录。

## 2. 方法与证据入口

| 证据 | 命令或位置 | 等级 |
|---|---|---|
| 错误契约 | `python3 scripts/check-errors.py` | L3 |
| 错误语义 | `python3 scripts/check-error-semantics.py` | L3 |
| 回滚配对 | `bash scripts/dev/check-rollback-independence.sh` | L3 |
| 迁移与回滚 | `bash scripts/check-migrations.sh`、[回滚方案](../../operations/rollback.md) | L3 |
| 故障演练 | 备份恢复与回滚演练记录 | L5 |

## 3. 当前结论

**待审计。** 本报告尚未执行审计，不列发现、不给结论。执行时重点覆盖统一写入路径引入后的双写窗口与回退开关。

## 4. 发现与整改

发现登记字段：编号、等级、定位、复现命令、影响、整改动作、复验方式、转 OPEN 编号（如适用）。降级缺失与迁移不可回退按高危处理。

## 5. 未验证边界

无 PostgreSQL/Docker 时，迁移重放、锁等待与真实回滚演练不可执行，相关结论保持"未验证"，不得以静态检查替代。
