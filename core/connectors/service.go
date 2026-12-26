package connectors

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"slices"
	"time"
	"unicode/utf8"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/oauthflow"
	"github.com/Herrscherd/herrscher/core/localized"
	"github.com/Herrscherd/herrscher/core/vault"
)

const (
	// InlineBytes is the largest stream a call returns as text, when it names no local sink.
	InlineBytes = 1 << 20
	reasonRunes = 300
	gitSegment  = ".git"
)

var (
	// ErrNoWorktree reports a session that has no worktree to read from or write to.
	ErrNoWorktree = localized.NewSentinel(clitext.HostFaultConnectorNoWorktree, "the session has no worktree to hold the file")
	// ErrLocalPathOutside reports a session path that leaves its worktree, or an operator path that is not absolute.
	ErrLocalPathOutside = localized.NewSentinel(clitext.HostFaultConnectorLocalOutside, "the path leaves the worktree of the session, or the operator gave a path that is not absolute")
	// ErrNoIncarnation reports a session the daemon holds no identity for, which never reaches an instance since its journal could be read by a later session of the same name.
	ErrNoIncarnation = localized.NewSentinel(clitext.HostFaultNoIncarnation, "this session has no persisted identity in the daemon's state, so it reaches no connector")
	// ErrNoDirectory reports a prune of the sessions gone from a service that does not know the daemon's sessions.
	ErrNoDirectory = localized.NewSentinel(clitext.HostFaultConnectorNoDirectory, "only the daemon, which knows its sessions, prunes the journal of the sessions gone")
	// ErrNotRegularFile reports a local source that is not a regular file.
	ErrNotRegularFile = localized.NewSentinel(clitext.HostFaultConnectorNotRegularFile, "the source is not a regular file")
	// ErrPathRequired reports an operation that needs a path and got the root of the instance.
	ErrPathRequired = localized.NewSentinel(clitext.HostFaultConnectorPathRequired, "name a path inside the instance")
	// ErrOperatorOnly reports an admin operation a session asked for: only the operator runs it.
	ErrOperatorOnly = localized.NewSentinel(clitext.HostFaultOperatorOnly, "only the operator runs this operation, never a session, not even with the operator's approval")
	// ErrOperatorOnlyParam reports a parameter kept for the operator that a session gave.
	ErrOperatorOnlyParam = localized.NewSentinel(clitext.HostFaultOperatorOnlyParam, "only the operator gives this parameter, never a session")
	// ErrUnknownEffect reports an operation whose effect the host has no access level for, so no grant can reach it.
	ErrUnknownEffect = localized.NewSentinel(clitext.HostFaultUnknownEffect, "the connector declares an effect the host does not know, so no grant reaches it")
	// ErrUndeclaredSecret reports a sign in that returned a secret its kind does not store.
	ErrUndeclaredSecret = localized.NewSentinel(clitext.HostFaultConnectorUndeclaredSecret, "the sign in returned a secret its kind does not declare")
)

// NotTextError reports a stream returned inline that is not UTF-8 text. Sink
// names the parameter that copies it to a file, empty when the operation has
// none.
type NotTextError struct {
	Sink string
}

func (e *NotTextError) Error() string {
	if e.Sink == "" {
		return "the answer is not UTF-8 text"
	}
	return "the file is not UTF-8 text: copy it to a file with --" + e.Sink
}

// AccessDeniedError reports an agent whose access to an instance does not cover the operation.
type AccessDeniedError struct {
	Family   string
	Instance string
	Agent    string
	Need     Access
	Held     Access
}

func (e *AccessDeniedError) Error() string {
	agent := e.Agent
	if agent == "" {
		agent = "a session with no agent"
	}
	return fmt.Sprintf("%s %q: %s holds %s access and this needs %s. Only the operator grants it, with `herrscher %s grant %s --agent <name> --access %s`.", e.Family, e.Instance, agent, e.Held, e.Need, e.Family, e.Instance, e.Need)
}

// JournalError reports an operation whose journal entry could not be
// written. A read withholds what it found, a copy removes what it staged, and
// a write, which already reached the service, says so.
type JournalError struct {
	Changes bool
	Cause   error
}

