// Package clitext renders the texts the herrscher command line shows to an
// operator: usage, help, confirmations and the final messages of each verb. Each
// message is a key of the catalog in locales, declared with its named parameters
// in the keys files, and rendered in the language the caller resolved with
// core/language.
package clitext

import (
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"slices"
	"sync"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/language"
	"github.com/Herrscherd/herrscher/core/msgcat"
)

//go:embed locales
var locales embed.FS

// Key names one message of the command line.
type Key string

// Params carries the named arguments of a message. Each entry fills the
// {{.Name}} field of that name, and a count entry, named Count, selects the
// plural form. Values are strings, booleans or integers.
type Params map[string]any

var (
	// ErrUndeclaredKey reports a key that no keys file declares.
	ErrUndeclaredKey = errors.New("message key not declared")
	// ErrParamsMismatch reports params that do not name exactly the fields the key declares.
	ErrParamsMismatch = errors.New("message params do not match the key")
)

func declaredKeys() map[Key][]string {
	return mergeDeclared(usageKeys(), cliKeys(), serveKeys(), bridgeKeys(), sessionKeys(), pluginKeys(), serviceKeys(), accountKeys(), manageKeys(), hostKeys(), hostKeyKeys(), hostRowKeys(), helpKeys(), hostErrKeys(), moveKeys(), settingKeys(), worktreeKeys(), gitKeys(), healthKeys(), spendKeys(), compactionKeys(), toolKeys(), setupKeys(), connectKeys(), forgeKeys(), sessionPRKeys(), sessionChangesKeys(), sessionCreateBaseKeys(), worktreeListKeys(), worktreeBranchesKeys(), mcpKeys(), mcpConnectKeys(), mcpHeaderKeys(), selfToolsKeys(), sessionCIKeys(), deviceKeys(), discoverKeys(), proxyKeys(), connectorKeys(), routeKeys(), stateKeys(), vaultKeys(), connectionKeys(), projectKeys(), agentKeys(), orgKeys(), sentinelDeclarations(), manageErrorKeys())
}

var hostCatalog = sync.OnceValues(func() (*i18n.Catalog, error) {
	return catalogWith(nil)
})

var hostMessages = sync.OnceValue(func() *Messages {
	cat, err := hostCatalog()
	return &Messages{cat: cat, declared: declaredKeys(), err: err}
})

func loadCatalog() (*i18n.Catalog, error) {
	plugins := pluginCatalogs()
	if len(plugins) == 0 {
		return hostCatalog()
	}
	return catalogWith(plugins)
}

const hostCatalogName = "host"

type namedCatalog struct {
	kind string
	fsys fs.FS
}

