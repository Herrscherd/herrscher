package host

import (
	"context"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/supervisor"
)

const sessionDecisionBaseline = "testdata/session_access_matrix.tsv"

func sessionLevels() map[string]contracts.Level {
	return map[string]contracts.Level{
		"session create":             contracts.LevelWrite,
		"session watch":              contracts.LevelRead,
		"session follow":             contracts.LevelWrite,
		"session unfollow":           contracts.LevelWrite,
		"session adopt-salon":        contracts.LevelWrite,
		"session set-project":        contracts.LevelWrite,
		"session open-project":       contracts.LevelWrite,
		"session close":              contracts.LevelWrite,
		"session archive":            contracts.LevelWrite,
		"session rename":             contracts.LevelWrite,
		"session resume":             contracts.LevelWrite,
		"session relaunch":           contracts.LevelWrite,
		"session interrupt":          contracts.LevelWrite,
		"session seen":               contracts.LevelWrite,
		"session commit":             contracts.LevelWrite,
		"session revert":             contracts.LevelWrite,
		"session fork":               contracts.LevelWrite,
		"session compact":            contracts.LevelWrite,
		"session lang":               contracts.LevelWrite,
		"session set-title":          contracts.LevelWrite,
		"session seed":               contracts.LevelSend,
		"session send":               contracts.LevelSend,
		"session handoff":            contracts.LevelSend,
		"session delegate":           contracts.LevelSend,
		"session fanout":             contracts.LevelSend,
		"session route":              contracts.LevelSend,
		"session seal":               contracts.LevelSend,
		"session merge":              contracts.LevelSend,
		"session done":               contracts.LevelSend,
		"session relay":              contracts.LevelSend,
		"session push":               contracts.LevelSend,
		"session issue open":         contracts.LevelSend,
		"session issue comment":      contracts.LevelSend,
		"session pr open":            contracts.LevelSend,
		"session pr reply":           contracts.LevelSend,
		"session pr ready":           contracts.LevelSend,
		"session pr resolve":         contracts.LevelSend,
		"session pr comment-line":    contracts.LevelSend,
		"session pr approve":         contracts.LevelSend,
		"session pr request-changes": contracts.LevelSend,
		"session pr review":          contracts.LevelSend,
		"session pr verdict":         contracts.LevelSend,
		"session switch":             contracts.LevelAdmin,
		"session effort":             contracts.LevelAdmin,
		"session set-budget":         contracts.LevelAdmin,
		"session set-mode":           contracts.LevelAdmin,
		"session pick":               contracts.LevelAdmin,
		"session set-compact":        contracts.LevelAdmin,
		"session set-account":        contracts.LevelAdmin,
		"session move":               contracts.LevelAdmin,
		"session rewind":             contracts.LevelAdmin,
		"session undo":               contracts.LevelAdmin,
		"session shell":              contracts.LevelAdmin,
		"session end":                contracts.LevelAdmin,
		"session pr merge":           contracts.LevelAdmin,
		"session comment add":        contracts.LevelSend,
		"session comment reply":      contracts.LevelSend,
		"session comment resolve":    contracts.LevelSend,
		"session pre-review":         contracts.LevelSend,
	}
}

func sessionReads() []string {
	return []string{
		"session list",
		"session who",
		"session log",
		"session backstage",
		"session history",
		"session get-mode",
		"session info",
		"session changes",
		"session files",
		"session commits",
		"session git",
		"session overview",
		"session scrollback",
		"session context",
		"session accounts",
		"session checkpoints",
		"session issue list",
		"session issue show",
		"session pr status",
		"session pr show",
		"session pr checks",
		"session pr reviewers",
		"session pr commits",
		"session pr comments",
		"session pr inbox",
		"session pr file",
		"session comment list",
	}
}

func TestSessionVerbsDeclareTheLevelTheyUse(t *testing.T) {
	reg := sessionVerbRegistry(t)
	levels := sessionLevels()
	reads := sessionReads()
	found := make(map[string]bool)
	leaves := reg.Index().Leaves()
	for index := range leaves {
		declared := leaves[index]
		if declared.Path[0] != nsSession {
			continue
		}
		verb := strings.Join(declared.Path, " ")
		found[verb] = true
		checkSessionDeclaration(t, verb, declared, levels, reads)
	}
	checkSessionTables(t, found, levels, reads)
}

