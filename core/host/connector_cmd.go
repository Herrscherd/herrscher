package host

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/oauthflow"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/localized"
	"github.com/Herrscherd/herrscher/core/termpaint"
)

const (
	paramConnectorAgent  = "agent"
	paramConnectorAccess = "access"
	paramConnectorLimit  = "limit"
	paramConnectorGone   = "gone"
	verbList             = "list"
	verbLog              = "log"
	verbGrant            = "grant"
	verbRemove           = "remove"
	verbAdd              = "add"
	verbUsage            = "usage"
	verbPrune            = "prune"
	connectorLogDefault  = 50
	connectorLogMaximum  = 1000
	familyVerbWords      = 2
)

var (
	errConnectorNameMissing    = localized.NewSentinel(clitext.HostFaultConnectorNameMissing, "name an instance (see the list verb of its family)")
	errConnectorPruneTarget    = localized.NewSentinel(clitext.HostFaultConnectorPruneTarget, "name what to prune: --session <name>, or --gone for every session the daemon no longer holds")
	errConnectorMixedForms     = localized.NewSentinel(clitext.HostFaultConnectorMixedForms, "name the instance and the paths once each, either as words or as flags, and nothing more")
	errConnectorAgentMissing   = localized.NewSentinel(clitext.HostFaultConnectorAgentMissing, "name an agent, or * for every agent the instance does not name")
	errConnectorLocalForbidden = localized.NewSentinel(clitext.HostFaultConnectorLocalForbidden, "only a session or the operator's own terminal reads into or writes from a local file")
)

// Connectors returns the connectors of the plugins compiled in that the host
// accepts: each passes its declaration check, and its family is a connector
// word, none of the families in reserved, and none of an earlier connector. A
// refused connector is logged and left out.
func Connectors(statePath string, reserved []string, refused func(family string, err error)) []*contracts.Connector {
	plugins := contracts.Default.Connectors()
	declared := make([]*contracts.Connector, 0, len(plugins))
	for index := range plugins {
		if plugins[index].Connector != nil {
			declared = append(declared, plugins[index].Connector)
		}
	}
	return acceptedConnectors(declared, statePath, reserved, refused)
}

func acceptedConnectors(declared []*contracts.Connector, statePath string, reserved []string, refused func(family string, err error)) []*contracts.Connector {
	neighbours := stateNeighbours(statePath)
	accepted := make([]*contracts.Connector, 0, len(declared))
	families := make([]string, 0, len(declared))
	for _, connector := range declared {
		err := connector.Validate()
		if err == nil {
			err = contracts.ValidateFamily(connector.Family(), reserved, families)
		}
		if err == nil {
			err = connectors.CheckFamilyFiles(connector.Family())
		}
		if err == nil {
			err = connectors.CheckFamilyDir(filepath.Dir(statePath), connector.Family(), neighbours)
		}
		if err != nil {
			slog.Warn("a connector plugin was refused", "family", connector.Family(), "err", err)
			refused(connector.Family(), err)
			continue
		}
		accepted = append(accepted, connector)
		families = append(families, connector.Family())
	}
	return accepted
}

func connectorService(partDir string, store *state.State, connector *contracts.Connector) connectors.Service {
	catalog := connectors.Open(partDir, connector.Family())
	service := connectors.NewService(catalog, connector).Protecting(agent.ControlPaths())
	if store == nil {
		return service
	}
	return service.Tracking(stateDirectory{store: store})
}

type stateDirectory struct {
	store *state.State
}

func (d stateDirectory) Held() []connectors.Held {
	sessions := d.store.SnapshotSessions()
	held := make([]connectors.Held, 0, len(sessions))
	for index := range sessions {
		if sessions[index].Incarnation == "" {
			continue
		}
		held = append(held, connectors.Held{Name: sessions[index].Name, Incarnation: sessions[index].Incarnation, Parent: sessions[index].Parent})
	}
	return held
}

type connectorRemover interface {
	Remove(ctx context.Context, name string) (connectors.RevocationOutcome, error)
}

