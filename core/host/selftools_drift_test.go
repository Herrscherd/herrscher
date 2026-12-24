package host

import (
	"bytes"
	"context"
	"fmt"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/health"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestTheSelfToolsPreparerWarnsTheOperatorOfAHandEditedFile(t *testing.T) {
	drift := newSelfToolsDrift(presentAsS1())
	var warned []string
	prepare := selfToolsPreparer(func(context.Context, string) error {
		return fmt.Errorf("write .mcp.json: %w", &agent.HandEditedError{Path: ".mcp.json"})
	}, discardLogger(), drift, func(session, path string) {
		warned = append(warned, session+" "+path)
	})
	prepare(t.Context(), state.Session{Person: authz.LocalPersonID, Name: "s1", Worktree: "/wt/s1"})
	if len(warned) != 1 || warned[0] != "s1 .mcp.json" {
		t.Fatalf("operator warnings = %q, want the hand-edited .mcp.json of s1", warned)
	}
	if missing := drift.missing(); len(missing) != 1 || missing[0] != "s1: .mcp.json" {
		t.Fatalf("missing herrscher entries = %q, want s1: .mcp.json", missing)
	}
}

func TestTheSelfToolsWarningClearsOnceTheFileIsRestored(t *testing.T) {
	drift := newSelfToolsDrift(presentAsS1())
	edited := true
	prepare := selfToolsPreparer(func(context.Context, string) error {
		if edited {
			return &agent.HandEditedError{Path: ".mcp.json"}
		}
		return nil
	}, discardLogger(), drift, func(string, string) {})
	sess := state.Session{Person: authz.LocalPersonID, Name: "s1", Worktree: "/wt/s1"}
	prepare(t.Context(), sess)
	edited = false
	prepare(t.Context(), sess)
	if missing := drift.missing(); len(missing) != 0 {
		t.Fatalf("missing herrscher entries after the file was restored = %q, want none", missing)
	}
}

func TestTheHandEditedWarningNamesTheFileAndHowToRestoreIt(t *testing.T) {
	cases := []struct {
		lang i18n.Language
		want []string
	}{
		{i18n.English, []string{"s1: .mcp.json was edited by hand", "delete .mcp.json, then delete the session and create it again", "the hand edits in it are lost"}},
		{i18n.French, []string{"s1 : .mcp.json a été modifié à la main", "supprimez .mcp.json, puis supprimez la session et créez-la à nouveau", "les modifications faites à la main sont perdues"}},
	}
	for _, tc := range cases {
		var out bytes.Buffer
		warnLive(clitext.NewMessages(), &out, fixedLanguageSource(tc.lang), clitext.WarnSelfToolsHandEdited, map[string]any{clitext.ParamName: "s1", clitext.ParamVaultPath: ".mcp.json"})
		for _, want := range tc.want {
			if !strings.Contains(out.String(), want) {
				t.Fatalf("the %s warning = %q, want it to contain %q", tc.lang, out.String(), want)
			}
		}
	}
}

func TestTheHealthFactsListTheMissingEntryAndTheProbeIsDegraded(t *testing.T) {
	drift := newSelfToolsDrift(presentAsS1())
	drift.record("s1", []string{".mcp.json"})
	facts := measuredSelfTools(cli.NewRegistry(clitext.NewMessages()), config.Config{}, func(string) string { return "" }, drift)()
	if len(facts.Missing) != 1 || facts.Missing[0] != "s1: .mcp.json" {
		t.Fatalf("self tools facts = %+v, want the missing entry of s1", facts)
	}
	probes := selfToolsProbes(healthInputs{selfTools: func() health.SelfTools { return facts }})
	if len(probes) != 1 {
		t.Fatalf("self tools probes = %d, want one", len(probes))
	}
	report, _ := probes[0].Run(t.Context(), false)
	if report.State != contracts.HealthDegraded {
		t.Fatalf("self tools probe state = %v, want degraded while an entry is missing", report.State)
	}
}

func presentAsS1() func(string, func(string)) bool {
	return func(_ string, critical func(string)) bool {
		critical("s1")
		return true
	}
}
