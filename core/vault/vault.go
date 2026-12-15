// Package vault keeps the daemon's secrets encrypted at rest, under a key held in the system keyring or, when no keyring answers, in a key file beside the vault file.
package vault

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/internal/atomicfile"
	"github.com/Herrscherd/herrscher/internal/filelock"
)

// FormatVersion is the vault file format this daemon writes and reads. The other constants name the files of the vault directory and their modes.
const (
	FormatVersion = 1
	fileName      = "vault.json"
	backupSuffix  = ".bak"
	keyFileName   = "vault.key"
	keyStaging    = "vault.key.new"
	lockFileName  = "vault.lock"
	keyBytes      = 32
	fileMode      = 0o600
	dirMode       = 0o700
)

var lockWait = 10 * time.Second

var (
	// ErrUnknownVersion reports a vault file written by a format this daemon does not read.
	ErrUnknownVersion = errors.New("vault format version is not supported")
	// ErrKeyAbsent reports a vault whose key is missing from the keyring and the key file, so nothing in it can be read.
	ErrKeyAbsent = errors.New("vault key is missing from the system keyring and the key file")
	// ErrKeyringTimeout reports a system keyring that did not answer in time, so the key file is used instead.
	ErrKeyringTimeout = errors.New("the system keyring did not answer in time")
	// ErrKeyFileOpen reports a key file readable or writable by anyone but its owner.
	ErrKeyFileOpen = errors.New("vault key file is readable by others than its owner, chmod 600 it")
	// ErrKeyNotRegular reports a key file that is a link, pipe or device rather than a regular file.
	ErrKeyNotRegular = errors.New("vault key file must be a regular file, not a link, pipe or device")
	// ErrKeyLength reports a key that does not hold a whole key.
	ErrKeyLength = errors.New("vault key does not hold a whole key")
	// ErrKeyEncoding reports a key in the system keyring that is not base64, so it cannot be a key.
	ErrKeyEncoding = errors.New("vault key in system keyring is not base64")
	// ErrLocked reports a vault entry that its key does not open.
	ErrLocked = errors.New("vault entry cannot be opened with the vault key")
	// ErrEmptySecret reports a secret value that is blank.
	ErrEmptySecret = errors.New("secret value is empty")
	// ErrNotFound reports a name with no entry in the vault.
	ErrNotFound = errors.New("no secret under this name")
	// ErrBadName reports a name that is empty, too long, starts with a character other than a letter or digit, or holds characters outside letters, digits, dot, dash and underscore.
	ErrBadName = errors.New("secret name must be 1 to 64 characters, the first a letter or digit, the rest letters, digits, dot, dash or underscore")
	// ErrNothingToRotate reports a vault with no entry, so a key rotation has nothing to re-encrypt.
	ErrNothingToRotate = errors.New("vault holds no entry, so there is nothing to rotate")
	// ErrWriteInProgress reports a vault whose lock stayed held for longer than the wait allows, so the command gave up.
	ErrWriteInProgress = errors.New("a vault write holds the lock, try again once it finishes")
	// ErrReadOnly reports a write on a vault that Open or Read returned, whose directory is closed once the read ends; writes go through Edit.
	ErrReadOnly = errors.New("vault was opened for reading, write it through Edit")
)

type file struct {
	Version int              `json:"version"`
	Entries map[string]entry `json:"entries"`
}

type entry struct {
	Type       string    `json:"type"`
	UpdatedAt  time.Time `json:"updated_at"`
	Nonce      []byte    `json:"nonce"`
	Ciphertext []byte    `json:"ciphertext"`
}

// KeyHome says where the vault key lives: in the system keyring under Account, or in the key file at Path. Fallback holds why the keyring was not used, when it failed rather than being empty.
type KeyHome struct {
	Keyring  bool
	Account  string
	Path     string
	Fallback error
}

// KeyAbsentError reports a vault key missing from the place it was expected in, and carries that place so the owner knows where to restore it.
type KeyAbsentError struct {
	Home KeyHome
}