type connectorVerbs struct {
	family    string
	service   connectors.Service
	remover   connectorRemover
	store     *state.State
	hosts     *hostMessages
	messages  *clitext.Messages
	lang      languageSource
	notices   *noticeSlot
	signIns   *sync.Mutex
	ledger    *operatorPostLedger
	pending   *proposalLedger
	decisions *sync.Mutex
	claimed   map[string]struct{}
	retained  retainedWithdrawals
}

func newConnectorVerbs(hosts *hostMessages, cliMessages *clitext.Messages, lang languageSource, store *state.State, partDir string, notices *noticeSlot, connector *contracts.Connector) *connectorVerbs {
	service := connectorService(partDir, store, connector)
	return &connectorVerbs{
		family: connector.Family(), service: service, remover: service, store: store, hosts: hosts, messages: cliMessages, lang: lang, notices: notices,
		signIns: &sync.Mutex{}, ledger: newOperatorPostLedger(service.Catalog().Dir()),
		pending: newProposalLedger(service.Catalog().Dir()), decisions: &sync.Mutex{}, claimed: make(map[string]struct{}),
	}
}

func (v *connectorVerbs) connector() *contracts.Connector { return v.service.Connector() }

func (v *connectorVerbs) bindPeers(families []*contracts.Connector) {
	v.service = v.service.WithPeerFamilies(families)
	v.remover = v.service
}

func (v *connectorVerbs) commands() ([]contracts.Cmd, error) {
	family := v.family
	var decls cli.Declared
	decls.Add(contracts.New(family, verbList).Help(clitext.CmdHelpConnectorList).Reads().Do(v.list))
	decls.Add(contracts.New(family, verbLog).Help(clitext.CmdHelpConnectorLog).
		ValueParam(family, clitext.CmdParamConnectorInstance, false).
		ValueParam(paramConnectorAgent, clitext.CmdParamConnectorAgent, false).
		ValueParam(paramSession, clitext.CmdParamConnectorSession, false).
		ValueParam(paramConnectorLimit, clitext.CmdParamConnectorLimit, false).
		Reads().Do(v.log))
	decls.Add(contracts.New(family, verbGrant).Help(clitext.CmdHelpConnectorGrant).
		ValueParam(family, clitext.CmdParamConnectorInstance, false).
		Param(paramConnectorAgent, clitext.CmdParamConnectorAgent, true).
		Param(paramConnectorAccess, clitext.CmdParamConnectorAccess, true).
		Do(v.grant))
	decls.Add(contracts.New(family, verbRemove).Help(clitext.CmdHelpConnectorRemove).
		ValueParam(family, clitext.CmdParamConnectorInstance, false).
		Do(v.remove))
	decls.Add(v.addCommand())
	decls.Add(contracts.New(family, verbUsage).Help(clitext.CmdHelpConnectorUsage).Reads().Do(v.usage))
	decls.Add(contracts.New(family, verbPrune).Help(clitext.CmdHelpConnectorPrune).
		ValueParam(paramSession, clitext.CmdParamConnectorPruneSession, false).
		Param(paramConnectorGone, clitext.CmdParamConnectorPruneGone, false).
		Do(v.prune))

	for _, spec := range v.connector().Operations() {
		decls.Add(v.operationCommand(spec))
		if spec.Proposable {
			decls.Add(v.proposeCommand(spec))
		}
	}
	if v.proposable() {
		decls.All(v.proposalCommands())
	}
	return decls.Result()
}

func (v *connectorVerbs) paramsBuilder(verb, help string, spec contracts.OperationSpec) *contracts.Builder {
	builder := contracts.New(v.family, verb).Help(help)
	for _, param := range spec.Params {
		required := param.Required && (param.Role == contracts.ParamValue || param.Role == contracts.ParamLocalSource)
		builder = builder.ValueParam(param.Name, param.Help, required)
	}
	return builder
}

func (v *connectorVerbs) operationCommand(spec contracts.OperationSpec) (contracts.Cmd, error) {
	builder := v.paramsBuilder(spec.Name, spec.Help, spec)
	if spec.Effect == contracts.EffectRead {
		builder = builder.Reads()
	}
	access := spec.Access()
	builder = builder.Access(access.Resource, access.Level)
	return builder.Do(func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
		return v.runOperation(ctx, spec, input)
	})
}

