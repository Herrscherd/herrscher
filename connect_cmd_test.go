package main

import (
	"bytes"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/zalando/go-keyring"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/connector"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/connectors/connectorstest"
	"github.com/Herrscherd/herrscher/core/operatorterminal"
	"github.com/Herrscherd/herrscher/core/terminalcmd"
)

const (
	connectTestClientID    = "Iv1-connect-test"
	connectTestAccess      = "ghu_connect_test_access"
	connectTestRefresh     = "ghr_connect_test_refresh"
	connectTestFolders     = "herrscherd/herrscher"
	connectTestInstallPage = "https://forge.example.test/apps/herrscher-for-testforge/installations/new"
	connectTestRevokePage  = "https://forge.example.test/settings/connections/applications/"
	connectTestHost        = "forge.example.test"
	connectTestFamily      = "testforge"
)

func isolateConnectState(t *testing.T) {
	t.Helper()
	keyring.MockInit()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("HERRSCHER_STATE_DIR", t.TempDir())
}

func connectFixture(t *testing.T, expiry time.Time) connectors.ForgeSignIn {
	t.Helper()
	isolateConnectState(t)
	fake := connectorstest.New(t, connectTestFamily)
	fake.UseOAuth(connector.OAuthEndpoint{
		AuthURL:  "https://forge.example.test/login/device",
		TokenURL: "https://forge.example.test/login/oauth/access_token",
		ClientID: connectTestClientID,
	})
	fake.GrantTokens(connectTestAccess, connectTestRefresh, expiry)
	fake.UseSignInPages(connector.Pages{Install: connectTestInstallPage, Revoke: connectTestRevokePage + connectTestClientID}, connectTestHost)
	sign, err := connectors.NewForgeSignIn(operatorterminal.Connector(clitext.NewMessages(), filepath.Join(t.TempDir(), "state.json"), fake.Connector()))
	if err != nil {
		t.Fatalf("NewForgeSignIn: %v", err)
	}
	return sign
}

func usableUntil() time.Time {
	return time.Now().Add(time.Hour)
}

func connectLoginPath() []string {
	return []string{connectVerb, connectSubLogin}
}

func connectLogoutPath() []string {
	return []string{connectVerb, connectSubLogout}
}

func connectStatusPath() []string {
	return []string{connectVerb, connectSubStatus}
}

func runConnectCommand(t *testing.T, sign connectors.ForgeSignIn, path []string, input command.Input) (string, error) {
	t.Helper()
	var out bytes.Buffer
	err := connectRun(t.Context(), testMessages(), testLang(), []connectors.ForgeSignIn{sign}, path, input, &out)
	return out.String(), err
}

func loginInput(folders string) command.Input {
	return command.Input{Rest: []string{connectTestFamily}, Args: map[string]string{terminalcmd.ConnectFoldersParam: folders}}
}

func logoutInput() command.Input {
	return command.Input{Rest: []string{connectTestFamily}}
}

func connectForTest(t *testing.T, sign connectors.ForgeSignIn) {
	t.Helper()
	if _, err := runConnectCommand(t, sign, connectLoginPath(), loginInput(connectTestFolders)); err != nil {
		t.Fatalf("connect: %v", err)
	}
}

func translatedText(key clitext.Key, params clitext.Params) string {
	return testMessages().For(testLang()).Text(key, params)
}

func TestConnectStoresOneConnectionNamedAfterItsFamily(t *testing.T) {
	sign := connectFixture(t, usableUntil())
	out, err := runConnectCommand(t, sign, connectLoginPath(), loginInput(connectTestFolders))
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	if want := translatedText(clitext.ConnectDone, clitext.Params{clitext.ParamHost: connectTestHost}); !strings.Contains(out, want) {
		t.Fatalf("connect output = %q, want %q", out, want)
	}
	connections, err := sign.Connections(t.Context())
	if err != nil {
		t.Fatalf("Connections: %v", err)
	}
	if len(connections) != 1 || connections[0].Name != "testforge" || connections[0].Host.String() != connectTestHost {
		t.Fatalf("connections = %+v, want one connection named after its family on %s", connections, connectTestHost)
	}
}

func TestStatusReportsAUsableConnectionWithoutRevealingItsTokens(t *testing.T) {
	sign := connectFixture(t, usableUntil())
	connectForTest(t, sign)
	out, err := runConnectCommand(t, sign, connectStatusPath(), command.Input{})
	if err != nil {
		t.Fatalf("status: %v", err)
	}
	if want := translatedText(clitext.ConnectAccessValid, nil); !strings.Contains(out, want) {
		t.Fatalf("status = %q, want the access %q", out, want)
	}
	if !strings.Contains(out, "connection testforge") {
		t.Fatalf("status = %q, want the connection name", out)
	}
	for _, secret := range []string{connectTestAccess, connectTestRefresh} {
		if strings.Contains(out, secret) {
			t.Fatalf("status printed a token: %q", out)
		}
	}
}

