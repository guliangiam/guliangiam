package notifications

import (
	"context"

	appnotifications "github.com/guliangiam/guliangiam/internal/app/notifications"
)

// 治理面 handler：模板中心、渠道策略、尝试明细、重放、测试发送、事件级订阅。

func (h Handler) ListAttempts(ctx context.Context, organizationID, deliveryID string) ([]*appnotifications.AttemptDTO, error) {
	return h.Service.ListDeliveryAttempts(ctx, organizationID, deliveryID)
}

func (h Handler) RetryDelivery(ctx context.Context, organizationID, deliveryID string, request RetryDeliveryRequest, actor appnotifications.Actor) (*appnotifications.ReplayResult, error) {
	return h.Service.RetryDelivery(ctx, organizationID, deliveryID, request.Reason, actor)
}

func (h Handler) TestSend(ctx context.Context, request TestSendRequest, actor appnotifications.Actor) (*appnotifications.DirectSendResult, error) {
	return h.Service.SendTest(ctx, appnotifications.TestSendCommand{
		OrganizationID: request.OrganizationID,
		ProviderID:     request.ProviderID,
		Channel:        request.Channel,
		Recipient:      request.Recipient,
		EventKey:       request.EventKey,
		Subject:        request.Subject,
		Content:        request.Content,
		Variables:      request.Variables,
		Actor:          actor,
	})
}

// ─── 模板 ──────────────────────────────────────────────────────────────────

func (h Handler) ListTemplates(ctx context.Context, request ListTemplatesRequest) (ListTemplatesResponse, error) {
	items, total, err := h.Service.ListTemplates(ctx, appnotifications.TemplateListQuery{
		OrganizationID: request.OrganizationID,
		EventType:      request.EventType,
		Channel:        request.Channel,
		Locale:         request.Locale,
		Status:         request.Status,
		Page:           request.Page,
		PageSize:       request.PageSize,
	})
	if err != nil {
		return ListTemplatesResponse{}, err
	}
	return ListTemplatesResponse{Items: items, Total: total, Page: request.Page, PageSize: request.PageSize}, nil
}

func (h Handler) GetTemplate(ctx context.Context, organizationID, id string) (*appnotifications.TemplateDTO, error) {
	return h.Service.GetTemplate(ctx, organizationID, id)
}

func (h Handler) CreateTemplate(ctx context.Context, request CreateTemplateRequest, actor appnotifications.Actor) (*appnotifications.TemplateDTO, error) {
	return h.Service.CreateTemplate(ctx, appnotifications.CreateTemplateCommand{
		OrganizationID: request.OrganizationID,
		EventType:      request.EventType,
		Channel:        request.Channel,
		Locale:         request.Locale,
		Content:        toContentInput(request.Content),
		Actor:          actor,
	})
}

func (h Handler) UpdateTemplateDraft(ctx context.Context, organizationID, templateID, versionID string, request UpdateTemplateDraftRequest, actor appnotifications.Actor) error {
	return h.Service.UpdateTemplateDraft(ctx, appnotifications.UpdateTemplateDraftCommand{
		OrganizationID: organizationID,
		TemplateID:     templateID,
		VersionID:      versionID,
		Content:        toContentInput(request.Content),
		Actor:          actor,
	})
}

func (h Handler) TransitionTemplate(ctx context.Context, action, organizationID, templateID, versionID string, request PublishTemplateRequest, actor appnotifications.Actor) error {
	return h.Service.TransitionTemplateVersion(ctx, action, organizationID, templateID, versionID, request.ReviewedBy, actor)
}

func (h Handler) PreviewTemplate(ctx context.Context, request PreviewTemplateRequest) (*appnotifications.PreviewResult, error) {
	return h.Service.PreviewTemplate(ctx, appnotifications.PreviewTemplateCommand{
		OrganizationID: request.OrganizationID,
		EventKey:       request.EventKey,
		UserID:         request.UserID,
		Locale:         request.Locale,
		Variables:      request.Variables,
		Title:          request.Title,
		Content:        request.Content,
		Link:           request.Link,
	})
}

// ─── 渠道策略 ──────────────────────────────────────────────────────────────

func (h Handler) ListPolicies(ctx context.Context, organizationID string) ([]*appnotifications.ChannelPolicyDTO, error) {
	return h.Service.ListChannelPolicies(ctx, organizationID)
}

func (h Handler) UpsertPolicy(ctx context.Context, organizationID, eventKey string, request UpsertPolicyRequest, actor appnotifications.Actor) (*appnotifications.ChannelPolicyDTO, error) {
	items := make([]appnotifications.ChannelPolicyItemDTO, 0, len(request.Items))
	for _, item := range request.Items {
		items = append(items, appnotifications.ChannelPolicyItemDTO{
			Channel:       item.Channel,
			Position:      item.Position,
			Priority:      item.Priority,
			Weight:        item.Weight,
			ProviderGroup: item.ProviderGroup,
		})
	}
	return h.Service.UpsertChannelPolicy(ctx, appnotifications.UpsertChannelPolicyCommand{
		OrganizationID:    organizationID,
		EventType:         eventKey,
		Enabled:           request.Enabled,
		MandatoryEscalate: request.MandatoryEscalate,
		FallbackEligible:  request.FallbackEligible,
		Items:             items,
		Actor:             actor,
	})
}

func (h Handler) DeletePolicy(ctx context.Context, organizationID, eventKey string, actor appnotifications.Actor) error {
	return h.Service.DeleteChannelPolicy(ctx, organizationID, eventKey, actor)
}

// ─── 事件级订阅 ────────────────────────────────────────────────────────────

func (h Handler) ListSubscriptions(ctx context.Context, organizationID, userID string) ([]*appnotifications.EventPreferenceDTO, error) {
	return h.Service.ListEventPreferences(ctx, organizationID, userID)
}

func (h Handler) UpdateSubscriptions(ctx context.Context, organizationID, userID string, request UpdateSubscriptionsRequest, actor appnotifications.Actor) error {
	items := make([]appnotifications.EventPreferenceDTO, 0, len(request.Items))
	for _, item := range request.Items {
		items = append(items, appnotifications.EventPreferenceDTO{
			EventType: item.EventType,
			Channel:   item.Channel,
			Enabled:   item.Enabled,
		})
	}
	return h.Service.UpdateEventPreferences(ctx, organizationID, userID, items, actor)
}

func toContentInput(request TemplateContentRequest) appnotifications.TemplateContentInput {
	variables := make([]appnotifications.TemplateVariableDTO, 0, len(request.Variables))
	for _, item := range request.Variables {
		variables = append(variables, appnotifications.TemplateVariableDTO{
			Name:     item.Name,
			Type:     item.Type,
			Required: item.Required,
			Example:  item.Example,
		})
	}
	return appnotifications.TemplateContentInput{
		SubjectTemplate: request.SubjectTemplate,
		BodyTemplate:    request.BodyTemplate,
		Format:          request.Format,
		Variables:       variables,
		SMSTemplateCode: request.SMSTemplateCode,
		LinkPattern:     request.LinkPattern,
	}
}