var (
	errJournalUnwritten  = localized.NewSentinel(clitext.HostFaultJournalUnwritten, "the journal could not record this operation, so its result is withheld")
	errJournalAfterWrite = localized.NewSentinel(clitext.HostFaultJournalAfterWrite, "the write reached the service, but its journal entry could not be written")
)

func (e *JournalError) sentinel() localized.SentinelError {
	if e.Changes {
		return errJournalAfterWrite
	}
	return errJournalUnwritten
}

// Key returns the catalog key of the sentinel that names the failure.
func (e *JournalError) Key() localized.Key {
	return e.sentinel().Key()
}

func (e *JournalError) Error() string {
	return e.sentinel().Error() + clitext.CauseDetail(i18n.English, e.Cause)
}

func (e *JournalError) Unwrap() []error { return []error{e.sentinel(), e.Cause} }

func withReason(entry Entry, err error, fallback Reason) Entry {
	pathErr, isPathFault := errors.AsType[*InvalidLocalPathError](err)
	switch {
	case errors.Is(err, ErrOperatorOnly):
		entry.Reason = ReasonOperatorOnly
	case errors.Is(err, ErrOperatorOnlyParam):
		entry.Reason = ReasonOperatorOnlyParam
	case errors.Is(err, ErrJournalFull):
		entry.Reason = ReasonJournalFull
	case errors.Is(err, contracts.ErrUnknownOperation):
		entry.Reason = ReasonUnknownOperation
	case errors.Is(err, ErrLocalSymlink):
		entry.Reason = ReasonLocalSymlink
	case errors.Is(err, ErrLocalShortName):
		entry.Reason = ReasonLocalShortName
	case errors.Is(err, ErrLocalPathProtected):
		entry.Reason = ReasonLocalPathProtected
	case errors.Is(err, ErrLocalPathOutside):
		entry.Reason = ReasonLocalPathOutside
	case isPathFault:
		entry.Reason = pathErr.Reason
	default:
		entry.Reason, entry.Cause = fallback, err.Error()
	}
	return entry
}

// Caller is who runs an operation; the zero Caller is nobody and is refused.
type Caller struct {
	operator    bool
	Session     string
	Incarnation string
	Agent       string
	Worktree    string
}

// Operator is the caller the operator runs as, admitted on every covering instance.
func Operator() Caller { return Caller{operator: true} }

func (c Caller) isOperator() bool { return c.operator }

// Service runs the operations of one connector on its catalogue, checking
// access and journaling each one.
type Service struct {
	catalog     Catalog
	connector   *contracts.Connector
	protected   []string
	directory   Directory
	usage       *usageCache
	oauth       *oauthTokens
	gates       *syncGates
	posted      *postedNotices
	proposals   *proposalLedger
	agenda      Agenda
	forgetBound time.Duration
	families    []*contracts.Connector
}

// NewService binds a catalogue to the connector whose operations it runs.
func NewService(catalog Catalog, connector *contracts.Connector) Service {
	return Service{catalog: catalog, connector: connector, usage: newUsageCache(), oauth: newOAuthTokens(connector, oauthflow.VaultStore{Dir: vault.DefaultDir()}, nil), gates: newSyncGates(), posted: newPostedNotices(catalog.Dir()), proposals: newProposalLedger(catalog.Dir()), forgetBound: removeFinishTimeout}
}

// Protecting is the service with names, first path segments of a worktree,
// that a session never writes to or sends from. .git, at any depth, always is.
func (s Service) Protecting(names []string) Service {
	s.protected = append([]string(nil), names...)
	return s
}

// Tracking is the service with the sessions the daemon holds. Only a service
// that knows them prunes the journal, never their files, and counts the
// journal of each delegation tree against TreeQuotaBytes.
func (s Service) Tracking(directory Directory) Service {
	s.directory = directory
	return s
}

// Catalog is the catalogue the service runs on.
func (s Service) Catalog() Catalog { return s.catalog }

// Connector is the connector whose operations the service runs.
func (s Service) Connector() *contracts.Connector { return s.connector }

