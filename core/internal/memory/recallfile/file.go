// Package recallfile keeps the recall counts of the memories in a file that several processes share.
package recallfile

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/memory"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/internal/atomicfile"
	"github.com/Herrscherd/herrscher/internal/filelock"
)

const (
	fileName = "memory-recalls.json"
	fileMode = 0o600
)

// File is the ledger of the memory recalls. The zero File keeps nothing.
type File struct {
	path string
}

type storedTally struct {
	Recalls int       `json:"recalls"`
	Last    time.Time `json:"last,omitzero"`
}

type storedTurn struct {
	ID string    `json:"id"`
	At time.Time `json:"at"`
}

type stored struct {
	Counted   bool                   `json:"counted,omitempty"`
	Memories  map[string]storedTally `json:"memories"`
	Forgotten map[string]time.Time   `json:"forgotten,omitempty"`
	Turns     []storedTurn           `json:"turns,omitempty"`
	Used      *int                   `json:"usedTokens,omitempty"`
}

// Beside returns the ledger that lies next to the state file at statePath, and the zero File without one.
func Beside(statePath string) File {
	if statePath == "" {
		return File{}
	}
	return File{path: filepath.Join(filepath.Dir(statePath), fileName)}
}

// Path is where the ledger lies.
func (f File) Path() string { return f.path }

// Read returns the counts of the file, none when it does not exist.
func (f File) Read() (memory.Counts, error) {
	if f.path == "" {
		return memory.Counts{}, nil
	}
	raw, err := os.ReadFile(filepath.Clean(f.path))
	if errors.Is(err, fs.ErrNotExist) {
		return memory.Counts{}, nil
	}
	if err != nil {
		return memory.Counts{}, err
	}
	var kept stored
	if err := json.Unmarshal(raw, &kept); err != nil {
		return memory.Counts{}, err
	}
	return kept.counts(), nil
}

// Change applies edit to the counts of the file under its lock and writes the result. An unreadable file is left as it is.
func (f File) Change(ctx context.Context, edit func(*memory.Counts)) error {
	if f.path == "" {
		return nil
	}
	release, err := f.lock(ctx)
	if err != nil {
		return err
	}
	defer release()
	counts, err := f.Read()
	if err != nil {
		return err
	}
	edit(&counts)
	raw, err := json.Marshal(storedOf(counts))
	if err != nil {
		return err
	}
	return atomicfile.Write(f.path, raw, fileMode)
}

func (f File) lock(ctx context.Context) (func(), error) {
	return lockBeside(ctx, f.path)
}

func lockBeside(ctx context.Context, path string) (func(), error) {
	dir, base := filepath.Split(path)
	root, err := os.OpenRoot(filepath.Clean(dir))
	if err != nil {
		return nil, err
	}
	release, err := filelock.AcquireIn(ctx, root, "."+base+".lock")
	if err != nil {
		return nil, errors.Join(err, root.Close())
	}
	return func() {
		release()
		obs.LogCleanup(root.Close())
	}, nil
}

func (s *stored) counts() memory.Counts {
	counts := memory.Counts{Counted: s.Counted, Forgotten: s.Forgotten, Memories: make(map[string]memory.Tally, len(s.Memories)), Used: s.Used}
	for key, tally := range s.Memories {
		counts.Memories[key] = memory.Tally(tally)
	}
	for _, turn := range s.Turns {
		counts.Turns = append(counts.Turns, memory.CountedTurn(turn))
	}
	return counts
}

func storedOf(counts memory.Counts) stored {
	kept := stored{Counted: counts.Counted, Forgotten: counts.Forgotten, Memories: make(map[string]storedTally, len(counts.Memories)), Used: counts.Used}
	for key, tally := range counts.Memories {
		kept.Memories[key] = storedTally{Recalls: tally.Recalls, Last: tally.Last.UTC().Truncate(time.Second)}
	}
	for _, turn := range counts.Turns {
		kept.Turns = append(kept.Turns, storedTurn{ID: turn.ID, At: turn.At.UTC().Truncate(time.Second)})
	}
	return kept
}