func TestStatusWithoutAConnectionSaysSo(t *testing.T) {
	sign := connectFixture(t, usableUntil())
	out, err := runConnectCommand(t, sign, connectStatusPath(), command.Input{})
	if err != nil {
		t.Fatalf("status: %v", err)
	}
	if want := translatedText(clitext.ConnectNone, clitext.Params{clitext.ParamName: connectTestFamily}); !strings.Contains(out, want) {
		t.Fatalf("status = %q, want %q", out, want)
	}
}

func TestLogoutRemovesTheConnectionAndItsSecrets(t *testing.T) {
	sign := connectFixture(t, usableUntil())
	connectForTest(t, sign)
	out, err := runConnectCommand(t, sign, connectLogoutPath(), logoutInput())
	if err != nil {
		t.Fatalf("logout: %v", err)
	}
	if want := translatedText(clitext.ConnectLogoutDone, clitext.Params{clitext.ParamHost: connectTestHost}); !strings.Contains(out, want) {
		t.Fatalf("logout = %q, want %q", out, want)
	}
	connections, err := sign.Connections(t.Context())
	if err != nil {
		t.Fatalf("Connections: %v", err)
	}
	if len(connections) != 0 {
		t.Fatalf("connections after logout = %+v, want none", connections)
	}
	again, err := runConnectCommand(t, sign, connectLogoutPath(), logoutInput())
	if err != nil {
		t.Fatalf("second logout: %v", err)
	}
	if want := translatedText(clitext.ConnectLogoutNothing, clitext.Params{clitext.ParamHost: connectTestHost}); !strings.Contains(again, want) {
		t.Fatalf("second logout = %q, want %q", again, want)
	}
}

func TestLogoutSaysTheTokenIsNotRevokedAndNamesTheAppPage(t *testing.T) {
	sign := connectFixture(t, usableUntil())
	connectForTest(t, sign)
	out, err := runConnectCommand(t, sign, connectLogoutPath(), logoutInput())
	if err != nil {
		t.Fatalf("logout: %v", err)
	}
	want := translatedText(clitext.ConnectLogoutRevoke, clitext.Params{clitext.ParamURL: connectTestRevokePage + connectTestClientID})
	if !strings.Contains(out, want) {
		t.Fatalf("logout = %q, want %q", out, want)
	}
}

func TestConnectInputReadsTheHostAndTheFolders(t *testing.T) {
	sign := connectFixture(t, usableUntil())
	cases := []struct {
		name    string
		input   command.Input
		host    string
		folders []string
	}{
		{"defaults", command.Input{}, connectTestHost, nil},
		{"host given", command.Input{Args: map[string]string{terminalcmd.ConnectHostParam: "ghe.example.com"}}, "ghe.example.com", nil},
		{"folders", command.Input{Args: map[string]string{terminalcmd.ConnectFoldersParam: "a/b,c/d"}}, connectTestHost, []string{"a/b", "c/d"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			forgeHost, err := connectHostOf(testMessages(), testLang(), sign, tc.input)
			if err != nil {
				t.Fatalf("connectHostOf: %v", err)
			}
			if forgeHost.String() != tc.host {
				t.Fatalf("host = %q, want %q", forgeHost, tc.host)
			}
			folders, err := connectFoldersOf(tc.input)
			if err != nil {
				t.Fatalf("connectFoldersOf: %v", err)
			}
			if strings.Join(folders, ",") != strings.Join(tc.folders, ",") {
				t.Fatalf("folders = %q, want %q", folders, tc.folders)
			}
		})
	}
}

func TestConnectInputRefusesBadInput(t *testing.T) {
	sign := connectFixture(t, usableUntil())
	hosts := []string{"user@forge.example.test", "forge.example.test:0"}
	for _, value := range hosts {
		if _, err := connectHostOf(testMessages(), testLang(), sign, command.Input{Args: map[string]string{terminalcmd.ConnectHostParam: value}}); err == nil {
			t.Fatalf("connectHostOf(%q) accepted bad input", value)
		}
	}
	if _, err := connectFoldersOf(command.Input{Args: map[string]string{terminalcmd.ConnectFoldersParam: "../escape"}}); err == nil {
		t.Fatal("connectFoldersOf accepted a folder escaping the root")
	}
}

func TestConnectFailureNamesTheHostAndTheCause(t *testing.T) {
	forgeHost, err := contracts.ParseForgeHost(connectTestHost)
	if err != nil {
		t.Fatalf("ParseForgeHost: %v", err)
	}
	cause := errors.New("the vault is locked")
	err = connectFailure(testMessages(), testLang(), forgeHost, cause)
	if err == nil || !strings.Contains(err.Error(), connectTestHost) || !strings.Contains(err.Error(), cause.Error()) {
		t.Fatalf("connectFailure = %v, want the host and the cause", err)
	}
}
