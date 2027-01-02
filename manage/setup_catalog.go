package manage

import (
	"cmp"
	_ "embed"
	"encoding/json"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/host"
	"github.com/Herrscherd/herrscher/core/modelcatalog"
	"github.com/Herrscherd/herrscher/core/startupsecret"
)

const (
	envLanguage     = i18n.OperatorLanguageEnv
	envPolicy       = modelcatalog.EnvRoutePolicy
	envModel        = modelcatalog.EnvDefaultModel
	envGatewayURL   = startupsecret.GatewayURLVar
	envGatewayToken = startupsecret.GatewayTokenVar
)

//go:embed modules.json
var installableModules []byte

type setupModule struct {
	Path        string `json:"module"`
	Category    string `json:"category"`
	Kind        string `json:"kind"`
	Display     string `json:"display"`
	Order       int    `json:"order"`
	Recommended bool   `json:"recommended"`
	plugin      *plugin.Plugin
}

func (mod *setupModule) builtIn() bool { return strings.HasPrefix(mod.Path, hostModule+"/") }

func (mod *setupModule) compiledIn() bool { return mod.plugin != nil }

func (mod *setupModule) about() clitext.Key {
	if !mod.compiledIn() {
		return ""
	}
	return clitext.ExternalKey(mod.plugin.Setup.About)
}

func (mod *setupModule) screen() *plugin.SetupScreen {
	if !mod.compiledIn() {
		return nil
	}
	return mod.plugin.Setup.Screen
}

func (mod *setupModule) loginCommand() []string {
	if mod.plugin.Declaration == nil {
		return nil
	}
	return mod.plugin.Declaration.Login.Command
}

func (mod *setupModule) unsetVariables() []string {
	if mod.plugin.Declaration == nil {
		return nil
	}
	return mod.plugin.Declaration.StatusEnvDrop
}

func (mod *setupModule) fields() []plugin.SetupField {
	screen := mod.screen()
	if screen == nil {
		return nil
	}
	var fields []plugin.SetupField
	for index := range screen.Modes {
		fields = append(fields, screen.Modes[index].Fields...)
	}
	return fields
}

func (mod *setupModule) fieldID(field *plugin.SetupField) string {
	if field.Env != "" {
		return field.Env
	}
	return mod.Path + " " + field.Key
}

type setupModules []*setupModule

func availableModules() setupModules {
	modules, err := joinModules(plugin.Default.Plugins(), installableModules)
	if err != nil {
		slog.Error("read the installable modules", "err", err)
	}
	return modules
}

// InstallableGateways lists the chat gateways of the catalog that this build does not hold.
func InstallableGateways() []host.InstallableGateway {
	return availableModules().installableGateways()
}

func (modules setupModules) installableGateways() []host.InstallableGateway {
	missing := modules.in(catGateway).keep(func(mod *setupModule) bool { return !mod.compiledIn() })
	gateways := make([]host.InstallableGateway, 0, len(missing))
	for _, mod := range missing {
		gateways = append(gateways, host.InstallableGateway{Name: mod.Kind, Module: mod.Path, DisplayName: mod.Display})
	}
	return gateways
}

func joinModules(plugins []plugin.Plugin, installable []byte) (setupModules, error) {
	var modules setupModules
	for index := range plugins {
		declared := &plugins[index]
		if declared.Setup == nil || !slices.Contains(categories(), string(declared.Manifest.Category)) {
			continue
		}
		modules = append(modules, &setupModule{
			Path:        declared.Setup.Module,
			Category:    string(declared.Manifest.Category),
			Kind:        declared.Manifest.Kind,
			Display:     declared.Manifest.DisplayName,
			Order:       declared.Setup.Order,
			Recommended: declared.Setup.Recommended,
			plugin:      declared,
		})
	}
	var listed setupModules
	err := json.Unmarshal(installable, &listed)
	for _, mod := range listed {
		if modules.at(mod.Path) == nil && modules.find(mod.Category, mod.Kind) == nil {
			modules = append(modules, mod)
		}
	}
	slices.SortStableFunc(modules, compareModules)
	return modules, err
}

func compareModules(left, right *setupModule) int {
	return cmp.Or(
		cmp.Compare(slices.Index(categories(), left.Category), slices.Index(categories(), right.Category)),
		cmp.Compare(left.Order, right.Order),
		cmp.Compare(left.Kind, right.Kind),
	)
}

func (modules setupModules) at(path string) *setupModule {
	return modules.first(func(mod *setupModule) bool { return mod.Path == path })
}

func (modules setupModules) find(category, kind string) *setupModule {
	return modules.first(func(mod *setupModule) bool { return mod.Category == category && mod.Kind == kind })
}

func (modules setupModules) first(wanted func(*setupModule) bool) *setupModule {
	index := slices.IndexFunc(modules, wanted)
	if index < 0 {
		return nil
	}
	return modules[index]
}

func (modules setupModules) keep(wanted func(*setupModule) bool) setupModules {
	var kept setupModules
	for _, mod := range modules {
		if wanted(mod) {
			kept = append(kept, mod)
		}
	}
	return kept
}

func (modules setupModules) in(category string) setupModules {
	return modules.keep(func(mod *setupModule) bool { return mod.Category == category })
}

func (modules setupModules) optional(category string) setupModules {
	return modules.in(category).keep(func(mod *setupModule) bool { return !mod.builtIn() })
}

func (modules setupModules) builtIn() setupModules {
	return modules.keep((*setupModule).builtIn)
}

func (modules setupModules) compiledIn() setupModules {
	return modules.keep((*setupModule).compiledIn)
}

