package notification

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPushWebhookNotifiersRejectInvalidSuccessBodies(t *testing.T) {
	for _, tc := range []struct {
		name     string
		notifier func() Provider
	}{
		{name: "dingtalk", notifier: func() Provider { return NewDingTalkNotifier() }},
		{name: "lark", notifier: func() Provider { return NewLarkNotifier() }},
		{name: "wecom", notifier: func() Provider { return NewWeComNotifier() }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, body := range []string{"", "<html>gateway error</html>", `{"code":`, `{}`} {
				t.Run(body, func(t *testing.T) {
					notifier := tc.notifier()
					switch typed := notifier.(type) {
					case *DingTalkNotifier:
						typed.HTTPClient = newTestClient(func(*http.Request) *http.Response {
							return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}
						})
					case *LarkNotifier:
						typed.HTTPClient = newTestClient(func(*http.Request) *http.Response {
							return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}
						})
					case *WeComNotifier:
						typed.HTTPClient = newTestClient(func(*http.Request) *http.Response {
							return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}
						})
					}
					notification := makeNotif()
					notification.Recipient = "https://provider.example.com/webhook?token=synthetic"
					require.Error(t, notifier.Send(context.Background(), notification))
				})
			}
		})
	}
}

func TestPushWebhookNotifiersRejectResponseReadErrors(t *testing.T) {
	const secret = "synthetic-read-error-must-not-leak"
	for _, tc := range []struct {
		name     string
		body     string
		notifier func() Provider
	}{
		{name: "dingtalk", body: `{"errcode":0}`, notifier: func() Provider { return NewDingTalkNotifier() }},
		{name: "lark", body: `{"code":0}`, notifier: func() Provider { return NewLarkNotifier() }},
		{name: "wecom", body: `{"errcode":0}`, notifier: func() Provider { return NewWeComNotifier() }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			notifier := tc.notifier()
			client := newTestClient(func(*http.Request) *http.Response {
				body := io.NopCloser(io.MultiReader(strings.NewReader(tc.body), responseErrorReader{err: errors.New(secret)}))
				return &http.Response{StatusCode: http.StatusOK, Body: body}
			})
			switch typed := notifier.(type) {
			case *DingTalkNotifier:
				typed.HTTPClient = client
			case *LarkNotifier:
				typed.HTTPClient = client
			case *WeComNotifier:
				typed.HTTPClient = client
			}
			notification := makeNotif()
			notification.Recipient = "https://provider.example.com/webhook?token=synthetic"
			err := notifier.Send(context.Background(), notification)
			require.Error(t, err)
			assert.Contains(t, err.Error(), tc.name)
			assert.NotContains(t, err.Error(), secret)
		})
	}
}

type responseErrorReader struct{ err error }

func (r responseErrorReader) Read([]byte) (int, error) { return 0, r.err }

func TestProviderBusinessErrorDoesNotExposeResponseMessage(t *testing.T) {
	const secret = "synthetic-secret-must-not-leak"
	err := checkProviderCodeBody("dingtalk", `{"errcode":310000,"errmsg":"`+secret+`"}`)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "errcode=310000")
	assert.NotContains(t, err.Error(), secret)
}

const testProviderResponseBodyLimit = 1 << 20

type providerResponseCase struct {
	name          string
	newNotifier   func(*http.Client) Provider
	status        int
	secretBody    string
	wantErrorPart string
	targetPath    string
}

