package vault

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/zalando/go-keyring"

	"github.com/Herrscherd/herrscher/internal/atomicfile"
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

var osGate = newRingGate(osKeyring{}, keyringWait)

func newRingGate(backend secretRing, wait time.Duration) *ringGate {
	return &ringGate{backend: backend, wait: wait, slot: make(chan struct{}, 1)}
}

func osRing() *ringGate {
	return osGate
}

type ringGate struct {
	backend  secretRing
	wait     time.Duration
	slotOnce sync.Once
	slot     chan struct{}
	mu       sync.Mutex
	busy     bool
}

func (gate *ringGate) acquire(ctx context.Context) error {
	gate.slotOnce.Do(func() {
		if gate.slot == nil {
			gate.slot = make(chan struct{}, 1)
		}
	})
	select {
	case gate.slot <- struct{}{}:
		return nil
	default:
	}
	timer := time.NewTimer(gate.wait)
	defer timer.Stop()
	select {
	case gate.slot <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return ErrKeyringTimeout
	}
}

func (gate *ringGate) release() {
	<-gate.slot
}

func (gate *ringGate) get(ctx context.Context, account string) (string, error) {
	if err := gate.acquire(ctx); err != nil {
		return "", err
	}
	defer gate.release()
	return bounded(ctx, gate, func() (string, error) {
		return gate.backend.Get(keyringService, account)
	})
}

func (gate *ringGate) set(ctx context.Context, account, secret string) error {
	if err := gate.acquire(ctx); err != nil {
		return err
	}
	defer gate.release()
	_, err := bounded(ctx, gate, func() (struct{}, error) {
		return struct{}{}, gate.backend.Set(keyringService, account, secret)
	})
	return err
}

func (gate *ringGate) remove(ctx context.Context, account string) error {
	if err := gate.acquire(ctx); err != nil {
		return err
	}
	defer gate.release()
	_, err := bounded(ctx, gate, func() (struct{}, error) {
		return struct{}{}, gate.backend.Delete(keyringService, account)
	})
	return err
}

func (gate *ringGate) claim() bool {
	gate.mu.Lock()
	defer gate.mu.Unlock()
	if gate.busy {
		return false
	}
	gate.busy = true
	return true
}

func (gate *ringGate) free() {
	gate.mu.Lock()
	defer gate.mu.Unlock()
	gate.busy = false
}

func bounded[Reply any](ctx context.Context, gate *ringGate, call func() (Reply, error)) (Reply, error) {
	var zero Reply
	if !gate.claim() {
		return zero, ErrKeyringTimeout
	}
	type outcome struct {
		value Reply
		err   error
	}
	answered := make(chan outcome, 1)
	go func() {
		value, err := call()
		gate.free()
		answered <- outcome{value: value, err: err}
	}()
	timer := time.NewTimer(gate.wait)
	defer timer.Stop()
	select {
	case result := <-answered:
		return result.value, result.err
	case <-timer.C:
		return zero, ErrKeyringTimeout
	case <-endsWhileWaiting(ctx):
		select {
		case result := <-answered:
			return result.value, result.err
		default:
			return zero, ctx.Err()
		}
	}
}

func endsWhileWaiting(ctx context.Context) <-chan struct{} {
	if ctx.Err() != nil {
		return nil
	}
	return ctx.Done()
}

type keyStore struct {
	root    *os.Root
	dir     string
	account string
	ring    *ringGate
}

func newKeyStore(root *os.Root, ring *ringGate) (keyStore, error) {
	abs, err := filepath.Abs(root.Name())
	if err != nil {
		return keyStore{}, fmt.Errorf("resolve vault directory: %w", err)
	}
	resolved, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return keyStore{}, fmt.Errorf("resolve vault directory: %w", err)
	}
	sum := sha256.Sum256([]byte(resolved))
	return keyStore{
		root:    root,
		dir:     resolved,
		account: accountPrefix + hex.EncodeToString(sum[:accountBytes]),
		ring:    ring,
	}, nil
}

