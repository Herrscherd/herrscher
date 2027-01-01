package shell

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/gitenv/gitenvtest"
)

const localSession = "s1"

func allowing(context.Context, string, string) (bool, string) { return true, "" }

func shellIn(place Place, approve func(context.Context, string, string) (bool, string)) *Shell {
	return New(Needs{
		Find:    func(session string) (Place, bool) { return place, session == localSession },
		Approve: approve,
	})
}

func ran(t *testing.T, place Place, command string) Outcome {
	t.Helper()
	outcome, err := shellIn(place, allowing).Run(t.Context(), localSession, command)
	if err != nil {
		t.Fatalf("Run(%q): %v", command, err)
	}
	return outcome
}

func TestACommandRunsInTheFolderOfItsSession(t *testing.T) {
	dir := t.TempDir()
	outcome := ran(t, Place{Dir: dir}, "pwd; echo bonjour >&2")
	if !strings.Contains(outcome.Output, dir) || !strings.Contains(outcome.Output, "bonjour") {
		t.Fatalf("output %q must show the folder of the session and what went to the error stream", outcome.Output)
	}
	if outcome.ExitCode != 0 || outcome.Truncated {
		t.Fatalf("outcome = %+v, want a whole success", outcome)
	}
}

func TestAFailedCommandKeepsItsTextAndItsExitCode(t *testing.T) {
	outcome := ran(t, Place{Dir: t.TempDir()}, "echo oops; exit 3")
	if outcome.Output != "oops\n" || outcome.ExitCode != 3 {
		t.Fatalf("outcome = %+v, want the text and the exit code 3", outcome)
	}
}

func TestALongOutputIsCutAndSaysSo(t *testing.T) {
	outcome := ran(t, Place{Dir: t.TempDir()}, "head -c 20000 /dev/zero | tr '\\0' x")
	if len(outcome.Output) > outputCap || !outcome.Truncated {
		t.Fatalf("%d bytes kept, truncated %v, want at most %d and the cut told", len(outcome.Output), outcome.Truncated, outputCap)
	}
}

func TestARefusedCommandDoesNotRunAndTellsWhy(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "touched")
	var asked []string
	refusing := func(_ context.Context, session, command string) (bool, string) {
		asked = append(asked, session, command)
		return false, "nobody answered"
	}
	_, err := shellIn(Place{Dir: t.TempDir()}, refusing).Run(t.Context(), localSession, " touch "+marker+" ")
	if !errors.Is(err, ErrRefused) || !strings.Contains(err.Error(), "nobody answered") {
		t.Fatalf("error = %v, want the refusal and its reason", err)
	}
	if len(asked) != 2 || asked[0] != localSession || asked[1] != "touch "+marker {
		t.Fatalf("asked %q, want the session and its trimmed command", asked)
	}
	requireAbsent(t, marker)
}

func TestACommandThatCannotRunIsRefusedBeforeAnyApproval(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "touched")
	cases := map[string]struct {
		place   Place
		session string
		command string
		want    error
	}{
		"empty command":   {session: localSession, command: "   ", want: ErrEmpty},
		"unknown session": {session: "nope", command: "touch " + marker, want: ErrUnknownSession},
		"remote session":  {place: Place{Dir: t.TempDir(), Remote: true}, session: localSession, command: "touch " + marker, want: ErrRemote},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			approve := func(context.Context, string, string) (bool, string) {
				t.Error("the approval policy was asked")
				return true, ""
			}
			if _, err := shellIn(tc.place, approve).Run(t.Context(), tc.session, tc.command); !errors.Is(err, tc.want) {
				t.Fatalf("error = %v, want %v", err, tc.want)
			}
			requireAbsent(t, marker)
		})
	}
}

func requireAbsent(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("%s is there (%v): a refused command ran", path, err)
	}
}

func TestACommandEndsWhileABackgroundChildHoldsItsOutput(t *testing.T) {
	started := time.Now()
	outcome := ran(t, Place{Dir: t.TempDir()}, "sleep 6 & echo lance")
	if elapsed := time.Since(started); elapsed > 5*time.Second {
		t.Fatalf("the call waited %v for a background child that kept the output pipe", elapsed)
	}
	if !strings.Contains(outcome.Output, "lance") {
		t.Fatalf("output %q must keep the text of the command", outcome.Output)
	}
}

func TestACommandDoesNotSeeTheGitVariablesOfTheDaemon(t *testing.T) {
	const kept = "HERRSCHER_SESSION_SHELL_PROBE"
	t.Setenv(kept, "kept")
	for _, name := range []string{"GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE"} {
		t.Run(name, func(t *testing.T) {
			t.Setenv(name, t.TempDir())
			env := strings.Split(ran(t, Place{Dir: t.TempDir()}, "env").Output, "\n")
			if gitenvtest.HasVariable(env, name) {
				t.Fatalf("the command sees %s of the daemon", name)
			}
			if !gitenvtest.HasVariable(env, kept) {
				t.Fatal("the command lost an ordinary variable of the daemon")
			}
		})
	}
}

func TestACommandCarriesNoGitConfigurationOfTheDaemon(t *testing.T) {
	t.Setenv("GIT_CONFIG_COUNT", "1")
	t.Setenv("GIT_CONFIG_KEY_0", "core.probe")
	t.Setenv("GIT_CONFIG_VALUE_0", "probe")
	if outcome := ran(t, Place{Dir: t.TempDir()}, "env"); strings.Contains(outcome.Output, "GIT_CONFIG_") {
		t.Fatalf("the command saw a git configuration override: %q", outcome.Output)
	}
}
