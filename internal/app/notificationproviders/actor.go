package notificationproviders

import "sort"

// Actor 是管理面写操作的来源证据（DES-010 §12.2 / G-12）。
//
// 旧实现在审计记录里写空 ip/ua/requestID/traceID 且 actor 为空，导致「写了审计
// 但不可用」。传输层负责从 requestmeta 与会话回填，应用层只负责透传。
type Actor struct {
	ID        string
	IP        string
	UserAgent string
	Surface   string
	RequestID string
	TraceID   string
}

// auditFields 返回审计 Record 需要的请求证据（顺序与 embedAuditEvent 一致）。
func (a Actor) auditFields() (ip, userAgent, surface, requestID, traceID string) {
	return a.IP, a.UserAgent, a.Surface, a.RequestID, a.TraceID
}

// auditSecretNames 返回本次写入的凭据键名（排序稳定）。
// 审计只记录键名，用于回答「改了哪些凭据」，绝不落明文或密文。
func auditSecretNames(secrets map[string]string) []string {
	names := make([]string, 0, len(secrets))
	for name := range secrets {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// patchedProviderFields 返回本次 PATCH 触及的字段名（只记名字，不记值）。
func patchedProviderFields(command PatchNotificationProviderCommand) []string {
	fields := make([]string, 0, 6)
	if command.Name != nil {
		fields = append(fields, "name")
	}
	if command.ProviderType != nil {
		fields = append(fields, "providerType")
	}
	if command.WebhookURL != nil {
		fields = append(fields, "webhookUrl")
	}
	if command.AccessToken != nil {
		fields = append(fields, "accessToken")
	}
	if command.Config != nil {
		fields = append(fields, "config")
	}
	if command.IsEnabled != nil {
		fields = append(fields, "isEnabled")
	}
	return fields
}