func (v *connectorVerbs) operationOf(path []string) (contracts.OperationSpec, bool) {
	if len(path) != familyVerbWords || path[0] != v.family {
		return contracts.OperationSpec{}, false
	}
	return v.connector().Operation(path[1])
}

func (v *connectorVerbs) hostVerb(path []string) (string, bool) {
	if len(path) != familyVerbWords || path[0] != v.family {
		return "", false
	}
	switch path[1] {
	case verbList, verbLog, verbGrant, verbRemove, verbAdd, verbUsage, verbPrune:
		return path[1], true
	case verbProposals, verbKeep, verbIgnore:
		return path[1], v.proposable()
	}
	if _, proposed := v.proposedOperation(path); proposed {
		return verbPropose, true
	}
	return "", false
}

func (v *connectorVerbs) class(path []string) authz.ConnectorClass {
	if spec, ok := v.operationOf(path); ok {
		switch spec.Effect {
		case contracts.EffectRead:
			return authz.ConnectorRead
		case contracts.EffectWrite:
			return authz.ConnectorAsk
		case contracts.EffectSend:
			return authz.ConnectorSend
		case contracts.EffectAdmin:
			return authz.ConnectorOperatorOnly
		}
	}
	verb, ok := v.hostVerb(path)
	if !ok {
		return authz.NotConnector
	}
	switch verb {
	case verbList, verbLog:
		return authz.ConnectorRead
	case verbAdd, verbRemove:
		return authz.ConnectorAsk
	case verbPropose:
		return authz.ConnectorPropose
	}
	return authz.ConnectorOperatorOnly
}

func (v *connectorVerbs) request(spec contracts.OperationSpec, input contracts.Input) (connectors.Request, error) {
	request := connectors.Request{Operation: spec.Name, Paths: make(map[string]string), Values: make(map[string]string), Local: make(map[string]string)}
	rest := input.Rest
	for _, param := range spec.Params {
		if param.Role != contracts.ParamTarget && param.Role != contracts.ParamScopedPath {
			continue
		}
		value, flagged := input.Lookup(param.Name)
		if !flagged && len(rest) > 0 {
			value, rest = rest[0], rest[1:]
		}
		if param.Role == contracts.ParamTarget {
			request.Target = strings.TrimSpace(value)
		} else {
			request.Paths[param.Name] = value
		}
	}
	if len(rest) > 0 {
		return connectors.Request{}, errConnectorMixedForms
	}
	if request.Target == "" {
		return connectors.Request{}, errConnectorNameMissing
	}
	for _, param := range spec.Params {
		value, given := input.Lookup(param.Name)
		switch {
		case !given:
		case param.Role == contracts.ParamValue:
			request.Values[param.Name] = value
		case param.Role == contracts.ParamLocalSource, param.Role == contracts.ParamLocalSink:
			request.Local[param.Name] = value
		}
	}
	return request, nil
}

func (v *connectorVerbs) subjectArgs(spec contracts.OperationSpec, request connectors.Request) map[string]string {
	args := make(map[string]string)
	for _, param := range spec.Params {
		switch param.Role {
		case contracts.ParamTarget:
			args[param.Name] = request.Target
		case contracts.ParamScopedPath:
			args[param.Name] = request.Paths[param.Name]
		case contracts.ParamValue:
			if value, given := request.Values[param.Name]; given {
				args[param.Name] = value
			}
		case contracts.ParamLocalSource, contracts.ParamLocalSink:
			if value, given := request.Local[param.Name]; given {
				args[param.Name] = value
			}
		}
	}
	return args
}

