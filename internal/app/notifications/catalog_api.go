package notifications

// 事件目录接口（DES-017 / ADR-045）。
//
// 目录只在运行时由 contracts/registries/notification-events.yaml 生成
// （catalog_generated.go），这里只做只读投影，不引入第二份数据。
// 前端模板中心、渠道策略与事件订阅都以本接口为准，不再维护镜像。

// EventCatalogEntryDTO 是一个已登记事件的渠道计划投影。
type EventCatalogEntryDTO struct {
	EventKey         string   `json:"eventKey"`
	Category         string   `json:"category"`
	DefaultChannels  []string `json:"defaultChannels"`
	Mandatory        bool     `json:"mandatory"`
	FallbackEligible bool     `json:"fallbackEligible"`
	TemplateKey      string   `json:"templateKey"`
}

// ListEventCatalog 按注册表顺序返回全部事件目录项。
func (s Service) ListEventCatalog() []*EventCatalogEntryDTO {
	events := RegisteredEvents()
	out := make([]*EventCatalogEntryDTO, 0, len(events))
	for _, eventKey := range events {
		entry, ok := LookupEvent(eventKey)
		if !ok {
			continue
		}
		channels := make([]string, 0, len(entry.DefaultChannels))
		for _, channel := range entry.DefaultChannels {
			channels = append(channels, string(channel))
		}
		out = append(out, &EventCatalogEntryDTO{
			EventKey:         entry.EventType,
			Category:         entry.Category,
			DefaultChannels:  channels,
			Mandatory:        entry.Mandatory,
			FallbackEligible: entry.FallbackEligible,
			TemplateKey:      TemplateKey(entry.EventType),
		})
	}
	return out
}
