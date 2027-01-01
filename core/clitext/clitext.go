// Package clitext renders the texts the herrscher command line shows to an
// operator: usage, help, confirmations and the final messages of each verb. Each
// message is a key of the catalog in locales, declared with its named parameters
// in the keys files, and rendered in the language the caller resolved with
// core/language.
package clitext

import (
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"maps"
	"slices"
	"strings"
	"sync"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/language"
	"github.com/Herrscherd/herrscher/core/localized"
)

//go:embed locales
var locales embed.FS

// Key names one message of the command line.
type Key = localized.Key

// ExternalKey turns a message key that a plugin or an external contract supplies
// into a Key. Rendering refuses a key that no keys file declares, with
// ErrUndeclaredKey.
func ExternalKey(raw string) Key {
	return Key(raw)
}

// DeclaredKey turns a message key that an external contract names, such as the
// help of a command of this binary, into a Key only when a keys file declares it.
func DeclaredKey(raw string) (Key, error) {
	key := Key(raw)
	if _, declared := sharedDeclaredKeys()[key]; !declared {
		return "", fmt.Errorf("%w: %q", ErrUndeclaredKey, raw)
	}
	return key, nil
}

var sharedDeclaredKeys = sync.OnceValue(declaredKeys)

// CommandHelpKey is the help key of the command at path. It is derived from the path, so a mounted command declares no
// key of its own: the startup check verifies that every language has its text.
func CommandHelpKey(path []string) Key {
	return Key(commandHelpPrefix + strings.ReplaceAll(strings.Join(path, "."), "-", "_"))
}

const commandHelpPrefix = "cli.help.cmd."

// CommandFamilies names the families the host catalog documents, which is every native one: a command without its help text stops the host at start, and so does a catalog that cannot be read.
func CommandFamilies() []string {
	host, err := Locales()
	if err != nil {
		return nil
	}
	texts, err := i18n.Messages(i18n.English, host)
	if err != nil {
		return nil
	}
	families := make(map[string]bool)
	for key := range texts {
		if path, isHelp := strings.CutPrefix(key, commandHelpPrefix); isHelp {
			family, _, _ := strings.Cut(path, ".")
			families[strings.ReplaceAll(family, "_", "-")] = true
		}
	}
	return slices.Sorted(maps.Keys(families))
}

// Params carries the named arguments of a message. Each entry fills the
// {{.Name}} field of that name, and a count entry, named Count, selects the
// plural form. Values are strings, booleans or integers.
type Params = localized.Params

var (
	// ErrUndeclaredKey reports a key that no keys file declares.
	ErrUndeclaredKey = localized.ErrUndeclaredKey
	// ErrParamsMismatch reports params that do not name exactly the fields the key declares.
	ErrParamsMismatch = localized.ErrParamsMismatch
)

// HostTexts is the text of every key of the host catalog, by language.
type HostTexts map[i18n.Language]map[string]i18n.Plurals

// LoadHostTexts reads the host catalog in every language. Its owner loads it once and passes it to each check.
func LoadHostTexts() (HostTexts, error) {
	host, err := fs.Sub(locales, "locales")
	if err != nil {
		return nil, fmt.Errorf("command line locales: %w", err)
	}
	texts := make(HostTexts, len(i18n.Languages()))
	for _, lang := range i18n.Languages() {
		messages, err := i18n.Messages(lang, host)
		if err != nil {
			return nil, fmt.Errorf("command line messages in %s: %w", lang, err)
		}
		texts[lang] = messages
	}
	return texts, nil
}

// Untexted returns the languages of the host catalog in which key has no text.
func (t HostTexts) Untexted(key Key) []i18n.Language {
	var missing []i18n.Language
	for _, lang := range i18n.Languages() {
		if _, found := t[lang][string(key)]; !found {
			missing = append(missing, lang)
		}
	}
	return missing
}

// DeclaredKeys returns the keys the keys files declare, by name, with their named parameters.
func DeclaredKeys() map[string][]string {
	out := make(map[string][]string, len(sharedDeclaredKeys()))
	for key, fields := range sharedDeclaredKeys() {
		out[string(key)] = fields
	}
	return out
}