func (v *connectorVerbs) subject(path []string, input contracts.Input) (string, bool) {
	if spec, ok := v.operationOf(path); ok {
		request, err := v.request(spec, input)
		if err != nil {
			return "", false
		}
		words, err := v.connector().Subject(spec.Name, v.subjectArgs(spec, request))
		if err != nil {
			return "", false
		}
		return verbSubject(words), true
	}
	verb, ok := v.hostVerb(path)
	if !ok || (verb != verbGrant && verb != verbRemove) {
		return "", false
	}
	instance, err := v.instanceOf(input)
	if err != nil {
		return "", false
	}
	words := []string{v.family, verb, instance}
	for _, flag := range []string{paramConnectorAgent, paramConnectorAccess} {
		if value, given := input.Lookup(flag); given {
			words = append(words, "--"+flag, value)
		}
	}
	return verbSubject(words), true
}

func (v *connectorVerbs) instanceOf(input contracts.Input) (string, error) {
	rest := input.Rest
	instance, flagged := input.Lookup(v.family)
	if !flagged && len(rest) > 0 {
		instance, rest = rest[0], rest[1:]
	}
	if len(rest) > 0 {
		return "", errConnectorMixedForms
	}
	instance = strings.TrimSpace(instance)
	if instance == "" {
		return "", errConnectorNameMissing
	}
	return instance, nil
}

func (v *connectorVerbs) caller(ctx context.Context) (connectors.Caller, error) {
	return connectorCallerOf(v.store, principalOf(ctx))
}

func connectorCallerOf(store *state.State, principal authz.Principal) (connectors.Caller, error) {
	operator, err := isOperatorPrincipal(store, principal)
	if err != nil {
		return connectors.Caller{}, err
	}
	if operator {
		return connectors.Operator(), nil
	}
	if principal.Session == "" {
		return connectors.Caller{}, nil
	}
	caller := connectors.Caller{Session: principal.Session}
	if store == nil {
		return caller, nil
	}
	if sess, ok := store.FindSession(principal.Session); ok {
		caller.Agent = sess.Agent
		caller.Incarnation = sess.Incarnation
		if sess.Host == "" || sess.Host == state.LocalHost {
			caller.Worktree = sess.Worktree
		}
	}
	return caller, nil
}

func isOperatorPrincipal(store *state.State, principal authz.Principal) (bool, error) {
	holder, err := heldBy(principal, store)
	if err != nil {
		return false, err
	}
	return holder == authz.Human(authz.RoleOwner) || holder == authz.Human(authz.RoleOperator), nil
}

func (v *connectorVerbs) localCaller(ctx context.Context) (connectors.Caller, error) {
	principal := principalOf(ctx)
	if principal.Session == "" && principal.ID != authz.LocalPrincipal {
		return connectors.Caller{}, errConnectorLocalForbidden
	}
	return v.caller(ctx)
}

func (v *connectorVerbs) language(ctx context.Context) i18n.Language {
	return clitext.CallerLanguage(ctx, v.lang)
}

func (v *connectorVerbs) text(ctx context.Context, key clitext.Key, params clitext.Params) string {
	return replyText(v.messages, v.language(ctx)).Text(key, params)
}

func (v *connectorVerbs) pluginText(lang i18n.Language) func(key string, params map[string]any) string {
	translator := replyText(v.messages, lang)
	return func(key string, params map[string]any) string {
		return translator.Text(clitext.ExternalKey(key), params)
	}
}

func (v *connectorVerbs) runOperation(ctx context.Context, spec contracts.OperationSpec, input contracts.Input) (contracts.Result, error) {
	request, err := v.request(spec, input)
	if err != nil {
		return contracts.Result{}, err
	}
	request = v.withOccupations(spec, request)
	caller, err := v.caller(ctx)
	if err != nil {
		return contracts.Result{}, err
	}
	if len(request.Local) > 0 {
		if caller, err = v.localCaller(ctx); err != nil {
			return contracts.Result{}, err
		}
	}
	return v.execute(ctx, spec, request, caller, input)
}

func (v *connectorVerbs) execute(ctx context.Context, spec contracts.OperationSpec, request connectors.Request, caller connectors.Caller, input contracts.Input) (contracts.Result, error) {
	result, err := v.service.Run(ctx, caller, request)
	if err != nil {
		return contracts.Result{}, v.runFailure(ctx, caller, request.Target, err)
	}
	return v.render(ctx, spec, request, result, input.JSON)
}

