package manage

import (
	"context"
	"errors"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/cursor"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/backend"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/modelcatalog"
)

const (
	keyEnter = "enter"
	keySpace = " "
)

type setupScreen string

const (
	screenWelcome     setupScreen = "welcome"
	screenModules     setupScreen = "modules"
	screenRoute       setupScreen = "route"
	screenReview      setupScreen = "review"
	screenInstall     setupScreen = "install"
	screenConnections setupScreen = "connections"
	screenHub         setupScreen = "hub"
)

const moduleScreenPrefix = "module:"

type setupDeps struct {
	modules     setupModules
	prober      setupProber
	forge       forgeLink
	login       func(ctx context.Context, path string, command setupCommand) tea.Cmd
	catalog     catalogFn
	relist      relistFn
	run         commandRunner
	envPath     string
	hostDir     string
	manifest    []byte
	binary      string
	abandonWait time.Duration
	trialWait   time.Duration
}

func (deps setupDeps) compose() bool { return deps.manifest != nil }

type routeModels struct {
	err     error
	policy  contracts.RoutePolicy
	entries []modelcatalog.Entry
	loading bool
}

type probeDoneMsg struct {
	input      string
	result     probeResult
	path       string
	afterLogin bool
}

type relistDoneMsg struct {
	err error
}

type loginDoneMsg struct {
	err  error
	path string
}

type catalogMsg struct {
	err     error
	policy  contracts.RoutePolicy
	entries []modelcatalog.Entry
}

type setupModel struct {
	ctx       context.Context
	messages  *clitext.Messages
	available setupModules
	modules   moduleSet
	fields    map[string]textinput.Model
	probes    map[string]probeResult
	modes     map[string]int
	notice    error
	deps      setupDeps
	draft     settingsDraft
	extras    []string
	route     routeModels
	forge     forgeState
	install   installRun
	screen    setupScreen
	base      setupScreen
	detour    setupScreen
	cursor    int
	envExists bool
}

func moduleScreen(mod *setupModule) setupScreen { return setupScreen(moduleScreenPrefix + mod.Path) }

func (model *setupModel) screenModule() *setupModule {
	path, isModule := strings.CutPrefix(string(model.screen), moduleScreenPrefix)
	if !isModule {
		return nil
	}
	return model.available.at(path)
}

func (model *setupModel) flowOrder() []setupScreen {
	order := []setupScreen{screenModules}
	for _, mod := range model.available.configurable() {
		order = append(order, moduleScreen(mod))
	}
	return append(order, screenRoute, screenReview)
}

type setupStart struct {
	ctx       context.Context
	getenv    func(string) string
	screen    setupScreen
	envExists bool
}

func newSetupModel(messages *clitext.Messages, deps setupDeps, start setupStart) *setupModel {
	available := deps.modules
	if !deps.compose() {
		available = available.compiledIn()
	}
	settings := readSettings(available, start.getenv)
	model := &setupModel{
		ctx:       start.ctx,
		messages:  messages,
		deps:      deps,
		available: available,
		draft:     newDraft(settings, fieldRules(available)),
		probes:    make(map[string]probeResult),
		modes:     startModes(available, settings),
		screen:    start.screen,
		base:      screenWelcome,
		detour:    screenWelcome,
		envExists: start.envExists,
	}
	model.modules, model.extras = model.startModules(settings)
	model.fields = model.newFields()
	if start.screen != screenWelcome {
		model.base = screenHub
	}
	return model
}

func startModes(available setupModules, settings map[string]string) map[string]int {
	modes := make(map[string]int)
	for _, mod := range available.configurable() {
		declared := mod.screen().Modes
		index := slices.IndexFunc(declared, func(mode plugin.SetupMode) bool { return modeSaved(&mode, settings) })
		modes[mod.Path] = max(index, 0)
	}
	return modes
}

func modeSaved(mode *plugin.SetupMode, settings map[string]string) bool {
	return slices.ContainsFunc(mode.Fields, func(field plugin.SetupField) bool { return field.Env != "" && settings[field.Env] != "" })
}

func (model *setupModel) startModules(settings map[string]string) (moduleSet, []string) {
	if model.deps.compose() {
		if paths, err := listPlugins(model.messages, string(model.deps.manifest)); err == nil {
			return model.available.chosenFrom(paths)
		}
	}
	set := model.available.recommended()
	for _, mod := range model.available.in(catBackend) {
		for _, field := range mod.fields() {
			if field.Secret && field.Env != "" && settings[field.Env] != "" {
				set[mod.Path] = true
			}
		}
	}
	return set, nil
}

