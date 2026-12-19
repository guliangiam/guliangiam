---
doc_id: GL-IAM-SEC-001
title: 代码安全审计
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
- docs/architecture/security-architecture.md
- tests/security/gosec-scan.sh
- scripts/check-api-params.py
- scripts/check-layers.sh
- contracts/registries/open-items.yaml
classification: internal
---

# 代码安全审计

| 版本 | 日期 | 编制/修改角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.0.0 | 2026-12-19 | 安全负责人 | 建立代码安全审计的范围、证据入口与结论登记结构 | 待评审 |

## 1. 范围与判据

对象：后端 Go 代码、前端 TypeScript 代码、依赖供应链与动态 SQL 构造路径。判据见 [安全审计导航](../README.md) 第 2 节 SEC-001 行：高危 0；中危 0 或全部有处置记录；入参边界在 transport 层全覆盖。

不含：外部渠道（支付、短信、邮件、IdP）真实凭据联调，以及国家网络身份认证（NCI）规划态能力。

## 2. 方法与证据入口

| 证据 | 命令或位置 | 等级 |
|---|---|---|
| 静态扫描 | `bash tests/security/gosec-scan.sh` | L3 |
| 依赖审计 | CI `frontend` 作业的 `pnpm audit --audit-level=high` | L3 |
| 入参边界 | `python3 scripts/check-api-params.py` | L3 |
| 分层与 SQL 位置 | `bash scripts/check-layers.sh` | L3 |
| 人工抽检 | 认证、授权、协议、Provider 四条链路的拒绝路径 | L1–L2 |

## 3. 当前结论

**待审计。** 本报告尚未执行审计，不列发现、不给结论。执行时按"清单驱动 + 抽样取证 + 复现脚本"组织，每条发现标注文件、路由或表，并附可重跑命令。

## 4. 发现与整改

发现登记字段：编号、等级、定位、复现命令、影响、整改动作、复验方式、转 OPEN 编号（如适用）。高危与中危必须整改或有批准的风险接受记录；接受记录写明接受人、期限与复验条件。

## 5. 未验证边界

无 PostgreSQL/Docker 环境时，涉及运行期行为的注入与越权结论只能到 L3；外部渠道相关项保持"未验证"。
