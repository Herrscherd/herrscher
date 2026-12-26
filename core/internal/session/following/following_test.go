package following_test

import (
	"errors"
	"maps"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/session/audience"
	"github.com/Herrscherd/herrscher/core/internal/session/following"
	"github.com/Herrscherd/herrscher/core/internal/session/roster"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func spaced(word string) string {
	return " " + word + " "
}

func TestAModeOrALevelIsReadOrRefused(t *testing.T) {
	for raw, want := range map[string]following.Mode{"": following.Mirror, spaced("mirror"): following.Mirror, "transfer": following.Transfer} {
		if got, err := following.ParseMode(raw); err != nil || got != want {
			t.Errorf("ParseMode(%q) = %q, %v; want %q", raw, got, err, want)
		}
	}
	if _, err := following.ParseMode("sideways"); !errors.Is(err, following.ErrMode) {
		t.Errorf("ParseMode(sideways) = %v, want %v", err, following.ErrMode)
	}
	for raw, want := range map[string]string{"": audience.LevelAll, spaced("all"): audience.LevelAll, "agreements": audience.LevelAgreements} {
		if got, err := following.ParseLevel(raw); err != nil || got != want {
			t.Errorf("ParseLevel(%q) = %q, %v; want %q", raw, got, err, want)
		}
	}
	if _, err := following.ParseLevel("loud"); !errors.Is(err, following.ErrLevel) {
		t.Errorf("ParseLevel(loud) = %v, want %v", err, following.ErrLevel)
	}
}

func TestFollowRefusesWhatCannotFollow(t *testing.T) {
	unknown := asking(radio, following.Mirror)
	unknown.Session = "ghost"
	for name, tc := range map[string]struct {
		recorded state.Session
		asked    following.Request
		want     error
	}{
		"a gateway that is not installed":     {localSession(), asking("nowhere", following.Mirror), following.ErrGateway},
		"a session linked to no person":       {state.Session{Name: "alpha"}, asking(radio, following.Mirror), following.ErrUnlinked},
		"a gateway installed but not running": {localSession(), asking(wireless, following.Mirror), following.ErrNoSalon},
	} {
		t.Run(name, func(t *testing.T) {
			s := newStage(t, tc.recorded, func(needs *following.Needs) { needs.Gateways = fakeGateways{stopped: []string{wireless}} })
			if _, err := s.desk.Follow(t.Context(), tc.asked); !errors.Is(err, tc.want) {
				t.Fatalf("follow = %v, want %v", err, tc.want)
			}
			s.assertGateways(t)
			if len(s.salons.openings) != 0 {
				t.Errorf("a refused follow opened %v", s.salons.openings)
			}
		})
	}
	s := newStage(t, localSession())
	_, err := s.desk.Follow(t.Context(), unknown)
	if missing, ok := errors.AsType[*roster.NotFoundError](err); !ok || missing.Name != "ghost" {
		t.Errorf("follow of an unknown session = %v, want ghost not found", err)
	}
}

func TestFollowOpensOneSalonUnderTheHomeOfItsGateway(t *testing.T) {
	s := newStage(t, localSession())
	s.follow(t, radio, following.Mirror)
	s.follow(t, radio, following.Mirror)

	want := opening{gateway: radio, under: "radio-home", title: s.store.QualifiedName("alpha"), lang: i18n.French}
	if len(s.salons.openings) != 1 || s.salons.openings[0] != want {
		t.Fatalf("salons opened = %+v, want only %+v for the gateway followed twice", s.salons.openings, want)
	}
	s.assertGateways(t, radio)
	if got := s.recorded(t).Salons[radio]; got != salonOpened(radio, 1) {
		t.Errorf("the session binds salon %q, want the one opened", got)
	}
}

func TestTheOpenedSalonIsDatedInUTCByTheClock(t *testing.T) {
	s := newStage(t, localSession())
	s.follow(t, radio, following.Mirror)
	if got := s.recorded(t).GatewayOpenedAt[radio]; got != "2026-12-26T10:00:00Z" {
		t.Fatalf("opening instant = %q, want the one of the clock in RFC 3339 UTC", got)
	}
}

func TestFollowReportsTheLevelOfEachGateway(t *testing.T) {
	s := newStage(t, localSession(chat))
	quiet := asking(radio, following.Mirror)
	quiet.Level = audience.LevelAgreements
	outcome, err := s.desk.Follow(t.Context(), quiet)
	if err != nil {
		t.Fatal(err)
	}
	if want := map[string]string{chat: audience.LevelAll, radio: audience.LevelAgreements}; !maps.Equal(outcome.Levels, want) {
		t.Errorf("levels = %v, want %v", outcome.Levels, want)
	}
	if got := s.follow(t, radio, following.Mirror).Levels[radio]; got != audience.LevelAll {
		t.Errorf("level after a follow at all = %q, want %q", got, audience.LevelAll)
	}
}

func TestAChangeAppliesAtOnceOnlyToARunningSession(t *testing.T) {
	for _, running := range []bool{false, true} {
		s := newStage(t, localSession(), func(needs *following.Needs) {
			needs.Rebind = func(session string) bool { return running && session == "alpha" }
		})
		if got := s.follow(t, radio, following.Mirror).Live; got != running {
			t.Errorf("follow of a session running %v applies at once: %v", running, got)
		}
		if got := s.unfollow(t).Live; got != running {
			t.Errorf("unfollow of a session running %v applies at once: %v", running, got)
		}
	}
}

func TestFollowBindsNothingWhenNoSalonCanBeOpened(t *testing.T) {
	s := newStage(t, localSession())
	s.salons.openErr = errors.New("no channel")
	if _, err := s.desk.Follow(t.Context(), asking(radio, following.Mirror)); !errors.Is(err, s.salons.openErr) {
		t.Fatalf("follow whose salon cannot be opened = %v, want %v", err, s.salons.openErr)
	}
	s.assertGateways(t)
}

func TestFollowOfASalonAnotherSessionHoldsArchivesNothing(t *testing.T) {
	s := newStage(t, localSession())
	addHolder(t, s.store, salonOpened(radio, 1))
	if _, err := s.desk.Follow(t.Context(), asking(radio, following.Mirror)); !errors.Is(err, following.ErrSalonInUse) {
		t.Fatalf("follow onto the salon of another session = %v, want %v", err, following.ErrSalonInUse)
	}
	s.assertDiscarded(t)
	s.assertGateways(t)
}

func TestTransferFailureKeepsTheGatewaysAndArchivesTheNewSalon(t *testing.T) {
	s := newStage(t, localSession(chat))
	s.refuseSaves = true
	if _, err := s.desk.Follow(t.Context(), asking(radio, following.Transfer)); !errors.Is(err, errSaveRefused) {
		t.Fatalf("a refused save returned %v, want the save failure", err)
	}
	s.assertDiscarded(t, salonOpened(radio, 1))
	s.assertGateways(t, chat)
}

func TestFollowOfAVanishedSessionArchivesItsSalonAndRefuses(t *testing.T) {
	s := newStage(t, localSession())
	s.salons.beforeOpen = func() {
		if _, err := s.store.RemoveSession("alpha"); err != nil {
			t.Error(err)
		}
	}
	_, err := s.desk.Follow(t.Context(), asking(radio, following.Mirror))
	if _, missing := errors.AsType[*roster.NotFoundError](err); !missing {
		t.Fatalf("follow of a vanished session = %v, want it not found", err)
	}
	s.assertDiscarded(t, salonOpened(radio, 1))
}

func TestTransferArchivesTheSalonsItDrops(t *testing.T) {
	s := newStage(t, localSession())
	s.follow(t, radio, following.Mirror)
	outcome := s.follow(t, wireless, following.Transfer)
	if len(outcome.Gateways) != 1 || outcome.Gateways[0] != wireless {
		t.Errorf("gateways after a transfer = %v, want only %s", outcome.Gateways, wireless)
	}
	s.assertDiscarded(t, salonOpened(radio, 1))

	s.follow(t, wireless, following.Transfer)
	s.assertDiscarded(t, salonOpened(radio, 1))
}

func TestMirrorKeepsTheOtherGateways(t *testing.T) {
	s := newStage(t, localSession(chat))
	s.follow(t, radio, following.Mirror)
	s.assertGateways(t, chat, radio)
	s.assertDiscarded(t)
}

func TestUnfollowArchivesTheOpenedSalonAndTheNextFollowOpensAnother(t *testing.T) {
	s := newStage(t, localSession())
	s.follow(t, radio, following.Mirror)
	if outcome := s.unfollow(t); outcome.LeftOpen {
		t.Error("an archived salon is reported as left open")
	}
	s.assertDiscarded(t, salonOpened(radio, 1))
	if got := s.recorded(t).Salons; len(got) != 0 {
		t.Errorf("salons after unfollow = %v, want none", got)
	}
	s.follow(t, radio, following.Mirror)
	if got := s.recorded(t).Salons[radio]; got != salonOpened(radio, 2) {
		t.Errorf("the session binds %q, want a new salon", got)
	}
}

func TestUnfollowRefusesAGatewayThatDoesNotFollowTheSession(t *testing.T) {
	s := newStage(t, localSession(chat))
	if _, err := s.desk.Unfollow(t.Context(), "alpha", radio); !errors.Is(err, following.ErrUnbound) {
		t.Fatalf("unfollow of an unbound gateway = %v, want %v", err, following.ErrUnbound)
	}
	s.assertGateways(t, chat)
}

func TestASalonIsArchivedOnceTheSessionNoLongerWritesToIt(t *testing.T) {
	for name, release := range map[string]func(*testing.T, *stage){
		"unfollow": func(t *testing.T, s *stage) { t.Helper(); s.unfollow(t) },
		"transfer": func(t *testing.T, s *stage) { t.Helper(); s.follow(t, wireless, following.Transfer) },
	} {
		t.Run(name, func(t *testing.T) {
			rebound := 0
			s := newStage(t, localSession(), func(needs *following.Needs) {
				needs.Rebind = func(string) bool { rebound++; return true }
			})
			s.follow(t, radio, following.Mirror)
			reboundAtArchive := 0
			s.salons.beforeDiscard = func() { reboundAtArchive = rebound }
			release(t, s)
			if reboundAtArchive != 2 {
				t.Fatalf("the salon was archived after %d rebinds, want the follow and the release", reboundAtArchive)
			}
		})
	}
}

func TestASalonThatCannotBeArchivedIsReportedLeftOpen(t *testing.T) {
	s := newStage(t, localSession())
	s.follow(t, radio, following.Mirror)
	s.salons.discardErr = errors.New("archive refused")
	if outcome := s.unfollow(t); !outcome.LeftOpen {
		t.Fatal("unfollow whose archive failed does not say the salon was left open")
	}
	s.assertGateways(t)
}

func TestConcurrentFollowsOpenOneSalon(t *testing.T) {
	s := newStage(t, localSession())
	var calls atomic.Int32
	firstOpening, secondOpening, release := make(chan struct{}), make(chan struct{}, 1), make(chan struct{})
	s.salons.beforeOpen = func() {
		if calls.Add(1) == 1 {
			close(firstOpening)
			<-release
			return
		}
		secondOpening <- struct{}{}
	}
	var follows sync.WaitGroup
	follow := func() {
		if _, err := s.desk.Follow(t.Context(), asking(radio, following.Mirror)); err != nil {
			t.Error(err)
		}
	}
	follows.Go(follow)
	<-firstOpening
	follows.Go(follow)
	select {
	case <-secondOpening:
		t.Error("the second follow opened a salon while the first was still opening it")
	case <-time.After(200 * time.Millisecond):
	}
	close(release)
	follows.Wait()
	if len(s.salons.openings) != 1 {
		t.Fatalf("two simultaneous follows opened %v, want one salon", s.salons.openings)
	}
}

func TestAnAdoptedSalonIsBoundWithoutInstantAndNeverArchived(t *testing.T) {
	s := newStage(t, localSession())
	if _, err := s.desk.Adopt(t.Context(), adopting("ADOPTED")); err != nil {
		t.Fatal(err)
	}
	bound := s.recorded(t)
	if bound.Salons[radio] != "ADOPTED" {
		t.Errorf("adopted salon = %q, want ADOPTED", bound.Salons[radio])
	}
	if at, dated := bound.GatewayOpenedAt[radio]; dated {
		t.Errorf("the adopted salon has opening instant %q, want none", at)
	}
	s.unfollow(t)
	s.assertDiscarded(t)
}

func TestAdoptRefusesASalonItCannotTake(t *testing.T) {
	errGhost := errors.New("no such channel")
	for name, tc := range map[string]struct {
		recorded state.Session
		salon    string
		prepare  func(*testing.T, *stage)
		want     error
	}{
		"no salon named":                   {localSession(), "", nil, following.ErrAdoptNothing},
		"a session linked to no person":    {state.Session{Name: "alpha"}, "S1", nil, following.ErrUnlinked},
		"a gateway already following":      {localSession(radio), "S1", nil, following.ErrAdoptBound},
		"a salon the gateway denies":       {localSession(), "GHOST", func(_ *testing.T, s *stage) { s.salons.checkErr = errGhost }, errGhost},
		"a salon another session talks in": {localSession(), "SHARED", func(t *testing.T, s *stage) { t.Helper(); addHolder(t, s.store, "SHARED") }, following.ErrAdoptInUse},
	} {
		t.Run(name, func(t *testing.T) {
			s := newStage(t, tc.recorded)
			if tc.prepare != nil {
				tc.prepare(t, s)
			}
			if _, err := s.desk.Adopt(t.Context(), adopting(tc.salon)); !errors.Is(err, tc.want) {
				t.Fatalf("adopt = %v, want %v", err, tc.want)
			}
			s.assertGateways(t, tc.recorded.Gateways...)
		})
	}
}

func TestAdoptRefusesAGatewayThatDoesNotRun(t *testing.T) {
	s := newStage(t, localSession(), func(needs *following.Needs) { needs.Gateways = fakeGateways{stopped: []string{radio}} })
	if _, err := s.desk.Adopt(t.Context(), adopting("S1")); !errors.Is(err, following.ErrNoSalon) {
		t.Fatalf("adopt by a stopped gateway = %v, want %v", err, following.ErrNoSalon)
	}
}

func addHolder(t *testing.T, store *state.State, salon string) {
	t.Helper()
	holder := state.Session{Person: authz.LocalPersonID, Name: "beta", Gateways: []string{radio}, Salons: map[string]string{radio: salon}}
	if err := store.AddSessionInSlot(holder, nil); err != nil {
		t.Fatal(err)
	}
}