// Visible lists the instances the caller holds at least read access on. The
// operator sees every instance and every access, a session its own access alone.
func (s Service) Visible(ctx context.Context, caller Caller) ([]Listing, error) {
	all, err := s.catalog.Load()
	if err != nil {
		return nil, err
	}
	visible := make([]Listing, 0, len(all))
	for index := range all {
		instance := &all[index]
		listing := Listing{Name: instance.Name, Kind: instance.Kind, Folders: instance.Folders}
		if caller.isOperator() {
			listing.Default, listing.Agents = instance.Default, instance.Agents
		} else {
			held := instance.AccessOf(caller.Agent)
			if !held.Allows(AccessRead) {
				continue
			}
			listing.Default = held
		}
		listing.NeedsReconnect, listing.TokensUnreadable = s.tokenState(ctx, instance)
		visible = append(visible, listing)
	}
	return visible, nil
}

// Request is one operation as a verb asks for it: the instance, the paths and
// the values by parameter name, and the local files by the name of the
// source or sink parameter that names them.
type Request struct {
	Operation string
	Target    string
	Paths     map[string]string
	Values    map[string]string
	Local     map[string]string
}

// Result is what an operation gave back: its JSON data, the text of a stream
// returned inline, or the bytes copied to a local sink or sent from a local
// source. Scopes is set when the host answered the folders of the instance
// itself.
type Result struct {
	Target  contracts.ConnectorName
	Paths   map[string]contracts.ScopedPath
	Data    json.RawMessage
	Meta    json.RawMessage
	Text    string
	Inline  bool
	Bytes   int64
	Copied  bool
	Sent    bool
	Scopes  bool
	Journal string
}

type admission struct {
	spec     contracts.OperationSpec
	instance Instance
	target   contracts.ConnectorName
	paths    map[string]contracts.ScopedPath
	shown    []string
	scopes   bool
}

func (a *admission) sink() (contracts.OperationParam, bool) {
	index := slices.IndexFunc(a.spec.Params, func(param contracts.OperationParam) bool { return param.Role == contracts.ParamLocalSink })
	if index < 0 {
		return contracts.OperationParam{}, false
	}
	return a.spec.Params[index], true
}

func (a *admission) changes() bool { return a.spec.Effect != contracts.EffectRead }

func need(effect contracts.Effect) (Access, bool) {
	levels := map[contracts.Effect]Access{
		contracts.EffectRead:  AccessRead,
		contracts.EffectWrite: AccessWrite,
		contracts.EffectSend:  AccessSend,
		contracts.EffectAdmin: AccessNone,
	}
	access := levels[effect]
	return access, access != AccessNone
}

// Admit checks everything that does not need the connector: the operation,
// the access of the agent, the paths inside the exposed folders, the values a
// call needs and the local files. A refusal is journaled. It is what a
// session's call passes before the operator is asked.
func (s Service) Admit(ctx context.Context, caller Caller, request Request) error {
	_, err := s.admitJournaled(ctx, caller, request)
	return err
}

func (s Service) admitJournaled(ctx context.Context, caller Caller, request Request) (admission, error) {
	admitted, err := s.admit(caller, request)
	if errors.Is(err, ErrNoIncarnation) {
		return admission{}, err
	}
	if err != nil {
		s.record(ctx, caller, withPaths(withReason(s.refusalEntry(request), err, ReasonRefused), s.requestPaths(request)))
		return admission{}, err
	}
	return admitted, nil
}

func (s Service) refusalEntry(request Request) Entry {
	entry := Entry{Instance: request.Target, Outcome: OutcomeRefused}
	if _, declared := s.connector.Operation(request.Operation); declared {
		entry.Op = Op(request.Operation)
	}
	return entry
}

func (s Service) requestPaths(request Request) []string {
	spec, _ := s.connector.Operation(request.Operation)
	var paths []string
	for _, param := range spec.Params {
		if param.Role == contracts.ParamScopedPath {
			paths = append(paths, request.Paths[param.Name])
		}
	}
	return paths
}

func withPaths(entry Entry, paths []string) Entry {
	if len(paths) > 0 {
		entry.Path = paths[0]
	}
	if len(paths) > 1 {
		entry.Paths = paths
	}
	return entry
}

