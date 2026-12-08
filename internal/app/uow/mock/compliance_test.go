package mock

import (
	"testing"

	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	commerceuow "github.com/guliangiam/guliangiam/internal/app/uow/commerce"
)

// TestMockImplementsInterface verifies the generated mocks satisfy the
// interfaces the services consume.
func TestMockImplementsInterface(t *testing.T) {
	var _ appuow.UnitOfWork = NewMockUnitOfWork(nil)
	var _ appuow.IdentityUoW = NewMockIdentityUoW(nil)
	var _ appuow.AuthUoW = NewMockAuthUoW(nil)
	var _ appuow.AuthnUoW = NewMockAuthnUoW(nil)
	var _ appuow.AuditUoW = NewMockAuditUoW(nil)
	var _ commerceuow.CommerceUnitOfWork = NewMockCommerceUoW(nil)
	var _ appuow.InfraUoW = NewMockInfraUoW(nil)
}
