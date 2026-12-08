package invitations

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	appinvitations "github.com/guliangiam/guliangiam/internal/app/invitations"
	appuow "github.com/guliangiam/guliangiam/internal/app/uow"
	audituow "github.com/guliangiam/guliangiam/internal/app/uow/mock"
	domain "github.com/guliangiam/guliangiam/internal/domain/invitations"
	userdomain "github.com/guliangiam/guliangiam/internal/domain/users"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
	"github.com/guliangiam/guliangiam/internal/platform/tenantctx"
	authtransport "github.com/guliangiam/guliangiam/internal/transport/http/api/v1/auth"
	"github.com/stretchr/testify/require"
)

type createActorUserRepo struct {
	userdomain.Repository
}

func (r *createActorUserRepo) GetByIDForOrganization(_ context.Context, id, organizationID string) (*userdomain.User, error) {
	if organizationID != trustedOrg {
		return nil, apperrors.NewNotFound("user not found")
	}
	return &userdomain.User{ID: id, OrganizationID: organizationID}, nil
}

type createActorInvitationRepo struct {
	domain.Repository
	created *domain.Invitation
}

func (r *createActorInvitationRepo) Create(_ context.Context, invitation *domain.Invitation) error {
	r.created = invitation
	return nil
}

type createActorUoW struct {
	audituow.AuditUOW
	invitations *createActorInvitationRepo
	users       userdomain.Repository
}

func (u *createActorUoW) Invitations() domain.Repository { return u.invitations }
func (u *createActorUoW) Users() userdomain.Repository   { return u.users }
func (u *createActorUoW) WithinTransaction(ctx context.Context, fn func(context.Context, appuow.UnitOfWork) error) error {
	return fn(ctx, u)
}

type createActorClock struct{}

func (createActorClock) Now() time.Time { return time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC) }

type createActorUUID struct{}

func (createActorUUID) NewString() (string, error) {
	return "01900000-0000-7000-8000-000000000999", nil
}

func TestCreateInvitation_CrossTenantScopeAllowsTargetMemberAsInviter(t *testing.T) {
	repo := &createActorInvitationRepo{}
	uow := &createActorUoW{invitations: repo, users: &createActorUserRepo{}}
	service := appinvitations.Service{Clock: createActorClock{}, UUID: createActorUUID{}, UOW: uow}
	router := chi.NewRouter()
	RegisterChiRoutes(router, Handler{Service: service})

	const actorID = "55555555-5555-5555-5555-555555555555"
	const invitedBy = "66666666-6666-6666-6666-666666666666"
	body := `{"organizationId":"` + trustedOrg + `","email":"new@example.com","invitedBy":"` + invitedBy + `","validDays":7}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/invitations", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	ctx := tenantctx.WithTenantScope(req.Context(), trustedOrg, "target", tenantctx.TenantFilterCross)
	ctx = authtransport.WithSessionContext(ctx, authtransport.SessionContext{UserID: actorID})
	req = req.WithContext(ctx)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, req)

	require.Equal(t, http.StatusCreated, recorder.Code, recorder.Body.String())
	require.NotNil(t, repo.created)
	require.Equal(t, invitedBy, repo.created.InvitedBy)
	require.Equal(t, trustedOrg, repo.created.OrganizationID)
}
