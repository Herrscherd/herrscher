//go:build !windows

package host

import (
	"context"
	"errors"
	"io"
	"path/filepath"
	"slices"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/operatorpost"
)

func TestAStartWithdrawsTheSignInNoticeAKilledRunLeftAndSaysItsWaitWasAbandoned(t *testing.T) {
	statePath := writeCurrentState(t)
	dir := filepath.Dir(statePath)
	notePosts(t, dir, operatorpost.Record{Gateway: "chat", Conversation: "room", Message: "m-1", Token: "t-left", Abandon: turnInterrupted("wait-1")})
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	gateway := &operatorGateway{}
	layout := isolatedRuntimeDir(t)
	ended := make(chan error, 1)

	go func() {
		ended <- RunHub(ctx, clitext.NewMessages(), []Deps{{Gateway: gateway}}, nil, Options{StatePath: statePath, Runtime: layout, Warnings: io.Discard})
	}()
	awaitSignal(t, pollEvery(t, 5*time.Millisecond), "the start to settle the notice", func() bool { return len(notedPosts(t, dir)) == 0 })
	stop()

	if err := <-ended; !errors.Is(err, context.Canceled) {
		t.Fatalf("RunHub = %v, want it stopped", err)
	}
	private, withdrawn := gateway.operatorPosts()
	if !slices.Equal(withdrawn, []contracts.MessageID{"m-1"}) {
		t.Fatalf("withdrawn = %v, want the notice the killed run left", withdrawn)
	}
	if !slices.Equal(private, []string{"chat: " + abandonedWaitKey()}) {
		t.Fatalf("operator posts = %q, want the abandoned wait said once", private)
	}
}
