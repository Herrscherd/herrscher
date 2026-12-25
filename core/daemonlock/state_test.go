package daemonlock

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
)

func claim(t *testing.T, statePath string) func() {
	t.Helper()
	release, err := State(statePath)
	if err != nil {
		t.Fatalf("State(%s) = %v", statePath, err)
	}
	return release
}

func TestStateRefusesASecondDaemonAndNamesTheFirst(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "state.json")
	release := claim(t, statePath)
	defer release()
	_, err := State(statePath)
	held, ok := errors.AsType[*HeldError](err)
	if !ok {
		t.Fatalf("second State = %v, want a HeldError", err)
	}
	if *held != (HeldError{StatePath: statePath, PID: os.Getpid()}) {
		t.Fatalf("held = %+v, want this process and %s", *held, statePath)
	}
}

func TestStateHeldByAnUnknownProcessNamesNoProcess(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "state.json")
	release := claim(t, statePath)
	defer release()
	if err := os.WriteFile(StatePath(statePath), []byte("garbage"), 0o600); err != nil {
		t.Skipf("the held lock file cannot be rewritten here: %v", err)
	}
	_, err := State(statePath)
	held, ok := errors.AsType[*HeldError](err)
	if !ok || held.PID != 0 {
		t.Fatalf("State = %v, want a HeldError with no process", err)
	}
}

func TestStateCanBeClaimedAgainOnceReleased(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "state.json")
	claim(t, statePath)()
	claim(t, statePath)()
}

func TestStateCreatesTheDirectoryAndLocksBesideTheStateFile(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "fresh")
	release := claim(t, filepath.Join(dir, "state.json"))
	defer release()
	if _, err := os.Stat(filepath.Join(dir, ".state.json.lock")); err != nil {
		t.Fatalf("lock file: %v", err)
	}
}

func TestStateReportsALockThatCannotBeUsed(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "state.json")
	if err := os.Mkdir(StatePath(statePath), 0o700); err != nil {
		t.Fatal(err)
	}
	_, err := State(statePath)
	unusable, ok := errors.AsType[*UnusableError](err)
	if !ok || unusable.Lock != StatePath(statePath) || unusable.Cause == nil {
		t.Fatalf("State over a directory = %v, want an UnusableError that names the lock and its cause", err)
	}
}

func TestStateRefusalReadsInTheLanguageOfThePerson(t *testing.T) {
	messages := clitext.NewMessages()
	for name, tc := range map[string]struct {
		refusal clitext.PhraseError
		wants   []string
	}{
		"held":      {&HeldError{StatePath: "/srv/state.json"}, []string{"/srv/state.json", "un autre herrscher sert déjà", "--state"}},
		"held by":   {&HeldError{StatePath: "/srv/state.json", PID: 4100}, []string{"/srv/state.json", "pid " + strconv.Itoa(4100), "--state"}},
		"instance":  {&InstanceHeldError{Lock: "/run/work.lock"}, []string{"/run/work.lock", "un autre démon", "--instance"}},
		"no access": {&UnusableError{Lock: "/run/work.lock", Cause: os.ErrPermission}, []string{"/run/work.lock", "inutilisable", os.ErrPermission.Error()}},
	} {
		t.Run(name, func(t *testing.T) {
			text, _ := messages.ErrorText(i18n.French, tc.refusal)
			for _, want := range tc.wants {
				if !strings.Contains(text, want) {
					t.Errorf("text = %q, want it to contain %q", text, want)
				}
			}
		})
	}
}
