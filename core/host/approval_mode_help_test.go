package host

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/manager"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
)

type approvalModeHelpTarget struct {
	path      []string
	param     string
	separator string
}

func approvalModeHelpTargets() []approvalModeHelpTarget {
	return []approvalModeHelpTarget{
		{[]string{"approve", "mode"}, "", ", "},
		{[]string{"approve", "mode"}, "mode", "|"},
		{[]string{"session", "set-mode"}, "", ", "},
		{[]string{"session", "set-mode"}, "mode", "|"},
		{[]string{"session", "create"}, "approvals", ", "},
	}
}

func TestApprovalModeHelpNamesEveryMode(t *testing.T) {
	st, err := state.LoadState(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatalf("LoadState: %v", err)
	}
	reg := mountApprovalModeHelp(t, st)
	for _, lang := range []i18n.Language{i18n.English, i18n.French} {
		specs, err := reg.Specs(lang)
		if err != nil {
			t.Fatalf("Specs(%v): %v", lang, err)
		}
		for _, target := range approvalModeHelpTargets() {
			assertApprovalModeHelp(t, lang, specs, target)
		}
	}
}

func mountApprovalModeHelp(t *testing.T, st *state.State) *cli.Registry {
	t.Helper()
	reg := newRegistry(clitext.NewMessages())
	handler := manager.NewHandler(clitext.NewMessages(), nil, nil, nil, nil, agent.NewStore(t.TempDir()), st, "banyan", t.TempDir(), nil, nil, nil, nil, transcripts.NewCache(discardLogger()))
	sessionTab := newSessionTable(clitext.NewMessages(), nil, nil)
	approvalTab := testApprovals(t, servedTo(sessionTab))
	lifecycle, err := sessionLifecycleCommands(handler, clitext.NewMessages(), fixedLanguage(i18n.English), st, consentOver(st, approvalTab), sessionTab, nil)
	if err != nil {
		t.Fatalf("sessionLifecycleCommands: %v", err)
	}
	settings, err := sessionSettingsCommands(sessionTab, fixedLanguage(i18n.English), st, handler, nil, newSessionBudget(st, sessionTab, transcriptLedger{store: st, folds: transcripts.NewCache(discardLogger()), partDir: handler.PartDir()}, discardLogger()))
	if err != nil {
		t.Fatalf("sessionSettingsCommands: %v", err)
	}
	err = mountSessionFamily(reg, append(settings, lifecycle...)...)
	if err != nil {
		t.Fatalf("mountSessionFamily: %v", err)
	}
	err = mountApproveFamily(reg, clitext.NewMessages(), fixedLanguage(i18n.English), st, approvalTab, consentOver(st, approvalTab), sessionTab, accessOver(t, st, sessionTab), nil)
	if err != nil {
		t.Fatalf("mountApproveFamily: %v", err)
	}
	return reg
}

func assertApprovalModeHelp(t *testing.T, lang i18n.Language, specs []contracts.Spec, target approvalModeHelpTarget) {
	t.Helper()
	text := approvalModeHelpText(t, specs, target.path, target.param)
	want := clitext.Pipes(approval.ModeNames())
	if target.separator == ", " {
		want = modeListIn(t, lang)
	}
	if !strings.Contains(text, want) {
		t.Errorf("%v help of %v %q = %q, want the full mode list %q", lang, target.path, target.param, text, want)
	}
}

func approvalModeHelpText(t *testing.T, specs []contracts.Spec, path []string, param string) string {
	t.Helper()
	for _, spec := range specs {
		if !slices.Equal(spec.Path, path) {
			continue
		}
		if param == "" {
			return spec.Help
		}
		for _, p := range spec.Params {
			if p.Name == param {
				return p.Help
			}
		}
	}
	t.Fatalf("no help for %v %q", path, param)
	return ""
}

func modeListIn(t *testing.T, lang i18n.Language) string {
	t.Helper()
	return clitext.Choices(approval.ModeNames()).Text(lang)
}
