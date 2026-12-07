package connectors

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/oauthflow"
)

func (s Service) kindOf(name string) contracts.ConnectorKind {
	kinds := s.connector.Kinds()
	index := slices.IndexFunc(kinds, func(kind contracts.ConnectorKind) bool { return kind.Name == name })
	if index < 0 {
		return contracts.ConnectorKind{}
	}
	return kinds[index]
}

// Kind returns the kind of the connector named name, and false when it declares none.
func (s Service) Kind(name string) (contracts.ConnectorKind, bool) {
	kind := s.kindOf(name)
	return kind, kind.Name != ""
}

func storedKeys(kind contracts.ConnectorKind) []string {
	var keys []string
	for _, setting := range kind.Settings {
		if setting.Secret && !setting.SignInOnly {
			keys = append(keys, setting.Key)
		}
	}
	return keys
}

func soleSecret(kind contracts.ConnectorKind) string {
	if keys := storedKeys(kind); len(keys) == 1 {
		return keys[0]
	}
	return ""
}

// Free reports whether name may be added: neither the catalogue nor the
// connector's own files hold it. It returns an ExistsError when one does.
func (s Service) Free(ctx context.Context, name contracts.ConnectorName) error {
	if err := s.catalog.Ensure(); err != nil {
		return err
	}
	_, findErr := s.catalog.Find(name.String())
	if findErr == nil {
		return &ExistsError{Family: s.catalog.family}
	}
	if _, missing := errors.AsType[*NotFoundError](findErr); !missing {
		return findErr
	}
	held, err := s.connector.Holds(ctx, s.catalog.dir, name)
	if err != nil {
		return err
	}
	if held {
		return &ExistsError{Family: s.catalog.family, Kept: true}
	}
	return nil
}

// Add records a new instance with the secrets its sign in yielded, each of a
// key its kind stores, and nothing else. An instance whose kind keeps its
// credential in the connector's own files is forgotten there again when the
// catalogue refuses it.
func (s Service) Add(ctx context.Context, instance Instance, secrets map[string]contracts.ConnectorSecret) error {
	release, err := s.reserveInstance(instance)
	if err != nil {
		return err
	}
	defer release()
	return s.add(ctx, instance, secrets)
}

func (s Service) add(ctx context.Context, instance Instance, secrets map[string]contracts.ConnectorSecret) error {
	kind := s.kindOf(instance.Kind)
	if kind.Name == "" {
		return contracts.ErrUnknownConnectorKind
	}
	stored := make(map[string]string, len(secrets))
	for key, secret := range secrets {
		if !slices.Contains(storedKeys(kind), key) || !secret.Valid() {
			return ErrUndeclaredSecret
		}
		stored[key] = secret.Reveal()
	}
	if err := s.catalog.Add(ctx, instance, stored, soleSecret(kind)); err != nil {
		return errors.Join(err, s.forgetKept(ctx, instance))
	}
	return nil
}

func (s Service) forgetKept(ctx context.Context, instance Instance) error {
	if _, err := s.catalog.Find(instance.Name); err == nil {
		return nil
	}
	config, err := instance.config(s.catalog.dir)
	if err != nil {
		return err
	}
	return s.connector.Forget(context.WithoutCancel(ctx), config)
}

const removeFinishTimeout = 30 * time.Second

// ForgetStalledError reports a connector whose forget of an instance returned an error after the bound of its removal, so the instance stays listed.
type ForgetStalledError struct {
	Name  string
	Cause error
}

func (e *ForgetStalledError) Error() string {
	return "the connector did not finish forgetting " + strconv.Quote(e.Name) + ": " + e.Cause.Error()
}

func (e *ForgetStalledError) Unwrap() error { return e.Cause }

// MessageKey names the catalogue text of the error for the operator.
func (e *ForgetStalledError) MessageKey() string { return clitext.HostFaultConnectorForgetStalled }

// MessageParams gives no parameter: the catalogue text names no value.
func (e *ForgetStalledError) MessageParams() map[string]any { return nil }

