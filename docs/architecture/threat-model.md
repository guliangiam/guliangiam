---
doc_id: GL-IAM-ARC-006
title: 威胁模型、STRIDE 分析与残余风险
version: 1.19.2
status: draft
owner: 安全负责人
approver: null
baseline: e62079af
upstream:
- GL-IAM-ARC-001
downstream:
- GL-IAM-DES-001
- GL-IAM-DES-017
- GL-IAM-SEC-000
related:
- docs/architecture/security-architecture.md
- docs/architecture/data-flow-and-integration.md
- docs/acceptance-criteria.md
- contracts/registries/open-items.yaml
- contracts/registries/security-readiness.yaml
- internal/platform/ssrf/ssrf.go
- internal/platform/scopeauthorizer/allow_if_scoped.go
- docs/adr/ADR-016-rls-tenant-isolation.md
- docs/adr/ADR-031-region-residency-sm-crypto-audit-chain.md
- docs/adr/ADR-041-querykit-persistence-abstraction.md
- docs/adr/ADR-042-error-code-single-source.md
- docs/adr/ADR-043-provider-fields-permission-keys.md
- docs/adr/ADR-044-branding-sanitization-scope.md
- contracts/security/sql-injection-registry.json
- contracts/registries/errors.yaml
- contracts/registries/provider-fields.yaml
- web/src/shared/lib/dom-purify.ts
- web/src/app/theme/contrast.ts
- scripts/check-dynamic-sql-allowlist.py
- scripts/check-errors.py
- scripts/check-provider-fields.py
classification: internal
---

# 威胁模型、STRIDE 分析与残余风险

