package manage

import (
	"cmp"
	"errors"
	"os"
	"slices"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/localized"
)

type rowKind int

const (
	rowLine rowKind = iota
	rowAction
	rowChoice
	rowCheck
	rowField
)

type lineTone int

const (
	toneText lineTone = iota
	toneDim
	toneBold
	toneGroup
	toneInfo
	toneOK
	toneBad
	toneWarn
)

type setupRow struct {
	activate func(*setupModel) tea.Cmd
	text     string
	hint     string
	field    string
	tag      string
	kind     rowKind
	tone     lineTone
	on       bool
	dot      bool
}

func line(tone lineTone, text string) setupRow {
	return setupRow{kind: rowLine, tone: tone, text: text}
}

func info(label, value string) setupRow {
	return setupRow{kind: rowLine, tone: toneInfo, text: label, hint: value}
}

func blank() setupRow { return setupRow{kind: rowLine} }

func action(label, hint string, activate func(*setupModel) tea.Cmd) setupRow {
	return setupRow{kind: rowAction, text: label, hint: hint, activate: activate}
}

func choice(on bool, label, hint string, activate func(*setupModel) tea.Cmd) setupRow {
	return setupRow{kind: rowChoice, on: on, text: label, hint: hint, activate: activate}
}

func fieldRow(key, label, hint string) setupRow {
	return setupRow{kind: rowField, field: key, text: label, hint: hint}
}

func (model *setupModel) rows() []setupRow {
	switch model.screen {
	case screenWelcome:
		return model.welcomeRows()
	case screenModules:
		return model.moduleRows()
	case screenRoute:
		return model.routeRows()
	case screenReview:
		return model.reviewRows()
	case screenInstall:
		return model.installRows()
	case screenConnections:
		return model.connectionRows()
	case screenHub:
		return model.hubRows()
	}
	if mod := model.screenModule(); mod != nil {
		return model.configRows(mod)
	}
	return nil
}

func (model *setupModel) continueRow() setupRow {
	return action(model.text(clitext.SetupContinue, nil), "", func(target *setupModel) tea.Cmd { return target.next() })
}

func (model *setupModel) hostLine() string {
	if model.deps.compose() {
		return model.text(clitext.SetupHostSource, clitext.Params{clitext.ParamPath: model.deps.hostDir})
	}
	return model.text(clitext.SetupHostBinary, nil)
}

func (model *setupModel) envLine() string {
	if model.envExists {
		return model.text(clitext.SetupEnvFound, clitext.Params{clitext.ParamPath: model.deps.envPath})
	}
	return model.text(clitext.SetupEnvMissing, clitext.Params{clitext.ParamPath: model.deps.envPath})
}

func (model *setupModel) welcomeRows() []setupRow {
	return []setupRow{
		info(model.text(clitext.SetupLabelHost, nil), model.hostLine()),
		info(model.text(clitext.SetupLabelSettings, nil), model.envLine()),
		info(model.text(clitext.SetupLabelLanguage, nil), model.languageName(model.language())),
		blank(),
		line(toneBold, model.text(clitext.SetupWelcomeQuestion, nil)),
		action(model.text(clitext.SetupQuick, nil), model.text(clitext.SetupQuickHint, nil), func(target *setupModel) tea.Cmd { return target.quick() }),
		action(model.text(clitext.SetupCustom, nil), model.text(clitext.SetupCustomHint, nil), func(target *setupModel) tea.Cmd { return target.goTo(screenModules) }),
		action(model.text(clitext.SetupDashboard, nil), model.text(clitext.SetupDashboardHint, nil), func(target *setupModel) tea.Cmd { return target.openHub() }),
	}
}

func (model *setupModel) moduleRows() []setupRow {
	var rows []setupRow
	for _, group := range setupCategories() {
		var note clitext.Key = clitext.SetupModulesOne
		if group.multi {
			note = clitext.SetupModulesMany
		}
		rows = append(rows, setupRow{kind: rowLine, tone: toneGroup, text: model.text(group.title, nil), hint: model.text(note, nil)})
		rows = append(rows, model.groupRows(group)...)
	}
	return append(rows, blank(), line(toneDim, model.text(clitext.SetupModulesCount, clitext.Params{clitext.ParamCount: model.modules.count()})), model.continueRow())
}

