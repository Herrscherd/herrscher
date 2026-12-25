package skilllibrary

import (
	"bytes"
	"io"
	"io/fs"
	"time"
)

const (
	bodyDirMode  fs.FileMode = 0o555
	bodyFileMode fs.FileMode = 0o600
)

type bodyFS []byte

// Body returns the content of a skill made of its SKILL.md alone, whose text is body.
func Body(body string) fs.FS {
	return bodyFS(body)
}

func (b bodyFS) Open(name string) (fs.File, error) {
	switch name {
	case ".":
		return bodyDir{info: bodyInfo{name: ".", dir: true}}, nil
	case MarkdownFile:
		return bodyFile{Reader: bytes.NewReader(b), info: bodyInfo{name: MarkdownFile, size: int64(len(b))}}, nil
	}
	return nil, fs.ErrNotExist
}

func (b bodyFS) ReadDir(name string) ([]fs.DirEntry, error) {
	if name != "." {
		return nil, fs.ErrNotExist
	}
	return []fs.DirEntry{bodyInfo{name: MarkdownFile, size: int64(len(b))}}, nil
}

type bodyInfo struct {
	name string
	size int64
	dir  bool
}

func (i bodyInfo) Name() string { return i.name }

func (i bodyInfo) Size() int64 { return i.size }

func (i bodyInfo) Mode() fs.FileMode {
	if i.dir {
		return fs.ModeDir | bodyDirMode
	}
	return bodyFileMode
}

func (i bodyInfo) ModTime() time.Time { return time.Time{} }

func (i bodyInfo) IsDir() bool { return i.dir }

func (i bodyInfo) Sys() any { return nil }

func (i bodyInfo) Type() fs.FileMode { return i.Mode().Type() }

func (i bodyInfo) Info() (fs.FileInfo, error) { return i, nil }

type bodyFile struct {
	*bytes.Reader

	info bodyInfo
}

func (f bodyFile) Stat() (fs.FileInfo, error) { return f.info, nil }

func (bodyFile) Close() error { return nil }

type bodyDir struct {
	info bodyInfo
}

func (d bodyDir) Stat() (fs.FileInfo, error) { return d.info, nil }

func (bodyDir) Read([]byte) (int, error) { return 0, io.EOF }

func (bodyDir) Close() error { return nil }
