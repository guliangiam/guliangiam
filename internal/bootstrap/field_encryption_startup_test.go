package bootstrap

import (
	"encoding/base64"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/guliangiam/guliangiam/internal/platform/config"
	platformcrypto "github.com/guliangiam/guliangiam/internal/platform/crypto"
	"github.com/guliangiam/guliangiam/internal/platform/crypto/cryptotest"
)

func clearFieldEncryptionEnv(t *testing.T) {
	t.Helper()
	t.Setenv("APP_ENV", "development")
	t.Setenv("CRYPTO_PROFILE", "")
	t.Setenv("ENCRYPTION_ALGORITHM", "")
	t.Setenv("ENCRYPTION_KEY_CURRENT", "")
	t.Setenv("ENCRYPTION_KEY", "")
	t.Setenv("ENCRYPTION_KEY_PREVIOUS", "")
	t.Setenv("ENCRYPTION_KEY_COMPAT", "")
}

// R8: 非法密钥内容必须在创建监听器之前中止启动，而不是首次字段读写才 panic。
func TestApplyFieldEncryption_RejectsInvalidKeyMaterial(t *testing.T) {
	tests := []struct {
		name    string
		key     string
		wantSub []string
	}{
		{
			name:    "invalid base64",
			key:     "not-base64-!!-key-material",
			wantSub: []string{"ENCRYPTION_KEY_CURRENT", "base64"},
		},
		{
			name:    "wrong length",
			key:     base64.StdEncoding.EncodeToString(make([]byte, 16)),
			wantSub: []string{"exactly 32 bytes", "got 16 bytes"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			clearFieldEncryptionEnv(t)
			t.Setenv("ENCRYPTION_KEY_CURRENT", tt.key)

			if err := applyFieldEncryption(); err == nil {
				t.Fatal("applyFieldEncryption must return a startup error for invalid key material")
			} else {
				for _, want := range tt.wantSub {
					if !strings.Contains(err.Error(), want) {
						t.Fatalf("err = %q, want substring %q", err.Error(), want)
					}
				}
				if strings.Contains(err.Error(), tt.key) {
					t.Fatalf("err = %q, must not echo key material", err.Error())
				}
			}
		})
	}
}

// R8: 构造阶段的任何失败（例如 default 档 sm4-gcm 但 SM4 不可用）都必须让
// 启动闸门返回错误；真实能力探测由 platform/crypto 的单测覆盖。
func TestApplyFieldEncryption_StopsStartupWhenConstructorFails(t *testing.T) {
	original := constructFieldEncryptor
	t.Cleanup(func() { constructFieldEncryptor = original })
	constructFieldEncryptor = func() (*platformcrypto.FieldEncryptor, error) {
		return nil, errors.New("ENCRYPTION_ALGORITHM=SM4 but the implementation is unavailable")
	}

	if err := applyFieldEncryption(); err == nil {
		t.Fatal("a constructor failure must abort startup")
	}
}

// R8: KMS provider 必须在配置校验之前解析（Vault 托管密钥不能被误判为 env
// 缺失），字段加密器必须在能力裁决之后、监听器创建之前构造。
func TestApplyStartupConfig_OrdersProviderBeforeKeyCheck(t *testing.T) {
	resetCryptoHealth(t)
	t.Setenv("ENCRYPTION_KEY_CURRENT", cryptotest.Key)

	originalInit, originalValidate := initKMSProvider, validateConfig
	originalProfile, originalConstruct := validateCryptoProfile, constructFieldEncryptor
	originalResolve := resolveSoftwareKEKPolicy
	t.Cleanup(func() {
		initKMSProvider = originalInit
		validateConfig = originalValidate
		validateCryptoProfile = originalProfile
		constructFieldEncryptor = originalConstruct
		resolveSoftwareKEKPolicy = originalResolve
	})

	var order []string
	initKMSProvider = func(name string) error {
		order = append(order, "kms")
		return nil
	}
	resolveSoftwareKEKPolicy = func(bool, string, string) (config.SoftwareKEKPolicy, error) {
		order = append(order, "software-kek")
		return config.SoftwareKEKPolicy{Allowed: true}, nil
	}
	validateConfig = func() {
		order = append(order, "config")
	}
	validateCryptoProfile = func() (platformcrypto.ProfileReport, error) {
		order = append(order, "profile")
		return platformcrypto.ProfileReport{
			Profile:   string(platformcrypto.ProfileDefault),
			Available: true,
		}, nil
	}
	constructFieldEncryptor = func() (*platformcrypto.FieldEncryptor, error) {
		order = append(order, "field-encryption")
		return platformcrypto.NewFieldEncryptor(), nil
	}

	if err := applyStartupConfig(); err != nil {
		t.Fatalf("applyStartupConfig: %v", err)
	}
	want := []string{"kms", "software-kek", "config", "profile", "field-encryption"}
	if len(order) != len(want) {
		t.Fatalf("startup order = %v, want %v", order, want)
	}
	for i := range want {
		if order[i] != want[i] {
			t.Fatalf("startup order = %v, want %v", order, want)
		}
	}
}

