package notificationledger

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	domain "github.com/guliangiam/guliangiam/internal/domain/notifications"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var (
	fixedNow       = time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	testOrgID      = "00000000-0000-0000-0000-000000000001"
	testDeliveryID = "00000000-0000-0000-0000-0000000000d1"
	testEventID    = "00000000-0000-0000-0000-0000000000e1"
)

func newMockDB(t *testing.T) (*sql.DB, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	return db, mock
}

// sealedRecipient 用被测包同一 v2 信封（AAD 绑定行 id）生成落库值，
// 让“读路径解密”验证的是真实信封而不是明文占位。
func sealedRecipient(t *testing.T, plaintext string) string {
	t.Helper()
	sealed, err := sealRecipient(testDeliveryID, plaintext)
	require.NoError(t, err)
	return sealed
}

// deliveryCols 与 deliveryColumns / deliveryColumnsMasked 的 35 列一一对应。
func deliveryCols() []string {
	return []string{
		"id", "organization_id", "event_id", "event_type", "user_id", "user_notification_id",
		"channel", "provider_id", "provider_kind", "binding_id", "template_version_id",
		"template_locale", "render_source", "subject", "content", "variables",
		"recipient_enc", "recipient_masked", "idempotency_key", "fallback_of",
		"status", "attempts", "max_attempts", "available_at", "locked_by", "locked_at",
		"lease_expires_at", "provider_message_id", "last_error_code", "last_error",
		"dead_at", "sent_at", "created_at", "updated_at", "revision",
	}
}

type deliveryFixture struct {
	id             string
	status         string
	recipientEnc   string
	lockedBy       string
	leaseExpiresAt *time.Time
	revision       int64
}

func newDeliveryRow(f deliveryFixture) []driver.Value {
	if f.id == "" {
		f.id = testDeliveryID
	}
	if f.status == "" {
		f.status = string(domain.DeliveryPending)
	}
	if f.revision == 0 {
		f.revision = 1
	}
	var lease driver.Value
	if f.leaseExpiresAt != nil {
		lease = *f.leaseExpiresAt
	}
	// COALESCE 归一的列在真实查询里返回 ''，可空时间列返回 NULL。
	return []driver.Value{
		f.id, testOrgID, testEventID, "user.login", "00000000-0000-0000-0000-0000000000a1", "",
		"email", "", "smtp", "", "",
		"zh-CN", "template", "Subject", "Body", []byte(`{"displayName":"Ada"}`),
		f.recipientEnc, "a***@example.com", "idem-1", "",
		f.status, int64(0), int64(6), fixedNow, f.lockedBy, nil,
		lease, "", "", "",
		nil, nil, fixedNow, fixedNow, f.revision,
	}
}

func newDeliveryDomain() *domain.Delivery {
	return &domain.Delivery{
		ID:              testDeliveryID,
		OrganizationID:  testOrgID,
		EventID:         testEventID,
		EventType:       "user.login",
		UserID:          "00000000-0000-0000-0000-0000000000a1",
		Channel:         domain.ChannelEmail,
		ProviderKind:    "smtp",
		RenderSource:    domain.RenderSourceTemplate,
		Subject:         "Subject",
		Content:         "Body",
		Recipient:       "a@example.com",
		RecipientMasked: "a***@example.com",
		IdempotencyKey:  "idem-1",
		Status:          domain.DeliveryPending,
		MaxAttempts:     6,
		AvailableAt:     fixedNow,
		CreatedAt:       fixedNow,
		UpdatedAt:       fixedNow,
		Revision:        1,
	}
}

// ── CreateIfAbsent ────────────────────────────────────────────────

