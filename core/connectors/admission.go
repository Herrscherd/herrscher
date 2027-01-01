package connectors

import (
	"context"
	"errors"
	"fmt"
	"slices"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/connector"
)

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

type admission struct {
	spec     connector.OperationSpec
	instance Instance
	target   contracts.ConnectorName
	paths    map[string]connector.ScopedPath
	shown    []string
	scopes   bool
}

func (a *admission) sink() (connector.OperationParam, bool) {
	index := slices.IndexFunc(a.spec.Params, func(param connector.OperationParam) bool { return param.Role == connector.ParamLocalSink })
	if index < 0 {
		return connector.OperationParam{}, false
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
		if param.Role == connector.ParamScopedPath {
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
		return admission{}, connector.ErrUnknownOperation
	}
	instance, err := s.admitCaller(caller, request.Target, spec.Effect)
	if err != nil {
		return admission{}, err
	}
	target, err := contracts.ParseConnectorName(instance.Name)
	if err != nil {
		return admission{}, err
	}
	admitted := admission{spec: spec, instance: instance, target: target, paths: make(map[string]connector.ScopedPath)}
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
		if param.Role != connector.ParamScopedPath {
			continue
		}
		path, err := connector.ParseScopedPath(request.Paths[param.Name])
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

func admitValues(caller Caller, spec connector.OperationSpec, request Request) error {
	for _, param := range spec.Params {
		if param.Role != connector.ParamValue {
			continue
		}
		_, given := request.Values[param.Name]
		if param.Required && !given {
			return fmt.Errorf("--%s: %w", param.Name, connector.ErrMissingParam)
		}
		if param.OperatorOnly && given && !caller.isOperator() {
			return fmt.Errorf("--%s: %w", param.Name, ErrOperatorOnlyParam)
		}
	}
	return nil
}

func (s Service) admitLocal(caller Caller, spec connector.OperationSpec, request Request) error {
	for _, param := range spec.Params {
		if param.Role != connector.ParamLocalSource && param.Role != connector.ParamLocalSink {
			continue
		}
		raw := request.Local[param.Name]
		if raw == "" {
			if param.Required {
				return fmt.Errorf("--%s: %w", param.Name, connector.ErrMissingParam)
			}
			continue
		}
		if err := s.checkLocal(caller, raw); err != nil {
			return err
		}
	}
	return nil
}
