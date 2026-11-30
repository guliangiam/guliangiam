// Package audit 是审计事件的唯一写入提供者：审计事件常量与打点（events.go）、
// 审计哈希链（chain.go）、业务事务内的同事务写入（embed.go）。
//
// 与 platform/outbox 的关系：platform/outbox 只有「outbox 模型 + 仓储端口 +
// 投递 Worker」这一层通用基础设施，不含任何审计语义；审计事件的写入路径唯一
// 收敛在本包，避免「审计事件该写哪」出现第二种写法。
package audit

import (
	"context"
	"encoding/json"
	"reflect"

	guuid "github.com/google/uuid"

	domainoutbox "github.com/guliangiam/guliangiam/internal/domain/outbox"
	domainrecords "github.com/guliangiam/guliangiam/internal/domain/records"
	domainuow "github.com/guliangiam/guliangiam/internal/domain/uow"
	"github.com/guliangiam/guliangiam/internal/platform/clock"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/guliangiam/guliangiam/internal/platform/requestmeta"
)

// randomRecordID generates a UUIDv7 suitable for both audit record IDs
// and outbox event IDs. UUIDv7 is sortable by creation time, which keeps
// the audit log query-friendly.
var randomRecordID = func() (string, error) {
	id, err := guuid.NewV7()
	return id.String(), err
}

func nilDependency(dependency any) bool {
	if dependency == nil {
		return true
	}
	value := reflect.ValueOf(dependency)
	switch value.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Pointer, reflect.Slice:
		return value.IsNil()
	default:
		return false
	}
}

// EmbedAuditEvent writes one audit Record + one OutboxEvent in the same transaction.
func EmbedAuditEvent(
	c clock.Clock,
	tx domainuow.UnitOfWork, ctx context.Context,
	ipAddress, userAgent, surface, requestID, traceID string,
	orgID, actorID, action, resourceType, resourceID,
	aggregateType, eventType string,
	payload map[string]any,
) error {
	if nilDependency(c) {
		return apperrors.NewInternal("audit clock is required")
	}
	if nilDependency(tx) {
		return apperrors.NewInternal("audit transaction is required")
	}
	records := tx.Records()
	outbox := tx.Outbox()
	if nilDependency(records) {
		return apperrors.NewInternal("audit records repository is required")
	}
	if nilDependency(outbox) {
		return apperrors.NewInternal("audit outbox repository is required")
	}

	// 请求级来源证据由 transport 中间件一次性写入 requestmeta；调用方显式传入的
	// 值永远优先，只有空值才回填——否则会把自带 surface 的 auth/protocol 事件
	// 覆盖成中间件按路径推断的面。
	origin := requestmeta.From(ctx)
	if ipAddress == "" {
		ipAddress = origin.IP
	}
	if userAgent == "" {
		userAgent = origin.UserAgent
	}
	if surface == "" {
		surface = origin.Surface
	}
	if requestID == "" {
		requestID = origin.RequestID
	}
	if traceID == "" {
		traceID = origin.TraceID
	}

	payloadBytes, err := json.Marshal(payload)
	if err != nil {
		return apperrors.WrapInternal(err, "encode audit payload")
	}
	recordID, err := randomRecordID()
	if err != nil {
		return apperrors.WrapInternal(err, "generate audit record ID")
	}
	// built-in org 的固定 UUID（schema migration V1 seed）。
	// 不能用 "built-in" slug — records.organization_id 是 UUID 列。
	const builtInOrgUUID = "01a0ea76-0c00-7000-8000-000000000001"

	if orgID == "" {
		orgID = builtInOrgUUID
	}

	now := c.Now().UTC()
	record := &domainrecords.Record{
		ID: recordID, OrganizationID: orgID, ActorID: actorID,
		Action: action, ResourceType: resourceType, ResourceID: resourceID,
		IP: ipAddress, UserAgent: userAgent, Surface: surface,
		RequestID: requestID, TraceID: traceID,
		Metadata:  payload,
		CreatedAt: now,
	}
	if err := records.Create(ctx, record); err != nil {
		return err
	}

	outboxID, err := randomRecordID()
	if err != nil {
		return apperrors.WrapInternal(err, "generate audit outbox event ID")
	}
	oid := orgID
	event := &domainoutbox.OutboxEvent{
		ID: outboxID, OrganizationID: &oid,
		AggregateType: aggregateType, AggregateID: resourceID,
		EventType: eventType, EventVersion: 1,
		Payload: payloadBytes, AvailableAt: now,
	}
	return outbox.Enqueue(ctx, event)
}
