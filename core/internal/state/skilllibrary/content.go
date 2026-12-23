package skilllibrary

import (
	"errors"
	"fmt"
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
	maxFiles      = 200
	maxFileBytes  = 256 << 10
	maxTotalBytes = 4 << 20
	skillMarkdown = "SKILL.md"
	versionsDir   = "versions"
	contentDir    = "content"
	scratchPrefix = ".staging-"
)

type inspection struct {
	files  []string
	digest string
}

func inspect(content fs.FS) (inspection, error) {
	var files []string
	var total int64
	err := fs.WalkDir(content, ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		if entry.Type()&fs.ModeSymlink != 0 {
			return fmt.Errorf("%s: %w", name, ErrSymlink)
		}
		if !entry.Type().IsRegular() {
			return fmt.Errorf("%s: %w", name, ErrNotRegular)
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if info.Size() > maxFileBytes {
			return &LimitError{Measure: "the size of one file", Limit: maxFileBytes}
		}
		total += info.Size()
		if total > maxTotalBytes {
			return &LimitError{Measure: "the total size", Limit: maxTotalBytes}
		}
		files = append(files, name)
		if len(files) > maxFiles {
			return &LimitError{Measure: "the number of files", Limit: maxFiles}
		}
		return nil
	})
	if err != nil {
		return inspection{}, err
	}
	if !slices.Contains(files, skillMarkdown) {
		return inspection{}, ErrNoSkillFile
	}
	digest, err := skills.TreeDigest(content, ".")
	if err != nil {
		return inspection{}, err
	}
	return inspection{files: files, digest: digest}, nil
}

func versionPath(name string, number int) string {
	return path.Join(name, versionsDir, strconv.Itoa(number))
}

func writeVersion(root *os.Root, name string, number int, content fs.FS, ins inspection) error {
	stage := path.Join(name, versionsDir)
	scratch, cleanup, err := atomicfile.MakeScratchIn(root, stage, scratchPrefix)
	if err != nil {
		return err
	}
	defer cleanup()
	scratchName := path.Join(stage, filepath.Base(scratch))
	staging, err := root.OpenRoot(scratchName)
	if err != nil {
		return err
	}
	err = errors.Join(copyFiles(staging, content, ins.files), staging.Close())
	if err != nil {
		return err
	}
	if err := root.RemoveAll(versionPath(name, number)); err != nil {
		return err
	}
	return root.Rename(path.Join(scratchName, contentDir), versionPath(name, number))
}

func copyFiles(dst *os.Root, content fs.FS, files []string) error {
	for _, rel := range files {
		payload, err := fs.ReadFile(content, rel)
		if err != nil {
			return err
		}
		if len(payload) > maxFileBytes {
			return &LimitError{Measure: "the size of one file", Limit: maxFileBytes}
		}
		target := path.Join(contentDir, rel)
		if err := dst.MkdirAll(path.Dir(target), dirMode); err != nil {
			return err
		}
		if err := writeFileIn(dst, target, payload, fileMode); err != nil {
			return err
		}
	}
	return nil
}

func copyVersion(root *os.Root, name string, from, number int) (inspection, error) {
	source, err := root.OpenRoot(versionPath(name, from))
	if err != nil {
		return inspection{}, err
	}
	ins, err := inspect(source.FS())
	if err != nil {
		return inspection{}, errors.Join(err, source.Close())
	}
	if err := writeVersion(root, name, number, source.FS(), ins); err != nil {
		return inspection{}, errors.Join(err, source.Close())
	}
	return ins, source.Close()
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
