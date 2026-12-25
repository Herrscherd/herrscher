package host

import (
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/session/backlog"
)

func inputFrame(text string) backlog.Item {
	return backlog.Item{Event: contracts.Event{T: eventwire.EventInput, Who: "leo", Text: text}}
}

func mustPush(t *testing.T, waiting *backlog.Backlog, item backlog.Item) {
	t.Helper()
	if err := waiting.Submit(t.Context(), item); err != nil {
		t.Fatalf("push on a queue with room: %v", err)
	}
}

func mustTake(t *testing.T, waiting *backlog.Backlog) backlog.Item {
	t.Helper()
	got, ok := waiting.Next()
	if !ok {
		t.Fatal("take found the queue empty")
	}
	return got
}
