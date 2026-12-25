// Package settings holds what the operator sets for the daemon: the variables of its env file and of its vault, the settings its plugins declare over them, and the keys of its configuration file.
package settings

import (
	"context"
	"errors"
	"sync"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/envfile"
	"github.com/Herrscherd/herrscher/core/localized"
	"github.com/Herrscherd/herrscher/core/vault"
)

const kindVariable = "variable"

var (
	// ErrNoFile reports a daemon that has no env file to edit.
	ErrNoFile = localized.NewSentinel(clitext.HostFaultEnvNoFile, "no settings file to edit: run `export HERRSCHER_ENV_FILE=~/.config/herrscher/herrscher.env`, or start serve with --env-file pointing at yours")
	// ErrNoSuchKey reports a variable the env file does not set.
	ErrNoSuchKey = localized.NewSentinel(clitext.HostFaultEnvNoSuchKey, "the settings file does not set this variable")
	// ErrNoSuchSecret reports a secret the vault does not hold.
	ErrNoSuchSecret = localized.NewSentinel(clitext.HostFaultEnvNoSuchSecret, "the vault does not hold this secret: env get never shows the value of a secret variable, and a line written by hand in herrscher.env is applied as written")
	// ErrSecretFromSession reports a session that wants to write what it could not read back.
	ErrSecretFromSession = localized.NewSentinel(clitext.HostFaultSecretFromSession, "a session never writes a secret or a variable it cannot read back: ask the operator with `env request`")
)

// MissingError reports a variable the env file does not set. It is an ErrNoSuchKey.
type MissingError struct {
	Key string
}

func (e *MissingError) Error() string { return ErrNoSuchKey.Error() }

func (e *MissingError) Unwrap() error { return ErrNoSuchKey }

// Notice returns the notice that tells a client which variable is missing.
func (e *MissingError) Notice() contracts.Notice {
	return contracts.Notice{Code: contracts.CodeEntityNotFound, Args: []contracts.Arg{contracts.Text("Kind", kindVariable), contracts.Text("Name", e.Key)}}
}

// Places says where the variables are kept. File is empty when the daemon has no env file.
type Places struct {
	File  func() string
	Vault func() string
}

// Variables are the variables the daemon starts with. A variable with a secret name lives in the vault, any other in the env file.
type Variables struct {
	places  Places
	editing sync.Mutex
}

// Variable is one variable as it may be shown. Hidden says that it holds a secret, whose value is left out.
type Variable struct {
	Key    string
	Value  string
	Hidden bool
}

// Kept says where the variable Key was written: in the vault, whose key is at Home, or in the file at Path.
type Kept struct {
	Key     string
	InVault bool
	Home    vault.KeyHome
	Path    string
}

// NewVariables returns the variables kept at places.
func NewVariables(places Places) *Variables {
	return &Variables{places: places}
}

// CheckSessionWrites refuses a session that wants to write the variable key when its value would be a secret.
func CheckSessionWrites(key string) error {
	if vault.IsSecretEnv(key) {
		return ErrSecretFromSession
	}
	return nil
}

// All returns every variable, those of the file first.
func (v *Variables) All(ctx context.Context) ([]Variable, error) {
	doc, secrets, err := v.read(ctx)
	if err != nil {
		return nil, err
	}
	shown := shownLines(doc.Entries())
	for _, name := range secrets {
		shown = append(shown, Variable{Key: name, Hidden: true})
	}
	return shown, nil
}

// Named returns the lines that set key, or that the vault holds it when it is a secret.
func (v *Variables) Named(ctx context.Context, key string) ([]Variable, error) {
	doc, secrets, err := v.read(ctx)
	if err != nil {
		return nil, err
	}
	if vault.IsSecretEnv(key) {
		return namedSecret(secrets, key)
	}
	var shown []Variable
	for _, variable := range shownLines(doc.Entries()) {
		if variable.Key == key {
			shown = append(shown, variable)
		}
	}
	if len(shown) == 0 {
		return nil, &MissingError{Key: key}
	}
	return shown, nil
}

