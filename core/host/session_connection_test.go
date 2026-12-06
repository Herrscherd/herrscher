package host

import (
	"errors"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestASessionBoundToTheDefaultConnectionKeepsItUntilItCloses(t *testing.T) {
	st := connectionTestState(t)
	if err := addTestConnection(t, st, map[string]string{connRefParam: "claude:max-1", connDefaultParam: "true"}); err != nil {
		t.Fatal(err)
	}
	if err := st.AddSession(state.Session{Name: "revue", Vendor: "claude"}); err != nil {
		t.Fatal(err)
	}
	sess, _ := st.FindSession("revue")
	bound, err := bindSessionConnection(st, sess, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if bound.Connection != "claude:max-1" {
		t.Fatalf("session connection = %q, want the default claude:max-1", bound.Connection)
	}
	_, err = removeConnection(clitext.NewMessages(), i18n.English, st, newHostMessages(), connectionInput(map[string]string{connRefParam: "claude:max-1"}))
	if !errors.Is(err, state.ErrConnectionInUse) {
		t.Fatalf("removal while the session runs gave %v, want ErrConnectionInUse", err)
	}
}

func TestResolvingASessionTouchesItsConnectionAtMostOncePerMinute(t *testing.T) {
	st := connectionTestState(t)
	if err := addTestConnection(t, st, map[string]string{connRefParam: "claude:max-1", connDefaultParam: "true"}); err != nil {
		t.Fatal(err)
	}
	if err := st.AddSession(state.Session{Name: "revue", Vendor: "claude"}); err != nil {
		t.Fatal(err)
	}
	sess, _ := st.FindSession("revue")
	first := time.Date(2026, 12, 6, 9, 0, 0, 0, time.UTC)
	if _, err := bindSessionConnection(st, sess, first); err != nil {
		t.Fatal(err)
	}
	if _, err := bindSessionConnection(st, sess, first.Add(20*time.Second)); err != nil {
		t.Fatal(err)
	}
	got, _ := st.FindConnection("claude:max-1")
	if got.LastUsed == nil || !got.LastUsed.Equal(first) {
		t.Fatalf("lastUsed = %v, want %v: a second resolution within the minute must not write", got.LastUsed, first)
	}
	if _, err := bindSessionConnection(st, sess, first.Add(90*time.Second)); err != nil {
		t.Fatal(err)
	}
	got, _ = st.FindConnection("claude:max-1")
	if !got.LastUsed.Equal(first.Add(90 * time.Second)) {
		t.Fatalf("lastUsed = %v, want the resolution after a minute", got.LastUsed)
	}
}

func TestASessionWithNoDefaultOfItsTypeRunsWithoutAConnection(t *testing.T) {
	st := connectionTestState(t)
	if err := st.AddSession(state.Session{Name: "revue", Vendor: "codex"}); err != nil {
		t.Fatal(err)
	}
	sess, _ := st.FindSession("revue")
	bound, err := bindSessionConnection(st, sess, time.Now())
	if err != nil || bound.Connection != "" {
		t.Fatalf("bound = %q, %v; want no connection and no error", bound.Connection, err)
	}
}
