package host

import (
	"context"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type sessionSettingsVerb struct {
	name  string
	extra []string
}

func sessionSettingsVerbs() []sessionSettingsVerb {
	return []sessionSettingsVerb{
		{"lang", []string{"--lang", "fr"}},
		{"rename", []string{"--to", "renamed"}},
		{"set-project", []string{"--project", "lib"}},
		{"set-budget", nil},
		{"set-compact", []string{"--percent", "50"}},
		{"set-account", nil},
		{"set-mode", []string{"--mode", "strict"}},
		{"set-title", []string{"--title", "Refacto"}},
	}
}

func sessionSettingsHub(t *testing.T) *hub {
	t.Helper()
	st := authzState(t, []state.Session{{Name: "revue"}, {Name: "autre"}, {Name: "lead"}}, map[string]string{
		"chat:1":                     "owner",
		"chat:2":                     "operator",
		"chat:3":                     "member",
		"chat:4":                     "viewer",
		authz.SessionPrefix + "lead": "steward",
	})
	return authzHubOver(t, st, productionRegistry(t))
}

func sessionSettingsContext(who string) context.Context {
	if strings.HasPrefix(who, "session:") {
		return authz.WithPrincipal(context.Background(), authz.SessionPrincipal(strings.TrimPrefix(who, "session:")))
	}
	return contracts.WithPrincipal(context.Background(), who)
}

func TestSessionSettingsVerbsAreDecidedByTheirMountedLeaves(t *testing.T) {
	h := sessionSettingsHub(t)
	for _, verb := range sessionSettingsVerbs() {
		selfRefused := verb.name != "set-title"
		for _, tc := range []struct {
			name    string
			who     string
			subject string
			refused bool
		}{
			{"an anonymous caller", "", "revue", true},
			{"a viewer", "chat:4", "revue", true},
			{"a member", "chat:3", "revue", true},
			{"an operator", "chat:2", "revue", false},
			{"an owner", "chat:1", "revue", false},
			{"an agent on its own session", "session:revue", "revue", selfRefused},
			{"an agent on another session", "session:revue", "autre", true},
			{"a steward on its own session", "session:lead", "lead", false},
			{"a steward on another session", "session:lead", "revue", true},
		} {
			args := append([]string{nsSession, verb.name, "--name", tc.subject}, verb.extra...)
			admitted, err := h.door.authorize(sessionSettingsContext(tc.who), args)
			if refused := err != nil; refused != tc.refused {
				t.Errorf("session %s, %s: refused = %v (%v), want %v", verb.name, tc.name, refused, err, tc.refused)
			}
			if caller, isSession := strings.CutPrefix(tc.who, "session:"); isSession && !tc.refused && admitted.Session != caller {
				t.Errorf("session %s, %s: announced to %q, want %q", verb.name, tc.name, admitted.Session, caller)
			}
		}
	}
}
