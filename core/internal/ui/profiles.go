package ui

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sync"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/localized"
	"github.com/Herrscherd/herrscher/internal/atomicfile"
)

const (
	profileMaxBytes = 256 << 10
	fileMode        = 0o600
	dirMode         = 0o700
	fileSuffix      = ".json"
)

// What a profile is refused for.
var (
	ErrProfileTooLarge = localized.NewSentinel(clitext.HostFaultUIProfileTooLarge, "the interface profile is larger than 256 KiB")
	ErrProfileNotJSON  = localized.NewSentinel(clitext.HostFaultUIProfileNotJSON, "the interface profile is not a JSON value")
	ErrProfileNoPerson = localized.NewSentinel(clitext.HostFaultUIProfileNoPerson, "this caller is linked to no person, so it has no interface profile: link it with `person link`")
	ErrProfileStale    = localized.NewSentinel(clitext.HostFaultUIProfileRevisionStale, "the interface profile changed since it was read: read it again, merge your changes, then retry")
)

// PersonOf names the person who calls, and is empty for a caller linked to no person.
type PersonOf func(ctx context.Context) string

// Profiles keeps the interface profile of each person: one JSON value the app reads and writes, that the daemon never interprets.
type Profiles struct {
	dir    string
	person PersonOf
	mu     sync.Mutex
}

// NewProfiles returns the profiles kept in dir, once cleared of what an interrupted write left there.
func NewProfiles(dir string, person PersonOf) *Profiles {
	obs.LogCleanup(atomicfile.SweepDir(dir, fileSuffix))
	return &Profiles{dir: dir, person: person}
}

// Get returns the profile of the caller, nil when it has none.
func (p *Profiles) Get(ctx context.Context) (Content, error) {
	path, err := p.pathOf(ctx)
	if err != nil {
		return nil, err
	}
	return readProfile(path)
}

// Set replaces the profile of the caller, unless it changed since the expected revision.
func (p *Profiles) Set(ctx context.Context, profile Content, expected Expected) error {
	switch {
	case len(profile) > profileMaxBytes:
		return ErrProfileTooLarge
	case !json.Valid(profile):
		return ErrProfileNotJSON
	}
	path, err := p.pathOf(ctx)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(p.dir, dirMode); err != nil {
		return err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if err := checkProfile(path, expected); err != nil {
		return err
	}
	return atomicfile.Write(path, profile, fileMode)
}

// Reset forgets the profile of the caller, unless it changed since the expected revision. Forgetting a profile that does not exist succeeds.
func (p *Profiles) Reset(ctx context.Context, expected Expected) error {
	path, err := p.pathOf(ctx)
	if err != nil {
		return err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if err := checkProfile(path, expected); err != nil {
		return err
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

func (p *Profiles) pathOf(ctx context.Context) (string, error) {
	person := p.person(ctx)
	if person == "" {
		return "", ErrProfileNoPerson
	}
	return filepath.Join(p.dir, hex.EncodeToString([]byte(person))+fileSuffix), nil
}

func checkProfile(path string, expected Expected) error {
	if !expected.Given {
		return nil
	}
	current, err := readProfile(path)
	if err != nil {
		return err
	}
	if expected.refuses(current) {
		return ErrProfileStale
	}
	return nil
}

func readProfile(path string) (Content, error) {
	raw, err := os.ReadFile(filepath.Clean(path))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return raw, err
}