| 版本 | 日期 | 编制/修改角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.19.2 | 2026-12-24 | 文档工程师 | 按 J-05 将仓内不可解析的外部 handoff SHA `8df1442` 标注为外部工作区证据，并映射到仓内可解析提交 `bcceaaa7`/`cadcdca8`；不把外部 SHA 伪装成本仓提交 | 待评审（07c 仅授权整改，非批准） |
| 1.0.0 | 2026-12-13 | 架构负责人、安全负责人 | 建立核心 DFD、十一类重点威胁与 AC/OPEN 映射 | 待评审 |
| 1.0.1 | 2026-12-19 | 文档工程师 | 补入 SEC-000 下游引用，使审计子报告可回指威胁模型 | 待评审 |
| 1.1.0 | 2026-12-20 | 文档工程师 | 增量覆盖 querykit 动态构造、错误元数据、Provider SSRF/EoP、Branding 存储型 XSS 与供应链；DFD 增 querykit、错误信封、品牌投影与供应链边界；新增审计回填与复评记录 | 待评审 |
| 1.2.0 | 2026-12-20 | 文档工程师 | 回填 SEC-001–004 在 `F=e62079af` 的四份审计发现编号与结论，更新威胁行残余风险 | 待评审 |
| 1.3.0 | 2026-12-20 | 文档工程师 | 回填 E2E 首轮 F1–F5 与 3.97% operation 覆盖缺口到威胁行 | 待评审 |
| 1.4.0 | 2026-12-20 | 文档工程师 | 回填修复 HEAD `5146e76b`：F1–F5/11 处 422/生成物已修，标注“已修复待复验”，结论仍不通过 | 待评审 |
| 1.5.0 | 2026-12-20 | 文档工程师 | E2E 复跑 42/42、F1 DB 复验 PASS，F1–F5 关闭；新增 F6（Enforcer 策略写入错位）与 F1 残留 | 待评审 |
| 1.6.0 | 2026-12-20 | 文档工程师 | 回填 `48579fea`：F6 改为已修复待 E2E/DB 复验，F1 残留关闭；新增 `OPEN-API-126` 历史脏 `p` 行清理项；结论仍不通过 | 待评审 |
| 1.7.0 | 2026-12-20 | 文档工程师 | 回填 `48579fea` E2E 43/43、Playwright 24/24：F6 关闭（落库列位正确、同 kind 200/跨 kind 403）；`OPEN-API-126` 仍待 DB 数据清理；覆盖 4.23%；结论仍不通过 | 待评审 |
| 1.8.0 | 2026-12-20 | 文档工程师 | 回填 F6 DB 双层 PASS（旧版 `p\|p\|f6probe\|users\|read`→false，新版 `p\|f6probe\|built-in\|users\|read`→true）与 `OPEN-API-126` ①–④ 真实库执行结果；④ 缺脚本、`shifted_ptype` 无指标，保持 open；结论仍不通过 | 待评审 |
| 1.9.0 | 2026-12-20 | 文档工程师 | `OPEN-API-126` ④ 脚本 `check-casbin-misaligned-policies.py` 已交付（只读默认、`--repair` 三重约束、`--restore-from`、库名守卫；15 单测 + 真实 PG），待全栈合并；证据按 A+B（干净库 `misaligned_rows=0` + 再造错位行 transcript），g 行用 `pType:"g"`；结论仍不通过 | 待评审 |
| 1.10.0 | 2026-12-20 | 文档工程师 | `e7333a0a` 合入 ④ 脚本（17 单测、CI/`verify-docs`/Makefile 接线）与 `shifted_ptype` 指标 PG/MySQL，g 行 `pType:"g"`；缺口收窄为各部署环境只读核查归档；结论仍不通过 | 待评审 |
| 1.11.0 | 2026-12-20 | 文档工程师 | `OPEN-API-126` 按 A+B+C+D 在 `e7333a0a` 闭环并置 `closed: true`，DBD-006 新增 DBP-17；EoP 行与回填表改“已关闭”，结论仍不通过（备份恢复/Redis/多方言/扫描/覆盖） | 待评审 |
| 1.12.0 | 2026-12-20 | 文档工程师 | `e7333a0a` 复跑 HTTP E2E 44/44、Playwright 24/24（F6 PASS）；新增 OBS-METRICS-01（`shifted_ptype` 单次 reload +2 疑似双计）与 `METRICS_SCRAPE_TOKEN` 开发 fail-open；结论仍不通过 | 待评审 |
| 1.13.0 | 2026-12-20 | 文档工程师 | `9a88fe18` 修复 OBS-METRICS-01 根因（冷缓存 `NewEnforcer` 加载 + 显式 `LoadPolicy` 双加载，新增 `reload_single_load_test.go`），状态改已修复待 metrics-01 复验；`release-plan.md` 1.0.2 规定生产未设 `METRICS_SCRAPE_TOKEN` 拒绝启动；结论仍不通过 | 待评审 |
| 1.14.0 | 2026-12-20 | 文档工程师 | `9a88fe18` 复跑 metrics-01 `before=0 → after=1`（+1 PASS），OBS-METRICS-01 关闭；覆盖 32/780 = 4.10%（旧库缺 `POST /auth/password/change`，全新库预期 33/780 = 4.23%）；结论仍不通过 | 待评审 |
| 1.15.0 | 2026-12-20 | 文档工程师 | 60% 档位扫描触达 539/780 = 69.1%（2xx 225/28.8%、仅 4xx 301、仅 5xx 13）；登记 F7 P1（`GET /api/v1/privacy/consents` 500）与 F8 P2（12 个不存在 UUID 返回 500 应 404），待修复复验；首版夹具误删种子已重建（非产品缺陷）；结论仍不通过 | 待评审 |
| 1.16.0 | 2026-12-20 | 文档工程师 | 按测试工程师最新基线：HTTP E2E 46 例（44 通过 / 2 失败）；覆盖 538/780 = 68.97%（2xx 224、仅 4xx 301、仅 5xx 13）；F7 `privacy/consents` 500；F8 为 11×500 + 1×400（`actions/{id}/versions` 400/404 契约待统一）；修复后判据 46/46；结论仍不通过 | 待评审 |
| 1.17.0 | 2026-12-20 | 文档工程师 | 数据库收尾：备份恢复 PASS（166 表行数/md5/账本/授权指纹一致）；PG 23/23、MySQL 74 包 ok；Redis 探针 429（P2）与启动/运行期语义不一致（F2，待架构裁决）；根包 `internal/infra/postgres` 变量口径缺口；GaussDB/openGauss/KingbaseES 无实例未验证；结论仍不通过 | 待评审 |
| 1.18.0 | 2026-12-20 | 文档工程师 | 回填 ADR-019 1.1.0：Redis 故障时 `/healthz`/`/livez`/`/readyz` 状态码不变（`/metrics` 仍走 ops token，无 Token 401 属预期）、业务 fail-close 429、`/readyz` 200+degraded、启动不 fail-fast，新增 `RATE_LIMIT_REDIS_FAILURE_MODE`；断连演练/阈值校准 open；结论仍不通过 | 待评审 |
| 1.19.0 | 2026-12-20 | 架构负责人 | 增加通知渠道冒充、明文凭据与通知轰炸三类威胁映射 | 待评审 |
| 1.19.1 | 2026-12-21 | 架构负责人 | 合并 develop：front matter `downstream` 补 DES-017，闭合通知设计上下游互指；无正文语义变更 | 待评审 |

## 资产、对手与安全假设

| 资产 | 机密性/完整性/可用性重点 | 主要持有者 |
|---|---|---|
| 身份资料、组织树、成员关系 | 跨租户读取、组织策略绕过、批量导出与篡改 | IAM DB、缓存、搜索/导出文件 |
| 会话凭据、refresh token、授权码、DPoP/mTLS 材料 | 窃取、重放、固定、轮换竞态、跨实例撤销失效 | 浏览器、协议客户端、DB、Redis、日志 |
| 客户端 secret、Provider 配置、AI/支付密钥 | 回显、掩码绕过、跨租户读取、SSRF 与渠道冒用 | 管理 API、Provider 表、KMS/环境密钥 |
| 授权策略、ReBAC tuple、scope/operation ticket | 提权、旧权限残留、跨租户高风险操作、票据重放 | Casbin/ReBAC、ScopeAuthorizer、DB |
| 支付订单、退款、回调、对账与计量 | 金额篡改、重复扣款/退款、迟到状态覆盖、重复计量 | Commerce DB、渠道、Outbox、worker |
| AI API Key、配额、用量、提示词与模型响应 | 盗刷、跨租户用量泄露、上游密钥泄露、流式注入 | AI 数据面、Redis、用量表、上游 |
| 审计记录、哈希链、导出清单 | 删除/篡改、断链、伪造时间、拒绝路径无审计 | records、ChainWorker、WORM/导出目标 |
| 根密钥、KEK、签名 keyring、备份与快照 | 密钥泄露、离线解密、勒索篡改、恢复环境失控 | KMS/Vault、部署 Secret、备份存储 |
| 构建制品、依赖、IaC 与 CI 凭据 | 供应链投毒、恶意镜像、签名/SBOM 缺失、发布越权 | 源码、CI、Registry、发布系统 |

