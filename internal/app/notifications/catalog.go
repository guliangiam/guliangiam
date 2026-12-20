package notifications

import (
	"regexp"
	"sort"
	"strings"

	domain "github.com/guliangiam/guliangiam/internal/domain/notifications"
)

// CatalogEntry 是一个已登记通知事件的运行时元数据投影，由
// scripts/gen_notification_catalog.py 从 contracts/registries/notification-events.yaml
// 生成（见 catalog_generated.go）。本文件只放查询与派生逻辑，不放数据。
type CatalogEntry struct {
	EventType        string
	Category         string
	TemplateKey      string
	DefaultChannels  []Channel
	Mandatory        bool
	FallbackEligible bool
	TitleTemplate    string
	ContentTemplate  string
	Recipients       []string
	AllowReply       bool
}

var catalogIndex = func() map[string]CatalogEntry {
	index := make(map[string]CatalogEntry, len(catalogEntries))
	for _, entry := range catalogEntries {
		index[entry.EventType] = entry
	}
	return index
}()

// catalogVarPattern 匹配规范文案中的 {{variable}} 占位。
var catalogVarPattern = regexp.MustCompile(`\{\{\s*([a-zA-Z][a-zA-Z0-9_]*)\s*\}\}`)

// LookupEvent returns the registered catalog entry for one event key.
func LookupEvent(eventKey string) (CatalogEntry, bool) {
	entry, ok := catalogIndex[strings.TrimSpace(eventKey)]
	return entry, ok
}

// IsRegisteredEvent reports whether eventKey is declared in the registry.
// Publishing an unregistered key is rejected (422) instead of silently
// delivering nothing.
func IsRegisteredEvent(eventKey string) bool {
	_, ok := LookupEvent(eventKey)
	return ok
}

// RegisteredEvents lists every registered event key in registry order.
func RegisteredEvents() []string {
	out := make([]string, 0, len(catalogEntries))
	for _, entry := range catalogEntries {
		out = append(out, entry.EventType)
	}
	return out
}

// EventCategory returns the registered category, or "" for unknown keys.
func EventCategory(eventKey string) string {
	if entry, ok := LookupEvent(eventKey); ok {
		return entry.Category
	}
	return ""
}

// DefaultChannels returns the ordered L1 default channel plan (a copy: callers
// must never mutate the catalog).
func DefaultChannels(eventKey string) []Channel {
	entry, ok := LookupEvent(eventKey)
	if !ok {
		return nil
	}
	return entry.DefaultChannels
}

// IsMandatoryEvent reports whether the event is a mandatory-delivery category.
// Mandatory skips user opt-out but never skips rate limits or channel feedback
// suppressions (bounce/complaint/admin block).
func IsMandatoryEvent(eventKey string) bool {
	entry, ok := LookupEvent(eventKey)
	return ok && entry.Mandatory
}

// FallbackEligible reports whether terminal failure may escalate across
// channels for this event.
func FallbackEligible(eventKey string) bool {
	entry, ok := LookupEvent(eventKey)
	return ok && entry.FallbackEligible
}

// TemplateKey returns the template identity for an event. Multiple events may
// deliberately share one template, so this is not always the event key.
func TemplateKey(eventKey string) string {
	if entry, ok := LookupEvent(eventKey); ok && entry.TemplateKey != "" {
		return entry.TemplateKey
	}
	return strings.TrimSpace(eventKey)
}

// CatalogCategoryChannels is unused by the delivery path but kept internal:
// category-scoped tenant policies ("auth.*") resolve against the union of
// channels declared by events in that category, so a tenant cannot widen the
// platform plan to a channel no event in the category ever uses.
func CatalogCategoryChannels(category string) []Channel {
	seen := map[Channel]bool{}
	out := make([]Channel, 0, len(domain.SupportedChannels))
	for _, entry := range catalogEntries {
		if entry.Category != category {
			continue
		}
		for _, channel := range entry.DefaultChannels {
			if seen[channel] {
				continue
			}
			seen[channel] = true
			out = append(out, channel)
		}
	}
	return out
}

// CatalogCanonicalVariables returns the sorted distinct {{variable}} names used
// by the registry canonical title/content of one event. It is the fallback
// variable whitelist used when no DB template version is published.
func CatalogCanonicalVariables(eventKey string) []string {
	entry, ok := LookupEvent(eventKey)
	if !ok {
		return nil
	}
	seen := map[string]bool{}
	for _, match := range catalogVarPattern.FindAllStringSubmatch(entry.TitleTemplate+" "+entry.ContentTemplate, -1) {
		seen[match[1]] = true
	}
	names := make([]string, 0, len(seen))
	for name := range seen {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}
