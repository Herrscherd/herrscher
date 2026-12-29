package manage

import (
	"context"
	"slices"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/backend"
	"github.com/Herrscherd/herrscher-contracts/connector"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/connectors/connectorcmd"
	"github.com/Herrscherd/herrscher/core/connectors/connectorstest"
	"github.com/Herrscherd/herrscher/core/operatorterminal"
)

func forgeFixture(t *testing.T) *connector.Connector {
	t.Helper()
	fake := connectorstest.New(t, "forgefix")
	fake.UseOAuth(connector.OAuthEndpoint{AuthURL: "https://auth.example.test/authorize", TokenURL: "https://auth.example.test/token", ClientID: "client"})
	fake.UseSignInPages(connector.Pages{Install: "https://forge.example.test/install"}, "forge.example.test")
	return fake.Connector()
}

func forgeFixtureSignIn(t *testing.T) connectors.ForgeSignIn {
	t.Helper()
	sign, err := connectors.NewForgeSignIn(operatorterminal.Connector(clitext.NewMessages(), t.TempDir()+"/state.json", forgeFixture(t)))
	if err != nil {
		t.Fatal(err)
	}
	return sign
}

func defaultForgeHost(t *testing.T, sign connectors.ForgeSignIn) contracts.ForgeHost {
	t.Helper()
	forgeHost, err := sign.DefaultHost()
	if err != nil {
		t.Fatal(err)
	}
	return forgeHost
}

func TestTheForgeScreenOffersTheDeviceModeWithItsLoginCommand(t *testing.T) {
	sign := forgeFixtureSignIn(t)
	report := forgeScreenOf(clitext.NewMessages(), sign, defaultForgeHost(t, sign), false)
	if !report.Declared || len(report.Modes) != 1 {
		t.Fatalf("report = %+v, want one declared device mode", report)
	}
	mode := report.Modes[0]
	if mode.Form != backend.LoginDevice || !slices.Equal(mode.Login, []string{"forgefix", "add"}) {
		t.Fatalf("mode = %+v, want the device form with the login command forgefix add", mode)
	}
}

func TestTheLoginCommandTheForgeScreenShowsIsACommandOfTheConnector(t *testing.T) {
	conn := forgeFixture(t)
	commands, err := connectorcmd.New(connectorcmd.Needs{
		Service: connectors.NewService(connectors.Open(t.TempDir(), conn.Family()), conn),
	})
	if err != nil {
		t.Fatal(err)
	}
	sign := forgeFixtureSignIn(t)
	login := forgeScreenOf(clitext.NewMessages(), sign, defaultForgeHost(t, sign), false).Modes[0].Login
	if !commands.Owns(login) {
		t.Fatalf("the login command %v is not a command of the connector", login)
	}
}

func TestTheForgeScreenShowsItsHostWithTheDefaultValue(t *testing.T) {
	report := forgeScreenOf(clitext.NewMessages(), forgeFixtureSignIn(t), defaultForgeHost(t, forgeFixtureSignIn(t)), false)
	fields := report.Modes[0].Fields
	if len(fields) != 1 || fields[0].Key != "host" || !fields[0].Set || fields[0].Value != "forge.example.test" {
		t.Fatalf("fields = %+v, want the host set to forge.example.test", fields)
	}
}

func TestTheForgeScreenIsConfiguredOnlyWhenAConnectionExists(t *testing.T) {
	sign := forgeFixtureSignIn(t)
	if forgeScreenOf(clitext.NewMessages(), sign, defaultForgeHost(t, sign), false).Configured {
		t.Fatal("a forge without a connection is configured")
	}
	if !forgeScreenOf(clitext.NewMessages(), sign, defaultForgeHost(t, sign), true).Configured {
		t.Fatal("a forge with a connection is not configured")
	}
}

func TestTheForgeTitleFallsBackToItsFamilyWhenNoForgeIsBuilt(t *testing.T) {
	if title := forgeScreenOf(clitext.NewMessages(), forgeFixtureSignIn(t), defaultForgeHost(t, forgeFixtureSignIn(t)), false).Title; title != "forgefix" {
		t.Fatalf("Title = %q, want the family when no forge declares a name", title)
	}
}

func TestAnUnknownKindIsNotFoundOnTheForgeScreen(t *testing.T) {
	_, found, err := screenReportOf(context.Background(), clitext.NewMessages(), "no-such-kind", fixtureEnv(nil))
	if err != nil || found {
		t.Fatalf("screenReportOf = found %v, err %v, want not found and no error", found, err)
	}
}