// Locales returns the host catalog sources, one directory per language.
func Locales() (fs.FS, error) {
	return fs.Sub(locales, "locales")
}

func declaredKeys() map[Key][]string {
	return mergeDeclared(usageKeys(), cliKeys(), serveKeys(), bridgeKeys(), sessionKeys(), pluginKeys(), serviceKeys(), accountKeys(), manageKeys(), hostKeys(), hostKeyKeys(), hostRowKeys(), stepKeys(), helpKeys(), hostErrKeys(), moveKeys(), settingKeys(), worktreeKeys(), gitKeys(), healthKeys(), spendKeys(), compactionKeys(), toolKeys(), setupKeys(), connectKeys(), forgeKeys(), issueKeys(), sessionPRKeys(), sessionPRVerdictKeys(), sessionPRReviewKeys(), sessionChangesKeys(), sessionCommentKeys(), sessionFilesKeys(), sessionCommitsKeys(), sessionGitKeys(), sessionCommitKeys(), sessionRevertKeys(), sessionPushKeys(), sessionCreateBaseKeys(), worktreeBranchesKeys(), worktreeDeleteBranchKeys(), worktreeDeleteKeys(), worktreeListKeys(), worktreeRulesKeys(), mcpKeys(), mcpConnectKeys(), mcpHeaderKeys(), selfToolsKeys(), sessionCIKeys(), deviceKeys(), discoverKeys(), proxyKeys(), condenseKeys(), connectorKeys(), routeKeys(), stateKeys(), stateErrKeys(), detailKeys(), vaultKeys(), connectionKeys(), projectKeys(), agentKeys(), botKeys(), orgKeys(), skillLibraryKeys(), skillProposalKeys(), skillUseKeys(), executionKeys(), coordinationKeys(), authzKeys(), notificationKeys(), inventoryKeys(), queueKeys(), accessKeys(), addKeys(), approvalKeys(), approveKeys(), checkpointKeys(), commandKeys(), configKeys(), daemonCoordinationKeys(), daemonKeys(), delegateKeys(), fanoutKeys(), forkKeys(), gatewayKeys(), gatewayRoutingKeys(), handoffKeys(), hookKeys(), hostsKeys(), lockKeys(), memoryKeys(), mentionKeys(), mergeKeys(), modelKeys(), modelsKeys(), outboundKeys(), personKeys(), provisionKeys(), remoteKeys(), reportKeys(), daemonRouteKeys(), runtimeKeys(), sealKeys(), seedKeys(), telemetryKeys(), turnKeys(), warnKeys(), workerModelsKeys(), noticeKeys())
}

var hostCatalog = sync.OnceValues(func() (*i18n.Catalog, error) {
	return catalogWith(nil)
})

var pluginCatalogMemo struct {
	mu      sync.Mutex
	built   bool
	plugins []namedCatalog
	cat     *i18n.Catalog
	err     error
}

func loadCatalog() (*i18n.Catalog, error) {
	plugins := pluginCatalogs()
	if len(plugins) == 0 {
		return hostCatalog()
	}
	return pluginCatalog(plugins)
}

func pluginCatalog(plugins []namedCatalog) (*i18n.Catalog, error) {
	pluginCatalogMemo.mu.Lock()
	defer pluginCatalogMemo.mu.Unlock()
	if !pluginCatalogMemo.built || !sameCatalogs(pluginCatalogMemo.plugins, plugins) {
		pluginCatalogMemo.cat, pluginCatalogMemo.err = catalogWith(plugins)
		pluginCatalogMemo.plugins = plugins
		pluginCatalogMemo.built = true
	}
	return pluginCatalogMemo.cat, pluginCatalogMemo.err
}

func sameCatalogs(previous, current []namedCatalog) bool {
	if len(previous) != len(current) {
		return false
	}
	for idx := range previous {
		if previous[idx].kind != current[idx].kind || !sameFS(previous[idx].fsys, current[idx].fsys) {
			return false
		}
	}
	return true
}

