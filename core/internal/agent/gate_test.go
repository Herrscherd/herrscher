package agent

import (
	"bytes"
	"errors"
	"log/slog"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/authz"
)

type gateProfiles map[string]Agent

func (p gateProfiles) Get(name string) (Agent, bool) {
	current, found := p[name]
	return current, found
}

func TestGateWarnsAndClosesAnUnreadableVisibilityToTheLocalPerson(t *testing.T) {
	var logged bytes.Buffer
	gate := Gate{
		Profiles: gateProfiles{"scripter": {Name: "scripter", Visibility: VisibilityEveryone(), VisibilityErr: errors.New("unreadable")}},
		Log:      slog.New(slog.NewTextHandler(&logged, nil)),
	}
	if err := gate.Require("alice", "scripter"); err == nil {
		t.Fatal("an unreadable visibility admitted another person")
	}
	if !strings.Contains(logged.String(), "agent visibility unreadable") {
		t.Fatalf("no warning for an unreadable visibility: %q", logged.String())
	}
	if err := gate.Require(authz.LocalPersonID, "scripter"); err != nil {
		t.Fatalf("the local person refused on an unreadable visibility: %v", err)
	}
}

func TestGateLetsAnAbsentOrUnnamedAgentThrough(t *testing.T) {
	gate := Gate{Profiles: make(gateProfiles)}
	if err := gate.Require("alice", ""); err != nil {
		t.Fatalf("an empty name refused: %v", err)
	}
	if err := gate.Require("alice", "nobody"); err != nil {
		t.Fatalf("an agent that does not exist refused by the gate: %v", err)
	}
}