func (s Service) admit(caller Caller, request Request) (admission, error) {
	spec, declared := s.connector.Operation(request.Operation)
	if !declared {
		return admission{}, contracts.ErrUnknownOperation
	}
	instance, err := s.admitCaller(caller, request.Target, spec.Effect)
	if err != nil {
		return admission{}, err
	}
	target, err := contracts.ParseConnectorName(instance.Name)
	if err != nil {
		return admission{}, err
	}
	admitted := admission{spec: spec, instance: instance, target: target, paths: make(map[string]contracts.ScopedPath)}
	if err := s.admitPaths(&admitted, request); err != nil {
		return admission{}, err
	}
	if err := admitValues(caller, spec, request); err != nil {
		return admission{}, err
	}
	return admitted, s.admitLocal(caller, spec, request)
}

func (s Service) admitCaller(caller Caller, name string, effect contracts.Effect) (Instance, error) {
	if !caller.isOperator() && caller.Incarnation == "" {
		return Instance{}, ErrNoIncarnation
	}
	if !caller.isOperator() && effect == contracts.EffectAdmin {
		return Instance{}, ErrOperatorOnly
	}
	instance, err := s.catalog.Find(name)
	if err != nil || caller.isOperator() {
		return instance, err
	}
	access, grantable := need(effect)
	if !grantable {
		return Instance{}, ErrUnknownEffect
	}
	if held := instance.AccessOf(caller.Agent); !held.Allows(access) {
		return Instance{}, &AccessDeniedError{Family: s.catalog.family, Instance: name, Agent: caller.Agent, Need: access, Held: held}
	}
	return instance, nil
}

func (s Service) admitPaths(admitted *admission, request Request) error {
	folders, err := admitted.instance.ExposedFolders()
	if err != nil {
		return err
	}
	atRoot, err := admitted.parsePaths(request)
	if err != nil {
		return err
	}
	if admitted.spec.Effect == contracts.EffectRead && len(admitted.paths) > 0 && atRoot && len(folders) > 0 {
		admitted.scopes = true
		return nil
	}
	for _, path := range admitted.paths {
		if len(folders) > 0 && !slices.ContainsFunc(folders, path.Within) {
			return ErrOutsideFolders
		}
	}
	return nil
}

func (a *admission) parsePaths(request Request) (bool, error) {
	atRoot := true
	var shown []string
	for _, param := range a.spec.Params {
		if param.Role != contracts.ParamScopedPath {
			continue
		}
		path, err := contracts.ParseScopedPath(request.Paths[param.Name])
		if err != nil {
			return false, err
		}
		if param.Required && path.IsRoot() {
			return false, ErrPathRequired
		}
		shown = append(shown, path.String())
		atRoot = atRoot && path.IsRoot()
		a.paths[param.Name] = path
	}
	a.shown = shown
	return atRoot, nil
}

func admitValues(caller Caller, spec contracts.OperationSpec, request Request) error {
	for _, param := range spec.Params {
		if param.Role != contracts.ParamValue {
			continue
		}
		_, given := request.Values[param.Name]
		if param.Required && !given {
			return fmt.Errorf("--%s: %w", param.Name, contracts.ErrMissingParam)
		}
		if param.OperatorOnly && given && !caller.isOperator() {
			return fmt.Errorf("--%s: %w", param.Name, ErrOperatorOnlyParam)
		}
	}
	return nil
}

func (s Service) admitLocal(caller Caller, spec contracts.OperationSpec, request Request) error {
	for _, param := range spec.Params {
		if param.Role != contracts.ParamLocalSource && param.Role != contracts.ParamLocalSink {
			continue
		}
		raw := request.Local[param.Name]
		if raw == "" {
			if param.Required {
				return fmt.Errorf("--%s: %w", param.Name, contracts.ErrMissingParam)
			}
			continue
		}
		if err := s.checkLocal(caller, raw); err != nil {
			return err
		}
	}
	return nil
}

