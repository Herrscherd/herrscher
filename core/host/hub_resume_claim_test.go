package host

import (
	"errors"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/session/lifecycle"
	"github.com/Herrscherd/herrscher/core/internal/session/turn"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/supervisor"
	"github.com/Herrscherd/herrscher/core/internal/worktree"
)

func archivedReservedHub(t *testing.T, startErr error) (*hub, *state.State, string, string, *atomic.Int32) {
	t.Helper()
	name := "resume-claim-" + turn.NewID()
	path := filepath.Join(t.TempDir(), ".herrscher-sessions", name, "tree")
	if err := os.MkdirAll(path, 0o750); err != nil {
		t.Fatal(err)
	}
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: name, ChannelID: "c1", Worktree: path, Dir: path, Archived: true}, nil); err != nil {
		t.Fatal(err)
	}
	var starts atomic.Int32
	var reserver worktree.Worktreer
	bridges := &stubBridges{start: func(supervisor.Session, time.Duration) error {
		starts.Add(1)
		return startErr
	}}
	h := newHub(st, bridges, nil, t.TempDir(), nil, nil, testApprovals(t), newSessionTable(clitext.NewMessages(), nil, nil), config.PluginWritesAllow,
		withResumeClaims(func(sess lifecycle.Session) (func(), error) {
			claim, err := reserver.Claim(sess.Folder)
			return claim.Release, err
		}))
	h.runtime = isolatedRuntimeDir(t)
	t.Cleanup(h.presence.StopLive)
	return h, st, name, path, &starts
}

func assertFolderNotReserved(t *testing.T, path string) {
	t.Helper()
	var reserver worktree.Worktreer
	claim, err := reserver.Claim(path)
	if err != nil {
		t.Fatalf("the folder stayed reserved after the resume: %v", err)
	}
	claim.Release()
}

func TestResumeRefusesAnArchivedSessionWhoseFolderIsReservedElsewhere(t *testing.T) {
	h, st, name, path, starts := archivedReservedHub(t, nil)
	var other worktree.Worktreer
	held, err := other.Claim(path)
	if err != nil {
		t.Fatal(err)
	}
	defer held.Release()

	if err := h.Resume(name); !errors.Is(err, worktree.ErrClaimed) {
		t.Fatalf("Resume = %v, want worktree.ErrClaimed while another process holds the folder", err)
	}
	if sess, _ := st.FindSession(name); !sess.Archived {
		t.Fatal("a refused resume must leave the session archived")
	}
	if starts.Load() != 0 || isServed(t, h, name) {
		t.Fatalf("a refused resume started a bridge %d time(s)", starts.Load())
	}
}

func TestResumeGivesTheFolderClaimBackAfterAStartedResume(t *testing.T) {
	h, _, name, path, _ := archivedReservedHub(t, nil)

	if err := h.Resume(name); err != nil {
		t.Fatalf("Resume = %v, want the session resumed", err)
	}
	assertFolderNotReserved(t, path)
}

func TestResumeGivesTheFolderClaimBackAfterARefusedStart(t *testing.T) {
	h, _, name, path, _ := archivedReservedHub(t, supervisor.ErrStillStopping)

	if err := h.Resume(name); !errors.Is(err, supervisor.ErrStillStopping) {
		t.Fatalf("Resume = %v, want ErrStillStopping", err)
	}
	assertFolderNotReserved(t, path)
}