func (v *connectorVerbs) runFailure(ctx context.Context, caller connectors.Caller, target string, err error) error {
	if errors.Is(err, oauthflow.ErrReconnect) || errors.Is(err, oauthflow.ErrUnnamedRefusal) {
		v.tellReconnect(ctx, caller.Session, target)
	}
	return v.localizedFailure(ctx, err)
}

func (v *connectorVerbs) localizedFailure(ctx context.Context, err error) error {
	lang := i18n.Resolve(v.language(ctx))
	if journal, journaled := errors.AsType[*connectors.JournalError](err); journaled {
		return v.messages.CausedFailure(lang, journal.Cause, journal.Key(), nil)
	}
	if stalled, found := errors.AsType[*connectors.ForgetStalledError](err); found {
		failure := v.messages.CausedFailure(lang, stalled.Cause, clitext.HostFaultConnectorForgetStalled, nil)
		return localizedHostError{text: failure.Error(), cause: err}
	}
	var keyed localized.Keyed
	if !errors.As(err, &keyed) {
		return err
	}
	key := keyed.MessageKey()
	params := keyed.MessageParams()
	if _, textErr := v.messages.Text(lang, key, params); textErr != nil {
		return err
	}
	return v.messages.Failure(lang, err, key, params)
}

func (v *connectorVerbs) tellReconnect(ctx context.Context, session, instance string) {
	kind := ""
	if found, err := v.service.Catalog().Find(instance); err == nil {
		kind = found.Kind
	}
	v.notices.tellOperator(context.WithoutCancel(ctx), session, contracts.Notice{Code: contracts.CodeConnectorReconnect, Args: []contracts.Arg{contracts.Text(noticeParamFamily, v.family), contracts.Text(noticeParamInstance, instance), contracts.Text(noticeParamKind, kind)}})
}

func firstScopedPath(spec contracts.OperationSpec, result connectors.Result) string {
	for _, param := range spec.Params {
		if param.Role == contracts.ParamScopedPath {
			return result.Paths[param.Name].String()
		}
	}
	return ""
}

func (v *connectorVerbs) render(ctx context.Context, spec contracts.OperationSpec, request connectors.Request, result connectors.Result, asJSON bool) (contracts.Result, error) {
	path := firstScopedPath(spec, result)
	switch {
	case result.Copied:
		params := clitext.Params{clitext.ParamBytes: result.Bytes, clitext.ParamInstance: request.Target, clitext.ParamPath: path, clitext.ParamTo: localOf(spec, request, contracts.ParamLocalSink)}
		return contracts.DataResult(v.text(ctx, clitext.HostConnectorCopied, params)), nil
	case result.Sent:
		return contracts.DataResult(v.text(ctx, clitext.HostConnectorWrote, clitext.Params{clitext.ParamBytes: result.Bytes, clitext.ParamInstance: request.Target, clitext.ParamPath: path})), nil
	case result.Inline:
		return contracts.DataResult(result.Text), nil
	case result.Data != nil && asJSON:
		return contracts.DataResult(string(result.Data)), nil
	case result.Data != nil:
		view := contracts.TextView{Target: result.Target, Paths: result.Paths, Data: result.Data, Meta: result.Meta, Text: v.pluginText(v.language(ctx))}
		text, err := v.connector().Text(spec.Name, view)
		if errors.Is(err, contracts.ErrNoText) {
			return contracts.DataResult(string(result.Data)), nil
		}
		return contracts.DataResult(text), err
	}
	return contracts.DataResult(v.text(ctx, clitext.HostConnectorDone, clitext.Params{clitext.ParamFamily: v.family, clitext.ParamOperation: spec.Name, clitext.ParamInstance: request.Target})), nil
}

func localOf(spec contracts.OperationSpec, request connectors.Request, role contracts.ParamRole) string {
	for _, param := range spec.Params {
		if param.Role == role {
			return request.Local[param.Name]
		}
	}
	return ""
}

