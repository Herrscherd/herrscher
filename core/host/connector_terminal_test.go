//go:build !windows

package host

import (
	"context"
	"errors"
	"net/http"
	"path/filepath"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/connectors/connectorstest"
	"github.com/Herrscherd/herrscher/core/internal/connection"
	"github.com/Herrscherd/herrscher/core/internal/organisation"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/connectionview"
	"github.com/Herrscherd/herrscher/core/operatorterminal"
)

func TestATerminalSignInRefusedByADeclarationLeavesNothingAndKeepsTheDeclaration(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "state.json")
	store, err := state.LoadState(statePath)
	if err != nil {
		t.Fatal(err)
	}
	if err = store.AddPerson(organisation.Person{ID: "sam"}); err != nil {
		t.Fatal(err)
	}
	fake := connectorstest.New(t, "alpha")
	service := operatorterminal.ConnectorService(statePath, fake.Connector())
	box := connectorNameOf(t, "box")
	instance := connectors.Instance{Name: "box", Kind: connectorstest.KindTyped, Settings: map[string]string{"username": "alice"}}

	err = operatorterminal.Connector(clitext.NewMessages(), statePath, fake.Connector()).Add(t.Context(), box, func(commit connectors.Commit) error {
		declaring := func(write func() error) error {
			if declareErr := store.AddDeclaredConnection("alpha:box", "alpha", "sam", false, noComputedConnections); declareErr != nil {
				return declareErr
			}
			return commit(write)
		}
		return service.SignInRecorded(t.Context(), instance, contracts.SignInRun{}, declaring)
	})
	if !errors.Is(err, connection.ErrExists) {
		t.Fatalf("a terminal sign in refused by a declaration gave %v, want ErrConnectionExists", err)
	}
	if freeErr := service.Free(t.Context(), box); freeErr != nil {
		t.Fatalf("the refused sign in left its files behind: %v", freeErr)
	}
	if _, findErr := service.Catalog().Find("box"); findErr == nil {
		t.Fatal("the catalogue holds box after the refused sign in, want no instance")
	}
	assertDeclaredOwnedBy(t, store)
}

func TestTheTerminalOAuthAddRecordsUnderTheConnectionLock(t *testing.T) {
	provider := newOAuthProvider(t)
	fake := connectorstest.New(t, "alpha")
	fake.UseOAuth(provider.endpoint())
	statePath := filepath.Join(t.TempDir(), "state.json")
	if _, err := state.LoadState(statePath); err != nil {
		t.Fatal(err)
	}
	service := operatorterminal.ConnectorService(statePath, fake.Connector()).WithTokenStore(newMemoryOAuthTokens()).WithOAuthClient(provider.server.Client())
	box := connectorNameOf(t, "box")
	instance := connectors.Instance{Name: "box", Kind: connectorstest.KindOAuth}

	probed := false
	err := operatorterminal.Connector(clitext.NewMessages(), statePath, fake.Connector()).Add(t.Context(), box, func(commit connectors.Commit) error {
		return service.ConnectOAuth(t.Context(), instance, browseAsync(t, provider.server.Client()), connectors.OAuthPages{}, probingWrite(t, statePath, commit, &probed))
	})
	if err != nil {
		t.Fatalf("terminal OAuth add: %v", err)
	}
	if !probed {
		t.Fatal("the terminal OAuth add recorded without going through its guard")
	}
	if _, findErr := service.Catalog().Find("box"); findErr != nil {
		t.Fatalf("the terminal OAuth add did not record box: %v", findErr)
	}
}

func browseAsync(t *testing.T, client *http.Client) func(string) {
	t.Helper()
	return func(authURL string) {
		go func() {
			request, requestErr := http.NewRequestWithContext(t.Context(), http.MethodGet, authURL, http.NoBody)
			if requestErr != nil {
				t.Errorf("the authorization link is not a request: %v", requestErr)
				return
			}
			response, getErr := client.Do(request)
			if getErr != nil {
				t.Errorf("the browser could not reach the authorization link: %v", getErr)
				return
			}
			if closeErr := response.Body.Close(); closeErr != nil {
				t.Errorf("close: %v", closeErr)
			}
		}()
	}
}

func probingWrite(t *testing.T, statePath string, commit connectors.Commit, probed *bool) connectors.Commit {
	t.Helper()
	return func(write func() error) error {
		return commit(func() error {
			*probed = true
			if !connectionLockIsHeld(t, statePath) {
				return errors.New("the connection lock was free while the terminal OAuth add recorded")
			}
			return write()
		})
	}
}

func connectionLockIsHeld(t *testing.T, statePath string) bool {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	unlock, err := connectionview.LockIDs(ctx, statePath)
	if err != nil {
		return true
	}
	unlock()
	return false
}
