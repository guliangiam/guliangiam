# 乐观锁错误码与规范一致性修复

## 审查发现

`docs/GuliangIAM-开发规范.md` §4.10 前段规定版本前提失败为 412、缺少前提为 428、非版本冲突为 409，但落地要求仍写零行更新统一 409。`internal/app/workload` 的 revision 预检与 PostgreSQL CAS 仓储也返回 `conflict`，与错误码注册表及平台错误映射不一致。

## 修复

- workload 服务账号状态、轮换和删除的 revision 预检改为 `precondition_failed`，响应元数据携带 `currentRevision`。
- PostgreSQL 共享 CAS 零行更新 helper 改为 `precondition_failed`。
- 规范明确：写入前按租户和 ID 查询，不存在为 404；已确认存在资源的 CAS 零行更新为 412；409 仅用于非版本冲突。
- 开发规范版本升级为 V4.407。

## 验证证据

- `TestSetAccountStatusRevisionAndDeletedGuard`：RED 时实际 `conflict`；GREEN 后断言 412 与 `currentRevision=3`。
- `TestRepository_AccountLifecycleRevisionConflict`：RED 时实际 `conflict`；GREEN 后断言 `precondition_failed`。
- `go test -count=1 ./internal/app/workload ./internal/infra/postgres/workload ./internal/transport/http/api/v1/workload -v`：全部通过。
- `python3 scripts/check-doc-links.py`：662 个相对链接，0 断链。
- `python3 scripts/check-doc-redlines.py`：103 份 Markdown，0 命中。
- `python3 scripts/gen_registry_md.py --check`：18 个注册表零差异。

## 边界

- 本次修复覆盖当前使用共享 CAS helper 的 workload 服务账号路径，不宣称已完成所有资源全部端点的 ETag/If-Match 全链审计。
- 并发删除发生在读取后、CAS 前时，当前 helper 仍按版本前提失败返回 412；如需区分并发删除，需要写路径在零行后重新读取资源，属于后续逐端点审计范围。
