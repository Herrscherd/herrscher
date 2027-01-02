package host

import (
	"context"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/terminalcmd"
)

func realRegistry(t *testing.T) *cli.Registry {
	t.Helper()
	ctx, cancel := context.WithCancel(WithLocalOperator(context.Background()))
	t.Cleanup(cancel)
	dir := t.TempDir()
	st := state.NewState(filepath.Join(dir, "s.json"))
	reg, _, err := buildTestRegistry(ctx, Options{Runtime: testRuntime(t), StatePath: filepath.Join(dir, "s.json"), DefaultCmd: "banyan"}, st, testApprovals(t), idleTable())
	if err != nil {
		t.Fatal(err)
	}
	return reg
}

func governedReads() []string {
	return []string{
		"agent list",
		"agent show",
		"bot list",
		"bot show",
		"agent soul history",
		"agent avatar versions",
		"agent avatar content",
		"approve granted",
		"approve list",
		"approve rules",
		"attach",
		"commands",
		"config get",
		"connect status",
		"connection list",
		"connection log",
		"device list",
		"env get",
		"gateway list",
		"health",
		"host accounts",
		"host check",
		"host discover",
		"host list",
		"mcp discover",
		"mcp list",
		"mcp providers",
		"memory list",
		"memory locate",
		"memory search",
		"memory show",
		"models list",
		"notice list",
		"notice routes",
		"org members",
		"org usage",
		"person list",
		"plugin list",
		"project list",
		"project show",
		"proxy events",
		"queue list",
		"role list",
		"role map list",
		"role show",
		"routes",
		"schedule list",
		"settings describe",
		"settings get",
		"soul shared",
		"soul templates",
		"setup check",
		"setup screen",
		"skill list",
		"skill projections",
		"skill proposal",
		"skill proposals",
		"skill read",
		"skill repo list",
		"skill show",
		"skill usage",
		"skill versions",
		"ui apps get",
		"ui apps list",
		"ui catalog",
		"ui contributions",
		"ui prefs get",
		"usage",
		"vault list",
		"whoami",
		"worktree branches",
		"forge issues",
		"forge pulls",
		"worktree list",
		"worktree rules",
	}
}

