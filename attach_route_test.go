package main

import (
	"context"
	"testing"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/host"
)

func TestAttachIsTheSessionTail(t *testing.T) {
	ctx := context.Background()
	layout := host.RuntimeLayout{}
	messages := clitext.NewMessages()
	hostMessages := clitext.NewMessages()
	for _, args := range [][]string{{"--bogus"}, {}, {"--name", "  "}} {
		attached := runCommand(ctx, layout, messages, hostMessages, attachVerbName, args)
		watched := runCommand(ctx, layout, messages, hostMessages, verbSession, append([]string{watchVerb}, args...))
		if attached == nil || watched == nil {
			t.Fatalf("attach %v = %v and session watch = %v, want both to refuse these arguments", args, attached, watched)
		}
		if attached.Error() != watched.Error() {
			t.Fatalf("attach %v = %q, want the session watch refusal %q", args, attached, watched)
		}
	}
}