func providerResponseCases() []providerResponseCase {
	return []providerResponseCase{
		{
			name: "dingtalk", status: http.StatusOK, secretBody: `{"errcode":310000,"errmsg":"synthetic-secret-must-not-leak"}`, wantErrorPart: "errcode=310000",
			newNotifier: func(client *http.Client) Provider { n := NewDingTalkNotifier(); n.HTTPClient = client; return n },
		},
		{
			name: "lark", status: http.StatusOK, secretBody: `{"code":19021,"msg":"synthetic-secret-must-not-leak"}`, wantErrorPart: "code=19021",
			newNotifier: func(client *http.Client) Provider { n := NewLarkNotifier(); n.HTTPClient = client; return n },
		},
		{
			name: "wecom", status: http.StatusOK, secretBody: `{"errcode":93000,"errmsg":"synthetic-secret-must-not-leak"}`, wantErrorPart: "errcode=93000",
			newNotifier: func(client *http.Client) Provider { n := NewWeComNotifier(); n.HTTPClient = client; return n },
		},
		{
			name: "matrix", status: http.StatusBadRequest, secretBody: `{"error":"synthetic-secret-must-not-leak"}`, wantErrorPart: "400",
			newNotifier: func(client *http.Client) Provider {
				n := NewMatrixNotifier("https://matrix.example.com", "synthetic-token")
				n.HTTPClient = client
				return n
			},
		},
		{
			name: "viber", status: http.StatusOK, secretBody: `{"status":6,"status_message":"synthetic-secret-must-not-leak"}`, wantErrorPart: "status=6",
			newNotifier: func(client *http.Client) Provider {
				n := NewViberNotifierWithConfig("synthetic-token", "sender")
				n.HTTPClient = client
				return n
			},
		},
		{
			name: "opsgenie", status: http.StatusBadRequest, secretBody: `{"error":"synthetic-secret-must-not-leak"}`, wantErrorPart: "400",
			newNotifier: func(client *http.Client) Provider {
				n := NewOpsGenieNotifierWithConfig("synthetic-key", "https://opsgenie.example.com/alerts")
				n.HTTPClient = client
				return n
			},
		},
		{
			name: "reddit", status: http.StatusBadRequest, secretBody: `{"error":"synthetic-secret-must-not-leak"}`, wantErrorPart: "400",
			newNotifier: func(client *http.Client) Provider {
				n := NewRedditNotifierWithConfig("synthetic-token", "synthetic-id", "synthetic-secret", "synthetic-user")
				n.HTTPClient = client
				return n
			},
		},
		{
			name: "wechat_official_token", status: http.StatusOK, secretBody: `{"errcode":40013,"errmsg":"synthetic-secret-must-not-leak"}`, wantErrorPart: "40013", targetPath: "/cgi-bin/token",
			newNotifier: func(client *http.Client) Provider { n := newWeChatOfficialResponseNotifier(client); return n },
		},
		{
			name: "wechat_official_send", status: http.StatusOK, secretBody: `{"errcode":40013,"errmsg":"synthetic-secret-must-not-leak"}`, wantErrorPart: "errcode=40013", targetPath: "/cgi-bin/message/template/send",
			newNotifier: func(client *http.Client) Provider { n := newWeChatOfficialResponseNotifier(client); return n },
		},
		{
			name: "rocketchat", status: http.StatusBadRequest, secretBody: `{"error":"synthetic-secret-must-not-leak"}`, wantErrorPart: "400",
			newNotifier: func(client *http.Client) Provider { n := NewRocketChatNotifier(); n.HTTPClient = client; return n },
		},
		{
			name: "line", status: http.StatusBadRequest, secretBody: `{"error":"synthetic-secret-must-not-leak"}`, wantErrorPart: "400",
			newNotifier: func(client *http.Client) Provider {
				n := NewLineNotifier("synthetic-token")
				n.HTTPClient = client
				return n
			},
		},
		{
			name: "custom_http", status: http.StatusBadRequest, secretBody: `{"error":"synthetic-secret-must-not-leak"}`, wantErrorPart: "400",
			newNotifier: func(client *http.Client) Provider {
				n := NewCustomHTTPNotifier("https://custom.example.com/hook", nil)
				n.HTTPClient = client
				return n
			},
		},
		{
			name: "discord", status: http.StatusBadRequest, secretBody: `{"error":"synthetic-secret-must-not-leak"}`, wantErrorPart: "400",
			newNotifier: func(client *http.Client) Provider { n := NewDiscordNotifier(); n.HTTPClient = client; return n },
		},
		{
			name: "wecom_app_token", status: http.StatusOK, secretBody: `{"errcode":40013,"errmsg":"synthetic-secret-must-not-leak"}`, wantErrorPart: "40013", targetPath: "/cgi-bin/gettoken",
			newNotifier: func(client *http.Client) Provider { n := newWeComAppResponseNotifier(client); return n },
		},
		{
			name: "wecom_app_send", status: http.StatusOK, secretBody: `{"errcode":40014,"errmsg":"synthetic-secret-must-not-leak"}`, wantErrorPart: "errcode=40014", targetPath: "/cgi-bin/message/send",
			newNotifier: func(client *http.Client) Provider { n := newWeComAppResponseNotifier(client); return n },
		},
		{
			name: "serverchan", status: http.StatusOK, secretBody: `{"code":1,"message":"synthetic-secret-must-not-leak"}`, wantErrorPart: "code=1",
			newNotifier: func(client *http.Client) Provider {
				n := NewServerChanNotifier("SCTsynthetic")
				n.HTTPClient = client
				return n
			},
		},
		{
			name: "pagerduty", status: http.StatusBadRequest, secretBody: `{"error":"synthetic-secret-must-not-leak"}`, wantErrorPart: "400",
			newNotifier: func(client *http.Client) Provider {
				n := NewPagerDutyNotifier("synthetic-routing-key")
				n.HTTPClient = client
				return n
			},
		},
		{
			name: "twitter", status: http.StatusBadRequest, secretBody: `{"error":"synthetic-secret-must-not-leak"}`, wantErrorPart: "400",
			newNotifier: func(client *http.Client) Provider {
				n := NewTwitterNotifierWithConfig("synthetic-token", "synthetic-key", "synthetic-secret")
				n.HTTPClient = client
				return n
			},
		},
		{
			name: "ntfy", status: http.StatusBadRequest, secretBody: `{"error":"synthetic-secret-must-not-leak"}`, wantErrorPart: "400",
			newNotifier: func(client *http.Client) Provider {
				n := NewNtfyNotifier("https://ntfy.example.com", "topic", "synthetic-token")
				n.HTTPClient = client
				return n
			},
		},
		{
			name: "teams", status: http.StatusBadRequest, secretBody: `{"error":"synthetic-secret-must-not-leak"}`, wantErrorPart: "400",
			newNotifier: func(client *http.Client) Provider { n := NewTeamsNotifier(); n.HTTPClient = client; return n },
		},
		{
			name: "gotify", status: http.StatusBadRequest, secretBody: `{"error":"synthetic-secret-must-not-leak"}`, wantErrorPart: "400",
			newNotifier: func(client *http.Client) Provider {
				n := NewGotifyNotifier("https://gotify.example.com", "synthetic-token")
				n.HTTPClient = client
				return n
			},
		},
	}
}

