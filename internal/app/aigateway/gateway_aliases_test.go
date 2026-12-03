package aigateway

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"
	"time"

	domain "github.com/guliangiam/guliangiam/internal/domain/aigateway"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

// emptyAliasesRepo answers an empty list, which is the case that used to leak
// a nil slice through GatewayService.ListAliases.
type emptyAliasesRepo struct{}

func (emptyAliasesRepo) GetByID(context.Context, string) (*domain.LlmModelAlias, error) {
	return nil, nil
}
func (emptyAliasesRepo) GetByName(context.Context, string, string) (*domain.LlmModelAlias, error) {
	return nil, nil
}
func (emptyAliasesRepo) List(context.Context, string) ([]*domain.LlmModelAlias, error) {
	return nil, nil
}
func (emptyAliasesRepo) ListAll(context.Context) ([]*domain.LlmModelAlias, error) {
	return nil, nil
}
func (emptyAliasesRepo) Create(context.Context, *domain.LlmModelAlias) error { return nil }
func (emptyAliasesRepo) Update(context.Context, *domain.LlmModelAlias) error { return nil }
func (emptyAliasesRepo) Delete(context.Context, string) error                { return nil }

type listAliasesRepo struct {
	emptyAliasesRepo
	aliases []*domain.LlmModelAlias
}

func (r listAliasesRepo) List(context.Context, string) ([]*domain.LlmModelAlias, error) {
	return r.aliases, nil
}

func TestGatewayService_ListAliases_EmptyIsNonNil(t *testing.T) {
	svc := &GatewayService{Aliases: emptyAliasesRepo{}}
	aliases, err := svc.ListAliases(context.Background(), "org-1")
	if err != nil {
		t.Fatalf("ListAliases() error = %v", err)
	}
	if aliases == nil {
		t.Fatal("ListAliases() returned nil, want empty slice")
	}
	raw, err := json.Marshal(aliases)
	if err != nil {
		t.Fatalf("marshal aliases: %v", err)
	}
	if string(raw) != "[]" {
		t.Fatalf("ListAliases() JSON = %s, want []", raw)
	}
}

func TestGatewayService_AllowedAliasesRejectsUnlistedAlias(t *testing.T) {
	cases := []struct {
		name string
		run  func(*GatewayService) error
	}{
		{"chat", func(svc *GatewayService) error {
			_, err := svc.Chat(context.Background(), "hash-xyz", "gpt-4", makeValidReq())
			return err
		}},
		{"stream", func(svc *GatewayService) error {
			_, err := svc.ChatStream(context.Background(), "hash-xyz", "gpt-4", makeValidReq())
			return err
		}},
		{"embedding", func(svc *GatewayService) error {
			_, err := svc.Embedding(context.Background(), "hash-xyz", "gpt-4", makeValidReq())
			return err
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc, _, upstream, usageLogs := makeService(t)
			svc.ApiKeys = &stubRepo{allowedAliases: []string{"other-alias"}}

			err := tc.run(svc)
			if err == nil {
				t.Fatal("expected unlisted alias to be rejected")
			}
			if got := apperrors.FromError(err).Code; got != apperrors.CodeForbidden {
				t.Fatalf("error code = %q, want %q", got, apperrors.CodeForbidden)
			}
			if upstream.chatCalls != 0 || upstream.embedCalls != 0 {
				t.Fatalf("upstream called for rejected alias: chat=%d embedding=%d", upstream.chatCalls, upstream.embedCalls)
			}
			if usageLogs.calls != 0 {
				t.Fatalf("usage ledger called for rejected alias: %d", usageLogs.calls)
			}
		})
	}
}

func TestGatewayService_AllowedAliasesAcceptsListedAlias(t *testing.T) {
	svc, _, _, _ := makeService(t)
	svc.ApiKeys = &stubRepo{allowedAliases: []string{"gpt-4"}}

	if _, err := svc.Chat(context.Background(), "hash-xyz", "gpt-4", makeValidReq()); err != nil {
		t.Fatalf("listed alias rejected: %v", err)
	}
}

func TestGatewayService_AllowedAliasesMatchIsCaseSensitive(t *testing.T) {
	svc, _, upstream, usageLogs := makeService(t)
	svc.ApiKeys = &stubRepo{allowedAliases: []string{"gpt-4"}}

	_, err := svc.Chat(context.Background(), "hash-xyz", "GPT-4", makeValidReq())
	if err == nil {
		t.Fatal("expected case-mismatched alias to be rejected")
	}
	if got := apperrors.FromError(err).Code; got != apperrors.CodeForbidden {
		t.Fatalf("error code = %q, want %q", got, apperrors.CodeForbidden)
	}
	if upstream.chatCalls != 0 || usageLogs.calls != 0 {
		t.Fatalf("case-mismatched alias reached upstream or ledger: chat=%d ledger=%d", upstream.chatCalls, usageLogs.calls)
	}
}

func TestGatewayService_ListAliasesForAPIKeyFiltersAllowlist(t *testing.T) {
	aliases := []*domain.LlmModelAlias{
		{ID: "a-1", OrganizationID: "org-1", Alias: "gpt-4", Status: domain.AliasStatusActive},
		{ID: "a-2", OrganizationID: "org-1", Alias: "gpt-3", Status: domain.AliasStatusActive},
		{ID: "a-3", OrganizationID: "org-1", Alias: "disabled", Status: domain.AliasStatusDisabled},
	}
	cases := []struct {
		name           string
		allowedAliases []string
		want           []string
	}{
		{name: "unrestricted", want: []string{"gpt-4", "gpt-3"}},
		{name: "allowlisted", allowedAliases: []string{"gpt-4"}, want: []string{"gpt-4"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc := &GatewayService{
				Clock:   mockClock{t: time.Date(2026, 10, 14, 0, 0, 0, 0, time.UTC)},
				ApiKeys: &stubRepo{allowedAliases: tc.allowedAliases},
				Aliases: listAliasesRepo{aliases: aliases},
			}

			got, err := svc.ListAliasesForAPIKey(context.Background(), "hash-xyz")
			if err != nil {
				t.Fatalf("ListAliasesForAPIKey() error = %v", err)
			}
			names := make([]string, 0, len(got))
			for _, alias := range got {
				names = append(names, alias.Alias)
			}
			if !reflect.DeepEqual(names, tc.want) {
				t.Fatalf("aliases = %v, want %v", names, tc.want)
			}
		})
	}
}
