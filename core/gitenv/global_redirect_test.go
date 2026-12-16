package gitenv_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/gitenv"
	"github.com/Herrscherd/herrscher/core/gitenv/gitenvtest"
)

func TestCommandRefusesAGlobalOptionThatRedirectsGit(t *testing.T) {
	gitenvtest.IsolateConfig(t)
	repo := gitenvtest.NewRepo(t, "main")
	elsewhere := t.TempDir()
	spellings := [][]string{
		{"--git-dir", elsewhere},
		{"--git-dir=" + elsewhere},
		{"--work-tree", elsewhere},
		{"--work-tree=" + elsewhere},
		{"--namespace", "other"},
		{"--namespace=other"},
		{"--super-prefix", "sub/"},
		{"--super-prefix=sub/"},
	}
	for _, spelling := range spellings {
		t.Run(strings.Join(spelling, " "), func(t *testing.T) {
			argv := append([]string{"-C", repo}, spelling...)
			argv = append(argv, "status")
			var refusal gitenv.GlobalRedirectRefusalError
			if err := gitenv.Command(t.Context(), argv...).Run(); !errors.As(err, &refusal) {
				t.Fatalf("Run = %v, want a GlobalRedirectRefusalError", err)
			}
		})
	}
}

func TestCommandStillRunsANormalCommandInTheProtectedRepository(t *testing.T) {
	gitenvtest.IsolateConfig(t)
	repo := gitenvtest.NewRepo(t, "main")
	out, err := gitenv.Command(t.Context(), "-C", repo, "rev-parse", "--is-inside-work-tree").Output()
	if err != nil {
		t.Fatalf("rev-parse Output = %v, want success", err)
	}
	if got := strings.TrimSpace(string(out)); got != "true" {
		t.Fatalf("rev-parse printed %q, want true", got)
	}
}