对手包括匿名互联网攻击者、已认证普通用户、被盗会话的持有者、恶意或被攻陷租户管理员、跨平台运维人员、外部 IdP/支付/模型供应商、能影响 DNS/网络的攻击者、内部运维与供应链攻击者。模型假设应用进程、数据库和 KMS 的最终控制权仍受组织信任；若三者同时被高权限攻陷，仅有 RLS 或应用审计不足以保证机密性。

## 数据流图与信任边界

```mermaid
flowchart LR
  U[浏览器/用户] -->|TLS/Cookie/CSRF| E1[入口与 HTTP PEP]
  CL[OAuth/SCIM/AI/Workload 客户端] -->|token/签名/API Key| E1
  E1 -->|可信 org + principal| APP[IAM/AI/Commerce 用例]
  E1 -->|错误信封/错误码| U
  E1 -->|错误信封/错误码| CL
  APP -->|语句模型/绑定参数| QK[querykit 语句装配]
  QK -->|白名单表列/占位符| DB[(PostgreSQL/MySQL)]
  APP -->|事务/租户 GUC/显式 org| DB
  APP -->|品牌投影/CSS/HTML/令牌| U
  APP -->|短状态/额度/nonce| Redis[(Redis)]
  APP -->|信封/签名/密钥| KMS[KMS/Vault/Keyring]
  DB -->|records + outbox| W[主进程/独立 Worker]
  W -->|签名事件/回调| EXT[Webhook/SCIM/SSF/IdP]
  APP -->|验签后的支付/模型/目录请求| OUT[外部渠道与上游]
  PAY[支付渠道回调] -->|签名/时间戳| E1
  IDP[外部 IdP/KDC/LDAP] -->|断言/票据/目录| E1
  APP -->|脱敏指标/日志/trace| OBS[监控与日志平台]
  DB -->|物理基备/WAL| BK[加密备份与对象存储]
  SCI[CI/依赖/镜像与制品] -->|构建产物/部署| E1

  subgraph TB1[边界 B1：客户端到入口]
    U
    CL
    E1
  end
  subgraph TB2[边界 B2：入口到应用与数据]
    APP
    QK
    DB
    Redis
    KMS
  end
  subgraph TB3[边界 B3：异步与外部网络]
    W
    OUT
    EXT
    PAY
    IDP
  end
  subgraph TB4[边界 B4：构建与供应链]
    SCI
  end
```

B1 的关键是不可信输入、会话与协议身份；B2 的关键是主体到可信租户、PEP 到 SQL、应用到密钥；B3 的关键是 DNS/重定向/私网出口、渠道签名、重放和至少一次投递；B4 的关键是依赖来源、制品摘要、镜像签名与 CI 凭据。备份与可观测平台还跨越 B2 到运维信任域。本版新增 querykit 装配节点、错误信封回流、品牌投影回流和供应链边界 B4；每条新路由、新 provider、新错误码、新品牌字段或新导出目标都应在图中增加节点并复评，而不是只做代码级检查。

## STRIDE 威胁与控制映射

下表的“残余风险”是架构评审初稿，不是已签署的正式风险接受。高优先级表示可能直接造成跨租户、资金、认证或审计完整性影响，需在上线前由安全负责人确认处置或正式接受。

