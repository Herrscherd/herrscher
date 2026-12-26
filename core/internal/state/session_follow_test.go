package state

import (
	"errors"
	"maps"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
)

func TestFollowSessionGatewayMirrorsThenTransfers(t *testing.T) {
	st := newTestState(t)
	st.Sessions = append(st.Sessions, Session{Name: "alpha", Gateways: []string{"chat"}})

	if _, err := st.FollowSessionGateway("alpha", "relay", followAll, "", "", false); err != nil {
		t.Fatalf("mirror: %v", err)
	}
	sess, _ := st.FindSession("alpha")
	if !slices.Equal(sess.Gateways, []string{"chat", "relay"}) {
		t.Fatalf("mirror kept %v, want chat and relay", sess.Gateways)
	}

	if _, err := st.FollowSessionGateway("alpha", "relay", followAgreements, "", "", true); err != nil {
		t.Fatalf("transfer: %v", err)
	}
	sess, _ = st.FindSession("alpha")
	if !slices.Equal(sess.Gateways, []string{"relay"}) || sess.NotifyLevels["relay"] != followAgreements {
		t.Fatalf("transfer left gateways %v and levels %v", sess.Gateways, sess.NotifyLevels)
	}
}

func TestUnfollowSessionGatewayReleasesOnlyThatKind(t *testing.T) {
	st := newTestState(t)
	st.Sessions = append(st.Sessions, Session{Name: "alpha", Gateways: []string{"chat", "relay"}, NotifyLevels: map[string]string{"chat": followAgreements}})

	released, err := st.UnfollowSessionGateway("alpha", "chat")
	if err != nil || !released {
		t.Fatalf("unfollow chat: released=%v err=%v", released, err)
	}
	sess, _ := st.FindSession("alpha")
	if !slices.Equal(sess.Gateways, []string{"relay"}) || len(sess.NotifyLevels) != 0 {
		t.Fatalf("unfollow left gateways %v and levels %v", sess.Gateways, sess.NotifyLevels)
	}
	again, err := st.UnfollowSessionGateway("alpha", "chat")
	if err != nil || again {
		t.Fatalf("unfollow of an unbound gateway: released=%v err=%v", again, err)
	}
}

func TestFollowSessionGatewayMissingSessionChangesNothing(t *testing.T) {
	st := newTestState(t)
	found, err := st.FollowSessionGateway("ghost", "chat", followAll, "", "", false)
	if err != nil || found {
		t.Fatalf("follow of a missing session: found=%v err=%v", found, err)
	}
	if len(st.Sessions) != 0 {
		t.Fatal("a missing session was created")
	}
}

const (
	followAll        = "all"
	followAgreements = "agreements"
)

func TestAReadSessionIsNotChangedByALaterFollow(t *testing.T) {
	st := newTestState(t)
	st.Sessions = append(st.Sessions, Session{Name: "alpha", Gateways: []string{"chat"}, NotifyLevels: map[string]string{"chat": followAgreements}})

	before, _ := st.FindSession("alpha")
	if _, err := st.FollowSessionGateway("alpha", "relay", followAll, "", "", false); err != nil {
		t.Fatalf("mirror: %v", err)
	}
	if _, err := st.UnfollowSessionGateway("alpha", "chat"); err != nil {
		t.Fatalf("unfollow: %v", err)
	}
	if !maps.Equal(before.NotifyLevels, map[string]string{"chat": followAgreements}) || !slices.Equal(before.Gateways, []string{"chat"}) {
		t.Fatalf("a session read earlier changed to gateways %v and levels %v", before.Gateways, before.NotifyLevels)
	}
}

func TestFollowSessionGatewayKeepsOneSalonPerGateway(t *testing.T) {
	st := newTestState(t)
	st.Sessions = append(st.Sessions, Session{Name: "alpha"})

	if _, err := st.FollowSessionGateway("alpha", "relay", followAll, "S1", "", false); err != nil {
		t.Fatalf("first follow: %v", err)
	}
	if _, err := st.FollowSessionGateway("alpha", "relay", followAll, "", "", false); err != nil {
		t.Fatalf("second follow: %v", err)
	}
	sess, _ := st.FindSession("alpha")
	if !maps.Equal(sess.Salons, map[string]string{"relay": "S1"}) {
		t.Fatalf("salons after two follows = %v, want relay bound to S1 only", sess.Salons)
	}
}

func TestTransferKeepsOnlyTheSalonOfTheNewGateway(t *testing.T) {
	st := newTestState(t)
	st.Sessions = append(st.Sessions, Session{Name: "alpha", Gateways: []string{"chat"}, Salons: map[string]string{"chat": "C1"}})

	if _, err := st.FollowSessionGateway("alpha", "relay", followAll, "R1", "", true); err != nil {
		t.Fatalf("transfer: %v", err)
	}
	sess, _ := st.FindSession("alpha")
	if !maps.Equal(sess.Salons, map[string]string{"relay": "R1"}) {
		t.Fatalf("salons after transfer = %v, want relay bound to R1 only", sess.Salons)
	}
}

