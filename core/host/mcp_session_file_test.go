package host

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/agentlaunch"
	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/internal/agent/provision"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/statedir"
)

func TestTheMCPConfigurationsOfTheSessionsLiveBesideTheState(t *testing.T) {
	fx := newHeaderFixture(t, oauthProviderServing(t, "AT-owner"))
	sess, _ := fx.store.FindSession(headerOwnerSession)
	config, err := sessionMCPConfigs(fx.store, fx.keeper).Write(t.Context(), backendfixture.Kind, provision.Scope{Agent: sess.Agent, Parent: sess.Parent, Session: sess.Name})
	if err != nil {
		t.Fatalf("Write: %v", err)
	}
	want := filepath.Join(filepath.Dir(statedir.DefaultStatePath()), mcpSessionsDir, sess.Name, "mcp.json")
	if path := config.Into(nil)[backendfixture.SessionMCPEnv]; path != want {
		t.Fatalf("path = %q, want %s", path, want)
	}
	if _, err := os.Stat(want); err != nil {
		t.Fatalf("session MCP config: %v", err)
	}
}

func TestSeedKindOfASessionWithoutVendorIsTheBackendItsCommandLaunches(t *testing.T) {
	t.Setenv("HERRSCHER_BACKEND", "")
	session := state.Session{Person: authz.LocalPersonID, Name: "s1", Cmd: backendfixture.Kind + " -p"}
	kind, err := agentlaunch.Installed(nil).KindIfAny(t.Context(), agentlaunch.WishOf(&session))
	if err != nil {
		t.Fatalf("KindIfAny: %v", err)
	}
	if kind != backendfixture.Kind {
		t.Fatalf("kind = %q, want %s, the backend its command launches", kind, backendfixture.Kind)
	}
}
