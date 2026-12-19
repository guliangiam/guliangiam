---
doc_id: GL-IAM-SEC-002
title: 信息安全审计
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
- docs/architecture/security-architecture.md
- docs/architecture/threat-model.md
- scripts/check-credential-masking.py
- scripts/check-permission-keys.py
- scripts/check-rls.sh
- contracts/registries/permissions.yaml
classification: internal
---

# 信息安全审计

| 版本 | 日期 | 编制/修改角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.0.0 | 2026-12-19 | 安全负责人 | 建立信息安全审计的范围、证据入口与结论登记结构 | 待评审 |

## 1. 范围与判据

对象：凭据与敏感字段的存储与传输、细粒度权限、认证与会话、租户隔离。判据见 [安全审计导航](../README.md) 第 2 节 SEC-002 行：无明文凭据落库；越权路径全部拒绝；会话撤销可验证。

## 2. 方法与证据入口

| 证据 | 命令或位置 | 等级 |
|---|---|---|
| 凭据脱敏 | `python3 scripts/check-credential-masking.py` | L3 |
| 权限键一致性 | `python3 scripts/check-permission-keys.py` | L3 |
| 租户隔离 | `bash scripts/check-rls.sh` | L3 |
| 会话与令牌 | 会话状态机、令牌绑定相关用例 | L4 |
| 信任边界 | [安全架构](../../architecture/security-architecture.md) 与 [威胁模型](../../architecture/threat-model.md) | L1–L2 |

## 3. 当前结论

**待审计。** 本报告尚未执行审计，不列发现、不给结论。执行时先复评威胁模型的新增攻击面，再按信任边界逐条取证。

## 4. 发现与整改

发现登记字段：编号、等级、定位、复现命令、影响、整改动作、复验方式、转 OPEN 编号（如适用）。越权与凭据类发现不得以"内部系统"为由降低等级。

## 5. 未验证边界

真实 IdP、WebAuthn 认证器互操作与外部渠道凭据不可得时，相关结论保持"未验证"；不得用单元测试替代真实环境验证。