func (v *connectorVerbs) list(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	caller, err := v.caller(ctx)
	if err != nil {
		return contracts.Result{}, err
	}
	visible, err := v.service.Visible(ctx, caller)
	if err != nil {
		return contracts.Result{}, err
	}
	if input.JSON {
		return connectorJSON(visible)
	}
	if len(visible) == 0 {
		return contracts.DataResult(v.text(ctx, clitext.HostConnectorNone, clitext.Params{clitext.ParamFamily: v.family})), nil
	}
	lines := make([]string, 0, len(visible))
	for _, listed := range visible {
		lines = append(lines, v.listingLine(ctx, listed))
	}
	return contracts.DataResult(strings.Join(lines, "\n")), nil
}

func (v *connectorVerbs) listingLine(ctx context.Context, listed connectors.Listing) string {
	var access strings.Builder
	access.WriteString(listed.Default.String())
	for _, agent := range slices.Sorted(maps.Keys(listed.Agents)) {
		access.WriteString(", " + agent + ": " + listed.Agents[agent].String())
	}
	line := fmt.Sprintf("%s  %s  %s  %s", listed.Name, listed.Kind, listed.FolderList(), access.String())
	if listed.NeedsReconnect {
		line += "  " + v.text(ctx, clitext.HostConnectorNeedsReconnect, nil)
	}
	if listed.TokensUnreadable {
		line += "  " + v.text(ctx, clitext.HostConnectorTokensUnreadable, nil)
	}
	return line
}

func (v *connectorVerbs) log(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	limit := connectorLogDefault
	if raw := strings.TrimSpace(input.Get(paramConnectorLimit)); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 1 {
			return contracts.Result{}, &connectorLimitError{Family: v.family, Limit: raw}
		}
		limit = min(parsed, connectorLogMaximum)
	}
	filter := connectors.Filter{Instance: firstOf(input.Get(v.family), input.Rest), Agent: strings.TrimSpace(input.Get(paramConnectorAgent))}
	caller, err := v.caller(ctx)
	if err != nil {
		return contracts.Result{}, err
	}
	switch named := strings.TrimSpace(input.Get(paramSession)); {
	case caller.Session != "" && caller.Incarnation == "":
		return contracts.Result{}, connectors.ErrNoIncarnation
	case caller.Session != "":
		filter.Incarnation = caller.Incarnation
	case named != "":
		filter = v.sessionFilter(filter, named)
	}
	log, err := v.service.Log(filter, limit)
	if err != nil {
		return contracts.Result{}, err
	}
	if input.JSON {
		return connectorJSON(log)
	}
	lines := make([]string, 0, len(log.Entries)+1)
	for index := range log.Entries {
		entry := &log.Entries[index]
		line := journalLine(entry, replyText(v.messages, v.language(ctx)))
		if entry.Suppressed > 0 {
			line += "  " + v.text(ctx, clitext.HostConnectorLogSuppressed, clitext.Params{clitext.ParamCount: entry.Suppressed})
		}
		lines = append(lines, line)
	}
	if len(lines) == 0 {
		lines = append(lines, v.text(ctx, clitext.HostConnectorLogEmpty, clitext.Params{clitext.ParamFamily: v.family}))
	}
	if log.Unreadable > 0 {
		lines = append(lines, v.text(ctx, clitext.HostConnectorLogUnreadable, clitext.Params{clitext.ParamCount: log.Unreadable}))
	}
	return contracts.DataResult(strings.Join(lines, "\n")), nil
}

func (v *connectorVerbs) sessionFilter(filter connectors.Filter, name string) connectors.Filter {
	if v.store != nil {
		if sess, held := v.store.FindSession(name); held && sess.Incarnation != "" {
			filter.Incarnation = sess.Incarnation
			return filter
		}
	}
	filter.Session = name
	return filter
}