func sameFS(left, right fs.FS) bool {
	safe := true
	defer func() {
		if recover() != nil {
			safe = false
		}
	}()
	return safe && left == right
}

const hostCatalogName = "host"

type namedCatalog struct {
	kind string
	fsys fs.FS
}

func pluginCatalogs() []namedCatalog {
	plugins := plugin.Default.Plugins()
	catalogs := make([]namedCatalog, 0, len(plugins))
	for idx := range plugins {
		if plugins[idx].Catalog == nil {
			continue
		}
		catalogs = append(catalogs, namedCatalog{kind: plugins[idx].Manifest.Kind, fsys: plugins[idx].Catalog})
	}
	return catalogs
}

func catalogWith(plugins []namedCatalog) (*i18n.Catalog, error) {
	host, subErr := fs.Sub(locales, "locales")
	if subErr != nil {
		return nil, fmt.Errorf("command line locales: %w", subErr)
	}
	owners := make(map[string]string)
	if err := claimMessages(owners, namedCatalog{kind: hostCatalogName, fsys: host}); err != nil {
		return nil, err
	}
	sources := []fs.FS{host}
	for idx := range plugins {
		named := plugins[idx]
		if _, err := language.LoadLocales(nil, named.fsys); err != nil {
			return nil, fmt.Errorf("plugin %s message catalog: %w", named.kind, err)
		}
		if err := claimMessages(owners, named); err != nil {
			return nil, err
		}
		sources = append(sources, named.fsys)
	}
	catalog, err := language.LoadLocales(nil, sources...)
	if err != nil {
		return nil, fmt.Errorf("message catalogs: %w", err)
	}
	return catalog, nil
}

func claimMessages(owners map[string]string, catalog namedCatalog) error {
	ids, err := messageIDs(catalog.fsys)
	if err != nil {
		return fmt.Errorf("%s message catalog: %w", catalog.kind, err)
	}
	for _, messageID := range ids {
		if owner, taken := owners[messageID]; taken {
			return fmt.Errorf("message %q declared by both %s and %s: %w", messageID, owner, catalog.kind, i18n.ErrDuplicateKey)
		}
		owners[messageID] = catalog.kind
	}
	return nil
}

func messageIDs(fsys fs.FS) ([]string, error) {
	data, err := fs.ReadFile(fsys, "en.json")
	if err != nil {
		return nil, err
	}
	var entries []struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(data, &entries); err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(entries))
	for idx := range entries {
		ids = append(ids, entries[idx].ID)
	}
	return ids, nil
}