// MySQL 无 ON CONFLICT DO NOTHING RETURNING：影响 0 行表示幂等命中，
// 必须按 (organization_id, idempotency_key) 回读既有行且 created=false。
func TestDeliveryCreateIfAbsent_DuplicateReadsExisting(t *testing.T) {
	db, mock := newMockDB(t)
	defer db.Close()

	mock.ExpectExec(regexp.QuoteMeta(queryInsertDeliveryIfAbsent)).
		WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectQuery(regexp.QuoteMeta(queryGetDeliveryByIdem)).
		WithArgs(testOrgID, "idem-1").
		WillReturnRows(sqlmock.NewRows(deliveryCols()).
			AddRow(newDeliveryRow(deliveryFixture{recipientEnc: sealedRecipient(t, "a@example.com")})...))

	repo := New(db).Deliveries()
	delivery, created, err := repo.CreateIfAbsent(context.Background(), newDeliveryDomain())
	require.NoError(t, err)
	assert.False(t, created, "幂等命中必须返回 created=false")
	require.NotNil(t, delivery)
	assert.Equal(t, testDeliveryID, delivery.ID)
	// 未配置加密密钥时保持明文，回读路径与 PG 一致。
	assert.Equal(t, "a@example.com", delivery.Recipient)
	assert.NoError(t, mock.ExpectationsWereMet())
}

func TestDeliveryCreateIfAbsent_Inserted(t *testing.T) {
	db, mock := newMockDB(t)
	defer db.Close()

	mock.ExpectExec(regexp.QuoteMeta(queryInsertDeliveryIfAbsent)).
		WillReturnResult(sqlmock.NewResult(1, 1))

	repo := New(db).Deliveries()
	input := newDeliveryDomain()
	delivery, created, err := repo.CreateIfAbsent(context.Background(), input)
	require.NoError(t, err)
	assert.True(t, created)
	assert.Same(t, input, delivery)
	assert.NoError(t, mock.ExpectationsWereMet())
}

// ── Claim ─────────────────────────────────────────────────────────

// Claim 在 MySQL 是事务内三步：SELECT id ... SKIP LOCKED → UPDATE 加租约
// → 按 id 回读。租约到期时间由 Go 侧 now+lease 计算后作为参数传入。
func TestDeliveryClaim_ThreeSteps(t *testing.T) {
	db, mock := newMockDB(t)
	defer db.Close()

	lease := 150 * time.Second
	owner := "worker-1"

	mock.ExpectBegin()
	mock.ExpectQuery(regexp.QuoteMeta(queryClaimDueIDs)).
		WithArgs(fixedNow, 2).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(testDeliveryID))
	mock.ExpectExec(regexp.QuoteMeta(queryMarkClaimed+placeholders(1)+")")).
		WithArgs(owner, fixedNow, fixedNow.Add(lease), fixedNow, testDeliveryID).
		WillReturnResult(sqlmock.NewResult(0, 1))
	leaseExpiresAt := fixedNow.Add(lease)
	mock.ExpectQuery(regexp.QuoteMeta(queryGetDeliveriesByIDsPrefix + placeholders(1) + ")")).
		WithArgs(testDeliveryID).
		WillReturnRows(sqlmock.NewRows(deliveryCols()).
			AddRow(newDeliveryRow(deliveryFixture{
				status:         string(domain.DeliveryProcessing),
				recipientEnc:   sealedRecipient(t, "a@example.com"),
				lockedBy:       owner,
				leaseExpiresAt: &leaseExpiresAt,
				revision:       2,
			})...))
	mock.ExpectCommit()

	tx, err := db.BeginTx(context.Background(), nil)
	require.NoError(t, err)

	items, err := New(tx).Deliveries().Claim(context.Background(), domain.ClaimRequest{
		Owner: owner,
		Limit: 2,
		Lease: lease,
		Now:   fixedNow,
	})
	require.NoError(t, err)
	require.Len(t, items, 1)
	assert.Equal(t, domain.DeliveryProcessing, items[0].Status)
	assert.Equal(t, owner, items[0].LockedBy)
	assert.Equal(t, int64(2), items[0].Revision)
	assert.Equal(t, "a@example.com", items[0].Recipient, "Claim 必须返回解密后的收件人")
	require.NoError(t, tx.Commit())
	assert.NoError(t, mock.ExpectationsWereMet())
}

