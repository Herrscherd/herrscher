package host

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/backend"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher-contracts/memory"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/daemonlink"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/session/sessioncmd"
	"github.com/Herrscherd/herrscher/core/internal/session/turn"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/skills"
)

type seedSpyOrchestrator struct {
	consolidated bool
	closed       bool
}

func (s *seedSpyOrchestrator) Context(context.Context) string { return "" }

func (s *seedSpyOrchestrator) Observe(context.Context, contracts.Prompt, string) error { return nil }

func (s *seedSpyOrchestrator) Consolidate(context.Context) error {
	s.consolidated = true
	return nil
}

func (s *seedSpyOrchestrator) Close() error {
	s.closed = true
	return nil
}

func TestRunOneShotSeedWithConsolidatesAndCloses(t *testing.T) {
	newBackend := func(context.Context, state.Session) (backend.Backend, error) {
		return seedBackend{}, nil
	}

	sess := state.Session{Person: authz.LocalPersonID, Name: "solo", ChannelID: "channel"}
	spy := &seedSpyOrchestrator{}
	if _, err := runOneShotSeedWithIDRuntime(context.Background(), sess, "tâche", turn.NewID(), spy, oneShotSeedRuntime{asked: seedDesk(t), persists: newPersistWrites(), messages: clitext.NewMessages(), backend: newBackend}); err != nil {
		t.Fatalf("runOneShotSeedWith: %v", err)
	}
	if !spy.consolidated {
		t.Fatal("expected consolidation after the one-shot turn")
	}
	if !spy.closed {
		t.Fatal("expected orchestrator close after the one-shot turn")
	}
}

func TestAOneShotIsForwardedToTheLiveCoordinator(t *testing.T) {
	layout := testRuntime(t)
	daemon := &answeringDaemon{reply: "réponse live"}

	desk := oneShotDesk{layout: layout, instID: "instance-test", forward: daemon.forwarder()}
	got, err := desk.Ask(t.Context(), sessioncmd.OneShot{Session: "orchestrator", Task: "lecture seule", TurnID: "turn-test"})
	if err != nil {
		t.Fatalf("Ask: %v", err)
	}
	if got != "réponse live" {
		t.Fatalf("reply = %q, want %q", got, "réponse live")
	}
	if want := daemonlink.CommandPath(layout, "instance-test"); daemon.path != want {
		t.Fatalf("command path = %q, want %q", daemon.path, want)
	}
	wantArgv := []string{"session", "seed", "--name", "orchestrator", "--task", "lecture seule", "--turn-id", "turn-test"}
	if len(daemon.argv) != len(wantArgv) {
		t.Fatalf("argv = %v, want %v", daemon.argv, wantArgv)
	}
	for i := range wantArgv {
		if daemon.argv[i] != wantArgv[i] {
			t.Fatalf("argv = %v, want %v", daemon.argv, wantArgv)
		}
	}
}

type seedBackend struct{ reply string }

func (b seedBackend) Respond(context.Context, contracts.Prompt, func(backend.Event)) (string, error) {
	if b.reply != "" {
		return b.reply, nil
	}
	return "reply", nil
}

func (seedBackend) Close() error { return nil }

type consolidateSpy struct {
	err         error
	called      bool
	ctxErr      error
	deadline    time.Time
	hasDeadline bool
}

func (c *consolidateSpy) Context(context.Context) string { return "" }

func (c *consolidateSpy) Observe(context.Context, contracts.Prompt, string) error { return nil }

func (c *consolidateSpy) Consolidate(ctx context.Context) error {
	c.called, c.ctxErr = true, ctx.Err()
	c.deadline, c.hasDeadline = ctx.Deadline()
	return c.err
}

func (c *consolidateSpy) Close() error { return nil }

type learnedSkillSpy struct {
	consolidateSpy

	skill memory.Node
}

func (l *learnedSkillSpy) LearnedSkills(context.Context) ([]memory.Node, error) {
	return []memory.Node{l.skill}, nil
}

func TestASeedProjectsItsLearnedSkillsBeforeTheBackendStarts(t *testing.T) {
	worktree := t.TempDir()
	projected := filepath.Join(skills.LearnedRoots(worktree)[0], skills.LearnedDirName("agents/alpha/skills/brask-release"), "SKILL.md")
	var seenAtSpawn bool
	newBackend := func(context.Context, state.Session) (backend.Backend, error) {
		_, err := os.Stat(projected)
		seenAtSpawn = err == nil
		return seedBackend{}, nil
	}
	orch := &learnedSkillSpy{skill: memory.Node{Key: "agents/alpha/skills/brask-release", Kind: memory.KindSkill, Title: "release the Brask repository", Body: "Run make tag, then make ship ZONE=4."}}
	sess := state.Session{Person: authz.LocalPersonID, Name: "solo", ChannelID: "channel", Worktree: worktree}
	if _, err := runOneShotSeedWithIDRuntime(context.Background(), sess, "tâche", turn.NewID(), orch, oneShotSeedRuntime{asked: seedDesk(t), persists: newPersistWrites(), messages: clitext.NewMessages(), backend: newBackend}); err != nil {
		t.Fatalf("runOneShotSeedWith: %v", err)
	}
	if !seenAtSpawn {
		t.Fatalf("%s absent when the backend started, so a one-shot never sees what its agent learned", projected)
	}
}

