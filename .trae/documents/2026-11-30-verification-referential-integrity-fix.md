# 验证码上下文引用完整性收口

## 审查发现

`check-fk-coverage.py` 发现三列 UUID 引用未登记：`user_notifications.source_id`、`verifications.application_id`、`verifications.provider_id`。验证码发送还直接信任请求中的 `applicationId`，不存在或跨租户引用可能写入悬空 UUID，随后被物理外键转换为运行期错误。

## 修复

- `user_notifications.source_id` 登记为多态逻辑引用：目标由 `source_type` 决定，允许广播空来源和锁定事件合成 UUID；通知作为收件箱事实在来源删除后保留。
- V26 为 `verifications.application_id` / `provider_id` 建立指向 `applications` / `providers` 的物理外键，`ON DELETE CASCADE` 使短期验证码随上下文物理删除立即失效。
- 发码前校验应用 UUID 格式，通过既有受限公共连接只读取应用所属组织，再与可信组织比较；查询位于 Captcha、限流、Provider 解析与投递之前，避免公开路由受管理面聚合查询的租户 RLS 影响。非法、不存在或跨租户应用统一返回 422。
- 验证码匹配查询排除已软删除的应用和 Provider，覆盖业务删除路径，不依赖物理删除。
- 存量孤儿引用使 V26 失败，不写迁移账本且保留原数据；修正后重试。禁止 `NOT VALID` 或关闭约束绕过。

## 验证证据

- 应用服务回归：非法 UUID 在查询和投递前拒绝；不存在与跨租户应用返回 422，不调用 sender、不创建验证码。
- 隔离 PostgreSQL `guliangiam_fk_review_20261130`：结构 V1..V26 与数据 V1/V2 全链迁移成功。
- `TestVerificationContextForeignKeysPostgres`：Provider/Application 物理删除级联；软删除上下文不能被有效验证码查询命中；悬空引用返回 23503；受限 `guliang` 角色无租户上下文时看不到应用，公共所有者查询可正确解析且不返回配置。
- 孤儿数据升级探针：V26 返回 23503，`recorded_v26=0`、`orphan_preserved=1`；清理后重试成功。
- 生成物与迁移：四方言 Schema 零差异、Schema parity 164 表通过、迁移链完整、注册表与追溯矩阵零差异、分层门禁通过。
- 完整文档门禁另发现既有 `check-sql-columns.py` 无法解析 Go 字符串拼接的通知列表 SQL，误报 list/COUNT 过滤不一致；该检查器修复独立分批，不放宽门禁。

## 边界

- MySQL、GaussDB、KingbaseES 仅完成生成与静态一致性验证，未宣称真实数据库重放通过。
- 验证码行在软删除后保留，但所有有效验码路径通过活动上下文过滤拒绝使用；物理清理仍由外键级联处理。