func (s Service) reserve(ctx context.Context, caller Caller, entry Entry) error {
	now := time.Now().UTC()
	err := s.checkRoom(ctx, caller, now)
	if err == nil {
		err = s.catalog.Journal().Reserve(ctx, caller.Incarnation, now)
	}
	if err != nil {
		entry.Outcome = OutcomeRefused
		s.record(ctx, caller, withReason(entry, err, ReasonRefused))
	}
	return err
}

// Run runs one operation for caller. A read at the root of an instance that
// exposes folders answers those folders, without the connector and without a
// journal entry, since nothing of the service is read. Every other call is
// journaled before its result is returned.
func (s Service) Run(ctx context.Context, caller Caller, request Request) (Result, error) {
	admitted, err := s.admitJournaled(ctx, caller, request)
	if err != nil {
		return Result{}, err
	}
	result := Result{Target: admitted.target, Paths: admitted.paths}
	if admitted.scopes {
		return s.scopesAnswer(admitted, result)
	}
	entry := withPaths(Entry{Instance: admitted.instance.Name, Op: Op(admitted.spec.Name), changes: admitted.changes()}, admitted.shown)
	if reserveErr := s.reserve(ctx, caller, entry); reserveErr != nil {
		return Result{}, reserveErr
	}
	if sink, sinks := admitted.sink(); sinks && request.Local[sink.Name] != "" {
		return s.runToSink(ctx, caller, admitted, request, result, entry)
	}
	result, err = s.runCall(ctx, caller, admitted, request, result)
	entry.Bytes = result.Bytes
	if err != nil && admitted.changes() && errors.Is(err, contracts.ErrConnectorUnsent) {
		entry.Outcome = OutcomeUnsent
	}
	if finishErr := s.finish(ctx, caller, entry, err); finishErr != nil {
		return Result{}, finishErr
	}
	return result, nil
}

func (s Service) scopesAnswer(admitted admission, result Result) (Result, error) {
	folders, err := admitted.instance.ExposedFolders()
	if err != nil {
		return Result{}, err
	}
	scopes := make([]contracts.ConnectorScope, 0, len(folders))
	for _, folder := range folders {
		scopes = append(scopes, contracts.ConnectorScope{Path: folder.String(), Name: folder.String(), IsDir: true})
	}
	raw, err := json.Marshal(scopes)
	if err != nil {
		return Result{}, err
	}
	result.Data, result.Scopes = raw, true
	return result, nil
}

func (s Service) build(ctx context.Context, instance Instance) (*contracts.ConnectorInstance, error) {
	config, secrets, err := s.inputsOf(instance)
	if err != nil {
		return nil, err
	}
	return s.connector.Build(ctx, config, secrets)
}

func (s Service) inputsOf(instance Instance) (contracts.ConnectorConfig, contracts.ConnectorSecrets, error) {
	config, err := instance.config(s.catalog.dir)
	if err != nil {
		return contracts.ConnectorConfig{}, nil, err
	}
	secrets, err := s.secretsFor(instance)
	if err != nil {
		return contracts.ConnectorConfig{}, nil, err
	}
	config.Peers = s.peerResolver(config.Settings)
	return config, secrets, nil
}

func (s Service) runCall(ctx context.Context, caller Caller, admitted admission, request Request, result Result) (Result, error) {
	call := s.operationCall(admitted, request)
	if admitted.spec.Stream {
		call.MaxBytes = min(InlineBytes, admitted.spec.MaxBytes)
	}
	opened, err := s.openSources(caller, admitted.spec, request, &call)
	defer opened.close()
	if err != nil {
		return result, &unsentError{cause: err}
	}
	result.Bytes, result.Sent = opened.bytes, len(opened.files) > 0
	instance, err := s.build(ctx, admitted.instance)
	if err != nil {
		return result, &unsentError{cause: err}
	}
	defer closeInstance(instance)
	if cancelled := context.Cause(ctx); cancelled != nil {
		return result, &unsentError{cause: cancelled}
	}
	output, err := instance.Run(ctx, admitted.spec.Name, call)
	if err != nil {
		result.Bytes = 0
		return result, err
	}
	result.Data, result.Meta = encoded(output.Data), encoded(output.Meta)
	if output.Stream == nil {
		return result, nil
	}
	return s.inline(output.Stream, admitted, result)
}

