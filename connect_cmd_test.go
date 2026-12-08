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
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/connectors/connectorstest"
	"github.com/Herrscherd/herrscher/core/forgeport"
	"github.com/Herrscherd/herrscher/core/host"
)

const (
	connectTestClientID = "Iv1-connect-test"
	connectTestAccess   = "ghu_connect_test_access"
	connectTestRefresh  = "ghr_connect_test_refresh"
	connectTestFolders  = "herrscherd/herrscher"
)

func isolateConnectState(t *testing.T) {
	t.Helper()
	keyring.MockInit()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("HERRSCHER_STATE_DIR", t.TempDir())
}

func connectFixture(t *testing.T, expiry time.Time) host.GitHubConnections {
	t.Helper()
	isolateConnectState(t)
	fake := connectorstest.New(t, forgeport.KindGitHub)
	fake.UseOAuth(contracts.OAuthEndpoint{
		AuthURL:  "https://github.com/login/device",
		TokenURL: "https://github.com/login/oauth/access_token",
		ClientID: connectTestClientID,
	})
	fake.GrantTokens(connectTestAccess, connectTestRefresh, expiry)
	github, err := host.NewGitHubConnections(filepath.Join(t.TempDir(), "state.json"), fake.Connector())
	if err != nil {
		t.Fatalf("NewGitHubConnections: %v", err)
	}
	return github
}

func usableUntil() time.Time {
	return time.Now().Add(time.Hour)
}

func runConnectCommand(t *testing.T, github host.GitHubConnections, args ...string) (string, error) {
	t.Helper()
	var out bytes.Buffer
	err := dispatchConnect(t.Context(), testMessages(), testLang(), github, args, &out)
	return out.String(), err
}

func connectGitHubForTest(t *testing.T, github host.GitHubConnections) {
	t.Helper()
	if _, err := runConnectCommand(t, github, connectProviderGitHub, connectArgFolders, connectTestFolders); err != nil {
		t.Fatalf("connect github: %v", err)
	}
}

func translatedText(key clitext.Key, params clitext.Params) string {
	return testMessages().For(testLang()).Text(key, params)
}

func TestConnectGitHubStoresOneConnectionNamedGitHub(t *testing.T) {
	github := connectFixture(t, usableUntil())
	out, err := runConnectCommand(t, github, connectProviderGitHub, connectArgFolders, connectTestFolders)
	if err != nil {
		t.Fatalf("connect github: %v", err)
	}
	if want := translatedText(clitext.ConnectDone, clitext.Params{clitext.ParamHost: connectDefaultHost}); !strings.Contains(out, want) {
		t.Fatalf("connect output = %q, want %q", out, want)
	}
	connections, err := github.Connections(t.Context())
	if err != nil {
		t.Fatalf("Connections: %v", err)
	}
	if len(connections) != 1 || connections[0].Name != "github" || connections[0].Host.String() != connectDefaultHost {
		t.Fatalf("connections = %+v, want one connection named github on %s", connections, connectDefaultHost)
	}
}

func TestStatusReportsAUsableConnectionWithoutRevealingItsTokens(t *testing.T) {
	github := connectFixture(t, usableUntil())
	connectGitHubForTest(t, github)
	out, err := runConnectCommand(t, github, connectSubStatus)
	if err != nil {
		t.Fatalf("status: %v", err)
	}
	if want := translatedText(clitext.ConnectAccessValid, nil); !strings.Contains(out, want) {
		t.Fatalf("status = %q, want the access %q", out, want)
	}
	if !strings.Contains(out, "connection github") {
		t.Fatalf("status = %q, want the connection name", out)
	}
	for _, secret := range []string{connectTestAccess, connectTestRefresh} {
		if strings.Contains(out, secret) {
			t.Fatalf("status printed a token: %q", out)
		}
	}
}

func TestStatusWithoutAConnectionSaysSo(t *testing.T) {
	github := connectFixture(t, usableUntil())
	out, err := runConnectCommand(t, github, connectSubStatus)
	if err != nil {
		t.Fatalf("status: %v", err)
	}
	if want := translatedText(clitext.ConnectNone, nil); !strings.Contains(out, want) {
		t.Fatalf("status = %q, want %q", out, want)
	}
}