// Set gives the variable key the value value.
func (v *Variables) Set(ctx context.Context, key, value string) (Kept, error) {
	if vault.IsSecretEnv(key) {
		return v.setSecret(ctx, key, value)
	}
	return v.editFile(key, func(doc *envfile.Document) error { return doc.Set(key, value) })
}

// Unset removes the variable key, and refuses when nothing sets it.
func (v *Variables) Unset(ctx context.Context, key string) (Kept, error) {
	if vault.IsSecretEnv(key) {
		return v.removeSecret(ctx, key, ErrNoSuchSecret)
	}
	return v.editFile(key, func(doc *envfile.Document) error {
		if !doc.Unset(key) {
			return &MissingError{Key: key}
		}
		return nil
	})
}

// Clear removes the variable key, whether something sets it or not.
func (v *Variables) Clear(ctx context.Context, key string) (Kept, error) {
	if vault.IsSecretEnv(key) {
		return v.removeSecret(ctx, key, nil)
	}
	return v.editFile(key, func(doc *envfile.Document) error {
		doc.Unset(key)
		return nil
	})
}

func (v *Variables) read(ctx context.Context) (envfile.Document, []string, error) {
	if v.places.File() == "" {
		return envfile.Document{}, nil, ErrNoFile
	}
	return v.held(ctx)
}

func (v *Variables) held(ctx context.Context) (envfile.Document, []string, error) {
	var doc envfile.Document
	if path := v.places.File(); path != "" {
		var err error
		if doc, err = envfile.Read(path); err != nil {
			return envfile.Document{}, nil, err
		}
	}
	secrets, err := vault.EnvNames(ctx, v.places.Vault())
	return doc, secrets, err
}

func (v *Variables) editFile(key string, edit func(*envfile.Document) error) (Kept, error) {
	path := v.places.File()
	if path == "" {
		return Kept{}, ErrNoFile
	}
	if err := envfile.CheckKey(key); err != nil {
		return Kept{}, err
	}
	v.editing.Lock()
	defer v.editing.Unlock()
	doc, err := envfile.Read(path)
	if err != nil {
		return Kept{}, err
	}
	if err := edit(&doc); err != nil {
		return Kept{}, err
	}
	if err := doc.Write(path); err != nil {
		return Kept{}, err
	}
	return Kept{Key: key, Path: path}, nil
}

func (v *Variables) setSecret(ctx context.Context, key, value string) (Kept, error) {
	if err := envfile.CheckKey(key); err != nil {
		return Kept{}, err
	}
	if err := envfile.CheckValue(value); err != nil {
		return Kept{}, err
	}
	return v.editVault(ctx, key, true, func(opened *vault.Editor) error {
		return opened.Set(vault.EnvName(key), vault.EnvKind, value)
	})
}

func (v *Variables) removeSecret(ctx context.Context, key string, absent error) (Kept, error) {
	return v.editVault(ctx, key, false, func(opened *vault.Editor) error {
		err := opened.Remove(vault.EnvName(key))
		if errors.Is(err, vault.ErrNotFound) {
			return absent
		}
		return err
	})
}

func (v *Variables) editVault(ctx context.Context, key string, create bool, edit func(*vault.Editor) error) (Kept, error) {
	kept := Kept{Key: key, InVault: true}
	err := vault.Edit(ctx, v.places.Vault(), create, func(opened *vault.Editor) error {
		kept.Home = opened.Home()
		return edit(opened)
	})
	if err != nil {
		return Kept{}, err
	}
	return kept, nil
}

func shownLines(entries []envfile.Entry) []Variable {
	shown := make([]Variable, 0, len(entries))
	for _, entry := range entries {
		if entry.Value != "" && vault.IsSecretEnv(entry.Key) {
			shown = append(shown, Variable{Key: entry.Key, Hidden: true})
			continue
		}
		shown = append(shown, Variable{Key: entry.Key, Value: entry.Value})
	}
	return shown
}

func namedSecret(secrets []string, key string) ([]Variable, error) {
	for _, name := range secrets {
		if name == key {
			return []Variable{{Key: key, Hidden: true}}, nil
		}
	}
	return nil, ErrNoSuchSecret
}
