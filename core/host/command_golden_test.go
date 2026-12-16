package host

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/route"
)

const (
	commandGoldenFile      = "testdata/command_golden.txt"
	commandRouteInputsFile = "testdata/command_route_inputs.txt"
)

const commandGoldenUpdateVar = "HERRSCHER_UPDATE_COMMAND_GOLDEN"

const (
	commandGoldenChildEnv = "HERRSCHER_COMMAND_GOLDEN_CHILD"
	commandGoldenChildOut = "HERRSCHER_COMMAND_GOLDEN_OUT"
)

const (
	goldenPerson      = "golden-person"
	goldenOwnerKind   = "golden-owner"
	goldenOtherKind   = "golden-other"
	goldenSessionName = "golden"
)

func goldenExtraPaths() []string {
	return []string{
		"setup", "setup check", "update", "install", "account", "condense", "routes",
		"connect status", "connect login", "connect logout", "proxy",
		"plugin list", "plugin add", "plugin rm",
	}
}

func goldenRoleNames() []authz.Role {
	return []authz.Role{authz.RoleNone, authz.RoleOwner, authz.RoleOperator, authz.RoleMember, authz.RoleViewer, authz.RoleAgent, authz.RoleSteward}
}

type goldenHolder struct {
	name      string
	role      authz.Role
	principal authz.Principal
	subject   authz.Subject
	person    string
}

func goldenHolders() []goldenHolder {
	human := authz.Principal{ID: "golden-human"}
	session := authz.SessionPrincipal(goldenSessionName)
	return []goldenHolder{
		{name: "anonymous", role: authz.RoleNone},
		{name: "none", role: authz.RoleNone, principal: human, person: goldenPerson},
		{name: "owner", role: authz.RoleOwner, principal: human, person: goldenPerson},
		{name: "operator", role: authz.RoleOperator, principal: human, person: goldenPerson},
		{name: "member", role: authz.RoleMember, principal: human, person: goldenPerson},
		{name: "viewer", role: authz.RoleViewer, principal: human, person: goldenPerson},
		{name: "owner-other-person", role: authz.RoleOwner, principal: human, person: goldenPerson, subject: authz.Subject{Person: "other-person"}},
		{name: "agent-own", role: authz.RoleAgent, principal: session, person: goldenPerson, subject: authz.Subject{Session: goldenSessionName, InSubtree: true}},
		{name: "agent-other", role: authz.RoleAgent, principal: session, person: goldenPerson, subject: authz.Subject{Session: "other"}},
		{name: "agent-unnamed", role: authz.RoleAgent, principal: session, person: goldenPerson},
		{name: "steward-own", role: authz.RoleSteward, principal: session, person: goldenPerson, subject: authz.Subject{Session: goldenSessionName, InSubtree: true}},
		{name: "steward-other", role: authz.RoleSteward, principal: session, person: goldenPerson, subject: authz.Subject{Session: "other"}},
		{name: "steward-unnamed", role: authz.RoleSteward, principal: session, person: goldenPerson},
	}
}

