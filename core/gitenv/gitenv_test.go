package gitenv_test

import (
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/gitenv"
)

func TestEnvironDropsEveryVariableThatSteersGit(t *testing.T) {
	steering := []string{
		"GIT_DIR", "git_dir", "GIT_WORK_TREE", "GIT_COMMON_DIR", "GIT_INDEX_FILE",
		"GIT_OBJECT_DIRECTORY", "GIT_ALTERNATE_OBJECT_DIRECTORIES", "GIT_NAMESPACE",
		"GIT_REPLACE_REF_BASE", "GIT_ATTR_SOURCE", "GIT_PREFIX", "GIT_EXEC_PATH",
		"GIT_QUARANTINE_PATH", "GIT_CONFIG_PARAMETERS", "GIT_CONFIG_COUNT", "Git_Config_Count",
		"GIT_CONFIG_KEY_3", "git_config_value_0",
	}
	for _, name := range steering {
		t.Run(name, func(t *testing.T) {
			t.Setenv(name, "elsewhere")
			if hasVariable(gitenv.Environ(), name) {
				t.Fatalf("Environ() kept %s, want every variable that steers git dropped", name)
			}
		})
	}
}

func TestEnvironKeepsTheVariablesGitNeedsForCredentialsAndIdentity(t *testing.T) {
	kept := []string{"GIT_SSH_COMMAND", "GIT_ASKPASS", "GIT_AUTHOR_NAME", "GIT_CONFIG_GLOBAL", "HERRSCHER_GITENV_PROBE"}
	for _, name := range kept {
		t.Run(name, func(t *testing.T) {
			t.Setenv(name, "kept")
			if !hasVariable(gitenv.Environ(), name) {
				t.Fatalf("Environ() dropped %s, want it kept", name)
			}
		})
	}
}

func hasVariable(env []string, name string) bool {
	for _, entry := range env {
		key, _, _ := strings.Cut(entry, "=")
		if strings.EqualFold(key, name) {
			return true
		}
	}
	return false
}