func connectorReasonKey(reason connectors.Reason) (clitext.Key, bool) {
	switch reason {
	case connectors.ReasonRefused:
		return clitext.HostConnectorReasonRefused, true
	case connectors.ReasonOperatorOnly:
		return clitext.HostConnectorReasonOperatorOnly, true
	case connectors.ReasonOperatorOnlyParam:
		return clitext.HostConnectorReasonOperatorOnlyParam, true
	case connectors.ReasonJournalFull:
		return clitext.HostConnectorReasonJournalFull, true
	case connectors.ReasonFailed:
		return clitext.HostConnectorReasonFailed, true
	case connectors.ReasonCopyNotPlaced:
		return clitext.HostConnectorReasonCopyNotPlaced, true
	case connectors.ReasonPruned:
		return clitext.HostConnectorReasonPruned, true
	case connectors.ReasonPathNotUTF8:
		return clitext.HostConnectorReasonPathNotUTF8, true
	case connectors.ReasonPathControl:
		return clitext.HostConnectorReasonPathControl, true
	case connectors.ReasonPathInvisible:
		return clitext.HostConnectorReasonPathInvisible, true
	case connectors.ReasonUnknownOperation:
		return clitext.HostConnectorReasonUnknownOperation, true
	case connectors.ReasonLocalSymlink:
		return clitext.HostConnectorReasonLocalSymlink, true
	case connectors.ReasonLocalShortName:
		return clitext.HostConnectorReasonLocalShortName, true
	case connectors.ReasonLocalPathProtected:
		return clitext.HostConnectorReasonLocalPathProtected, true
	case connectors.ReasonLocalPathOutside:
		return clitext.HostConnectorReasonLocalPathOutside, true
	}
	return "", false
}

func connectorOutcomeKey(outcome connectors.Outcome) clitext.Key {
	switch outcome {
	case connectors.OutcomeDone:
		return clitext.HostConnectorOutcomeDone
	case connectors.OutcomeRefused:
		return clitext.HostConnectorOutcomeRefused
	case connectors.OutcomeFailed:
		return clitext.HostConnectorOutcomeFailed
	case connectors.OutcomeUnsent:
		return clitext.HostConnectorOutcomeUnsent
	case connectors.OutcomeRequested:
		return clitext.HostConnectorOutcomeRequested
	}
	return clitext.HostConnectorOutcomeUnknown
}

func journalReasonParams(entry *connectors.Entry) clitext.Params {
	if entry.Reason != connectors.ReasonPruned {
		return nil
	}
	return clitext.Params{clitext.ParamCount: entry.Count}
}

func journalOutcome(outcome connectors.Outcome, translator *clitext.Translator) string {
	return translator.Text(connectorOutcomeKey(outcome), nil)
}

func journalLine(entry *connectors.Entry, translator *clitext.Translator) string {
	who := entry.Session
	if who == "" {
		who = "operator"
	}
	if entry.Agent != "" {
		who += " (" + entry.Agent + ")"
	}
	path := entry.Path
	if len(entry.Paths) > 1 {
		path = verbSubject(entry.Paths)
	}
	line := fmt.Sprintf("%s  %s  %s %s:%s  %s", entry.Time.UTC().Format(time.RFC3339), who, entry.Op, entry.Instance, path, journalOutcome(entry.Outcome, translator))
	if entry.Bytes > 0 {
		line += fmt.Sprintf("  %d bytes", entry.Bytes)
	}
	if key, known := connectorReasonKey(entry.Reason); known {
		reason := translator.Text(key, journalReasonParams(entry))
		if entry.Cause != "" {
			reason += clitext.DetailOf(translator, entry.Cause)
		}
		line += "  " + reason
	}
	return line
}

func (v *connectorVerbs) grant(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	instance, err := v.instanceOf(input)
	if err != nil {
		return contracts.Result{}, err
	}
	access, err := connectors.ParseAccess(strings.TrimSpace(input.Get(paramConnectorAccess)))
	if err != nil {
		return contracts.Result{}, err
	}
	named := strings.TrimSpace(input.Get(paramConnectorAgent))
	if named == "" {
		return contracts.Result{}, errConnectorAgentMissing
	}
	if err := v.service.Catalog().Update(ctx, instance, func(held *connectors.Instance) error {
		*held = held.WithAccess(named, access)
		return nil
	}); err != nil {
		return contracts.Result{}, err
	}
	return contracts.DataResult(v.text(ctx, clitext.HostConnectorGranted, clitext.Params{clitext.ParamInstance: instance, clitext.ParamAgent: named, clitext.ParamAccess: access.String()})), nil
}

