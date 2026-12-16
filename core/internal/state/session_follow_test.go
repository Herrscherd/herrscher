package state

import (
	"maps"
	"slices"
	"testing"
)

func TestFollowSessionGatewayMirrorsThenTransfers(t *testing.T) {
	st := newTestState(t)
	st.Sessions = append(st.Sessions, Session{Name: "alpha", Gateways: []string{"telegram"}})

	if _, err := st.FollowSessionGateway("alpha", "discord", followAll, false); err != nil {
		t.Fatalf("mirror: %v", err)
	}
	sess, _ := st.FindSession("alpha")
	if !slices.Equal(sess.Gateways, []string{"telegram", "discord"}) {
		t.Fatalf("mirror kept %v, want telegram and discord", sess.Gateways)
	}

	if _, err := st.FollowSessionGateway("alpha", "discord", followAgreements, true); err != nil {
		t.Fatalf("transfer: %v", err)
	}
	sess, _ = st.FindSession("alpha")
	if !slices.Equal(sess.Gateways, []string{"discord"}) || sess.NotifyLevels["discord"] != followAgreements {
		t.Fatalf("transfer left gateways %v and levels %v", sess.Gateways, sess.NotifyLevels)
	}
}

func TestUnfollowSessionGatewayReleasesOnlyThatKind(t *testing.T) {
	st := newTestState(t)
	st.Sessions = append(st.Sessions, Session{Name: "alpha", Gateways: []string{"telegram", "discord"}, NotifyLevels: map[string]string{"telegram": followAgreements}})

	released, err := st.UnfollowSessionGateway("alpha", "telegram")
	if err != nil || !released {
		t.Fatalf("unfollow telegram: released=%v err=%v", released, err)
	}
	sess, _ := st.FindSession("alpha")
	if !slices.Equal(sess.Gateways, []string{"discord"}) || len(sess.NotifyLevels) != 0 {
		t.Fatalf("unfollow left gateways %v and levels %v", sess.Gateways, sess.NotifyLevels)
	}
	again, err := st.UnfollowSessionGateway("alpha", "telegram")
	if err != nil || again {
		t.Fatalf("unfollow of an unbound gateway: released=%v err=%v", again, err)
	}
}

func TestFollowSessionGatewayMissingSessionChangesNothing(t *testing.T) {
	st := newTestState(t)
	found, err := st.FollowSessionGateway("ghost", "telegram", followAll, false)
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
	st.Sessions = append(st.Sessions, Session{Name: "alpha", Gateways: []string{"telegram"}, NotifyLevels: map[string]string{"telegram": followAgreements}})

	before, _ := st.FindSession("alpha")
	if _, err := st.FollowSessionGateway("alpha", "discord", followAll, false); err != nil {
		t.Fatalf("mirror: %v", err)
	}
	if _, err := st.UnfollowSessionGateway("alpha", "telegram"); err != nil {
		t.Fatalf("unfollow: %v", err)
	}
	if !maps.Equal(before.NotifyLevels, map[string]string{"telegram": followAgreements}) || !slices.Equal(before.Gateways, []string{"telegram"}) {
		t.Fatalf("a session read earlier changed to gateways %v and levels %v", before.Gateways, before.NotifyLevels)
	}
}
