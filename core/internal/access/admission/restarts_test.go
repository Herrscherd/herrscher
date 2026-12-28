package admission

import (
	"errors"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/authz"
)

type notebook struct {
	restarts map[string]time.Time
	forgets  time.Time
	failure  error
}

func (n *notebook) LastSelfRestart(session string) (time.Time, bool) {
	at, found := n.restarts[session]
	return at, found
}

func (n *notebook) RecordSelfRestart(session string, at, forgetBefore time.Time) error {
	if n.failure != nil {
		return n.failure
	}
	n.restarts[session], n.forgets = at, forgetBefore
	return nil
}

func TestASessionRestartsTheDaemonOncePerWindow(t *testing.T) {
	now := time.Date(2026, 12, 27, 9, 0, 0, 0, time.UTC)
	kept := &notebook{restarts: make(map[string]time.Time)}
	scene := newWorld(t)
	scene.Restarts = NewRestarts(kept, func() time.Time { return now })
	api := authz.SessionPrincipal("api")
	if grant := scene.mustAdmit(t, api, "daemon restart"); !grant.Restarts {
		t.Error("the grant does not say that the daemon restarts")
	}
	if want := now.Add(-RestartWindow); !kept.forgets.Equal(want) {
		t.Errorf("restarts before %v are forgotten, want %v", kept.forgets, want)
	}
	now = now.Add(RestartWindow - time.Second)
	_, again := scene.as(t, api, "daemon restart")
	if soon, found := errors.AsType[*RestartTooSoonError](again); !isDenied(again) || !found || *soon != (RestartTooSoonError{Session: "api", Ago: RestartWindow - time.Second}) {
		t.Fatalf("a second restart inside the window = %v, want a refusal that tells how long ago the first one was", again)
	}
	scene.mustAdmit(t, authz.SessionPrincipal("worker"), "daemon restart")
	now = now.Add(time.Second)
	scene.mustAdmit(t, api, "daemon restart")
}

func TestARestartThatCannotBeRecordedIsRefused(t *testing.T) {
	kept := &notebook{failure: errors.New("the disk is full")}
	scene := newWorld(t)
	scene.Restarts = NewRestarts(kept, time.Now)
	scene.mustRefuse(t, authz.SessionPrincipal("api"), "daemon restart", kept.failure)
}
