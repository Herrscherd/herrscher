package connectors

import (
	"context"
	"errors"
	"slices"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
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

// Remove disconnects an instance: its tokens are dropped first, so that a
// refresh cancelled while it waits leaves the instance untouched, then, once
// no sync of it is running, the connector forgets what it keeps of it, and the
// catalogue drops it and its secrets. From the first forget on, the removal
// runs to its end whatever ctx does, within removeFinishTimeout.
func (s Service) Remove(ctx context.Context, name string) error {
	instance, err := s.catalog.Find(name)
	if err != nil {
		return err
	}
	config, err := instance.config(s.catalog.dir)
	if err != nil {
		return err
	}
	release, err := s.gates.hold(ctx, name)
	if err != nil {
		return err
	}
	defer release()
	if err := s.forgetTokens(ctx, instance); err != nil {
		return err
	}
	finish, cancel := context.WithTimeout(context.WithoutCancel(ctx), removeFinishTimeout)
	defer cancel()
	if err := s.connector.Forget(finish, config); err != nil {
		return errors.Join(ErrRemoveAgain, err)
	}
	if err := s.catalog.Remove(finish, name); err != nil {
		return errors.Join(ErrRemoveAgain, err)
	}
	return nil
}

// SignIn runs the interactive sign in of instance's kind, with run filled
// with the instance's configuration and a claim that refuses a name taken
// while it waited. It returns the secrets to store.
func (s Service) SignIn(ctx context.Context, instance Instance, run contracts.SignInRun) (map[string]contracts.ConnectorSecret, error) {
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

// Tool checks the command the connector drives, and reports false when it drives none.
func (s Service) Tool(ctx context.Context) (contracts.ConnectorTool, bool, error) {
	return s.connector.Tool(ctx, s.catalog.dir)
}
