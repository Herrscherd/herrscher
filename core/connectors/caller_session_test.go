package connectors

import (
	"testing"

	"github.com/Herrscherd/herrscher/core/connectors/connectorstest"
)

func TestTheSessionThatCallsAnOperationReachesThePlugin(t *testing.T) {
	fake, service := fakeService(t,
		Instance{Name: "sender", Kind: connectorstest.KindLinked, Agents: map[string]Access{"karamon": AccessSend}},
	)
	caller := Caller{Session: "s1", Incarnation: "inc_s1", Agent: "karamon"}
	if _, err := service.Run(t.Context(), caller, Request{Operation: "send", Target: "sender"}); err != nil {
		t.Fatalf("send: %v", err)
	}
	calls := fake.Calls()
	if len(calls) != 1 || calls[0].Caller != "s1" {
		t.Fatalf("the plugin received %+v, want one call whose caller is s1", calls)
	}
}
