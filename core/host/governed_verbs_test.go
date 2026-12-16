package host

import (
	"context"
	"io"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/supervisor"
)

func realRegistry(t *testing.T) *cli.Registry {
	t.Helper()
	ctx, cancel := context.WithCancel(WithLocalOperator(context.Background()))
	t.Cleanup(cancel)
	dir := t.TempDir()
	st := state.NewState(filepath.Join(dir, "s.json"))
	sup := supervisor.NewSupervisor(ctx, "/nonexistent/herrscher", testRuntime(t), nil)
	reg, _, err := buildRegistry(ctx, Deps{}, Options{Runtime: testRuntime(t), StatePath: filepath.Join(dir, "s.json"), DefaultCmd: "banyan"}, st, sup, "", nil, newApprovalTable(io.Discard), newSessionTable(newHostMessages(), clitext.NewMessages(), nil, nil))
	if err != nil {
		t.Fatal(err)
	}
	return reg
}

var governedReads = []string{
	"agent list",
	"agent show",
	"approve granted",
	"approve list",
	"approve rules",
	"commands",
	"config get",
	"connection list",
	"connection log",
	"device list",
	"env get",
	"health",
	"host check",
	"host discover",
	"host list",
	"mcp list",
	"memory locate",
	"memory search",
	"models list",
	"org members",
	"org usage",
	"person list",
	"project list",
	"project show",
	"role list",
	"role map list",
	"role show",
	"routes",
	"schedule list",
	"settings describe",
	"settings get",
	"skill list",
	"ui apps get",
	"ui apps list",
	"ui catalog",
	"ui contributions",
	"ui prefs get",
	"usage",
	"vault list",
	"whoami",
	"worktree branches",
	"worktree list",
}

var governedSelf = []string{
	"org join",
	"org leave",
	"project join",
}

var governedLevels = map[string]contracts.Level{
	"agent create":            contracts.LevelWrite,
	"agent delete":            contracts.LevelWrite,
	"agent rename":            contracts.LevelWrite,
	"agent set-account":       contracts.LevelWrite,
	"agent set-avatar":        contracts.LevelWrite,
	"agent set-budget":        contracts.LevelWrite,
	"agent set-color":         contracts.LevelWrite,
	"agent set-default":       contracts.LevelWrite,
	"agent set-description":   contracts.LevelWrite,
	"agent set-fallback":      contracts.LevelWrite,
	"agent set-host":          contracts.LevelWrite,
	"agent set-language":      contracts.LevelWrite,
	"agent set-memory-budget": contracts.LevelWrite,
	"agent set-model":         contracts.LevelWrite,
	"agent set-reply":         contracts.LevelWrite,
	"agent set-soul":          contracts.LevelWrite,
	"agent set-tags":          contracts.LevelWrite,
	"approve allow":           contracts.LevelAdmin,
	"approve ask":             contracts.LevelSend,
	"approve defaults":        contracts.LevelAdmin,
	"approve deny":            contracts.LevelAdmin,
	"approve mode":            contracts.LevelAdmin,
	"approve rule":            contracts.LevelAdmin,
	"config set":              contracts.LevelAdmin,
	"config unset":            contracts.LevelAdmin,
	"connection add":          contracts.LevelWrite,
	"connection default":      contracts.LevelWrite,
	"connection move":         contracts.LevelWrite,
	"connection remove":       contracts.LevelWrite,
	"connection request":      contracts.LevelSend,
	"connection revoke":       contracts.LevelWrite,
	"connection share":        contracts.LevelWrite,
	"connection unshare":      contracts.LevelWrite,
	"device approve":          contracts.LevelAdmin,
	"device deny":             contracts.LevelAdmin,
	"device pair":             contracts.LevelAdmin,
	"device revoke":           contracts.LevelAdmin,
	"env request":             contracts.LevelSend,
	"env set":                 contracts.LevelAdmin,
	"env unset":               contracts.LevelAdmin,
	"host add":                contracts.LevelAdmin,
	"host provision":          contracts.LevelAdmin,
	"host rm":                 contracts.LevelAdmin,
	"host set":                contracts.LevelAdmin,
	"host trust":              contracts.LevelAdmin,
	"mcp add":                 contracts.LevelAdmin,
	"mcp connect":             contracts.LevelWrite,
	"mcp disable":             contracts.LevelAdmin,
	"mcp enable":              contracts.LevelAdmin,
	"mcp header":              contracts.LevelAdmin,
	"mcp import":              contracts.LevelAdmin,
	"mcp remove":              contracts.LevelAdmin,
	"mcp restart":             contracts.LevelAdmin,
	"mcp rule":                contracts.LevelAdmin,
	"mcp weight":              contracts.LevelAdmin,
	"memory forget":           contracts.LevelWrite,
	"memory record":           contracts.LevelWrite,
	"memory unlink":           contracts.LevelWrite,
	"models refresh":          contracts.LevelWrite,
	"org create":              contracts.LevelWrite,
	"org invite":              contracts.LevelWrite,
	"org remove":              contracts.LevelWrite,
	"person add":              contracts.LevelAdmin,
	"person link":             contracts.LevelAdmin,
	"project abbrev-clear":    contracts.LevelWrite,
	"project abbrev-set":      contracts.LevelWrite,
	"project add":             contracts.LevelWrite,
	"project create":          contracts.LevelWrite,
	"project element":         contracts.LevelWrite,
	"project host-add":        contracts.LevelWrite,
	"project invite":          contracts.LevelWrite,
	"project invite-revoke":   contracts.LevelWrite,
	"project remove":          contracts.LevelWrite,
	"project repo-add":        contracts.LevelWrite,
	"project repo-remove":     contracts.LevelWrite,
	"project role":            contracts.LevelWrite,
	"project visibility":      contracts.LevelWrite,
	"role grant":              contracts.LevelAdmin,
	"role map add":            contracts.LevelAdmin,
	"role map remove":         contracts.LevelAdmin,
	"role revoke":             contracts.LevelAdmin,
	"schedule add":            contracts.LevelWrite,
	"schedule pause":          contracts.LevelWrite,
	"schedule resume":         contracts.LevelWrite,
	"schedule rm":             contracts.LevelWrite,
	"schedule run":            contracts.LevelSend,
	"service restart":         contracts.LevelAdmin,
	"service update":          contracts.LevelAdmin,
	"set home":                contracts.LevelAdmin,
	"set lang":                contracts.LevelAdmin,
	"set source":              contracts.LevelAdmin,
	"settings set":            contracts.LevelAdmin,
	"ui apps delete":          contracts.LevelWrite,
	"ui apps set":             contracts.LevelWrite,
	"ui prefs reset":          contracts.LevelWrite,
	"ui prefs set":            contracts.LevelWrite,
	"vault export":            contracts.LevelAdmin,
	"vault rm":                contracts.LevelAdmin,
	"vault rotate":            contracts.LevelAdmin,
	"vault set":               contracts.LevelAdmin,
}