func (modules setupModules) configurable() setupModules {
	return modules.keep(func(mod *setupModule) bool { return mod.screen() != nil })
}

func (modules setupModules) recommendedKind(category string) string {
	mod := modules.optional(category).first(func(mod *setupModule) bool { return mod.Recommended })
	if mod == nil {
		return ""
	}
	return mod.Kind
}

func (modules setupModules) recommended() moduleSet {
	set := make(moduleSet)
	for _, mod := range modules {
		set[mod.Path] = mod.Recommended || mod.builtIn()
	}
	return set
}

func (modules setupModules) chosenFrom(paths []string) (moduleSet, []string) {
	set := make(moduleSet)
	for _, mod := range modules.builtIn() {
		set[mod.Path] = true
	}
	var extras []string
	for _, path := range paths {
		if modules.at(path) != nil {
			set[path] = true
			continue
		}
		extras = append(extras, path)
	}
	return set, extras
}

type setupCategory struct {
	category string
	title    clitext.Key
	sub      clitext.Key
	multi    bool
}

func setupCategories() []setupCategory {
	return []setupCategory{
		{catGateway, clitext.SetupCategoryGateway, clitext.SetupGatewaySub, true},
		{catBackend, clitext.SetupCategoryBackend, clitext.SetupBackendSub, true},
		{catMemory, clitext.SetupCategoryMemory, clitext.SetupCategoryMemory, false},
		{catOrchestrator, clitext.SetupCategoryOrchestrator, clitext.SetupCategoryOrchestrator, false},
		{catExtractor, clitext.SetupCategoryExtractor, clitext.SetupCategoryExtractor, false},
		{catSkills, clitext.SetupCategorySkills, clitext.SetupCategorySkills, true},
		{catCompactor, clitext.SetupCategoryCompactor, clitext.SetupCategoryCompactor, false},
	}
}

type moduleSet map[string]bool

func (set moduleSet) has(mod *setupModule) bool { return set[mod.Path] }

func (set moduleSet) toggle(group setupCategory, members setupModules, mod *setupModule) {
	if mod.builtIn() {
		return
	}
	if group.multi {
		set[mod.Path] = !set[mod.Path]
		return
	}
	set.unset(members)
	set[mod.Path] = true
}

func (set moduleSet) unset(members setupModules) {
	for _, member := range members {
		delete(set, member.Path)
	}
}

func (set moduleSet) count() int {
	total := 0
	for _, on := range set {
		if on {
			total++
		}
	}
	return total
}

func (set moduleSet) paths(extras []string) []string {
	paths := slices.Clone(extras)
	for path, on := range set {
		if on {
			paths = append(paths, path)
		}
	}
	slices.Sort(paths)
	return slices.Compact(paths)
}

type fieldRule struct {
	placeholder string
	secret      bool
	path        bool
	saved       bool
}

func fieldRules(modules setupModules) map[string]fieldRule {
	rules := map[string]fieldRule{
		envGatewayURL:   {saved: true},
		envGatewayToken: {saved: true, secret: true},
	}
	for _, mod := range modules {
		fields := mod.fields()
		for index := range fields {
			field := &fields[index]
			known := rules[mod.fieldID(field)]
			rules[mod.fieldID(field)] = fieldRule{
				placeholder: field.Placeholder,
				secret:      field.Secret || known.secret,
				path:        field.Path || known.path,
				saved:       field.Env != "",
			}
		}
	}
	return rules
}

type settingsDraft struct {
	initial map[string]string
	edits   map[string]string
	rules   map[string]fieldRule
}

func newDraft(initial map[string]string, rules map[string]fieldRule) settingsDraft {
	return settingsDraft{initial: initial, edits: make(map[string]string), rules: rules}
}

func (draft settingsDraft) value(key string) string {
	if edited, ok := draft.edits[key]; ok {
		return edited
	}
	return draft.initial[key]
}

func (draft settingsDraft) applied(key string) string {
	return appliedSetting(draft.rules[key].path, draft.value(key))
}

func (draft settingsDraft) set(key, value string) {
	if value == draft.initial[key] {
		delete(draft.edits, key)
		return
	}
	draft.edits[key] = value
}

func (draft settingsDraft) written() map[string]string {
	out := make(map[string]string, len(draft.edits))
	for key := range draft.edits {
		if rule, isField := draft.rules[key]; isField && !rule.saved {
			continue
		}
		out[key] = draft.applied(key)
	}
	return out
}

func setupEnvKeys(modules setupModules) []string {
	keys := []string{envPolicy, envModel, envLanguage}
	for key, rule := range fieldRules(modules) {
		if rule.saved {
			keys = append(keys, key)
		}
	}
	for _, mod := range modules.configurable() {
		for index := range mod.plugin.Manifest.Config {
			if env := mod.plugin.Manifest.Config[index].Env; env != "" && mod.screen().Validate != nil {
				keys = append(keys, env)
			}
		}
	}
	return keys
}

func readSettings(modules setupModules, getenv func(string) string) map[string]string {
	values := make(map[string]string)
	for _, key := range setupEnvKeys(modules) {
		if value := getenv(key); value != "" {
			values[key] = value
		}
	}
	return values
}

func expandHome(path string) string {
	rest, ok := strings.CutPrefix(strings.TrimSpace(path), "~")
	if !ok || (rest != "" && rest[0] != '/') {
		return path
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return path
	}
	return filepath.Join(home, rest)
}

func sortedKeys(values map[string]string) []string {
	return slices.Sorted(maps.Keys(values))
}
