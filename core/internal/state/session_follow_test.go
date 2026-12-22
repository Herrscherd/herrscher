package state

import (
	"maps"
	"slices"
	"testing"
)

func TestFollowSessionGatewayMirrorsThenTransfers(t *testing.T) {
	st := newTestState(t)
	st.Sessions = append(st.Sessions, Session{Name: "alpha", Gateways: []string{"chat"}})

	if _, err := st.FollowSessionGateway("alpha", "relay", followAll, "", false); err != nil {
		t.Fatalf("mirror: %v", err)
	}
	sess, _ := st.FindSession("alpha")
	if !slices.Equal(sess.Gateways, []string{"chat", "relay"}) {
		t.Fatalf("mirror kept %v, want chat and relay", sess.Gateways)
	}

	if _, err := st.FollowSessionGateway("alpha", "relay", followAgreements, "", true); err != nil {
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
	found, err := st.FollowSessionGateway("ghost", "chat", followAll, "", false)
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
	if _, err := st.FollowSessionGateway("alpha", "relay", followAll, "", false); err != nil {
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

	if _, err := st.FollowSessionGateway("alpha", "relay", followAll, "S1", false); err != nil {
		t.Fatalf("first follow: %v", err)
	}
	if _, err := st.FollowSessionGateway("alpha", "relay", followAll, "", false); err != nil {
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

	if _, err := st.FollowSessionGateway("alpha", "relay", followAll, "R1", true); err != nil {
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

	if _, err := st.FollowSessionGateway("alpha", "relay", followAll, "", true); err != nil {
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
