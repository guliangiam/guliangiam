package bootstrap

import (
	"testing"

	"github.com/guliangiam/guliangiam/internal/platform/config"
)

func withSoftwareKEKPosture(t *testing.T, posture config.SoftwareKEKPosture) {
	t.Helper()
	original := config.CurrentSoftwareKEKPosture()
	t.Cleanup(func() { config.SetSoftwareKEKPosture(original) })
	config.SetSoftwareKEKPosture(posture)
}

// /readyz 成功响应体在逃生姿态下投影 softwareKekInProduction，供运维探针消费（设计 §4.2）。
func TestReadyzBody_OKProjectsEscapedPosture(t *testing.T) {
	withSoftwareKEKPosture(t, config.SoftwareKEKPosture{Escaped: true, ProviderDescribe: "env (environment variables)"})
	if got, want := string(readyzBody("ok")), `{"status":"ok","softwareKekInProduction":true}`; got != want {
		t.Fatalf("readyz escaped ok body = %q, want %q", got, want)
	}
}

// 默认姿态保持既有成功响应体不变，兼容现有就绪探针（设计 §4.2）。
func TestReadyzBody_OKDefaultUnchanged(t *testing.T) {
	withSoftwareKEKPosture(t, config.SoftwareKEKPosture{})
	if got, want := string(readyzBody("ok")), `{"status":"ok"}`; got != want {
		t.Fatalf("readyz default ok body = %q, want %q", got, want)
	}
}

// DB 故障叠加逃生姿态时，degraded 响应体同样投影姿态，运维不再丢失 KEK 可见性（审计 L-2，设计 §4.2）。
func TestReadyzBody_DegradedProjectsEscapedPosture(t *testing.T) {
	withSoftwareKEKPosture(t, config.SoftwareKEKPosture{Escaped: true, ProviderDescribe: "env (environment variables)"})
	for _, status := range []string{"degraded: db ping failed", "degraded: mysql ping failed", "degraded: db unavailable"} {
		want := `{"status":"` + status + `","softwareKekInProduction":true}`
		if got := string(readyzBody(status)); got != want {
			t.Fatalf("readyz escaped degraded body = %q, want %q", got, want)
		}
	}
}

// 默认姿态下 degraded 响应体保持既有文案不变。
func TestReadyzBody_DegradedDefaultUnchanged(t *testing.T) {
	withSoftwareKEKPosture(t, config.SoftwareKEKPosture{})
	for _, status := range []string{"degraded: db ping failed", "degraded: mysql ping failed", "degraded: db unavailable"} {
		want := `{"status":"` + status + `"}`
		if got := string(readyzBody(status)); got != want {
			t.Fatalf("readyz default degraded body = %q, want %q", got, want)
		}
	}
}
