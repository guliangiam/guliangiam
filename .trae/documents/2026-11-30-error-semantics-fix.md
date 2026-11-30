# 错误语义与公开字段元数据修复

## 根因

完整文档门禁发现应用层仍将可解析请求的语义校验失败映射为 400 `invalid_argument`，涉及提供商双密钥互斥、验证码类型闭集、RADIUS 口令长度、密钥算法与材料匹配及 LDAP 属性/filter 校验。独立复审进一步确认：复用验证码服务的错误元数据固定使用内部字段名，未匹配各公开入口的 `type` / `channel` / `verificationType` / `mfaType`；RADIUS 使用了公开 DTO 中不存在的 `password`；LDAP filter 底层解析错误可能携带原始输入。

完整文档门禁还阻断在两个通知 API 调用点：`check-http-methods.py` 无法静态解析间接路径变量和以三元表达式作为首参数的请求调用。问题在调用点表达方式，不在 HTTP 方法或注册路由。后续前端格式门禁又发现 `AccountMfaSection.test.tsx` 未按 oxfmt 排版；定向回归同时确认 RADIUS 设置口令输入框使用明文 `text`，且验证/启用时不当地裁剪口令首尾空白。

## 修复

- 六类语义校验统一返回 422 `unprocessable_entity`，并携带稳定的公开字段与原因元数据；请求畸形与不可解析路径仍保持 400。
- 验证码服务由公开入口传入字段名：独立验证码 `type`、联系方式 `channel`、登录 `verificationType`、MFA `mfaType`。联系方式适配器切换到专用入口，租户绑定与失败预算逻辑不变。
- RADIUS 超长口令元数据改为 `field=passcode`、`max=128`。
- LDAP 使用不包含原始 filter 的类型化错误，避免解析器细节泄露。
- `docs/design/auth/login.md` 将发码应用上下文拒绝从矛盾的“422 `invalid_argument`”修正为 422 `unprocessable_entity`。
- 通知列表与全部已读请求内联静态可解析路径模板，URL、查询参数与接口行为不变；未修改 HTTP 检查器、豁免名单或 known-red 基线。
- 完整门禁继续发现认证面前缀硬编码：`paths.ts` 新增 `AUTH_BASE`，HTTP 客户端的非幂等面前缀改用 `${AUTH_BASE}/`，登录/令牌响应仍不附加 `Idempotency-Key`。
- 通知 API 改为静态模板后重新运行前端注册表生成器，修复生成块漂移；没有手改生成文档。
- 格式化门禁阻断文件，并将 RADIUS 设置验证/恢复两个口令输入框改为 `password`；RADIUS 口令验证与启用保留原始首尾空白，TOTP 仍按既有语义 trim。

## 证据

- 受影响 Go 包定向测试：providers、verifications、mfa、keys、ldaps、bootstrap 全部通过。
- 公开字段元数据用例先以预期断言失败（RED），修复后通过（GREEN）；LDAP 不安全配置子用例继续断言在目录连接前 fail-closed。
- `python3 scripts/check-error-semantics.py`：`internal/{app,domain}` 语义 `invalid_argument` 残留 0。
- `python3 scripts/check-http-methods.py`：658 个请求、544 个不同 verb+path、775 条注册路由，33 个已登记 skip；未扩大豁免。
- `NotificationInboxPage.test.tsx`：1 个测试通过。
- `AccountMfaSection.test.tsx`：RADIUS 口令输入类型与首尾空白回归先失败（RED），修复后 20 个测试全部通过（GREEN）；前端 `typecheck`、修改文件 oxlint 与全量 oxfmt 检查通过。
- 前端 `typecheck` 通过；oxlint 0 errors / 5 个既有 warnings；修改文件 oxfmt 检查通过。
- 认证面前缀回归先因 `AUTH_BASE` 缺失失败（RED），修复后 `paths.test.ts` 与 `http.test.ts` 共 36 个测试通过（GREEN）；七类非幂等面与 `/api/v1/authz/` 相似前缀边界均有行为断言。`check-paths-consistency.py` 与 `check-http-methods.py` 均通过。
- `git diff --check`：通过。
- `check-generated-zero-diff.sh`：前端页面功能注册表与全部生成物零差异。
- 错误语义独立只读复审未发现 Critical / Important / Minor 问题；已核对公开 DTO 字段、错误码映射、LDAP 脱敏、验证码/MFA 消费语义、通知 URL 与门禁豁免边界。路径前缀复审无 Critical / Important，其提出的测试覆盖 Minor 已通过七类非幂等面与相似前缀边界回归补齐。

## 边界

完整 `verify-docs.sh`（`RUN_CODE_CHECKS=1`，隔离 PostgreSQL 库）最终 exit 0：Go build/vet/test、前端全量测试/typecheck/lint/format/build、OpenAPI、DDL、注册表、错误语义、HTTP 方法、路径一致性与生成物零差异均通过。本批不修改路由、Schema、注册表或安全不变量，不连接开发数据库，不推送远端。独立复审未覆盖真实浏览器端到端请求及外部 RADIUS/LDAP 服务交互。