func (model *setupModel) newFields() map[string]textinput.Model {
	fields := make(map[string]textinput.Model, len(model.draft.rules))
	for key, rule := range model.draft.rules {
		input := textinput.New()
		input.Prompt = ""
		input.SetValue(model.draft.value(key))
		input.Cursor.SetMode(cursor.CursorStatic)
		input.Placeholder = rule.placeholder
		if rule.secret {
			input.EchoMode = textinput.EchoPassword
			input.EchoCharacter = '•'
		}
		fields[key] = input
	}
	return fields
}

func (model *setupModel) mode(mod *setupModule) *plugin.SetupMode {
	return &mod.screen().Modes[model.modes[mod.Path]]
}

func (model *setupModel) text(key clitext.Key, params clitext.Params) string {
	return msg(model.messages, key, params)
}

func (model *setupModel) Init() tea.Cmd {
	model.syncFocus()
	return model.enter(model.screen)
}

func (model *setupModel) Update(message tea.Msg) (tea.Model, tea.Cmd) {
	switch typed := message.(type) {
	case tea.KeyMsg:
		cmd := model.key(typed)
		return model, cmd
	case probeDoneMsg:
		if mod := model.available.at(typed.path); mod != nil && typed.input == model.probeInput(mod) {
			model.probes[typed.path] = typed.result
			if typed.afterLogin && typed.result.state == probePassed {
				cmd := model.relistModels(mod)
				return model, cmd
			}
		}
	case relistDoneMsg:
		cmd := model.relistDone(typed)
		return model, cmd
	case loginDoneMsg:
		cmd := model.loginDone(typed)
		return model, cmd
	case catalogMsg:
		if typed.policy == model.route.policy {
			model.route = routeModels{policy: typed.policy, entries: typed.entries, err: typed.err}
		}
	case stepDoneMsg:
		cmd := model.stepDone(typed)
		return model, cmd
	case trialDoneMsg:
		cmd := model.trialDone(typed)
		return model, cmd
	case forgeStatusMsg:
		model.forgeStatusDone(typed)
	case forgeNoteMsg:
		cmd := model.forgeNoteShown(typed)
		return model, cmd
	case forgeConnectDoneMsg:
		cmd := model.forgeConnectDone(typed)
		return model, cmd
	}
	return model, nil
}

func (model *setupModel) key(press tea.KeyMsg) tea.Cmd {
	switch press.String() {
	case "ctrl+c":
		if model.install.running() || model.install.trialsRunning() {
			model.abortInstall()
			return nil
		}
		return tea.Quit
	case "up", "shift+tab":
		model.move(-1)
		return nil
	case "down", "tab":
		model.move(1)
		return nil
	case "esc":
		return model.back()
	}
	row, ok := model.current()
	if !ok {
		return nil
	}
	if row.kind == rowField {
		if press.Type == tea.KeyEnter {
			model.move(1)
			return nil
		}
		return model.typeInto(row.field, press)
	}
	switch press.String() {
	case keyEnter:
		if model.screen == screenModules && row.kind != rowAction {
			return model.next()
		}
		return row.activate(model)
	case keySpace:
		return row.activate(model)
	}
	return nil
}

func (model *setupModel) selectable() []setupRow {
	var rows []setupRow
	for _, row := range model.rows() {
		if row.kind != rowLine {
			rows = append(rows, row)
		}
	}
	return rows
}

func (model *setupModel) current() (setupRow, bool) {
	rows := model.selectable()
	if len(rows) == 0 {
		return setupRow{}, false
	}
	model.cursor = min(model.cursor, len(rows)-1)
	return rows[model.cursor], true
}

func (model *setupModel) move(delta int) {
	total := len(model.selectable())
	if total == 0 {
		return
	}
	model.cursor = (model.cursor + delta + total) % total
	model.syncFocus()
}

func (model *setupModel) syncFocus() {
	row, ok := model.current()
	for key := range model.fields {
		input := model.fields[key]
		if ok && row.kind == rowField && row.field == key {
			input.Focus()
		} else {
			input.Blur()
		}
		model.fields[key] = input
	}
}