func pluginCatalogs() []namedCatalog {
	plugins := contracts.Default.Plugins()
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
	host, subErr := msgcat.Sub(locales)
	if subErr != nil {
		return nil, fmt.Errorf("command line locales: %w", subErr)
	}
	owners := make(map[string]string)
	if err := claimMessages(owners, namedCatalog{kind: hostCatalogName, fsys: host}); err != nil {
		return nil, err
	}
	sources := []fs.FS{host}
	for idx := range plugins {
		plugin := plugins[idx]
		if _, err := msgcat.Merge(nil, plugin.fsys); err != nil {
			return nil, fmt.Errorf("plugin %s message catalog: %w", plugin.kind, err)
		}
		if err := claimMessages(owners, plugin); err != nil {
			return nil, err
		}
		sources = append(sources, plugin.fsys)
	}
	merged, err := msgcat.Merge(nil, sources...)
	if err != nil {
		return nil, fmt.Errorf("message catalogs: %w", err)
	}
	return merged, nil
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
	ParamErr                = "Err"
	ParamStage              = "Stage"
	ParamDetail             = "Detail"
	ParamKey                = "Key"
	ParamName               = "Name"
	ParamField              = "Field"
	ParamNewName            = "NewName"
	ParamKind               = "Kind"
	ParamPrefix             = "Prefix"
	ParamOffset             = "Offset"
	ParamPath               = "Path"
	ParamLang               = "Lang"
	ParamMessage            = "Message"
	ParamVerb               = "Verb"
	ParamArg                = "Arg"
	ParamCategory           = "Category"
	ParamOwner              = "Owner"
	ParamPerson             = "Person"
	ParamConnection         = "Connection"
	ParamLevel              = "Level"
	ParamResource           = "Resource"
	ParamFailure            = "Failure"
	ParamWait               = "Wait"
	ParamModel              = "Model"
	ParamCount              = "Count"
	ParamCalls              = "Calls"
	ParamUnmeasured         = "Unmeasured"
	ParamOS                 = "OS"
	ParamArch               = "Arch"
	ParamOutput             = "Output"
	ParamSessions           = "Sessions"
	ParamSettings           = "Settings"
	ParamUsage              = "Usage"
	ParamEnvFile            = "EnvFile"
	ParamStart              = "Start"
	ParamEnd                = "End"
	ParamOrigin             = "Origin"
	ParamTask               = "Task"
	ParamVersion            = "Version"
	ParamInstalled          = "Installed"
	ParamRan                = "Ran"
	ParamVendor             = "Vendor"
	ParamState              = "State"
	ParamTo                 = "To"
	ParamSeq                = "Seq"
	ParamSchedule           = "Schedule"
	ParamTotal              = "Total"
	ParamPID                = "PID"
	ParamSocket             = "Socket"
	ParamTime               = "Time"
	ParamUptime             = "Uptime"
	ParamElapsed            = "Elapsed"
	ParamDays               = "Days"
	ParamHours              = "Hours"
	ParamMinutes            = "Minutes"
	ParamSeconds            = "Seconds"
	ParamListen             = "Listen"
	ParamStack              = "Stack"
	ParamStatus             = "Status"
	ParamNames              = "Names"
	ParamDuration           = "Duration"
	ParamCall               = "Call"
	ParamError              = "Error"
	ParamLimit              = "Limit"
	ParamHandoff            = "Handoff"
	ParamNote               = "Note"
	ParamBranch             = "Branch"
	ParamCommand            = "Command"
	ParamRepo               = "Repo"
	ParamReason             = "Reason"
	ParamStderr             = "Stderr"
	ParamTransport          = "Transport"
	ParamTools              = "Tools"
	ParamBytes              = "Bytes"
	ParamPermission         = "Permission"
	ParamChannel            = "Channel"
	ParamBanner             = "Banner"
	ParamApprovals          = "Approvals"
	ParamWhy                = "Why"
	ParamAccount            = "Account"
	ParamMode               = "Mode"
	ParamModes              = "Modes"
	ParamHome               = "Home"
	ParamFrom               = "From"
	ParamID                 = "ID"
	ParamRule               = "Rule"
	ParamRoles              = "Roles"
	ParamPrincipal          = "Principal"
	ParamGroup              = "Group"
	ParamRole               = "Role"
	ParamOwnSession         = "OwnSession"
	ParamHeld               = "Held"
	ParamNeeded             = "Needed"
	ParamServer             = "Server"
	ParamDropped            = "Dropped"
	ParamAccepted           = "Accepted"
	ParamPosition           = "Position"
	ParamWhat               = "What"
	ParamAllowed            = "Allowed"
	ParamEvery              = "Every"
	ParamCron               = "Cron"
	ParamWhen               = "When"
	ParamTarget             = "Target"
	ParamProvider           = "Provider"
	ParamSource             = "Source"
	ParamReply              = "Reply"
	ParamBrief              = "Brief"
	ParamHost               = "Host"
	ParamForge              = "Forge"
	ParamWhere              = "Where"
	ParamCadence            = "Cadence"
	ParamAgent              = "Agent"
	ParamAgents             = "Agents"
	ParamChannels           = "Channels"
	ParamChoicesWithoutAuto = "ChoicesWithoutAuto"
)

// ParamRollbackErr names the error of the rollback that followed a failed session switch.
const ParamRollbackErr = "RollbackErr"

// ParamRollback names the error of putting the previous MCP set back.
const ParamRollback = "Rollback"

// Messages is the catalog of the command line: the locales of herrscher and the
// catalogs of the plugins registered when it was built. Its owner builds it once,
// after its registrations, and passes it to every caller that renders a message.
type Messages struct {
	cat      *i18n.Catalog
	declared map[Key][]string
	err      error
}

