package host

import (
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/clitext"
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

func turnEndHub(t *testing.T, dir string) *hub {
	t.Helper()
	st := sessionforgetest.StateWith(t, &state.Session{Dir: dir, Project: "app"})
	update := worktreerules.Update{Push: new(worktreerules.PushTurnEnd)}
	if err := st.SetProjectWorktreeRules("app", update, authz.PersonActor(authz.LocalPersonID), time.Now()); err != nil {
		t.Fatal(err)
	}
	return &hub{st: st, messages: clitext.NewMessages(), turnPushes: sessiongit.NewTurnPushes(sessionCheckouts{store: st}, sessionRemoteLimit, discardLogger())}
}

func TestATurnEndPushFollowsTheRulesOfTheProject(t *testing.T) {
	work, bare := sessiongittest.Pushed(t)
	h := turnEndHub(t, work)
	sessiongittest.StartWip(t, work)

	h.turnPushes.AtTurnEnd("alpha")
	<-h.turnPushes.Stop()

	if sessiongittest.BranchHead(t, bare, "wip") == "" {
		t.Fatal("the rule of the project did not push the branch of the turn")
	}
}

func TestAClosingSessionGetsNoTurnEndPush(t *testing.T) {
	work, bare := sessiongittest.Pushed(t)
	h := turnEndHub(t, work)
	sessiongittest.StartWip(t, work)

	settle := h.BeginClose("alpha")
	h.turnPushes.AtTurnEnd("alpha")
	<-h.turnPushes.Stop()
	settle(nil)

	if sessiongittest.BranchHead(t, bare, "wip") != "" {
		t.Fatal("a session being closed was pushed at turn end")
	}
}

func TestACloseWaitsForTheRunningTurnEndPush(t *testing.T) {
	work, _ := sessiongittest.Pushed(t)
	h := turnEndHub(t, work)
	session, _ := sessionCheckouts{store: h.st}.Session("alpha")
	held := heldCheckouts{session: session, asked: make(chan struct{}, 1), release: make(chan struct{})}
	h.turnPushes = sessiongit.NewTurnPushes(held, sessionRemoteLimit, discardLogger())
	h.turnPushes.AtTurnEnd("alpha")
	begun := make(chan func(error))
	go func() { begun <- h.BeginClose("alpha") }()

	select {
	case <-begun:
		t.Fatal("the close began while a push was running")
	case <-time.After(50 * time.Millisecond):
	}
	close(held.release)
	settle := <-begun
	settle(nil)
}
