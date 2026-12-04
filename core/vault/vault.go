// Package vault keeps the daemon's secrets encrypted at rest, under a key held in its own file beside the vault file.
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
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/internal/atomicfile"
)

const (
	FormatVersion = 1
	fileName      = "vault.json"
	keyFileName   = "vault.key"
	keyStaging    = "vault.key.new"
	keyBytes      = 32
	fileMode      = 0o600
	nameMaxLength = 64
)

var (
	// ErrUnknownVersion reports a vault file written by a format this daemon does not read.
	ErrUnknownVersion = errors.New("vault format version is not supported")
	// ErrKeyAbsent reports a vault whose key file is missing, so nothing in it can be read.
	ErrKeyAbsent = errors.New("vault key file is missing")
	// ErrKeyFileOpen reports a key file readable or writable by anyone but its owner.
	ErrKeyFileOpen = errors.New("vault key file is readable by others than its owner, chmod 600 it")
	// ErrKeyNotRegular reports a key file that is a link, pipe or device rather than a regular file.
	ErrKeyNotRegular = errors.New("vault key file must be a regular file, not a link, pipe or device")
	// ErrKeyLength reports a key file that does not hold a whole key.
	ErrKeyLength = errors.New("vault key file does not hold a whole key")
	// ErrLocked reports a vault entry that its key does not open.
	ErrLocked = errors.New("vault entry cannot be opened with the vault key")
	// ErrEmptySecret reports a secret value that is blank.
	ErrEmptySecret = errors.New("secret value is empty")
	// ErrNotFound reports a name with no entry in the vault.
	ErrNotFound = errors.New("no secret under this name")
	// ErrBadName reports a name that is empty, too long, or holds characters outside letters, digits, dot, dash and underscore.
	ErrBadName = errors.New("secret name must be 1 to 64 letters, digits, dot, dash or underscore")
)

var namePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)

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

// Vault is the encrypted store of the daemon's secrets, opened from the directory that holds vault.json and vault.key.
type Vault struct {
	dir  string
	key  []byte
	file file
}

// DefaultDir returns the directory of the daemon state, where the vault and its key live.
func DefaultDir() string {
	return filepath.Dir(config.DefaultPath())
}

// Open reads the vault in dir; it returns ErrKeyAbsent when the key file is missing.
func Open(dir string) (*Vault, error) {
	key, err := readKey(filepath.Join(dir, keyFileName))
	if err != nil {
		return nil, err
	}
	stored, err := readFile(filepath.Join(dir, fileName))
	if err != nil {
		return nil, err
	}
	return &Vault{dir: dir, key: key, file: stored}, nil
}

// OpenForWrite opens the vault in dir and creates its key when there is none yet.
func OpenForWrite(dir string) (*Vault, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("create vault directory: %w", err)
	}
	key, err := readKey(filepath.Join(dir, keyFileName))
	if errors.Is(err, ErrKeyAbsent) {
		if key, err = newKey(); err != nil {
			return nil, err
		}
		if err = atomicfile.Write(filepath.Join(dir, keyFileName), key, fileMode); err != nil {
			return nil, err
		}
	} else if err != nil {
		return nil, err
	}
	stored, err := readFile(filepath.Join(dir, fileName))
	if err != nil {
		return nil, err
	}
	return &Vault{dir: dir, key: key, file: stored}, nil
}

// Set encrypts value under name, replacing any earlier entry; the name is authenticated with the value.
func (v *Vault) Set(name, kind, value string) error {
	if err := checkName(name); err != nil {
		return err
	}
	if strings.TrimSpace(value) == "" {
		return ErrEmptySecret
	}
	sealed, err := sealEntry(v.key, name, []byte(value))
	if err != nil {
		return err
	}
	sealed.Type = kind
	sealed.UpdatedAt = time.Now().UTC()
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

// Rotate replaces the vault key and re-encrypts every entry under it with fresh nonces.
func (v *Vault) Rotate() error {
	fresh, err := newKey()
	if err != nil {
		return err
	}
	next := file{Version: FormatVersion, Entries: make(map[string]entry, len(v.file.Entries))}
	for name, stored := range v.file.Entries {
		plain, openErr := openEntry(v.key, name, stored)
		if openErr != nil {
			return fmt.Errorf("%s: %w", name, openErr)
		}
		sealed, sealErr := sealEntry(fresh, name, plain)
		if sealErr != nil {
			return sealErr
		}
		sealed.Type, sealed.UpdatedAt = stored.Type, stored.UpdatedAt
		next.Entries[name] = sealed
	}
	staged := filepath.Join(v.dir, keyStaging)
	if err := atomicfile.Write(staged, fresh, fileMode); err != nil {
		return err
	}
	if err := v.writeFile(next); err != nil {
		return errors.Join(err, os.Remove(staged))
	}
	if err := os.Rename(staged, filepath.Join(v.dir, keyFileName)); err != nil {
		return fmt.Errorf("replace vault key: %w", err)
	}
	v.key = fresh
	v.file = next
	return nil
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
	if !namePattern.MatchString(name) {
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

func sealEntry(key []byte, name string, plain []byte) (entry, error) {
	aead, err := newAEAD(key)
	if err != nil {
		return entry{}, err
	}
	nonce := make([]byte, aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return entry{}, fmt.Errorf("generate nonce: %w", err)
	}
	return entry{Nonce: nonce, Ciphertext: aead.Seal(nil, nonce, plain, []byte(name))}, nil
}

func openEntry(key []byte, name string, stored entry) ([]byte, error) {
	aead, err := newAEAD(key)
	if err != nil {
		return nil, err
	}
	if len(stored.Nonce) != aead.NonceSize() {
		return nil, ErrLocked
	}
	plain, err := aead.Open(nil, stored.Nonce, stored.Ciphertext, []byte(name))
	if err != nil {
		return nil, ErrLocked
	}
	return plain, nil
}

func newAEAD(key []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("vault cipher: %w", err)
	}
	return cipher.NewGCM(block)
}