// NewMessages reads the catalog of the command line from the locales and from the
// plugins registered in contracts.Default at the time of the call.
func NewMessages() *Messages {
	cat, err := loadCatalog()
	return &Messages{cat: cat, declared: declaredKeys(), err: err}
}

// Err returns the failure that kept the catalog from being built, or nil.
func (m *Messages) Err() error {
	return m.err
}

// Text renders key in lang with params. It refuses an undeclared key, and params
// that do not name exactly the fields the key declares.
func (m *Messages) Text(lang i18n.Language, key Key, params Params) (string, error) {
	if m.err != nil {
		return "", m.err
	}
	return render(m.cat, m.declared, lang, key, params)
}

// Failure returns an error that reads as key rendered in lang with params, and
// that still matches cause through errors.Is and errors.As. When key cannot be
// rendered, it returns that rendering error instead.
func (m *Messages) Failure(lang i18n.Language, cause error, key Key, params Params) error {
	text, err := m.Text(lang, key, params)
	if err != nil {
		return err
	}
	return failureError{text: text, cause: cause}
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

type failureError struct {
	text  string
	cause error
}

func (e failureError) Error() string { return e.text }

func (e failureError) Unwrap() error { return e.cause }

func render(cat *i18n.Catalog, declared map[Key][]string, lang i18n.Language, key Key, params Params) (string, error) {
	fields, known := declared[key]
	if !known {
		return renderPluginKey(cat, lang, key, params)
	}
	params = withDerived(fields, lang, params)
	if err := checkParams(fields, params); err != nil {
		return "", fmt.Errorf("%q: %w", key, err)
	}
	return cat.Message(lang, string(key), params)
}

func withDerived(fields []string, lang i18n.Language, params Params) Params {
	derived := params
	if wantsDerivation(fields, ParamChoices, params) {
		derived = withValue(derived, ParamChoices, language.Choices(lang))
	}
	if wantsDerivation(fields, ParamChoicesWithoutAuto, params) {
		derived = withValue(derived, ParamChoicesWithoutAuto, language.ChoicesWithoutAuto(lang))
	}
	return derived
}

func wantsDerivation(fields []string, name string, params Params) bool {
	return slices.Contains(fields, name) && params[name] == nil
}

func withValue(params Params, name string, value any) Params {
	out := maps.Clone(params)
	if out == nil {
		out = make(Params)
	}
	out[name] = value
	return out
}

func renderPluginKey(cat *i18n.Catalog, lang i18n.Language, key Key, params Params) (string, error) {
	if !cat.Has(string(key)) {
		return "", fmt.Errorf("%q: %w", key, ErrUndeclaredKey)
	}
	return cat.Message(lang, string(key), params)
}

func checkParams(fields []string, params Params) error {
	if len(fields) == len(params) && allNamed(fields, params) {
		return nil
	}
	return fmt.Errorf("takes %v, given %v: %w", fields, slices.Sorted(maps.Keys(params)), ErrParamsMismatch)
}

func allNamed(fields []string, params Params) bool {
	for name := range params {
		if !slices.Contains(fields, name) {
			return false
		}
	}
	return true
}

// Translator renders the messages of one block in one language. It keeps the
// first failure, so a block is written in one pass and its error is read once,
// at the end.
type Translator struct {
	lang     i18n.Language
	messages *Messages
	err      error
}

// For returns a translator that renders in lang.
func (m *Messages) For(lang i18n.Language) *Translator {
	return &Translator{lang: lang, messages: m, err: m.err}
}

// Text renders key with params. After a failure it returns the key itself, and
// Err reports the first failure.
func (t *Translator) Text(key Key, params Params) string {
	text, err := t.Render(key, params)
	if err != nil {
		t.fail(err)
		return string(key)
	}
	return text
}

// Render renders key with params and returns its failure to the caller instead of keeping it.
func (t *Translator) Render(key Key, params Params) (string, error) {
	return t.messages.Text(t.lang, key, params)
}

// Err returns the first failure of the translator, or nil.
func (t *Translator) Err() error {
	return t.err
}

func (t *Translator) fail(err error) {
	if err != nil && t.err == nil {
		t.err = err
	}
}

func mergeDeclared(groups ...map[Key][]string) map[Key][]string {
	out := make(map[Key][]string)
	for _, group := range groups {
		maps.Copy(out, group)
	}
	return out
}
