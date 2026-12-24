package host

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/internal/oauthflow"
)

type fixedCredentials struct {
	contracts.ForgeCredentials

	err error
}

func (c fixedCredentials) Token(context.Context, contracts.ForgeHost) (contracts.ForgeToken, error) {
	if c.err != nil {
		return contracts.ForgeToken{}, c.err
	}
	return contracts.NewForgeToken("secret", "", contracts.TokenSourceSaved)
}

func forgeHostOf(t *testing.T, text string) contracts.ForgeHost {
	t.Helper()
	forgeHost, err := contracts.ParseForgeHost(text)
	if err != nil {
		t.Fatalf("ParseForgeHost(%q): %v", text, err)
	}
	return forgeHost
}

func TestAForgeWhoseTokenIsRefusedIsNotConnected(t *testing.T) {
	forgeHost := forgeHostOf(t, "forge.example.test")
	refused := errors.Join(contracts.ErrForgeNotConnected, oauthflow.ErrReconnect)
	connections := []connectors.ForgeConnection{{Host: forgeHost, Credentials: fixedCredentials{err: refused}}}
	account, err := accountOf(t.Context(), connections, forgeHost)
	if err != nil || account.Connected {
		t.Fatalf("accountOf = %+v, %v, want not connected and no error for a refused token", account, err)
	}
}

func TestAForgeWhoseTokenCannotBeReachedIsAnErrorNotNotConnected(t *testing.T) {
	forgeHost := forgeHostOf(t, "forge.example.test")
	outage := errors.New("dial tcp: i/o timeout")
	connections := []connectors.ForgeConnection{{Host: forgeHost, Credentials: fixedCredentials{err: outage}}}
	account, err := accountOf(t.Context(), connections, forgeHost)
	if !errors.Is(err, outage) || account.Connected {
		t.Fatalf("accountOf = %+v, %v, want the outage as an error and not connected", account, err)
	}
	if errors.Is(err, contracts.ErrForgeNotConnected) {
		t.Fatalf("accountOf err = %v, an outage must not read as a missing connection", err)
	}
}

func TestAForgeWithAUsableTokenIsConnected(t *testing.T) {
	forgeHost := forgeHostOf(t, "forge.example.test")
	connections := []connectors.ForgeConnection{{Host: forgeHost, Credentials: fixedCredentials{}}}
	account, err := accountOf(t.Context(), connections, forgeHost)
	if err != nil || !account.Connected || account.Source != contracts.TokenSourceSaved {
		t.Fatalf("accountOf = %+v, %v, want connected from the saved token", account, err)
	}
}

func TestAConnectionOnAnotherHostIsNotAccountOfTheHostAsked(t *testing.T) {
	asked := forgeHostOf(t, "forge.example.test")
	other := forgeHostOf(t, "other.example.test")
	connections := []connectors.ForgeConnection{{Host: other, Credentials: fixedCredentials{}}}
	account, err := accountOf(t.Context(), connections, asked)
	if err != nil || account.Connected {
		t.Fatalf("accountOf = %+v, %v, want not connected when the only connection serves another host", account, err)
	}
}

func forgefixSignInAt(t *testing.T, dir string) SignInConnections {
	t.Helper()
	sign, err := NewSignInConnections(clitext.NewMessages(), filepath.Join(dir, "state.json"), deviceSignInConnector(t))
	if err != nil {
		t.Fatal(err)
	}
	return sign
}

func TestAForgeAccountOnAnotherHostIsNotConnectedThroughTheCatalogue(t *testing.T) {
	dir := t.TempDir()
	sign := forgefixSignInAt(t, dir)
	addRenewingInstance(t, dir, "other.example.test")
	defaultHost := forgeHostOf(t, "forge.example.test")
	account, err := sign.Account(t.Context(), defaultHost)
	if err != nil || account.Connected {
		t.Fatalf("Account = %+v, %v, want not connected when the connection serves another host", account, err)
	}
}

func TestAForgeAccountWithAnUnreadableCatalogueIsAnError(t *testing.T) {
	dir := t.TempDir()
	sign := forgefixSignInAt(t, dir)
	addRenewingInstance(t, dir, "forge.example.test")
	catalogue := connectors.DirOf(dir, "forgefix")
	entries, err := os.ReadDir(catalogue)
	if err != nil || len(entries) == 0 {
		t.Fatalf("the catalogue %s holds no file to corrupt: %v", catalogue, err)
	}
	for _, entry := range entries {
		if writeErr := os.WriteFile(filepath.Join(catalogue, entry.Name()), []byte("{"), 0o600); writeErr != nil {
			t.Fatal(writeErr)
		}
	}
	account, err := sign.Account(t.Context(), forgeHostOf(t, "forge.example.test"))
	if err == nil || account.Connected {
		t.Fatalf("Account = %+v, %v, want an error and not connected for an unreadable catalogue", account, err)
	}
	if errors.Is(err, contracts.ErrForgeNotConnected) {
		t.Fatalf("Account err = %v, an unreadable catalogue must not read as a missing connection", err)
	}
}

func addRenewingInstance(t *testing.T, dir, forgeHost string) {
	t.Helper()
	catalog := connectors.Open(dir, "forgefix")
	instance := connectors.Instance{Name: "forge", Kind: "renewing", Settings: map[string]string{"host": forgeHost}}
	if err := catalog.Add(t.Context(), instance, map[string]string{contracts.ConnectorAccessToken: "AT"}, contracts.ConnectorAccessToken); err != nil {
		t.Fatalf("Add: %v", err)
	}
}