// Names of the params shared by several keys.
const (
	ParamStage       = "Stage"
	ParamDetail      = "Detail"
	ParamKey         = "Key"
	ParamName        = "Name"
	ParamField       = "Field"
	ParamNewName     = "NewName"
	ParamKind        = "Kind"
	ParamPrefix      = "Prefix"
	ParamOffset      = "Offset"
	ParamPath        = "Path"
	ParamTemp        = "Temp"
	ParamLang        = "Lang"
	ParamMessage     = "Message"
	ParamVerb        = "Verb"
	ParamArg         = "Arg"
	ParamCategory    = "Category"
	ParamOwner       = "Owner"
	ParamPerson      = "Person"
	ParamConnection  = "Connection"
	ParamLevel       = "Level"
	ParamResource    = "Resource"
	ParamFailure     = "Failure"
	ParamFormat      = "Format"
	ParamWait        = "Wait"
	ParamModel       = "Model"
	ParamCount       = "Count"
	ParamCheck       = "Check"
	ParamFailed      = "Failed"
	ParamLimit       = "Limit"
	ParamCalls       = "Calls"
	ParamUnmeasured  = "Unmeasured"
	ParamOS          = "OS"
	ParamArch        = "Arch"
	ParamOutput      = "Output"
	ParamSessions    = "Sessions"
	ParamSettings    = "Settings"
	ParamUsage       = "Usage"
	ParamEnvFile     = "EnvFile"
	ParamStart       = "Start"
	ParamEnd         = "End"
	ParamOrigin      = "Origin"
	ParamTask        = "Task"
	ParamVersion     = "Version"
	ParamInstalled   = "Installed"
	ParamRan         = "Ran"
	ParamVendor      = "Vendor"
	ParamState       = "State"
	ParamTo          = "To"
	ParamSeq         = "Seq"
	ParamSchedule    = "Schedule"
	ParamDone        = "Done"
	ParamTotal       = "Total"
	ParamPID         = "PID"
	ParamSocket      = "Socket"
	ParamTime        = "Time"
	ParamUptime      = "Uptime"
	ParamElapsed     = "Elapsed"
	ParamDays        = "Days"
	ParamHours       = "Hours"
	ParamMinutes     = "Minutes"
	ParamSeconds     = "Seconds"
	ParamListen      = "Listen"
	ParamStack       = "Stack"
	ParamStatus      = "Status"
	ParamNames       = "Names"
	ParamDuration    = "Duration"
	ParamCall        = "Call"
	ParamHandoff     = "Handoff"
	ParamNote        = "Note"
	ParamBranch      = "Branch"
	ParamCommand     = "Command"
	ParamRepo        = "Repo"
	ParamReason      = "Reason"
	ParamRow         = "Row"
	ParamStderr      = "Stderr"
	ParamTransport   = "Transport"
	ParamTools       = "Tools"
	ParamBytes       = "Bytes"
	ParamBefore      = "Before"
	ParamAfter       = "After"
	ParamPermission  = "Permission"
	ParamChannel     = "Channel"
	ParamBanner      = "Banner"
	ParamApprovals   = "Approvals"
	ParamWhy         = "Why"
	ParamAccount     = "Account"
	ParamMode        = "Mode"
	ParamModes       = "Modes"
	ParamMaxWait     = "MaxWait"
	ParamHome        = "Home"
	ParamFrom        = "From"
	ParamID          = "ID"
	ParamRule        = "Rule"
	ParamRoles       = "Roles"
	ParamPrincipal   = "Principal"
	ParamGroup       = "Group"
	ParamRole        = "Role"
	ParamOwnSession  = "OwnSession"
	ParamHeld        = "Held"
	ParamNeeded      = "Needed"
	ParamServer      = "Server"
	ParamDropped     = "Dropped"
	ParamAccepted    = "Accepted"
	ParamPosition    = "Position"
	ParamWhat        = "What"
	ParamAllowed     = "Allowed"
	ParamEvery       = "Every"
	ParamCron        = "Cron"
	ParamWhen        = "When"
	ParamTarget      = "Target"
	ParamProvider    = "Provider"
	ParamSource      = "Source"
	ParamReply       = "Reply"
	ParamBrief       = "Brief"
	ParamHost        = "Host"
	ParamForge       = "Forge"
	ParamWhere       = "Where"
	ParamCadence     = "Cadence"
	ParamAgent       = "Agent"
	ParamAgents      = "Agents"
	ParamChannels    = "Channels"
	ParamSubcommands = "Subcommands"
	ParamVerbs       = "Verbs"
	ParamViews       = "Views"
	ParamAttempts    = "Attempts"
	ParamBound       = "Bound"
	ParamCleanup     = "Cleanup"
	ParamCommands    = "Commands"
	ParamConflicts   = "Conflicts"
	ParamDecision    = "Decision"
	ParamDerived     = "Derived"
	ParamEffort      = "Effort"
	ParamEntry       = "Entry"
	ParamError       = "Error"
	ParamEvent       = "Event"
	ParamExcerpt     = "Excerpt"
	ParamExpected    = "Expected"
	ParamFallback    = "Fallback"
	ParamFamilies    = "Families"
	ParamGot         = "Got"
	ParamGrace       = "Grace"
	ParamKnown       = "Known"
	ParamLead        = "Lead"
	ParamLogins      = "Logins"
	ParamMapped      = "Mapped"
	ParamNotice      = "Notice"
	ParamOffered     = "Offered"
	ParamOffers      = "Offers"
	ParamParent      = "Parent"
	ParamRaw         = "Raw"
	ParamRefusal     = "Refusal"
	ParamRemedy      = "Remedy"
	ParamRequest     = "Request"
	ParamRequested   = "Requested"
	ParamSoul        = "Soul"
	ParamCap         = "Cap"
	ParamSpent       = "Spent"
	ParamSlash       = "Slash"
	ParamVariable    = "Variable"
	ParamWorker      = "Worker"
	ParamWorkers     = "Workers"
)

