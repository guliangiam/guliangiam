# LLM/AI 模块闭环审查与管理面写链修复台账（G9-writechain，2026-11-29）

## 背景
上一批（`47b4818`）修复了 AI 供应商新建 500（provider_id 锚点）。本批承接「LLM与AI 模块所有功能逻辑是否闭环」的全模块审查结论，修复已核实且不属于并行 WIP 的缺陷，并登记其余发现。

## 本批修复（均已核实 file:line 证据后落地）

1. **乐观锁谓词恒 409（P1，用户可感知的编辑全部失败）**
   - 约定核实：MySQL 镜像与 PG quota `UpdateForOrganization` 均以「调用方读到的当前 Revision」为 WHERE 谓词（mysql/aigateway/repo_provider.go:115/145、pg repo_quota.go:126）；aigateway app 层（admin_provider.go/admin_model.go/admin_quota.go）读后不自增。
   - 缺陷：PG `repo_provider.go` Update/UpdateForOrganization、`repo_model.go` model 与 alias 两组 Update/UpdateForOrganization、`repo_quota.go` 非scoped Update 均传 `x.Revision-1` → `WHERE revision = N-1` 对 DB 值 N 永不命中 → 管理面 PATCH 恒 409。
   - 修复：五处改为绑定当前 `x.Revision`（SQL 端 `revision = revision + 1` 不变）。
   - 既有测试三条固化了错误语义（`int64(1)` 断言）：repo_provider_health_test.go:126、repo_model_tenant_test.go:65/104，同批改正为 `int64(2)` 并更新注释；位置断言（谓词参数位次）保留。

2. **写边界裸 DB 错透传 500（P1）**
   - 缺陷：PG aigateway 三个仓储文件零处调用 `pgerror.Map`，重名（23505）、FK 引用（23503）、UUID 格式（22P02）、CHECK（23514）裸错直达 route.WriteError → 500。
   - 修复：repo_provider/repo_model/repo_quota 全部管理面写方法（Create/Update/UpdateForOrganization/Delete/DeleteForOrganization 及 Update Scan 非 ErrNoRows 分支）统一 `pgerror.Map(err)`（先例：roles/repository.go:89）。不带约束名白名单，不暴露 schema 细节。

3. **启动期路由契约对 AI 网关失明（P1）**
   - 缺陷：`internal/bootstrap/route_definitions_generated.go`（无生成器、手工聚合清单）未 import `api/v1/aigateway`，`validateRouteDefinitions`（AC-PERM-003/004 启动校验）与公开白名单校验跳过了整个模块的 57+ 路由声明。
   - 修复：新增 `routes71` import + `allRouteDefinitions()` 聚合；新增守护测试 `TestAllRouteDefinitionsCoverAIGateway`。

## 验证证据
- RED：修复前 `go test ./internal/infra/postgres/aigateway/`（9 例失败：5 映射 + 1 quota 谓词 + 1 价格映射 + 2 更正后的既有断言）与 `go test ./internal/bootstrap/ -run TestAllRouteDefinitionsCoverAIGateway`（aiRoutes=0）。
- GREEN：`go test -count=1` aigateway/bootstrap/app/aigateway/app/providers/domain/aigateway 全 ok；`go build ./...`、`go vet`（两包）通过。
- 全仓：`go test ./...` rc=0，483 个 ok，无 FAIL 行。
- 门禁：`bash scripts/check-layers.sh` ALL CHECKS PASSED。

## 审查发现登记（未在本批修复）

| 级别 | 发现 | 位置 | 未修原因 |
| --- | --- | --- | --- |
| P0 | 配额 scope_ref 三方语义割裂：schema 列 UUID、前端 alias 作用域提交别名名字符串、数据面按名字匹配、编辑清空发 "" | AIGatewayQuotasPage.tsx（quotas/ 目录）aliasRefOptions value:a.alias；contracts/schema/75_ai_gateway.yaml scope_ref；gateway_quota.go policyApplies | 执行侧文件属并行 WIP；语义收敛需设计裁定（推荐：前端提交 alias id + 执行侧改按 id 解析，schema 不动） |
| P0 | 模型无生效价格时成功上游响应被替换 503（recordUsage 不容错 GetByModel NotFound） | gateway_quota.go（WrapUnavailable 处）、repo_model.go GetByModel | gateway_quota.go 属并行 WIP；建议 NotFound→cost=0 记 usage，价格缺失走用量数据标注 |
| P1 | MySQL provider_id 锚点同型缺陷（Create 传自身 ID） | mysql/aigateway/repo_provider.go | 并行 WIP，上一批已登记，待文件释放后同 PG 修法 |
| P1 | apikey/route 两仓储裸错透传 + Update `-1` 恒 409 | pg repo_apikey.go、mysql repo_apikey.go | 均属并行 WIP |
| P1 | 管理面 route/apikey 先读后判 org 再写，与 scoped 契约不一致 | admin_apikey.go | 需与 TenantScoped 接口（domain/repository.go，并行 WIP）同批改 |
| P2 | domain 不校验 preferredProtocol/supportedProtocols 闭集（非法值现由 pgerror.Map→422 兜底） | domain provider.go Validate | 已由本批 422 映射消除 500；闭集校验可后补 |
| P2 | 价格 version_no 读-算-写竞态撞唯一键（现经 Map→409） | admin_quota.go | 重试语义需产品裁定 |
| P2 | referential-integrity.yaml 未登记 llm_providers.provider_id 锚点 | contracts/registries/referential-integrity.yaml | 注册表变更随下一登记批 |
| P2 | 前端 ProviderResponse 声明后端不返回的 revision/deletedAt；stats byProvider 仅 ID 无名 | web/src/shared/api/aigateway.ts、admin_dto.go | 纯类型/展示项，随前端批 |

## 边界与诚实声明
- 本批只改 PG 侧与聚合清单；MySQL 镜像与并行 WIP 文件未动。
- 既有测试断言修正针对的是被固化的错误语义（-1），非放宽断言。
- 未运行 E2E/真实服务验证（后端 :8000 为并行会话构建，重启由用户决定）。
- fullchain issue-register.yaml 本轮未写入（避免与并行会话编辑冲突），以上表为准，待收口批并入。