func (s Service) inline(stream io.ReadCloser, admitted admission, result Result) (Result, error) {
	var content bytes.Buffer
	read, err := io.Copy(&content, stream)
	err = errors.Join(err, stream.Close())
	if err == nil && !utf8.Valid(content.Bytes()) {
		sink, _ := admitted.sink()
		err = &NotTextError{Sink: sink.Name}
	}
	if err != nil {
		return result, err
	}
	result.Text, result.Inline, result.Bytes = content.String(), true, read
	return result, nil
}

func encoded(value any) json.RawMessage {
	raw, isRaw := value.(json.RawMessage)
	if !isRaw {
		return nil
	}
	return raw
}

func (s Service) operationCall(admitted admission, request Request) contracts.OperationCall {
	occupations, capped := s.occupations(admitted.spec, request)
	return contracts.OperationCall{
		Target:            admitted.target,
		Paths:             admitted.paths,
		Values:            declaredValues(admitted.spec, request),
		MaxBytes:          admitted.spec.MaxBytes,
		Occupations:       occupations,
		OccupationsCapped: capped,
	}
}

func declaredValues(spec contracts.OperationSpec, request Request) map[string]string {
	values := make(map[string]string)
	for _, param := range spec.Params {
		if value, given := request.Values[param.Name]; given && param.Role == contracts.ParamValue {
			values[param.Name] = value
		}
	}
	return values
}

type openedSources struct {
	roots []*os.Root
	files []*os.File
	bytes int64
}

func (o *openedSources) close() {
	for _, file := range o.files {
		closeLocal(file)
	}
	for _, root := range o.roots {
		closeRoot(root)
	}
}

func (s Service) openSources(caller Caller, spec contracts.OperationSpec, request Request, call *contracts.OperationCall) (*openedSources, error) {
	opened := &openedSources{}
	for _, param := range spec.Params {
		raw := request.Local[param.Name]
		if param.Role != contracts.ParamLocalSource || raw == "" {
			continue
		}
		root, name, err := s.localRoot(caller, raw)
		if err != nil {
			return opened, err
		}
		opened.roots = append(opened.roots, root)
		file, size, err := openSource(root, name)
		if err != nil {
			return opened, err
		}
		opened.files = append(opened.files, file)
		if size > spec.MaxBytes {
			return opened, contracts.ErrConnectorTooLarge
		}
		if call.Sources == nil {
			call.Sources, call.SourceSizes = make(map[string]io.Reader), make(map[string]int64)
		}
		call.Sources[param.Name], call.SourceSizes[param.Name] = io.LimitReader(file, size), size
		opened.bytes += size
	}
	return opened, nil
}

func (s Service) runToSink(ctx context.Context, caller Caller, admitted admission, request Request, result Result, entry Entry) (Result, error) {
	sink, _ := admitted.sink()
	dest := request.Local[sink.Name]
	root, local, err := s.localRoot(caller, dest)
	if err != nil {
		return Result{}, s.finish(ctx, caller, entry, err)
	}
	defer closeRoot(root)
	staging, stagingName, err := createStaging(root, local, s.stagingPrefix())
	if err != nil {
		return Result{}, s.finish(ctx, caller, entry, err)
	}
	size, err := s.streamInto(ctx, admitted, request, staging)
	err = errors.Join(err, staging.Close())
	entry.Bytes = size
	if finishErr := s.finish(ctx, caller, entry, err); finishErr != nil {
		discardStaging(root, stagingName)
		return Result{}, finishErr
	}
	if renameErr := root.Rename(stagingName, local); renameErr != nil {
		discardStaging(root, stagingName)
		entry.Outcome, entry.Bytes, entry.Reason, entry.Cause = OutcomeFailed, 0, ReasonCopyNotPlaced, renameErr.Error()
		if appendErr := s.append(ctx, caller, entry); appendErr != nil {
			slog.Warn("connector journal append failed", "family", s.catalog.family, "instance", entry.Instance, "path", entry.Path, "session", caller.Session, "op", string(entry.Op), "outcome", string(entry.Outcome), "err", appendErr)
			return Result{}, errors.Join(renameErr, &JournalError{Cause: appendErr})
		}
		return Result{}, renameErr
	}
	result.Bytes, result.Copied = size, true
	return result, nil
}

