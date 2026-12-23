package host

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/connectors/connectorstest"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/localized"
	"github.com/Herrscherd/herrscher/core/route"
	"github.com/Herrscherd/herrscher/core/selftools"
)

const commandGoldenFile = "testdata/command_golden.txt"

const commandGoldenUpdateVar = "HERRSCHER_UPDATE_COMMAND_GOLDEN"

const (
	goldenPerson      = "golden-person"
	goldenOwnerKind   = "golden-owner"
	goldenOtherKind   = "golden-other"
	goldenSessionName = "golden"
)

func goldenExtraPaths() []string {
	return []string{
		"setup", "setup check", "setup screen", "update", "install", "account", "condense",
		"connect status", "connect login", "connect logout", "proxy",
		"plugin list", "plugin add", "plugin rm",
	}
}

func goldenRoleNames() []authz.Holder {
	return []authz.Holder{authz.Human(authz.RoleNone), authz.Human(authz.RoleOwner), authz.Human(authz.RoleOperator), authz.Human(authz.RoleMember), authz.Human(authz.RoleViewer), authz.Agent(), authz.Steward()}
}

type goldenHolder struct {
	name      string
	role      authz.Holder
	principal authz.Principal
	subject   authz.Subject
	person    string
}

func goldenHolders() []goldenHolder {
	human := authz.Principal{ID: "golden-human"}
	session := authz.SessionPrincipal(goldenSessionName)
	return []goldenHolder{
		{name: "anonymous", role: authz.Human(authz.RoleNone)},
		{name: "none", role: authz.Human(authz.RoleNone), principal: human, person: goldenPerson},
		{name: "owner", role: authz.Human(authz.RoleOwner), principal: human, person: goldenPerson},
		{name: "operator", role: authz.Human(authz.RoleOperator), principal: human, person: goldenPerson},
		{name: "member", role: authz.Human(authz.RoleMember), principal: human, person: goldenPerson},
		{name: "viewer", role: authz.Human(authz.RoleViewer), principal: human, person: goldenPerson},
		{name: "owner-other-person", role: authz.Human(authz.RoleOwner), principal: human, person: goldenPerson, subject: authz.Subject{Person: "other-person"}},
		{name: "agent-own", role: authz.Agent(), principal: session, person: goldenPerson, subject: authz.Subject{Session: goldenSessionName, InSubtree: true}},
		{name: "agent-other", role: authz.Agent(), principal: session, person: goldenPerson, subject: authz.Subject{Session: "other"}},
		{name: "agent-unnamed", role: authz.Agent(), principal: session, person: goldenPerson},
		{name: "steward-own", role: authz.Steward(), principal: session, person: goldenPerson, subject: authz.Subject{Session: goldenSessionName, InSubtree: true}},
		{name: "steward-other", role: authz.Steward(), principal: session, person: goldenPerson, subject: authz.Subject{Session: "other"}},
		{name: "steward-unnamed", role: authz.Steward(), principal: session, person: goldenPerson},
	}
}