func TestGovernedVerbsDeclareTheirLevel(t *testing.T) {
	reg := realRegistry(t)
	seen := map[string]bool{}
	for _, cmd := range reg.Commands() {
		verb := strings.Join(cmd.Path, " ")
		if len(cmd.Path) == 0 || cmd.Path[0] == "session" {
			continue
		}
		seen[verb] = true
		switch {
		case slices.Contains(governedReads, verb):
			if !cmd.ReadOnly {
				t.Errorf("%q: a read must declare Reads()", verb)
			}
		case slices.Contains(governedSelf, verb):
			if cmd.ReadOnly || cmd.Access != (contracts.Access{}) {
				t.Errorf("%q: an own-membership verb declares no level, got read-only=%v access=%+v", verb, cmd.ReadOnly, cmd.Access)
			}
		default:
			want, known := governedLevels[verb]
			if !known {
				t.Errorf("%q: not classified in the governed table, declare Reads() or its Access level", verb)
				continue
			}
			if cmd.ReadOnly {
				t.Errorf("%q: a write must not declare Reads()", verb)
			}
			if cmd.Access.Resource == "" || cmd.Access.Level != want {
				t.Errorf("%q: access = %+v, want level %q", verb, cmd.Access, want)
			}
		}
	}
	for _, table := range [][]string{governedReads, governedSelf} {
		for _, verb := range table {
			if !seen[verb] {
				t.Errorf("%q is listed in the governed table but the registry does not mount it", verb)
			}
		}
	}
	for verb := range governedLevels {
		if !seen[verb] {
			t.Errorf("%q is listed in the governed table but the registry does not mount it", verb)
		}
	}
}

func TestGovernedDecisionsOnTheRealRegistry(t *testing.T) {
	reg := realRegistry(t)
	cases := []struct {
		verb string
		role authz.Role
		want bool
	}{
		{"agent set-soul", authz.RoleOwner, true},
		{"agent set-soul", authz.RoleMember, false},
		{"vault export", authz.RoleOwner, true},
		{"vault export", authz.RoleOperator, false},
		{"set home", authz.RoleOperator, true},
		{"service restart", authz.RoleOperator, true},
		{"service restart", authz.RoleMember, false},
		{"project remove", authz.RoleMember, true},
		{"connection share", authz.RoleMember, true},
		{"project list", authz.RoleViewer, true},
		{"project join", authz.RoleViewer, true},
		{"org join", authz.RoleViewer, true},
		{"device list", authz.RoleViewer, false},
	}
	for _, tc := range cases {
		path := strings.Fields(tc.verb)
		req := authz.Request{Principal: authz.Principal{ID: "matrix"}, Path: path, Access: reg.AccessOf(path), Connector: authz.NotConnector}
		got, why := authz.Decide(req, tc.role)
		if got != tc.want {
			t.Errorf("%q as %q: allowed = %v (%+v), want %v", tc.verb, tc.role, got, why, tc.want)
		}
	}
}
