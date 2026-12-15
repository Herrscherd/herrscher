package host

import (
	"context"
	"fmt"
	"io"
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

var sessionLevels = map[string]contracts.Level{
	"session create":             contracts.LevelWrite,
	"session set-project":        contracts.LevelWrite,
	"session close":              contracts.LevelWrite,
	"session archive":            contracts.LevelWrite,
	"session rename":             contracts.LevelWrite,
	"session resume":             contracts.LevelWrite,
	"session interrupt":          contracts.LevelWrite,
	"session seen":               contracts.LevelWrite,
	"session commit":             contracts.LevelWrite,
	"session revert":             contracts.LevelWrite,
	"session fork":               contracts.LevelWrite,
	"session compact":            contracts.LevelWrite,
	"session lang":               contracts.LevelWrite,
	"session seed":               contracts.LevelSend,
	"session send":               contracts.LevelSend,
	"session handoff":            contracts.LevelSend,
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
	"session switch":             contracts.LevelAdmin,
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
}

var sessionReads = []string{
	"session list",
	"session who",
	"session log",
	"session history",
	"session get-mode",
	"session info",
	"session changes",
	"session git",
	"session overview",
	"session scrollback",
	"session watch",
	"session context",
	"session accounts",
	"session checkpoints",
	"session issue list",
	"session issue show",
	"session pr status",
	"session pr show",
	"session pr checks",
	"session pr comments",
}

func TestSessionVerbsDeclareTheLevelTheyUse(t *testing.T) {
	reg := sessionVerbRegistry(t)
	found := map[string]bool{}
	for _, cmd := range reg.Commands() {
		if cmd.Path[0] != nsSession {
			continue
		}
		verb := strings.Join(cmd.Path, " ")
		found[verb] = true
		if slices.Contains(sessionReads, verb) {
			if !cmd.ReadOnly || cmd.Access.Valid() {
				t.Errorf("%q is a read: it must declare Reads() and no Access", verb)
			}
			continue
		}
		want, listed := sessionLevels[verb]
		if !listed {
			t.Errorf("%q is not in the level table: declare its level and add it", verb)
			continue
		}
		if !cmd.Access.Valid() || cmd.Access.Level != want {
			t.Errorf("%q declares level %q, want %q", verb, cmd.Access.Level, want)
		}
	}
	for verb := range sessionLevels {
		if !found[verb] {
			t.Errorf("%q is in the level table but not in the registry", verb)
		}
	}
	for _, verb := range sessionReads {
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
	roles := []authz.Role{authz.RoleOwner, authz.RoleOperator, authz.RoleSteward, authz.RoleMember, authz.RoleViewer, authz.RoleAgent}
	var lines []string
	for _, cmd := range reg.Commands() {
		if cmd.Path[0] != nsSession {
			continue
		}
		verb := strings.Join(cmd.Path, " ")
		for _, role := range roles {
			principal := authz.Principal{ID: "user:shan"}
			if role == authz.RoleAgent {
				principal = authz.SessionPrincipal("lead")
			}
			ok, why := authz.Decide(authz.Request{Principal: principal, Path: cmd.Path, Access: reg.AccessOf(cmd.Path)}, role)
			lines = append(lines, fmt.Sprintf("%s\t%s\t%t\t%d", verb, role, ok, why.Kind))
		}
	}
	return lines
}

func sessionVerbRegistry(t *testing.T) *cli.Registry {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	st := state.NewState(t.TempDir() + "/s.json")
	sup := supervisor.NewSupervisor(ctx, "/nonexistent/herrscher", testRuntime(t), nil)
	reg, _, err := buildRegistry(ctx, Deps{}, Options{Runtime: testRuntime(t), StatePath: t.TempDir() + "/s.json", DefaultCmd: "banyan", Language: i18n.English}, st, sup, "", nil, newApprovalTable(io.Discard), newSessionTable(newHostMessages(), clitext.NewMessages(), nil, nil))
	if err != nil {
		t.Fatal(err)
	}
	return reg
}
