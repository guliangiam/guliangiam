package mock

import (
	aiuow "github.com/guliangiam/guliangiam/internal/app/uow/ai"
)

// AIUnitOfWork is a test-only alias interface so the generated mock keeps a
// stable name (MockAIUnitOfWork) for AI service fixtures.
type AIUnitOfWork interface {
	aiuow.AIUnitOfWork
}