| 威胁类别与场景 | 现有控制的事实基础 | 残余风险、验证缺口与映射 |
|---|---|---|
| **Spoofing：伪造租户、用户、客户端或 IdP 断言** | 可信 session/tenant scope；`TrustedOrganizationID`；OIDC/SAML/CAS/LDAP 各自校验；PG GUC；跨租户 ScopeAuthorizer | 请求 org 字段仍可能被错误用于解析；特殊登录入口、外部 issuer、Kerberos 未 ready 分支和 MySQL 矩阵需专项验证。AC-TENANT-001/002/003、AC-RLS-001/002；OPEN-API-102/105/107 |
| **Spoofing：会话/令牌被盗、固定或重放** | 随机 Cookie 凭据、DB 哈希、会话状态、refresh family、DPoP/mTLS、jti/nonce 共享存储 | 被盗会话在有效期内仍可执行未要求 AAL2 的敏感操作；remember-me 无设备绑定/recovered 降级；特殊协议 E2E 未齐。AC-AUTH-005、AC-AUTH-010、AC-AUTH-015；OPEN-API-90/102/108；SEC-002 F-SEC-002-04、SEC-003 F-SEC-003-05（F2 已关闭，E2E 44/46） |
| **Tampering：修改对象、组织树、策略或并发覆盖** | 资源级授权、租户谓词、revision/状态 CAS、组织树锁、祖先 lock、审计 | 部分通用 CRUD 无完整原子 CAS；组织移动/并发死锁矩阵未齐；Casbin 绑定提交后同步失败可残留旧权限。AC-DATA-001、AC-API-003、AC-TENANT-004；OPEN-API-103/107/110 |
| **Tampering / Injection：SQL 语句与标识符构造** | `querykit.Table/Column` 白名单、`Filter` 一次编译同时服务 SELECT/COUNT、值只走绑定参数、`platform/sqlguard` 复核 ORDER BY；`contracts/security/sql-injection-registry.json` 的 `residual_dynamic_sql` 仅登记 2 条 dialect upsert | PostgreSQL 产品仓储的 `fmt.Sprintf` SQL 构造点扫描为 0，但 MySQL 镜像多数包仍手写 SQL（DBP-15），dialect upsert 缺少运行时标识符守卫（DBP-16），真实库重放与执行计划未取证（DBP-12）。AC-API-006/007/011；DBP-15/16；SEC-001 F-SEC-001-02/03 |
| **Tampering：OAuth/SAML/CAS/SCIM 协议消息与回调** | PKCE S256、state/nonce、redirect 精确匹配、签名/时效/重放缓存、SCIM 权限与写路径 | 官方协议套件与真实厂商互操作未全部执行；`__Host-ars` 未实现；CAS 代理链语义不完整；DCR 不承载 mTLS 证书材料，控制台登记与协议客户端部署必须衔接。AC-OAUTH-001、AC-TOKEN-014/015、AC-API-009；OPEN-API-79/81/82 |
| **Repudiation：否认敏感操作或删除审计** | 业务事务内 records、request/trace/surface、拒绝与旁路审计、哈希链、导出清单 | 并非所有路径都证明嵌入审计；ChainWorker 不补写；审计外发/WORM 与跨区域保全需演练；MySQL 链需独立验证。AC-SEC-005、AC-CRYPTO-003；OPEN-API-105、ADR-031 Target；SEC-004 F-SEC-004-01 |
| **Information Disclosure：跨租户窄读、导出、日志或错误响应泄露** | RLS FORCE、显式 org、跨租户通常 404、响应脱敏、日志 sanitizer、缓存 key 租户化 | 原生 detailId、批量查询、缓存/指标标签、错误元数据与导出文件是高风险面；邮件大小写歧义可造成账号混淆。AC-TENANT-001/002、AC-SEC-005；OPEN-API-105/109；SEC-002 F-SEC-002-01、SEC-003 F-SEC-003-06（F3 已关闭，E2E 44/46）、SEC-004 F-SEC-004-05 |
| **Information Disclosure：错误码、错误元数据与协议错误体** | `contracts/registries/errors.yaml` 双命名空间、`route.WriteError`/协议 writer、`check-errors`/`check-error-response` 拒绝手写错误体、`check-registry-sync` 对齐 Go 常量 | 协议面 writer 按端点豁免，支付回调保留渠道文本体；`details` 中的字段值/资源标识仍可能携带内部信息，需按 SEC-002/SEC-003 逐项确认。AC-API-001/002；SEC-002 F-SEC-002-03、SEC-003 F-SEC-003-01（已关闭，门禁 0） |
| **Information Disclosure：Provider JWKS/Webhook/回调引发 SSRF 与云元数据访问** | `platform/ssrf` 阻断私网/元数据、检查每个解析地址与重定向、拨 numeric IP 防 rebinding；AC-SEC-003 | 公共包存在不代表所有出站适配器使用；allowlist 过宽、DNS 与代理环境、IPv6/转换地址、CAS/SCIM/JWKS 新路径需逐项攻击测试。AC-SEC-003；OPEN-API-75 |
| **Stored XSS / CSS 注入：租户品牌 HTML、CSS 与主题令牌** | 客户端 `sanitizeHtml`/`sanitizeHeadHtml`/`sanitizeCss` 的标签-属性-取值白名单与 CSSOM 重建、登录壳 selector 作用域、组织 token 白名单与对比度校正；CSP 默认 report-only | 自定义 CSS/HTML 仍以原文入库，净化只在渲染边界；CSP 未强制且 `style-src` 含 `unsafe-inline`；租户 CSS 对比度不受服务端约束；应用级主色列未落地（OPEN-FE-11），品牌上传对象存储矩阵未闭合（OPEN-API-114）。AC-TENANT-001/002；OPEN-FE-11/OPEN-API-114；SEC-002 F-SEC-002-01（浏览器 E2E 缺失） |
| **Denial of Service：登录、协议、AI、导出与大请求耗尽资源** | WAF/限流、请求体限制、server timeout、连接池、AI 配额、分页上限 | Redis 故障时多实例限流/验证码语义变化；昂贵 Argon2、深分页、AI 流式长连接、Outbox 毒消息和 worker 争用仍需容量/故障证据。AC-SEC-001、AC-AIGW-004；OPEN-API-76/89/106；SEC-003 F-SEC-003-03 |
| **Elevation of Privilege：Casbin/ReBAC/scope 配置错误或故障绕过** | nil/Enforce 错误 fail-close、ReBAC 覆盖 allow、Scope 校验、critical ticket、RLS 兜底 | Casbin 投影非事务一致；ReBAC 非完整 OpenFGA 且全量 tuple 求值；高风险 ticket 无产品内闭环；组织祖先策略可能被移动影响。AC-PERM-001/002、AC-TENANT-003；OPEN-API-94/107/110/126；SEC-002 F-SEC-002-04、SEC-003 F-SEC-003-04（F1 已关闭；E2E 44/46 + DB 复验 PASS）、F-SEC-003-09（F6 已关闭：E2E 44/46 + DB 双层——旧版 `p\|p\|f6probe\|users\|read`→`Enforce=false`，新版 `p\|f6probe\|built-in\|users\|read`→`Enforce=true`；`OPEN-API-126` 已关闭（A+B+C+D 真实库闭环、`closed: true`；DBD-006 DBP-17 双向回指） |
| **Elevation of Privilege / SSRF：Provider 配置、出站探测与权限键** | `provider-kinds.yaml` 的 `managed_via`、统一入口托管 kind 422、`provider-configs:*` 与旧键 `kind_scope` 的 fail-close 回退、`platform/ssrf` 运行时拦截 | `enableProxy` 仍可由 `providers:write` 开启；IDV endpoint 变更与历史凭据绑定、SMTP/厂商 SDK 调用链、真实内网靶场未完成（OPEN-API-119）；通知类统一创建仍受 OPEN-FE-09 约束。AC-SEC-003、AC-PERM-001/002；OPEN-API-75/119、OPEN-FE-09；SEC-002 F-SEC-002-01/02、SEC-003 F-SEC-003-07（F4 已关闭，E2E 44/46） |
| **金融篡改与重复副作用：支付回调、退款、Charge、对账** | 渠道验签、金额/订单校验、from-state CAS、幂等与审计、双人对账、渠道幂等键 | 真实渠道沙箱/错误路径未齐；双 worker、断连和未知提交结果未注入；at-least-once 可重复外部退款/通知。AC-PAY-001..010、AC-DATA-004；OPEN-API-71/103/105/106；SEC-003 F-SEC-003-03 |
| **AI 盗用与跨租户滥用：Key 泄露、路由绕过、额度竞态、上游注入** | AI Key 校验、租户/模型/路由/配额、用量记录、provider 密钥脱敏、独立数据面中间件 | 真实上游流式计量、Redis 故障、多实例额度、MCP/工具权限和提示词数据边界未完全验证；独立 AI 拓扑不存在。AC-AIGW-001..010，尤其 007/008/009/010；OPEN-API-70 |
| **Outbox/事件：伪造、重放、乱序、毒消息、租约接管** | 同事务事件、签名 webhook、租约、SKIP LOCKED、owner+revision fencing、死信 | 不保证恰好一次；handler 非幂等会重复副作用；独立 worker 注册不全；MySQL 断连/死锁/双实例 E2E 未完成。AC-OUTBOX-001/002/003；OPEN-API-106；SEC-003 F-SEC-003-03 |
| **密钥与备份：KMS 失效、密钥表误当运行真源、备份被解密/篡改** | 生产软件 KEK 闸门、AAD/版本、缺钥失败关闭、备份 AES-GCM 与 SHA-256、角色非超级检查 | BYOK/HYOK、轮换调度和真实 KMS 演练未完成；keys 表不参与签发；备份脚本不自动 PITR，恢复未复跑；备份与密钥若同域失陷会放大。AC-KEY-001..004、AC-DR-001；OPEN-API-39/96；SEC-004 F-SEC-004-02 |
| **供应链与运维：依赖/镜像/IaC 投毒、未授权发布或日志泄露** | CI 依赖审计、gosec/govulncheck、Trivy、SBOM、非 root 镜像、Ops token、注册表/契约门禁；B4 的构建产物进入部署前需保留摘要与签名证据 | 历史 release digest、签名验证与生产准入未核验；pnpm 版本存在不一致；可观测平台与 CI 备份的权限需独立审计。AC-SEC-006；部署侧发布 digest、签名和 CI/监控权限需另行验收；SEC-001 F-SEC-001-01、SEC-003 F-SEC-003-08（F5 已关闭，Playwright 24/24） |
| **Spoofing：第三方 IM 绑定的外部身份冒充** | 现有绑定仅做“本人声明”校验 | `[代码事实]` `UpsertChannelBinding` 无条件写 `verified=true`（`internal/app/usernotifications/preferences.go`），`verified` 不由验证结果决定，任一持有会话的用户可把任意 openid/UserID 绑到自身，导致通知投递到他人账号或他人无法接收。AC-NOTIF-007；DES-017 §10 |
| **Information Disclosure：通知凭据与收件人泄露** | `access_token` 已信封加密并纳入轮换；读取投影有脱敏工具 | `[代码事实]` `notification_providers.config` 中的 SMTP 口令、公众号 `app_secret`、第三方 `api_key` 仍为明文；投递台账对管理员原样返回收件人；Provider 审计 actor/ip/ua/request_id/trace_id 为空。日志虽掩码收件人，但未记录 Provider 消息 ID，排障与举证能力不足。AC-NOTIF-006/008；DES-017 §6.4、§12 |
| **Denial of Service：通知通道被用于骚扰与成本放大** | 站内信必达、验证码类限频（SEC-012） | 通知发布与投递无限频、无收件人日上限、无事件去重窗口，攻击者可用触发型事件（失败登录、工单回复、邀请）向受害者批量发送短信/邮件并放大渠道成本；多副本重复投递会进一步放大。AC-NOTIF-005；DES-017 §8 |
| **密钥与备份：KMS 失效、密钥表误当运行真源、备份被解密/篡改** | 生产软件 KEK 闸门、AAD/版本、缺钥失败关闭、备份 AES-GCM 与 SHA-256、角色非超级检查 | BYOK/HYOK、轮换调度和真实 KMS 演练未完成；keys 表不参与签发；备份脚本不自动 PITR，恢复未复跑；备份与密钥若同域失陷会放大。AC-KEY-001..004、AC-DR-001；OPEN-API-39/96 |
| **供应链与运维：依赖/镜像/IaC 投毒、未授权发布或日志泄露** | CI 依赖审计、gosec/govulncheck、Trivy、SBOM、非 root 镜像、Ops token、注册表/契约门禁 | 历史 release digest、签名验证与生产准入未核验；pnpm 版本存在不一致；可观测平台与 CI 备份的权限需独立审计。AC-SEC-006；部署侧发布 digest、签名和 CI/监控权限需另行验收 |

