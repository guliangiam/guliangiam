package notifications

import "time"

type ListNotificationsRequest struct {
	Page           int    `json:"page"`
	PageSize       int    `json:"pageSize"`
	OrganizationID string `json:"organizationId"`
	Status         string `json:"status"`
	Channel        string `json:"channel"`
	EventType      string `json:"eventType"`
	UserID         string `json:"userId"`
	// CreatedFrom/CreatedTo 由 chi 层按 RFC3339 解析后注入；解析失败在入口
	// 直接返回 400，不会带着半解析的时间进到用例层。
	CreatedFrom *time.Time `json:"createdFrom"`
	CreatedTo   *time.Time `json:"createdTo"`
}

type CreateNotificationRequest struct {
	OrganizationID string         `json:"organizationId"`
	ProviderID     string         `json:"providerId"`
	Recipient      string         `json:"recipient"`
	Recipients     []string       `json:"recipients"`
	Subject        string         `json:"subject"`
	Content        string         `json:"content"`
	TemplateID     string         `json:"templateId"`
	EventKey       string         `json:"eventKey"`
	Variables      map[string]any `json:"variables"`
}

type MarkAllReadRequest struct {
	OrganizationID string `json:"organizationId"`
}

// RetryDeliveryRequest 重放一条死信/失败投递。
type RetryDeliveryRequest struct {
	Reason string `json:"reason"`
}

// TestSendRequest 是测试发送请求。
type TestSendRequest struct {
	OrganizationID string         `json:"organizationId"`
	ProviderID     string         `json:"providerId"`
	Channel        string         `json:"channel"`
	Recipient      string         `json:"recipient"`
	EventKey       string         `json:"eventKey"`
	Subject        string         `json:"subject"`
	Content        string         `json:"content"`
	Variables      map[string]any `json:"variables"`
}

// TemplateVariableRequest 是模板变量 schema 项。
type TemplateVariableRequest struct {
	Name     string `json:"name"`
	Type     string `json:"type"`
	Required bool   `json:"required"`
	Example  string `json:"example"`
}

// TemplateContentRequest 是模板版本正文。
type TemplateContentRequest struct {
	SubjectTemplate string                    `json:"subjectTemplate"`
	BodyTemplate    string                    `json:"bodyTemplate"`
	Format          string                    `json:"format"`
	Variables       []TemplateVariableRequest `json:"variables"`
	SMSTemplateCode string                    `json:"smsTemplateCode"`
	LinkPattern     string                    `json:"linkPattern"`
}

// CreateTemplateRequest 创建模板键 + v1 draft。
type CreateTemplateRequest struct {
	OrganizationID string                 `json:"organizationId"`
	EventType      string                 `json:"eventType"`
	Channel        string                 `json:"channel"`
	Locale         string                 `json:"locale"`
	Content        TemplateContentRequest `json:"content"`
}

// UpdateTemplateDraftRequest 修改 draft 版本。
type UpdateTemplateDraftRequest struct {
	Content TemplateContentRequest `json:"content"`
}

// PublishTemplateRequest 发布版本时记录审校人。
type PublishTemplateRequest struct {
	ReviewedBy string `json:"reviewedBy"`
}

// PreviewTemplateRequest 渲染样例。
type PreviewTemplateRequest struct {
	OrganizationID string         `json:"organizationId"`
	EventKey       string         `json:"eventKey"`
	UserID         string         `json:"userId"`
	Locale         string         `json:"locale"`
	Variables      map[string]any `json:"variables"`
	Title          string         `json:"title"`
	Content        string         `json:"content"`
	Link           string         `json:"link"`
}

// PolicyItemRequest 是策略中的一个渠道项。
type PolicyItemRequest struct {
	Channel       string `json:"channel"`
	Position      int    `json:"position"`
	Priority      int    `json:"priority"`
	Weight        int    `json:"weight"`
	ProviderGroup string `json:"providerGroup"`
}

// UpsertPolicyRequest 写入租户渠道覆盖。
type UpsertPolicyRequest struct {
	Enabled           bool                `json:"enabled"`
	MandatoryEscalate bool                `json:"mandatoryEscalate"`
	FallbackEligible  *bool               `json:"fallbackEligible"`
	Items             []PolicyItemRequest `json:"items"`
}

// EventPreferenceRequest 是事件级订阅项。
type EventPreferenceRequest struct {
	EventType string `json:"eventType"`
	Channel   string `json:"channel"`
	Enabled   bool   `json:"enabled"`
}

// UpdateSubscriptionsRequest 批量写入事件级订阅。
type UpdateSubscriptionsRequest struct {
	Items []EventPreferenceRequest `json:"items"`
}

// ListTemplatesRequest 过滤模板列表。
type ListTemplatesRequest struct {
	Page           int    `json:"page"`
	PageSize       int    `json:"pageSize"`
	OrganizationID string `json:"organizationId"`
	EventType      string `json:"eventType"`
	Channel        string `json:"channel"`
	Locale         string `json:"locale"`
	Status         string `json:"status"`
}
