package mock

import (
	aiuow "github.com/guliangiam/guliangiam/internal/app/uow/ai"
	commerceuow "github.com/guliangiam/guliangiam/internal/app/uow/commerce"
	domainoutbox "github.com/guliangiam/guliangiam/internal/domain/outbox"
	domainrecords "github.com/guliangiam/guliangiam/internal/domain/records"
	"go.uber.org/mock/gomock"
)

// CommerceAuditUnitOfWork combines the Commerce facade mock with the in-memory
// audit sinks. Tests assign it directly to a Commerce service's UOW field.
type CommerceAuditUnitOfWork struct {
	*MockCommerceUoW
	AuditUOW
}

func (u *CommerceAuditUnitOfWork) Records() domainrecords.Repository { return u.AuditUOW.Records() }
func (u *CommerceAuditUnitOfWork) Outbox() domainoutbox.Repository   { return u.AuditUOW.Outbox() }

// NewCommerceAuditUnitOfWork builds a Commerce facade mock with audit sinks.
func NewCommerceAuditUnitOfWork(ctrl *gomock.Controller) *CommerceAuditUnitOfWork {
	return &CommerceAuditUnitOfWork{MockCommerceUoW: NewMockCommerceUoW(ctrl)}
}

var _ commerceuow.CommerceUnitOfWork = (*CommerceAuditUnitOfWork)(nil)

// AIAuditUnitOfWork combines the AI facade mock with the in-memory audit sinks.
type AIAuditUnitOfWork struct {
	*MockAIUnitOfWork
	AuditUOW
}

func (u *AIAuditUnitOfWork) Records() domainrecords.Repository { return u.AuditUOW.Records() }
func (u *AIAuditUnitOfWork) Outbox() domainoutbox.Repository   { return u.AuditUOW.Outbox() }

// NewAuditAIUnitOfWork builds an AI facade mock with audit sinks.
func NewAuditAIUnitOfWork(ctrl *gomock.Controller) *AIAuditUnitOfWork {
	return &AIAuditUnitOfWork{MockAIUnitOfWork: NewMockAIUnitOfWork(ctrl)}
}

var _ aiuow.AIUnitOfWork = (*AIAuditUnitOfWork)(nil)
