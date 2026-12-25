//go:build unix

package host

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/operatorpost"
)

func TestAStartWithdrawsTheSignInNoticeAKilledRunLeftAndSaysItsWaitWasAbandoned(t *testing.T) {
	statePath := writeCurrentState(t)
	dir := filepath.Dir(statePath)
	notePosts(t, dir, operatorpost.Record{Gateway: "chat", Conversation: "room", Message: "m-1", Token: "t-left", Abandon: turnInterrupted("wait-1")})
	ctx, stop := context.WithTimeout(t.Context(), awaitLimit)
	defer stop()
	gateway := &operatorGateway{beforeWithdraw: stop}

	err := RunHub(ctx, clitext.NewMessages(), nil, []contracts.Gateway{gateway}, Options{StatePath: statePath, Runtime: isolatedRuntimeDir(t)})

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("RunHub = %v, want it stopped by the withdrawal of the notice", err)
	}
	private, withdrawn := gateway.operatorPosts()
	if !slices.Equal(withdrawn, []contracts.MessageID{"m-1"}) {
		t.Fatalf("withdrawn = %v, want the notice the killed run left", withdrawn)
	}
	if !slices.Equal(private, []string{"chat: " + abandonedWaitKey()}) {
		t.Fatalf("operator posts = %q, want the abandoned wait said once", private)
	}
	if left := notedPosts(t, dir); len(left) != 0 {
		t.Fatalf("ledger = %+v, want nothing left after the start", left)
	}
}
