package fleet

import (
	"context"
	"errors"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/runner"
	"github.com/Herrscherd/herrscher/core/localized"
)

const fingerprintPrefix = "SHA256:"

var (
	// ErrKeyFormat reports a given host key that is not a SHA256 fingerprint.
	ErrKeyFormat = localized.NewSentinel(clitext.HostFaultKeyFormat, "the host key must be a SHA256 fingerprint, written as SHA256 then its digest")
	// ErrKeyMismatch reports a given host key that is not the one the host presents.
	ErrKeyMismatch = localized.NewSentinel(clitext.HostFaultKeyMismatch, "the host key given does not match the one shown: nothing was registered")
)

// KeyStoreError reports a confirmed host key that could not be written to its known_hosts file.
type KeyStoreError struct {
	Path  string
	Cause error
}

func (e *KeyStoreError) Error() string { return e.Cause.Error() }

func (e *KeyStoreError) Unwrap() error { return e.Cause }

// Notice returns the notice that renders the failure in the language of its reader.
func (e *KeyStoreError) Notice() contracts.Notice {
	return contracts.Notice{Code: contracts.CodeHostKeyStoreFailed, Args: []contracts.Arg{contracts.Text("Path", e.Path), contracts.Text("Reason", e.Cause.Error())}}
}

// Presented is the key a host presents, and whether the operator confirmed it.
type Presented struct {
	Key    runner.HostKey
	Pinned bool
}

// Trust reads the key that the host called name presents, and pins it when given is its fingerprint. An empty given only reads it.
func (d *Desk) Trust(ctx context.Context, name, given string) (Presented, error) {
	host, err := d.find(name)
	if err != nil {
		return Presented{}, err
	}
	key, err := d.connect.ScanKey(ctx, host.SSH)
	if err != nil {
		return Presented{}, err
	}
	if given == "" {
		return Presented{Key: key}, nil
	}
	if givenErr := checkGivenKey(given, key); givenErr != nil {
		return Presented{}, givenErr
	}
	knownHosts := d.hosts.KnownHostsFile(name)
	pin, err := runner.StagePinHostKey(knownHosts, key)
	if err != nil {
		return Presented{}, err
	}
	if commitErr := pin.Commit(); commitErr != nil {
		return Presented{}, errors.Join(commitErr, pin.Abort())
	}
	_, err = d.hosts.UpdateHost(name, func(host *Host) error {
		host.HostKey, host.KnownHosts, host.KeyChanged = key.Fingerprint, knownHosts, ""
		return nil
	})
	if err != nil {
		return Presented{}, d.orNotFound(name, err)
	}
	return Presented{Key: key, Pinned: true}, nil
}

func checkGivenKey(given string, key runner.HostKey) error {
	if !strings.HasPrefix(given, fingerprintPrefix) {
		return ErrKeyFormat
	}
	if given != key.Fingerprint {
		return ErrKeyMismatch
	}
	return nil
}