// R8: 未知 KMS provider 必须在配置校验前失败，不能改用 env 密钥后继续启动。
func TestApplyStartupConfig_RejectsUnknownKMSProvider(t *testing.T) {
	clearFieldEncryptionEnv(t)
	resetCryptoHealth(t)
	logs := captureBootstrapLogs(t)
	const vaultToken = "vault-token-must-not-leak"
	t.Setenv("KMS_PROVIDER", "unsupported-kms")
	t.Setenv("VAULT_TOKEN", vaultToken)
	t.Setenv("ENCRYPTION_KEY_CURRENT", cryptotest.Key)

	originalValidate := validateConfig
	t.Cleanup(func() {
		validateConfig = originalValidate
		initKMSProvider("env")
	})
	validationCalled := false
	validateConfig = func() { validationCalled = true }

	err := applyStartupConfig()
	if err == nil {
		t.Fatal("applyStartupConfig must reject an unknown KMS provider instead of using the env key")
	}
	if validationCalled {
		t.Fatal("config validation must not run after KMS provider selection fails")
	}
	if !strings.Contains(err.Error(), "KMS_PROVIDER") {
		t.Fatalf("err = %q, want KMS_PROVIDER diagnostic", err.Error())
	}
	for _, secret := range []string{cryptotest.Key, vaultToken} {
		if strings.Contains(err.Error(), secret) || strings.Contains(logs.String(), secret) {
			t.Fatal("KMS provider failure must not disclose key material or Vault token")
		}
	}
}

// R8: 真实启动入口必须把未知 provider 转为非零退出，不能继续创建服务器。
func TestRunServer_UnknownKMSProviderReturnsFailure(t *testing.T) {
	clearFieldEncryptionEnv(t)
	const vaultToken = "vault-token-must-not-leak"
	t.Setenv("APP_ENV", "production")
	t.Setenv("KMS_PROVIDER", "unsupported-kms")
	t.Setenv("VAULT_TOKEN", vaultToken)
	t.Setenv("ENCRYPTION_KEY_CURRENT", cryptotest.Key)
	t.Setenv("DB_DSN", "")
	t.Setenv("POSTGRES_DSN", "")
	t.Setenv("DATABASE_URL", "")
	t.Setenv("AUTO_MIGRATE", "")
	t.Setenv("AUTO_SEED", "")
	originalArgs := os.Args
	originalHandler := slog.Default().Handler()
	t.Cleanup(func() {
		os.Args = originalArgs
		slog.SetDefault(slog.New(originalHandler))
		initKMSProvider("env")
	})
	os.Args = []string{"guliangiam"}

	exitCode := runServer()
	slog.SetDefault(slog.New(originalHandler))
	if exitCode != 1 {
		t.Fatalf("runServer exit code = %d, want 1 for unknown KMS provider", exitCode)
	}
}

