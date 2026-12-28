package host

import (
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge/sessionforgetest"
	"github.com/Herrscherd/herrscher/core/internal/sessiongit"
	"github.com/Herrscherd/herrscher/core/internal/sessiongit/sessiongittest"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/worktreerules"
)

type heldCheckouts struct {
	session sessiongit.Session
	asked   chan struct{}
	release chan struct{}
}

func (c heldCheckouts) Session(string) (sessiongit.Session, bool) {
	select {
	case c.asked <- struct{}{}:
	default:
		<-c.release
	}
	return c.session, true
}

func turnEndHub(t *testing.T, dir string, adjustments ...func(*hubNeeds)) *hub {
	t.Helper()
	st := sessionforgetest.StateWith(t, &state.Session{Dir: dir, Project: "app"})
	update := worktreerules.Update{Push: new(worktreerules.PushTurnEnd)}
	if err := st.SetProjectWorktreeRules("app", update, authz.PersonActor(authz.LocalPersonID), time.Now()); err != nil {
		t.Fatal(err)
	}
	return testHub(t, adjusted(hubNeeds{store: st}, adjustments))
}

func TestATurnEndPushFollowsTheRulesOfTheProject(t *testing.T) {
	work, bare := sessiongittest.Pushed(t)
	h := turnEndHub(t, work)
	sessiongittest.StartWip(t, work)

	h.records.turnPushes.AtTurnEnd("alpha")
	<-h.records.turnPushes.Stop()

	if sessiongittest.BranchHead(t, bare, "wip") == "" {
		t.Fatal("the rule of the project did not push the branch of the turn")
	}
}

func TestAClosingSessionGetsNoTurnEndPush(t *testing.T) {
	work, bare := sessiongittest.Pushed(t)
	h := turnEndHub(t, work)
	sessiongittest.StartWip(t, work)

	settle := h.presence.BeginClose("alpha")
	h.records.turnPushes.AtTurnEnd("alpha")
	<-h.records.turnPushes.Stop()
	settle(nil)

	if sessiongittest.BranchHead(t, bare, "wip") != "" {
		t.Fatal("a session being closed was pushed at turn end")
	}
}

func TestACloseWaitsForTheRunningTurnEndPush(t *testing.T) {
	work, _ := sessiongittest.Pushed(t)
	held := heldCheckouts{asked: make(chan struct{}, 1), release: make(chan struct{})}
	h := turnEndHub(t, work, func(needs *hubNeeds) {
		held.session, _ = sessionCheckouts{store: needs.store}.Session("alpha")
		needs.turnPushes = sessiongit.NewTurnPushes(held, sessionRemoteLimit, discardLogger())
	})
	h.records.turnPushes.AtTurnEnd("alpha")
	begun := make(chan func(error))
	go func() { begun <- h.presence.BeginClose("alpha") }()

	select {
	case <-begun:
		t.Fatal("the close began while a push was running")
	case <-time.After(50 * time.Millisecond):
	}
	close(held.release)
	settle := <-begun
	settle(nil)
}
