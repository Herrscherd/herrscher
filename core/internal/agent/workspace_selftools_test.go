package agent

import (
	"context"
	"testing"
)

func TestWorkspaceCarriesTheSelfToolsServerUnlessSwitchedOff(t *testing.T) {
	if !selfToolsEnabled(context.Background()) {
		t.Fatal("self tools must be on by default")
	}
	if selfToolsEnabled(WithSelfToolsOff(context.Background())) {
		t.Fatal("WithSelfToolsOff must switch the self tools off")
	}
}

func TestWorkspaceOmitsTheSelfToolsServerWhenTheOperatorSwitchesItOff(t *testing.T) {
	input := workspaceInput{bin: "/bin/herrscher", selfTools: false}
	for _, server := range input.contractServers() {
		if server.Name == SelfToolsServer {
			t.Fatalf("the workspace carries %s although the self tools are off", SelfToolsServer)
		}
	}
	input.selfTools = true
	found := false
	for _, server := range input.contractServers() {
		found = found || server.Name == SelfToolsServer
	}
	if !found {
		t.Fatalf("the workspace misses %s while the self tools are on", SelfToolsServer)
	}
}