// R8: provider 名沿用枚举读取规范：TrimSpace + 大小写不敏感；不新增 provider。
func TestApplyStartupConfig_NormalizesSupportedKMSProviders(t *testing.T) {
	vault := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Vault-Token") != "test-vault-token" {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"data":{"data":{"encryption_key_current":"`+cryptotest.Key+`"}}}`)
	}))
	t.Cleanup(vault.Close)

	tests := []struct {
		name     string
		provider string
		envKey   string
	}{
		{name: "default env", provider: "", envKey: cryptotest.Key},
		{name: "trimmed mixed case env", provider: "  EnV\t", envKey: cryptotest.Key},
		{name: "trimmed mixed case vault", provider: "  VaUlT\n", envKey: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			clearFieldEncryptionEnv(t)
			resetCryptoHealth(t)
			t.Cleanup(func() { initKMSProvider("env") })
			t.Setenv("POSTGRES_DSN", "postgres://localhost/db")
			t.Setenv("KMS_PROVIDER", tt.provider)
			t.Setenv("ENCRYPTION_KEY_CURRENT", tt.envKey)
			t.Setenv("VAULT_ADDR", vault.URL)
			t.Setenv("VAULT_TOKEN", "test-vault-token")

			if err := applyStartupConfig(); err != nil {
				t.Fatalf("applyStartupConfig with supported provider %q: %v", tt.provider, err)
			}
		})
	}
}

// R8: Vault 缺配置、读取失败或没有密钥时不得改用同时存在的 env 密钥。
func TestApplyStartupConfig_VaultFailureDoesNotFallBackToEnvKey(t *testing.T) {
	const vaultToken = "vault-token-must-not-leak"
	unavailable := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = io.WriteString(w, "vault unavailable: "+vaultToken+" "+cryptotest.Key)
	}))
	t.Cleanup(unavailable.Close)
	empty := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"data":{"data":{}}}`)
	}))
	t.Cleanup(empty.Close)

	tests := []struct {
		name  string
		addr  string
		token string
	}{
		{name: "missing configuration", token: vaultToken},
		{name: "read failure", addr: unavailable.URL, token: vaultToken},
		{name: "empty key set", addr: empty.URL, token: vaultToken},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			clearFieldEncryptionEnv(t)
			resetCryptoHealth(t)
			logs := captureBootstrapLogs(t)
			t.Cleanup(func() { initKMSProvider("env") })
			t.Setenv("POSTGRES_DSN", "postgres://localhost/db")
			t.Setenv("KMS_PROVIDER", " vault ")
			t.Setenv("ENCRYPTION_KEY_CURRENT", cryptotest.Key)
			t.Setenv("ENCRYPTION_KEY", "")
			t.Setenv("VAULT_ADDR", tt.addr)
			t.Setenv("VAULT_TOKEN", tt.token)

			var recovered any
			func() {
				defer func() { recovered = recover() }()
				_ = applyStartupConfig()
			}()
			if recovered == nil {
				t.Fatal("Vault failure must abort startup instead of using the env key")
			}
			if !strings.Contains(logs.String(), "ENCRYPTION_KEY_CURRENT (or ENCRYPTION_KEY) is required") {
				t.Fatalf("startup logs = %q, want missing-key fail-fast diagnostic", logs.String())
			}
			for _, secret := range []string{cryptotest.Key, vaultToken} {
				if strings.Contains(logs.String(), secret) {
					t.Fatal("Vault failure must not disclose key material or Vault token")
				}
			}
		})
	}
}

// R8: 字段加密器构造失败时，applyStartupConfig 必须把错误上抛给 runServer，
// 后者在 NewHTTPServer 之前返回 1（不创建监听器）。
func TestApplyStartupConfig_AbortsOnFieldEncryptionFailure(t *testing.T) {
	resetCryptoHealth(t)
	originalInit, originalValidate := initKMSProvider, validateConfig
	originalProfile, originalConstruct := validateCryptoProfile, constructFieldEncryptor
	t.Cleanup(func() {
		initKMSProvider = originalInit
		validateConfig = originalValidate
		validateCryptoProfile = originalProfile
		constructFieldEncryptor = originalConstruct
	})

	initKMSProvider = func(string) error { return nil }
	validateConfig = func() {}
	validateCryptoProfile = func() (platformcrypto.ProfileReport, error) {
		return platformcrypto.ProfileReport{
			Profile:   string(platformcrypto.ProfileDefault),
			Available: true,
		}, nil
	}
	constructFieldEncryptor = func() (*platformcrypto.FieldEncryptor, error) {
		return nil, errors.New("field encryption key is invalid")
	}

	if err := applyStartupConfig(); err == nil {
		t.Fatal("applyStartupConfig must propagate the field-encryption startup error")
	}
}