// Messages is the catalog of the command line: the locales of herrscher and the
// catalogs of the plugins registered when it was built. Its owner builds it once,
// after its registrations, and passes it to every caller that renders a message.
type Messages struct {
	catalogue   localized.Catalogue
	pluginTexts func() (HostTexts, error)
}

// NewMessages reads the catalog of the command line from the locales and from the
// plugins registered in plugin.Default at the time of the call.
func NewMessages() *Messages {
	cat, err := loadCatalog()
	if err != nil {
		return &Messages{catalogue: localized.Broken(err), pluginTexts: func() (HostTexts, error) { return nil, err }}
	}
	return newMessages(cat, pluginCatalogs())
}

// MessagesWithCatalogs reads the catalog of the command line from the locales and from
// the given plugin catalogs, keyed by plugin kind, instead of plugin.Default.
func MessagesWithCatalogs(catalogs map[string]fs.FS) (*Messages, error) {
	plugins := make([]namedCatalog, 0, len(catalogs))
	for kind, fsys := range catalogs {
		plugins = append(plugins, namedCatalog{kind: kind, fsys: fsys})
	}
	slices.SortFunc(plugins, func(a, b namedCatalog) int { return strings.Compare(a.kind, b.kind) })
	cat, err := catalogWith(plugins)
	if err != nil {
		return nil, err
	}
	return newMessages(cat, plugins), nil
}

func newMessages(cat *i18n.Catalog, plugins []namedCatalog) *Messages {
	declared := sharedDeclaredKeys()
	return &Messages{
		catalogue: localized.NewCatalogue(cat, func(key Key) ([]string, bool) {
			fields, found := declared[key]
			return fields, found
		}),
		pluginTexts: sync.OnceValues(func() (HostTexts, error) { return pluginTexts(plugins) }),
	}
}

func pluginTexts(plugins []namedCatalog) (HostTexts, error) {
	texts := make(HostTexts, len(i18n.Languages()))
	for _, lang := range i18n.Languages() {
		sources := make([]fs.FS, 0, len(plugins))
		for idx := range plugins {
			sources = append(sources, plugins[idx].fsys)
		}
		messages, err := i18n.Messages(lang, sources...)
		if err != nil {
			return nil, fmt.Errorf("plugin message catalogs in %s: %w", lang, err)
		}
		texts[lang] = messages
	}
	return texts, nil
}

// Untexted lists the languages in which a plugin catalog key has no message of its own.
func (m *Messages) Untexted(key Key) ([]i18n.Language, error) {
	texts, err := m.pluginTexts()
	if err != nil {
		return nil, err
	}
	return texts.Untexted(key), nil
}

// Err returns the failure that kept the catalog from being built, or nil.
func (m *Messages) Err() error {
	return m.catalogue.Err()
}

// Text renders key in lang with params. It refuses an undeclared key, and params
// that do not name exactly the fields the key declares.
func (m *Messages) Text(lang i18n.Language, key Key, params Params) (string, error) {
	return m.catalogue.Text(i18n.Resolve(lang), key, params)
}

// Failure returns an error that reads as key rendered in lang with params, and
// that still matches cause through errors.Is and errors.As. When key cannot be
// rendered, it returns that rendering error instead.
func (m *Messages) Failure(lang i18n.Language, cause error, key Key, params Params) error {
	if _, err := m.Text(lang, key, params); err != nil {
		return err
	}
	return localized.Wrap(m, lang, cause, key, params)
}

// CausedText returns key rendered in lang, followed by the detail of cause when there is one.
func (m *Messages) CausedText(lang i18n.Language, cause error, key Key, params Params) string {
	return m.For(lang).Text(key, params) + m.CauseDetail(lang, cause)
}

