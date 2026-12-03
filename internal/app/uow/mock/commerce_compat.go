package mock

import (
	commerceuow "github.com/guliangiam/guliangiam/internal/app/uow/commerce"
)

// CommerceUoW is a test-only alias interface so the generated mock keeps its
// historical name (MockCommerceUoW) for struct-literal service fixtures.
// It is the Commerce transaction facade, not the IAM UnitOfWork.
type CommerceUoW interface {
	commerceuow.CommerceUnitOfWork
}
