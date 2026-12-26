package agent

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/internal/atomicfile"
)

const (
	createdAtFile   = "created-at"
	soulHistoryFile = "soul-history.json"
)

// MaxSoulVersions is how many versions of a persona an agent keeps, the oldest going first.
const MaxSoulVersions = 50

// SoulVersion is one persona an agent has had, and when it was written.
type SoulVersion struct {
	Soul      string    `json:"soul"`
	CreatedAt time.Time `json:"createdAt"`
}

// SharedSoul is the text every agent receives in each session, with the number of agents that receive it.
type SharedSoul struct {
	Name   string
	Agents int
	Soul   string
}

// SharedSoulNameError reports a shared soul named other than the one file the store keeps.
type SharedSoulNameError struct {
	Name string
}

func (e *SharedSoulNameError) Error() string {
	return fmt.Sprintf("unknown shared soul %q", e.Name)
}

// SoulHistory returns the versions of the persona of an agent, the current one first.
func (s *Store) SoulHistory(name string) ([]SoulVersion, error) {
	if !validateName(name) {
		return nil, &InvalidNameError{Name: name}
	}
	home := filepath.Join(s.root, name)
	if info, err := os.Stat(home); err != nil || !info.IsDir() {
		return nil, &NotFoundError{Name: name}
	}
	versions, err := readSoulHistory(home)
	if err != nil {
		return nil, err
	}
	slices.Reverse(versions)
	return versions, nil
}

func readSoulHistory(home string) ([]SoulVersion, error) {
	buf, err := os.ReadFile(filepath.Clean(filepath.Join(home, soulHistoryFile)))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", soulHistoryFile, err)
	}
	var versions []SoulVersion
	if err := json.Unmarshal(buf, &versions); err != nil {
		return nil, fmt.Errorf("decode %s: %w", soulHistoryFile, err)
	}
	return versions, nil
}

func encodeSoulHistory(versions []SoulVersion) ([]byte, error) {
	buf, err := json.Marshal(versions)
	if err != nil {
		return nil, fmt.Errorf("encode %s: %w", soulHistoryFile, err)
	}
	return buf, nil
}

func appendSoulVersion(versions []SoulVersion, soul string, writtenAt time.Time) []SoulVersion {
	if len(versions) > 0 && versions[len(versions)-1].Soul == soul {
		return versions
	}
	appended := append(slices.Clone(versions), SoulVersion{Soul: soul, CreatedAt: writtenAt.UTC()})
	if excess := len(appended) - MaxSoulVersions; excess > 0 {
		return appended[excess:]
	}
	return appended
}

func recordSoul(home, soul string, writtenAt time.Time) error {
	versions, err := readSoulHistory(home)
	if err != nil {
		return err
	}
	updated := appendSoulVersion(versions, soul, writtenAt)
	if slices.Equal(updated, versions) {
		return nil
	}
	buf, err := encodeSoulHistory(updated)
	if err != nil {
		return err
	}
	return atomicfile.Write(filepath.Join(home, soulHistoryFile), buf, fileMode)
}

func readCreatedAt(home string) string {
	return readTrimmed(home, createdAtFile)
}

// SharedSoul returns the shared text every agent receives, found false when none is set.
func (s *Store) SharedSoul() (SharedSoul, bool, error) {
	buf, err := os.ReadFile(filepath.Clean(filepath.Join(s.root, userFile)))
	if errors.Is(err, fs.ErrNotExist) {
		return SharedSoul{}, false, nil
	}
	if err != nil {
		return SharedSoul{}, false, fmt.Errorf("read %s: %w", userFile, err)
	}
	names, err := s.names()
	if err != nil {
		return SharedSoul{}, false, err
	}
	return SharedSoul{Name: userFile, Agents: len(names), Soul: string(buf)}, true, nil
}

// SetSharedSoul writes the shared text every agent receives, rejecting a name other than the shared file and content over the store's user budget. An empty text removes it.
func (s *Store) SetSharedSoul(name, text string) error {
	if name != userFile {
		return &SharedSoulNameError{Name: name}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	path := filepath.Join(s.root, userFile)
	if text == "" {
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("clear %s: %w", userFile, err)
		}
		return nil
	}
	if err := contracts.EnforceBudget("user", text, s.userBudget); err != nil {
		return err
	}
	if err := os.MkdirAll(s.root, dirMode); err != nil {
		return fmt.Errorf("create agents root: %w", err)
	}
	return atomicfile.Write(path, []byte(text), fileMode)
}

// SoulFingerprint returns the fingerprint of a persona text, which is what a session keeps to know the soul it was given.
func SoulFingerprint(soul string) string {
	sum := sha256.Sum256([]byte(soul))
	return hex.EncodeToString(sum[:])
}

// SoulFingerprint returns the fingerprint of the persona this agent holds on disk now.
func (a Agent) SoulFingerprint() (string, error) {
	soul, err := readSoul(a.Home)
	if err != nil {
		return "", err
	}
	return SoulFingerprint(soul), nil
}

// SoulSession is a session kept on a soul that is no longer the one its agent holds: its name, and the title it shows.
type SoulSession struct {
	Name  string `json:"name"`
	Title string `json:"title"`
}