func (model *setupModel) groupRows(group setupCategory) []setupRow {
	kind := rowChoice
	if group.multi {
		kind = rowCheck
	}
	members := model.available.in(group.category)
	rows := make([]setupRow, 0, len(members)+1)
	anyOn := false
	for _, mod := range members {
		row := setupRow{kind: kind, on: model.modules.has(mod), text: mod.Kind, hint: mod.Path, activate: toggleModule(group, members, mod)}
		switch {
		case mod.builtIn():
			row.tag = model.text(clitext.SetupModulesBuiltin, nil)
		case !mod.compiledIn():
			row.tag = model.text(clitext.SetupModuleLater, nil)
		}
		if about := mod.about(); about != "" {
			row.hint = model.text(about, nil)
		}
		anyOn = anyOn || row.on
		rows = append(rows, row)
	}
	if !group.multi {
		rows = append(rows, choice(!anyOn, model.text(clitext.SetupModuleNone, nil), "", func(target *setupModel) tea.Cmd {
			target.modules.unset(members)
			return nil
		}))
	}
	return rows
}

func toggleModule(group setupCategory, members setupModules, mod *setupModule) func(*setupModel) tea.Cmd {
	return func(target *setupModel) tea.Cmd {
		target.modules.toggle(group, members, mod)
		return nil
	}
}

func (model *setupModel) probeRows(mod *setupModule, label string) []setupRow {
	rows := []setupRow{action(label, "", func(target *setupModel) tea.Cmd { return target.runProbe(mod) })}
	result, ok := model.probes[mod.Path]
	if !ok {
		return rows
	}
	switch result.state {
	case probeRunning:
		rows = append(rows, line(toneDim, "  "+model.text(clitext.SetupProbeRunning, nil)))
	case probePassed:
		rows = append(rows, line(toneOK, "  ✓ "+msgCaused(model.messages, result.key, result.params, result.cause)))
	case probeFailed:
		rows = append(rows, line(toneBad, "  ✗ "+msgCaused(model.messages, result.key, result.params, result.cause)))
	case probeIdle:
	}
	return rows
}

func (model *setupModel) configRows(mod *setupModule) []setupRow {
	mode := model.mode(mod)
	rows := model.headingRows(mod)
	for index := range mode.Fields {
		rows = append(rows, model.configField(mod, mode, &mode.Fields[index]))
	}
	if len(mode.Fields) > 0 && mode.Form == "" {
		rows = append(rows, blank())
	}
	if mode.Check.Run != nil {
		rows = append(rows, model.probeRows(mod, model.checkLabel(mode))...)
	}
	return append(rows, blank(), model.continueRow())
}

func (model *setupModel) headingRows(mod *setupModule) []setupRow {
	screen := mod.screen()
	var rows []setupRow
	if screen.Title != "" {
		rows = append(rows, line(toneBold, model.text(clitext.ExternalKey(screen.Title), nil)))
	}
	if screen.Intro != "" {
		rows = append(rows, line(toneDim, model.text(clitext.ExternalKey(screen.Intro), nil)))
	}
	if len(screen.Modes) > 1 {
		for index := range screen.Modes {
			rows = append(rows, model.modeRow(mod, index))
		}
	}
	if len(rows) == 0 {
		return nil
	}
	return append(rows, blank())
}

func (model *setupModel) modeRow(mod *setupModule, index int) setupRow {
	mode := &mod.screen().Modes[index]
	label, hint := clitext.ExternalKey(mode.Label), clitext.ExternalKey(mode.Hint)
	if mode.Form == contracts.LoginKey && label == "" {
		label, hint = clitext.SetupAPIKey, cmp.Or(hint, clitext.SetupAPIKeyHint)
	}
	return choice(model.modes[mod.Path] == index, model.text(label, nil), model.optionalText(string(hint)), func(target *setupModel) tea.Cmd { return target.setMode(mod, index) })
}