func (model *setupModel) typeInto(key string, press tea.KeyMsg) tea.Cmd {
	input, cmd := model.fields[key].Update(press)
	model.fields[key] = input
	model.draft.set(key, input.Value())
	model.notice = nil
	for _, mod := range model.available.configurable() {
		if slices.Contains(model.checkedFields(mod), key) {
			delete(model.probes, mod.Path)
		}
	}
	return cmd
}

func (model *setupModel) checkedFields(mod *setupModule) []string {
	mode := model.mode(mod)
	var checked []string
	for index := range mode.Fields {
		if slices.Contains(mode.Check.Reads, mode.Fields[index].Key) {
			checked = append(checked, mod.fieldID(&mode.Fields[index]))
		}
	}
	return checked
}

func (model *setupModel) goTo(screen setupScreen) tea.Cmd {
	model.leaveScreen(screen)
	model.screen = screen
	model.cursor = 0
	model.notice = nil
	model.syncFocus()
	return model.enter(screen)
}

func (model *setupModel) shown(screen setupScreen) bool {
	path, isModule := strings.CutPrefix(string(screen), moduleScreenPrefix)
	return !isModule || model.modules[path]
}

func (model *setupModel) returnTarget() (setupScreen, bool) {
	if model.detour != screenWelcome {
		target := model.detour
		model.detour = screenWelcome
		return target, true
	}
	if model.base == screenHub && model.screen != screenHub {
		return screenHub, true
	}
	return screenWelcome, false
}

func (model *setupModel) next() tea.Cmd {
	if target, ok := model.returnTarget(); ok {
		return model.goTo(target)
	}
	order := model.flowOrder()
	for idx, screen := range order {
		if screen != model.screen {
			continue
		}
		for _, later := range order[idx+1:] {
			if model.shown(later) {
				return model.goTo(later)
			}
		}
	}
	return nil
}

func (model *setupModel) quick() tea.Cmd {
	model.leaveScreen(screenModules)
	model.screen = screenModules
	return model.next()
}

func (model *setupModel) back() tea.Cmd {
	switch model.screen {
	case screenWelcome, screenHub:
		return nil
	case screenInstall:
		if model.install.finished() && !model.install.trialsRunning() {
			return model.openHub()
		}
		return nil
	case screenModules, screenRoute, screenReview, screenConnections:
	}
	if target, ok := model.returnTarget(); ok {
		return model.goTo(target)
	}
	order := model.flowOrder()
	for idx := len(order) - 1; idx >= 0; idx-- {
		if order[idx] != model.screen {
			continue
		}
		for earlier := idx - 1; earlier >= 0; earlier-- {
			if model.shown(order[earlier]) {
				return model.goTo(order[earlier])
			}
		}
	}
	return model.goTo(screenWelcome)
}

func (model *setupModel) openHub() tea.Cmd {
	model.base = screenHub
	model.detour = screenWelcome
	return model.goTo(screenHub)
}

func openSection(screen setupScreen) func(*setupModel) tea.Cmd {
	return func(model *setupModel) tea.Cmd {
		if model.screen != screenHub {
			model.detour = model.screen
		}
		return model.goTo(screen)
	}
}

func (model *setupModel) enter(screen setupScreen) tea.Cmd {
	switch screen {
	case screenRoute:
		return model.loadCatalog()
	case screenHub:
		return model.checkEverything()
	case screenInstall:
		return model.startInstall()
	case screenConnections:
		return model.forgeStatus()
	case screenWelcome, screenModules, screenReview:
	}
	if mod := model.screenModule(); mod != nil {
		return model.statusCheck(mod)
	}
	return nil
}

func (model *setupModel) checkEverything() tea.Cmd {
	var checks []tea.Cmd
	for _, mod := range model.available.configurable() {
		checks = append(checks, model.statusCheck(mod))
	}
	return tea.Batch(append(checks, model.forgeStatus())...)
}

func (model *setupModel) statusCheck(mod *setupModule) tea.Cmd {
	if !model.modules.has(mod) || !model.mode(mod).SignsIn() {
		return nil
	}
	return model.probe(mod, false)
}

func (model *setupModel) probeInput(mod *setupModule) string {
	inputs := []string{strconv.Itoa(model.modes[mod.Path])}
	for _, key := range model.checkedFields(mod) {
		inputs = append(inputs, model.draft.value(key))
	}
	return strings.Join(inputs, "\x00")
}

