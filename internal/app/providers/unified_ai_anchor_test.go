package providers

import (
	"context"
	"testing"
	"time"

	domainai "github.com/guliangiam/guliangiam/internal/domain/aigateway"
	domain "github.com/guliangiam/guliangiam/internal/domain/providers"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// 统一创建路径的 AI 明细必须锚定注册层行（与注册行共享 UUID），否则
// 一致性 worker 会把该行报为 registration_not_found。
func TestUnifiedServiceNewProviderAIAnchorsRegistrationID(t *testing.T) {
	now := time.Date(2026, 11, 29, 8, 0, 0, 0, time.UTC)
	svc := &UnifiedService{
		Clock:     fakeClock{fixedTime: now},
		UUID:      &uuidSequence{ids: []string{"registration-1"}},
		Encryptor: staticPaymentCipher{},
	}
	provider, err := svc.newProvider(context.Background(), nil, CreateProviderCommand{
		OrganizationID: "org-1",
		Name:           "openai",
		DisplayName:    "OpenAI",
		Family:         string(domain.FamilyAI),
		AI: &AIProviderConfig{
			ProviderType: "openai",
			BaseURL:      "https://api.openai.com/v1",
			APIKey:       "sk-test",
		},
	})
	require.NoError(t, err)
	detail, ok := provider.Detail.(*domainai.LlmProvider)
	require.True(t, ok)
	assert.Equal(t, provider.Registration.ID, detail.ID)
	assert.Equal(t, provider.Registration.ID, detail.ProviderID)
}
