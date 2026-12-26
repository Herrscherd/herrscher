package accounts

import (
	"errors"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

type identityReader struct {
	login string
	named bool
	asked *bool
}

func (r identityReader) Login([]byte) (string, bool) {
	if r.asked != nil {
		*r.asked = true
	}
	return r.login, r.named
}

func signedInAs(signedIn bool) func([]byte) (bool, error) {
	return func([]byte) (bool, error) { return signedIn, nil }
}

func TestConnectedAccountNamesItsLogin(t *testing.T) {
	status, err := readLoginStatus(nil, signedInAs(true), identityReader{login: "ana@example.com", named: true})
	if err != nil || status != (LoginStatus{Connected: true, Login: "ana@example.com"}) {
		t.Fatalf("readLoginStatus = %+v, %v, want connected as ana@example.com", status, err)
	}
}

func TestConnectedAccountWithoutANamedLoginHasNone(t *testing.T) {
	for name, identity := range map[string]contracts.LoginIdentityReader{
		"no identity reader": nil,
		"output names none":  identityReader{login: "ghost@example.com", named: false},
	} {
		t.Run(name, func(t *testing.T) {
			status, err := readLoginStatus(nil, signedInAs(true), identity)
			if err != nil || status != (LoginStatus{Connected: true}) {
				t.Fatalf("readLoginStatus = %+v, %v, want connected without a login", status, err)
			}
		})
	}
}

func TestDisconnectedAccountNeverCarriesALogin(t *testing.T) {
	asked := false
	status, err := readLoginStatus(nil, signedInAs(false), identityReader{login: "ana@example.com", named: true, asked: &asked})
	if err != nil || status != (LoginStatus{}) {
		t.Fatalf("readLoginStatus = %+v, %v, want disconnected without a login", status, err)
	}
	if asked {
		t.Fatal("the login was read from an output that says the CLI is signed out")
	}
}

func TestUnreadableStatusIsNotAConnection(t *testing.T) {
	failing := func([]byte) (bool, error) { return false, errors.New("unrecognised") }
	status, err := readLoginStatus(nil, failing, identityReader{login: "ana@example.com", named: true})
	if err == nil || status != (LoginStatus{}) {
		t.Fatalf("readLoginStatus = %+v, %v, want no status and an error", status, err)
	}
}