func (s keyStore) current() keySlot {
	return keySlot{ring: s.ring, account: s.account, root: s.root, name: keyFileName, file: filepath.Join(s.dir, keyFileName)}
}

func (s keyStore) pending() keySlot {
	return keySlot{ring: s.ring, account: s.account + stagedSuffix, root: s.root, name: keyStaging, file: filepath.Join(s.dir, keyStaging)}
}

type keySlot struct {
	ring    *ringGate
	account string
	root    *os.Root
	name    string
	file    string
}

type keyCandidate struct {
	key    []byte
	home   KeyHome
	staged bool
}

type keySlotReading struct {
	found []keyCandidate
	fault error
}

func (s keySlot) candidates(ctx context.Context) (keySlotReading, error) {
	var found []keyCandidate
	ringErr := s.readKeyring(ctx, &found)
	fault := fallbackReason(ringErr)
	fileKey, fileErr := readKey(s.root, s.name)
	if fileErr == nil {
		found = append(found, keyCandidate{key: fileKey, home: KeyHome{Path: s.file, Fallback: fault}})
	}
	reading := keySlotReading{found: found, fault: fault}
	if len(found) > 0 {
		return reading, nil
	}
	if !errors.Is(fileErr, ErrKeyAbsent) {
		return reading, fileErr
	}
	return reading, absentKey(s, ringErr)
}

func (s keySlot) staged(ctx context.Context) (keySlotReading, error) {
	var found []keyCandidate
	ringErr := s.readKeyring(ctx, &found)
	if errors.Is(ringErr, ErrKeyEncoding) || errors.Is(ringErr, ErrKeyLength) {
		return keySlotReading{}, ringErr
	}
	fileKey, fileErr := readKey(s.root, s.name)
	switch {
	case fileErr == nil:
		found = append(found, keyCandidate{key: fileKey, home: KeyHome{Path: s.file}})
	case !errors.Is(fileErr, ErrKeyAbsent):
		return keySlotReading{}, fileErr
	}
	for index := range found {
		found[index].staged = true
	}
	return keySlotReading{found: found, fault: fallbackReason(ringErr)}, nil
}

func (s keySlot) readKeyring(ctx context.Context, found *[]keyCandidate) error {
	encoded, err := s.ring.get(ctx, s.account)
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

func (s keySlot) store(ctx context.Context, key []byte) (KeyHome, error) {
	setErr := s.ring.set(ctx, s.account, base64.StdEncoding.EncodeToString(key))
	if setErr == nil {
		if err := removeIfPresent(s.root, s.name); err != nil {
			return KeyHome{}, err
		}
		return KeyHome{Keyring: true, Account: s.account}, nil
	}
	forgetKeyring(ctx, s.ring, s.account)
	if err := atomicfile.WriteIn(s.root, s.name, key, fileMode); err != nil {
		return KeyHome{}, fmt.Errorf("write vault key file: %w", err)
	}
	return KeyHome{Path: s.file, Fallback: setErr}, nil
}

func (s keySlot) remove(ctx context.Context) error {
	forgetKeyring(ctx, s.ring, s.account)
	return removeIfPresent(s.root, s.name)
}

func forgetKeyring(ctx context.Context, ring *ringGate, account string) {
	if err := ring.remove(ctx, account); err != nil && !errors.Is(err, keyring.ErrNotFound) {
		slog.Debug("vault keyring entry not removed", "err", err)
	}
}

func removeIfPresent(root *os.Root, name string) error {
	if err := root.Remove(name); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("remove vault key file: %w", err)
	}
	return nil
}

func decodeKey(encoded string) ([]byte, error) {
	key, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil, fmt.Errorf("vault key in system keyring: %w", ErrKeyEncoding)
	}
	if len(key) != keyBytes {
		return nil, fmt.Errorf("vault key in system keyring: %w", ErrKeyLength)
	}
	return key, nil
}
