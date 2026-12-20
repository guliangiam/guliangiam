package auth

import (
	"testing"

	applicationdomain "github.com/guliangiam/guliangiam/internal/domain/applications"
	orgdomain "github.com/guliangiam/guliangiam/internal/domain/organizations"
)

// F2：app-login 的 passwordAllowed 只是投影；本地凭据登录入口必须同样拦截。
func TestEnsureLocalSigninAllowed(t *testing.T) {
	org := &orgdomain.Organization{}
	tests := []struct {
		name       string
		orgDisable bool
		appDisable bool
		methods    []string
		wantErr    bool
	}{
		{name: "unconfigured allows password", methods: nil},
		{name: "password method allows", methods: []string{"password"}},
		{name: "ldap method allows", methods: []string{"ldap"}},
		{name: "sso only rejects", methods: []string{"wechat"}, wantErr: true},
		{name: "unknown method fails closed", methods: []string{"Passwrod"}, wantErr: true},
		{name: "application disabled rejects", appDisable: true, methods: []string{"password"}, wantErr: true},
		{name: "organization disabled rejects", orgDisable: true, methods: nil, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			organization := org
			organization.DisableSignin = tt.orgDisable
			application := &applicationdomain.Application{
				DisableSignin: tt.appDisable,
				SigninMethods: tt.methods,
			}
			allowed := ensureLocalSigninAllowed(organization, application)
			if tt.wantErr && allowed {
				t.Fatal("expected rejection, got allowed")
			}
			if !tt.wantErr && !allowed {
				t.Fatal("expected allowed, got rejection")
			}
		})
	}
}
