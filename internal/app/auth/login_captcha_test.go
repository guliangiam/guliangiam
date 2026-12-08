package auth

import (
	"context"
	"testing"

	"github.com/guliangiam/guliangiam/internal/domain/applications"
	captchaproviderdomain "github.com/guliangiam/guliangiam/internal/domain/captchaproviders"
	captchamock "github.com/guliangiam/guliangiam/internal/domain/captchaproviders/mock"
	ldapdomain "github.com/guliangiam/guliangiam/internal/domain/ldaps"
	orgdomain "github.com/guliangiam/guliangiam/internal/domain/organizations"
	userdomain "github.com/guliangiam/guliangiam/internal/domain/users"
	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

// newCaptchaGateUow wires the login test UOW with an enabled "default" captcha
// provider so EnforceCaptcha resolves a row and the gate becomes fail-close.
func newCaptchaGateUow(
	ctrl *gomock.Controller,
	org *orgdomain.Organization,
	user *userdomain.User,
	app *applications.Application,
) *loginTestUnitOfWork {
	uow := newTestUow(org, user, app)
	repo := captchamock.NewMockRepository(ctrl)
	repo.EXPECT().
		List(gomock.Any(), gomock.Any()).
		Return([]*captchaproviderdomain.CaptchaProvider{{ProviderType: "default"}}, int64(1), nil).
		AnyTimes()
	uow.captchaRepo = repo
	return uow
}

func TestLogin_CaptchaEnabled_MissingToken_Rejected(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()
	uow := newCaptchaGateUow(ctrl, newTestOrg(), newTestUser(), newTestApp())
	svc := newTestService(uow)
	svc.CaptchaFactory = &fakeCaptchaFactory{verifyResult: true}

	// Even correct credentials must be rejected: the gate runs before any
	// credential check, so no session may be created.
	_, err := svc.Login(context.Background(), LoginCommand{
		OrganizationSlug: testOrgSlug,
		Username:         testUsername,
		Password:         testPassword,
		ApplicationID:    testAppID,
	})
	require.Error(t, err)
	assert.Equal(t, apperrors.CodeInvalidArgument, apperrors.FromError(err).Code)
	assert.Empty(t, uow.sessRepo.sessions)
}

func TestLogin_CaptchaEnabled_ValidToken_Succeeds(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()
	uow := newCaptchaGateUow(ctrl, newTestOrg(), newTestUser(), newTestApp())
	svc := newTestService(uow)
	factory := &fakeCaptchaFactory{verifyResult: true}
	svc.CaptchaFactory = factory

	result, err := svc.Login(context.Background(), LoginCommand{
		OrganizationSlug: testOrgSlug,
		Username:         testUsername,
		Password:         testPassword,
		ApplicationID:    testAppID,
		CaptchaToken:     "123456",
		CaptchaID:        "cap-1",
	})
	require.NoError(t, err)
	require.NotNil(t, result)
	assert.Equal(t, LoginStatusSuccess, result.Response.Status)
	// The default provider binds the response to the issued challenge id.
	assert.Equal(t, "cap-1:123456", factory.lastVerifyToken)
}

func TestLogin_CaptchaHiddenByApplication_SkipsOrganizationGate(t *testing.T) {
	ctrl := gomock.NewController(t)
	app := newTestApp(func(a *applications.Application) {
		a.SigninItems = []applications.SigninItemConfig{{Name: "Captcha", Visible: false}}
	})
	uow := newTestUow(newTestOrg(), newTestUser(), app)
	uow.captchaRepo = captchamock.NewMockRepository(ctrl)
	svc := newTestService(uow)
	svc.CaptchaFactory = &fakeCaptchaFactory{verifyResult: true}

	result, err := svc.Login(context.Background(), LoginCommand{
		OrganizationSlug: testOrgSlug,
		Username:         testUsername,
		Password:         testPassword,
		ApplicationID:    testAppID,
	})
	require.NoError(t, err)
	require.NotNil(t, result)
	assert.Equal(t, LoginStatusSuccess, result.Response.Status)
	assert.Len(t, uow.sessRepo.sessions, 1)
}

func TestLogin_CaptchaVisibleWithoutOrganizationProvider_Succeeds(t *testing.T) {
	ctrl := gomock.NewController(t)
	uow := newTestUow(newTestOrg(), newTestUser(), newTestApp())
	repo := captchamock.NewMockRepository(ctrl)
	repo.EXPECT().List(gomock.Any(), gomock.Any()).Return(nil, int64(0), nil)
	uow.captchaRepo = repo
	svc := newTestService(uow)
	svc.CaptchaFactory = &fakeCaptchaFactory{verifyResult: true}

	result, err := svc.Login(context.Background(), LoginCommand{
		OrganizationSlug: testOrgSlug,
		Username:         testUsername,
		Password:         testPassword,
		ApplicationID:    testAppID,
	})
	require.NoError(t, err)
	require.NotNil(t, result)
	assert.Equal(t, LoginStatusSuccess, result.Response.Status)
}

func TestLoginWithLDAP_CaptchaHiddenByApplication_SkipsOrganizationGate(t *testing.T) {
	ctrl := gomock.NewController(t)
	originalBind := ldapBindAndSearchFunc
	ldapBindAndSearchFunc = func(context.Context, string, int, string, string, string, bool, string, string, string, string) (*LdapUserInfo, error) {
		return &LdapUserInfo{UID: testUsername, CommonName: testUsername}, nil
	}
	t.Cleanup(func() { ldapBindAndSearchFunc = originalBind })

	uow, _ := newRotationTestUow(t, nil)
	uow.appRepo.apps[testAppID].SigninItems = []applications.SigninItemConfig{{Name: "Captcha", Visible: false}}
	uow.captchaRepo = captchamock.NewMockRepository(ctrl)
	uow.ldapRepo = &staticLdapRepository{ldap: &ldapdomain.Ldap{
		ID:             rotationTestLdapID,
		OrganizationID: testOrgID,
		Host:           "ldap.example.com",
		Port:           389,
		BaseDN:         "dc=example,dc=com",
		IsEnabled:      true,
	}}
	svc := newRotationTestService(uow)
	svc.CaptchaFactory = &fakeCaptchaFactory{verifyResult: true}

	result, err := svc.LoginWithLDAP(context.Background(), LdapLoginCommand{
		OrganizationSlug: testOrgSlug,
		Username:         testUsername,
		Password:         testPassword,
		LdapID:           rotationTestLdapID,
		ApplicationID:    testAppID,
	})
	require.NoError(t, err)
	require.NotNil(t, result)
	assert.Equal(t, LoginStatusSuccess, result.Response.Status)
	assert.Len(t, uow.sessRepo.sessions, 1)
}

func TestSignup_CaptchaHiddenByApplication_SkipsOrganizationGate(t *testing.T) {
	ctrl := gomock.NewController(t)
	app := newTestApp(func(a *applications.Application) {
		a.SignupItems = []applications.SignupItem{{Name: "Captcha", Visible: false}}
	})
	uow := newTestUow(newTestOrg(), newTestUser(), app)
	uow.userRepo.users = map[string]*userdomain.User{}
	uow.userRepo.usersByOrg = map[string]map[string]*userdomain.User{testOrgID: {}}
	uow.captchaRepo = captchamock.NewMockRepository(ctrl)
	svc := newTestService(uow)
	svc.CaptchaFactory = &fakeCaptchaFactory{verifyResult: true}

	result, err := svc.Signup(context.Background(), SignupCommand{
		OrganizationSlug: testOrgSlug,
		Username:         "newuser",
		Password:         "Signup!A2026Lp4$",
		Email:            "newuser@example.com",
		SignupAppID:      testAppID,
	})
	require.NoError(t, err)
	require.NotNil(t, result)
	assert.NotEmpty(t, result.UserID)
}

func TestLoginWithLDAP_CaptchaEnabled_MissingToken_Rejected(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()
	uow := newCaptchaGateUow(ctrl, newTestOrg(), newTestUser(), newTestApp())
	svc := newTestService(uow)
	svc.CaptchaFactory = &fakeCaptchaFactory{verifyResult: true}

	// The LDAP channel must not bypass the organization captcha policy; the
	// gate fires before any directory bind is attempted.
	_, err := svc.LoginWithLDAP(context.Background(), LdapLoginCommand{
		OrganizationSlug: testOrgSlug,
		Username:         testUsername,
		Password:         testPassword,
		ApplicationID:    testAppID,
	})
	require.Error(t, err)
	assert.Equal(t, apperrors.CodeInvalidArgument, apperrors.FromError(err).Code)
}