func (e KeyAbsentError) Error() string {
	return ErrKeyAbsent.Error()
}

func (e KeyAbsentError) Unwrap() error {
	return ErrKeyAbsent
}

// Info describes one entry without its value.
type Info struct {
	Name      string
	Type      string
	UpdatedAt time.Time
}

// Vault is the encrypted store of the daemon's secrets, opened from the directory that holds vault.json and the key.
type Vault struct {
	root *os.Root
	key  []byte
	home KeyHome
	keys keyStore
	file file
}

// FilePath returns the vault file of the vault directory dir.
func FilePath(dir string) string {
	return filepath.Join(dir, fileName)
}

// DefaultDir returns the directory of the daemon state, where the vault and its key live.
func DefaultDir() string {
	return filepath.Dir(config.DefaultPath())
}

// Open reads the vault in dir under a shared lock, so the vault file and its key are read from the same rotation; it returns ErrWriteInProgress when a write holds the lock for longer than the wait allows, and ErrKeyAbsent when the vault holds entries and its key is in neither the keyring nor the key file.
func Open(ctx context.Context, dir string) (*Vault, error) {
	var opened *Vault
	err := readWith(ctx, dir, osRing(), func(vault *Vault) error {
		opened = vault
		return nil
	})
	return opened, err
}

// Read runs read on the vault in dir while holding a shared lock: readers run together and wait only for a write. It creates the vault directory when it is missing, and it may promote a key that a write staged; it never sweeps leftover files, which only the next writer does. It returns the errors Open does.
func Read(ctx context.Context, dir string, read func(*Vault) error) error {
	return readWith(ctx, dir, osRing(), read)
}

func readWith(ctx context.Context, dir string, ring *ringGate, read func(*Vault) error) error {
	if err := os.MkdirAll(dir, dirMode); err != nil {
		return fmt.Errorf("create vault directory: %w", err)
	}
	return withVaultRoot(dir, func(root *os.Root) error {
		release, err := lockWithin(ctx, root, filelock.AcquireSharedIn)
		if err != nil {
			return err
		}
		defer release()
		opened, err := openVault(ctx, root, false, ring)
		if err != nil {
			return err
		}
		defer opened.detach()
		return read(opened)
	})
}

func withVaultRoot(dir string, use func(*os.Root) error) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return fmt.Errorf("open vault directory: %w", err)
	}
	return errors.Join(use(root), root.Close())
}

func lockWithin(ctx context.Context, root *os.Root, take func(context.Context, *os.Root, string) (func(), error)) (func(), error) {
	waitCtx, cancel := context.WithTimeout(ctx, lockWait)
	defer cancel()
	release, err := take(waitCtx, root, lockFileName)
	if ctx.Err() == nil && errors.Is(err, context.DeadlineExceeded) {
		return nil, fmt.Errorf("lock vault: %w", ErrWriteInProgress)
	}
	if err != nil {
		return nil, fmt.Errorf("lock vault: %w", err)
	}
	return release, nil
}

// Edit runs edit on the vault in dir while holding the vault lock, so no other write interleaves with it. It reads vault.json and the key under the lock, and creates a key only when create is true and the vault holds no entry. It waits for the lock as long as Open does, and returns ErrWriteInProgress when a write holds it for longer; the wait does not cover edit.
func Edit(ctx context.Context, dir string, create bool, edit func(*Vault) error) error {
	if err := os.MkdirAll(dir, dirMode); err != nil {
		return fmt.Errorf("create vault directory: %w", err)
	}
	return withVaultRoot(dir, func(root *os.Root) error {
		release, err := lockWithin(ctx, root, filelock.AcquireIn)
		if err != nil {
			return err
		}
		defer release()
		sweepStaging(root)
		opened, err := openVault(ctx, root, create, osRing())
		if err != nil {
			return err
		}
		return edit(opened)
	})
}

