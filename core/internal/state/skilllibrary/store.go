package skilllibrary

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"

	"github.com/Herrscherd/herrscher/internal/atomicfile"
	"github.com/Herrscherd/herrscher/internal/filelock"
)

const (
	recordFile = "skill.json"
	lockFile   = ".library.lock"
	dirMode    = os.FileMode(0o700)
	fileMode   = os.FileMode(0o600)
)

func withRoot(dir string, use func(root *os.Root) error) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	return errors.Join(use(root), root.Close())
}

func (l *Library) mutate(ctx context.Context, change func(root *os.Root) error) error {
	if err := os.MkdirAll(l.dir, dirMode); err != nil {
		return err
	}
	return withRoot(l.dir, func(root *os.Root) error {
		release, err := filelock.AcquireIn(ctx, root, lockFile)
		if err != nil {
			return fmt.Errorf("lock the skill library: %w", err)
		}
		defer release()
		return change(root)
	})
}

func loadRecord(root *os.Root, name string) (record, error) {
	info, err := root.Lstat(name)
	if errors.Is(err, fs.ErrNotExist) {
		return record{}, fmt.Errorf("%s: %w", name, ErrUnknownSkill)
	}
	if err != nil {
		return record{}, &CorruptError{Skill: name, Err: err}
	}
	if info.Mode()&fs.ModeSymlink != 0 {
		return record{}, &CorruptError{Skill: name, Err: ErrSymlink}
	}
	payload, err := root.ReadFile(path.Join(name, recordFile))
	if errors.Is(err, fs.ErrNotExist) {
		return record{}, fmt.Errorf("%s: %w", name, ErrUnknownSkill)
	}
	if err != nil {
		return record{}, &CorruptError{Skill: name, Err: err}
	}
	var rec record
	if err := json.Unmarshal(payload, &rec); err != nil {
		return record{}, &CorruptError{Skill: name, Err: err}
	}
	if err := rec.check(name); err != nil {
		return record{}, &CorruptError{Skill: name, Err: err}
	}
	return rec, nil
}

func writeRecord(root *os.Root, rec record) error {
	payload, err := json.MarshalIndent(rec, "", "  ")
	if err != nil {
		return err
	}
	return atomicfile.WriteIn(root, path.Join(rec.Name, recordFile), append(payload, '\n'), fileMode)
}
