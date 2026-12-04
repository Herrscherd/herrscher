package vault

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/Herrscherd/herrscher/core/internal/atomicfile"
	"github.com/zalando/go-keyring"
)

const keyringService = "herrscher"

// KeyHome says where the vault key lives: in the system keyring under Account, or in the key file at Path.
type KeyHome struct {
	Keyring bool
	Account string
	Path    string
}

type keyStore struct {
	dir     string
	account string
}

func newKeyStore(dir string) (keyStore, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return keyStore{}, fmt.Errorf("resolve vault directory: %w", err)
	}
	sum := sha256.Sum256([]byte(abs))
	return keyStore{dir: abs, account: "vault-" + hex.EncodeToString(sum[:8])}, nil
}

func (s keyStore) current() keySlot {
	return keySlot{account: s.account, file: filepath.Join(s.dir, keyFileName)}
}

func (s keyStore) pending() keySlot {
	return keySlot{account: s.account + ".new", file: filepath.Join(s.dir, keyStaging)}
}

type keySlot struct {
	account string
	file    string
}

func (s keySlot) load() ([]byte, KeyHome, error) {
	encoded, ringErr := keyring.Get(keyringService, s.account)
	if ringErr == nil {
		key, err := decodeKey(encoded)
		return key, KeyHome{Keyring: true, Account: s.account}, err
	}
	key, err := readKey(s.file)
	if errors.Is(err, ErrKeyAbsent) && !errors.Is(ringErr, keyring.ErrNotFound) {
		return nil, KeyHome{}, fmt.Errorf("%w: system keyring unavailable (%v)", ErrKeyAbsent, ringErr)
	}
	return key, KeyHome{Path: s.file}, err
}

func (s keySlot) store(key []byte) (KeyHome, error) {
	if err := keyring.Set(keyringService, s.account, base64.StdEncoding.EncodeToString(key)); err == nil {
		if err := removeIfPresent(s.file); err != nil {
			return KeyHome{}, err
		}
		return KeyHome{Keyring: true, Account: s.account}, nil
	}
	forgetKeyring(s.account)
	if err := atomicfile.Write(s.file, key, fileMode); err != nil {
		return KeyHome{}, fmt.Errorf("write vault key file: %w", err)
	}
	return KeyHome{Path: s.file}, nil
}

func (s keySlot) remove() error {
	forgetKeyring(s.account)
	return removeIfPresent(s.file)
}

func forgetKeyring(account string) {
	_ = keyring.Delete(keyringService, account)
}

func removeIfPresent(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("remove vault key file: %w", err)
	}
	return nil
}

func decodeKey(encoded string) ([]byte, error) {
	key, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil, fmt.Errorf("vault key in system keyring is not base64: %w", err)
	}
	if len(key) != keyBytes {
		return nil, fmt.Errorf("vault key in system keyring: %w", ErrKeyLength)
	}
	return key, nil
}