func (model *setupModel) optionalText(key string) string {
	if key == "" {
		return ""
	}
	return model.text(clitext.ExternalKey(key), nil)
}

func (model *setupModel) configField(mod *setupModule, mode *contracts.SetupMode, field *contracts.SetupField) setupRow {
	label := clitext.ExternalKey(field.Label)
	if mode.Form == contracts.LoginKey && label == "" {
		label = clitext.SetupAPIKey
	}
	return fieldRow(mod.fieldID(field), model.text(label, nil), model.optionalText(field.Hint))
}

func (model *setupModel) checkLabel(mode *contracts.SetupMode) string {
	switch {
	case mode.Action != "":
		return model.text(clitext.ExternalKey(mode.Action), nil)
	case mode.Form == contracts.LoginKey:
		return model.text(clitext.SetupCheckKey, nil)
	}
	return model.text(clitext.SetupLogin, nil)
}

func (model *setupModel) setMode(mod *setupModule, index int) tea.Cmd {
	if model.modes[mod.Path] == index {
		return nil
	}
	model.eachSavedField(mod, func(key string) { model.draft.set(key, "") })
	model.modes[mod.Path] = index
	model.eachSavedField(mod, func(key string) { model.draft.set(key, model.fields[key].Value()) })
	delete(model.probes, mod.Path)
	return model.statusCheck(mod)
}

func (model *setupModel) eachSavedField(mod *setupModule, visit func(key string)) {
	for _, field := range model.mode(mod).Fields {
		if field.Env != "" {
			visit(field.Env)
		}
	}
}

func (model *setupModel) routeRows() []setupRow {
	policy := contracts.RoutePolicy(model.draft.value(envPolicy))
	rows := []setupRow{
		line(toneGroup, model.text(clitext.SetupRoutePolicy, nil)),
		choice(policy == contracts.PolicyAll, model.text(clitext.SetupRoutePolicyAll, nil), model.text(clitext.ManagePolicyAllHelp, nil), policyChoice(contracts.PolicyAll)),
		choice(policy == contracts.PolicyGatewayOnly, string(contracts.PolicyGatewayOnly), model.text(clitext.ManagePolicyGatewayHelp, nil), policyChoice(contracts.PolicyGatewayOnly)),
	}
	if policy == contracts.PolicyGatewayOnly {
		rows = append(
			rows,
			fieldRow(envGatewayURL, envGatewayURL, ""),
			fieldRow(envGatewayToken, envGatewayToken, model.text(clitext.ManageGatewayPairRequired, nil)),
		)
	}
	rows = append(rows, blank(), line(toneGroup, model.text(clitext.SetupRouteModel, nil)))
	rows = append(rows, model.modelRows()...)
	rows = append(rows, blank(), line(toneGroup, model.text(clitext.SetupRouteLang, nil)))
	current := model.language()
	for _, lang := range i18n.Languages() {
		rows = append(rows, choice(current == lang, model.languageName(lang), "", languageChoice(lang)))
	}
	if model.notice != nil {
		rows = append(rows, blank(), line(toneBad, model.noticeText()))
	}
	return append(rows, blank(), action(model.text(clitext.SetupContinue, nil), "", func(target *setupModel) tea.Cmd { return target.leaveRoute() }))
}

func (model *setupModel) noticeText() string {
	params := clitext.Params{clitext.ParamURL: envGatewayURL, clitext.ParamToken: envGatewayToken}
	if errors.Is(model.notice, errIncompleteCreds) {
		return model.text(clitext.ManageGatewayPairPartial, params)
	}
	return model.text(clitext.ManageGatewayPairMissing, params)
}

func policyChoice(policy contracts.RoutePolicy) func(*setupModel) tea.Cmd {
	return func(target *setupModel) tea.Cmd { return target.setPolicy(policy) }
}

func languageChoice(lang i18n.Language) func(*setupModel) tea.Cmd {
	return func(target *setupModel) tea.Cmd {
		target.draft.set(envLanguage, lang.String())
		return nil
	}
}

