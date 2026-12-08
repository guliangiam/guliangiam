package keys

import (
	"context"

	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
)

// KeyExport carries the full stored PEM material for one key. It is only
// reachable through the dedicated export permission point; the regular detail
// projection never returns the private key.
type KeyExport struct {
	Name       string
	PublicKey  string
	PrivateKey string
}

func (s Service) ExportKey(ctx context.Context, organizationID, id string) (*KeyExport, error) {
	if err := requireOrganizationID(organizationID); err != nil {
		return nil, err
	}
	var export *KeyExport
	err := s.UOW.WithinTransaction(ctx, func(ctx context.Context, tx appuow.UnitOfWork) error {
		k, err := tx.Keys().GetByID(ctx, id, organizationID)
		if err != nil {
			return err
		}
		export = &KeyExport{Name: k.Name, PublicKey: k.PublicKey, PrivateKey: k.PrivateKey}
		return s.embedAuditEvent(
			tx,
			ctx,
			k.OrganizationID,
			"key.exported",
			k.ID,
			"key.exported",
			map[string]any{keyKeyID: k.ID, keyName: k.Name, keyOrgID: k.OrganizationID},
		)
	})
	if err != nil {
		return nil, err
	}
	return export, nil
}