func newWeChatOfficialResponseNotifier(client *http.Client) *WeChatOfficialNotifier {
	n, err := NewWeChatOfficialNotifier("synthetic-app", "synthetic-secret", "synthetic-template", "")
	if err != nil {
		panic(err)
	}
	n.HTTPClient = client
	n.BaseURL = "https://wechat.example.com"
	return n
}

func newWeComAppResponseNotifier(client *http.Client) *WeComAppNotifier {
	n, err := NewWeComAppNotifier("synthetic-corp", "synthetic-secret", "1000002")
	if err != nil {
		panic(err)
	}
	n.HTTPClient = client
	n.BaseURL = "https://wecom.example.com"
	return n
}

func providerResponseClient(tc providerResponseCase, respond func() *http.Response) *http.Client {
	return newTestClient(func(req *http.Request) *http.Response {
		if tc.targetPath != "" && req.URL.Path != tc.targetPath {
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"access_token":"synthetic-token","expires_in":7200}`))}
		}
		return respond()
	})
}

func sendProviderResponseNotification(tc providerResponseCase) error {
	client := providerResponseClient(tc, func() *http.Response {
		return &http.Response{StatusCode: tc.status, Body: io.NopCloser(strings.NewReader(tc.secretBody))}
	})
	notif := makeNotif()
	notif.Recipient = "https://provider.example.com/webhook?token=synthetic"
	return tc.newNotifier(client).Send(context.Background(), notif)
}

func requireSanitizedProviderError(t *testing.T, err error, secret, wantPart string) {
	t.Helper()
	require.Error(t, err)
	if strings.Contains(err.Error(), secret) {
		t.Error("provider response secret leaked into error")
	}
	if !strings.Contains(err.Error(), wantPart) {
		t.Errorf("error does not preserve %q mapping (error length %d)", wantPart, len(err.Error()))
	}
	assert.Less(t, len(err.Error()), 512, "provider error must stay bounded")
}

func TestNotificationNotifiersRejectOversizedProviderResponses(t *testing.T) {
	const secret = "synthetic-secret-must-not-leak"
	for _, tc := range providerResponseCases() {
		t.Run(tc.name, func(t *testing.T) {
			body := strings.Repeat("x", testProviderResponseBodyLimit) + secret
			reader := &responseTrackingReader{Reader: strings.NewReader(body)}
			client := providerResponseClient(tc, func() *http.Response {
				return &http.Response{StatusCode: tc.status, Body: io.NopCloser(reader)}
			})
			notif := makeNotif()
			notif.Recipient = "https://provider.example.com/webhook?token=synthetic"
			err := tc.newNotifier(client).Send(context.Background(), notif)
			requireSanitizedProviderError(t, err, secret, "provider response exceeds")
			assert.LessOrEqual(t, reader.bytesRead, int64(testProviderResponseBodyLimit+1), "response read must stop after the limit probe")
		})
	}
}

func TestNotificationNotifiersRejectProviderResponseReadErrors(t *testing.T) {
	const secret = "synthetic-read-error-must-not-leak"
	for _, tc := range providerResponseCases() {
		t.Run(tc.name, func(t *testing.T) {
			client := providerResponseClient(tc, func() *http.Response {
				return &http.Response{StatusCode: tc.status, Body: io.NopCloser(responseErrorReader{err: errors.New(secret)})}
			})
			notif := makeNotif()
			notif.Recipient = "https://provider.example.com/webhook?token=synthetic"
			err := tc.newNotifier(client).Send(context.Background(), notif)
			requireSanitizedProviderError(t, err, secret, "read provider response")
		})
	}
}

func TestNotificationNotifiersDoNotExposeProviderResponseSecrets(t *testing.T) {
	const secret = "synthetic-secret-must-not-leak"
	for _, tc := range providerResponseCases() {
		t.Run(tc.name, func(t *testing.T) {
			requireSanitizedProviderError(t, sendProviderResponseNotification(tc), secret, tc.wantErrorPart)
		})
	}
}

type responseTrackingReader struct {
	io.Reader
	bytesRead int64
}

func (r *responseTrackingReader) Read(p []byte) (int, error) {
	n, err := r.Reader.Read(p)
	r.bytesRead += int64(n)
	return n, err
}

func TestReadProviderResponseBodyBounds(t *testing.T) {
	const secret = "synthetic-read-error-must-not-leak"
	for _, tc := range []struct {
		name      string
		body      io.Reader
		wantError string
	}{
		{name: "at limit", body: strings.NewReader(strings.Repeat("x", testProviderResponseBodyLimit))},
		{name: "over limit", body: strings.NewReader(strings.Repeat("x", testProviderResponseBodyLimit) + secret), wantError: "provider response exceeds"},
		{name: "read error", body: responseErrorReader{err: errors.New(secret)}, wantError: "read provider response"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body, err := readProviderResponseBody("synthetic", &http.Response{Body: io.NopCloser(tc.body)})
			if tc.wantError == "" {
				require.NoError(t, err)
				assert.Len(t, body, testProviderResponseBodyLimit)
				return
			}
			requireSanitizedProviderError(t, err, secret, tc.wantError)
		})
	}
}

type roundTripErrorFunc func(*http.Request) (*http.Response, error)

func (f roundTripErrorFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestWeChatOfficialTransportErrorsRedactQueryCredentials(t *testing.T) {
	const (
		appSecret = "synthetic-wechat-secret-must-not-leak"
		token     = "synthetic-wechat-token-must-not-leak"
	)
	for _, stage := range []string{"token", "send"} {
		t.Run(stage, func(t *testing.T) {
			notifier := newWeChatOfficialResponseNotifier(&http.Client{Transport: roundTripErrorFunc(func(req *http.Request) (*http.Response, error) {
				if stage == "send" && req.URL.Path == "/cgi-bin/token" {
					return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"access_token":"` + token + `","expires_in":7200}`))}, nil
				}
				return nil, &url.Error{Op: "request", URL: req.URL.String(), Err: errors.New("synthetic transport failure")}
			})})
			notifier.AppSecret = appSecret

			err := notifier.Send(context.Background(), makeNotif())
			require.Error(t, err)
			assert.NotContains(t, err.Error(), appSecret)
			assert.NotContains(t, err.Error(), token)
			assert.Less(t, len(err.Error()), 512)
		})
	}
}

