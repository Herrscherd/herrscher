package host

import (
	"context"
	"io"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/supervisor"
)

func TestBuildRegistryRefusesAHostVerbOnAPathClash(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	st := state.NewState(t.TempDir() + "/s.json")
	sup := supervisor.NewSupervisor(ctx, "/nonexistent/herrscher", testRuntime(t), nil)
	options := Options{
		Runtime:      testRuntime(t),
		StatePath:    t.TempDir() + "/s.json",
		DefaultCmd:   "banyan",
		Language:     i18n.English,
		Warnings:     io.Discard,
		HostCommands: []contracts.Cmd{mustCmd(contracts.New(nsSession, "create").Do(nil))},
	}
	_, _, err := buildRegistry(ctx, Deps{}, options, st, sup, "", nil, newApprovalTable(io.Discard), newSessionTable(newHostMessages(), clitext.NewMessages(), nil, nil))
	if err == nil {
		t.Fatal("buildRegistry accepted a host verb that clashes with a core verb")
	}
	if !strings.Contains(err.Error(), nsSession+" create") {
		t.Fatalf("error %q does not name the clashing command", err)
	}
}
