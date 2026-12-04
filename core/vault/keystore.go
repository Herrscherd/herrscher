package vault

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"github.com/zalando/go-keyring"

	"github.com/Herrscherd/herrscher/core/internal/atomicfile"
)

const (
	keyringService = "herrscher"
	keyringWait    = 5 * time.Second
	accountPrefix  = "vault-"
	accountBytes   = 8
	stagedSuffix   = ".new"
)

type secretRing interface {
	Get(service, account string) (string, error)
	Set(service, account, secret string) error
	Delete(service, account string) error
}

type osKeyring struct{}

func (osKeyring) Get(service, account string) (string, error) {
	return keyring.Get(service, account)
}

func (osKeyring) Set(service, account, secret string) error {
	return keyring.Set(service, account, secret)
}

func (osKeyring) Delete(service, account string) error {
	return keyring.Delete(service, account)
}

func osRing() secretRing {
	return boundedRing{inner: osKeyring{}, wait: keyringWait}
}

type boundedRing struct {
	inner secretRing
	wait  time.Duration
}

func (r boundedRing) Get(service, account string) (string, error) {
	return bounded(r.wait, func() (string, error) {
		return r.inner.Get(service, account)
	})
}

func (r boundedRing) Set(service, account, secret string) error {
	_, err := bounded(r.wait, func() (struct{}, error) {
		return struct{}{}, r.inner.Set(service, account, secret)
	})
	return err
}

func (r boundedRing) Delete(service, account string) error {
	_, err := bounded(r.wait, func() (struct{}, error) {
		return struct{}{}, r.inner.Delete(service, account)
	})
	return err
}

func bounded[Reply any](wait time.Duration, call func() (Reply, error)) (Reply, error) {
	type outcome struct {
		value Reply
		err   error
	}
	answered := make(chan outcome, 1)
	go func() {
		value, err := call()
		answered <- outcome{value: value, err: err}
	}()
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case result := <-answered:
		return result.value, result.err
	case <-timer.C:
		var zero Reply
		return zero, ErrKeyringTimeout
	}
}

type ringGate struct {
	backend secretRing
	stalled bool
}

func (g *ringGate) get(service, account string) (string, error) {
	if g.stalled {
		return "", ErrKeyringTimeout
	}
	secret, err := g.backend.Get(service, account)
	g.note(err)
	return secret, err
}

func (g *ringGate) set(service, account, secret string) error {
	if g.stalled {
		return ErrKeyringTimeout
	}
	err := g.backend.Set(service, account, secret)
	g.note(err)
	return err
}

func (g *ringGate) remove(service, account string) error {
	if g.stalled {
		return ErrKeyringTimeout
	}
	err := g.backend.Delete(service, account)
	g.note(err)
	return err
}

func (g *ringGate) note(err error) {
	if errors.Is(err, ErrKeyringTimeout) {
		g.stalled = true
	}
}

type keyStore struct {
	dir     string
	account string
	ring    *ringGate
}

func newKeyStore(dir string, ring secretRing) (keyStore, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return keyStore{}, fmt.Errorf("resolve vault directory: %w", err)
	}
	resolved, err := resolveDir(abs)
	if err != nil {
		return keyStore{}, fmt.Errorf("resolve vault directory: %w", err)
	}
	sum := sha256.Sum256([]byte(resolved))
	return keyStore{
		dir:     resolved,
		account: accountPrefix + hex.EncodeToString(sum[:accountBytes]),
		ring:    &ringGate{backend: ring},
	}, nil
}

func resolveDir(abs string) (string, error) {
	rest := ""
	for dir := abs; ; {
		resolved, err := filepath.EvalSymlinks(dir)
		if err == nil {
			return filepath.Join(resolved, rest), nil
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return "", err
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return abs, nil
		}
		rest = filepath.Join(filepath.Base(dir), rest)
		dir = parent
	}
}

func (s keyStore) current() keySlot {
	return keySlot{ring: s.ring, account: s.account, file: filepath.Join(s.dir, keyFileName)}
}

func (s keyStore) pending() keySlot {
	return keySlot{ring: s.ring, account: s.account + stagedSuffix, file: filepath.Join(s.dir, keyStaging)}
}

type keySlot struct {
	ring    *ringGate
	account string
	file    string
}

type keyCandidate struct {
	key    []byte
	home   KeyHome
	staged bool
}

func (s keySlot) usable() []keyCandidate {
	found, err := s.candidates()
	if err != nil {
		return nil
	}
	return found
}

func (s keySlot) candidates() ([]keyCandidate, error) {
	var found []keyCandidate
	ringErr := s.readKeyring(&found)
	fileKey, fileErr := readKey(s.file)
	if fileErr == nil {
		found = append(found, keyCandidate{key: fileKey, home: KeyHome{Path: s.file, Fallback: fallbackReason(ringErr)}})
	}
	if len(found) > 0 {
		return found, nil
	}
	if !errors.Is(fileErr, ErrKeyAbsent) {
		return nil, fileErr
	}
	return nil, absentKey(s, ringErr)
}

func (s keySlot) readKeyring(found *[]keyCandidate) error {
	encoded, err := s.ring.get(keyringService, s.account)
	if err != nil {
		return err
	}
	key, err := decodeKey(encoded)
	if err != nil {
		return err
	}
	*found = append(*found, keyCandidate{key: key, home: KeyHome{Keyring: true, Account: s.account}})
	return nil
}

func absentKey(slot keySlot, ringErr error) error {
	if ringErr == nil || errors.Is(ringErr, keyring.ErrNotFound) {
		return KeyAbsentError{Home: KeyHome{Keyring: true, Account: slot.account}}
	}
	return KeyAbsentError{Home: KeyHome{Path: slot.file, Fallback: ringErr}}
}

func fallbackReason(ringErr error) error {
	if ringErr == nil || errors.Is(ringErr, keyring.ErrNotFound) {
		return nil
	}
	return ringErr
}

func (s keySlot) store(key []byte) (KeyHome, error) {
	setErr := s.ring.set(keyringService, s.account, base64.StdEncoding.EncodeToString(key))
	if setErr == nil {
		if err := removeIfPresent(s.file); err != nil {
			return KeyHome{}, err
		}
		return KeyHome{Keyring: true, Account: s.account}, nil
	}
	forgetKeyring(s.ring, s.account)
	if err := atomicfile.Write(s.file, key, fileMode); err != nil {
		return KeyHome{}, fmt.Errorf("write vault key file: %w", err)
	}
	return KeyHome{Path: s.file, Fallback: setErr}, nil
}

func (s keySlot) remove() error {
	forgetKeyring(s.ring, s.account)
	return removeIfPresent(s.file)
}

func forgetKeyring(ring *ringGate, account string) {
	if err := ring.remove(keyringService, account); err != nil && !errors.Is(err, keyring.ErrNotFound) {
		slog.Debug("vault keyring entry not removed", "err", err)
	}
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
