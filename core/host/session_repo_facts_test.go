package host

import (
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

type sessionRepoFacts struct {
	words      []string
	role       contracts.Role
	sessions   contracts.SessionAccess
	effect     contracts.Effect
	resource   contracts.Resource
	reachAll   bool
	bound      time.Duration
	sessionArg string
}

func sessionRepoLeaves() []sessionRepoFacts {
	return []sessionRepoFacts{
		{[]string{"session", "git"}, contracts.RoleOperator, contracts.SessionAsks, contracts.EffectRead, "", true, time.Minute, "name"},
		{[]string{"session", "commit"}, contracts.RoleOperator, contracts.SessionAsks, contracts.EffectWrite, sessionResource, true, sessionGitLimit, "name"},
		{[]string{"session", "commits"}, contracts.RoleMember, contracts.SessionAsks, contracts.EffectRead, "", true, time.Minute, "name"},
		{[]string{"session", "changes"}, contracts.RoleMember, contracts.SessionAsks, contracts.EffectRead, "", true, time.Minute, "name"},
		{[]string{"session", "push"}, contracts.RoleOperator, contracts.SessionAsks, contracts.EffectSend, sessionResource, true, sessionRemoteLimit, "name"},
		{[]string{"session", "revert"}, contracts.RoleOperator, contracts.SessionAsks, contracts.EffectWrite, sessionResource, true, time.Minute, "name"},
		{[]string{"session", "checkpoints"}, contracts.RoleViewer, contracts.SessionReads, contracts.EffectRead, "", false, time.Minute, "name"},
		{[]string{"session", "undo"}, contracts.RoleOperator, contracts.SessionAsks, contracts.EffectAdmin, sessionResource, false, time.Minute, "name"},
		{[]string{"session", "rewind"}, contracts.RoleOperator, contracts.SessionAsks, contracts.EffectAdmin, sessionResource, false, sessionGitLimit, "name"},
		{[]string{"session", "fork"}, contracts.RoleOperator, contracts.SessionAsks, contracts.EffectWrite, sessionResource, false, sessionSpawnLimit, "name"},
	}
}

func TestSessionRepoLeafFacts(t *testing.T) {
	reg := productionRegistry(t)
	for _, want := range sessionRepoLeaves() {
		t.Run(strings.Join(want.words, " "), func(t *testing.T) {
			facts, ok := reg.Index().Mounted(want.words)
			if !ok {
				t.Fatalf("%v is not mounted", want.words)
			}
			checkSessionRepoAccess(t, facts, want)
			checkSessionRepoSurface(t, facts, want)
			checkSessionRepoUnset(t, facts)
		})
	}
}

func checkSessionRepoAccess(t *testing.T, facts contracts.Facts, want sessionRepoFacts) {
	t.Helper()
	if facts.Role != want.role {
		t.Errorf("role = %v, want %v", facts.Role, want.role)
	}
	if facts.Sessions != want.sessions {
		t.Errorf("sessions = %v, want %v", facts.Sessions, want.sessions)
	}
	if facts.Stewards != contracts.SessionAll {
		t.Errorf("stewards = %v, want %v", facts.Stewards, contracts.SessionAll)
	}
	if facts.Effect != want.effect {
		t.Errorf("effect = %v, want %v", facts.Effect, want.effect)
	}
	if facts.Resource != want.resource {
		t.Errorf("resource = %q, want %q", facts.Resource, want.resource)
	}
}

func checkSessionRepoSurface(t *testing.T, facts contracts.Facts, want sessionRepoFacts) {
	t.Helper()
	if facts.Reach.All() != want.reachAll {
		t.Errorf("reach all = %v, want %v", facts.Reach.All(), want.reachAll)
	}
	if facts.Bound != want.bound {
		t.Errorf("bound = %v, want %v", facts.Bound, want.bound)
	}
	if facts.SessionParam != want.sessionArg {
		t.Errorf("session param = %q, want %q", facts.SessionParam, want.sessionArg)
	}
}

func checkSessionRepoUnset(t *testing.T, facts contracts.Facts) {
	t.Helper()
	if !facts.Announced {
		t.Errorf("announced = false, want true")
	}
	if facts.Self || facts.Plugins || facts.StateLocked {
		t.Errorf("self, plugins or state locked set: self=%v plugins=%v state locked=%v", facts.Self, facts.Plugins, facts.StateLocked)
	}
	if facts.Daemon != contracts.DaemonIfRunning {
		t.Errorf("daemon = %v, want %v", facts.Daemon, contracts.DaemonIfRunning)
	}
}