// CausedFailure returns an error that reads as key rendered in lang, followed by the detail of cause, and that wraps cause.
func (m *Messages) CausedFailure(lang i18n.Language, cause error, key Key, params Params) error {
	if _, err := m.Text(lang, key, params); err != nil {
		return err
	}
	return localized.WrapDetailed(m, lang, cause, key, params, func(lang i18n.Language) string {
		return m.CauseDetail(lang, cause)
	})
}

// CauseDetail renders the cause as the detail that follows a phrase, and lists the parts of a cause that joins several errors.
func (m *Messages) CauseDetail(lang i18n.Language, cause error) string {
	if cause == nil {
		return ""
	}
	return m.separator(lang, DetailCause, ": ") + m.renderCauses(lang, cause)
}

func (m *Messages) renderCauses(lang i18n.Language, cause error) string {
	branches := JoinedBranches(cause)
	if len(branches) == 0 {
		return m.causeText(lang, cause)
	}
	parts := make([]string, 0, len(branches))
	for _, branch := range branches {
		parts = append(parts, m.causeText(lang, branch))
	}
	return strings.Join(parts, m.separator(lang, DetailCauses, "; "))
}

func (m *Messages) causeText(lang i18n.Language, cause error) string {
	text, _ := m.ErrorText(lang, cause)
	return text
}

func (m *Messages) separator(lang i18n.Language, key Key, fallback string) string {
	text, err := m.Text(lang, key, nil)
	if err != nil {
		return fallback
	}
	return text
}

// CauseDetail renders cause as the detail that follows a phrase, against a catalog constructed for this call. See Text for when it is reserved.
func CauseDetail(lang i18n.Language, cause error) string {
	return NewMessages().CauseDetail(lang, cause)
}

// DetailOf joins detail, already rendered in the language of translator, to the phrase that precedes it.
func DetailOf(translator *Translator, detail string) string {
	return translator.Text(DetailCause, nil) + detail
}

// RootKeyed reports whether err itself, not an error it wraps, carries a catalog key.
func RootKeyed(err error) (localized.Keyed, bool) {
	keyed, found := any(err).(localized.Keyed)
	return keyed, found
}

// Text renders key in lang with params against a catalog built for this call.
// Each call rebuilds the catalog, so a caller that renders more than once holds a
// *Messages instead.
func Text(lang i18n.Language, key Key, params Params) (string, error) {
	return NewMessages().Text(lang, key, params)
}

// Failure returns an error that reads as key rendered in lang, built against a
// catalog constructed for this call. See Text for when it is reserved.
func Failure(lang i18n.Language, cause error, key Key, params Params) error {
	return NewMessages().Failure(lang, cause, key, params)
}

// For returns a translator that renders in lang, built against a catalog constructed
// for this call. See Text for when it is reserved.
func For(lang i18n.Language) *Translator {
	return NewMessages().For(lang)
}

// Translator renders the messages of one block in one language. It keeps the
// first failure, so a block is written in one pass and its error is read once,
// at the end.
type Translator = localized.Translator

// For returns a translator that renders in lang, or in English when lang is not one herrscher speaks.
func (m *Messages) For(lang i18n.Language) *Translator {
	return m.catalogue.For(i18n.Resolve(lang))
}

// External returns a function that renders in lang the texts a plugin names by their raw key.
func (m *Messages) External(lang i18n.Language) func(key string, params map[string]any) string {
	translator := m.For(lang)
	return func(key string, params map[string]any) string {
		return translator.Text(ExternalKey(key), params)
	}
}

// Line renders key in lang as one terminal line whose text params are escaped, or returns the key itself when it cannot be rendered.
func (m *Messages) Line(lang i18n.Language, key Key, params Params) string {
	return m.For(lang).Text(key, Printable(params))
}

func mergeDeclared(groups ...map[Key][]string) map[Key][]string {
	out := make(map[Key][]string)
	for _, group := range groups {
		maps.Copy(out, group)
	}
	return out
}