func TestUnfollowSessionGatewayReleasesItsSalon(t *testing.T) {
	st := newTestState(t)
	st.Sessions = append(st.Sessions, Session{Name: "alpha", Gateways: []string{"chat", "relay"}, Salons: map[string]string{"chat": "C1", "relay": "R1"}})

	if _, err := st.UnfollowSessionGateway("alpha", "chat"); err != nil {
		t.Fatalf("unfollow: %v", err)
	}
	sess, _ := st.FindSession("alpha")
	if !maps.Equal(sess.Salons, map[string]string{"relay": "R1"}) {
		t.Fatalf("salons after unfollow = %v, want relay bound to R1 only", sess.Salons)
	}
}

func TestTransferDropsTheSalonOfTheKindItReleases(t *testing.T) {
	st := newTestState(t)
	st.Sessions = append(st.Sessions, Session{Name: "alpha", Gateways: []string{"chat"}, Salons: map[string]string{"chat": "S1"}})

	if _, err := st.FollowSessionGateway("alpha", "relay", followAll, "", "", true); err != nil {
		t.Fatalf("transfer: %v", err)
	}
	sess, _ := st.FindSession("alpha")
	if _, kept := sess.Salons["chat"]; kept {
		t.Fatalf("transfer kept the salon of the released chat gateway: %v", sess.Salons)
	}
}

func TestUnfollowDropsTheSalonOfTheKindItReleases(t *testing.T) {
	st := newTestState(t)
	st.Sessions = append(st.Sessions, Session{Name: "alpha", Gateways: []string{"chat", "relay"}, Salons: map[string]string{"chat": "S1", "relay": "S2"}})

	if _, err := st.UnfollowSessionGateway("alpha", "chat"); err != nil {
		t.Fatalf("unfollow: %v", err)
	}
	sess, _ := st.FindSession("alpha")
	if _, kept := sess.Salons["chat"]; kept || sess.Salons["relay"] != "S2" {
		t.Fatalf("unfollow left salons %v, want only relay", sess.Salons)
	}
}

func TestAdoptOrFollowRefusesAChannelAnotherSessionHolds(t *testing.T) {
	st := newTestState(t)
	st.Sessions = append(st.Sessions, Session{Name: "alpha", ChannelID: "C-alpha"}, Session{Name: "beta"})
	if _, err := st.AdoptSessionGateway("beta", "relay", followAll, "C-alpha"); !errors.Is(err, ErrSalonInUse) {
		t.Fatalf("adopt of alpha's channel by beta = %v, want ErrSalonInUse", err)
	}
	if _, err := st.AdoptSessionGateway("alpha", "relay", followAll, "C-alpha"); !errors.Is(err, ErrSalonInUse) {
		t.Fatalf("adopt of its own channel by alpha = %v, want ErrSalonInUse", err)
	}
	if _, err := st.FollowSessionGateway("beta", "relay", followAll, "C-alpha", "", false); !errors.Is(err, ErrSalonInUse) {
		t.Fatalf("follow onto alpha's channel by beta = %v, want ErrSalonInUse", err)
	}
	if sess, _ := st.FindSession("beta"); len(sess.Gateways) != 0 {
		t.Fatalf("a refused link left gateways %v on beta", sess.Gateways)
	}
}

func TestASessionCannotHoldOneSalonForTwoGateways(t *testing.T) {
	st := newTestState(t)
	st.Sessions = append(st.Sessions, Session{Name: "alpha", Gateways: []string{"chat"}, Salons: map[string]string{"chat": "S1"}})
	if _, err := st.AdoptSessionGateway("alpha", "relay", followAll, "S1"); !errors.Is(err, ErrSalonInUse) {
		t.Fatalf("adopt of the chat salon for relay = %v, want ErrSalonInUse", err)
	}
	if _, err := st.AdoptSessionGateway("alpha", "chat", followAll, "S1"); err != nil {
		t.Fatalf("adopt again of the chat salon for chat = %v, want no error", err)
	}
}

func TestConcurrentAdoptionsOfOneSalonLetOneWin(t *testing.T) {
	st := newTestState(t)
	st.Sessions = append(st.Sessions, Session{Name: "alpha"}, Session{Name: "beta"})
	var wins atomic.Int32
	var wg sync.WaitGroup
	start := make(chan struct{})
	for _, name := range []string{"alpha", "beta"} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			_, err := st.AdoptSessionGateway(name, "relay", followAll, "S1")
			switch {
			case err == nil:
				wins.Add(1)
			case !errors.Is(err, ErrSalonInUse):
				t.Errorf("adopt by %s = %v, want nil or ErrSalonInUse", name, err)
			}
		}()
	}
	close(start)
	wg.Wait()
	if wins.Load() != 1 {
		t.Fatalf("%d concurrent adoptions of one salon won, want exactly one", wins.Load())
	}
}
