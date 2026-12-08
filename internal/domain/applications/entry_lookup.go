package applications

import "context"

// ApplicationEntryMatch 是一次「只凭应用 slug」的入口定位候选。
//
// 只带标识列，不带配置列：匿名入口解析需要的是「这个 slug 落在哪个组织」，
// 命中后再由调用方按 organization_id 走既有聚合读取取投影，避免为匿名面新开
// 一条宽字段读取口。
type ApplicationEntryMatch struct {
	ApplicationID    string
	OrganizationID   string
	ApplicationSlug  string
	OrganizationSlug string
}

// SlugEntryReader 是匿名登录入口解析用的窄读取。
//
// 它刻意独立于 Repository（与 organizations.SessionPolicyReader 同一模式）：
// 既有 fake 与未实现方言的仓储保持可编译，调用方在能力缺失时退回组织+应用解析。
// 实现必须是跨组织的（调用方运行在 System 只读作用域）并按 limit 截断，
// 让上层能区分「唯一命中」「同名歧义」「不存在」。
type SlugEntryReader interface {
	FindEntryByApplicationSlug(ctx context.Context, slug string, limit int) ([]ApplicationEntryMatch, error)
}