func TestCommandGolden(t *testing.T) {
	got := commandGoldenFromFreshProcess(t)
	if os.Getenv(commandGoldenUpdateVar) != "" {
		if err := os.WriteFile(commandGoldenFile, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	raw, err := os.ReadFile(commandGoldenFile)
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != got {
		t.Fatalf("command golden changed:\n%s", goldenDiff(string(raw), got))
	}
}

func goldenDiff(want, got string) string {
	wantLines := strings.Split(want, "\n")
	gotLines := strings.Split(got, "\n")
	var b strings.Builder
	shown := 0
	for i := 0; i < max(len(wantLines), len(gotLines)) && shown < 20; i++ {
		w, g := goldenLine(wantLines, i), goldenLine(gotLines, i)
		if w == g {
			continue
		}
		shown++
		fmt.Fprintf(&b, "line %d\n- %s\n+ %s\n", i+1, w, g)
	}
	return b.String()
}

func goldenLine(lines []string, i int) string {
	if i < len(lines) {
		return lines[i]
	}
	return "<missing>"
}

func commandGoldenFromFreshProcess(t *testing.T) string {
	t.Helper()
	out := filepath.Join(t.TempDir(), "golden.txt")
	child := exec.Command(os.Args[0], "-test.run=^TestCommandGoldenChild$")
	child.Env = append(os.Environ(), commandGoldenChildEnv+"=1", commandGoldenChildOut+"="+out)
	if output, err := child.CombinedOutput(); err != nil {
		t.Fatalf("golden child process: %v\n%s", err, output)
	}
	raw, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestCommandGoldenChild(t *testing.T) {
	if os.Getenv(commandGoldenChildEnv) == "" {
		t.Skip("run by TestCommandGolden in a fresh process")
	}
	if err := os.WriteFile(os.Getenv(commandGoldenChildOut), []byte(commandGolden(t)), 0o644); err != nil {
		t.Fatal(err)
	}
}

func commandGolden(t *testing.T) string {
	t.Helper()
	t.Setenv("HERRSCHER_STATE_DIR", t.TempDir())
	reg := operatorRegistryForTest(t)
	cmds := reg.Commands()
	byKey := make(map[string]contracts.Cmd, len(cmds))
	for i := range cmds {
		byKey[strings.Join(cmds[i].Path, " ")] = cmds[i]
	}
	paths := make(map[string][]string, len(cmds))
	for i := range cmds {
		paths[strings.Join(cmds[i].Path, " ")] = cmds[i].Path
	}
	for _, extra := range goldenExtraPaths() {
		if _, ok := paths[extra]; !ok {
			paths[extra] = strings.Fields(extra)
		}
	}
	keys := make([]string, 0, len(paths))
	for key := range paths {
		keys = append(keys, key)
	}
	slices.Sort(keys)

	holders := goldenHolders()
	var b strings.Builder
	fmt.Fprintf(&b, "total\t%d\n", len(cmds))
	for _, key := range keys {
		path := paths[key]
		fmt.Fprintln(&b, goldenNodeLine(reg, key, byKey[key], path))
	}
	for _, key := range keys {
		fmt.Fprintln(&b, goldenDecisionLine(reg, key, paths[key], holders))
	}
	for _, role := range goldenRoleNames() {
		fmt.Fprintf(&b, "describe\t%s\t%s\n", goldenRoleName(role), strings.ReplaceAll(authz.Describe(role), "\n", " | "))
	}
	for _, key := range keys {
		fmt.Fprintln(&b, goldenDaemonLine(key, paths[key]))
	}
	for _, args := range goldenRouteInputs(t) {
		fmt.Fprintf(&b, "route\t%s\t%s\n", strings.Join(args, " "), goldenRouteTarget(args))
	}
	return b.String()
}

func goldenNodeLine(reg *cli.Registry, key string, cmd contracts.Cmd, path []string) string {
	access := "-"
	if declared := reg.AccessOf(path); declared != nil {
		access = string(declared.Resource) + "/" + string(declared.Level)
	}
	params := make([]string, 0, len(cmd.Params))
	for _, param := range cmd.Params {
		name := param.Name
		if param.Required {
			name += "*"
		}
		params = append(params, name)
	}
	reach := fmt.Sprintf("all=%t own=%t other=%t", cmd.UIReach.All(), cmd.UIReach.Allows(goldenOwnerKind, goldenOwnerKind), cmd.UIReach.Allows(goldenOwnerKind, goldenOtherKind))
	return fmt.Sprintf("node\t%s\tread_only=%t\taccess=%s\treach=%s\tparams=%s", key, reg.ReadOnly(path), access, reach, strings.Join(params, ","))
}

func goldenDecisionLine(reg *cli.Registry, key string, path []string, holders []goldenHolder) string {
	var b strings.Builder
	fmt.Fprintf(&b, "decide\t%s\twrites=%t", key, authz.Writes(path, false, reg.ReadOnly(path)))
	for i := range holders {
		fmt.Fprintf(&b, "\t%s=%s", holders[i].name, goldenVerdict(reg, path, holders[i]))
	}
	return b.String()
}

func goldenVerdict(reg *cli.Registry, path []string, holder goldenHolder) string {
	req := authz.Request{
		Principal: holder.principal,
		Path:      path,
		ReadOnly:  reg.ReadOnly(path),
		Access:    reg.AccessOf(path),
		Subject:   holder.subject,
		Person:    holder.person,
	}
	allowed, why := authz.Decide(req, holder.role)
	if allowed {
		return "ok"
	}
	verdict := "refuse:" + goldenRefusalName(why.Kind)
	if authz.Escalable(req, holder.role) {
		verdict += "+escalable"
	}
	return verdict
}

func goldenDaemonLine(key string, path []string) string {
	seedLocal := len(path) > 1 && forwardedLocally()[path[1]]
	owned := "-"
	for _, prefix := range daemonOwned() {
		if len(path) >= len(prefix) && slices.Equal(path[:len(prefix)], prefix) {
			owned = strings.Join(prefix, " ")
			break
		}
	}
	sessionArg := sessionArgs()[key]
	if sessionArg == "" {
		sessionArg = "-"
	}
	return fmt.Sprintf("daemon\t%s\tseed_local=%t\tdaemon_only=%t\tstate_locked=%t\towned=%s\tsession_arg=%s\tnot_session_arg=%t",
		key, seedLocal, daemonOnly()[key], stateLockedLocally()[key], owned, sessionArg, notASessionArgs()[key])
}

func goldenRoleName(role authz.Role) string {
	if role == authz.RoleNone {
		return "none"
	}
	return string(role)
}

func goldenRefusalName(kind authz.RefusalKind) string {
	names := map[authz.RefusalKind]string{
		authz.RefusalNone:            "none",
		authz.RefusalOtherSession:    "other-session",
		authz.RefusalOtherPerson:     "other-person",
		authz.RefusalNeverForSession: "never-for-session",
		authz.RefusalSessionCreate:   "session-create",
		authz.RefusalSessionAlone:    "session-alone",
		authz.RefusalNeedsRole:       "needs-role",
		authz.RefusalNoRole:          "no-role",
		authz.RefusalNoLevel:         "no-level",
		authz.RefusalSessionUnnamed:  "session-unnamed",
		authz.RefusalNoPrincipal:     "no-principal",
	}
	return names[kind]
}

func goldenRouteTarget(args []string) string {
	return route.Resolve(args[0], args[1:], goldenIsTerminal, IsWorktreeFacadeSub).String()
}

func goldenIsTerminal(family string) bool {
	return slices.Contains(terminalFamilies(), family)
}

func goldenRouteInputs(t *testing.T) [][]string {
	t.Helper()
	raw, err := os.ReadFile(commandRouteInputsFile)
	if err != nil {
		t.Fatal(err)
	}
	var inputs [][]string
	for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		inputs = append(inputs, strings.Fields(line))
	}
	return inputs
}

func terminalFamilies() []string {
	var families []string
	for _, connector := range TerminalConnectors() {
		families = append(families, connector.Family())
	}
	return families
}
