package providers

import (
	domain "github.com/guliangiam/guliangiam/internal/domain/providers"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

// AI 原生明细端口的类型定义在 domain/providers（共享内核）。本包保留同名
// 别名，避免在 providers 内部与既有调用点重复声明；实现在 app/aigateway，
// 由组合根以 SetAIProviderPort 注入，providers 因此不再 import AI 域。
type (
	AIProviderDetailInput = domain.AIProviderDetailInput
	AIProviderView        = domain.AIProviderView
	AIProviderPatch       = domain.AIProviderPatch
	AIProviderPort        = domain.AIProviderPort
)

var sharedAIProviderPort AIProviderPort

// SetAIProviderPort wires the AI provider port at the composition root.
func SetAIProviderPort(port AIProviderPort) {
	sharedAIProviderPort = port
}

// effectiveAIPort 返回本 Service 或组合根装配的端口；没有时返回 nil。
func (s *UnifiedService) effectiveAIPort() AIProviderPort {
	if s.AIProviderPort != nil {
		return s.AIProviderPort
	}
	return sharedAIProviderPort
}

// requireAIPort 在需要 AI 原生明细时 fail-closed。
func (s *UnifiedService) requireAIPort() (AIProviderPort, error) {
	if port := s.effectiveAIPort(); port != nil {
		return port, nil
	}
	return nil, apperrors.NewUnavailable("ai provider port is not configured")
}
