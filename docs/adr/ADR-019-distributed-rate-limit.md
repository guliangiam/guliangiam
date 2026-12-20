---
doc_id: GL-IAM-ADR-019
title: 分布式限流与保守降级
version: 1.1.0
status: draft
owner: 架构负责人
approver: null
baseline: e62079af
upstream: []
downstream: []
related: [internal/platform/middleware/ratelimit.go, internal/platform/middleware/ratelimit_redis.go, internal/bootstrap/wire_cache.go, contracts/registries/env.yaml, docs/operations/monitoring-and-alerting.md]
classification: internal
---

# ADR-019：分布式限流与保守降级

| 版本 | 日期 | 角色 | 修改说明 | 评审/批准 |
|---|---|---|---|---|
| 1.0.0 | 2026-12-13 | 架构负责人 | 明确 Redis Lua、本地回退和未验证的多实例容量 | 待评审 |
| 1.1.0 | 2026-12-20 | 架构负责人（文档工程师代笔） | 裁决 Redis 故障时的探针/业务/启动语义：`/healthz`、`/livez`、`/readyz` 不因 Redis 故障改变状态码（`/readyz` 200+degraded）、业务 fail-close 429、启动不 fail-fast；新增 `RATE_LIMIT_REDIS_FAILURE_MODE=reject|local`；断连演练与阈值校准保持 open。同日修订：明确恒 200 集合**不含** `/metrics`（仍走 ops token，可能 401） | 待评审 |

**决策状态：Current**——Redis/Lua 限流器、请求错误拒绝和装配级本地回退存在；1.1.0 明确 Redis 故障下的探针语义（`/healthz`、`/livez`、`/readyz`；`/metrics` 不在此列）、业务 fail-close 429、`/readyz` 200+degraded 与启动不 fail-fast。**Target（open）**——多实例一致性验证、断连演练、阈值校准和告警调优。

## 背景
登录、验证码、令牌、密码重置和管理 API 需要按全局、租户、用户、IP 与端点限流。多副本进程内计数无法形成统一预算；Redis 故障时完全放行会放大暴力破解和凭据填充，直接全部拒绝又可能造成认证面整体不可用。

## 决策
- 多实例生产使用 Redis + Lua 原子完成令牌扣减与 TTL 续期，维度和阈值以配置/注册表为准。
- 超限返回 429 与 `Retry-After`，并记录不含秘密和敏感原文的结构化事件；限流键必须设置过期。
- 请求路径 Redis 出错按 `RATE_LIMIT_REDIS_FAILURE_MODE` 处理：`reject`（默认）fail-close 返回 429 + `Retry-After`；`local` 退回单实例本地令牌桶并标注降级。启动不可达或未配置时允许明确标记的本地回退，并按装配策略收紧阈值。
- 探针语义：Redis 依赖故障不改变 `/healthz`、`/livez`、`/readyz` 的状态码；`/readyz` 在 Redis 降级时保持 200 并以 degraded 标记/字段暴露，仅数据库不可用时才 503（`/healthz` 在 `CRYPTO_PROFILE=gm` 且必需能力缺失时的 503 属独立判据，与 Redis 无关）。
- `/metrics` 不属于恒 200 探针：它走 ops token（`METRICS_SCRAPE_TOKEN`）鉴权，未带正确 Token 时按设计返回 401，Redis 故障不改变其鉴权与状态码契约。不得把 `/metrics` 的无鉴权抓取或未设 Token 当作预期状态；生产缺失 Token 按 `release-plan.md` 拒绝启动，非生产仅告警。
- 启动不 fail-fast：Redis 不可达不阻止进程启动，启动日志与指标记录降级状态，由 `/readyz` degraded 与告警承接，避免限流依赖放大为整体不可启动。
- 本地回退只代表单实例近似预算，不得在多副本部署中宣称全局限流；恢复后不得通过重置共享预算掩盖故障。
- 防枚举的等时响应、CAPTCHA 和锁定策略与限流叠加，不相互替代。

## 理由与替代方案
Lua 保证取令牌和过期操作的原子性，Redis 提供跨实例共享视图。纯本地计数器在副本数增加时放大总预算；同步调用外部限流服务增加新的可用性依赖；数据库逐次计数会给认证关键路径带来写压力。保守本地降级是可解释的最后防线。

## 后果
Redis 延迟或故障会影响被保护请求，需要超时、连接池和告警；`reject` 模式下保护优先于可用性，`local` 模式下可用性优先但预算近似，需运维显式选择并在告警中区分。探针在 Redis 故障时状态码不变意味着 Redis 故障不会通过 readiness 摘流，必须依赖 degraded 标记与限流 429 指标告警；`/metrics` 仍受 ops token 保护，抓取端必须携带 Token，401 属预期鉴权结果而非探针故障。IP 维度受代理与可信转发配置影响，不能盲信 `X-Forwarded-For`。阈值过低会误伤共享 NAT/企业出口，过高则失去防护，必须用真实流量校准。

## 验证证据
- 代码事实：`ratelimit_redis.go`、`ratelimit.go`、`wire_cache.go` 与环境变量注册表。
- 复验：`go test ./internal/platform/middleware ./internal/bootstrap -run 'RateLimit|Redis|RetryAfter|Fallback' -count=1`。
- 隔离演练：启动两个后端副本共享 Redis，验证总预算、429/Retry-After、Redis 中断、重启和键 TTL；核对可信代理 IP。
- 1.1.0 裁决来源：架构裁决记录（2026-12-20），由数据库工程师的 Redis 探针 429 与启动/运行期语义不一致（F2）触发；裁决同时明确 `/metrics` 不在恒 200 范围（ops token，无 Token 401）；`RATE_LIMIT_REDIS_FAILURE_MODE` 已登记 `env.yaml`（`pending_implementation`，实现随 `9a88fe18` 合入）。
- **未验证（open）**：Redis 断连演练（真实停实例观察 `/healthz`/`/livez`/`/readyz` 状态码不变且 `/readyz` 带 degraded、业务 429、恢复后收敛；`/metrics` 需带 Token 抓取）、阈值校准（`reject`/`local` 两模式下的实际误伤与保护效果）。
- 本轮未执行上述演练，不能宣称生产阈值或多实例效果已验证。

## 复审条件
更换算法/存储、调整故障姿态、引入按租户公平调度或服务网格全局限流时复审。任何为压测而关闭限流的配置只能用于明确隔离的测试环境，不能成为生产默认值。