func (model *setupModel) language() i18n.Language {
	if lang, err := i18n.ParseLanguage(model.draft.value(envLanguage)); err == nil {
		return lang
	}
	return clitext.ClientLanguage()
}

func (model *setupModel) languageName(lang i18n.Language) string {
	if lang == i18n.French {
		return model.text(clitext.SetupLangFrench, nil)
	}
	return model.text(clitext.SetupLangEnglish, nil)
}

func (model *setupModel) modelRows() []setupRow {
	if model.route.loading {
		return []setupRow{line(toneDim, model.text(clitext.SetupProbeRunning, nil))}
	}
	current := model.draft.value(envModel)
	rows := []setupRow{choice(current == "", model.text(clitext.SetupRouteNoModel, nil), "", modelChoice(""))}
	if model.route.err != nil {
		rows = append(rows, line(toneWarn, msgCaused(model.messages, clitext.SetupRouteCatalogFailed, nil, localized.CauseError(model.route.err.Error()))))
	}
	offered := model.offeredModels()
	for idx := range offered {
		rows = append(rows, choice(current == offered[idx].ID, offered[idx].ID, offered[idx].Label, modelChoice(offered[idx].ID)))
	}
	return rows
}

func modelChoice(modelID string) func(*setupModel) tea.Cmd {
	return func(target *setupModel) tea.Cmd {
		target.draft.set(envModel, modelID)
		return nil
	}
}

func (model *setupModel) reviewRows() []setupRow {
	paths := model.modules.paths(model.extras)
	rows := []setupRow{action(model.text(clitext.SetupReviewPlugins, clitext.Params{clitext.ParamCount: len(paths)}), "", openSection(screenModules))}
	for _, path := range paths {
		rows = append(rows, line(toneOK, "  + "+shortModule(path)))
	}
	if !model.deps.compose() {
		rows = append(rows, line(toneDim, "  "+model.text(clitext.SetupReviewBinary, nil)))
	}
	rows = append(rows, blank(), line(toneGroup, model.text(clitext.SetupEnvFound, clitext.Params{clitext.ParamPath: model.deps.envPath})))
	rows = append(rows, model.settingRows()...)
	rows = append(rows, blank(), model.checksLine(), blank())
	var label clitext.Key = clitext.SetupReviewSave
	if model.deps.compose() {
		label = clitext.SetupReviewInstall
	}
	return append(rows, action(model.text(label, nil), "", func(target *setupModel) tea.Cmd { return target.goTo(screenInstall) }))
}

func (model *setupModel) settingRows() []setupRow {
	written := model.draft.written()
	if len(written) == 0 {
		return []setupRow{line(toneDim, "  "+model.text(clitext.SetupReviewNoChange, nil))}
	}
	keys := sortedKeys(written)
	rows := make([]setupRow, 0, len(keys))
	for _, key := range keys {
		rows = append(rows, action(key, model.shownValue(key, written[key]), openSection(model.settingScreen(key))))
	}
	return rows
}

func (model *setupModel) shownValue(key, value string) string {
	switch {
	case value == "":
		return model.text(clitext.SetupReviewUnset, nil)
	case model.draft.rules[key].secret:
		return strings.Repeat("•", maskLength)
	}
	return value
}

const maskLength = 8

func (model *setupModel) settingScreen(key string) setupScreen {
	for _, mod := range model.available.configurable() {
		if slices.ContainsFunc(mod.fields(), func(field contracts.SetupField) bool { return field.Env == key }) {
			return moduleScreen(mod)
		}
	}
	return screenRoute
}

func (model *setupModel) checksLine() setupRow {
	if failures := model.failedChecks(); failures > 0 {
		return line(toneWarn, model.text(clitext.SetupReviewWarnings, clitext.Params{clitext.ParamCount: failures}))
	}
	return line(toneOK, model.text(clitext.SetupReviewChecked, nil))
}

