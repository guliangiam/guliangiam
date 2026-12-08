package certs

import (
	"context"

	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
)

// CertExport carries the full stored PEM material for one certificate. It is
// only reachable through the dedicated export permission point, never through
// the masked detail projection.
type CertExport struct {
	Name        string
	Certificate string
	PrivateKey  string
}

func (s Service) ExportCert(ctx context.Context, organizationID, id string) (*CertExport, error) {
	if err := requireOrganizationID(organizationID); err != nil {
		return nil, err
	}
	var export *CertExport
	err := s.UOW.WithinTransaction(ctx, func(ctx context.Context, tx appuow.UnitOfWork) error {
		cert, err := tx.Certs().GetByID(ctx, id, organizationID)
		if err != nil {
			return err
		}
		export = &CertExport{
			Name:        cert.Name,
			Certificate: cert.Certificate,
			PrivateKey:  cert.PrivateKey,
		}
		return s.embedAuditEvent(
			tx,
			ctx,
			cert.OrganizationID,
			"certs.exported",
			"certs",
			cert.ID,
			"certs",
			"certs.exported",
			map[string]any{"name": cert.Name},
		)
	})
	if err != nil {
		return nil, err
	}
	return export, nil
}