func TestDeliveryClaim_NoDueRowsSkipsUpdate(t *testing.T) {
	db, mock := newMockDB(t)
	defer db.Close()

	mock.ExpectBegin()
	mock.ExpectQuery(regexp.QuoteMeta(queryClaimDueIDs)).
		WithArgs(fixedNow, 10).
		WillReturnRows(sqlmock.NewRows([]string{"id"}))
	mock.ExpectCommit()

	tx, err := db.BeginTx(context.Background(), nil)
	require.NoError(t, err)

	items, err := New(tx).Deliveries().Claim(context.Background(), domain.ClaimRequest{
		Owner: "worker-1", Limit: 10, Now: fixedNow,
	})
	require.NoError(t, err)
	assert.Empty(t, items)
	require.NoError(t, tx.Commit())
	assert.NoError(t, mock.ExpectationsWereMet())
}

// ── fencing ───────────────────────────────────────────────────────

// 租约丢失时 UPDATE 影响 0 行且不报错；仓储必须把它翻译成 ok=false。
func TestDeliveryMarkSent_ZeroRowsMeansLeaseLost(t *testing.T) {
	db, mock := newMockDB(t)
	defer db.Close()

	fence := domain.ClaimFence{ID: testDeliveryID, Owner: "worker-1", Revision: 3}
	mock.ExpectExec(regexp.QuoteMeta(queryMarkSent)).
		WithArgs(fixedNow, "provider-msg-1", fixedNow, testDeliveryID, "worker-1", int64(3)).
		WillReturnResult(sqlmock.NewResult(0, 0))

	ok, err := New(db).Deliveries().MarkSent(context.Background(), fence, "provider-msg-1", fixedNow)
	require.NoError(t, err)
	assert.False(t, ok, "fencing 不匹配必须返回 ok=false")
	assert.NoError(t, mock.ExpectationsWereMet())
}

func TestDeliveryMarkSent_SingleRowConfirms(t *testing.T) {
	db, mock := newMockDB(t)
	defer db.Close()

	fence := domain.ClaimFence{ID: testDeliveryID, Owner: "worker-1", Revision: 3}
	mock.ExpectExec(regexp.QuoteMeta(queryMarkSent)).
		WithArgs(fixedNow, "provider-msg-1", fixedNow, testDeliveryID, "worker-1", int64(3)).
		WillReturnResult(sqlmock.NewResult(0, 1))

	ok, err := New(db).Deliveries().MarkSent(context.Background(), fence, "provider-msg-1", fixedNow)
	require.NoError(t, err)
	assert.True(t, ok)
	assert.NoError(t, mock.ExpectationsWereMet())
}

// ── Requeue ───────────────────────────────────────────────────────

// MySQL 无 RETURNING：影响 0 行即状态不允许重放，必须返回 conflict。
func TestDeliveryRequeue_ZeroRowsIsConflict(t *testing.T) {
	db, mock := newMockDB(t)
	defer db.Close()

	mock.ExpectExec(regexp.QuoteMeta(queryRequeue)).
		WillReturnResult(sqlmock.NewResult(0, 0))

	delivery, err := New(db).Deliveries().Requeue(context.Background(),
		testOrgID, testDeliveryID, fixedNow, "manual_retry", "operator replay")
	require.Error(t, err)
	assert.Nil(t, delivery)

	var appErr *apperrors.Error
	require.ErrorAs(t, err, &appErr)
	assert.Equal(t, apperrors.CodeConflict, appErr.Code)
	assert.Contains(t, err.Error(), "only dead or failed deliveries can be replayed")
	assert.NoError(t, mock.ExpectationsWereMet())
}

