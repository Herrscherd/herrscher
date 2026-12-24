package skilllibrary

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"

	"github.com/Herrscherd/herrscher/core/skills"
	"github.com/Herrscherd/herrscher/internal/atomicfile"
)

const (
	skillMarkdown = "SKILL.md"
	versionsDir   = "versions"
	contentDir    = "content"
	scratchPrefix = ".staging-"
	ownerExecBit  = 0o100
	execFileMode  = fs.FileMode(0o700)
)

type inspection struct {
	files   []string
	digest  string
	notices []skills.Finding
}

func versionPath(name string, number int) string {
	return path.Join(name, versionsDir, strconv.Itoa(number))
}

func writeVersion(ctx context.Context, root *os.Root, name string, number int, src fs.FS, accept func(inspection) error) (inspection, error) {
	return writeContent(ctx, root, path.Join(name, versionsDir), versionPath(name, number), src, name, accept)
}

func writeContent(ctx context.Context, root *os.Root, parent, final string, src fs.FS, name string, accept func(inspection) error) (inspection, error) {
	scratch, cleanup, err := atomicfile.MakeScratchInContext(ctx, root, parent, scratchPrefix)
	if err != nil {
		return inspection{}, err
	}
	defer cleanup()
	dir := path.Join(parent, filepath.Base(scratch))
	ins, err := stageVersionDir(root, dir, name, src, accept)
	if err != nil {
		return inspection{}, err
	}
	if err := root.MkdirAll(path.Dir(final), dirMode); err != nil {
		return inspection{}, err
	}
	if err := root.RemoveAll(final); err != nil {
		return inspection{}, err
	}
	if err := root.Rename(path.Join(dir, contentDir), final); err != nil {
		return inspection{}, err
	}
	return ins, nil
}

func stageVersionDir(root *os.Root, dir, name string, src fs.FS, accept func(inspection) error) (inspection, error) {
	staged := path.Join(dir, contentDir)
	if err := root.Mkdir(staged, dirMode); err != nil {
		return inspection{}, err
	}
	ins, err := copyVersionFiles(root, staged, name, src)
	if err != nil {
		return inspection{}, err
	}
	if err := accept(ins); err != nil {
		return inspection{}, err
	}
	return ins, nil
}

func copyVersionFiles(root *os.Root, staged, name string, src fs.FS) (inspection, error) {
	dst, err := root.OpenRoot(staged)
	if err != nil {
		return inspection{}, err
	}
	ins, err := copyFiles(dst, src)
	if err == nil {
		ins, err = checkVersion(dst, name, ins)
	}
	return ins, errors.Join(err, dst.Close())
}

func checkVersion(dst *os.Root, name string, ins inspection) (inspection, error) {
	report := skills.Check(dst.FS(), name)
	if err := report.Err(); err != nil {
		return inspection{}, err
	}
	ins.notices = report.Findings()
	return ins, nil
}

func copyFiles(dst *os.Root, src fs.FS) (inspection, error) {
	var ins inspection
	var total int64
	err := fs.WalkDir(src, ".", func(name string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil || entry.IsDir() {
			return walkErr
		}
		if err := checkRegular(name, entry); err != nil {
			return err
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		ins.files = append(ins.files, name)
		if len(ins.files) > skills.MaxSkillFiles {
			return &LimitError{Measure: "the number of files", Limit: skills.MaxSkillFiles}
		}
		size, err := copyOneFile(dst, src, name, storedMode(info.Mode()), skills.MaxSkillBytes-total)
		total += size
		return err
	})
	if err != nil {
		return inspection{}, err
	}
	if !slices.Contains(ins.files, skillMarkdown) {
		return inspection{}, ErrNoSkillFile
	}
	digest, err := skills.TreeDigest(dst.FS(), ".")
	if err != nil {
		return inspection{}, err
	}
	ins.digest = digest
	return ins, nil
}

func checkRegular(name string, entry fs.DirEntry) error {
	if entry.Type()&fs.ModeSymlink != 0 {
		return fmt.Errorf("%s: %w", name, ErrSymlink)
	}
	if !entry.Type().IsRegular() {
		return fmt.Errorf("%s: %w", name, ErrNotRegular)
	}
	return nil
}

func storedMode(mode fs.FileMode) fs.FileMode {
	if mode&ownerExecBit != 0 {
		return execFileMode
	}
	return fileMode
}

func copyOneFile(dst *os.Root, src fs.FS, name string, mode fs.FileMode, room int64) (int64, error) {
	payload, err := readBounded(src, name, min(skills.MaxSkillFileBytes, room))
	if err != nil {
		return 0, err
	}
	size := int64(len(payload))
	if size > skills.MaxSkillFileBytes {
		return 0, &LimitError{Measure: "the size of one file", Limit: skills.MaxSkillFileBytes}
	}
	if size > room {
		return 0, &LimitError{Measure: "the total size", Limit: skills.MaxSkillBytes}
	}
	return size, writeNewFile(dst, name, payload, mode)
}

func readBounded(src fs.FS, name string, limit int64) ([]byte, error) {
	file, err := src.Open(name)
	if err != nil {
		return nil, err
	}
	payload, readErr := io.ReadAll(io.LimitReader(file, limit+1))
	return payload, errors.Join(readErr, file.Close())
}

func writeNewFile(dst *os.Root, name string, payload []byte, mode fs.FileMode) error {
	if err := dst.MkdirAll(path.Dir(name), dirMode); err != nil {
		return err
	}
	file, err := dst.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	if _, err := file.Write(payload); err != nil {
		return errors.Join(err, file.Close())
	}
	return errors.Join(file.Sync(), file.Close())
}

func openVersion(root *os.Root, name string, number int) (*os.Root, error) {
	dir, err := root.OpenRoot(versionPath(name, number))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, missingVersion(name, number)
	}
	return dir, err
}

func missingVersion(name string, number int) error {
	return &CorruptError{Skill: name, Err: fmt.Errorf("version %d: %w", number, ErrMissingVersion)}
}

// Content is the read-only file tree of one version, valid until Close is called.
type Content struct {
	root *os.Root
}

// FS returns the read-only file tree of the version.
func (c *Content) FS() fs.FS {
	return c.root.FS()
}

// Close releases the version's directory handle.
func (c *Content) Close() error {
	return c.root.Close()
}
