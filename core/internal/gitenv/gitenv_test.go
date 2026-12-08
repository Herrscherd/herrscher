package gitenv_test

import (
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/gitenv"
)

func TestEnvironDropsGitVariablesWhateverTheirCase(t *testing.T) {
	for _, name := range []string{"GIT_DIR", "git_dir", "Git_Config_Count"} {
		t.Run(name, func(t *testing.T) {
			t.Setenv(name, "elsewhere")

			for _, entry := range gitenv.Environ() {
				key, _, _ := strings.Cut(entry, "=")
				if strings.EqualFold(key, name) {
					t.Fatalf("Environ() kept %q, want every GIT_ variable dropped whatever its case", entry)
				}
			}
		})
	}
}

func TestEnvironKeepsOtherVariables(t *testing.T) {
	t.Setenv("HERRSCHER_GITENV_PROBE", "kept")

	for _, entry := range gitenv.Environ() {
		if entry == "HERRSCHER_GITENV_PROBE=kept" {
			return
		}
	}
	t.Fatal("Environ() dropped HERRSCHER_GITENV_PROBE, want only GIT_ variables dropped")
}