func TestDeliveryRequeue_SuccessRereadsRow(t *testing.T) {
	db, mock := newMockDB(t)
	defer db.Close()

	mock.ExpectExec(regexp.QuoteMeta(queryRequeue)).
		WithArgs(fixedNow, "manual_retry", "operator replay", fixedNow, testDeliveryID, testOrgID).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery(regexp.QuoteMeta(queryGetDeliveryByID)).
		WithArgs(testDeliveryID, testOrgID).
		WillReturnRows(sqlmock.NewRows(deliveryCols()).
			AddRow(newDeliveryRow(deliveryFixture{
				status:       string(domain.DeliveryPending),
				recipientEnc: sealedRecipient(t, "a@example.com"),
				revision:     5,
			})...))

	delivery, err := New(db).Deliveries().Requeue(context.Background(),
		testOrgID, testDeliveryID, fixedNow, "manual_retry", "operator replay")
	require.NoError(t, err)
	require.NotNil(t, delivery)
	assert.Equal(t, domain.DeliveryPending, delivery.Status)
	assert.Equal(t, int64(5), delivery.Revision)
	assert.Equal(t, "a@example.com", delivery.Recipient)
	assert.NoError(t, mock.ExpectationsWereMet())
}

// ── List（masked 列）──────────────────────────────────────────────

// 管理面列表必须用 masked 列：SQL 里 recipient_enc 被替换成空串常量，
// 返回对象的 Recipient 永远为空（不解密）。
func TestDeliveryList_UsesMaskedRecipient(t *testing.T) {
	db, mock := newMockDB(t)
	defer db.Close()

	assert.Contains(t, queryListDeliveries, "'' AS recipient_enc")
	assert.NotContains(t, queryListDeliveries, "\nrecipient_enc, recipient_masked")
	assert.Contains(t, deliveryColumns, "\nrecipient_enc, recipient_masked")

	mock.ExpectQuery(regexp.QuoteMeta(queryListDeliveries)).
		WithArgs(testOrgID, "", "", "", "", "", "", "", "", nil, nil, nil, nil, 20, 0).
		WillReturnRows(sqlmock.NewRows(deliveryCols()).
			AddRow(newDeliveryRow(deliveryFixture{recipientEnc: ""})...))
	mock.ExpectQuery(regexp.QuoteMeta(queryCountDeliveries)).
		WithArgs(testOrgID, "", "", "", "", "", "", "", "", nil, nil, nil, nil).
		WillReturnRows(sqlmock.NewRows([]string{"c"}).AddRow(int64(1)))

	items, total, err := New(db).Deliveries().List(context.Background(), domain.DeliveryQuery{
		OrganizationID: testOrgID,
		Page:           1,
		PageSize:       20,
	})
	require.NoError(t, err)
	require.Len(t, items, 1)
	assert.Empty(t, items[0].Recipient, "管理面列表不得解密收件人")
	assert.Equal(t, "a***@example.com", items[0].RecipientMasked)
	assert.Equal(t, int64(1), total)
	assert.NoError(t, mock.ExpectationsWereMet())
}

func TestDeliveryList_PassesFilters(t *testing.T) {
	db, mock := newMockDB(t)
	defer db.Close()

	from := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	to := time.Date(2026, 1, 31, 23, 59, 59, 0, time.UTC)

	mock.ExpectQuery(regexp.QuoteMeta(queryListDeliveries)).
		WithArgs(testOrgID, "dead", "dead", "email", "email", "user.login", "user.login", "uid-1", "uid-1", from, from, to, to, 5, 5).
		WillReturnRows(sqlmock.NewRows(deliveryCols()))
	mock.ExpectQuery(regexp.QuoteMeta(queryCountDeliveries)).
		WithArgs(testOrgID, "dead", "dead", "email", "email", "user.login", "user.login", "uid-1", "uid-1", from, from, to, to).
		WillReturnRows(sqlmock.NewRows([]string{"c"}).AddRow(int64(0)))

	items, total, err := New(db).Deliveries().List(context.Background(), domain.DeliveryQuery{
		OrganizationID: testOrgID,
		Status:         "dead",
		Channel:        "email",
		EventType:      "user.login",
		UserID:         "uid-1",
		CreatedFrom:    &from,
		CreatedTo:      &to,
		Page:           2,
		PageSize:       5,
	})
	require.NoError(t, err)
	assert.Empty(t, items)
	assert.Equal(t, int64(0), total)
	assert.NoError(t, mock.ExpectationsWereMet())
}

