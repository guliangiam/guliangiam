package providers

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	domain "github.com/guliangiam/guliangiam/internal/domain/providers"
)

func TestIdentityConnectionProbeModeIDV(t *testing.T) {
	for _, kind := range []string{"jumio", "aliyun_idv", "tencent_idv"} {
		p := &domain.Provider{
			Category: domain.CategoryIDVerification,
			Kind:     domain.Kind(kind),
		}
		assert.Equal(t, connectionProbeIDV, identityConnectionProbeMode(p), kind)
	}

	unwired := &domain.Provider{Category: domain.CategoryIDVerification, Kind: domain.Kind("custom")}
	assert.Equal(t, connectionProbeStructuralOnly, identityConnectionProbeMode(unwired))
	assert.Equal(t, connectionProbeStructuralOnly, identityConnectionProbeMode(nil))
}

func TestValidateSMSProviderConfigMatchesCredentialOnlyConstructors(t *testing.T) {
	tests := []struct {
		kind     string
		provider domain.Provider
		missing  []string
	}{
		{
			kind: identityKindAzureACSSMS,
			provider: domain.Provider{
				Category:     domain.CategorySMS,
				ProviderType: domain.ProviderType(identityKindAzureACSSMS),
				Password:     "endpoint=https://synthetic.communication.azure.com/;accesskey=synthetic-key",
				Sender:       "+8613800000000",
			},
			missing: []string{"endpoint", "accesskey", "sender"},
		},
		{
			kind: identityKindInfobip,
			provider: domain.Provider{
				Category:     domain.CategorySMS,
				ProviderType: domain.ProviderType(identityKindInfobip),
				Host:         "https://synthetic.infobip.com",
				Password:     "synthetic-key",
				Sender:       "GuliangIAM",
			},
			missing: []string{"host", "password", "sender"},
		},
		{
			kind: identityKindMailtrapSMS,
			provider: domain.Provider{
				Category:     domain.CategorySMS,
				ProviderType: domain.ProviderType(identityKindMailtrapSMS),
				Password:     "synthetic-key",
				Sender:       "+8613800000000",
			},
			missing: []string{"password", "sender"},
		},
		{
			kind: identityKindOsonSMS,
			provider: domain.Provider{
				Category:     domain.CategorySMS,
				ProviderType: domain.ProviderType(identityKindOsonSMS),
				Host:         "https://synthetic.oson.example",
				Password:     "synthetic-key",
				Sender:       "GuliangIAM",
			},
			missing: []string{"host", "password", "sender"},
		},
		{
			kind: identityKindMsg91,
			provider: domain.Provider{
				Category:     domain.CategorySMS,
				ProviderType: domain.ProviderType(identityKindMsg91),
				Password:     "synthetic-key",
				Sender:       "GULIAM",
				Template:     "synthetic-template",
			},
			missing: []string{"password", "sender", "template"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.kind, func(t *testing.T) {
			provider := tt.provider
			if problem := validateSMSProviderConfig(&provider); problem != "" {
				t.Fatalf("complete configuration rejected: %s", problem)
			}
			for _, field := range tt.missing {
				t.Run("missing_"+field, func(t *testing.T) {
					provider := tt.provider
					provider.Admin = "synthetic-legacy-credential"
					switch field {
					case "endpoint":
						provider.Password = "accesskey=synthetic-key"
					case "accesskey":
						provider.Password = "endpoint=https://synthetic.communication.azure.com/"
					case "host":
						provider.Host = ""
					case "password":
						provider.Password = ""
					case "sender":
						provider.Sender = " "
					case "template":
						provider.Template = ""
					default:
						t.Fatalf("unknown field %q", field)
					}
					if problem := validateSMSProviderConfig(&provider); strings.TrimSpace(problem) == "" {
						t.Fatalf("configuration missing %s was accepted", field)
					}
				})
			}
		})
	}
}

func TestValidateSMSProviderConfigAcceptsCustomAPIEndpoint(t *testing.T) {
	for _, kind := range []string{identityKindInfobip, identityKindOsonSMS} {
		t.Run(kind, func(t *testing.T) {
			provider := &domain.Provider{
				Category:     domain.CategorySMS,
				ProviderType: domain.ProviderType(kind),
				CustomApi:    "https://synthetic.example/api",
				Password:     "synthetic-key",
				Sender:       "GuliangIAM",
			}
			if problem := validateSMSProviderConfig(provider); problem != "" {
				t.Fatalf("customApi endpoint rejected: %s", problem)
			}
		})
	}
}

func TestValidateSMSProviderConfigRejectsBlankCustomAPIEndpoint(t *testing.T) {
	for _, kind := range []string{identityKindInfobip, identityKindOsonSMS} {
		t.Run(kind, func(t *testing.T) {
			provider := &domain.Provider{
				Category:     domain.CategorySMS,
				ProviderType: domain.ProviderType(kind),
				Host:         "https://synthetic.example/api",
				CustomApi:    " ",
				Password:     "synthetic-key",
				Sender:       "GuliangIAM",
			}
			if problem := validateSMSProviderConfig(provider); strings.TrimSpace(problem) == "" {
				t.Fatal("blank customApi was accepted even though the builder selects it over host")
			}
		})
	}
}

func TestValidateSMSProviderConfigRejectsSlashOnlyAzureEndpoint(t *testing.T) {
	for _, endpoint := range []string{"/", "///"} {
		t.Run(endpoint, func(t *testing.T) {
			provider := &domain.Provider{
				Category:     domain.CategorySMS,
				ProviderType: domain.ProviderType(identityKindAzureACSSMS),
				Password:     "endpoint=" + endpoint + ";accesskey=synthetic-key",
				Sender:       "+8613800000000",
			}
			if problem := validateSMSProviderConfig(provider); strings.TrimSpace(problem) == "" {
				t.Fatal("slash-only endpoint was accepted even though the sender parser rejects it")
			}
		})
	}
}

func TestValidateSMSProviderConfigMatchesAzureConnectionStringOverrides(t *testing.T) {
	tests := []struct {
		name        string
		connection  string
		wantProblem bool
	}{
		{
			name:        "last endpoint override invalidates valid value",
			connection:  "endpoint=https://synthetic.communication.azure.com/;endpoint=///;accesskey=synthetic-key",
			wantProblem: true,
		},
		{
			name:        "last access key override invalidates valid value",
			connection:  "endpoint=https://synthetic.communication.azure.com/;accesskey=synthetic-key;accesskey= ",
			wantProblem: true,
		},
		{
			name:       "last endpoint override restores valid value",
			connection: "endpoint=///;endpoint=https://synthetic.communication.azure.com/;accesskey=synthetic-key",
		},
		{
			name:       "last access key override restores valid value",
			connection: "endpoint=https://synthetic.communication.azure.com/;accesskey= ;accesskey=synthetic-key",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			provider := &domain.Provider{
				Category:     domain.CategorySMS,
				ProviderType: domain.ProviderType(identityKindAzureACSSMS),
				Password:     tt.connection,
				Sender:       "+8613800000000",
			}
			problem := validateSMSProviderConfig(provider)
			if gotProblem := strings.TrimSpace(problem) != ""; gotProblem != tt.wantProblem {
				t.Fatalf("validation problem = %q, wantProblem = %v", problem, tt.wantProblem)
			}
		})
	}
}