func governedLevels() map[string]contracts.Level {
	m := make(map[string]contracts.Level, 100)
	m["agent create"] = contracts.LevelWrite
	m["agent avatar store"] = contracts.LevelWrite
	m["agent avatar frame"] = contracts.LevelWrite
	m["agent delete"] = contracts.LevelWrite
	m["agent rename"] = contracts.LevelWrite
	m["agent set-account"] = contracts.LevelWrite
	m["agent set-avatar"] = contracts.LevelWrite
	m["agent set-budget"] = contracts.LevelWrite
	m["agent set-color"] = contracts.LevelWrite
	m["agent set-default"] = contracts.LevelWrite
	m["agent set-default-reviewer"] = contracts.LevelWrite
	m["agent set-description"] = contracts.LevelWrite
	m["agent set-fallback"] = contracts.LevelWrite
	m["agent set-visibility"] = contracts.LevelWrite
	m["agent set-host"] = contracts.LevelWrite
	m["agent set-language"] = contracts.LevelWrite
	m["agent set-memory-budget"] = contracts.LevelWrite
	m["agent set-model"] = contracts.LevelWrite
	m["agent set-reply"] = contracts.LevelWrite
	m["bot set"] = contracts.LevelWrite
	m["bot place"] = contracts.LevelWrite
	m["bot duo"] = contracts.LevelWrite
	m["bot token"] = contracts.LevelAdmin
	m["agent set-soul"] = contracts.LevelWrite
	m["agent soul write"] = contracts.LevelWrite
	m["agent set-tags"] = contracts.LevelWrite
	m["soul set-shared"] = contracts.LevelWrite
	m["attach"] = contracts.LevelRead
	m["approve allow"] = contracts.LevelAdmin
	m["approve ask"] = contracts.LevelSend
	m["approve defaults"] = contracts.LevelAdmin
	m["approve deny"] = contracts.LevelAdmin
	m["approve mode"] = contracts.LevelAdmin
	m["approve quiet"] = contracts.LevelAdmin
	m["gateway defaults"] = contracts.LevelAdmin
	m["memory recall"] = contracts.LevelAdmin
	m["gateway place"] = contracts.LevelAdmin
	m["gateway set"] = contracts.LevelAdmin
	m["gateway allow"] = contracts.LevelAdmin
	m["gateway access"] = contracts.LevelAdmin
	m["approve rule"] = contracts.LevelAdmin
	m["config set"] = contracts.LevelAdmin
	m["config unset"] = contracts.LevelAdmin
	m["connection add"] = contracts.LevelWrite
	m["connection default"] = contracts.LevelWrite
	m["connection move"] = contracts.LevelWrite
	m["connection remove"] = contracts.LevelWrite
	m["connection request"] = contracts.LevelSend
	m["connection revoke"] = contracts.LevelWrite
	m["connection share"] = contracts.LevelWrite
	m["connection unshare"] = contracts.LevelWrite
	m["device approve"] = contracts.LevelAdmin
	m["device deny"] = contracts.LevelAdmin
	m["device pair"] = contracts.LevelAdmin
	m["device revoke"] = contracts.LevelAdmin
	m["env request"] = contracts.LevelSend
	m["env set"] = contracts.LevelAdmin
	m["env unset"] = contracts.LevelAdmin
	m["host add"] = contracts.LevelAdmin
	m["host provision"] = contracts.LevelAdmin
	m["host rm"] = contracts.LevelAdmin
	m["host set"] = contracts.LevelAdmin
	m["host start"] = contracts.LevelAdmin
	m["host trust"] = contracts.LevelAdmin
	m["mcp add"] = contracts.LevelAdmin
	m["mcp connect"] = contracts.LevelWrite
	m["mcp disable"] = contracts.LevelAdmin
	m["skill activate"] = contracts.LevelAdmin
	m["mcp enable"] = contracts.LevelAdmin
	m["mcp header"] = contracts.LevelAdmin
	m["mcp import"] = contracts.LevelAdmin
	m["mcp loading"] = contracts.LevelAdmin
	m["mcp remove"] = contracts.LevelAdmin
	m["mcp restart"] = contracts.LevelAdmin
	m["mcp rule"] = contracts.LevelAdmin
	m["mcp weight"] = contracts.LevelAdmin
	m["memory forget"] = contracts.LevelWrite
	m["memory record"] = contracts.LevelWrite
	m["memory unlink"] = contracts.LevelWrite
	m["models refresh"] = contracts.LevelWrite
	m["notice route"] = contracts.LevelAdmin
	m["org create"] = contracts.LevelWrite
	m["org invite"] = contracts.LevelWrite
	m["org remove"] = contracts.LevelWrite
	m["person add"] = contracts.LevelAdmin
	m["person link"] = contracts.LevelAdmin
	m["plugin add"] = contracts.LevelAdmin
	m["plugin rm"] = contracts.LevelAdmin
	m["plugin pin"] = contracts.LevelAdmin
	m["plugin unpin"] = contracts.LevelAdmin
	m["project abbrev-clear"] = contracts.LevelWrite
	m["project abbrev-set"] = contracts.LevelWrite
	m["project add"] = contracts.LevelWrite
	m["project create"] = contracts.LevelWrite
	m["project element"] = contracts.LevelWrite
	m["project host-add"] = contracts.LevelWrite
	m["project invite"] = contracts.LevelWrite
	m["project invite-revoke"] = contracts.LevelWrite
	m["project remove"] = contracts.LevelWrite
	m["project repo-add"] = contracts.LevelWrite
	m["project repo-remove"] = contracts.LevelWrite
	m["project role"] = contracts.LevelWrite
	m["project visibility"] = contracts.LevelWrite
	m["role grant"] = contracts.LevelAdmin
	m["role map add"] = contracts.LevelAdmin
	m["role map remove"] = contracts.LevelAdmin
	m["role revoke"] = contracts.LevelAdmin
	m["queue drop"] = contracts.LevelWrite
	m["queue edit"] = contracts.LevelWrite
	m["schedule add"] = contracts.LevelWrite
	m["schedule pause"] = contracts.LevelWrite
	m["schedule resume"] = contracts.LevelWrite
	m["schedule rm"] = contracts.LevelWrite
	m["schedule run"] = contracts.LevelSend
	m["service restart"] = contracts.LevelAdmin
	m["service update"] = contracts.LevelAdmin
	m["set home"] = contracts.LevelAdmin
	m["set lang"] = contracts.LevelAdmin
	m["set source"] = contracts.LevelAdmin
	m["settings set"] = contracts.LevelAdmin
	m["skill accept"] = contracts.LevelWrite
	m["skill create"] = contracts.LevelWrite
	m["skill propose"] = contracts.LevelWrite
	m["skill refuse"] = contracts.LevelWrite
	m["skill edit"] = contracts.LevelWrite
	m["skill import"] = contracts.LevelWrite
	m["skill promote"] = contracts.LevelWrite
	m["skill repo check"] = contracts.LevelWrite
	m["skill repo follow"] = contracts.LevelWrite
	m["skill repo unfollow"] = contracts.LevelWrite
	m["skill revert"] = contracts.LevelWrite
	m["skill share"] = contracts.LevelWrite
	m["ui apps delete"] = contracts.LevelWrite
	m["ui apps set"] = contracts.LevelWrite
	m["ui prefs reset"] = contracts.LevelWrite
	m["ui prefs set"] = contracts.LevelWrite
	m["vault export"] = contracts.LevelAdmin
	m["vault rm"] = contracts.LevelAdmin
	m["vault rotate"] = contracts.LevelAdmin
	m["vault set"] = contracts.LevelAdmin
	m["worktree delete-branch"] = contracts.LevelWrite
	m["worktree attach"] = contracts.LevelWrite
	m["worktree delete"] = contracts.LevelAdmin
	m["worktree prune-merged"] = contracts.LevelAdmin
	m["worktree set-rules"] = contracts.LevelWrite
	return m
}

