package host

import (
	"context"
	"slices"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/connectors/connectorstest"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func deviceSignInConnector(t *testing.T) *contracts.Connector {
	t.Helper()
	fake := connectorstest.New(t, "forgefix")
	fake.UseOAuth(contracts.OAuthEndpoint{AuthURL: "https://auth.example.test/authorize", TokenURL: "https://auth.example.test/token", ClientID: "client"})
	fake.UseSignInPages(contracts.ConnectorPages{Install: "https://forge.example.test/install"}, "forge.example.test")
	return fake.Connector()
}

func TestTheLoginCommandTheScreenShowsIsACommandOfTheConnectorTree(t *testing.T) {
	connector := deviceSignInConnector(t)
	sign, err := NewSignInConnections(t.TempDir()+"/state.json", connector)
	if err != nil {
		t.Fatal(err)
	}
	verbs := newConnectorVerbs(newHostMessages(), clitext.NewMessages(), func() i18n.Language { return i18n.English }, state.NewState(t.TempDir()+"/state.json"), t.TempDir(), nil, connector)
	node, err := verbs.node()
	if err != nil {
		t.Fatal(err)
	}
	reg := cli.NewRegistry(clitext.NewMessages())
	if err := reg.Mount(contracts.Native(), node); err != nil {
		t.Fatal(err)
	}
	cmds := reg.Commands()
	login := sign.LoginCommand()
	if !slices.ContainsFunc(cmds, func(cmd contracts.Cmd) bool { return slices.Equal(cmd.Path, login) }) {
		t.Fatalf("the login command %v is not a command of the connector tree", login)
	}
}

func TestTheSettingsAForgeScreenShowsLeaveOutSecretsAndSignInOnlyOnes(t *testing.T) {
	sign := SignInConnections{kind: contracts.ConnectorKind{Settings: []contracts.ConnectorSetting{
		{Key: "host"},
		{Key: "token", Secret: true},
		{Key: "code", SignInOnly: true},
	}}}
	settings := sign.Settings()
	if len(settings) != 1 || settings[0].Key != "host" {
		t.Fatalf("Settings() = %+v, want only the host setting", settings)
	}
}

func TestAForgeWithoutAConnectionIsNotConnected(t *testing.T) {
	sign, err := NewSignInConnections(t.TempDir()+"/state.json", deviceSignInConnector(t))
	if err != nil {
		t.Fatal(err)
	}
	forgeHost, err := sign.DefaultHost()
	if err != nil {
		t.Fatal(err)
	}
	account, err := sign.Account(context.Background(), forgeHost)
	if err != nil || account.Connected {
		t.Fatalf("Account = %+v, %v, want not connected and no error on an empty state", account, err)
	}
}
