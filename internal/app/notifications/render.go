package notifications

import (
	"encoding/json"
	"fmt"
	"html"
	"strings"
	"time"
	"unicode"

	domain "github.com/guliangiam/guliangiam/internal/domain/notifications"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/guliangiam/guliangiam/internal/platform/i18n"
)

// 渲染层：把「事件键 + 变量 + 渠道 + locale」变成可投递的标题/正文。
//
// 设计约束（DES-017 §5）：
//   1. 模板解析顺序：租户已发布 → 平台已发布（DB）→ 注册表规范模板 → 调用方 legacy；
//      只有「无 published 模板」才允许回退 legacy，渲染/校验失败必须显式报错。
//   2. 变量走白名单：多传的变量被忽略，少传必填变量直接失败，避免发出错误文案。
//   3. 变量按渠道转义：HTML 上下文转义、纯文本剥离控制字符、短信按计费长度截断。
//   4. 链接只能是受信基址下的相对路径，拒绝绝对外部 URL、javascript:、data: 与开放重定向。

const (
	// smsMaxRunes 是单条短信正文的渲染上限（按 UCS-2 计费长度保守取值）。
	smsMaxRunes = 480
	// inappSubjectMaxRunes 是站内信标题上限。
	inappSubjectMaxRunes = 200
)

// RenderInput 是一次渲染请求。
type RenderInput struct {
	EventKey string
	Channel  Channel
	Locale   string
	// Variables 是调用方传入的变量（未白名单化的原始集合）。
	Variables map[string]any
	// LegacyTitle/LegacyContent 是兼容窗口内调用方自带的文案。
	LegacyTitle   string
	LegacyContent string
	// PreferLegacy 表示调用方显式提供了完整文案（管理面直发/测试发送），
	// 此时调用方内容优先于注册表规范模板；未提供完整文案时仍走模板链。
	PreferLegacy bool
	// LegacyLink 是调用方自带的相对路径（兼容窗口）。
	LegacyLink string
	// Version 是已解析到的数据库模板版本（可为 nil）。
	Version *domain.TemplateVersion
	// LinkBase 是受信链接基址（如 https://iam.example.com）。
	LinkBase string
}

// RenderOutput 是渲染结果与可解释的元数据。
type RenderOutput struct {
	Subject           string
	Content           string
	RenderSource      domain.RenderSource
	TemplateVersionID string
	TemplateLocale    string
	// Variables 是实际参与渲染的变量快照（白名单过滤后），写入台账便于排查。
	Variables map[string]any
	// Truncated 表示短信正文被截断（需要告警，不得静默）。
	Truncated bool
	// Unresolved 是渲染后仍未解析的占位名（模板/调用方缺变量）。
	Unresolved []string
}

// stripUnresolvedPlaceholders 移除残留的 {{name}} 占位并返回其名字。
func stripUnresolvedPlaceholders(text string) (string, []string) {
	if !strings.Contains(text, "{{") {
		return text, nil
	}
	var names []string
	cleaned := catalogVarPattern.ReplaceAllStringFunc(text, func(match string) string {
		groups := catalogVarPattern.FindStringSubmatch(match)
		if len(groups) == 2 {
			names = append(names, groups[1])
		}
		return ""
	})
	return cleaned, names
}

