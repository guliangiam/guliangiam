# SCIM PUT 完整替换语义修复

## 审查发现

RFC 7644 的 PUT 是完整替换，但 `ReplaceUser` 对省略的 ExternalID、DisplayName、GivenName、FamilyName、Email、Phone 保留旧值，形成 PATCH 式合并。联系方式被清空或替换后，旧验证状态也可能继续有效。

## 修复

- 每次 PUT 先清空所有本次协议可写字段，再按请求提供的值赋值。
- `name` 省略或为空时清空 GivenName / FamilyName。
- 邮件或手机号与旧值不同时，将对应验证标记重置为 false。
- 保持 ID、组织、CreatedAt、管理字段、PreferredMfaType 和 Profile.Properties 不变。
- 保留租户条件持久化、Revision 递增及既有事务边界。
- SCIM User 必填的 `userName` 省略或为空时返回 400 `invalid_argument`，且不执行任何持久化。

## 验证证据

- 新增 `TestService_ReplaceUser_ClearsOmittedWritableAttributes`，分别覆盖字段省略和空数组，并断言余额、恢复码哈希、MFA 集合、地址和应用授权集合保持不变。
- 新增 `TestService_ReplaceUser_RequiresUserName` 与 `TestService_ReplaceUser_ContactVerificationFollowsValueChanges`。
- RED：旧实现保留旧值且接受空 `userName`；GREEN：修复后断言全部通过。
- `go build ./... && go vet ./... && go test -count=1 ./...`：通过。

## 未验证边界

- 本次未实现 SCIM 多值属性、扩展模型或 PATCH 联系方式验证失效，这些是独立协议能力，不属于 PUT 修复范围。
- 未新增真实 PostgreSQL 的已验证联系方式 PUT 清除重载场景；当前事务与持久化回归由既有包级测试覆盖。
