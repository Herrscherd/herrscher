package host

import (
	"context"
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/gitenv/gitenvtest"
)

func TestSessionShellEnvDoesNotInheritTheSteeringVariablesOfTheDaemon(t *testing.T) {
	const kept = "HERRSCHER_SESSION_SHELL_PROBE"
	t.Setenv(kept, "kept")
	for _, name := range []string{"GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE"} {
		t.Run(name, func(t *testing.T) {
			t.Setenv(name, t.TempDir())
			env := sessionShellEnv()
			if gitenvtest.HasVariable(env, name) {
				t.Fatalf("session shell environment carries %s of the daemon", name)
			}
			if !slices.Contains(env, kept+"=kept") {
				t.Fatal("session shell environment lost an ordinary variable of the daemon")
			}
		})
	}
}

func TestSessionShellCommandDoesNotSeeTheGitDirOfTheDaemon(t *testing.T) {
	st, approvals, sessions, _ := shellFixture(t, "bypass")
	t.Setenv("GIT_DIR", t.TempDir())
	out, err := runSessionShell(context.Background(), clitext.NewMessages(), testLanguage(), io.Discard, st, nil, approvals, sessions, "s1", `echo "git=${GIT_DIR:-unset}"`)
	if err != nil {
		t.Fatalf("runSessionShell: %v", err)
	}
	if !strings.Contains(out, "git=unset") {
		t.Fatalf("session shell saw the GIT_DIR of the daemon: %q", out)
	}
}