// Render 按渠道语义渲染一条通知。失败即返回错误：调用方必须放弃入队，
// 不允许把错误文案发出去（DES-017 §5.4）。
func Render(input RenderInput) (*RenderOutput, error) {
	out := &RenderOutput{Variables: map[string]any{}}

	// 管理面直发/测试发送由操作者显式提供标题与正文：这类调用没有业务变量，
	// 若仍按注册表模板渲染，未带 variables 的合法请求会被判 400。显式内容优先。
	if input.PreferLegacy && strings.TrimSpace(input.LegacyContent) != "" {
		return renderLegacy(input)
	}

	subjectTemplate := ""
	bodyTemplate := ""
	linkPattern := ""
	var whitelist []domain.TemplateVariable

	switch {
	case input.Version != nil:
		subjectTemplate = input.Version.SubjectTemplate
		bodyTemplate = input.Version.BodyTemplate
		linkPattern = input.Version.LinkPattern
		whitelist = input.Version.Variables
		out.RenderSource = domain.RenderSourceTemplate
		out.TemplateVersionID = input.Version.ID
		out.TemplateLocale = input.Locale
	default:
		entry, ok := LookupEvent(input.EventKey)
		if !ok {
			return nil, apperrors.NewInvalidArgumentf("notification event %q is not registered", input.EventKey)
		}
		subjectTemplate = entry.TitleTemplate
		bodyTemplate = entry.ContentTemplate
		// 注册表模板没有变量类型信息，按规范文案中出现的占位推导白名单。
		for _, name := range CatalogCanonicalVariables(input.EventKey) {
			whitelist = append(whitelist, domain.TemplateVariable{Name: name, Type: "string"})
		}
		out.RenderSource = domain.RenderSourceTemplate
	}

	// legacy 回退只在「注册表也没有规范模板」时发生；当前注册表覆盖全部事件，
	// 因此 legacy 仅用于注册表外的历史调用（例如管理面直发）。
	if strings.TrimSpace(bodyTemplate) == "" && strings.TrimSpace(subjectTemplate) == "" {
		return renderLegacy(input)
	}

	values, err := buildVariableValues(whitelist, input.Variables, input.EventKey)
	if err != nil {
		return nil, err
	}
	out.Variables = values.raw

	subject := substituteVariables(subjectTemplate, values.escaped, input.Channel)
	body := substituteVariables(bodyTemplate, values.escaped, input.Channel)
	// 模板里仍残留 {{x}} 说明变量未提供或模板写错：保留占位语法会把它发出去，
	// 因此剥离并记录，供日志与收敛指标发现问题。
	subject, unresolvedSubject := stripUnresolvedPlaceholders(subject)
	body, unresolvedBody := stripUnresolvedPlaceholders(body)
	out.Unresolved = append(unresolvedSubject, unresolvedBody...)

	if link, linkErr := resolveTrustedLink(linkPattern, input.LegacyLink, input.LinkBase); linkErr != nil {
		return nil, linkErr
	} else if link != "" {
		body = joinLink(body, link, input.Channel)
	}

	return finishRender(input.Channel, subject, body, out)
}

// renderLegacy 处理无模板的兼容路径：调用方自带标题正文，标记 legacy。
func renderLegacy(input RenderInput) (*RenderOutput, error) {
	title := strings.TrimSpace(input.LegacyTitle)
	body := strings.TrimSpace(input.LegacyContent)
	// 短信没有标题字段，调用方只给正文是合法请求。
	if body == "" || (title == "" && input.Channel != ChannelSMS) {
		return nil, apperrors.NewInvalidArgumentf(
			"notification event %q has no template; title and content are required", input.EventKey)
	}
	link, err := resolveTrustedLink("", input.LegacyLink, input.LinkBase)
	if err != nil {
		return nil, err
	}
	if link != "" {
		body = joinLink(body, link, input.Channel)
	}
	out := &RenderOutput{
		RenderSource: domain.RenderSourceLegacy,
		Variables:    map[string]any{},
	}
	return finishRender(input.Channel, title, body, out)
}

type variableValues struct {
	// raw 是白名单过滤后的变量快照（写台账）。
	raw map[string]any
	// escaped 是已按渠道转义的替换值。
	escaped map[string]string
}

// buildVariableValues 按白名单校验必填变量并生成渠道转义后的替换值。
func buildVariableValues(whitelist []domain.TemplateVariable, provided map[string]any, eventKey string) (*variableValues, error) {
	values := &variableValues{raw: map[string]any{}, escaped: map[string]string{}}
	if len(whitelist) == 0 {
		return values, nil
	}
	for _, variable := range whitelist {
		name := strings.TrimSpace(variable.Name)
		if name == "" {
			continue
		}
		value, ok := provided[name]
		text := ""
		if ok && value != nil {
			text = stringifyVariable(value)
		}
		if strings.TrimSpace(text) == "" {
			if variable.Required {
				return nil, apperrors.NewInvalidArgumentf(
					"notification variable %q is required for event %q", name, eventKey)
			}
			continue
		}
		values.raw[name] = value
		values.escaped[name] = text
	}
	return values, nil
}

func stringifyVariable(value any) string {
	switch typed := value.(type) {
	case string:
		return typed
	case time.Time:
		return typed.Format("2006-01-02 15:04:05")
	case bool:
		if typed {
			return "true"
		}
		return "false"
	case json.Number:
		return typed.String()
	case float64:
		// JSON 解码后的整数不应该显示成 1e+06。
		if typed == float64(int64(typed)) {
			return fmt.Sprintf("%d", int64(typed))
		}
		return fmt.Sprintf("%v", typed)
	case nil:
		return ""
	default:
		return fmt.Sprintf("%v", typed)
	}
}

// substituteVariables 替换 {{name}} 并对替换值做渠道转义。未在白名单中的占位
// 保持原样（模板写错应被评审门禁发现，而不是运行期静默吞掉）。
func substituteVariables(template string, values map[string]string, channel Channel) string {
	if template == "" {
		return ""
	}
	return catalogVarPattern.ReplaceAllStringFunc(template, func(match string) string {
		groups := catalogVarPattern.FindStringSubmatch(match)
		if len(groups) != 2 {
			return match
		}
		value, ok := values[groups[1]]
		if !ok {
			return match
		}
		return escapeForChannel(channel, value)
	})
}

