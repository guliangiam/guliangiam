package notifications

import (
	"context"
	"testing"

	uowmock "github.com/guliangiam/guliangiam/internal/app/uow/mock"
	providersdomain "github.com/guliangiam/guliangiam/internal/domain/notificationproviders"
	npmock "github.com/guliangiam/guliangiam/internal/domain/notificationproviders/mock"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

// BE-B-3: a providerId belonging to another organization must be rejected
// before any notification fact or ledger row is written.
func TestService_CreateNotification_CrossTenantProviderRejected(t *testing.T) {
	t.Parallel()
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	uow := uowmock.NewAuditUnitOfWork(ctrl)
	npRepo := npmock.NewMockRepository(ctrl)

	uow.EXPECT().NotificationProviders().Return(npRepo).AnyTimes()
	npRepo.EXPECT().GetByIDForOrganization(gomock.Any(), "prov-other", "org-1").
		Return(nil, apperrors.NewNotFound("notification provider not found"))

	svc := Service{UOW: uow, Publisher: &Publisher{}}

	_, err := svc.CreateNotification(context.Background(), CreateNotificationCommand{
		OrganizationID: "org-1",
		ProviderID:     "prov-other",
		Recipient:      "user@example.com",
		Subject:        "s",
		Content:        "c",
	})
	require.Error(t, err)
	assert.Equal(t, apperrors.CodeNotFound, apperrors.FromError(err).Code)
}

// Defense in depth: even if the scoped lookup returned a foreign provider,
// the explicit organization comparison must reject it.
func TestService_CreateNotification_ProviderOrgMismatchRejected(t *testing.T) {
	t.Parallel()
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	uow := uowmock.NewAuditUnitOfWork(ctrl)
	npRepo := npmock.NewMockRepository(ctrl)

	uow.EXPECT().NotificationProviders().Return(npRepo).AnyTimes()
	npRepo.EXPECT().GetByIDForOrganization(gomock.Any(), "prov-1", "org-1").
		Return(&providersdomain.NotificationProvider{ID: "prov-1", OrganizationID: "org-2"}, nil)

	svc := Service{UOW: uow, Publisher: &Publisher{}}

	_, err := svc.CreateNotification(context.Background(), CreateNotificationCommand{
		OrganizationID: "org-1",
		ProviderID:     "prov-1",
		Recipient:      "user@example.com",
	})
	require.Error(t, err)
	assert.Equal(t, apperrors.CodeNotFound, apperrors.FromError(err).Code)
}

func TestService_CreateNotification_MissingProviderID(t *testing.T) {
	t.Parallel()
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	uow := uowmock.NewAuditUnitOfWork(ctrl)
	svc := Service{UOW: uow, Publisher: &Publisher{}}

	_, err := svc.CreateNotification(context.Background(), CreateNotificationCommand{
		OrganizationID: "org-1",
		Recipient:      "user@example.com",
	})
	require.Error(t, err)
	assert.Equal(t, apperrors.CodeInvalidArgument, apperrors.FromError(err).Code)
}

func TestService_CreateNotification_RequiresPublisher(t *testing.T) {
	t.Parallel()
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	svc := Service{UOW: uowmock.NewAuditUnitOfWork(ctrl)}
	_, err := svc.CreateNotification(context.Background(), CreateNotificationCommand{
		OrganizationID: "org-1",
		ProviderID:     "prov-1",
		Recipient:      "user@example.com",
	})
	require.Error(t, err)
	assert.Equal(t, apperrors.CodeInternal, apperrors.FromError(err).Code)
}
