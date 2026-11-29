package ldapsync

import (
	"context"
	"errors"
	"net"
	"strconv"
	"strings"
	"testing"

	"github.com/guliangiam/guliangiam/internal/domain/ldaps"
	ldapsmock "github.com/guliangiam/guliangiam/internal/domain/ldaps/mock"
	"go.uber.org/mock/gomock"
)

func TestConnectLDAPBlocksUnsafeTargetsBeforeDial(t *testing.T) {
	for _, useTLS := range []bool{false, true} {
		name := "ldap"
		if useTLS {
			name = "ldaps"
		}
		t.Run(name, func(t *testing.T) {
			listener, err := net.Listen("tcp4", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			defer listener.Close()

			dialed := make(chan bool, 1)
			go func() {
				conn, acceptErr := listener.Accept()
				if acceptErr != nil {
					dialed <- false
					return
				}
				conn.Close()
				dialed <- true
			}()

			host, portString, err := net.SplitHostPort(listener.Addr().String())
			if err != nil {
				t.Fatal(err)
			}
			port, err := strconv.Atoi(portString)
			if err != nil {
				t.Fatal(err)
			}

			conn, err := connectLDAP(context.Background(), &ldaps.Ldap{Host: host, Port: port, EnableSsl: useTLS})
			if conn != nil {
				conn.Close()
			}
			listener.Close()
			if <-dialed {
				t.Fatal("unsafe LDAP target reached the TCP listener")
			}
			if err == nil || !strings.Contains(err.Error(), "ssrf: blocked target") {
				t.Fatalf("connectLDAP() error = %v, want SSRF rejection", err)
			}
		})
	}
}

func TestExecuteSyncHonorsCanceledContextBeforeDial(t *testing.T) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()

	dialed := make(chan bool, 1)
	go func() {
		conn, acceptErr := listener.Accept()
		if acceptErr != nil {
			dialed <- false
			return
		}
		conn.Close()
		dialed <- true
	}()

	host, portString, err := net.SplitHostPort(listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(portString)
	if err != nil {
		t.Fatal(err)
	}

	ctrl := gomock.NewController(t)
	ldapRepo := ldapsmock.NewMockRepository(ctrl)
	ldapRepo.EXPECT().GetByID(gomock.Any(), "ldap-1").Return(&ldaps.Ldap{
		ID: "ldap-1", Host: host, Port: port,
	}, nil)
	svc := NewService(newFakeSyncRepo(), ldapRepo, nil)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = svc.executeSync(ctx, &ldaps.LdapSyncConfig{LdapID: "ldap-1"})
	listener.Close()
	if <-dialed {
		t.Fatal("canceled sync reached the TCP listener")
	}
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("executeSync() error = %v, want context.Canceled", err)
	}
}

func TestDefaultAttributeMapping_ActiveDirectory(t *testing.T) {
	mapping := defaultAttributeMapping("ActiveDirectory")
	if mapping.Username != "sAMAccountName" {
		t.Errorf("AD Username = %q, want sAMAccountName", mapping.Username)
	}
	if mapping.DisplayName != "displayName" {
		t.Errorf("AD DisplayName = %q, want displayName", mapping.DisplayName)
	}
	if mapping.Email != "mail" {
		t.Errorf("AD Email = %q, want mail", mapping.Email)
	}
}

func TestDefaultAttributeMapping_OpenLDAP(t *testing.T) {
	mapping := defaultAttributeMapping("OpenLDAP")
	if mapping.Username != "uid" {
		t.Errorf("OpenLDAP Username = %q, want uid", mapping.Username)
	}
	if mapping.DisplayName != "cn" {
		t.Errorf("OpenLDAP DisplayName = %q, want cn", mapping.DisplayName)
	}
	if mapping.Email != "mail" {
		t.Errorf("OpenLDAP Email = %q, want mail", mapping.Email)
	}
}

func TestDefaultAttributeMapping_CaseInsensitive(t *testing.T) {
	mapping := defaultAttributeMapping("activedirectory")
	if mapping.Username != "sAMAccountName" {
		t.Errorf("case-insensitive AD Username = %q, want sAMAccountName", mapping.Username)
	}
}

func TestDefaultAttributeMapping_UnknownType(t *testing.T) {
	mapping := defaultAttributeMapping("FreeIPA")
	if mapping.Username != "uid" {
		t.Errorf("unknown type Username = %q, want uid (OpenLDAP default)", mapping.Username)
	}
}