func TestProviderTransportErrorsRedactURLCredentials(t *testing.T) {
	const secret = "synthetic-provider-url-secret-must-not-leak"
	for _, tc := range []struct {
		name         string
		provider     string
		notifier     func(*http.Client) Provider
		notification func() *Notification
	}{
		{
			name:     "telegram bot token in path",
			provider: "telegram",
			notifier: func(client *http.Client) Provider {
				notifier := NewTelegramNotifier(secret)
				notifier.HTTPClient = client
				return notifier
			},
			notification: func() *Notification {
				notification := makeNotif()
				notification.Recipient = "synthetic-chat-id"
				return notification
			},
		},
		{
			name:     "bark device key in path",
			provider: "bark",
			notifier: func(client *http.Client) Provider {
				notifier := NewBarkNotifier()
				notifier.HTTPClient = client
				return notifier
			},
			notification: func() *Notification {
				notification := makeNotif()
				notification.Recipient = secret
				return notification
			},
		},
		{
			name:     "slack webhook token in URL",
			provider: "slack",
			notifier: func(client *http.Client) Provider {
				notifier := NewSlackNotifier()
				notifier.HTTPClient = client
				return notifier
			},
			notification: func() *Notification {
				notification := makeNotif()
				notification.Recipient = "https://hooks.slack.com/services/synthetic-account/synthetic-channel/" + secret
				return notification
			},
		},
		{
			name:     "custom HTTP query secret",
			provider: "custom http",
			notifier: func(client *http.Client) Provider {
				notifier := NewCustomHTTPNotifier("https://provider.example.com/notify?token="+secret, nil)
				notifier.HTTPClient = client
				return notifier
			},
			notification: makeNotif,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, transport := range []struct {
				name string
				err  error
			}{
				{name: "transport failure", err: errors.New("synthetic transport failure " + strings.Repeat("x", 1024))},
				{name: "canceled", err: context.Canceled},
				{name: "deadline exceeded", err: context.DeadlineExceeded},
			} {
				t.Run(transport.name, func(t *testing.T) {
					client := &http.Client{Transport: roundTripErrorFunc(func(req *http.Request) (*http.Response, error) {
						return nil, &url.Error{Op: "request", URL: req.URL.String(), Err: transport.err}
					})}
					err := tc.notifier(client).Send(context.Background(), tc.notification())
					require.Error(t, err)
					assert.NotContains(t, err.Error(), secret)
					wantMessage := tc.provider + " notification: send request"
					if transport.err == context.Canceled || transport.err == context.DeadlineExceeded {
						wantMessage += ": " + transport.err.Error()
					}
					assert.Equal(t, wantMessage, err.Error())
					assert.Less(t, len(err.Error()), 512)
					if transport.err == context.Canceled {
						assert.ErrorIs(t, err, context.Canceled)
					}
					if transport.err == context.DeadlineExceeded {
						assert.ErrorIs(t, err, context.DeadlineExceeded)
					}
				})
			}
		})
	}
}

func TestWeComAppTransportErrorsRedactQueryCredentials(t *testing.T) {
	const (
		corpSecret = "synthetic-wecom-secret-must-not-leak"
		token      = "synthetic-wecom-token-must-not-leak"
	)
	for _, stage := range []string{"token", "send"} {
		t.Run(stage, func(t *testing.T) {
			notifier := newWeComAppResponseNotifier(&http.Client{Transport: roundTripErrorFunc(func(req *http.Request) (*http.Response, error) {
				if stage == "send" && req.URL.Path == "/cgi-bin/gettoken" {
					return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"access_token":"` + token + `","expires_in":7200}`))}, nil
				}
				return nil, &url.Error{Op: "request", URL: req.URL.String(), Err: errors.New("synthetic transport failure")}
			})})
			notifier.Secret = corpSecret

			err := notifier.Send(context.Background(), makeNotif())
			require.Error(t, err)
			assert.NotContains(t, err.Error(), corpSecret)
			assert.NotContains(t, err.Error(), token)
			assert.Less(t, len(err.Error()), 512)
		})
	}
}