func (v *connectorVerbs) usage(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	report, err := v.service.Usage(ctx)
	if err != nil {
		return contracts.Result{}, err
	}
	if input.JSON {
		return connectorJSON(report)
	}
	lines := make([]string, 0, len(report.Sessions)+len(report.Trees)+1)
	for _, session := range report.Sessions {
		lines = append(lines, fmt.Sprintf("%s  %s  %d", session.Session, session.Tree, session.Bytes))
	}
	for _, tree := range slices.Sorted(maps.Keys(report.Trees)) {
		lines = append(lines, v.text(ctx, clitext.HostConnectorUsageTree, clitext.Params{clitext.ParamName: tree, clitext.ParamBytes: report.Trees[tree]}))
	}
	lines = append(lines, v.text(ctx, clitext.HostConnectorUsageTotal, clitext.Params{clitext.ParamBytes: report.Total, clitext.ParamLimit: connectors.JournalMaxBytes}))
	return contracts.DataResult(strings.Join(lines, "\n")), nil
}

func (v *connectorVerbs) prune(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	session := strings.TrimSpace(input.Get(paramSession))
	var removal connectors.Removal
	var err error
	switch {
	case input.Bool(paramConnectorGone) && session == "":
		removal, err = v.service.PruneGone(ctx)
	case session != "" && !input.Bool(paramConnectorGone):
		removal, err = v.service.PruneSession(ctx, session)
	default:
		return contracts.Result{}, errConnectorPruneTarget
	}
	if err != nil {
		return contracts.Result{}, err
	}
	return contracts.DataResult(v.text(ctx, clitext.HostConnectorPruned, clitext.Params{clitext.ParamCount: removal.Files, clitext.ParamBytes: removal.Bytes})), nil
}

func (v *connectorVerbs) remove(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	instance, err := v.instanceOf(input)
	if err != nil {
		return contracts.Result{}, err
	}
	outcome, err := v.remover.Remove(ctx, instance)
	if err != nil {
		if outcome == connectors.RevocationNotConfirmed {
			text := v.text(ctx, clitext.HostFaultConnectorRevocationUnconfirmed, clitext.Params{clitext.ParamInstance: instance})
			return contracts.Result{}, localizedHostError{text: text, cause: err}
		}
		return contracts.Result{}, v.localizedFailure(ctx, err)
	}
	for _, key := range v.retained.dropInstance(ctx, instance) {
		v.warnStuck(v.notices, sessionNames(v.store), key)
	}
	var key clitext.Key = clitext.HostConnectorRemoved
	if outcome == connectors.RevocationNotConfirmed {
		key = clitext.HostConnectorRemovedUnconfirmed
	}
	return contracts.DataResult(v.text(ctx, key, clitext.Params{clitext.ParamInstance: instance})), nil
}

func (v *connectorVerbs) guard(ctx context.Context, session string, path []string, input contracts.Input, args []string) error {
	if verb, ok := v.hostVerb(path); ok && verb == verbAdd {
		return v.guardAdd(ctx, session, input, args)
	}
	spec, ok := v.operationOf(path)
	if !ok {
		return nil
	}
	if spec.Proposable {
		return &accessDeniedError{Reason: v.text(ctx, clitext.HostFaultConnectorCreateFromSession, clitext.Params{clitext.ParamOperation: spec.Name})}
	}
	request, err := v.request(spec, input)
	if err != nil {
		return err
	}
	caller, err := connectorCallerOf(v.store, authz.SessionPrincipal(session))
	if err != nil {
		return err
	}
	return v.service.Admit(ctx, caller, request)
}

func terminalText(text string) string {
	return termpaint.Escape(text).String()
}

func connectorJSON(value any) (contracts.Result, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return contracts.Result{}, err
	}
	return contracts.DataResult(string(raw)), nil
}

type connectorLimitError struct {
	Family string
	Limit  string
}

func (e *connectorLimitError) Error() string {
	return fmt.Sprintf("%s log: --limit takes a positive number, not %q", e.Family, e.Limit)
}
