# 2026-11-29 LLM 提供商新建保存 500 修复（provider_id 锚点）

## 症状
「LLM与AI 提供商」页新建保存提示「服务暂时不可用，请稍后重试。」
= 后端 ≥500（`web/src/shared/lib/server-error.ts` → `common:serverError.unavailable`）。

## 根因（运行期证据）
- Postgres 日志 2026-11-29 19:20:34 / 19:23:50 / 19:23:55 / 19:24:01：
  `ERROR: insert or update on table "llm_providers" violates foreign key constraint "fk_llm_providers_provider_id_providers"`。
- `contracts/schema/75_ai_gateway.yaml`：`llm_providers.provider_id`（nullable，部分唯一 `uq_llm_providers_provider`）FK → `guliangiam.providers(id)`（统一注册层，ADR-037 背景「四族收敛：providers 注册层 + 族内明细表」）。
- `internal/infra/postgres/aigateway/repo_provider.go:Create` 把 `$3 provider_id` 硬编码为 `p.ID`（明细自身 UUID）。
  - 统一创建路径（`UnifiedService.newProvider` family=ai）注册行与明细共享同一 UUID，`p.ID` 恰好成立；
  - AI 网关专用控制台（`POST /api/v1/ai/providers` → `AdminService.CreateProvider`）无注册行 → FK 违反 → 原始 pgx 错误未结构化 → `route.WriteError` 500。
- 先例裁决：`internal/infra/postgres/notificationproviders/repository.go:88-89` 同型缺陷已按「控制台未提供该字段，写 NULL 即可」收口。
- 下游 FK（llm_models / llm_provider_health / llm_usage_logs / llm_metering_events）均引用 `llm_providers(id)`，NULL 锚点无运行期影响。

## 变更（TDD RED→GREEN）
1. `internal/domain/aigateway/provider.go`：`LlmProvider` 补 `ProviderID` 字段（对齐 PayChannelConfig 形态；读路径 SELECT 不含该列，保持空串）。
2. `internal/infra/postgres/aigateway/repo_provider.go`：Create `$3` 改为 `p.ProviderID`，空串写 NULL。
3. `internal/app/providers/unified_native.go`：FamilyAI 明细构造显式 `ProviderID: id`（统一路径锚点不再依赖共享 UUID 的巧合）。
4. 测试：
   - RED：`TestProvidersRepository_CreateAnchorsProviderID`（断言 registration-1，失败于实得 llm-1）、新增 `TestProvidersRepository_CreateWithoutAnchorWritesNULL`（断言 nil，失败于实得 llm-1）、新增 `TestUnifiedServiceNewProviderAIAnchorsRegistrationID`（断言 ProviderID==Registration.ID，失败于实得空）。
   - GREEN：三包 `go test -count=1` 全过。

## 门禁与验证
- `go build ./...`、`go vet ./...`、`go test ./...`（全仓无 FAIL）、`bash scripts/check-layers.sh` 通过。
- 真实库回滚事务探针（开发库，`set_config` 超管态，BEGIN…ROLLBACK）：`provider_id=NULL` 的完整列 INSERT `INSERT 0 1` 成功，证明 FK 接受性；探针未落库。

## 未验证边界 / 遗留
- 用户 :8000 实例为并行会话脏工作树构建；需重启后端方能在 UI 复现保存成功（重启属该会话/用户决定）。
- MySQL 镜像 `internal/infra/mysql/aigateway/repo_provider.go:93` 同型 `p.ID` 锚点缺陷未修——该文件属并行会话未提交 WIP，提交会混入他人改动；已登记待其文件干净后同口径修复。
- 一致性 worker 对无锚点明细报 `registration_not_found`（与通知控制台先例同姿态）：专用控制台创建的 AI 供应商将周期性出现在一致性差异事件里，属已知可接受偏差；若需消除可另行裁决「控制台创建同步登记注册层」批。
- admin 登录绑定 TOTP，无法 curl 复现认证 POST；以 PG 日志 + 单元红绿 + 回滚探针三重证据替代。