// Remove disconnects an instance, revoking its OAuth tokens at the provider before it forgets them.
func (s Service) Remove(ctx context.Context, name string) (RevocationOutcome, error) {
	instance, err := s.catalog.Find(name)
	if err != nil {
		return RevocationNotRequired, err
	}
	config, err := instance.config(s.catalog.dir)
	if err != nil {
		return RevocationNotRequired, err
	}
	deadline := time.Now().Add(s.forgetBound)
	finish, cancel := context.WithDeadline(context.WithoutCancel(ctx), deadline)
	defer cancel()
	waiting, stopWaiting := context.WithDeadline(ctx, deadline)
	defer stopWaiting()
	release, err := s.gates.hold(waiting, name)
	if err != nil {
		outcome := RevocationNotRequired
		if instance.RevocationUnconfirmed {
			outcome = RevocationNotConfirmed
		}
		if !time.Now().Before(deadline) {
			return outcome, errors.Join(ErrRemoveAgain, &ForgetStalledError{Name: name, Cause: err})
		}
		return outcome, err
	}
	defer release()
	outcome, err := s.forgetTokens(finish, instance, s.recordRevocation(finish, name))
	if instance.RevocationUnconfirmed {
		outcome = RevocationNotConfirmed
	}
	if err != nil {
		return outcome, removeAgain(finish, name, err)
	}
	if err := s.connector.Forget(finish, config); err != nil {
		return outcome, removeAgain(finish, name, err)
	}
	if err := s.catalog.Remove(finish, name); err != nil {
		return outcome, errors.Join(ErrRemoveAgain, err)
	}
	return outcome, nil
}

func removeAgain(finish context.Context, name string, cause error) error {
	if finish.Err() != nil {
		return errors.Join(ErrRemoveAgain, &ForgetStalledError{Name: name, Cause: cause})
	}
	return errors.Join(ErrRemoveAgain, cause)
}

func (s Service) recordRevocation(ctx context.Context, name string) func(oauthflow.Revocation) error {
	return func(outcome oauthflow.Revocation) error {
		if outcome == oauthflow.RevocationConfirmed {
			return nil
		}
		return s.catalog.Update(ctx, name, func(instance *Instance) error {
			instance.RevocationUnconfirmed = true
			return nil
		})
	}
}

// RevocationOutcome tells what the provider did about the tokens of a removed instance.
type RevocationOutcome = oauthflow.Revocation

const (
	// RevocationNotRequired reports an instance whose kind names no revocation endpoint.
	RevocationNotRequired = oauthflow.RevocationNotRequired
	// RevocationConfirmed reports a revocation the provider confirmed, or nothing to revoke.
	RevocationConfirmed = oauthflow.RevocationConfirmed
	// RevocationNotConfirmed reports a revocation the provider refused or could not be asked.
	RevocationNotConfirmed = oauthflow.RevocationNotConfirmed
)

// SignIn runs the interactive sign in of instance and returns the secrets to store, holding its name until it returns.
func (s Service) SignIn(ctx context.Context, instance Instance, run contracts.SignInRun) (map[string]contracts.ConnectorSecret, error) {
	release, err := s.reserveInstance(instance)
	if err != nil {
		return nil, err
	}
	defer release()
	return s.signIn(ctx, instance, run)
}

// SignInRecorded runs the interactive sign in of instance and records it through guard, holding its name until the recording and its cleanup end.
func (s Service) SignInRecorded(ctx context.Context, instance Instance, run contracts.SignInRun, guard func(write func() error) error) error {
	release, err := s.reserveInstance(instance)
	if err != nil {
		return err
	}
	defer release()
	stored, err := s.signIn(ctx, instance, run)
	if err != nil {
		return err
	}
	recordErr := guard(func() error { return s.add(ctx, instance, stored) })
	if recordErr == nil {
		return nil
	}
	return errors.Join(recordErr, s.forgetKept(context.WithoutCancel(ctx), instance))
}

func (s Service) signIn(ctx context.Context, instance Instance, run contracts.SignInRun) (map[string]contracts.ConnectorSecret, error) {
	kind := s.kindOf(instance.Kind)
	if kind.Interactive == nil {
		return nil, contracts.ErrUnknownConnectorKind
	}
	config, err := instance.config(s.catalog.dir)
	if err != nil {
		return nil, err
	}
	run.Config = config
	run.Claim = func() error { return s.Free(ctx, config.Instance) }
	return kind.Interactive(ctx, run)
}

func (s Service) reserveInstance(instance Instance) (func(), error) {
	name, err := contracts.ParseConnectorName(instance.Name)
	if err != nil {
		return nil, err
	}
	return s.reserveName(name)
}

// Tool checks the command the connector drives, and reports false when it drives none.
func (s Service) Tool(ctx context.Context) (contracts.ConnectorTool, bool, error) {
	return s.connector.Tool(ctx, s.catalog.dir)
}
