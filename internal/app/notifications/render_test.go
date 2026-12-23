package notifications

import (
	"strings"
	"testing"

	domain "github.com/guliangiam/guliangiam/internal/domain/notifications"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestResolveLocaleChain(t *testing.T) {
	cases := []struct {
		name     string
		explicit string
		user     string
		org      []string
		want     string
		source   string
	}{
		{"explicit wins", "ja", "en", []string{"de"}, "ja", "explicit"},
		{"user wins over org", "", "en", []string{"de"}, "en", "user"},
		{"org first supported", "", "", []string{"bogus", "de"}, "de", "organization"},
		{"default zh-CN", "", "", nil, "zh-CN", "default"},
		{"case normalized", "zh-cn", "", nil, "zh-CN", "explicit"},
	}
	for _, testCase := range cases {
		decision := ResolveLocale(testCase.explicit, testCase.user, testCase.org)
		if decision.Locale != testCase.want || decision.Source != testCase.source {
			t.Fatalf("%s: got %s/%s want %s/%s", testCase.name, decision.Locale, decision.Source, testCase.want, testCase.source)
		}
	}
}

func TestTemplateLocaleChainFallsBackToZhCNForTraditionalChinese(t *testing.T) {
	chain := templateLocaleChain("zh-TW")
	if len(chain) != 2 || chain[0] != "zh-TW" || chain[1] != "zh-CN" {
		t.Fatalf("chain = %v", chain)
	}
}

func TestTemplateLocaleChainFallsBackToEnglishThenChinese(t *testing.T) {
	chain := templateLocaleChain("de")
	if len(chain) != 3 || chain[1] != "en" || chain[2] != "zh-CN" {
		t.Fatalf("chain = %v", chain)
	}
}

func TestRenderCanonicalTemplateUsesRegistryText(t *testing.T) {
	out, err := Render(RenderInput{
		EventKey:  "user.password.reset",
		Channel:   ChannelInApp,
		Variables: map[string]any{"username": "alice", "occurredAt": "2026-01-01 10:00:00"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.RenderSource != domain.RenderSourceTemplate {
		t.Fatalf("render source = %s", out.RenderSource)
	}
	if !strings.Contains(out.Content, "alice") {
		t.Fatalf("content = %q", out.Content)
	}
	if out.Subject != "密码已重置" {
		t.Fatalf("subject = %q", out.Subject)
	}
}

func TestRenderMissingVariableIsStrippedNotLeaked(t *testing.T) {
	out, err := Render(RenderInput{
		EventKey: "auth.password.changed",
		Channel:  ChannelEmail,
	})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.Content, "{{") {
		t.Fatalf("unresolved placeholder leaked: %q", out.Content)
	}
	if len(out.Unresolved) == 0 {
		t.Fatal("unresolved placeholders must be reported")
	}
}

func TestRenderEscapesEmailVariables(t *testing.T) {
	out, err := Render(RenderInput{
		EventKey:  "user.password.reset",
		Channel:   ChannelEmail,
		Variables: map[string]any{"username": `<script>alert(1)</script>`, "occurredAt": "now"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.Content, "<script>") {
		t.Fatalf("email content must HTML-escape variables: %q", out.Content)
	}
	if !strings.Contains(out.Content, "&lt;script&gt;") {
		t.Fatalf("expected escaped output: %q", out.Content)
	}
}

func TestRenderInAppNeutralizesAngleBrackets(t *testing.T) {
	out, err := Render(RenderInput{
		EventKey:  "user.password.reset",
		Channel:   ChannelInApp,
		Variables: map[string]any{"username": "<b>x</b>", "occurredAt": "now"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.Content, "<b>") {
		t.Fatalf("in-app content must neutralize tags: %q", out.Content)
	}
}

// 链接校验按 4.14.1 分流：相对路径/协议相对/绝对 URL 三个语义分支是 422
// （调用方改字段即可）；CRLF、反斜杠、禁用 scheme 等注入形态保持 400。
func TestRenderRejectsUnsafeLinksWithSemanticStatus(t *testing.T) {
	cases := []struct {
		name       string
		link       string
		wantCode   apperrors.Code
		wantReason string
	}{
		{"absolute external url lacks leading slash", "https://evil.example.com/x", apperrors.CodeUnprocessableEntity, "link_must_be_relative_path"},
		{"bare data uri lacks leading slash", "data:text/html;base64,xxx", apperrors.CodeUnprocessableEntity, "link_must_be_relative_path"},
		{"bare relative path without slash", "relative/path", apperrors.CodeUnprocessableEntity, "link_must_be_relative_path"},
		{"protocol relative url", "//evil.example.com/x", apperrors.CodeUnprocessableEntity, "protocol_relative_link_forbidden"},
		{"absolute url embedded in slash path", "/redirect?url=https://evil.example.com/x", apperrors.CodeUnprocessableEntity, "absolute_link_forbidden"},
		{"backslash injection stays invalid argument", "/\\evil", apperrors.CodeInvalidArgument, ""},
		{"crlf injection stays invalid argument", "/ok\r\nBcc: victim@example.com", apperrors.CodeInvalidArgument, ""},
		{"embedded forbidden scheme stays invalid argument", "/r?u=javascript:alert(1)", apperrors.CodeInvalidArgument, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Render(RenderInput{
				EventKey:   "tickets.created",
				Channel:    ChannelInApp,
				Variables:  map[string]any{"ticketTitle": "x"},
				LegacyLink: tc.link,
			})
			require.Error(t, err, "link %q must be rejected", tc.link)
			appErr := apperrors.FromError(err)
			require.NotNil(t, appErr)
			assert.Equal(t, tc.wantCode, appErr.Code)
			if tc.wantReason != "" {
				assert.Equal(t, "link", appErr.Meta["field"])
				assert.Equal(t, tc.link, appErr.Meta["value"])
				assert.Equal(t, tc.wantReason, appErr.Meta["reason"])
			} else {
				// 注入形态保持 400 且不附加 422 语义 reason。
				assert.Empty(t, appErr.Meta["reason"])
			}
		})
	}
}

func TestRenderJoinsTrustedBaseAndLink(t *testing.T) {
	out, err := Render(RenderInput{
		EventKey:   "tickets.created",
		Channel:    ChannelInApp,
		Variables:  map[string]any{"ticketTitle": "x"},
		LegacyLink: "/tickets/1",
		LinkBase:   "https://iam.example.com",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.Content, "https://iam.example.com/tickets/1") {
		t.Fatalf("content = %q", out.Content)
	}
}

func TestRenderTruncatesSMSAndReportsIt(t *testing.T) {
	long := strings.Repeat("字", 600)
	out, err := Render(RenderInput{
		EventKey:  "user.password.reset",
		Channel:   ChannelSMS,
		Variables: map[string]any{"username": long, "occurredAt": "now"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !out.Truncated {
		t.Fatal("expected truncation flag")
	}
	if len([]rune(out.Content)) > smsMaxRunes+1 {
		t.Fatalf("content length = %d", len([]rune(out.Content)))
	}
	if out.Subject != "" {
		t.Fatalf("sms must not carry a subject, got %q", out.Subject)
	}
}

func TestRenderLegacyFallbackRequiresTitleAndContent(t *testing.T) {
	// 广播模板使用 {{title}}/{{content}}；缺变量时占位被剥离，正文为空即渲染失败，
	// 必须显式报错而不是发出一条空消息。
	if _, err := Render(RenderInput{EventKey: "notifications.broadcast.sent", Channel: ChannelInApp}); err == nil {
		t.Fatal("expected rendering failure when the broadcast body is empty")
	}
}

func TestRenderLegacySourceMarkedForNonTemplateEvents(t *testing.T) {
	version := &domain.TemplateVersion{
		ID:           "v1",
		BodyTemplate: "",
		Format:       "text",
	}
	out, err := Render(RenderInput{
		EventKey:      "notifications.broadcast.sent",
		Channel:       ChannelEmail,
		LegacyTitle:   "维护通知",
		LegacyContent: "系统将于今晚维护",
		Version:       version,
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.RenderSource != domain.RenderSourceLegacy {
		t.Fatalf("render source = %s, want legacy", out.RenderSource)
	}
}

func TestRenderTemplateVersionImmutableWhitelist(t *testing.T) {
	version := &domain.TemplateVersion{
		ID:              "v1",
		SubjectTemplate: "Hi {{name}}",
		BodyTemplate:    "Body {{name}} / {{extra}}",
		Format:          "text",
		Variables: []domain.TemplateVariable{
			{Name: "name", Type: "string", Required: true},
		},
	}
	out, err := Render(RenderInput{
		EventKey:  "tickets.created",
		Channel:   ChannelInApp,
		Variables: map[string]any{"name": "alice", "extra": "ignored"},
		Version:   version,
	})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.Content, "ignored") {
		t.Fatalf("variables outside the whitelist must be ignored: %q", out.Content)
	}
	if out.TemplateVersionID != "v1" {
		t.Fatalf("template version = %q", out.TemplateVersionID)
	}
}

func TestRenderTemplateVersionMissingRequiredVariableFails(t *testing.T) {
	version := &domain.TemplateVersion{
		ID:           "v1",
		BodyTemplate: "Body {{name}}",
		Format:       "text",
		Variables: []domain.TemplateVariable{
			{Name: "name", Type: "string", Required: true},
		},
	}
	if _, err := Render(RenderInput{
		EventKey: "tickets.created",
		Channel:  ChannelInApp,
		Version:  version,
	}); err == nil {
		t.Fatal("missing required variable must fail rendering")
	}
}
