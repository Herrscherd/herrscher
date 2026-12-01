package host

import (
	"context"
	"errors"
	"io"
	"path/filepath"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const dormantBindCommand = "herrscher session gateways sleepy <kind>..."

func dormantStore(t *testing.T, sess state.Session) *state.State {
	t.Helper()
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	sess.Name, sess.Incarnation, sess.Dormant = "sleepy", "sleepy", true
	if err := st.AddSession(sess); err != nil {
		t.Fatal(err)
	}
	return st
}

func requireDormantRefusal(t *testing.T, what string, err error) {
	t.Helper()
	if !errors.Is(err, state.ErrSessionDormant) {
		t.Fatalf("%s on a dormant session returned %v, want the dormant refusal", what, err)
	}
	for _, lang := range []i18n.Language{i18n.English, i18n.French} {
		if text := localizeHostError(newHostMessages(), clitext.NewMessages(), lang, err).Error(); !strings.Contains(text, dormantBindCommand) {
			t.Fatalf("%s refusal in %s reads %q, want it to name %q", what, lang, text, dormantBindCommand)
		}
	}
}

func TestOneShotSeedRefusesADormantSession(t *testing.T) {
	store := dormantStore(t, state.Session{ChannelID: "c-sleepy"})
	runtime := oneShotSeedRuntime{
		desk:        seedDesk(t),
		persists:    newPersistWrites(),
		messages:    newHostMessages(),
		cliMessages: clitext.NewMessages(),
		timeout:     time.Millisecond,
		backend: func(context.Context, state.Session) (contracts.Backend, error) {
			t.Error("a seed on a dormant session reached the backend")
			return nil, state.ErrSessionDormant
		},
	}
	_, err := runOneShotSeedIDWithRuntime(t.Context(), store, "sleepy", "write the digest", "turn-1", runtime)
	requireDormantRefusal(t, "a seed", err)
}

func TestResumingOrRestartingADormantSessionStartsNothing(t *testing.T) {
	st := dormantStore(t, state.Session{ChannelID: "c-sleepy", ResumeToken: "old"})
	h := newHub(st, nil, nil, t.TempDir(), nil, nil, newApprovalTable(io.Discard), newSessionTable(newHostMessages(), clitext.NewMessages(), nil, nil), withWarnings(io.Discard))
	h.runtime = isolatedRuntimeDir(t)
	h.startBridge = func(state.Session, time.Duration) error {
		t.Error("a dormant session got a bridge")
		return nil
	}

	requireDormantRefusal(t, "a resume", h.Resume("sleepy"))
	requireDormantRefusal(t, "a restart with resume", h.RestartWithResume("sleepy", "new"))

	if stored, _ := st.FindSession("sleepy"); stored.ResumeToken != "old" {
		t.Fatalf("the refused restart stored resume token %q, want old", stored.ResumeToken)
	}
}

func TestRewindingTheConversationOfADormantSessionIsRefusedBeforeTouchingTheCode(t *testing.T) {
	st := dormantStore(t, state.Session{ChannelID: "c-sleepy", Worktree: t.TempDir()})
	input := contracts.Input{Args: map[string]string{paramName: "sleepy", paramTo: "1", paramWhat: whatBoth}}

	_, err := rewindSession(t.Context(), newHostMessages(), clitext.NewMessages(), i18n.English, st, newSessionTable(newHostMessages(), clitext.NewMessages(), nil, nil), input)
	requireDormantRefusal(t, "a rewind", err)
}

func TestAWorkerReportToADormantParentIsRefusedToTheWorker(t *testing.T) {
	repo := tempRepo(t)
	worker := sessionWorktree(t, repo, "w1")
	var seeded []string
	c := renamedCoordinator(t, []state.Session{{Name: "sleepy", Dormant: true}, {Name: "w1", Worktree: worker, Parent: "sleepy"}}, &fakeCreator{}, &seeded)

	_, err := c.Report(t.Context(), contracts.ReportRequest{FromSession: "w1", Summary: "done"})
	requireDormantRefusal(t, "a worker report", err)
	if len(seeded) != 0 {
		t.Fatalf("a report to a dormant parent was seeded %q, want nothing", seeded)
	}
}
