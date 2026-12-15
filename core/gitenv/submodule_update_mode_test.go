package gitenv_test

import (
	"slices"
	"testing"

	"github.com/Herrscherd/herrscher/core/gitenv"
	"github.com/Herrscherd/herrscher/core/gitenv/gitenvtest"
)

func TestSubmoduleUpdateModeIsTheLastOneGitReads(t *testing.T) {
	const key = "submodule.sub.update"
	gitenvtest.IsolateGlobalConfig(t, "[submodule \"sub\"]\n\tupdate = checkout\n\tupdate = rebase\n")
	repo := t.TempDir()
	gitenvtest.Git(t, repo, "init", "-q")
	gitenvtest.Git(t, repo, "config", key, "!touch marker")
	got, err := gitenv.NeutralisedSettingsOf(t.Context(), repo)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{key + "=rebase"}; !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v: git reads the last update mode of the global configuration", got, want)
	}
}