func (model *setupModel) installRows() []setupRow {
	rows := make([]setupRow, 0, len(model.install.steps)+outputTail)
	for idx := range model.install.steps {
		rows = append(rows, model.stepRows(&model.install.steps[idx])...)
	}
	if model.install.quitting && !model.install.finished() {
		rows = append(rows, blank(), line(toneWarn, model.text(clitext.SetupInstallStopping, nil)))
	}
	if !model.install.finished() {
		return rows
	}
	rows = append(rows, blank())
	switch {
	case model.install.err != nil:
		rows = append(rows, line(toneBad, model.text(clitext.SetupInstallFailed, nil)))
		rows = append(rows, model.restoreRows()...)
	default:
		rows = append(rows, line(toneOK, model.text(clitext.SetupInstallDone, nil)))
		rows = append(rows, model.trialRows()...)
		if model.install.trialsRunning() {
			return rows
		}
		rows = append(rows, model.outcomeRow())
	}
	return append(rows, blank(), action(model.text(clitext.SetupInstallHub, nil), "", func(target *setupModel) tea.Cmd { return target.openHub() }))
}

func (model *setupModel) outcomeRow() setupRow {
	if model.install.trialFailed() {
		return line(toneWarn, model.text(clitext.SetupTrialFailed, nil))
	}
	return line(toneDim, model.text(clitext.SetupInstallStart, clitext.Params{clitext.ParamCommand: serveCommand(invokedBinary(os.Args))}))
}

func (model *setupModel) trialRows() []setupRow {
	if len(model.install.trials) == 0 {
		return nil
	}
	rows := []setupRow{blank(), line(toneBold, model.text(clitext.SetupTrialTitle, nil))}
	for idx := range model.install.trials {
		trial := &model.install.trials[idx]
		switch trial.state {
		case probeRunning:
			rows = append(rows, line(toneDim, "  … "+trial.label))
		case probePassed:
			rows = append(rows, line(toneOK, "  ✓ "+trial.label))
		case probeFailed:
			rows = append(rows, model.failedTrialRows(trial)...)
		case probeIdle:
			rows = append(rows, line(toneDim, "  · "+trial.label))
		}
	}
	return rows
}

func (model *setupModel) failedTrialRows(trial *trialStep) []setupRow {
	rows := []setupRow{line(toneBad, "  ✗ "+trial.label)}
	failure := trialFailureLines(model.messages, trial.spec, trial.output, trial.err)
	for _, text := range failure[:len(failure)-1] {
		rows = append(rows, line(toneDim, "    "+text))
	}
	return append(rows, line(toneWarn, "    "+failure[len(failure)-1]))
}

func (model *setupModel) stepRows(step *installStep) []setupRow {
	switch step.state {
	case probeRunning:
		return []setupRow{line(toneDim, "  … "+step.label)}
	case probePassed:
		return []setupRow{line(toneOK, "  ✓ "+step.label)}
	case probeFailed:
		rows := []setupRow{line(toneBad, "  ✗ "+step.label)}
		for _, out := range strings.Split(step.output, "\n") {
			if out != "" {
				rows = append(rows, line(toneDim, "    "+out))
			}
		}
		return rows
	case probeIdle:
	}
	return []setupRow{line(toneDim, "    "+step.label)}
}

func (model *setupModel) restoreRows() []setupRow {
	switch {
	case model.install.cleanupErr != nil:
		return []setupRow{line(toneBad, model.install.cleanupErr.Error())}
	case model.install.restored:
		return []setupRow{line(toneDim, model.text(clitext.SetupInstallRestored, nil))}
	}
	return nil
}

func (model *setupModel) hubRows() []setupRow {
	rows := []setupRow{info(model.text(clitext.SetupLabelHost, nil), model.hostLine()), info(model.text(clitext.SetupLabelSettings, nil), model.envLine()), blank()}
	for _, section := range model.sections() {
		rows = append(rows, setupRow{kind: rowAction, dot: true, tone: section.tone, text: section.name, hint: section.state, activate: openSection(section.screen)})
	}
	return append(
		rows,
		blank(),
		line(toneDim, model.text(clitext.SetupHubShortcut, clitext.Params{clitext.ParamName: model.sampleSection()})),
		blank(),
		action(model.text(clitext.SetupHubSave, nil), "", openSection(screenReview)),
		action(model.text(clitext.SetupHubQuit, nil), "", func(*setupModel) tea.Cmd { return tea.Quit }),
	)
}