func TestASeedKeepsItsReplyWhenConsolidationFails(t *testing.T) {
	newBackend := func(context.Context, state.Session) (backend.Backend, error) {
		return seedBackend{reply: "réponse gardée"}, nil
	}

	sess := state.Session{Person: authz.LocalPersonID, Name: "solo", ChannelID: "channel"}
	spy := &consolidateSpy{err: context.DeadlineExceeded}
	got, err := runOneShotSeedWithIDRuntime(context.Background(), sess, "tâche", turn.NewID(), spy, oneShotSeedRuntime{asked: seedDesk(t), persists: newPersistWrites(), messages: clitext.NewMessages(), backend: newBackend, warnings: io.Discard})
	if err != nil {
		t.Fatalf("runOneShotSeedWith: %v", err)
	}
	if got != "réponse gardée" {
		t.Fatalf("reply = %q, want %q", got, "réponse gardée")
	}
}

func TestASeedConsolidatesOnItsOwnBudget(t *testing.T) {
	newBackend := func(context.Context, state.Session) (backend.Backend, error) {
		return seedBackend{}, nil
	}

	sess := state.Session{Person: authz.LocalPersonID, Name: "solo", ChannelID: "channel"}
	const turnLimit = 10 * time.Second
	spy := &consolidateSpy{}
	if _, err := runOneShotSeedWithIDRuntime(context.Background(), sess, "tâche", turn.NewID(), spy,
		oneShotSeedRuntime{asked: seedDesk(t), persists: newPersistWrites(), messages: clitext.NewMessages(), backend: newBackend, timeout: turnLimit}); err != nil {
		t.Fatalf("runOneShotSeedWithIDRuntime: %v", err)
	}
	if !spy.called {
		t.Fatal("expected Consolidate to run")
	}
	if spy.ctxErr != nil {
		t.Fatalf("consolidation ran on the turn's spent budget: %v", spy.ctxErr)
	}
	if !spy.hasDeadline || time.Until(spy.deadline) <= turnLimit {
		t.Fatalf("consolidation budget = %v left (deadline set %v), want more than the turn's %v", time.Until(spy.deadline), spy.hasDeadline, turnLimit)
	}
}

func TestASeedWithACadenceDoesNotConsolidateTwice(t *testing.T) {
	newBackend := func(context.Context, state.Session) (backend.Backend, error) {
		return seedBackend{}, nil
	}

	sess := state.Session{Person: authz.LocalPersonID, Name: "solo", ChannelID: "channel", ConsolidateEvery: 1}
	spy := &consolidateSpy{}
	if _, err := runOneShotSeedWithIDRuntime(context.Background(), sess, "tâche", turn.NewID(), spy, oneShotSeedRuntime{asked: seedDesk(t), persists: newPersistWrites(), messages: clitext.NewMessages(), backend: newBackend}); err != nil {
		t.Fatalf("runOneShotSeedWith: %v", err)
	}
	if spy.called {
		t.Fatal("expected no closing Consolidate when the orchestrator has a cadence")
	}
}

func TestASeedWhoseCadenceNeverFallsInOneTurnStillConsolidates(t *testing.T) {
	newBackend := func(context.Context, state.Session) (backend.Backend, error) {
		return seedBackend{}, nil
	}

	sess := state.Session{Person: authz.LocalPersonID, Name: "solo", ChannelID: "channel", ConsolidateEvery: 10}
	spy := &consolidateSpy{}
	if _, err := runOneShotSeedWithIDRuntime(context.Background(), sess, "tâche", turn.NewID(), spy, oneShotSeedRuntime{asked: seedDesk(t), persists: newPersistWrites(), messages: clitext.NewMessages(), backend: newBackend}); err != nil {
		t.Fatalf("runOneShotSeedWith: %v", err)
	}
	if !spy.called {
		t.Fatal("a one-shot at the default cadence of 10 never reaches it, so it must consolidate at its end or learn nothing")
	}
}

func TestConsolidationFailureIsWarnedInTheSessionLanguage(t *testing.T) {
	spy := &consolidateSpy{err: errors.New("disque plein")}
	var printed bytes.Buffer
	runtime := oneShotSeedRuntime{
		asked:           seedDesk(t),
		persists:        newPersistWrites(),
		messages:        clitext.NewMessages(),
		warnings:        &printed,
		sessionLanguage: func(string) languageSource { return fixedLanguageSource(i18n.French) },
		backend:         func(context.Context, state.Session) (backend.Backend, error) { return seedBackend{}, nil },
	}
	if _, err := runOneShotSeedWithIDRuntime(t.Context(), state.Session{Person: authz.LocalPersonID, Name: "solo", ChannelID: "channel"}, "tâche", turn.NewID(), spy, runtime); err != nil {
		t.Fatal(err)
	}
	if !spy.called {
		t.Fatal("consolidation was not attempted")
	}
	got := printed.String()
	if !strings.Contains(got, `session "solo" : consolidation après`) || !strings.Contains(got, "disque plein") {
		t.Fatalf("consolidation failure printed %q, want the french warning and its cause", got)
	}
	if strings.Contains(got, "consolidate after") {
		t.Fatalf("consolidation failure fell back to english: %q", got)
	}
}