func sweepStaging(root *os.Root) {
	var errs []error
	for _, name := range []string{fileName, fileName + backupSuffix, keyFileName, keyFileName + backupSuffix, keyStaging} {
		errs = append(errs, atomicfile.SweepIn(root, name))
	}
	if err := errors.Join(errs...); err != nil {
		slog.Debug("staging files not swept", "dir", root.Name(), "err", err)
	}
}

// Values reads the named entries of the vault in dir under one shared lock and one key resolution, however many names it is given. A name with no entry is left out of the result; any other failure fails the whole read.
func Values(ctx context.Context, dir string, names []string) (map[string]string, error) {
	return valuesWith(ctx, dir, names, osRing())
}

func valuesWith(ctx context.Context, dir string, names []string, ring *ringGate) (map[string]string, error) {
	values := make(map[string]string, len(names))
	if len(names) == 0 {
		return values, nil
	}
	err := readWith(ctx, dir, ring, func(opened *Vault) error {
		for _, name := range names {
			value, err := opened.Value(name)
			if errors.Is(err, ErrNotFound) {
				continue
			}
			if err != nil {
				return err
			}
			values[name] = value
		}
		return nil
	})
	return values, err
}

func openVault(ctx context.Context, root *os.Root, create bool, ring *ringGate) (*Vault, error) {
	keys, err := newKeyStore(root, ring)
	if err != nil {
		return nil, err
	}
	stored, err := readFile(filepath.Join(root.Name(), fileName))
	if err != nil {
		return nil, err
	}
	key, home, err := resolveKey(ctx, keys, stored)
	if create && len(stored.Entries) == 0 && errors.Is(err, ErrKeyAbsent) {
		key, home, err = createKey(ctx, keys)
	}
	if absent, isAbsent := errors.AsType[KeyAbsentError](err); isAbsent && !create && len(stored.Entries) == 0 {
		return &Vault{root: root, home: absent.Home, keys: keys, file: stored}, nil
	}
	if err != nil {
		return nil, err
	}
	if create && !opensAll(key, stored) {
		return nil, ErrLocked
	}
	return &Vault{root: root, key: key, home: home, keys: keys, file: stored}, nil
}

func createKey(ctx context.Context, keys keyStore) ([]byte, KeyHome, error) {
	key, err := newKey()
	if err != nil {
		return nil, KeyHome{}, err
	}
	home, err := keys.current().store(ctx, key)
	if err != nil {
		return nil, KeyHome{}, err
	}
	return key, home, nil
}

func resolveKey(ctx context.Context, keys keyStore, stored file) ([]byte, KeyHome, error) {
	current, currentErr := keys.current().candidates(ctx)
	staged, stagedErr := keys.pending().staged(ctx)
	if stagedErr != nil {
		return nil, KeyHome{}, stagedErr
	}
	all := slices.Concat(current.found, staged.found)
	if len(all) == 0 {
		return nil, KeyHome{}, currentErr
	}
	best, opened := all[0], -1
	for _, candidate := range all {
		if count := openedCount(candidate.key, stored); count > opened {
			best, opened = candidate, count
		}
	}
	fault := errors.Join(current.fault, staged.fault)
	if len(stored.Entries) > 0 && opened == 0 {
		return nil, KeyHome{}, lockedError(len(stored.Entries), fault)
	}
	if best.staged && opened == len(stored.Entries) {
		return promote(ctx, keys, best.key)
	}
	return best.key, withKeyringFault(best.home, fault), nil
}

func lockedError(entries int, keyringFault error) error {
	return fmt.Errorf("the vault key opens none of the %d entries: %w", entries, errors.Join(ErrLocked, keyringFault))
}

func withKeyringFault(home KeyHome, fault error) KeyHome {
	if !home.Keyring && home.Fallback == nil {
		home.Fallback = fault
	}
	return home
}

func promote(ctx context.Context, keys keyStore, key []byte) ([]byte, KeyHome, error) {
	home, err := keys.current().store(ctx, key)
	if err != nil {
		return nil, KeyHome{}, err
	}
	if err := keys.pending().remove(ctx); err != nil {
		return nil, KeyHome{}, err
	}
	return key, home, nil
}

