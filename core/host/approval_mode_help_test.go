package host

import (
	"io"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/manager"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestApprovalModeHelpNamesEveryMode(t *testing.T) {
	st, err := state.LoadState(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatalf("LoadState: %v", err)
	}
	reg := newRegistry(clitext.NewMessages())
	handler := manager.NewHandler(clitext.NewMessages(), nil, nil, nil, nil, nil, agent.NewStore(t.TempDir()), st, "banyan", t.TempDir(), nil, nil, nil)
	if err := addVerbs(reg, handler.Commands()...); err != nil {
		t.Fatalf("addVerbs: %v", err)
	}
	sessionTab := newSessionTable(newHostMessages(), clitext.NewMessages(), nil, nil)
	if err := addApproveCommands(reg, newHostMessages(), clitext.NewMessages(), fixedLanguage(i18n.English), io.Discard, st, nil, newApprovalTable(io.Discard), sessionTab, nil); err != nil {
		t.Fatalf("addApproveCommands: %v", err)
	}
	targets := []struct {
		path      []string
		param     string
		separator string
	}{
		{[]string{"approve", "mode"}, "", ", "},
		{[]string{"approve", "mode"}, "mode", " | "},
		{[]string{"session", "set-mode"}, "", ", "},
		{[]string{"session", "set-mode"}, "mode", " | "},
		{[]string{"session", "create"}, "approvals", ", "},
	}
	for _, lang := range []i18n.Language{i18n.English, i18n.French} {
		specs, err := reg.Specs(lang)
		if err != nil {
			t.Fatalf("Specs(%v): %v", lang, err)
		}
		for _, target := range targets {
			text := approvalModeHelpText(t, specs, target.path, target.param)
			want := approval.ModeNames(target.separator)
			if target.separator == ", " {
				want = modeListIn(t, lang)
			}
			if !strings.Contains(text, want) {
				t.Errorf("%v help of %v %q = %q, want the full mode list %q", lang, target.path, target.param, text, want)
			}
		}
	}
}

func approvalModeHelpText(t *testing.T, specs []cli.Spec, path []string, param string) string {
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
	modes := approval.Modes()
	names := make([]string, 0, len(modes))
	for _, mode := range modes {
		names = append(names, mode.String())
	}
	return clitext.Choices(names).Text(lang)
}
