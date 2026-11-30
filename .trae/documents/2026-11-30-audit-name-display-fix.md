# 审计日志名称展示修复与验证

## 审查发现

- 操作日志、错误日志和原始记录只展示 `actorId` / `resourceId`。
- 登录日志只展示 `organizationId` / `applicationId`。
- 审计 Outbox 写入器计算哈希时包含 payload，但记录 `Metadata` 被写成空对象，导致内容与哈希输入不一致。
- PostgreSQL 原始记录与操作日志的应用筛选只识别 `resourceType=application`，不识别复数、大小写变体及失败登录的 `metadata.applicationId`。
- MySQL 原始记录列表/搜索没有对应的只读名称投影。

## 修复

- 审计记录与登录日志 DTO 增加名称读模型字段；不改变历史记录、哈希输入或原始标识。
- PostgreSQL 与 MySQL 均在过滤、排序、分页子查询之外联接名称，支持用户、组织、应用、资源、角色和用户组。
- 应用归属同时接受 `application` / `applications`（大小写不敏感）及 `metadata.applicationId`，查询使用文本比较避免 UUID 转换错误。
- 前端优先使用后端名称，再使用现有名称映射，最后回退原始 UUID；原始标识保留在 `title`。
- 审计 Outbox 将用于哈希计算的同一 payload 写入 `Metadata`。
- 独立复审补充：Application 直接资源与 metadata-only 应用记录在操作日志、错误日志、原始记录中均展示应用名称；PostgreSQL/MySQL 外层名称关联后重复白名单排序并稳定 `id` tiebreaker，避免非时间字段排序与翻页顺序丢失。

## 验证证据

- `GIAM_TEST_PG_DSN='postgres://guoxingu@localhost/guliangiam_audit_verify_1796008414?sslmode=disable' go test -count=1 ./internal/infra/postgres/records -run TestAuditDisplayNamesPostgres -v`：8/8 通过（含非时间排序跨名称关联的分页确定性）。覆盖原始记录列表/搜索、操作日志、应用筛选、目标删除回退、metadata 应用解析。
- `PLAYWRIGHT_CHANNEL=chrome pnpm --dir web exec playwright test e2e/audit-name-display.spec.ts --project=chromium-light --workers=1`：4/4 通过。覆盖 `/audit/operation-logs`、`/audit/error-logs`、`/records`、`/audit/login-logs`，并覆盖 Application 直接资源与 metadata-only 名称。
- `pnpm --dir web test --run`：258 个文件、2751 个测试全部通过。
- `pnpm --dir web format:check`、`pnpm --dir web typecheck`、`pnpm --dir web build`：通过。
- 审计相关前端文件 `oxlint`：0 warnings / 0 errors。
- `go test -count=1 ./internal/app/scim/... ./internal/transport/http/api/v1/scim/... ./internal/infra/postgres/records ./internal/platform/outbox/providers/audit`：通过。
- `go test -count=1 ./internal/infra/mysql/records -v`：6/6 通过，先观察到 13→18 列扫描 RED，再实现投影后 GREEN。
- `go build ./...`、`go vet ./...`：通过。

## 未验证边界

- MySQL 名称投影使用 sqlmock 验证 SQL 契约和扫描映射；未连接真实 MySQL 执行该组查询。
- 登录日志专属查询为 PostgreSQL 实现；MySQL 镜像原有审计链能力边界不因本次只读展示修复而改变。