func openedCount(key []byte, stored file) int {
	opened := 0
	for name, sealed := range stored.Entries {
		if _, err := openEntry(key, name, sealed); err == nil {
			opened++
		}
	}
	return opened
}

func opensAll(key []byte, stored file) bool {
	return openedCount(key, stored) == len(stored.Entries)
}

// Set encrypts value under name, replacing any earlier entry; the name, the kind and the write time are authenticated with the value.
func (v *Vault) Set(name, kind, value string) error {
	if err := checkName(name); err != nil {
		return err
	}
	if strings.TrimSpace(value) == "" {
		return ErrEmptySecret
	}
	sealed := entry{Type: kind, UpdatedAt: time.Now().UTC()}
	if err := sealEntry(v.key, name, &sealed, []byte(value)); err != nil {
		return err
	}
	next := v.file.clone()
	next.Entries[name] = sealed
	return v.commit(next)
}

// Remove deletes the entry under name.
func (v *Vault) Remove(name string) error {
	if _, ok := v.file.Entries[name]; !ok {
		return fmt.Errorf("%s: %w", name, ErrNotFound)
	}
	next := v.file.clone()
	delete(next.Entries, name)
	return v.commit(next)
}

// Value decrypts the entry under name; it is the only way a value leaves the vault, and only the key proxy and the export call it.
func (v *Vault) Value(name string) (string, error) {
	stored, ok := v.file.Entries[name]
	if !ok {
		return "", fmt.Errorf("%s: %w", name, ErrNotFound)
	}
	plain, err := openEntry(v.key, name, stored)
	if err != nil {
		return "", fmt.Errorf("%s: %w", name, err)
	}
	return string(plain), nil
}

// List returns every entry without its value, sorted by name.
func (v *Vault) List() []Info {
	infos := make([]Info, 0, len(v.file.Entries))
	for _, name := range slices.Sorted(maps.Keys(v.file.Entries)) {
		stored := v.file.Entries[name]
		infos = append(infos, Info{Name: name, Type: stored.Type, UpdatedAt: stored.UpdatedAt})
	}
	return infos
}

// Home reports where the vault key lives, so the caller can tell the owner where to back it up.
func (v *Vault) Home() KeyHome {
	return v.home
}

// Rotate replaces the vault key and re-encrypts every entry under it with fresh nonces. The old vault file and key are kept as .bak copies, and the new key is staged before the vault file is rewritten, so an interrupted rotation still opens.
func (v *Vault) Rotate(ctx context.Context) error {
	if len(v.file.Entries) == 0 {
		return ErrNothingToRotate
	}
	fresh, err := newKey()
	if err != nil {
		return err
	}
	next, err := v.resealed(fresh)
	if err != nil {
		return err
	}
	return v.swapKey(ctx, fresh, next)
}

func (v *Vault) swapKey(ctx context.Context, fresh []byte, next file) error {
	if err := v.backup(); err != nil {
		return err
	}
	if _, err := v.keys.pending().store(ctx, fresh); err != nil {
		return err
	}
	if err := v.writeFile(next); err != nil {
		return errors.Join(err, v.keys.pending().remove(ctx))
	}
	finishing := context.WithoutCancel(ctx)
	home, err := v.keys.current().store(finishing, fresh)
	if err != nil {
		return err
	}
	if err := v.keys.pending().remove(finishing); err != nil {
		return err
	}
	v.key, v.file, v.home = fresh, next, home
	return nil
}

func (v *Vault) resealed(key []byte) (file, error) {
	next := file{Version: FormatVersion, Entries: make(map[string]entry, len(v.file.Entries))}
	for name, stored := range v.file.Entries {
		plain, err := openEntry(v.key, name, stored)
		if err != nil {
			return file{}, fmt.Errorf("%s: %w", name, err)
		}
		sealed := entry{Type: stored.Type, UpdatedAt: stored.UpdatedAt}
		if err := sealEntry(key, name, &sealed, plain); err != nil {
			return file{}, err
		}
		next.Entries[name] = sealed
	}
	return next, nil
}