func (model *setupModel) probeRequest(mod *setupModule) probeRequest {
	mode := model.mode(mod)
	request := probeRequest{check: mode.Check.Run, values: make(map[string]string), unset: mod.unsetVariables()}
	for index := range mode.Fields {
		field := &mode.Fields[index]
		if !slices.Contains(mode.Check.Reads, field.Key) {
			continue
		}
		value := model.draft.applied(mod.fieldID(field))
		request.values[field.Key] = value
		if field.Secret {
			request.secrets = append(request.secrets, value)
		}
	}
	return request
}

func (model *setupModel) probe(mod *setupModule, afterLogin bool) tea.Cmd {
	model.probes[mod.Path] = probeResult{state: probeRunning}
	request, input, parent, prober := model.probeRequest(mod), model.probeInput(mod), model.ctx, model.deps.prober
	request.loginExpected = afterLogin || model.mode(mod).Form == backend.LoginKey
	return func() tea.Msg {
		return probeDoneMsg{path: mod.Path, input: input, result: prober.ask(parent, request), afterLogin: afterLogin}
	}
}

func (model *setupModel) runProbe(mod *setupModule) tea.Cmd {
	if model.mode(mod).SignsIn() {
		model.probes[mod.Path] = probeResult{state: probeRunning}
		argv := mod.loginCommand()
		return model.deps.login(model.ctx, mod.Path, setupCommand{name: argv[0], args: argv[1:]})
	}
	return model.probe(mod, false)
}

func (model *setupModel) loginDone(done loginDoneMsg) tea.Cmd {
	mod := model.available.at(done.path)
	if mod == nil {
		return nil
	}
	if errors.Is(done.err, exec.ErrNotFound) {
		model.probes[mod.Path] = failed(clitext.SetupCLIMissing, clitext.Params{clitext.ParamName: mod.loginCommand()[0]})
		return nil
	}
	return model.probe(mod, true)
}

func (model *setupModel) relistModels(mod *setupModule) tea.Cmd {
	if mod.Category != catBackend || model.deps.relist == nil {
		return nil
	}
	ctx, relist, vendor := model.ctx, model.deps.relist, mod.Kind
	return func() tea.Msg { return relistDoneMsg{err: relist(ctx, vendor)} }
}

func (model *setupModel) relistDone(done relistDoneMsg) tea.Cmd {
	if done.err != nil {
		model.notice = done.err
	}
	if model.screen != screenRoute {
		return nil
	}
	return model.loadCatalog()
}

func execLogin(ctx context.Context, path string, command setupCommand) tea.Cmd {
	return tea.ExecProcess(command.process(ctx), func(err error) tea.Msg { return loginDoneMsg{path: path, err: err} })
}

func (model *setupModel) loadCatalog() tea.Cmd {
	policy := contracts.RoutePolicy(model.draft.value(envPolicy))
	model.route = routeModels{policy: policy, loading: true}
	fetch := model.deps.catalog
	if fetch == nil {
		model.route.loading = false
		return nil
	}
	ctx := model.ctx
	return func() tea.Msg {
		entries, err := fetch(ctx, policy)
		return catalogMsg{policy: policy, entries: entries, err: err}
	}
}

func (model *setupModel) setPolicy(policy contracts.RoutePolicy) tea.Cmd {
	model.draft.set(envPolicy, string(policy))
	model.notice = nil
	return model.loadCatalog()
}

func (model *setupModel) offeredModels() []modelcatalog.Entry {
	var offered []modelcatalog.Entry
	for idx := range model.route.entries {
		if mod := model.available.find(catBackend, model.route.entries[idx].Vendor); mod != nil && model.modules.has(mod) {
			offered = append(offered, model.route.entries[idx])
		}
	}
	return offered
}

func (model *setupModel) leaveRoute() tea.Cmd {
	policy := contracts.RoutePolicy(model.draft.value(envPolicy))
	if err := gatewayPairError(policy, model.draft.value(envGatewayURL), model.draft.value(envGatewayToken)); err != nil {
		model.notice = err
		return nil
	}
	return model.next()
}

func gatewayPairError(policy contracts.RoutePolicy, url, token string) error {
	if policy != contracts.PolicyGatewayOnly {
		return nil
	}
	switch {
	case url == "" && token == "":
		return errNoGatewayCreds
	case url == "" || token == "":
		return errIncompleteCreds
	}
	return nil
}

func (model *setupModel) failedChecks() int {
	total := 0
	for path, result := range model.probes {
		if result.state == probeFailed && model.modules[path] {
			total++
		}
	}
	return total
}
