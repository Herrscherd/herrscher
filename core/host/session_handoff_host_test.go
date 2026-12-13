package host

import (
	"context"
	"errors"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestHandoffForwardsTheChosenHostToTheNewSession(t *testing.T) {
	rec := &handoffRecord{}
	_, err := runHandoff(context.Background(), fakeHandoff(rec, fixedClock(), "alpha"),
		map[string]string{paramName: "alpha", paramTo: "beta", "host": "spare"})
	if err != nil {
		t.Fatal(err)
	}
	if len(rec.created) != 1 || rec.created[0].Get("host") != "spare" {
		t.Fatalf("create args = %v, want the host spare forwarded to beta", rec.created)
	}
}

func TestAgentHandoffWithAHostIsRefused(t *testing.T) {
	rec := &handoffRecord{}
	_, err := runHandoff(withSessionPrincipal(context.Background(), "alpha"), fakeHandoff(rec, fixedClock(), "alpha"),
		map[string]string{paramName: "alpha", paramTo: "beta", "host": "spare"})
	if !errors.Is(err, errHandoffAgentHost) {
		t.Fatalf("agent handoff with a host = %v, want errHandoffAgentHost", err)
	}
	if len(rec.briefed) != 0 || len(rec.created) != 0 {
		t.Fatalf("a refused agent handoff briefed %v and created %v", rec.briefed, rec.created)
	}
}

func TestOperatorHandoffUnknownHostIsRefusedBeforeTheBrief(t *testing.T) {
	st := state.NewState(t.TempDir() + "/s.json")
	rec := &handoffRecord{}
	deps := fakeHandoff(rec, fixedClock(), "alpha")
	deps.checkHost = func(host string) error {
		if _, ok := st.FindHost(host); !ok {
			return unknownHost(st, host, "")
		}
		return nil
	}
	_, err := runHandoff(context.Background(), deps,
		map[string]string{paramName: "alpha", paramTo: "beta", "host": "nowhere"})
	if err == nil {
		t.Fatal("handoff to an unknown host was accepted")
	}
	if len(rec.briefed) != 0 || len(rec.created) != 0 {
		t.Fatalf("an unknown host still briefed %v and created %v", rec.briefed, rec.created)
	}
}

func TestRetryCommandKeepsTheHost(t *testing.T) {
	input := contracts.Input{Args: map[string]string{paramName: "alpha", paramTo: "beta", "host": "spare"}}
	cmd := retryCommand("alpha", input)
	if !strings.Contains(cmd, "--host spare") {
		t.Fatalf("retry command = %q, want --host spare", cmd)
	}
}
