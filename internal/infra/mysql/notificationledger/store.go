// Package notificationledger 是 DES-010 / ADR-041 定稿通知台账的 MySQL 适配器。
//
// 与 internal/infra/postgres/notificationledger 语义等价，承载同一批表：
// notification_events / notification_deliveries / notification_delivery_attempts /
// notification_templates(+versions) / notification_channel_policies(+items) /
// notification_suppressions / notification_event_preferences。遗留
// notifications 表已冻结，本包不读写它。
//
// MySQL 方言差异（详见 sql.go / sql_templates.go 顶部注释）：
//   - 表名不带 guliangiam. 前缀，也没有 resolve_org_id()：所有租户谓词显式传
//     organization_id（MySQL 无 RLS）。
//   - 无 INSERT ... ON CONFLICT ... RETURNING：改用 ON DUPLICATE KEY UPDATE 的
//     RowsAffected 判定冲突，再按业务键回读。
//   - 无 UPDATE ... FROM / DISTINCT ON：Claim 与代表版本选择改为多步或 ORDER BY
//     后在 Go 侧取首条。
package notificationledger

import (
	domain "github.com/guliangiam/guliangiam/internal/domain/notifications"
	mysqlshared "github.com/guliangiam/guliangiam/internal/infra/mysql/shared"
)

// Store 持有一个数据库句柄并暴露台账仓储。在 UoW 内该句柄就是当前事务，
// 因此事件事实、台账、尝试明细与收件箱写入同提交或同回滚。
type Store struct {
	db mysqlshared.DBTX
}

// New 基于 db（连接池或事务）构造台账 Store。
func New(db mysqlshared.DBTX) *Store {
	return &Store{db: db}
}

// Events 返回请求级幂等仓储。
func (s *Store) Events() domain.EventRepository { return eventRepo{store: s} }

// Deliveries 返回投递台账仓储。
func (s *Store) Deliveries() domain.DeliveryRepository { return deliveryRepo{store: s} }

// Templates 返回模板/版本仓储。
func (s *Store) Templates() domain.TemplateRepository { return templateRepo{store: s} }

// Policies 返回租户渠道策略仓储。
func (s *Store) Policies() domain.PolicyRepository { return policyRepo{store: s} }

// Suppressions 返回收件人抑制仓储。
func (s *Store) Suppressions() domain.SuppressionRepository { return suppressionRepo{store: s} }

// EventPreferences 返回事件级用户偏好仓储。
func (s *Store) EventPreferences() domain.EventPreferenceRepository {
	return eventPreferenceRepo{store: s}
}
