package mcpweight

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestSendBlockedByADeafServerReportsTheDeadlineAsTimeout(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	session, err := start(ctx, fakeServer(fakeModeDeaf), t.TempDir(), settings{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if stopErr := session.stop(); stopErr != nil {
			t.Errorf("stop after the deadline: %v", stopErr)
		}
	})
	err = session.send(ctx, request{JSONRPC: rpcVersion, Method: "payload", Params: strings.Repeat("a", 4<<20)})
	if got := causeOf(err); got != CauseTimeout {
		t.Fatalf("send() cause = %q (%v), want timeout, not a dead server", got, err)
	}
}
