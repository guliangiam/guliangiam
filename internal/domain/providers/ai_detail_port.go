package providers

import (
	"context"
	"time"
)

// AIProviderDetailInput 是统一创建路径交给被委派上下文的原生明细输入。
// 它只含纯值字段，便于共享内核在不 import 任何消费方包的前提下声明端口。
type AIProviderDetailInput struct {
	ID                 string
	OrganizationID     string
	Name               string
	DisplayName        string
	ProviderType       string
	BaseURL            string
	APIKeySealed       string
	APIKeyFingerprint  string
	SupportedProtocols []string
	PreferredProtocol  string
	RequestTimeoutMs   int
	MaxRetries         int
	Priority           int
	Weight             int
	RPMLimit           *int
	TPMLimit           *int
	Now                time.Time
}

// AIProviderView 是原生明细的脱敏投影；调用方据此外加状态/修订等元数据。
type AIProviderView struct {
	ProviderType       string
	BaseURL            string
	Status             string
	SupportedProtocols []string
	PreferredProtocol  string
	RequestTimeoutMs   int
	MaxRetries         int
	Priority           int
	Weight             int
	RPMLimit           *int
	TPMLimit           *int
	APIKeySealed       string
	APIKeyFingerprint  string
	Revision           int64
}

// AIProviderPatch 是 AI 家族原生明细的可变字段集合。
type AIProviderPatch struct {
	ProviderType       *string  `json:"providerType,omitempty"`
	BaseURL            *string  `json:"baseUrl,omitempty"`
	SupportedProtocols []string `json:"supportedProtocols,omitempty"`
	PreferredProtocol  *string  `json:"preferredProtocol,omitempty"`
	RequestTimeoutMs   *int     `json:"requestTimeoutMs,omitempty"`
	MaxRetries         *int     `json:"maxRetries,omitempty"`
	Priority           *int     `json:"priority,omitempty"`
	Weight             *int     `json:"weight,omitempty"`
	RPMLimit           *int     `json:"rpmLimit,omitempty"`
	TPMLimit           *int     `json:"tpmLimit,omitempty"`
}

// AIProviderPort 是共享 providers 内核与 AI 上下文之间的窄端口：共享内核
// 负责注册层、密钥封存、审计与状态机，AI 上下文负责自己原生明细的读写。
// 端口定义在共享内核（domain 层），实现位于 app/aigateway，由组合根注入。
//
// source 是持有 AI 仓储的事务/依赖源（组合根传入真实 UoW，测试夹具可传
// 仅实现 AIProviders() 的对象），避免内核接口依赖 app 层类型。
type AIProviderPort interface {
	BuildDetail(in AIProviderDetailInput) (any, error)
	LoadDetail(ctx context.Context, source any, detailID string) (any, error)
	CreateDetail(ctx context.Context, source any, detail any) error
	UpdateDetail(ctx context.Context, source any, detail any, now time.Time) error
	DeleteDetail(ctx context.Context, source any, detail any, now time.Time) error
	PatchDetail(detail any, patch *AIProviderPatch, registration *Registration) error
	SetSecret(detail any, sealed, fingerprint string) error
	SyncStatus(detail any, status Status) error
	ValidateDetail(detail any) error
	ProbeTarget(detail any) (url string, timeout time.Duration, err error)
	BaseURL(detail any) (string, error)
	View(detail any) (AIProviderView, error)
}
