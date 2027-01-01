package agent

import (
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"github.com/Herrscherd/herrscher/internal/atomicfile"
)

// DuoMoment is when the default reviewer reads the work of a session: before its pull request is opened, or only when asked.
type DuoMoment uint8

const (
	// DuoRequest leaves the reviewer to be asked for, nothing runs on its own. It is the moment when no setting exists.
	DuoRequest DuoMoment = iota
	// DuoPullRequest has the default reviewer read the work of a session before the session opens its pull request.
	DuoPullRequest
	// DuoTurn has the default reviewer read the head of a session at the end of each turn the session completes.
	DuoTurn
)

// ErrDuoMoment is returned when a word is not one of DuoMomentWords.
var ErrDuoMoment = errors.New("unknown duo moment")

const (
	duoWordRequest     = "request"
	duoWordPullRequest = "pr"
	duoWordTurn        = "turn"
)

// DuoMomentWords returns the words a duo moment is written and read with, in the order they are listed to an operator.
func DuoMomentWords() []string {
	return []string{duoWordTurn, duoWordPullRequest, duoWordRequest}
}

// Duo is the duo setting of the host: its moment and the default reviewer it runs with, which is empty when none is set.
type Duo struct {
	Moment   DuoMoment
	Reviewer string
}

// String returns the word of the moment.
func (m DuoMoment) String() string {
	if m == DuoTurn {
		return duoWordTurn
	}
	if m == DuoPullRequest {
		return duoWordPullRequest
	}
	return duoWordRequest
}

// ParseDuoMoment reads the word of a duo moment, refusing any word that is not one of DuoMomentWords.
func ParseDuoMoment(text string) (DuoMoment, error) {
	word := strings.TrimSpace(text)
	if word == duoWordRequest {
		return DuoRequest, nil
	}
	if word == duoWordPullRequest {
		return DuoPullRequest, nil
	}
	if word == duoWordTurn {
		return DuoTurn, nil
	}
	return 0, fmt.Errorf("%w: %q", ErrDuoMoment, text)
}

// ReadDuo returns the duo setting as it stands: the moment, and the default reviewer when it still names an agent.
func ReadDuo(store *Store, log *slog.Logger) Duo {
	moment, err := store.Duo()
	if err != nil {
		log.Warn("duo ignored, its file cannot be read", "err", err)
		moment = DuoRequest
	}
	return Duo{Moment: moment, Reviewer: namedInUse(store.DefaultReviewer, store.Get, log, "default reviewer")}
}

// Duo returns the duo moment of the host, DuoRequest when none is set.
func (s *Store) Duo() (DuoMoment, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	buf, err := os.ReadFile(filepath.Clean(filepath.Join(s.root, duoFile)))
	if errors.Is(err, fs.ErrNotExist) {
		return DuoRequest, nil
	}
	if err != nil {
		return DuoRequest, err
	}
	return ParseDuoMoment(string(buf))
}

// SetDuo writes the duo moment of the host.
func (s *Store) SetDuo(moment DuoMoment) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if moment == DuoRequest {
		if err := os.Remove(filepath.Join(s.root, duoFile)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	}
	return atomicfile.Write(filepath.Join(s.root, duoFile), []byte(moment.String()), fileMode)
}