func terminalVerbs(t *testing.T) map[string]bool {
	t.Helper()
	reg := cli.NewRegistry(clitext.NewMessages())
	if err := terminalcmd.Mount(reg, nil); err != nil {
		t.Fatal(err)
	}
	verbs := make(map[string]bool)
	leaves := reg.Index().Leaves()
	for index := range leaves {
		verbs[terminalcmd.Key(leaves[index].Path...)] = true
	}
	return verbs
}

func TestGovernedVerbsDeclareTheirLevel(t *testing.T) {
	reg := realRegistry(t)
	reads, levels := governedReads(), governedLevels()
	terminal := terminalVerbs(t)
	seen := make(map[string]bool)
	leaves := reg.Index().Leaves()
	for index := range leaves {
		leaf := &leaves[index]
		if leaf.Path[0] == "session" {
			continue
		}
		verb := strings.Join(leaf.Path, " ")
		seen[verb] = true
		checkGovernedVerb(t, verb, *leaf, leaf.Self || terminal[verb], reads, levels)
	}
	checkGovernedTableMounted(t, seen, reads, levels)
}

func checkGovernedVerb(t *testing.T, verb string, declared command.Facts, outsideDaemon bool, reads []string, levels map[string]contracts.Level) {
	t.Helper()
	want, leveled := levels[verb]
	switch {
	case slices.Contains(reads, verb):
		checkGovernedRead(t, verb, declared)
	case leveled:
		checkGovernedWrite(t, verb, declared, want)
	case outsideDaemon:
		checkGovernedUnresourced(t, verb, declared)
	default:
		t.Errorf("%q: not classified in the governed table, declare Reads() or its Access level", verb)
	}
}

