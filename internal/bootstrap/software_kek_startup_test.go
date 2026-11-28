package bootstrap

import (
	"strings"
	"testing"

	"github.com/guliangiam/guliangiam/internal/platform/config"
	platformcrypto "github.com/guliangiam/guliangiam/internal/platform/crypto"
	"github.com/guliangiam/guliangiam/internal/platform/crypto/cryptotest"
)

const softwareKEKBanner = "[SECURITY WARNING] Running in PRODUCTION mode with SOFTWARE KEK! This violates 等保三级 compliance."

// stubDownstreamStartupSeams 把 KMS 之后的启动步骤替换为成功桩，使软件 KEK
// 闸门成为唯一真实裁决的步骤；返回 config 校验是否被调用的标志。
func stubDownstreamStartupSeams(t *testing.T) (validationCalled *bool) {
	t.Helper()
	oi, ov, op, oc := initKMSProvider, validateConfig, validateCryptoProfile, constructFieldEncryptor
	t.Cleanup(func() {
		initKMSProvider = oi
		validateConfig = ov
		validateCryptoProfile = op
		constructFieldEncryptor = oc
	})
	called := false
	initKMSProvider = func(string) string { return "" }
	validateConfig = func() { called = true }
	validateCryptoProfile = func() (platformcrypto.ProfileReport, error) {
		return platformcrypto.ProfileReport{Profile: string(platformcrypto.ProfileDefault), Available: true}, nil
	}
	constructFieldEncryptor = func() (*platformcrypto.FieldEncryptor, error) {
		return platformcrypto.NewFieldEncryptor(), nil
	}
	return &called
}

func restoreSoftwareKEKPosture(t *testing.T) {
	t.Helper()
	original := config.CurrentSoftwareKEKPosture()
	t.Cleanup(func() { config.SetSoftwareKEKPosture(original) })
}

// 生产 + 软件 KEK + 开关缺失 → applyStartupConfig 在 config 校验前拒绝（设计 §7.1）。
func TestApplyStartupConfig_RejectsProductionSoftwareKEKByDefault(t *testing.T) {
	for _, provider := range []string{"", "env", "none", "disabled"} {
		t.Run("provider="+provider, func(t *testing.T) {
			clearFieldEncryptionEnv(t)
			restoreSoftwareKEKPosture(t)
			validationCalled := stubDownstreamStartupSeams(t)
			t.Setenv("APP_ENV", "production")
			t.Setenv("KMS_PROVIDER", provider)
			t.Setenv("ALLOW_SOFTWARE_KEK_IN_PROD", "")
			t.Setenv("ENCRYPTION_KEY_CURRENT", cryptotest.Key)

			err := applyStartupConfig()
			if err == nil {
				t.Fatal("production software KEK must be refused by default")
			}
			if !strings.Contains(err.Error(), "Production requires KMS/HSM, or explicitly set ALLOW_SOFTWARE_KEK_IN_PROD=true") {
				t.Fatalf("err = %q, want fixed refusal", err.Error())
			}
			if *validationCalled {
				t.Fatal("config validation must not run after the software KEK gate refuses")
			}
		})
	}
}

// 生产 + 软件 KEK + 开关 true → 放行、打印告警横幅、发布逃生姿态（设计 §7.2）。
func TestApplyStartupConfig_EscapedSoftwareKEKBannerAndPosture(t *testing.T) {
	clearFieldEncryptionEnv(t)
	restoreSoftwareKEKPosture(t)
	logs := captureBootstrapLogs(t)
	stubDownstreamStartupSeams(t)
	t.Setenv("APP_ENV", "production")
	t.Setenv("KMS_PROVIDER", "none")
	t.Setenv("ALLOW_SOFTWARE_KEK_IN_PROD", "true")
	t.Setenv("ENCRYPTION_KEY_CURRENT", cryptotest.Key)
	t.Setenv("VAULT_TOKEN", "vault-token-must-not-leak")

	if err := applyStartupConfig(); err != nil {
		t.Fatalf("explicit opt-in must allow startup: %v", err)
	}
	if !strings.Contains(logs.String(), softwareKEKBanner) {
		t.Fatalf("startup logs = %q, want security banner", logs.String())
	}
	posture := config.CurrentSoftwareKEKPosture()
	if !posture.Escaped || posture.ProviderDescribe == "" {
		t.Fatalf("posture = %+v, want Escaped with provider type name", posture)
	}
	for _, secret := range []string{cryptotest.Key, "vault-token-must-not-leak"} {
		if strings.Contains(logs.String(), secret) {
			t.Fatal("software KEK banner must not disclose key material or Vault token")
		}
	}
}

// 非法开关字面量在生产 fail-close，不静默放行（设计 §7.3）。
func TestApplyStartupConfig_InvalidSwitchLiteralFailsClose(t *testing.T) {
	clearFieldEncryptionEnv(t)
	restoreSoftwareKEKPosture(t)
	validationCalled := stubDownstreamStartupSeams(t)
	t.Setenv("APP_ENV", "production")
	t.Setenv("KMS_PROVIDER", "env")
	t.Setenv("ALLOW_SOFTWARE_KEK_IN_PROD", "garbage")
	t.Setenv("ENCRYPTION_KEY_CURRENT", cryptotest.Key)

	err := applyStartupConfig()
	if err == nil {
		t.Fatal("an unparseable switch literal must fail closed in production")
	}
	if !strings.Contains(err.Error(), "ALLOW_SOFTWARE_KEK_IN_PROD") {
		t.Fatalf("err = %q must name the switch", err.Error())
	}
	if *validationCalled {
		t.Fatal("config validation must not run after an invalid switch literal")
	}
}

// vault 托管 KEK 不受开关影响：生产开关缺失仍放行且不逃生（设计 §7.4）。
func TestApplyStartupConfig_VaultNotGatedBySwitch(t *testing.T) {
	clearFieldEncryptionEnv(t)
	restoreSoftwareKEKPosture(t)
	stubDownstreamStartupSeams(t)
	t.Setenv("APP_ENV", "production")
	t.Setenv("KMS_PROVIDER", "vault")
	t.Setenv("ALLOW_SOFTWARE_KEK_IN_PROD", "")
	t.Setenv("ENCRYPTION_KEY_CURRENT", cryptotest.Key)

	if err := applyStartupConfig(); err != nil {
		t.Fatalf("vault managed KEK must not be gated by the switch: %v", err)
	}
	if config.CurrentSoftwareKEKPosture().Escaped {
		t.Fatal("vault managed KEK must not publish an escaped posture")
	}
}
