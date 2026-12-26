package following_test

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/session/audience"
	"github.com/Herrscherd/herrscher/core/internal/session/following"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/sessionstore"
)

const (
	radio    = "radio"
	wireless = "wireless"
	chat     = "chat"
)

var errSaveRefused = errors.New("save refused")

type opening struct {
	gateway string
	under   string
	title   string
	lang    i18n.Language
}

type fakeSalons struct {
	mu         sync.Mutex
	openings   []opening
	discarded  []string
	openErr    error
	checkErr   error
	discardErr error

	beforeOpen    func()
	beforeDiscard func()
}

func (f *fakeSalons) OpenSalon(_ context.Context, gateway, under, title string, lang i18n.Language) (string, error) {
	if f.beforeOpen != nil {
		f.beforeOpen()
	}
	if f.openErr != nil {
		return "", f.openErr
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.openings = append(f.openings, opening{gateway: gateway, under: under, title: title, lang: lang})
	return salonOpened(gateway, len(f.openings)), nil
}

func (f *fakeSalons) DiscardSalon(_ context.Context, _, salon string) error {
	if f.beforeDiscard != nil {
		f.beforeDiscard()
	}
	f.discarded = append(f.discarded, salon)
	return f.discardErr
}

func (f *fakeSalons) CheckSalon(context.Context, string, string) error {
	return f.checkErr
}

func salonOpened(gateway string, rank int) string {
	return gateway + "-salon-" + strconv.Itoa(rank)
}

type fakeGateways struct {
	stopped []string
}

func (fakeGateways) Installed(kind string) bool {
	return slices.Contains([]string{radio, wireless, chat}, kind)
}

func (g fakeGateways) Home(kind string) (string, bool) {
	if slices.Contains(g.stopped, kind) {
		return "", false
	}
	return kind + "-home", true
}

type stage struct {
	desk        *following.Desk
	store       *state.State
	salons      *fakeSalons
	refuseSaves bool
}

func localSession(gateways ...string) state.Session {
	return state.Session{Name: "alpha", Person: authz.LocalPersonID, Gateways: gateways}
}

func newStage(t *testing.T, recorded state.Session, adjust ...func(*following.Needs)) *stage {
	t.Helper()
	built := &stage{salons: &fakeSalons{}}
	built.store = state.NewStateWith(filepath.Join(t.TempDir(), "state.json"), func(name string, data []byte, perm os.FileMode) error {
		if built.refuseSaves {
			return errSaveRefused
		}
		return os.WriteFile(name, data, perm)
	})
	if err := built.store.AddSessionInSlot(recorded, nil); err != nil {
		t.Fatal(err)
	}
	needs := following.Needs{
		Records:  sessionstore.Salons{Store: built.store},
		Salons:   built.salons,
		Gateways: fakeGateways{},
		Rebind:   func(string) bool { return false },
		Language: func() i18n.Language { return i18n.French },
		Clock:    func() time.Time { return time.Date(2026, 12, 26, 12, 0, 0, 0, time.FixedZone("east", 7200)) },
		Log:      slog.New(slog.DiscardHandler),
	}
	for _, change := range adjust {
		change(&needs)
	}
	built.desk = following.New(needs)
	return built
}

func (s *stage) follow(t *testing.T, gateway string, mode following.Mode) following.Outcome {
	t.Helper()
	outcome, err := s.desk.Follow(t.Context(), asking(gateway, mode))
	if err != nil {
		t.Fatalf("follow by %s: %v", gateway, err)
	}
	return outcome
}

func (s *stage) unfollow(t *testing.T) following.Outcome {
	t.Helper()
	outcome, err := s.desk.Unfollow(t.Context(), "alpha", radio)
	if err != nil {
		t.Fatalf("unfollow: %v", err)
	}
	return outcome
}

func (s *stage) recorded(t *testing.T) state.Session {
	t.Helper()
	session, found := s.store.FindSession("alpha")
	if !found {
		t.Fatal("session alpha vanished")
	}
	return session
}

func (s *stage) assertDiscarded(t *testing.T, want ...string) {
	t.Helper()
	if !slices.Equal(s.salons.discarded, want) {
		t.Errorf("salons archived = %v, want %v", s.salons.discarded, want)
	}
}

func (s *stage) assertGateways(t *testing.T, want ...string) {
	t.Helper()
	if got := s.recorded(t).Gateways; !slices.Equal(got, want) {
		t.Errorf("the session is followed by %v, want %v", got, want)
	}
}

func asking(gateway string, mode following.Mode) following.Request {
	return following.Request{Session: "alpha", Gateway: gateway, Mode: mode, Level: audience.LevelAll}
}

func adopting(salon string) following.Adoption {
	return following.Adoption{Session: "alpha", Gateway: radio, Level: audience.LevelAll, Salon: salon}
}