func checkGovernedRead(t *testing.T, verb string, declared command.Facts) {
	t.Helper()
	if declared.Effect != contracts.EffectRead {
		t.Errorf("%q: a read must declare Reads()", verb)
	}
}

func checkGovernedUnresourced(t *testing.T, verb string, declared command.Facts) {
	t.Helper()
	if declared.Effect == contracts.EffectRead || declared.Resource != "" {
		t.Errorf("%q: an own-membership or terminal verb declares no level, got effect=%v resource=%q", verb, declared.Effect, declared.Resource)
	}
}

func checkGovernedWrite(t *testing.T, verb string, declared command.Facts, want contracts.Level) {
	t.Helper()
	if declared.Effect == contracts.EffectRead {
		t.Errorf("%q: a write must not declare Reads()", verb)
	}
	if access := accessOf(declared); access == nil || access.Level != want {
		t.Errorf("%q: access = %+v, want level %q", verb, access, want)
	}
}

func checkGovernedTableMounted(t *testing.T, seen map[string]bool, reads []string, levels map[string]contracts.Level) {
	t.Helper()
	for _, verb := range reads {
		if !seen[verb] {
			t.Errorf("%q is listed in the governed table but the registry does not mount it", verb)
		}
	}
	for verb := range levels {
		if !seen[verb] {
			t.Errorf("%q is listed in the governed table but the registry does not mount it", verb)
		}
	}
}

func TestGovernedDecisionsOnTheRealRegistry(t *testing.T) {
	reg := realRegistry(t)
	cases := []struct {
		verb string
		role authz.Holder
		want bool
	}{
		{"agent set-soul", authz.Human(authz.RoleOwner), true},
		{"agent set-soul", authz.Human(authz.RoleMember), false},
		{"agent soul write", authz.Human(authz.RoleOperator), true},
		{"agent soul write", authz.Human(authz.RoleMember), false},
		{"agent avatar store", authz.Human(authz.RoleOperator), true},
		{"agent avatar store", authz.Human(authz.RoleMember), false},
		{"agent avatar frame", authz.Human(authz.RoleMember), false},
		{"agent list", authz.Human(authz.RoleViewer), true},
		{"agent show", authz.Human(authz.RoleViewer), true},
		{"soul set-shared", authz.Human(authz.RoleOperator), true},
		{"soul set-shared", authz.Human(authz.RoleMember), false},
		{"agent create", authz.Human(authz.RoleMember), false},
		{"agent create", authz.Human(authz.RoleOperator), true},
		{"agent set-host", authz.Human(authz.RoleMember), false},
		{"vault export", authz.Human(authz.RoleOwner), true},
		{"vault export", authz.Human(authz.RoleOperator), false},
		{"set home", authz.Human(authz.RoleOperator), true},
		{"service restart", authz.Human(authz.RoleOperator), true},
		{"service restart", authz.Human(authz.RoleMember), false},
		{"project remove", authz.Human(authz.RoleMember), true},
		{"connection share", authz.Human(authz.RoleMember), true},
		{"project list", authz.Human(authz.RoleViewer), true},
		{"project join", authz.Human(authz.RoleViewer), true},
		{"org join", authz.Human(authz.RoleViewer), true},
		{"device list", authz.Human(authz.RoleViewer), false},
	}
	for _, tc := range cases {
		path := strings.Fields(tc.verb)
		req := authz.RequestOf(reg.Index().Verb(path))
		req.Principal = authz.Principal{ID: "matrix"}
		got, why := authz.Decide(req, tc.role)
		if got != tc.want {
			t.Errorf("%q as %q: allowed = %v (%+v), want %v", tc.verb, tc.role, got, why, tc.want)
		}
	}
}
