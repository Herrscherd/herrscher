package host

import (
	"bytes"
	"context"
	"io"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/supervisor"
)

func TestBuildRegistryWarnsOfAnInterruptedMCPChange(t *testing.T) {
	approvalTab := newApprovalTableWithNoMountedLeaf(io.Discard)
	sessionTab := newSessionTable(clitext.NewMessages(), clitext.NewMessages(), nil, nil)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	path := filepath.Join(t.TempDir(), "state.json")
	st := state.NewState(path)
	if err := st.MarkMCPPending([]string{"alpha"}); err != nil {
		t.Fatal(err)
	}
	sup := supervisor.NewSupervisor(ctx, "/nonexistent/herrscher", testRuntime(t), nil)
	var warn bytes.Buffer
	_, _, err := buildTestRegistry(ctx, Options{Runtime: testRuntime(t), StatePath: path, DefaultCmd: "banyan", Language: i18n.English, Warnings: &warn}, st, sup, nil, approvalTab, sessionTab)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(warn.String(), "session alpha may not match its MCP servers") {
		t.Fatalf("buildRegistry did not warn of the interrupted MCP change: %q", warn.String())
	}
}

func TestInterruptedMCPChangeWarnsAtStartupInBothLanguages(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	st := state.NewState(path)
	if err := st.MarkMCPPending([]string{"alpha"}); err != nil {
		t.Fatal(err)
	}
	reloaded, err := state.LoadState(path)
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		lang i18n.Language
		want string
	}{
		{i18n.English, "session alpha may not match its MCP servers"},
		{i18n.French, "la session alpha peut ne pas correspondre"},
	}
	for _, tc := range cases {
		var warn bytes.Buffer
		warnMCPPending(&warn, clitext.NewMessages(), func() i18n.Language { return tc.lang }, reloaded)
		if !strings.Contains(warn.String(), tc.want) {
			t.Fatalf("startup warning in %v = %q, want it to contain %q", tc.lang, warn.String(), tc.want)
		}
	}
}

func TestStartupWarnsNothingWhenNoMCPChangeWasInterrupted(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	st := state.NewState(path)
	if err := st.MarkMCPPending([]string{"alpha"}); err != nil {
		t.Fatal(err)
	}
	if err := st.ClearMCPPending(); err != nil {
		t.Fatal(err)
	}
	reloaded, err := state.LoadState(path)
	if err != nil {
		t.Fatal(err)
	}
	var warn bytes.Buffer
	warnMCPPending(&warn, clitext.NewMessages(), func() i18n.Language { return i18n.English }, reloaded)
	if warn.Len() != 0 {
		t.Fatalf("a warning was printed without an interrupted change: %q", warn.String())
	}
}
