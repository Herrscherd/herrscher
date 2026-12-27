package selfrestart_test

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/session/selfrestart"
)

type fakeStore struct {
	pending  []string
	kept     []string
	taking   error
	keeping  error
	keptOnce bool
}

func (s *fakeStore) TakeRestartResumes() ([]string, error) { return s.pending, s.taking }

func (s *fakeStore) KeepRestartResumes(sessions []string) error {
	s.keptOnce = true
	if s.keeping != nil {
		return s.keeping
	}
	s.kept = slices.Clone(sessions)
	return nil
}

type bench struct {
	store     fakeStore
	takes     func(session string) bool
	tasks     []string
	postponed []string
}

func (b *bench) run(ctx context.Context) {
	selfrestart.New(selfrestart.Needs{
		Store: &b.store,
		Seed: func(session, task string) bool {
			b.tasks = append(b.tasks, session+": "+task)
			return b.takes(session)
		},
		Text:     func(session string) string { return "resume " + session },
		Postpone: func(session string) { b.postponed = append(b.postponed, session) },
		Now:      time.Now,
		After:    time.After,
		Log:      slog.New(slog.DiscardHandler),
	}).Run(ctx)
}

func TestEverySessionThatTakesItsTurnIsResumedAtOnce(t *testing.T) {
	desk := bench{store: fakeStore{pending: []string{"alpha", "beta"}}, takes: func(string) bool { return true }}
	desk.run(t.Context())
	if !slices.Equal(desk.tasks, []string{"alpha: resume alpha", "beta: resume beta"}) {
		t.Fatalf("tasks = %v, want each session seeded once with its own text", desk.tasks)
	}
	if desk.store.keptOnce || len(desk.postponed) != 0 {
		t.Fatalf("kept %v, postponed %v, want nothing left", desk.store.kept, desk.postponed)
	}
}

func TestASessionThatIsNotReadyIsTriedAgain(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		started := time.Now()
		tries := make(map[string]int)
		desk := bench{store: fakeStore{pending: []string{"alpha", "beta"}}, takes: func(session string) bool {
			tries[session]++
			return session == "beta" || tries[session] == 3
		}}
		desk.run(t.Context())
		if tries["alpha"] != 3 || tries["beta"] != 1 {
			t.Fatalf("tries = %v, want only the session that was not ready tried again", tries)
		}
		if waited := time.Since(started); waited != 4*time.Second {
			t.Fatalf("waited %s, want two seconds before each new try", waited)
		}
		if len(desk.postponed) != 0 {
			t.Fatalf("postponed = %v, want nothing", desk.postponed)
		}
	})
}

func TestASessionThatNeverAnswersIsKeptForTheNextStart(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		started := time.Now()
		desk := bench{store: fakeStore{pending: []string{"alpha", "beta"}}, takes: func(session string) bool { return session == "beta" }}
		desk.run(t.Context())
		if waited := time.Since(started); waited < 2*time.Minute || waited > 2*time.Minute+5*time.Second {
			t.Fatalf("gave up after %s, want two minutes", waited)
		}
		if !slices.Equal(desk.store.kept, []string{"alpha"}) || !slices.Equal(desk.postponed, []string{"alpha"}) {
			t.Fatalf("kept %v, postponed %v, want the silent session in both", desk.store.kept, desk.postponed)
		}
	})
}

func TestAStopKeepsTheSessionsNotResumedYet(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	desk := bench{store: fakeStore{pending: []string{"alpha"}}, takes: func(string) bool { return false }}
	desk.run(ctx)
	if !slices.Equal(desk.store.kept, []string{"alpha"}) || !slices.Equal(desk.postponed, []string{"alpha"}) {
		t.Fatalf("kept %v, postponed %v, want the session kept and told once", desk.store.kept, desk.postponed)
	}
}

func TestASessionThatCouldNotBeKeptIsNotToldItWillResume(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	desk := bench{store: fakeStore{pending: []string{"alpha"}, keeping: errors.New("disk full")}, takes: func(string) bool { return false }}
	desk.run(ctx)
	if !desk.store.keptOnce || len(desk.postponed) != 0 {
		t.Fatalf("kept once %v, postponed %v, want one attempt and no promise", desk.store.keptOnce, desk.postponed)
	}
}

func TestUnreadableResumesSeedNobody(t *testing.T) {
	desk := bench{store: fakeStore{taking: errors.New("unreadable")}, takes: func(string) bool { return true }}
	desk.run(t.Context())
	if len(desk.tasks) != 0 || desk.store.keptOnce {
		t.Fatalf("tasks %v, kept %v, want nothing done", desk.tasks, desk.store.keptOnce)
	}
}
