package config

import "testing"

// 进程级姿态默认零值（未逃生），投影面据此保持默认响应体不变。
func TestSoftwareKEKPosture_DefaultsToNotEscaped(t *testing.T) {
	original := CurrentSoftwareKEKPosture()
	t.Cleanup(func() { SetSoftwareKEKPosture(original) })
	SetSoftwareKEKPosture(SoftwareKEKPosture{})

	got := CurrentSoftwareKEKPosture()
	if got.Escaped || got.ProviderDescribe != "" {
		t.Fatalf("default posture must be zero, got %+v", got)
	}
}

// 启动期写入一次后，投影面只读读取同一姿态（含 provider 类型名，不含密钥材料）。
func TestSoftwareKEKPosture_RoundTripsEscapedPosture(t *testing.T) {
	original := CurrentSoftwareKEKPosture()
	t.Cleanup(func() { SetSoftwareKEKPosture(original) })

	want := SoftwareKEKPosture{Escaped: true, ProviderDescribe: "env (environment variables)"}
	SetSoftwareKEKPosture(want)
	if got := CurrentSoftwareKEKPosture(); got != want {
		t.Fatalf("posture round-trip = %+v, want %+v", got, want)
	}
}