func checkSessionDeclaration(t *testing.T, verb string, declared contracts.Facts, levels map[string]contracts.Level, reads []string) {
	t.Helper()
	if slices.Contains(reads, verb) {
		if declared.Effect != contracts.EffectRead || declared.Resource != "" {
			t.Errorf("%q is a read: it must declare Reads() and no Access", verb)
		}
		return
	}
	want, listed := levels[verb]
	if !listed {
		t.Errorf("%q is not in the level table: declare its level and add it", verb)
		return
	}
	if access := accessOf(declared); access == nil || access.Level != want {
		t.Errorf("%q declares %+v, want level %q", verb, access, want)
	}
}

func checkSessionTables(t *testing.T, found map[string]bool, levels map[string]contracts.Level, reads []string) {
	t.Helper()
	for verb := range levels {
		if !found[verb] {
			t.Errorf("%q is in the level table but not in the registry", verb)
		}
	}
	for _, verb := range reads {
		if !found[verb] {
			t.Errorf("%q is in the read list but not in the registry", verb)
		}
	}
}

func TestSessionDecisionsMatchTheBaseline(t *testing.T) {
	got := sessionDecisions(sessionVerbRegistry(t))
	raw, err := os.ReadFile(sessionDecisionBaseline)
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Split(strings.TrimSpace(string(raw)), "\n")
	slices.Sort(got)
	slices.Sort(want)
	for _, line := range got {
		if !slices.Contains(want, line) {
			t.Errorf("decision changed or added: %s", line)
		}
	}
	for _, line := range want {
		if !slices.Contains(got, line) {
			t.Errorf("decision removed: %s", line)
		}
	}
}

func sessionDecisions(reg *cli.Registry) []string {
	var lines []string
	for _, declared := range reg.Index().Verbs() {
		if declared.Path[0] == nsSession {
			lines = append(lines, sessionRoleDecisions(declared)...)
		}
	}
	return lines
}

func sessionRoleDecisions(declared authz.Verb) []string {
	roles := []authz.Holder{authz.Human(authz.RoleOwner), authz.Human(authz.RoleOperator), authz.Steward(), authz.Human(authz.RoleMember), authz.Human(authz.RoleViewer), authz.Agent()}
	verb := strings.Join(declared.Path, " ")
	lines := make([]string, 0, len(roles))
	for _, role := range roles {
		req := authz.RequestOf(declared)
		req.Principal = sessionDecisionPrincipal(role)
		ok, why := authz.Decide(req, role)
		lines = append(lines, fmt.Sprintf("%s\t%s\t%t\t%d", verb, role, ok, why.Kind))
	}
	return lines
}

func sessionDecisionPrincipal(role authz.Holder) authz.Principal {
	if role == authz.Agent() {
		return authz.SessionPrincipal("lead")
	}
	return authz.Principal{ID: "user:shan"}
}

func sessionVerbRegistry(t *testing.T) *cli.Registry {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	st := state.NewState(t.TempDir() + "/s.json")
	sup := supervisor.NewSupervisor(ctx, "/nonexistent/herrscher", testRuntime(t), nil)
	reg, _, err := buildTestRegistry(ctx, Options{Runtime: testRuntime(t), StatePath: t.TempDir() + "/s.json", DefaultCmd: "banyan", Language: i18n.English}, st, sup, nil, testApprovals(t), newSessionTable(clitext.NewMessages(), nil, nil))
	if err != nil {
		t.Fatal(err)
	}
	return reg
}

func TestSessionCreateNeedsWriteAccessLikeFollow(t *testing.T) {
	reg := sessionVerbRegistry(t)
	if create, follow := levelOfSessionVerb(t, reg, "create"), levelOfSessionVerb(t, reg, "follow"); create != contracts.LevelWrite || create != follow {
		t.Fatalf("session create needs %v, want write access like session follow (%v)", create, follow)
	}
}

func TestFollowAndUnfollowNeedWriteAccessToTheSession(t *testing.T) {
	reg := sessionVerbRegistry(t)
	for _, verb := range []string{"follow", "unfollow"} {
		if level := levelOfSessionVerb(t, reg, verb); level != contracts.LevelWrite {
			t.Fatalf("session %s needs %v, want write access", verb, level)
		}
	}
}

func TestAdoptSalonRefusesAMember(t *testing.T) {
	reg := sessionVerbRegistry(t)
	member := authz.Human(authz.RoleMember)
	req := authz.RequestOf(reg.Index().Verb([]string{nsSession, "adopt-salon"}))
	req.Principal = sessionDecisionPrincipal(member)
	if ok, _ := authz.Decide(req, member); ok {
		t.Fatal("a member may adopt a salon, want refusal like follow")
	}
}

func levelOfSessionVerb(t *testing.T, reg *cli.Registry, verb string) contracts.Level {
	t.Helper()
	return mountedLeaf(t, reg, []string{nsSession, verb}).Effect.Level()
}
