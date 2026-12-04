// Package vault keeps the daemon's secrets encrypted at rest, under a key held in the system keyring or, when no keyring answers, in a key file beside the vault file.
package vault

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/internal/atomicfile"
)

const (
	FormatVersion = 1
	fileName      = "vault.json"
	backupSuffix  = ".bak"
	keyFileName   = "vault.key"
	keyStaging    = "vault.key.new"
	keyBytes      = 32
	fileMode      = 0o600
)

var (
	// ErrUnknownVersion reports a vault file written by a format this daemon does not read.
	ErrUnknownVersion = errors.New("vault format version is not supported")
	// ErrKeyAbsent reports a vault whose key is missing from the keyring and the key file, so nothing in it can be read.
	ErrKeyAbsent = errors.New("vault key is missing from the system keyring and the key file")
	// ErrKeyFileOpen reports a key file readable or writable by anyone but its owner.
	ErrKeyFileOpen = errors.New("vault key file is readable by others than its owner, chmod 600 it")
	// ErrKeyNotRegular reports a key file that is a link, pipe or device rather than a regular file.
	ErrKeyNotRegular = errors.New("vault key file must be a regular file, not a link, pipe or device")
	// ErrKeyLength reports a key that does not hold a whole key.
	ErrKeyLength = errors.New("vault key does not hold a whole key")
	// ErrLocked reports a vault entry that its key does not open.
	ErrLocked = errors.New("vault entry cannot be opened with the vault key")
	// ErrEmptySecret reports a secret value that is blank.
	ErrEmptySecret = errors.New("secret value is empty")
	// ErrNotFound reports a name with no entry in the vault.
	ErrNotFound = errors.New("no secret under this name")
	// ErrBadName reports a name that is empty, too long, or holds characters outside letters, digits, dot, dash and underscore.
	ErrBadName = errors.New("secret name must be 1 to 64 letters, digits, dot, dash or underscore")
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

// Info describes one entry without its value.
type Info struct {
	Name      string
	Type      string
	UpdatedAt time.Time
}

// Vault is the encrypted store of the daemon's secrets, opened from the directory that holds vault.json and the key.
type Vault struct {
	dir  string
	key  []byte
	home KeyHome
	keys keyStore
	file file
}

// DefaultDir returns the directory of the daemon state, where the vault and its key live.
func DefaultDir() string {
	return filepath.Dir(config.DefaultPath())
}

// Open reads the vault in dir; it returns ErrKeyAbsent when the key is in neither the keyring nor the key file.
func Open(dir string) (*Vault, error) {
	return openVault(dir, false)
}

// OpenForWrite opens the vault in dir and creates its key when the vault holds no entry yet; it refuses to make a new key for a vault that has entries.
func OpenForWrite(dir string) (*Vault, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("create vault directory: %w", err)
	}
	return openVault(dir, true)
}

func openVault(dir string, create bool) (*Vault, error) {
	keys, err := newKeyStore(dir)
	if err != nil {
		return nil, err
	}
	stored, err := readFile(filepath.Join(dir, fileName))
	if err != nil {
		return nil, err
	}
	key, home, err := resolveKey(keys, stored)
	if create && len(stored.Entries) == 0 && errors.Is(err, ErrKeyAbsent) {
		key, home, err = createKey(keys)
	}
	if err != nil {
		return nil, err
	}
	if create && !opensAll(key, stored) {
		return nil, ErrLocked
	}
	return &Vault{dir: dir, key: key, home: home, keys: keys, file: stored}, nil
}

func createKey(keys keyStore) ([]byte, KeyHome, error) {
	key, err := newKey()
	if err != nil {
		return nil, KeyHome{}, err
	}
	home, err := keys.current().store(key)
	if err != nil {
		return nil, KeyHome{}, err
	}
	return key, home, nil
}

func resolveKey(keys keyStore, stored file) ([]byte, KeyHome, error) {
	key, home, err := keys.current().load()
	if err == nil && opensAll(key, stored) {
		return key, home, nil
	}
	if pending, _, pendingErr := keys.pending().load(); pendingErr == nil && opensAll(pending, stored) {
		return promote(keys, pending)
	}
	if err != nil {
		return nil, KeyHome{}, err
	}
	return key, home, nil
}

func promote(keys keyStore, key []byte) ([]byte, KeyHome, error) {
	home, err := keys.current().store(key)
	if err != nil {
		return nil, KeyHome{}, err
	}
	if err := keys.pending().remove(); err != nil {
		return nil, KeyHome{}, err
	}
	return key, home, nil
}

func opensAll(key []byte, stored file) bool {
	for name, sealed := range stored.Entries {
		if _, err := openEntry(key, name, sealed); err != nil {
			return false
		}
	}
	return true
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

// Value decrypts the entry under name; it is the only way a value leaves the vault, and only the key proxy calls it.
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
func (v *Vault) Rotate() error {
	fresh, err := newKey()
	if err != nil {
		return err
	}
	next, err := v.resealed(fresh)
	if err != nil {
		return err
	}
	if err := v.backup(); err != nil {
		return err
	}
	if _, err := v.keys.pending().store(fresh); err != nil {
		return err
	}
	if err := v.writeFile(next); err != nil {
		return errors.Join(err, v.keys.pending().remove())
	}
	home, err := v.keys.current().store(fresh)
	if err != nil {
		return err
	}
	if err := v.keys.pending().remove(); err != nil {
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
	data, err := json.MarshalIndent(v.file, "", "  ")
	if err != nil {
		return fmt.Errorf("encode vault backup: %w", err)
	}
	if err := atomicfile.Write(filepath.Join(v.dir, fileName+backupSuffix), data, fileMode); err != nil {
		return err
	}
	if v.home.Keyring {
		return nil
	}
	return atomicfile.Write(filepath.Join(v.dir, keyFileName+backupSuffix), v.key, fileMode)
}

func (v *Vault) commit(next file) error {
	if err := v.writeFile(next); err != nil {
		return err
	}
	v.file = next
	return nil
}

func (v *Vault) writeFile(next file) error {
	data, err := json.MarshalIndent(next, "", "  ")
	if err != nil {
		return fmt.Errorf("encode vault: %w", err)
	}
	return atomicfile.Write(filepath.Join(v.dir, fileName), data, fileMode)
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
		return file{Version: FormatVersion, Entries: map[string]entry{}}, nil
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
		stored.Entries = map[string]entry{}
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
	if _, err := rand.Read(nonce); err != nil {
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