// ── CountByStatus / ListStaleUnknown ──────────────────────────────

func TestDeliveryCountByStatus(t *testing.T) {
	db, mock := newMockDB(t)
	defer db.Close()

	mock.ExpectQuery(regexp.QuoteMeta(queryCountByStatus)).
		WithArgs(testOrgID, testOrgID).
		WillReturnRows(sqlmock.NewRows([]string{"status", "c"}).
			AddRow("pending", int64(3)).
			AddRow("dead", int64(1)))

	counts, err := New(db).Deliveries().CountByStatus(context.Background(), testOrgID)
	require.NoError(t, err)
	assert.Equal(t, int64(3), counts[domain.DeliveryPending])
	assert.Equal(t, int64(1), counts[domain.DeliveryDead])
	assert.NoError(t, mock.ExpectationsWereMet())
}

func TestDeliveryListStaleUnknown_DecryptsRecipient(t *testing.T) {
	db, mock := newMockDB(t)
	defer db.Close()

	assert.Contains(t, queryListStaleUnknown, "recipient_enc,")

	mock.ExpectQuery(regexp.QuoteMeta(queryListStaleUnknown)).
		WithArgs(fixedNow, 5).
		WillReturnRows(sqlmock.NewRows(deliveryCols()).
			AddRow(newDeliveryRow(deliveryFixture{
				status:       string(domain.DeliveryUnknown),
				recipientEnc: sealedRecipient(t, "a@example.com"),
			})...))

	items, err := New(db).Deliveries().ListStaleUnknown(context.Background(), fixedNow, 5)
	require.NoError(t, err)
	require.Len(t, items, 1)
	assert.Equal(t, domain.DeliveryUnknown, items[0].Status)
	assert.Equal(t, "a@example.com", items[0].Recipient, "对账路径必须能拿到明文收件人")
	assert.NoError(t, mock.ExpectationsWereMet())
}

// ── 事件幂等 ──────────────────────────────────────────────────────

func TestEventCreateIfAbsent_DuplicateReadsExisting(t *testing.T) {
	db, mock := newMockDB(t)
	defer db.Close()

	mock.ExpectExec(regexp.QuoteMeta(queryInsertEvent)).
		WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectQuery(regexp.QuoteMeta(queryGetEventByIdem)).
		WithArgs(testOrgID, "evt-1").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "organization_id", "idempotency_key", "event_type", "source",
			"occurred_at", "variables_digest", "created_at",
		}).AddRow(testEventID, testOrgID, "evt-1", "user.login", "auth",
			fixedNow, "", fixedNow))

	event, created, err := New(db).Events().CreateIfAbsent(context.Background(), &domain.Event{
		ID:             testEventID,
		OrganizationID: testOrgID,
		IdempotencyKey: "evt-1",
		EventType:      "user.login",
		Source:         "auth",
		OccurredAt:     fixedNow,
		CreatedAt:      fixedNow,
	})
	require.NoError(t, err)
	assert.False(t, created)
	require.NotNil(t, event)
	assert.Equal(t, testEventID, event.ID)
	assert.NoError(t, mock.ExpectationsWereMet())
}

// ── 模板代表版本 ──────────────────────────────────────────────────

