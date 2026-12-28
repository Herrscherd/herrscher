package agenttools

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/errortext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/agent/shipment"
)

func shippedAgent(t *testing.T, worktree string) io.Reader {
	t.Helper()
	declareBackends(t)
	assigned, err := agent.NewStore(t.TempDir()).Create(agent.CreateSpec{Name: "roblox", Soul: "at {{WORKTREE}}"})
	if err != nil {
		t.Fatal(err)
	}
	assigned.Backend = backendfixture.Kind
	assigned.MCPSource = func() ([]agent.MCPServer, error) { return nil, nil }
	files, err := shipment.Pack(t.Context(), agent.Workspaces{}, assigned, worktree, "/far/bin/herrscher")
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func TestTheWorktreeFacadeMaterializesTheAgentItReceives(t *testing.T) {
	worktree := t.TempDir()
	var out bytes.Buffer
	facade := worktreeFacade(clitext.NewMessages(), shippedAgent(t, worktree), &out)
	if err := facade.Run(t.Context(), []string{"materialize", "--worktree", worktree}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), `"materialized":true`) {
		t.Fatalf("output = %q", out.String())
	}
	if _, err := os.Stat(filepath.Join(worktree, backendfixture.WorkspaceFile)); err != nil {
		t.Fatalf("%s not extracted: %v", backendfixture.WorkspaceFile, err)
	}
}

func TestTheWorktreeFacadeSaysALinkRefusalInTheLanguageOfTheClient(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("creating symbolic links needs privileges on Windows")
	}
	for lang, want := range map[i18n.Language]string{
		i18n.English: "refusing to write %s: it is a symbolic link",
		i18n.French:  "refus d'écrire %s : c'est un lien symbolique",
	} {
		t.Run(lang.String(), func(t *testing.T) {
			worktree := t.TempDir()
			files := shippedAgent(t, worktree)
			link := filepath.Join(worktree, backendfixture.WorkspaceFile)
			if err := os.Symlink(filepath.Join(t.TempDir(), "outside"), link); err != nil {
				t.Fatal(err)
			}
			err := worktreeFacade(clitext.NewMessages(), files, io.Discard).Run(t.Context(), []string{"materialize", "--worktree", worktree})
			text := errortext.Of(clitext.NewMessages(), lang, err)
			if err == nil || !strings.Contains(text, strings.Replace(want, "%s", link, 1)) {
				t.Fatalf("error = %q, want it to contain %q", text, want)
			}
			if strings.Contains(text, "symbolic link, refusing") {
				t.Fatalf("error kept the raw English refusal: %q", text)
			}
		})
	}
}

func declareBackends(t *testing.T) {
	t.Helper()
	saved := contracts.Default
	t.Cleanup(func() { contracts.Default = saved })
	contracts.Default = contracts.Registry{}
	backendfixture.Declare(&contracts.Default)
}
