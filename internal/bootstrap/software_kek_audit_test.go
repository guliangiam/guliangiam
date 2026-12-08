package bootstrap

import (
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/guliangiam/guliangiam/internal/platform/config"
	"github.com/guliangiam/guliangiam/internal/platform/crypto/cryptotest"
	"github.com/guliangiam/guliangiam/internal/platform/scopeauthorizer"
)

// 逃生姿态启用时，组合根启动审计记录一条高风险安全姿态事件（设计 §4.4，复用 ADR-036 启动审计）。
func TestSoftwareKEKAuditRecord_EscapedEmitsHighRiskEvent(t *testing.T) {
	builtIn := uuid.MustParse("01a0ea76-0c00-7000-8000-000000000001")
	posture := config.SoftwareKEKPosture{Escaped: true, ProviderDescribe: "env (environment variables)"}

	rec, emit := softwareKEKAuditRecord(posture, builtIn)
	if !emit {
		t.Fatal("escaped posture must emit a startup audit record")
	}
	if rec.Action != "security.software_kek.allowed" {
		t.Fatalf("action = %q, want security.software_kek.allowed", rec.Action)
	}
	if rec.RiskLevel != scopeauthorizer.RiskHigh {
		t.Fatalf("risk = %q, want high", rec.RiskLevel)
	}
	if rec.ActorType != scopeauthorizer.PrincipalSystem || rec.Decision != "allow" {
		t.Fatalf("actor/decision = %q/%q, want system/allow", rec.ActorType, rec.Decision)
	}
	if rec.SourceTenant != builtIn || rec.TargetTenant != builtIn {
		t.Fatalf("tenants = %v/%v, want built-in", rec.SourceTenant, rec.TargetTenant)
	}
	for _, field := range []string{rec.ResourceType, rec.Action, rec.Reason} {
		if strings.Contains(field, cryptotest.Key) {
			t.Fatal("startup audit record must not contain key material")
		}
	}
}

// 未逃生时不产生启动审计记录，避免噪声。
func TestSoftwareKEKAuditRecord_NotEscapedSkips(t *testing.T) {
	builtIn := uuid.MustParse("01a0ea76-0c00-7000-8000-000000000001")
	if _, emit := softwareKEKAuditRecord(config.SoftwareKEKPosture{}, builtIn); emit {
		t.Fatal("non-escaped posture must not emit a startup audit record")
	}
}
