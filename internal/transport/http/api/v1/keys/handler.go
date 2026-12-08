package keys

import (
	"context"
	"time"

	appkeys "github.com/guliangiam/guliangiam/internal/app/keys"
	"github.com/guliangiam/guliangiam/internal/transport/http/presenter"
)

type Handler struct {
	Service appkeys.Service
}

func NewHandler(s appkeys.Service) Handler {
	return Handler{Service: s}
}

type ListKeysResponse = presenter.ListResponse[appkeys.KeyListItem]
type KeyResponse = appkeys.KeyDetail

type ListKeysRequest struct {
	Page, PageSize          int
	OrganizationID, Keyword string
	KeyType                 *string
	IsEnabled               *bool
}

type CreateKeyRequest struct {
	OrganizationID string     `json:"organizationId"`
	Name           string     `json:"name"`
	DisplayName    string     `json:"displayName"`
	KeyType        string     `json:"keyType"`
	PublicKey      string     `json:"publicKey"`
	PrivateKey     string     `json:"privateKey,omitempty"`
	Algorithm      string     `json:"algorithm,omitempty"`
	ExpiresAt      *time.Time `json:"expiresAt,omitempty"`
	IsEnabled      bool       `json:"isEnabled"`
	// Generate triggers server-side key pair creation from Algorithm/BitSize;
	// supplied publicKey/privateKey material is ignored when set.
	Generate bool `json:"generate,omitempty"`
	BitSize  int  `json:"bitSize,omitempty"`
}

type PatchKeyRequest struct {
	DisplayName *string    `json:"displayName,omitempty"`
	PublicKey   *string    `json:"publicKey,omitempty"`
	PrivateKey  *string    `json:"privateKey,omitempty"`
	Algorithm   *string    `json:"algorithm,omitempty"`
	ExpiresAt   *time.Time `json:"expiresAt,omitempty"`
	IsEnabled   *bool      `json:"isEnabled,omitempty"`
	Revision    int64      `json:"revision,omitempty"`
}

func (h Handler) List(ctx context.Context, request ListKeysRequest) (ListKeysResponse, error) {
	items, total, err := h.Service.ListKeys(ctx, appkeys.ListKeysQuery{
		Page: request.Page, PageSize: request.PageSize, OrganizationID: request.OrganizationID,
		Keyword: request.Keyword, KeyType: request.KeyType, IsEnabled: request.IsEnabled,
	})
	if err != nil {
		return ListKeysResponse{}, err
	}
	return presenter.NewListResponse(items, request.Page, request.PageSize, total), nil
}

func (h Handler) Get(ctx context.Context, organizationID, id string) (*KeyResponse, error) {
	result, err := h.Service.GetKey(ctx, organizationID, id)
	if err != nil {
		return nil, err
	}
	typed := KeyResponse(*result)
	return &typed, nil
}

func (h Handler) Create(ctx context.Context, request CreateKeyRequest) error {
	return h.Service.CreateKey(ctx, appkeys.CreateKeyCommand{
		OrganizationID: request.OrganizationID, Name: request.Name, DisplayName: request.DisplayName,
		KeyType: request.KeyType, PublicKey: request.PublicKey, PrivateKey: request.PrivateKey,
		Algorithm: request.Algorithm, ExpiresAt: request.ExpiresAt, IsEnabled: request.IsEnabled,
		Generate: request.Generate, BitSize: request.BitSize,
	})
}

func (h Handler) Patch(ctx context.Context, organizationID, id string, request PatchKeyRequest) error {
	return h.Service.PatchKey(ctx, organizationID, appkeys.PatchKeyCommand{
		OrganizationID: organizationID, ID: id, DisplayName: request.DisplayName, PublicKey: request.PublicKey,
		PrivateKey: request.PrivateKey, Algorithm: request.Algorithm, ExpiresAt: request.ExpiresAt,
		IsEnabled: request.IsEnabled, Revision: request.Revision,
	})
}

func (h Handler) Delete(ctx context.Context, organizationID, id string) error {
	return h.Service.DeleteKey(ctx, organizationID, id)
}

// KeyExportResponse carries the full stored PEM material for copy/download
// flows. Served only on the export permission point; the regular detail
// response never includes the private key.
type KeyExportResponse struct {
	Name       string `json:"name"`
	PublicKey  string `json:"publicKey"`
	PrivateKey string `json:"privateKey"`
}

// Export returns the full stored key material (public key + private key when
// present) for copy/download.
func (h Handler) Export(ctx context.Context, organizationID, id string) (*KeyExportResponse, error) {
	export, err := h.Service.ExportKey(ctx, organizationID, id)
	if err != nil {
		return nil, err
	}
	return &KeyExportResponse{Name: export.Name, PublicKey: export.PublicKey, PrivateKey: export.PrivateKey}, nil
}