## 纵深防御测试与残余风险处置

每个高风险场景至少覆盖：匿名、普通租户、第二租户、平台 all-scope、targeted scope、worker/system 六种主体中的适用路径；验证 401/403/404、零副作用、审计与事务回滚；再注入缓存陈旧、数据库零行/断连、Redis 不可用、外部超时、重复回调和并发竞争。仅有 fake 仓储或 200 响应不能关闭跨租户、资金或 Outbox 风险。

残余风险按三类处理：可代码修复的进入对应 OPEN 并保留 close condition；需部署/采购/外部账号的标为外部输入并由责任人提供证据；需产品或安全裁决的形成 ADR 或正式风险接受。不得为关闭条目而放宽 RLS、CSRF、PEP、验签、金额校验或审计同事务要求。

## 审计发现回填

安全审计结论以 `docs/security/audits/` 的四份子报告为准；本文件只保留回填位置与发现编号，不复制报告正文。四份报告均以 `F=e62079af` 为基线，回填证据等级见各报告；不得把“门禁通过”写成“审计通过”。

| 审计报告 | 回填位置 | 回填结果 |
|---|---|---|
| SEC-001 代码安全 | 「Tampering / Injection：SQL 语句与标识符构造」与「供应链与运维」行 | 已回填 `F-SEC-001-01/02/03`；结论不通过（扫描器缺失、DBP-15/16） |
| SEC-002 信息安全 | 「Stored XSS」「Information Disclosure」「Provider SSRF/EoP」「会话/令牌」行 | 已回填 `F-SEC-002-01/02/03/04`；结论不通过（真实租户/撤销/IdP 未执行） |
| SEC-003 功能安全 | 「错误码、错误元数据」「Provider 配置」「会话/令牌」「Outbox/事件」「支付」「供应链」行 | `F-SEC-003-01`–`09` 已回填；F1–F6/11 处已关闭（E2E 44/46、Playwright 24/24、F1 DB 复验与 F6 DB 双层 PASS）；`OPEN-API-126` 已关闭（A+B+C+D 归档）；结论不通过（备份恢复/Redis/多方言/扫描/覆盖） |
| SEC-004 数据安全 | 「Repudiation」「密钥与备份」「Stored XSS」「注册/账号写入」行 | `F-SEC-004-01`–`05` 已回填；F3 已关闭；DSAR/备份恢复未执行、默认策略 103 表，结论仍不通过 |

