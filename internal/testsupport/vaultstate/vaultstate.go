// Package vaultstate isolates test binaries from the vault of the machine they run on.
package vaultstate

import (
	"errors"
	"os"

	"github.com/zalando/go-keyring"
)

const stateDirEnv = "HERRSCHER_STATE_DIR"

// KeyringVar names the environment variable that Isolate sets while the system keyring is mocked.
const KeyringVar = "HERRSCHER_TEST_KEYRING"

// KeyringMocked is the value of KeyringVar while the keyring is mocked.
const KeyringMocked = "mocked"

// Isolate mocks the system keyring and points the daemon state directory at a fresh temporary directory, so no test reads or writes the vault of the machine. It returns the function that restores the environment and removes the directory.
func Isolate() (func() error, error) {
	keyring.MockInit()
	dir, err := os.MkdirTemp("", "herrscher-state-")
	if err != nil {
		return nil, err
	}
	if err := os.Setenv(stateDirEnv, dir); err != nil {
		return nil, errors.Join(err, os.RemoveAll(dir))
	}
	if err := os.Setenv(KeyringVar, KeyringMocked); err != nil {
		return nil, errors.Join(err, os.Unsetenv(stateDirEnv), os.RemoveAll(dir))
	}
	return func() error {
		return errors.Join(os.Unsetenv(stateDirEnv), os.Unsetenv(KeyringVar), os.RemoveAll(dir))
	}, nil
}
