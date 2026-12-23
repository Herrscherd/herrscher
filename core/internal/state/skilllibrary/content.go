package skilllibrary

import (
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"slices"
	"strconv"

	"github.com/Herrscherd/herrscher/core/skills"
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
		if err != nil || entry.IsDir() {
			return err
		}
		size, err := regularFileSize(name, entry)
		if err != nil {
			return err
		}
		total += size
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

func regularFileSize(name string, entry fs.DirEntry) (int64, error) {
	if entry.Type()&fs.ModeSymlink != 0 {
		return 0, fmt.Errorf("%s: %w", name, ErrSymlink)
	}
	if !entry.Type().IsRegular() {
		return 0, fmt.Errorf("%s: %w", name, ErrNotRegular)
	}
	info, err := entry.Info()
	if err != nil {
		return 0, err
	}
	if info.Size() > maxFileBytes {
		return 0, &LimitError{Measure: "the size of one file", Limit: maxFileBytes}
	}
	return info.Size(), nil
}

func versionPath(name string, number int) string {
	return path.Join(name, versionsDir, strconv.Itoa(number))
}

func writeVersion(root *os.Root, name string, number int, content fs.FS, ins inspection) error {
	scratch, err := makeStaging(root, path.Join(name, versionsDir))
	if err != nil {
		return err
	}
	return errors.Join(stageVersion(root, scratch, name, number, content, ins), root.RemoveAll(scratch))
}

func stageVersion(root *os.Root, scratch, name string, number int, content fs.FS, ins inspection) error {
	staging, err := root.OpenRoot(scratch)
	if err != nil {
		return err
	}
	if err := errors.Join(copyFiles(staging, content, ins.files), staging.Close()); err != nil {
		return err
	}
	if err := root.RemoveAll(versionPath(name, number)); err != nil {
		return err
	}
	return root.Rename(path.Join(scratch, contentDir), versionPath(name, number))
}

func makeStaging(root *os.Root, stage string) (string, error) {
	if err := root.MkdirAll(stage, dirMode); err != nil {
		return "", err
	}
	scratch := path.Join(stage, scratchPrefix+rand.Text())
	if err := root.Mkdir(scratch, dirMode); err != nil {
		return "", err
	}
	return scratch, nil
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
