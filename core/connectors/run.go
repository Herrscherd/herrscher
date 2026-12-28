package connectors

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"os"
	"unicode/utf8"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

// InlineBytes is the largest stream a call returns as text, when it names no local sink.
const InlineBytes = 1 << 20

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