// escapeForChannel 按渠道语义转义单个变量值。
//
//	email      → HTML 转义（邮件正文按 HTML 上下文处理，变量不得注入标签）
//	inapp      → 剥离 HTML 尖括号类注入，保留受限 markdown 字符
//	sms        → 纯文本，剥离控制字符
//	IM 渠道    → 同 inapp（markdown 子集）
func escapeForChannel(channel Channel, value string) string {
	switch channel {
	case ChannelEmail:
		return html.EscapeString(value)
	case ChannelSMS:
		return sanitizePlainText(value)
	case ChannelInApp:
		return sanitizeInAppText(value)
	default:
		return sanitizeInAppText(value)
	}
}

// sanitizePlainText 剥离控制字符（保留换行），用于纯文本渠道。
func sanitizePlainText(value string) string {
	var builder strings.Builder
	builder.Grow(len(value))
	for _, char := range value {
		switch {
		case char == '\n':
			builder.WriteRune(char)
		case char == '\r':
			continue
		case unicode.IsControl(char):
			continue
		default:
			builder.WriteRune(char)
		}
	}
	return builder.String()
}

// sanitizeInAppText 在纯文本基础上把可能被解析成标签的尖括号替换掉，
// 但保留 markdown 的 * _ ` [ ] ( ) 字符。
func sanitizeInAppText(value string) string {
	plain := sanitizePlainText(value)
	replacer := strings.NewReplacer("<", "&lt;", ">", "&gt;")
	return replacer.Replace(plain)
}

// resolveTrustedLink 校验并拼接受信链接。
//
// 规则：只接受以单个 "/" 开头的相对路径；拒绝 "//"（协议相对 URL）、任何 scheme
// （javascript:/data:/http:）、反斜杠、CR/LF 与白名单外字符。非法链接是**渲染期
// 失败**而不是降级，避免把开放重定向发出去。
func resolveTrustedLink(pattern, legacyLink, base string) (string, error) {
	raw := strings.TrimSpace(pattern)
	if raw == "" {
		raw = strings.TrimSpace(legacyLink)
	}
	if raw == "" {
		return "", nil
	}
	// link_pattern 可以是绝对受信基址下的路径模板，这里只允许路径部分。
	if idx := strings.Index(raw, "{{link}}"); idx >= 0 {
		raw = raw[:idx]
	}
	if err := validateRelativeLink(raw); err != nil {
		return "", err
	}
	base = strings.TrimRight(strings.TrimSpace(base), "/")
	if base == "" {
		return raw, nil
	}
	return base + raw, nil
}

func validateRelativeLink(link string) error {
	if link == "" {
		return apperrors.NewInvalidArgument("notification link is empty")
	}
	if strings.ContainsAny(link, "\r\n\t\\") {
		return apperrors.NewInvalidArgumentf("notification link %q contains forbidden characters", link)
	}
	if !strings.HasPrefix(link, "/") {
		// 422 语义分支（开发规范 4.14.1）：链接可解析但不满足「单斜杠相对路径」
		// 规则；调用方改成相对路径即可。区别于 CRLF/反斜杠等注入形态（上方 400）。
		return apperrors.NewWithMeta(apperrors.CodeUnprocessableEntity,
			fmt.Sprintf("notification link %q must be a relative path", link),
			map[string]any{
				detailKeyField:  detailFieldLink,
				detailKeyValue:  link,
				detailKeyReason: "link_must_be_relative_path",
				"expected":      "relative path starting with a single '/'",
			})
	}
	if strings.HasPrefix(link, "//") {
		// 422 语义分支：协议相对 URL（//host）会继承当前协议并指向外域，
		// 改成单斜杠站内路径即可。
		return apperrors.NewWithMeta(apperrors.CodeUnprocessableEntity,
			fmt.Sprintf("notification link %q must not be protocol-relative", link),
			map[string]any{
				detailKeyField:  detailFieldLink,
				detailKeyValue:  link,
				detailKeyReason: "protocol_relative_link_forbidden",
			})
	}
	lowered := strings.ToLower(link)
	for _, scheme := range []string{"javascript:", "data:", "vbscript:", "file:"} {
		if strings.Contains(lowered, scheme) {
			// 注入形态保持 400：禁用 scheme 属于不可接受的输入内容，而非可通过
			// 调整字段满足的业务规则（开发规范 4.14.1 口径）。
			return apperrors.NewInvalidArgumentf("notification link %q uses a forbidden scheme", link)
		}
	}
	if strings.Contains(link, "://") {
		// 422 语义分支：以斜杠开头但内嵌绝对 URL（如 /redirect?to=https://…），
		// 属于跨字段/格式矛盾；调用方移除绝对地址即可。
		return apperrors.NewWithMeta(apperrors.CodeUnprocessableEntity,
			fmt.Sprintf("notification link %q must not be absolute", link),
			map[string]any{
				detailKeyField:  detailFieldLink,
				detailKeyValue:  link,
				detailKeyReason: "absolute_link_forbidden",
			})
	}
	return nil
}