func (v *Vault) backup() error {
	if v.root == nil {
		return ErrReadOnly
	}
	data, err := json.MarshalIndent(v.file, "", "  ")
	if err != nil {
		return fmt.Errorf("encode vault backup: %w", err)
	}
	if err := atomicfile.WriteIn(v.root, fileName+backupSuffix, data, fileMode); err != nil {
		return err
	}
	if v.home.Keyring {
		return nil
	}
	return atomicfile.WriteIn(v.root, keyFileName+backupSuffix, v.key, fileMode)
}

func (v *Vault) commit(next file) error {
	if err := v.writeFile(next); err != nil {
		return err
	}
	v.file = next
	return nil
}

func (v *Vault) writeFile(next file) error {
	if v.root == nil {
		return ErrReadOnly
	}
	data, err := json.MarshalIndent(next, "", "  ")
	if err != nil {
		return fmt.Errorf("encode vault: %w", err)
	}
	return atomicfile.WriteIn(v.root, fileName, data, fileMode)
}

func (v *Vault) detach() {
	v.root = nil
	v.keys.root = nil
}

func (f file) clone() file {
	return file{Version: f.Version, Entries: maps.Clone(f.Entries)}
}

func checkName(name string) error {
	if !config.ValidVaultName(name) {
		return ErrBadName
	}
	return nil
}

func readFile(path string) (file, error) {
	data, err := os.ReadFile(filepath.Clean(path))
	if errors.Is(err, fs.ErrNotExist) {
		return file{Version: FormatVersion, Entries: make(map[string]entry)}, nil
	}
	if err != nil {
		return file{}, fmt.Errorf("read vault: %w", err)
	}
	var stored file
	if err := json.Unmarshal(data, &stored); err != nil {
		return file{}, fmt.Errorf("decode vault: %w", err)
	}
	if stored.Version != FormatVersion {
		return file{}, fmt.Errorf("version %d: %w", stored.Version, ErrUnknownVersion)
	}
	if stored.Entries == nil {
		stored.Entries = make(map[string]entry)
	}
	return stored, nil
}

func newKey() ([]byte, error) {
	key := make([]byte, keyBytes)
	if _, err := rand.Read(key); err != nil {
		return nil, fmt.Errorf("generate vault key: %w", err)
	}
	return key, nil
}

func sealEntry(key []byte, name string, sealed *entry, plain []byte) error {
	aead, err := newAEAD(key)
	if err != nil {
		return err
	}
	nonce := make([]byte, aead.NonceSize())
	if _, err = rand.Read(nonce); err != nil {
		return fmt.Errorf("generate nonce: %w", err)
	}
	associated, err := associatedData(name, *sealed)
	if err != nil {
		return err
	}
	sealed.Nonce = nonce
	sealed.Ciphertext = aead.Seal(nil, nonce, plain, associated)
	return nil
}

func openEntry(key []byte, name string, stored entry) ([]byte, error) {
	aead, err := newAEAD(key)
	if err != nil {
		return nil, err
	}
	if len(stored.Nonce) != aead.NonceSize() {
		return nil, ErrLocked
	}
	associated, err := associatedData(name, stored)
	if err != nil {
		return nil, err
	}
	plain, err := aead.Open(nil, stored.Nonce, stored.Ciphertext, associated)
	if err != nil {
		return nil, ErrLocked
	}
	return plain, nil
}

func associatedData(name string, stored entry) ([]byte, error) {
	data, err := json.Marshal([]string{name, stored.Type, stored.UpdatedAt.UTC().Format(time.RFC3339Nano)})
	if err != nil {
		return nil, fmt.Errorf("encode entry binding: %w", err)
	}
	return data, nil
}

func newAEAD(key []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("vault cipher: %w", err)
	}
	return cipher.NewGCM(block)
}

