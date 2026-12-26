package sessioncmd

import (
	"context"
	"errors"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/session/home"
	"github.com/Herrscherd/herrscher/core/internal/session/lifecycle"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func addQuietSession(t *testing.T, st *state.State, names ...string) {
	t.Helper()
	if err := st.SetHome(home.Ref{ID: "cat1", Type: "category"}); err != nil {
		t.Fatal(err)
	}
	for _, name := range names {
		if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: name, ChannelID: "42", Type: "text"}, nil); err != nil {
			t.Fatal(err)
		}
	}
}

func TestAProjectionRetireThatOutlastsItsBoundDoesNotBlockTheClose(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h, _, _, _, _, st := newStage(t, "")
		addQuietSession(t, st, "quiet", "other")
		otherUsable := make(chan bool, 1)
		h.retireProjection = func(ctx context.Context, _ string) ([]string, error) {
			go func() {
				_, ok := st.FindSession("other")
				otherUsable <- ok
			}()
			<-ctx.Done()
			return nil, ctx.Err()
		}
		started := time.Now()
		if _, err := h.needs().close(t.Context(), args("name", "quiet")); err != nil {
			t.Fatalf("close err = %v, want the close to succeed when the retirement runs out of time", err)
		}
		if elapsed := time.Since(started); elapsed != lifecycle.ProjectionRetireBound {
			t.Fatalf("close took %v, want it bounded by the retirement's wait", elapsed)
		}
		if _, ok := st.FindSession("quiet"); ok {
			t.Fatal("the closed session is still there")
		}
		if !<-otherUsable {
			t.Fatal("another session was unreadable while the retirement waited")
		}
	})
}

func closedWithProjection(t *testing.T, retire func(context.Context, string) ([]string, error)) string {
	t.Helper()
	h, _, _, _, _, st := newStage(t, "")
	addQuietSession(t, st, "quiet")
	h.retireProjection = retire
	out, err := plain(h.needs().close(t.Context(), args("name", "quiet")))
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestAProjectionRetireReportsTheSetAsideWithoutAPath(t *testing.T) {
	bare := closedWithProjection(t, func(context.Context, string) ([]string, error) { return nil, nil })
	out := closedWithProjection(t, func(context.Context, string) ([]string, error) {
		return []string{".kept/quiet/web-1"}, nil
	})
	note, extends := strings.CutPrefix(out, bare)
	if !extends || strings.Count(note, quoted("quiet")) != 1 {
		t.Fatalf("note = %q after %q, want the session name quoted once", note, bare)
	}
	if strings.Contains(note, ".kept") || strings.Contains(note, "web-1") {
		t.Fatalf("note = %q, want no path in it", note)
	}
}

func TestAFailedProjectionRetireIsLoggedAndTheCloseCarriesNoNote(t *testing.T) {
	bare := closedWithProjection(t, func(context.Context, string) ([]string, error) { return nil, nil })
	if out := closedWithProjection(t, func(context.Context, string) ([]string, error) { return nil, errors.New("lock busy") }); out != bare {
		t.Fatalf("close replied %q, want %q when nothing was set aside", out, bare)
	}
}

func TestARenameRetiresTheOldNamesProjectionAfterTheRename(t *testing.T) {
	h, _, _, _, _, st := newStage(t, "")
	addQuietSession(t, st, "old")
	var retired []string
	var stillNamed bool
	h.retireProjection = func(_ context.Context, session string) ([]string, error) {
		retired = append(retired, session)
		_, stillNamed = st.FindSession(session)
		return []string{".kept/" + session + "/web-1"}, nil
	}
	if _, err := h.needs().rename(context.Background(), args("name", "old", "to", "fresh")); err != nil {
		t.Fatal(err)
	}
	if len(retired) != 1 || retired[0] != "old" {
		t.Fatalf("retired = %v, want the old name's projection", retired)
	}
	if stillNamed {
		t.Fatal("the old name was still a session when its projection was retired")
	}
}
