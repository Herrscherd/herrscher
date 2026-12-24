package host

import (
	"errors"
	"testing"

	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/connection"
)

func TestSessionOnADeclaredConnectionWithoutItsTokenFailsInsteadOfFallingBack(t *testing.T) {
	fx := isolateTokenTest(t)
	root, store := profileRoot(t, "perso")
	perso := mustProfile(t, "perso")
	if err := store.SetDefault(t.Context(), backendfixture.Kind, perso); err != nil {
		t.Fatal(err)
	}
	req := BackendRequest{AccountRoot: root, Connection: "testbackend:key-1", Person: authz.LocalPersonID, holder: fx.standing()}
	env, _, err := sessionEnv(t.Context(), clitext.NewMessages(), req, backendfixture.Kind, modelRoute{})
	if !errors.Is(err, connection.ErrNoToken) {
		t.Fatalf("sessionEnv err = %v, env = %v; want connection.ErrNoToken, not a fallback to the default account", err, env)
	}
}
