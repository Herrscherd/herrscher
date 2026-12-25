package manager

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func addQuietSession(t *testing.T, st *state.State, names ...string) {
	t.Helper()
	if err := st.SetHome(state.HomeRef{ID: "cat1", Type: "category"}); err != nil {
		t.Fatal(err)
	}
	for _, name := range names {
		if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: name, ChannelID: "42", Type: "text"}, nil); err != nil {
			t.Fatal(err)
		}
	}
}

func TestAProjectionRetireThatOutlastsItsBoundDoesNotBlockTheClose(t *testing.T) {
	defer func(bound time.Duration) { projectionRetireBound = bound }(projectionRetireBound)
	projectionRetireBound = 50 * time.Millisecond
	h, _, _, _, _, st := newTestHandler(t, "")
	addQuietSession(t, st, "quiet", "other")
	otherUsable := make(chan bool, 1)
	h.SetProjectionRetire(func(ctx context.Context, session string) ([]string, error) {
		go func() {
			_, ok := st.FindSession("other")
			otherUsable <- ok
		}()
		<-ctx.Done()
		return nil, ctx.Err()
	})
	started := time.Now()
	if _, err := h.sessionCloseRun(context.Background(), args("name", "quiet")); err != nil {
		t.Fatalf("close err = %v, want the close to succeed when the retirement runs out of time", err)
	}
	if elapsed := time.Since(started); elapsed > 2*time.Second {
		t.Fatalf("close took %v, want it bounded by the retirement's wait", elapsed)
	}
	if _, ok := st.FindSession("quiet"); ok {
		t.Fatal("the closed session is still there")
	}
	select {
	case ok := <-otherUsable:
		if !ok {
			t.Fatal("another session was unreadable while the retirement waited")
		}
	case <-time.After(time.Second):
		t.Fatal("the state blocked while the retirement waited")
	}
}

func TestAProjectionRetireReportsTheSetAsideWithoutAPath(t *testing.T) {
	h, _, _, _, _, _ := newTestHandler(t, "")
	h.SetProjectionRetire(func(context.Context, string) ([]string, error) {
		return []string{".kept/quiet/web-1"}, nil
	})
	note := h.retireProjectionOf(context.Background(), "quiet")
	if strings.Count(note, quoted("quiet")) != 1 {
		t.Fatalf("note = %q, want the session name quoted once", note)
	}
	if strings.Contains(note, ".kept") || strings.Contains(note, "web-1") {
		t.Fatalf("note = %q, want no path in it", note)
	}
}

func TestAFailedProjectionRetireIsLoggedAndTheCloseCarriesNoNote(t *testing.T) {
	h, _, _, _, _, _ := newTestHandler(t, "")
	h.SetProjectionRetire(func(context.Context, string) ([]string, error) {
		return nil, errors.New("lock busy")
	})
	if note := h.retireProjectionOf(context.Background(), "quiet"); note != "" {
		t.Fatalf("note = %q, want none when nothing was set aside", note)
	}
}

func TestARenameRetiresTheOldNamesProjectionAfterTheRename(t *testing.T) {
	h, _, _, _, _, st := newTestHandler(t, "")
	addQuietSession(t, st, "old")
	var retired []string
	var stillNamed bool
	h.SetProjectionRetire(func(_ context.Context, session string) ([]string, error) {
		retired = append(retired, session)
		_, stillNamed = st.FindSession(session)
		return []string{".kept/" + session + "/web-1"}, nil
	})
	if _, err := h.sessionRenameRun(context.Background(), args("name", "old", "to", "fresh")); err != nil {
		t.Fatal(err)
	}
	if len(retired) != 1 || retired[0] != "old" {
		t.Fatalf("retired = %v, want the old name's projection", retired)
	}
	if stillNamed {
		t.Fatal("the old name was still a session when its projection was retired")
	}
}