func TestLogoutRemovesTheConnectionAndItsSecrets(t *testing.T) {
	github := connectFixture(t, usableUntil())
	connectGitHubForTest(t, github)
	out, err := runConnectCommand(t, github, connectSubLogout)
	if err != nil {
		t.Fatalf("logout: %v", err)
	}
	if want := translatedText(clitext.ConnectLogoutDone, clitext.Params{clitext.ParamHost: connectDefaultHost}); !strings.Contains(out, want) {
		t.Fatalf("logout = %q, want %q", out, want)
	}
	connections, err := github.Connections(t.Context())
	if err != nil {
		t.Fatalf("Connections: %v", err)
	}
	if len(connections) != 0 {
		t.Fatalf("connections after logout = %+v, want none", connections)
	}
	again, err := runConnectCommand(t, github, connectSubLogout)
	if err != nil {
		t.Fatalf("second logout: %v", err)
	}
	if want := translatedText(clitext.ConnectLogoutNothing, clitext.Params{clitext.ParamHost: connectDefaultHost}); !strings.Contains(again, want) {
		t.Fatalf("second logout = %q, want %q", again, want)
	}
}

func TestLogoutSaysTheTokenIsNotRevokedAndNamesTheAppPage(t *testing.T) {
	github := connectFixture(t, usableUntil())
	connectGitHubForTest(t, github)
	out, err := runConnectCommand(t, github, connectSubLogout)
	if err != nil {
		t.Fatalf("logout: %v", err)
	}
	want := translatedText(clitext.ConnectLogoutRevoke, clitext.Params{clitext.ParamURL: gitHubAppRevokeURLBase + connectTestClientID})
	if !strings.Contains(out, want) {
		t.Fatalf("logout = %q, want %q", out, want)
	}
}

func TestParseConnectArgsReadsTheHostAndTheFolders(t *testing.T) {
	cases := []struct {
		name    string
		args    []string
		host    string
		folders []string
	}{
		{"defaults", nil, connectDefaultHost, nil},
		{"host with equals", []string{"--host=ghe.example.com"}, "ghe.example.com", nil},
		{"host with next argument", []string{connectArgHost, "ghe.example.com"}, "ghe.example.com", nil},
		{"folders", []string{connectArgFolders, "a/b,c/d"}, connectDefaultHost, []string{"a/b", "c/d"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts, err := parseConnectArgs(testMessages(), testLang(), tc.args)
			if err != nil {
				t.Fatalf("parseConnectArgs(%q): %v", tc.args, err)
			}
			if opts.host.String() != tc.host {
				t.Fatalf("host = %q, want %q", opts.host, tc.host)
			}
			if strings.Join(opts.folders, ",") != strings.Join(tc.folders, ",") {
				t.Fatalf("folders = %q, want %q", opts.folders, tc.folders)
			}
		})
	}
}

func TestParseConnectArgsRefusesBadInput(t *testing.T) {
	cases := map[string][]string{
		"host without value":    {connectArgHost},
		"folders without value": {connectArgFolders},
		"host with userinfo":    {"--host=user@github.com"},
		"host with port zero":   {"--host=github.com:0"},
		"folder escaping root":  {connectArgFolders, "../escape"},
	}
	for name, args := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := parseConnectArgs(testMessages(), testLang(), args); err == nil {
				t.Fatalf("parseConnectArgs(%q) accepted bad input", args)
			}
		})
	}
}

func TestConnectFailureNamesTheHostAndTheCause(t *testing.T) {
	forgeHost, err := contracts.ParseForgeHost(connectDefaultHost)
	if err != nil {
		t.Fatalf("ParseForgeHost: %v", err)
	}
	cause := errors.New("the vault is locked")
	err = connectFailure(testMessages(), testLang(), forgeHost, cause)
	if err == nil || !strings.Contains(err.Error(), connectDefaultHost) || !strings.Contains(err.Error(), cause.Error()) {
		t.Fatalf("connectFailure = %v, want the host and the cause", err)
	}
}
