package agent

import "testing"

func TestWorkspaceMarksTheOAuthRelayItHands(t *testing.T) {
	a := workspaceAgent(t, "PERSONA")
	a.MCPSource = sourceOf(oauthRelayServers()...)
	wt := t.TempDir()
	if err := (Workspaces{}).Materialize(t.Context(), a, wt, testHerrscherBin); err != nil {
		t.Fatal(err)
	}
	relay := serverNamed(t, readFixtureWorkspace(t, wt), "linear")
	if !relay.OAuth || len(relay.EnvForward) == 0 {
		t.Fatalf("relay = %+v, want the OAuth flag on the relayed entry", relay)
	}
}
