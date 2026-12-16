package host

import (
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/connlog"
)

const (
	truncationTestBusy     = "testbackend:busy"
	truncationTestEmpty    = "testbackend:empty"
	truncationTestWithCall = "testbackend:withcall"
)

func TestConnectionWithoutCallsIsNotMarkedTruncatedAfterTheGlobalCap(t *testing.T) {
	journal, err := connlog.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for range connectionLogMaximum {
		if _, err = journal.Append(truncationTestBusy, map[string]string{"verb": "call"}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err = journal.Append(truncationTestWithCall, map[string]string{"verb": "call"}); err != nil {
		t.Fatal(err)
	}
	relay := &relayHub{}
	relay.attach(nil, journal)

	groups, err := readConnectionLogGroups(relay, []string{truncationTestBusy, truncationTestEmpty, truncationTestWithCall}, connectionLogMaximum)
	if err != nil {
		t.Fatal(err)
	}
	if len(groups) != 3 {
		t.Fatalf("groups = %+v, want one group per connection", groups)
	}
	if groups[0].Truncated || len(groups[0].Calls) != connectionLogMaximum {
		t.Fatalf("the busy connection = %+v, want its calls and no truncation", groups[0])
	}
	if groups[1].Truncated {
		t.Fatalf("a connection without any call after the cap = %+v, want it not truncated", groups[1])
	}
	if !groups[2].Truncated || len(groups[2].Calls) != 0 {
		t.Fatalf("a connection with a call after the cap = %+v, want it truncated with no calls", groups[2])
	}
}
