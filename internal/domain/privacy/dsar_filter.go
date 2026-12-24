package privacy

import (
	"strings"

	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

// DsarListFilter 是 DSAR 列表的服务端白名单筛选条件。
//
// 它只承载等值枚举与关键字匹配，不含排序：排序字段/方向属于列表查询契约，
// 由基础设施层的 platform/sorting 白名单解析（与 users/records 列表同一套
// 4.8.1 契约：白名单外字段返回 422，ORDER BY 追加唯一键兜底）。
//
// 所有字符串在 NewDsarListFilter 中完成 trim 与枚举校验；仓储只把它翻译成
// 参数化 SQL，绝不直接拼接外部输入。零值表示不施加该条件。
type DsarListFilter struct {
	State       string
	RequestType string
	SubjectType string
	Keyword     string
}

// maxDsarKeywordRunes 限制关键字长度：它是 ILIKE 子串参数而非全文检索，
// 过长输入既无业务意义也会放大扫描成本。
const maxDsarKeywordRunes = 100

// NewDsarListFilter 归一化并校验列表筛选参数。空字符串表示“不按该维度筛选”；
// 非空值必须落在 DSAR 状态/类型闭集内，违反者返回 422 并携带字段级 allowed
// 元数据，调用方改参数即可成功（不是 400 语法错误）。
func NewDsarListFilter(state, requestType, subjectType, keyword string) (DsarListFilter, error) {
	filter := DsarListFilter{
		State:       strings.TrimSpace(state),
		RequestType: strings.TrimSpace(requestType),
		SubjectType: strings.TrimSpace(subjectType),
		Keyword:     strings.TrimSpace(keyword),
	}
	if filter.State != "" && !contains(states, filter.State) {
		return DsarListFilter{}, apperrors.NewWithMeta(apperrors.CodeUnprocessableEntity, "invalid state filter",
			newMeta("state").Value(filter.State).Allowed(states).Meta())
	}
	if filter.RequestType != "" && !contains(requestTypes, filter.RequestType) {
		return DsarListFilter{}, apperrors.NewWithMeta(apperrors.CodeUnprocessableEntity, "invalid requestType filter",
			newMeta("requestType").Value(filter.RequestType).Allowed(requestTypes).Meta())
	}
	if filter.SubjectType != "" && !contains(subjectTypes, filter.SubjectType) {
		return DsarListFilter{}, apperrors.NewWithMeta(apperrors.CodeUnprocessableEntity, "invalid subjectType filter",
			newMeta("subjectType").Value(filter.SubjectType).Allowed(subjectTypes).Meta())
	}
	if len([]rune(filter.Keyword)) > maxDsarKeywordRunes {
		return DsarListFilter{}, apperrors.NewWithMeta(apperrors.CodeUnprocessableEntity, "keyword is too long",
			newMeta("keyword").Value(filter.Keyword).Meta())
	}
	return filter, nil
}

// IsEmpty 报告是否没有任何筛选条件（仓储可走最简 count/list SQL）。
func (f DsarListFilter) IsEmpty() bool {
	return f.State == "" && f.RequestType == "" && f.SubjectType == "" && f.Keyword == ""
}

// KeywordLikePattern 把关键字转义为可安全绑定到 ILIKE 的子串模式（%kw%）。
// 反斜杠先转义，再转义 % 与 _，避免调用方输入被当成通配符；返回值始终作为
// 绑定参数传递，不进入 SQL 文本。空关键字返回空串。
func (f DsarListFilter) KeywordLikePattern() string {
	if f.Keyword == "" {
		return ""
	}
	escaped := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(f.Keyword)
	return "%" + escaped + "%"
}
