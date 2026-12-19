---
doc_id: GL-IAM-SEC-004
title: 数据安全审计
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
- docs/requirements/data.md
- scripts/check-encrypted-columns.py
- scripts/check-lifecycle-coverage.py
- scripts/check-credential-masking.py
- contracts/registries/lifecycle.yaml
classification: internal
---

# 数据安全审计

| 版本 | 日期 | 编制/修改角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.0.0 | 2026-12-19 | 安全负责人 | 建立数据安全审计的范围、证据入口与结论登记结构 | 待评审 |

## 1. 范围与判据

对象：数据采集、存储、传输、销毁、保留策略与合规。判据见 [安全审计导航](../README.md) 第 2 节 SEC-004 行：每个 PII 字段有密级与保留期；删除请求链路可执行可审计。

## 2. 方法与证据入口

| 证据 | 命令或位置 | 等级 |
|---|---|---|
| 加密列 | `python3 scripts/check-encrypted-columns.py` | L3 |
| 生命周期覆盖 | `python3 scripts/check-lifecycle-coverage.py` | L3 |
| 凭据脱敏 | `python3 scripts/check-credential-masking.py` | L3 |
| 字段分级 | `contracts/schema/*.yaml` 与数据需求 | L2 |
| 删除与导出链路 | DSAR 流程用例 | L4 |

## 3. 当前结论

**待审计。** 本报告尚未执行审计，不列发现、不给结论。执行时以字段为单位核对密级、保留期与销毁路径，不接受"整表统一策略"的笼统结论。

## 4. 发现与整改

发现登记字段：编号、等级、定位、复现命令、影响、整改动作、复验方式、转 OPEN 编号（如适用）。无保留期的 PII 字段按高危处理。

## 5. 未验证边界

备份加密与跨区域复制需真实部署环境才能取证；无环境时相关结论保持"未验证"。
