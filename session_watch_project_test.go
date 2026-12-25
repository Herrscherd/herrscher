package main

import (
	"bytes"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/daemonlink"
	"github.com/Herrscherd/herrscher/core/eventwire"
)

func TestAProjectEventWithoutANoticeRendersNothingInTheWatch(t *testing.T) {
	var out bytes.Buffer
	view := newWatchView(&out, clitext.NewMessages(), i18n.English, false)
	event := daemonlink.Event{Event: contracts.Event{T: eventwire.EventProject, Project: "herrscher"}}
	if err := view.show(&event); err != nil {
		t.Fatalf("show returned %v, want nil", err)
	}
	if out.Len() != 0 {
		t.Fatalf("watch printed %q for a project event without a notice, want nothing", out.String())
	}
}
