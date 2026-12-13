package host

import (
	"context"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func TestHandoffForwardsTheChosenHostToTheNewSession(t *testing.T) {
	rec := &handoffRecord{}
	_, err := runHandoff(withSessionPrincipal(context.Background(), "alpha"), fakeHandoff(rec, fixedClock(), "alpha"),
		map[string]string{paramName: "alpha", paramTo: "beta", "host": "spare"})
	if err != nil {
		t.Fatal(err)
	}
	if len(rec.created) != 1 || rec.created[0].Get("host") != "spare" {
		t.Fatalf("create args = %v, want the host spare forwarded to beta", rec.created)
	}
}

func TestRetryCommandKeepsTheHostAndParses(t *testing.T) {
	input := contracts.Input{Args: map[string]string{paramName: "alpha", paramTo: "beta", "host": "spare"}}
	cmd := retryCommand("alpha", input)
	if !strings.Contains(cmd, "--host spare") {
		t.Fatalf("retry command = %q, want --host spare", cmd)
	}
}
