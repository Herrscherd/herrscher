package manager

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/session/workplace"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestClosingASessionWhoseFolderAnotherSessionRecordsIsRefusedEvenForced(t *testing.T) {
	h, wt, repo := homedRenamedHandler(t)
	if _, err := h.sessionCreateRun(localCtx(), args("name", "alpha")); err != nil {
		t.Fatalf("create alpha: %v", err)
	}
	folder := wt.ScratchPath(repo, "alpha")
	work := filepath.Join(folder, "work.txt")
	if err := os.WriteFile(work, []byte("beta works here"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := h.st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "beta", ChannelID: "c-beta", Worktree: folder + string(filepath.Separator), Dir: folder}, nil); err != nil {
		t.Fatal(err)
	}

	_, err := h.sessionCloseRun(context.Background(), args("name", "alpha", "force", "true"))
	if !errors.Is(err, workplace.ErrShared) {
		t.Fatalf("forced close of alpha = %v, want %v", err, workplace.ErrShared)
	}
	for _, recorded := range []string{folder, folder + string(filepath.Separator)} {
		if !strings.Contains(err.Error(), strconv.Quote(recorded)) {
			t.Errorf("refusal %q does not name the recorded folder %q", err, recorded)
		}
	}
	if _, statErr := os.Stat(work); statErr != nil {
		t.Fatalf("the refused close removed the folder beta works in: %v", statErr)
	}
	if _, found := h.st.FindSession("alpha"); !found {
		t.Fatal("the refused close dropped alpha from the state")
	}
}