// joinLink 按渠道形态拼接链接：短信只放裸链接，其余用换行分隔。
func joinLink(body, link string, channel Channel) string {
	body = strings.TrimRight(body, "\n")
	if body == "" {
		return link
	}
	if channel == ChannelSMS {
		return body + " " + link
	}
	return body + "\n\n" + link
}

// finishRender 做渠道长度约束并返回结果。
func finishRender(channel Channel, subject, body string, out *RenderOutput) (*RenderOutput, error) {
	out.Subject = subject
	out.Content = body
	switch channel {
	case ChannelSMS:
		// 短信没有标题，正文按计费长度截断并显式标记（不静默丢字段）。
		out.Subject = ""
		trimmed := []rune(body)
		if len(trimmed) > smsMaxRunes {
			out.Content = string(trimmed[:smsMaxRunes]) + "…"
			out.Truncated = true
		}
	case ChannelInApp:
		trimmed := []rune(out.Subject)
		if len(trimmed) > inappSubjectMaxRunes {
			out.Subject = string(trimmed[:inappSubjectMaxRunes])
		}
	}
	if strings.TrimSpace(out.Subject) == "" && channel != ChannelSMS && channel != ChannelInApp {
		// 邮件与 IM 卡片必须有标题，否则渠道侧会拒收。
		return nil, apperrors.NewInvalidArgumentf("notification subject is empty for channel %s", channel)
	}
	if strings.TrimSpace(out.Content) == "" {
		return nil, apperrors.NewInvalidArgument("notification content is empty after rendering")
	}
	return out, nil
}

// ─── locale 解析 ────────────────────────────────────────────────────────────

// LocaleDecision 是一次 locale 裁决的可解释结果。
type LocaleDecision struct {
	// Locale 是最终采用的 locale。
	Locale string
	// Source 记录命中来源：explicit | user | organization | default。
	Source string
	// Chain 是模板回退链（首个命中即用），含 Locale 自身。
	Chain []string
}

// ResolveLocale 实现 locale 解析链：显式指定 → 用户资料 → 组织语言首项 → zh-CN。
// 非法或不支持的语言不报错，沿链回落（DES-017 §5.2）。
func ResolveLocale(explicit, userLocale string, organizationLocales []string) LocaleDecision {
	if locale, ok := supportedLocale(explicit); ok {
		return LocaleDecision{Locale: locale, Source: "explicit", Chain: templateLocaleChain(locale)}
	}
	if locale, ok := supportedLocale(userLocale); ok {
		return LocaleDecision{Locale: locale, Source: "user", Chain: templateLocaleChain(locale)}
	}
	for _, candidate := range organizationLocales {
		if locale, ok := supportedLocale(candidate); ok {
			return LocaleDecision{Locale: locale, Source: "organization", Chain: templateLocaleChain(locale)}
		}
	}
	return LocaleDecision{Locale: "zh-CN", Source: "default", Chain: templateLocaleChain("zh-CN")}
}

func supportedLocale(value string) (string, bool) {
	candidate := strings.TrimSpace(value)
	if candidate == "" {
		return "", false
	}
	// 统一大小写（zh-cn → zh-CN）：模板 locale 的 CHECK 约束使用规范写法，
	// 而 i18n 的受支持判定是大小写敏感的。
	for _, supported := range i18n.SupportedLanguages {
		if strings.EqualFold(supported, candidate) {
			return supported, true
		}
	}
	return "", false
}

// templateLocaleChain 生成模板回退链：zh-TW 优先回退 zh-CN（同文字系统），
// 其余语言回退 en，最后兜底 zh-CN。
func templateLocaleChain(locale string) []string {
	chain := []string{locale}
	appendIfMissing := func(value string) {
		for _, existing := range chain {
			if existing == value {
				return
			}
		}
		chain = append(chain, value)
	}
	if locale == "zh-TW" {
		appendIfMissing("zh-CN")
	} else {
		appendIfMissing("en")
	}
	appendIfMissing("zh-CN")
	return chain
}
