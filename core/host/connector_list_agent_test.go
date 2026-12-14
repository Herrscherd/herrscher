//go:build !windows

package host

import (
	"testing"

	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/connectors/connectorstest"
)

func TestConnectorListJSONShowsAnAgentOnlyItsOwnAccess(t *testing.T) {
	rig := newConnRig(t, connectors.Instance{Name: "bravo", Kind: connectorstest.KindLinked, Folders: []string{"Projets"}, Default: connectors.AccessRead, Agents: map[string]connectors.Access{"agent-a": connectors.AccessWrite}})
	got, err := rig.dispatch(t, "alpha", "list", "--json")
	if err != nil {
		t.Fatalf("alpha list --json: %v", err)
	}
	const want = `[{"name":"bravo","kind":"linked","folders":["Projets"],"default":"write"}]`
	if got != want {
		t.Fatalf("alpha list --json = %s, want %s", got, want)
	}
}
