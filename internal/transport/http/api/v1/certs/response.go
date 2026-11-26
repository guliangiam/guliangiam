package certs

import (
	appcerts "github.com/guliangiam/guliangiam/internal/app/certs"
	"github.com/guliangiam/guliangiam/internal/transport/http/presenter"
)

type ListCertsResponse = presenter.ListResponse[appcerts.CertListItem]
type CertResponse = appcerts.CertDetail

// CertExportResponse carries the full stored PEM material for download and
// copy flows. It is served only on the export permission point, never on the
// masked detail route.
type CertExportResponse struct {
	Name        string `json:"name"`
	Certificate string `json:"certificate"`
	PrivateKey  string `json:"privateKey"`
}
