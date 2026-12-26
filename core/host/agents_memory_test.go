package host

import (
	"bytes"
	"context"
	"io"
	"testing"
	"testing/synctest"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type endlessMemory struct {
	contracts.Memory
}

func (endlessMemory) Search(ctx context.Context, _ contracts.Query) ([]contracts.Node, error) {
	<-ctx.Done()
	return nil, ctx.Err()
}

func rememberingHost(t *testing.T, held contracts.Memory, warnings io.Writer) agentHost {
	t.Helper()
	return agentHost{store: state.NewState(t.TempDir() + "/state.json"), warnings: warnings, memory: heldMemory{held}}
}

func TestTheMemoriesOfAnAgentAreCountedForTheOperator(t *testing.T) {
	held := &fakeMemory{nodes: map[string]contracts.Node{
		"agents/" + soulAgentName + "/tone": {Key: "agents/" + soulAgentName + "/tone", Kind: contracts.KindDecision},
		"agents/other":                      {Key: "agents/other", Kind: contracts.KindDecision},
	}}
	count, known := rememberingHost(t, held, io.Discard).memoriesOf(principalCtx(t, authz.LocalPrincipal), soulAgentName)
	if !known || count != 1 {
		t.Fatalf("count = %d, known %t, want one memory", count, known)
	}
}

func TestTheMemoryCountIsHeldBackFromAnUnknownSession(t *testing.T) {
	held := &fakeMemory{nodes: map[string]contracts.Node{"agents/" + soulAgentName: {Key: "agents/" + soulAgentName, Kind: contracts.KindDecision}}}
	if count, known := rememberingHost(t, held, io.Discard).memoriesOf(sessionContext("ghost")(), soulAgentName); known {
		t.Fatalf("count = %d told to a session with no right on the memory", count)
	}
}

func TestAMemoryThatNeverAnswersLeavesTheCountUnknown(t *testing.T) {
	var warnings bytes.Buffer
	host := rememberingHost(t, endlessMemory{}, &warnings)
	synctest.Test(t, func(t *testing.T) {
		if count, known := host.memoriesOf(principalCtx(t, authz.LocalPrincipal), soulAgentName); known {
			t.Fatalf("count = %d, want it unknown", count)
		}
	})
	if warnings.Len() == 0 {
		t.Fatal("the operator was not told why the count is missing")
	}
}
