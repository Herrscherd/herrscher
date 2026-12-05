// Package forgecreds gives the host the credentials of its code forges: the
// token a user saves with herrscher connect, the token of the environment, or
// the login of the forge's own command line tool, in that order.
package forgecreds

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/internal/filelock"
	"github.com/Herrscherd/herrscher/core/vault"
)

const (
	legacyFileName   = "forge-connections.json"
	entryPrefix      = "forge."
	entryKind        = "forge"
	entryDigestBytes = 12
	storeDirMode     = 0o700
	renewWindow      = 14 * 24 * time.Hour
)

var (
	// ErrStoreCorrupt reports a saved forge connection in the vault that does not decode.
	ErrStoreCorrupt = errors.New("saved forge connection is not valid")
	// ErrLegacyFile reports a plaintext forge connections file of an earlier version, which the daemon refuses to read.
	ErrLegacyFile = errors.New("plaintext forge connections file from an earlier version is still in the state directory")
)

// LegacyFileError names the plaintext forge connections file that a start refuses to read.
type LegacyFileError struct {
	Path string
}

func (e LegacyFileError) Error() string {
	return ErrLegacyFile.Error() + ": " + e.Path
}

func (e LegacyFileError) Unwrap() error {
	return ErrLegacyFile
}

// CheckLegacy refuses a state directory that still holds the plaintext forge connections file of an earlier version, with LegacyFileError. Nothing is read from it, moved or deleted.
func CheckLegacy(dir string) error {
	path := filepath.Join(dir, legacyFileName)
	if _, err := os.Lstat(path); err == nil {
		return LegacyFileError{Path: path}
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("inspect forge connections file: %w", err)
	}
	return nil
}

// Record is what herrscher connect stores for one forge host. The tokens are
// secrets: a Record is never printed, logged or put in an error.
type Record struct {
	Login            string    `json:"login,omitempty"`
	AccessToken      string    `json:"access_token"`
	AccessExpiresAt  time.Time `json:"access_expires_at,omitzero"`
	RefreshToken     string    `json:"refresh_token,omitempty"`
	RefreshExpiresAt time.Time `json:"refresh_expires_at,omitzero"`
	Rejected         bool      `json:"rejected,omitempty"`
}

// Expired reports whether the connection of r can no longer be renewed or used
// at now: its refresh token ran out, or, without a refresh token, its access
// token did.
func (r Record) Expired(now time.Time) bool {
	if r.RefreshToken != "" {
		return !r.RefreshExpiresAt.IsZero() && !now.Before(r.RefreshExpiresAt)
	}
	return !r.AccessExpiresAt.IsZero() && !now.Before(r.AccessExpiresAt)
}

// RenewSoon reports whether the refresh token of r runs out within the warning
// window that status announces.
func (r Record) RenewSoon(now time.Time) bool {
	return r.RefreshToken != "" && !r.RefreshExpiresAt.IsZero() && !now.Add(renewWindow).Before(r.RefreshExpiresAt)
}

// Store keeps the saved record of every forge host in the vault of the host
// state directory, one entry per host. Each change runs under the vault lock,
// which is held only while the vault is read, changed and written.
type Store struct {
	dir string
}

// Tx is the connections file as one change of Store.Update sees it. Its
// records are changed only through Put and Delete, so the file is saved only
// when a change was made.
type Tx struct {
	hosts map[string]Record
	dirty bool
}

// Get returns the record of host in the transaction and whether there is one.
func (t *Tx) Get(host contracts.ForgeHost) (Record, bool) {
	record, found := t.hosts[host.String()]
	return record, found
}

// Put sets the record of host, replacing any earlier one.
func (t *Tx) Put(host contracts.ForgeHost, record Record) {
	t.hosts[host.String()] = record
	t.dirty = true
}

// Delete removes the record of host and reports whether there was one.
func (t *Tx) Delete(host contracts.ForgeHost) bool {
	if _, found := t.hosts[host.String()]; !found {
		return false
	}
	delete(t.hosts, host.String())
	t.dirty = true
	return true
}

// NewStore keeps the saved forge connections in the vault of dir.
func NewStore(dir string) *Store {
	return &Store{dir: dir}
}

// Path returns the vault file the saved records live in.
func (s *Store) Path() string {
	return vault.FilePath(s.dir)
}

func (s *Store) renewLockPath(host contracts.ForgeHost) string {
	sum := sha256.Sum256([]byte(host.String()))
	return filepath.Join(s.dir, "."+entryPrefix+hex.EncodeToString(sum[:])+".renew.lock")
}