func (s Service) streamInto(ctx context.Context, admitted admission, request Request, staging io.Writer) (int64, error) {
	instance, err := s.build(ctx, admitted.instance)
	if err != nil {
		return 0, err
	}
	defer closeInstance(instance)
	output, err := instance.Run(ctx, admitted.spec.Name, s.operationCall(admitted, request))
	if err != nil {
		return 0, err
	}
	if output.Stream == nil {
		return 0, contracts.ErrUndeclaredStream
	}
	copied, err := io.Copy(staging, output.Stream)
	return copied, errors.Join(err, output.Stream.Close())
}

func closeInstance(instance *contracts.ConnectorInstance) {
	if err := instance.Close(); err != nil {
		slog.Warn("close connector instance", "instance", instance.Name().String(), "err", err)
	}
}

type unsentError struct {
	cause error
}

func (e *unsentError) Error() string { return e.cause.Error() }

func (e *unsentError) Unwrap() []error { return []error{e.cause, contracts.ErrConnectorUnsent} }

// RecordAdd journals an instance a session connected, or asked the operator
// to connect, under the session's incarnation. The entry holds the instance
// and the outcome, never a setting. A failed add carries its error. An entry
// that cannot be written is returned as a JournalError.
func (s Service) RecordAdd(ctx context.Context, caller Caller, instance string, outcome Outcome, addErr error) error {
	if !caller.isOperator() && caller.Incarnation == "" {
		return ErrNoIncarnation
	}
	return s.finish(ctx, caller, Entry{Instance: instance, Op: OpAdd, Outcome: outcome}, addErr)
}

// Log reads the journal.
func (s Service) Log(filter Filter, limit int) (Log, error) {
	return s.catalog.Journal().Read(filter, limit)
}

func (s Service) finish(ctx context.Context, caller Caller, entry Entry, opErr error) error {
	if entry.Outcome == "" {
		entry.Outcome = OutcomeDone
	}
	if opErr != nil {
		if entry.Outcome == OutcomeDone {
			entry.Outcome = OutcomeFailed
		}
		fallback := ReasonFailed
		if entry.Outcome == OutcomeRefused {
			fallback = ReasonRefused
		}
		entry = withReason(entry, opErr, fallback)
		entry.Bytes = 0
	}
	if err := s.append(ctx, caller, entry); err != nil {
		slog.Warn("connector journal append failed", "family", s.catalog.family, "instance", entry.Instance, "path", entry.Path, "session", caller.Session, "op", string(entry.Op), "outcome", string(entry.Outcome), "err", err)
		if opErr != nil {
			return opErr
		}
		return &JournalError{Changes: entry.reachedTheServiceAsWrite(), Cause: err}
	}
	return opErr
}

func (s Service) record(ctx context.Context, caller Caller, entry Entry) {
	if err := s.append(ctx, caller, entry); err != nil {
		slog.Warn("connector journal append", "family", s.catalog.family, "instance", entry.Instance, "err", err)
	}
}

func (s Service) append(ctx context.Context, caller Caller, entry Entry) error {
	entry.Time = time.Now().UTC()
	entry.Session = caller.Session
	entry.Incarnation = caller.Incarnation
	entry.Agent = caller.Agent
	if runes := []rune(entry.Cause); len(runes) > reasonRunes {
		entry.Cause = string(runes[:reasonRunes])
	}
	journal := s.catalog.Journal()
	written, err := journal.appendSized(context.WithoutCancel(ctx), entry)
	if err != nil {
		return err
	}
	s.usage.add(fileKey(entry.Incarnation), written)
	if s.directory != nil {
		if err := journal.PruneWhenDue(context.WithoutCancel(ctx), entry.Time, s.liveIncarnations()); err != nil {
			slog.Warn("connector journal prune", "family", s.catalog.family, "err", err)
		}
	}
	return nil
}