回填后的总体判断：数据库收尾已确认备份恢复 PASS（166 表行数/md5/账本/授权指纹一致）、PG 23/23 与 MySQL 74 包 ok；Redis 探针 429（P2）与启动/运行期语义不一致（F2）已由 ADR-019 1.1.0 裁决：探针（`/healthz`/`/livez`/`/readyz`）不再返回 429，`/metrics` 仍走 ops token（401 属预期鉴权结果），根包 `internal/infra/postgres` 测试变量口径缺口与 GaussDB/openGauss/KingbaseES 无实例未验证仍未关闭。`5146e76b` 已修复 F1–F5、11 处错误语义与生成物漂移；E2E 复跑 42/42、Playwright 24/24，F1 的 PG/MySQL 真实库复验 PASS（7 包，`bcceaaa7`（原外部 handoff/DB 复验工作区 SHA `8df1442` 在本仓 git 不可解析；映射与证据边界见本文 2026-12-24 版本行））。`48579fea` 修复 F6（Enforcer 策略写入按 ptype/rule 分离）并关闭 F1 残留；E2E 44/46 验证落库 `ptype=p`、`v0=<角色>`、动作列正确、同 kind 200 / 跨 kind 403；`e7333a0a` 复跑另发现两条指标观察，`9a88fe18` 已处理：metrics-01 `shifted_ptype` 单次 reload +2（DB C 为 +1）根因为冷缓存 `NewEnforcer` 加载 + 显式 `LoadPolicy` 双加载，已修并新增 `reload_single_load_test.go`，复跑 `before=0 → after=1`（+1 PASS）后关闭；`/metrics` 的 `X-Warning: METRICS_SCRAPE_TOKEN not set` 属非生产 fail-open，`release-plan.md` 1.0.2 规定生产未设 token 拒绝启动，DB 双层复验进一步确认旧版 `p|p|f6probe|users|read` → `Enforce=false`、新版 `p|f6probe|built-in|users|read` → `Enforce=true`，F6 关闭。`OPEN-API-126` ①–④ 已在真实库执行（错位行写入、`pg_dump`+快照备份、重存、删除；授权指纹不变、账本未动），④ 脚本与 `shifted_ptype` 指标已合入（17 单测、CI/`verify-docs`/Makefile 接线；指标 PG/MySQL），g 行 `pType:"g"`；A+B+C+D 已在 `e7333a0a` 真实库闭环：A 干净库 `misaligned_rows=0`；B 注入 `v0='p'`/`v0='g'` 两条 → 核查 2 → 经 API 重存（p 用 `pType:"p"`、g 用 `pType:"g"`）→ `--repair` 删除 2、归零、非错位指纹不变、`Enforce` allow/deny → exit 0；C `shifted_ptype` 累加、删行停止；D 归档 `.trae/documents/openapi-126-audit-2026-12-20.{txt,json}` 与修复前备份 `.sql`，`OPEN-API-126` 已置 `closed: true`。60% 档位扫描触达 538/780（68.97%；2xx 224/28.72%、仅 4xx 301、仅 5xx 13），新发现 F7（P1，`GET /api/v1/privacy/consents` 500）与 F8（P2，11 个不存在 UUID 返回 500 + 1 个 `actions/{id}/versions` 返回 400，应统一 404），待修复复验；验收维持 FAIL。不是已确认高危入侵或数据泄露。