func (s *Store) lockRenewal(ctx context.Context, host contracts.ForgeHost) (func(), error) {
	if err := s.ensureDir(); err != nil {
		return nil, err
	}
	release, err := filelock.Acquire(ctx, s.renewLockPath(host))
	if err != nil {
		return nil, fmt.Errorf("lock forge renewal: %w", err)
	}
	return release, nil
}

func (s *Store) ensureDir() error {
	if err := os.MkdirAll(s.dir, storeDirMode); err != nil {
		return fmt.Errorf("create state directory: %w", err)
	}
	return nil
}

type forgeEntry struct {
	Record

	Host string `json:"host"`
}

func entryName(host string) string {
	sum := sha256.Sum256([]byte(host))
	return entryPrefix + hex.EncodeToString(sum[:entryDigestBytes])
}

// Get returns the saved record of host and whether there is one.
func (s *Store) Get(ctx context.Context, host contracts.ForgeHost) (Record, bool, error) {
	opened, err := vault.Open(ctx, s.dir)
	if err != nil {
		return Record{}, false, err
	}
	entry, found, err := readEntry(opened, entryName(host.String()))
	if err != nil || !found {
		return Record{}, false, err
	}
	return entry.Record, true, nil
}

// Hosts lists the forge hosts that have a saved record.
func (s *Store) Hosts(ctx context.Context) ([]string, error) {
	opened, err := vault.Open(ctx, s.dir)
	if err != nil {
		return nil, err
	}
	records, err := readAll(opened)
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(records))
	for name := range records {
		names = append(names, name)
	}
	return names, nil
}

// Update runs change under the vault lock, on the records as they are at that
// moment, and saves them when change put or deleted one. The lock is held until
// change returns, so change must not wait on the network: a renewal takes the
// lock of its host first and calls Update only to record its result.
func (s *Store) Update(ctx context.Context, change func(*Tx) error) error {
	return vault.Edit(ctx, s.dir, true, func(opened *vault.Vault) error {
		before, err := readAll(opened)
		if err != nil {
			return err
		}
		transaction := &Tx{hosts: maps.Clone(before)}
		if err := change(transaction); err != nil {
			return err
		}
		if !transaction.dirty {
			return nil
		}
		return saveAll(opened, before, transaction.hosts)
	})
}

// Put saves the record of host, replacing any earlier one.
func (s *Store) Put(ctx context.Context, host contracts.ForgeHost, record Record) error {
	return s.Update(ctx, func(transaction *Tx) error {
		transaction.Put(host, record)
		return nil
	})
}

// Delete removes the saved record of host and reports whether there was one.
// A saved record that does not decode is removed by itself, so that logout
// always clears it, and is reported as removed.
func (s *Store) Delete(ctx context.Context, host contracts.ForgeHost) (bool, error) {
	var removed bool
	err := s.Update(ctx, func(transaction *Tx) error {
		removed = transaction.Delete(host)
		return nil
	})
	if errors.Is(err, ErrStoreCorrupt) {
		return true, s.forget(ctx, host)
	}
	return removed, err
}

func (s *Store) forget(ctx context.Context, host contracts.ForgeHost) error {
	return vault.Edit(ctx, s.dir, false, func(opened *vault.Vault) error {
		if err := opened.Remove(entryName(host.String())); err != nil && !errors.Is(err, vault.ErrNotFound) {
			return err
		}
		return nil
	})
}

func readEntry(opened *vault.Vault, name string) (forgeEntry, bool, error) {
	value, err := opened.Value(name)
	if errors.Is(err, vault.ErrNotFound) {
		return forgeEntry{}, false, nil
	}
	if err != nil {
		return forgeEntry{}, false, err
	}
	var entry forgeEntry
	if err := json.Unmarshal([]byte(value), &entry); err != nil {
		return forgeEntry{}, false, fmt.Errorf("%s: %w", name, ErrStoreCorrupt)
	}
	return entry, true, nil
}

func readAll(opened *vault.Vault) (map[string]Record, error) {
	records := make(map[string]Record)
	for _, info := range opened.List() {
		if info.Type != entryKind {
			continue
		}
		entry, found, err := readEntry(opened, info.Name)
		if err != nil {
			return nil, err
		}
		if found {
			records[entry.Host] = entry.Record
		}
	}
	return records, nil
}

func saveAll(opened *vault.Vault, before, after map[string]Record) error {
	for host := range before {
		if _, kept := after[host]; kept {
			continue
		}
		if err := opened.Remove(entryName(host)); err != nil {
			return err
		}
	}
	for host, record := range after {
		data, err := json.Marshal(forgeEntry{Host: host, Record: record})
		if err != nil {
			return fmt.Errorf("encode forge connection: %w", err)
		}
		if err := opened.Set(entryName(host), entryKind, string(data)); err != nil {
			return err
		}
	}
	return nil
}