const (
	// EnvKind is the type of a vault entry that holds an environment variable.
	EnvKind   = "env"
	envPrefix = "env."
)

func secretEnvMarkers() []string {
	return []string{"TOKEN", "KEY", "SECRET", "PASSWORD", "PASSWD", "CREDENTIAL", "AUTH", "HEADERS", "DSN", "PAT", "PASS"}
}

func plainEnvNames() []string {
	return []string{"TZ", "LANG", "LC_ALL", "LC_COLLATE", "LC_CTYPE", "LC_MESSAGES", "LC_MONETARY", "LC_NUMERIC", "LC_TIME"}
}

func plainEnvSuffixes() []string {
	return []string{"_ID", "_CMD"}
}

func clearEnvPrefixes() []string {
	return append([]string{"HERRSCHER_", "MEMORY_", "AGENT_", "OTEL_"}, contracts.Default.EnvPrefixes()...)
}

func clearEnvSuffixes() []string {
	return []string{"_MODEL", "_STREAM", "_DIR", "_KIND", "_EFFORT", "_VERBOSITY", "_CONTEXT_MESSAGES", "_TIDY_PINGS", "_MESSAGE_DELETES"}
}

const baseURLSuffix = "_BASE_URL"

// IsSecretEnv reports whether the environment variable key is a secret by its name, which the vault holds rather than the settings file. A name holding a secret marker is always one. Otherwise the POSIX locale and timezone names, the names ending in _ID or _CMD and the base URLs are not, and a name with no clear prefix or suffix is a secret.
func IsSecretEnv(key string) bool {
	upper := strings.ToUpper(key)
	if containsAny(upper, secretEnvMarkers()) {
		return true
	}
	if strings.HasSuffix(upper, baseURLSuffix) {
		return false
	}
	if strings.Contains(upper, "URL") {
		return true
	}
	if slices.Contains(plainEnvNames(), upper) || hasAnySuffix(upper, plainEnvSuffixes()) {
		return false
	}
	return !hasAnyPrefix(upper, clearEnvPrefixes()) && !hasAnySuffix(upper, clearEnvSuffixes())
}

func containsAny(text string, markers []string) bool {
	return slices.ContainsFunc(markers, func(marker string) bool { return strings.Contains(text, marker) })
}

func hasAnyPrefix(text string, prefixes []string) bool {
	return slices.ContainsFunc(prefixes, func(prefix string) bool { return strings.HasPrefix(text, prefix) })
}

func hasAnySuffix(text string, suffixes []string) bool {
	return slices.ContainsFunc(suffixes, func(suffix string) bool { return strings.HasSuffix(text, suffix) })
}

// EnvName returns the vault name that holds the environment variable key.
func EnvName(key string) string {
	return envPrefix + key
}

// EnvNames returns the names of the environment variables the vault in dir holds, sorted. It reads nothing and creates nothing when the vault file does not exist.
func EnvNames(ctx context.Context, dir string) ([]string, error) {
	if _, err := os.Stat(FilePath(dir)); errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	opened, err := Open(ctx, dir)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, info := range opened.List() {
		if key, isEnv := strings.CutPrefix(info.Name, envPrefix); isEnv && info.Type == EnvKind {
			names = append(names, key)
		}
	}
	return names, nil
}

// EnvVars returns the environment variables the vault in dir holds, by variable name, decrypted. It reads nothing and creates nothing when the vault file does not exist.
func EnvVars(ctx context.Context, dir string) (map[string]string, error) {
	names, err := EnvNames(ctx, dir)
	if err != nil || len(names) == 0 {
		return nil, err
	}
	opened, err := Open(ctx, dir)
	if err != nil {
		return nil, err
	}
	vars := make(map[string]string, len(names))
	for _, key := range names {
		value, valueErr := opened.Value(EnvName(key))
		if valueErr != nil {
			return nil, valueErr
		}
		vars[key] = value
	}
	return vars, nil
}