func TestCommandGolden(t *testing.T) {
	got := commandGolden(t)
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

func commandGolden(t *testing.T) string {
	t.Helper()
	reg, deps := operatorRegistryWithConnectors(t, nil)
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
	fmt.Fprintf(&b, "decide\twatch\tdeclared-owner-unlinked=%t\n", declaredOwnerMayWatch(t))
	for _, key := range keys {
		fmt.Fprintln(&b, goldenHumanLine(reg, key, paths[key]))
	}
	verbs := classedVerbs(reg.Index(), deps.classOf)
	for _, role := range goldenRoleNames() {
		text := describeScope(clitext.NewMessages(), i18n.English, authz.Describe(role, verbs))
		fmt.Fprintf(&b, "describe\t%s\t%s\n", role.String(), strings.ReplaceAll(text, "\n", " | "))
	}
	for _, key := range keys {
		fmt.Fprintln(&b, goldenDaemonLine(reg, key, paths[key]))
	}
	for _, args := range goldenRouteInputs() {
		fmt.Fprintf(&b, "route\t%s\t%s\n", strings.Join(args, " "), goldenRouteTarget(args))
	}
	writeGoldenLines(&b, goldenDispatchLines(t, reg, keys, paths))
	writeGoldenLines(&b, goldenArgvLines(keys, byKey))
	writeGoldenLines(&b, goldenShownLines(reg, keys, byKey))
	writeGoldenLines(&b, goldenParseLines(t, reg, keys, paths, byKey))
	writeGoldenLines(&b, goldenRenderLines(t))
	writeGoldenLines(&b, goldenHelpLines(t, reg))
	writeGoldenLines(&b, goldenSpecsJSONLines(t, reg))
	writeGoldenLines(&b, goldenExposureLines(t, reg))
	writeGoldenLines(&b, goldenHostedConnectorLines(t))
	return b.String()
}

func goldenHostedConnectorLines(t *testing.T) []string {
	t.Helper()
	reg, _ := operatorRegistryWithConnectors(t, []*contracts.Connector{connectorstest.New(t, "alpha").Connector(), deskOperations(&memoryRemote{})})
	specs, err := reg.Specs(i18n.English)
	if err != nil && !errors.Is(err, clitext.ErrUndeclaredKey) {
		t.Fatal(err)
	}
	cmds := reg.Commands()
	byKey := make(map[string]contracts.Cmd, len(cmds))
	for i := range cmds {
		byKey[strings.Join(cmds[i].Path, " ")] = cmds[i]
	}
	generic, _, err := selftools.Measure([]byte("[]"), selftools.ExposureCore)
	if err != nil {
		t.Fatal(err)
	}
	holders := goldenHolders()
	var lines []string
	for _, spec := range specs {
		if len(spec.Path) == 0 || (spec.Path[0] != "alpha" && spec.Path[0] != deskFamily) {
			continue
		}
		key := strings.Join(spec.Path, " ")
		tools, _, err := selftools.Measure(mustMarshalSpecs(t, []contracts.Spec{spec}), selftools.ExposureCore)
		if err != nil {
			t.Fatal(err)
		}
		lines = append(
			lines,
			goldenNodeLine(reg, key, byKey[key], spec.Path),
			goldenDecisionLine(reg, key, spec.Path, holders),
			fmt.Sprintf("connector-exposure\t%s\tcore=%t", key, tools > generic),
		)
	}
	return lines
}

func goldenSpecsJSONLines(t *testing.T, reg *cli.Registry) []string {
	t.Helper()
	var lines []string
	for _, lang := range []i18n.Language{i18n.English, i18n.French} {
		specs, err := reg.Specs(lang)
		if err != nil {
			lines = append(lines, fmt.Sprintf("specs-json\t%s\terr=%s", lang, goldenErrorType(err)))
			continue
		}
		for _, spec := range specs {
			raw, marshalErr := json.Marshal([]contracts.Spec{spec})
			if marshalErr != nil {
				t.Fatal(marshalErr)
			}
			lines = append(lines, fmt.Sprintf("specs-json\t%s\t%s", lang, raw))
		}
	}
	return lines
}

func goldenExposureLines(t *testing.T, reg *cli.Registry) []string {
	t.Helper()
	specs, err := reg.Specs(i18n.English)
	if err != nil {
		return []string{"exposure\terr=" + goldenErrorType(err)}
	}
	generic, _, err := selftools.Measure([]byte("[]"), selftools.ExposureCore)
	if err != nil {
		t.Fatal(err)
	}
	all, bytes, err := selftools.Measure(mustMarshalSpecs(t, specs), selftools.ExposureCore)
	if err != nil {
		t.Fatal(err)
	}
	lines := []string{fmt.Sprintf("exposure\tcore-total\ttools=%d\tbytes=%d", all, bytes)}
	for _, spec := range specs {
		tools, _, err := selftools.Measure(mustMarshalSpecs(t, []contracts.Spec{spec}), selftools.ExposureCore)
		if err != nil {
			t.Fatal(err)
		}
		lines = append(lines, fmt.Sprintf("exposure\t%s\tcore=%t", strings.Join(spec.Path, " "), tools > generic))
	}
	return lines
}

func mustMarshalSpecs(t *testing.T, specs []contracts.Spec) []byte {
	t.Helper()
	raw, err := json.Marshal(specs)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func goldenHelpLines(t *testing.T, reg *cli.Registry) []string {
	t.Helper()
	var lines []string
	for _, lang := range []i18n.Language{i18n.English, i18n.French} {
		help, err := reg.Help(lang)
		if err != nil {
			lines = append(lines, fmt.Sprintf("help\t%s\terr=%s", lang, goldenErrorType(err)))
			continue
		}
		for _, line := range strings.Split(help, "\n") {
			lines = append(lines, fmt.Sprintf("help\t%s\t%s", lang, line))
		}
	}
	return lines
}

const goldenCanary = "golden-canary-value"

func goldenCanaryShapes() []string {
	return []string{
		goldenCanary,
		"https://user:" + goldenCanary + "@example.test/r.git?token=" + goldenCanary,
		"TOKEN=" + goldenCanary + " ./run",
		"--token=" + goldenCanary,
	}
}

func goldenShownLines(reg *cli.Registry, keys []string, byKey map[string]contracts.Cmd) []string {
	var lines []string
	for _, key := range keys {
		path := strings.Fields(key)
		for _, param := range byKey[key].Params {
			masked, shown := goldenProbeShape(reg, path, param.Name)
			lines = append(lines, fmt.Sprintf("shown\t%s\t%s\tmasked=%t\tcanary=%t", key, param.Name, masked, strings.Contains(shown, goldenCanary)))
		}
	}
	return lines
}

func goldenProbeShape(reg *cli.Registry, path []string, name string) (bool, string) {
	var firstShown string
	for i, candidate := range goldenCanaryShapes() {
		input := contracts.Input{Args: map[string]string{name: candidate}}
		shown := strings.Join(reg.Redacted(path, input), " ")
		if i == 0 {
			firstShown = shown
		}
		if reg.Masks(path, input) {
			return true, shown
		}
	}
	return false, firstShown
}

type dispatchProbe struct {
	ran         bool
	restarter   bool
	forker      bool
	seedRuntime bool
}

func (p *dispatchProbe) install(reg *cli.Registry) {
	reg.Intercept(nil, func(contracts.Cmd, cli.Runner) cli.Runner {
		return func(ctx context.Context, _ contracts.Input) (contracts.Result, error) {
			p.ran = true
			_, p.restarter = restarterFrom(ctx)
			_, p.forker = forkerFrom(ctx)
			p.seedRuntime = ctx.Value(oneShotSeedRuntimeKey{}) != nil
			return contracts.DataResult("golden"), nil
		}
	})
}

func goldenDispatchLines(t *testing.T, reg *cli.Registry, keys []string, paths map[string][]string) []string {
	t.Helper()
	probe := &dispatchProbe{}
	probe.install(reg)
	h := authzHubOver(t, authzState(t, nil, nil), reg)
	ctx := WithLocalOperator(context.Background())
	messages := clitext.NewMessages()
	var lines []string
	for _, key := range keys {
		*probe = dispatchProbe{}
		_, err := h.Dispatch(ctx, paths[key])
		lines = append(lines, fmt.Sprintf("dispatch\t%s\tran=%t\trestarter=%t\tforker=%t\tseed_runtime=%t\terr=%s",
			key, probe.ran, probe.restarter, probe.forker, probe.seedRuntime, goldenErrorType(err)))
		*probe = dispatchProbe{}
		bogus := append(slices.Clone(paths[key]), "--golden-unknown-flag")
		_, err = h.Dispatch(ctx, bogus)
		lines = append(lines, fmt.Sprintf("usage\t%s\tran=%t\ten=%s\tfr=%s",
			key, probe.ran, goldenUsageText(messages, err, i18n.English), goldenUsageText(messages, err, i18n.French)))
	}
	for _, key := range keys {
		for _, caller := range goldenCallers(h, messages) {
			*probe = dispatchProbe{}
			err := caller.call(context.Background(), paths[key])
			lines = append(lines, fmt.Sprintf("caller\t%s\t%s\tran=%t\terr=%s", key, caller.name, probe.ran, goldenErrorType(err)))
		}
	}
	return lines
}

type goldenCaller struct {
	name string
	call func(context.Context, []string) error
}

func goldenCallers(h *hub, messages *clitext.Messages) []goldenCaller {
	lang := languageSource(func() i18n.Language { return i18n.English })
	session := asSession{disp: h, session: goldenSessionName, lang: lang, messages: messages}
	operator := asOperator{disp: h, lang: lang, messages: messages}
	device := asDevice{hub: h, who: deviceIdentity{principal: authz.Principal{ID: "golden-human"}}, lang: lang, messages: messages}
	return []goldenCaller{
		{name: "session", call: func(ctx context.Context, args []string) error {
			_, err := session.Dispatch(ctx, args)
			return err
		}},
		{name: "operator", call: func(ctx context.Context, args []string) error {
			_, err := operator.Dispatch(ctx, args)
			return err
		}},
		{name: "device", call: func(ctx context.Context, args []string) error {
			_, err := device.Dispatch(ctx, args)
			return err
		}},
	}
}

func goldenArgvLines(keys []string, byKey map[string]contracts.Cmd) []string {
	var lines []string
	for _, key := range keys {
		cmd := byKey[key]
		args := make(map[string]string, len(cmd.Params))
		for _, param := range cmd.Params {
			args[param.Name] = "golden-value"
		}
		for _, asJSON := range []bool{false, true} {
			input := contracts.Input{Args: args, JSON: asJSON}
			lines = append(lines, fmt.Sprintf("argv\t%s\tjson=%t\t%s", key, asJSON, strings.Join(argvOf(cmd, input), " ")))
		}
	}
	return lines
}

func goldenErrorType(err error) string {
	if err == nil {
		return "-"
	}
	return fmt.Sprintf("%T", err)
}

func goldenUsageText(messages *clitext.Messages, err error, lang i18n.Language) string {
	if err == nil {
		return "-"
	}
	return strings.ReplaceAll(cli.Localize(messages, err, lang).Error(), "\n", " | ")
}

func goldenNodeLine(reg *cli.Registry, key string, cmd contracts.Cmd, path []string) string {
	access := "-"
	if declared := reg.AccessOf(path); declared != nil {
		access = string(declared.Resource) + "/" + declared.Level.String()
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
	fmt.Fprintf(&b, "decide\t%s\twrites=%t", key, authz.Writes(authz.RequestOf(reg.Index().Verb(path))))
	for i := range holders {
		fmt.Fprintf(&b, "\t%s=%s", holders[i].name, goldenVerdict(reg, path, holders[i]))
	}
	return b.String()
}

func goldenHumanLine(reg *cli.Registry, key string, path []string) string {
	bash := func(args ...string) approval.Request {
		return approval.Request{Tool: "Bash", Subject: strings.Join(append([]string{"herrscher"}, append(append([]string{}, path...), args...)...), " ")}
	}
	return fmt.Sprintf("human\t%s\tbare=%t\twith-default=%t", key, approval.RequiresHuman(bash(), reg.Index()), approval.RequiresHuman(bash("--default"), reg.Index()))
}

func goldenVerdict(reg *cli.Registry, path []string, holder goldenHolder) string {
	req := authz.RequestOf(reg.Index().Verb(path))
	req.Principal = holder.principal
	req.Subject = holder.subject
	req.Person = holder.person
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

func goldenTerminalFamilies() []string {
	return []string{"fixture-one", "fixture-two"}
}

func goldenDaemonLine(reg *cli.Registry, key string, path []string) string {
	routing := commandRouteOf(reg.Index(), path, false)
	seedLocal := len(path) > 1 && forwardedLocally()[path[1]]
	owned := "-"
	for _, prefix := range daemonOwned() {
		if len(path) >= len(prefix) && slices.Equal(path[:len(prefix)], prefix) {
			owned = strings.Join(prefix, " ")
			break
		}
	}
	sessionArg := sessionParamOf(reg.Index(), path)
	if sessionArg == "" {
		sessionArg = "-"
	}
	return fmt.Sprintf("daemon\t%s\tseed_local=%t\tdaemon=%s\tstate_locked=%t\towned=%s\tsession_arg=%s\tlocal_refusal_owned=%s\tlocal_refusal_unowned=%s\tmemory_open=%t",
		key, seedLocal, goldenDaemonName(routing.daemon), routing.stateLocked, owned, sessionArg,
		goldenLocalRefusal(routing, true), goldenLocalRefusal(routing, false), reg.Index().OpenFamilies()[strings.Fields(key)[0]])
}

func goldenDaemonName(daemon contracts.Daemon) string {
	names := map[contracts.Daemon]string{
		contracts.DaemonNone:      "none",
		contracts.DaemonIfRunning: "if-running",
		contracts.DaemonRequired:  "required",
	}
	if name, ok := names[daemon]; ok {
		return name
	}
	return "unknown"
}

func goldenLocalRefusal(routing commandRoute, ownsState bool) string {
	err := localRunRefusal(routing, ownsState)
	switch {
	case err == nil:
		return "-"
	case errors.Is(err, errDaemonRequired):
		return "daemon-required"
	case errors.Is(err, ErrStateLockBusy):
		return "state-lock-busy"
	}
	return "unexpected"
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
		authz.RefusalAttachOther:     "attach-other",
	}
	return names[kind]
}

func goldenRouteTarget(args []string) string {
	return route.Resolve(args[0], args[1:], goldenIsTerminal).String()
}

func goldenIsTerminal(family string) bool {
	return slices.Contains(goldenTerminalFamilies(), family)
}

func declaredOwnerMayWatch(t *testing.T) bool {
	t.Helper()
	h, _ := ownedHub(t)
	return h.mayWatchEvents(h.identified(authz.Principal{ID: declaredOwner}))
}

func goldenRouteInputs() [][]string {
	var inputs [][]string
	for _, name := range slices.Concat(route.ManageNames(), route.StartNames(), route.VerbNames()) {
		inputs = append(inputs, []string{name})
	}
	for _, sub := range route.WorktreeFacades() {
		inputs = append(inputs, []string{"worktree", sub})
	}
	for _, family := range goldenTerminalFamilies() {
		inputs = append(inputs, []string{family})
	}
	return append(
		inputs,
		[]string{"worktree", "list"},
		[]string{"fixture-two", "list"},
		[]string{"unknown-verb"},
		[]string{""},
	)
}

func goldenParseLines(t *testing.T, reg *cli.Registry, keys []string, paths map[string][]string, byKey map[string]contracts.Cmd) []string {
	t.Helper()
	h := authzHubOver(t, authzState(t, nil, nil), reg)
	ctx := WithLocalOperator(context.Background())
	messages := clitext.NewMessages()
	var lines []string
	for _, key := range keys {
		if _, err := h.Dispatch(ctx, paths[key]); err != nil {
			lines = append(lines, fmt.Sprintf("missing\t%s\ten=%s\tfr=%s", key, goldenUsageText(messages, err, i18n.English), goldenUsageText(messages, err, i18n.French)))
		}
		for _, param := range byKey[key].Params {
			if !param.ValueRequired {
				continue
			}
			_, err := h.Dispatch(ctx, append(slices.Clone(paths[key]), "--"+param.Name))
			lines = append(lines, fmt.Sprintf("novalue\t%s\t%s\ten=%s\tfr=%s", key, param.Name, goldenUsageText(messages, err, i18n.English), goldenUsageText(messages, err, i18n.French)))
		}
	}
	for _, sub := range route.WorktreeFacades() {
		for _, argv := range goldenWorktreeArgvs() {
			flags, err := goldenWorktreeFlags(sub, argv)
			lines = append(lines, fmt.Sprintf("worktree-flags\t%s\t%s\t%+v\terr=%s", sub, strings.Join(argv, " "), flags, goldenErrorType(err)))
		}
	}
	for _, argv := range goldenExportArgvs() {
		request, ok := goldenExportFile(argv)
		lines = append(lines, fmt.Sprintf("export-file\t%s\t%+v\tok=%t", strings.Join(argv, " "), request, ok))
	}
	for _, lang := range []i18n.Language{i18n.English, i18n.French} {
		claimed := &pluginKindClaimedError{messages: newHostMessages(), Kind: "golden-kind"}
		lines = append(lines, fmt.Sprintf("plugin-kind\t%s\t%s", lang, claimed.render(claimed.messages, lang)))
	}
	return lines
}

type goldenWorktreeFlagSet struct {
	sub          string
	repo         string
	name         string
	instance     string
	base         string
	force        bool
	worktreePath string
	op           string
	backend      string
	token        string
	manifest     string
	mcp          bool
}

func goldenWorktreeFlags(sub string, argv []string) (goldenWorktreeFlagSet, error) {
	input, err := parseWorktree(clitext.NewMessages(), sub, argv)
	if err != nil {
		return goldenWorktreeFlagSet{}, err
	}
	return goldenWorktreeFlagSet{
		sub:          sub,
		repo:         input.Get(worktreeParamRepo),
		name:         input.Get(paramName),
		instance:     input.Get(worktreeParamInstance),
		base:         input.Get(worktreeParamBase),
		force:        input.Bool(worktreeParamForce),
		worktreePath: input.Get(worktreeParamWorktree),
		op:           input.Get(worktreeParamOp),
		backend:      input.Get(worktreeParamBackend),
		token:        input.Get(worktreeParamToken),
		manifest:     input.Get(worktreeParamManifest),
		mcp:          input.Bool(worktreeParamMCP),
	}, nil
}

func goldenWorktreeArgvs() [][]string {
	return [][]string{
		{},
		{"--repo=/golden/repo", "--name=golden", "--force"},
		{"--worktree=/golden/wt", "--op=apply", "--backend=golden", "--token=golden", "--manifest={}", "--mcp"},
		{"--bogus"},
		{"--name"},
	}
}

type goldenExportRequest struct {
	recipient string
	out       string
}

func goldenExportFile(argv []string) (goldenExportRequest, bool) {
	if len(argv) == 0 || argv[0] != VaultVerbExport {
		return goldenExportRequest{}, false
	}
	input, err := ParseVaultExport(clitext.NewMessages(), argv[1:])
	if err != nil || len(input.Rest) > 0 {
		return goldenExportRequest{}, false
	}
	out, given := input.Lookup(VaultParamOut)
	if !given || out == "" || input.Get(VaultParamTo) == "" {
		return goldenExportRequest{}, false
	}
	return goldenExportRequest{recipient: input.Get(VaultParamTo), out: out}, true
}

func goldenExportArgvs() [][]string {
	return [][]string{
		{"export", "--to=golden", "--out=/golden/out"},
		{"export", "--to=golden"},
		{"export", "--out=/golden/out"},
		{"export", "--to", "golden", "--out", "/golden/out", "extra"},
		{"import", "--to=golden", "--out=/golden/out"},
		{},
	}
}

type goldenPartialError struct {
	output string
	cause  error
}

func (e goldenPartialError) Error() string { return e.cause.Error() }

func (e goldenPartialError) PartialOutput() string { return e.output }

func writeGoldenLines(b *strings.Builder, lines []string) {
	for _, line := range lines {
		fmt.Fprintln(b, line)
	}
}

func goldenRenderLines(t *testing.T) []string {
	t.Helper()
	var lines []string
	lines = append(lines, goldenConnectorSubjectLines(t)...)
	lines = append(lines, goldenDisplayedSubjectLines()...)
	lines = append(lines, goldenNoticeLines()...)
	lines = append(lines, goldenPartialLines()...)
	lines = append(lines, goldenRefusalLines(t)...)
	return lines
}

func goldenConnectorSubjectLines(t *testing.T) []string {
	t.Helper()
	connector := connectorstest.New(t, "alpha").Connector()
	verbs := newConnectorVerbs(newHostMessages(), clitext.NewMessages(), func() i18n.Language { return i18n.English }, state.NewState(t.TempDir()+"/state.json"), t.TempDir(), nil, connector)
	node, err := verbs.node()
	if err != nil {
		return []string{"connector-subject\terr=" + goldenErrorType(err)}
	}
	reg := cli.NewRegistry(clitext.NewMessages())
	if err = reg.Mount(contracts.Native(), node); err != nil {
		return []string{"connector-subject\terr=" + goldenErrorType(err)}
	}
	specs, err := reg.Specs(i18n.English)
	if err != nil && !errors.Is(err, clitext.ErrUndeclaredKey) {
		return []string{"connector-subject\terr=" + goldenErrorType(err)}
	}
	var lines []string
	for i := range specs {
		spec := specs[i]
		args := make(map[string]string, len(spec.Params))
		for _, param := range spec.Params {
			args[param.Name] = "golden-value"
		}
		subject, ok := verbs.subject(spec.Path, contracts.Input{Args: args})
		lines = append(lines, fmt.Sprintf("connector-subject\t%s\tok=%t\t%s", strings.Join(spec.Path, " "), ok, subject))
	}
	return lines
}

func goldenDisplayedSubjectLines() []string {
	cases := []struct {
		name string
		req  approval.Request
	}{
		{name: "verb-unshown", req: approval.Request{Tool: approval.VerbTool, Subject: "golden verb"}},
		{name: "verb-shown", req: approval.Request{Tool: approval.VerbTool, Subject: "golden verb", Shown: "golden shown"}},
		{name: "command", req: approval.Request{Tool: "shell", Subject: "curl -H 'Authorization: Bearer " + goldenCanary + "' https://example.test"}},
	}
	var lines []string
	for _, c := range cases {
		lines = append(lines, fmt.Sprintf("displayed\t%s\t%s", c.name, displayedSubject(c.req)))
	}
	return lines
}

type goldenKeptError struct {
	notice contracts.Notice
	kept   string
}

func (e goldenKeptError) Error() string { return "golden notice" }

func (e goldenKeptError) Notice() contracts.Notice { return e.notice }

func (e goldenKeptError) KeptBranch() string { return e.kept }

func goldenNoticeLines() []string {
	messages := clitext.NewMessages()
	notice := contracts.Notice{Code: contracts.CodeSessionCloseDirty, Args: []contracts.Arg{contracts.Text("Name", "golden")}}
	var lines []string
	for _, lang := range []i18n.Language{i18n.English, i18n.French} {
		for _, kept := range []string{"", "golden-branch"} {
			rendered := cli.Localize(messages, goldenKeptError{notice: notice, kept: kept}, lang)
			lines = append(lines, fmt.Sprintf("notice\t%s\tkept=%s\t%s", lang, kept, strings.ReplaceAll(rendered.Error(), "\n", " | ")))
		}
	}
	return lines
}

func goldenPartialLines() []string {
	cause := errors.New("golden cause")
	cases := []struct {
		name string
		err  error
	}{
		{name: "partial", err: goldenPartialError{output: "golden output", cause: cause}},
		{name: "wrapped-partial", err: fmt.Errorf("wrap: %w", goldenPartialError{output: "golden output", cause: cause})},
		{name: "no-output", err: goldenPartialError{cause: cause}},
		{name: "plain", err: cause},
		{name: "nil"},
	}
	var lines []string
	for _, c := range cases {
		lines = append(lines, fmt.Sprintf("partial\t%s\t%q", c.name, cli.PartialOutputOf(c.err)))
	}
	return lines
}

type goldenRefusalSample struct {
	name string
	err  error
}

func goldenRefusalSamples(t *testing.T) []goldenRefusalSample {
	t.Helper()
	samples := []goldenRefusalSample{
		{name: "other-person", err: &accessDeniedError{Refusal: authz.Refusal{Kind: authz.RefusalOtherPerson}}},
		{name: "needs-role", err: &accessDeniedError{Refusal: authz.Refusal{Kind: authz.RefusalNeedsRole}}},
		{name: "generic", err: &accessDeniedError{Refusal: authz.Refusal{Kind: authz.RefusalNoRole}}},
		{name: "reasoned", err: &accessDeniedError{Reason: "golden reason"}},
	}
	for _, sentinel := range accessRefusalSentinels() {
		samples = append(samples, goldenRefusalSample{name: refusalSentinelName(t, sentinel), err: sentinel})
	}
	return samples
}

func refusalSentinelName(t *testing.T, err error) string {
	t.Helper()
	sentinel, ok := errors.AsType[localized.SentinelError](err)
	if !ok {
		t.Fatalf("refusal sentinel %v carries no localized key", err)
	}
	return string(sentinel.Key())
}

func goldenRefusalLines(t *testing.T) []string {
	t.Helper()
	var lines []string
	messages := newHostMessages()
	for _, sample := range goldenRefusalSamples(t) {
		key := accessRefusalKey(sample.err)
		for _, lang := range []i18n.Language{i18n.English, i18n.French} {
			text, err := accessRefusalText(messages, lang, key)
			lines = append(lines, fmt.Sprintf("refusal\t%s\t%s\t%s\t%s\terr=%s", sample.name, key, lang, text, goldenErrorType(err)))
		}
	}
	return lines
}

func goldenRefusalLineFor(line, name string, lang i18n.Language) bool {
	fields := strings.Split(line, "\t")
	return len(fields) >= 4 && fields[0] == "refusal" && fields[1] == name && fields[3] == lang.String()
}

func TestEveryRecognizedRefusalSentinelHasAGoldenLine(t *testing.T) {
	raw, err := os.ReadFile(commandGoldenFile)
	if err != nil {
		t.Fatal(err)
	}
	golden := strings.Split(string(raw), "\n")
	for _, sentinel := range accessRefusalSentinels() {
		if !isAccessRefusal(sentinel) {
			t.Errorf("%v is listed as an access refusal but isAccessRefusal does not recognize it", sentinel)
		}
		name := refusalSentinelName(t, sentinel)
		for _, lang := range []i18n.Language{i18n.English, i18n.French} {
			if !slices.ContainsFunc(golden, func(line string) bool { return goldenRefusalLineFor(line, name, lang) }) {
				t.Errorf("recognized refusal %v has no %s refusal line in %s", sentinel, lang, commandGoldenFile)
			}
		}
	}
}