func (model *setupModel) sampleSection() string {
	for _, mod := range model.available.configurable() {
		return mod.Kind
	}
	return sectionRoute
}

type hubSection struct {
	name   string
	state  string
	screen setupScreen
	tone   lineTone
}

func (model *setupModel) sections() []hubSection {
	sections := []hubSection{model.connectionsSection(), {
		name:   model.text(clitext.SetupSectionModules, nil),
		state:  model.text(clitext.SetupModulesCount, clitext.Params{clitext.ParamCount: model.modules.count()}),
		screen: screenModules,
		tone:   toneOK,
	}}
	for _, mod := range model.available.configurable() {
		sections = append(sections, model.moduleSection(mod))
	}
	return append(sections, hubSection{name: model.text(clitext.SetupSectionRoute, nil), state: model.routeState(), screen: screenRoute, tone: toneOK})
}

type sectionState struct {
	text string
	tone lineTone
}

func (model *setupModel) moduleSection(mod *setupModule) hubSection {
	state := sectionState{tone: toneDim, text: model.text(clitext.SetupHubUnchecked, nil)}
	if model.modules.has(mod) {
		state = model.moduleState(mod)
	}
	return hubSection{name: mod.Kind, screen: moduleScreen(mod), state: state.text, tone: state.tone}
}

func (model *setupModel) moduleState(mod *setupModule) sectionState {
	if message := model.refusal(mod); message != nil {
		return sectionState{tone: toneBad, text: model.text(clitext.ExternalKey(message.Key), message.Params)}
	}
	if summary := model.summary(mod); summary != "" {
		return sectionState{tone: toneOK, text: summary}
	}
	result, checked := model.probes[mod.Path]
	switch {
	case checked && result.state == probeRunning:
		return sectionState{tone: toneDim, text: model.text(clitext.SetupProbeRunning, nil)}
	case checked:
		return model.resultState(result)
	case model.lacksRequired(mod):
		return sectionState{tone: toneBad, text: model.text(clitext.SetupHubMissing, nil)}
	}
	return sectionState{tone: toneOK, text: model.text(clitext.SetupHubConfigured, nil)}
}

func (model *setupModel) refusal(mod *setupModule) *contracts.SetupMessage {
	validate := mod.screen().Validate
	if validate == nil {
		return nil
	}
	config := contracts.PluginConfig{Settings: make(map[string]string)}
	for index := range mod.plugin.Manifest.Config {
		setting := &mod.plugin.Manifest.Config[index]
		config.Settings[setting.Key] = setting.Default
		if value := model.draft.applied(setting.Env); value != "" {
			config.Settings[setting.Key] = value
		}
	}
	return validate(config)
}

func (model *setupModel) summary(mod *setupModule) string {
	for _, field := range model.mode(mod).Fields {
		if field.Summary {
			return cmp.Or(model.draft.value(field.Env), field.Placeholder)
		}
	}
	return ""
}

func (model *setupModel) lacksRequired(mod *setupModule) bool {
	return slices.ContainsFunc(model.mode(mod).Fields, func(field contracts.SetupField) bool {
		return field.Required && model.draft.value(mod.fieldID(&field)) == ""
	})
}

func (model *setupModel) resultState(result probeResult) sectionState {
	tone := toneOK
	if result.state == probeFailed {
		tone = toneWarn
	}
	return sectionState{tone: tone, text: msgCaused(model.messages, result.key, result.params, result.cause)}
}

func (model *setupModel) routeState() string {
	policy := model.draft.value(envPolicy)
	if policy == "" {
		policy = model.text(clitext.SetupRoutePolicyAll, nil)
	}
	if chosen := model.draft.value(envModel); chosen != "" {
		return chosen + " · " + policy
	}
	return model.text(clitext.SetupRouteNoModel, nil) + " · " + policy
}