## 复评记录

| 日期 | 复评基线 | 触发 | 新增数据流 | 证据 | 风险接受 |
|---|---|---|---|---|---|
| 2026-12-20 | `F=e62079af`；本文件以该冻结提交取证 | querykit、错误码注册表、Provider 字段与权限键、Branding 净化；SEC-001–004 首轮审计；E2E 首轮 F1–F5 | DFD 新增 querykit 装配、错误信封回流、品牌投影回流与 B4 供应链边界 | ADR-041–044 的代码、契约与门禁证据；SEC-001–004 报告与 `F-SEC-*` 发现；E2E 42 例 37 通过/5 失败、31/780 operations；真实库、双实例、备份恢复、扫描器与浏览器全量 E2E 仍未完成 | 安全负责人签署前不作风险接受 |
| 2026-12-20 | 修复 HEAD `5146e76b`；F1 DB 复验 `bcceaaa7`（原外部 handoff/DB 复验工作区 SHA `8df1442` 在本仓 git 不可解析；映射与证据边界见本文 2026-12-24 版本行）（代码基线仍 `F=e62079af`） | F1–F5、11 处 400/422、生成物假红；E2E 复跑；F1 DB 复验 | 无新增数据流；修复 Casbin p 行加载、登录策略、注册开关、providerType 闭集与 Space 参数；F6 暴露 Enforcer 策略写入数据源 | `check-error-semantics`/`check-generated-zero-diff`/`check-layers` = 0；E2E 42/42、Playwright 24/24；F1 DB PASS（PG/MySQL，7 包，`bcceaaa7`（原外部 handoff/DB 复验工作区 SHA `8df1442` 在本仓 git 不可解析；映射与证据边界见本文 2026-12-24 版本行））；gosec 无新增、pnpm audit 0；F6 待修；govulncheck/trivy/-race 未执行 | 复验前不作风险接受；验收维持 FAIL |
| 2026-12-20 | 修复 HEAD `48579fea`（代码基线仍 `F=e62079af`） | F6 策略写入错位修复与 F1 加载指标/单测 | 无新增数据流；`AddPolicy`/`RemovePolicy` 改为 `(enforcerID, modelText, ptype, rule)`，按前缀走命名策略写入，仅实际变更时失效策略缓存；历史脏 `p` 行转 `OPEN-API-126` | `service_casbin_test`、MySQL `padPolicyRule` 单测、未知 ptype/尾列截断指标；F6 未重跑 E2E/DB；`OPEN-API-126` 开放；验收维持 FAIL | 复验前不作风险接受；数据面不计通过 |
| 2026-12-20 | E2E 复跑 `48579fea`（代码基线仍 `F=e62079af`） | F6 修复后 HTTP E2E/Playwright 复验 | 无新增数据流；Enforcer 策略写入链路保持 ptype/rule 分离，缓存按实际变更失效 | E2E 44/46、Playwright 24/24；F6 落库 `ptype=p`、`v0=<角色>`、`v1=built-in`、`v2=captcha-providers`、`v3=read`，未 `/reload` 即同 kind 200 / 跨 kind 403；覆盖 538/780=68.97%；`OPEN-API-126` 仍开放 | F6 风险转为数据清理项；DB/覆盖决策前不作风险接受 |
| 2026-12-20 | DB 复验 `48579fea`（代码基线仍 `F=e62079af`） | F6 DB 双层复验；`OPEN-API-126` ①–④ 真实库执行 | 无新增数据流；旧版接口写入的 `p` 行按预期授权重存后回到正确列位并删除，未触及迁移账本 | PG + MySQL 双层：旧版 `p\|p\|f6probe\|users\|read` → `Enforce=false`，新版 `p\|f6probe\|built-in\|users\|read` → `Enforce=true`；`pg_dump`+快照备份；授权指纹不变、账本未动 | F6 关闭；`OPEN-API-126` ④ 缺脚本、`shifted_ptype` 无指标，保持 open；备份恢复演练、Redis（未启动）、GaussDB/KingbaseES 未验证 |
| 2026-12-20 | `OPEN-API-126` ④ 脚本交付（代码基线仍 `F=e62079af`） | 数据库工程师交付核查/修复脚本与单测 | 无新增数据流；脚本默认只读，`--repair` 含三重约束，`--restore-from` 走备份恢复，库名守卫拒绝非目标库 | `check-casbin-misaligned-policies.py`：默认只读、`--repair` 三重约束、`--restore-from`、库名守卫；15 单测 + 真实 PG 验证；patch/bundle 在共享盘 `db-openapi126/`；④ 证据按 A+B（干净库 `misaligned_rows=0` + 再造错位行 transcript）；g 行重存用 `pType:"g"` | 待全栈合并与 A+B 归档；`shifted_ptype` 指标未落地、脚本未接 CI；验收维持 FAIL |
| 2026-12-20 | 合入 `e7333a0a`（代码基线仍 `F=e62079af`） | ④ 脚本合入仓库、指标落地与 CI 接线 | 无新增数据流；脚本默认只读，`--repair` 三重约束，g 行重存 `pType:"g"` | 17 单测；CI/`verify-docs`/Makefile 接线；`shifted_ptype` 指标 PG/MySQL；`OPEN-API-126` 缺口收窄为各部署环境只读核查归档；DB A+B 与 43 例复跑进行中 | 各环境核查归档与 A+B 证据完成前不作风险接受；验收维持 FAIL |
| 2026-12-20 | 指标口径复核 `e7333a0a` | `shifted_ptype` 指标可信度 | 无新增数据流；指标仅计数观测，不影响授权判定 | metrics-01 单次 reload +2、DB C 阶段 +1（疑似双计）；`/metrics` 带 `X-Warning: METRICS_SCRAPE_TOKEN not set` | 根因与处置见下一行 |
| 2026-12-20 | 指标根因修复 `9a88fe18` | OBS-METRICS-01 复评 | 无新增数据流；修复为单次加载（冷缓存 `NewEnforcer` 不再叠加显式 `LoadPolicy`） | 新增 `reload_single_load_test.go`；`release-plan.md` 1.0.2 规定生产未设 `METRICS_SCRAPE_TOKEN` 拒绝启动，非生产 `X-Warning` fail-open | 待复验 |
| 2026-12-20 | 数据库收尾复验 | 数据面/灾备与 Redis 语义 | 无新增数据流；备份恢复只读比对行数/md5/账本/授权指纹 | 备份恢复 PASS（166 表一致）；PG 23/23、MySQL 74 包 ok（mysql/outbox 同库串跑守卫风险）；Redis 探针 429、启动/运行期语义不一致（F2），已由 ADR-019 1.1.0 裁决（探针不返回 429，`/metrics` 仍走 ops token）；根包 `internal/infra/postgres` 变量口径缺口；GaussDB/openGauss/KingbaseES 无实例未验证 | 备份恢复风险已降低；Redis 语义已由 ADR-019 1.1.0 裁决，F2 未关闭；结论仍不通过 |
| 2026-12-20 | 60% 档位覆盖扫描 | F7/F8 发现与攻击面覆盖评估 | 无新增数据流；隐私同意读取与管理面 404 语义属既有接口 | 538/780 = 68.97%（2xx 224/28.72%、仅 4xx 301、仅 5xx 13）；F7 `GET /api/v1/privacy/consents` 500；F8 12 个不存在 UUID（11×500 + 1×400，`actions/{id}/versions` 400/404 契约待统一）；首版夹具误删种子已重建（非产品缺陷） | F7/F8 待修复复验；13 个仅 5xx 不得计为通过；未达 80% |
| 2026-12-20 | 指标复验 `9a88fe18` 复跑 | OBS-METRICS-01 关闭 | 无新增数据流 | metrics-01 `before=0 → after=1`（+1 PASS）；E2E 44/46、Playwright 24/24；覆盖 538/780 = 68.97%（60% 档位：2xx 224/28.72%、仅 4xx 301、仅 5xx 13；仍未达 80%） | OBS-METRICS-01 关闭；结论仍不通过（覆盖决策/备份恢复/Redis/多方言/扫描） |
| 2026-12-20 | `OPEN-API-126` A+B+C+D 闭环（代码基线仍 `F=e62079af`） | 数据面清理项关闭复核 | 无新增数据流；脚本 `--repair` 仅删除匹配的错位行，非错位行授权指纹不变，迁移账本未动 | 干净库 `misaligned_rows=0`；注入 `v0='p'`/`v0='g'` 两条 → 核查 2 → API 重存（`pType:"p"`/`"g"`）→ `--repair` 删除 2 并归零 → `Enforce` allow/deny → exit 0；`shifted_ptype` 随错位行累加、删行停止；证据 `.trae/documents/openapi-126-audit-2026-12-20.{txt,json}` + 备份 `.sql` | `open-items.yaml` 置 `closed: true`，DBD-006 新增 DBP-17；各环境按脚本例行核查；验收仍 FAIL（备份恢复/Redis/多方言/扫描/覆盖） |

## 复评触发条件

出现以下任一变化必须复评本模型：新增外部 provider 或出站 URL、新协议/登录方式、新 AI 工具执行或 Actions 沙箱、支付/退款状态机变化、新增 worker 或事件消费者、Casbin/ReBAC/Scope 顺序变化、组织树跨根移动、密钥/KMS/备份拓扑变化、多区域控制面或数据复制落地、公网暴露与代理头信任变化、重大依赖或镜像供应链事件。至少在每次正式安全评审、上线前和重大版本时复核；复评记录应写明日期、基线、新增数据流、测试证据、风险接受人和下次触发条件。