// MySQL 无 DISTINCT ON：代表版本按 ORDER BY 结果在 Go 侧取首条
// （published 优先、版本号降序），同时校验 templates 列表的占位符数量。
func TestTemplateList_RepresentativeVersionPerTemplate(t *testing.T) {
	db, mock := newMockDB(t)
	defer db.Close()

	const (
		templateA = "00000000-0000-0000-0000-0000000000t1"
		templateB = "00000000-0000-0000-0000-0000000000t2"
	)
	templateCols := []string{
		"id", "organization_id", "scope_organization_id", "event_type", "channel",
		"locale", "created_at", "updated_at", "revision",
	}
	templateRows := sqlmock.NewRows(templateCols).
		AddRow(templateA, "", testOrgID, "user.login", "email", "zh-CN", fixedNow, fixedNow, int64(1)).
		AddRow(templateB, "", testOrgID, "user.lockout", "sms", "en", fixedNow, fixedNow, int64(1))
	mock.ExpectQuery(regexp.QuoteMeta(queryListTemplates)).
		WithArgs(testOrgID, "", "", "", "", "", "", "", "", 20, 0).
		WillReturnRows(templateRows)

	versionCols := []string{
		"id", "template_id", "organization_id", "scope_organization_id", "version", "status",
		"subject_template", "body_template", "format", "variables_schema",
		"sms_provider_template_code", "link_pattern", "checksum", "reviewed_by",
		"published_at", "retired_at", "created_at", "updated_at", "revision",
	}
	versionRow := func(id, templateID string, version int, status string, publishedAt driver.Value) []driver.Value {
		return []driver.Value{
			id, templateID, "", testOrgID, int64(version), status,
			"", "Body", "text", []byte(`[]`), "", "", "checksum-1", "",
			publishedAt, nil, fixedNow, fixedNow, int64(1),
		}
	}
	// 排序结果：A 的 published v2 在 v3 draft 之前；B 只有 draft v1。
	mock.ExpectQuery(regexp.QuoteMeta(
		queryTemplateRepresentativeVersionsPrefix+placeholders(2)+queryTemplateRepresentativeVersionsSuffix)).
		WithArgs(templateA, templateB).
		WillReturnRows(sqlmock.NewRows(versionCols).
			AddRow(versionRow("v-a2", templateA, 2, "published", fixedNow)...).
			AddRow(versionRow("v-a3", templateA, 3, "draft", nil)...).
			AddRow(versionRow("v-b1", templateB, 1, "draft", nil)...))
	mock.ExpectQuery(regexp.QuoteMeta(queryCountTemplates)).
		WithArgs(testOrgID, "", "", "", "", "", "", "", "").
		WillReturnRows(sqlmock.NewRows([]string{"c"}).AddRow(int64(2)))

	items, total, err := New(db).Templates().List(context.Background(), domain.TemplateListQuery{
		OrganizationID: testOrgID,
		Page:           1,
		PageSize:       20,
	})
	require.NoError(t, err)
	require.Len(t, items, 2)
	assert.Equal(t, int64(2), total)
	require.NotNil(t, items[0].Version)
	assert.Equal(t, "v-a2", items[0].Version.ID, "published 版本优先于更新的 draft")
	require.NotNil(t, items[1].Version)
	assert.Equal(t, "v-b1", items[1].Version.ID)
	assert.NoError(t, mock.ExpectationsWereMet())
}

// ── 方言约束检查 ──────────────────────────────────────────────────

// MySQL 适配器的 SQL 不得再出现 PG 专有语法或 schema 前缀。
func TestDeliverySQL_NoPostgresOnlySyntax(t *testing.T) {
	for name, query := range map[string]string{
		"claim-due":       queryClaimDueIDs,
		"mark-claimed":    queryMarkClaimed,
		"reclaim":         queryReclaimExpired,
		"mark-sent":       queryMarkSent,
		"requeue":         queryRequeue,
		"list":            queryListDeliveries,
		"count-by-status": queryCountByStatus,
		"stale-unknown":   queryListStaleUnknown,
	} {
		t.Run(name, func(t *testing.T) {
			upper := strings.ToUpper(query)
			assert.NotContains(t, upper, "GULIANGIAM.")
			assert.NotContains(t, upper, "RESOLVE_ORG_ID")
			assert.NotContains(t, upper, "RETURNING")
			assert.NotContains(t, upper, "ON CONFLICT")
			assert.NotContains(t, query, "$1")
		})
	}
}
