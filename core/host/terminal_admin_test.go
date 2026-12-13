package host

import (
	"context"
	"strings"
	"testing"
)

func TestTerminalChannelAdminCreatesUniqueTerminalChannels(t *testing.T) {
	admin := newTerminalChannelAdmin()
	first, err := admin.CreateUnder(context.Background(), "parent", "Ma Session!")
	if err != nil {
		t.Fatal(err)
	}
	second, err := admin.ForumPost(context.Background(), "parent", "Ma Session!", "")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(first, "terminal/ma-session-") || first == second {
		t.Fatalf("channels %q and %q, want distinct terminal/ ids", first, second)
	}
}
