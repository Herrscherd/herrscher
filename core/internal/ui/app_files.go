package ui

import (
	"bytes"
	"io"
	"io/fs"
	"slices"
	"time"
)

const (
	readOnlyDirMode  = fs.FileMode(0o555)
	readOnlyFileMode = fs.FileMode(0o444)
)

type appFiles map[string][]byte

func (files appFiles) Open(name string) (fs.File, error) {
	if name == "." {
		return &appDir{entries: files.entries(), info: appFileInfo{name: ".", dir: true}}, nil
	}
	data, found := files[name]
	if !found {
		return nil, fs.ErrNotExist
	}
	return &appFile{Reader: bytes.NewReader(data), info: appFileInfo{name: name, size: int64(len(data))}}, nil
}

func (files appFiles) entries() []fs.DirEntry {
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	slices.Sort(names)
	entries := make([]fs.DirEntry, 0, len(names))
	for _, name := range names {
		entries = append(entries, fs.FileInfoToDirEntry(appFileInfo{name: name, size: int64(len(files[name]))}))
	}
	return entries
}

type appFileInfo struct {
	name string
	size int64
	dir  bool
}

func (i appFileInfo) Name() string { return i.name }

func (i appFileInfo) Size() int64 { return i.size }

func (i appFileInfo) Mode() fs.FileMode {
	if i.dir {
		return fs.ModeDir | readOnlyDirMode
	}
	return readOnlyFileMode
}

func (i appFileInfo) ModTime() time.Time { return time.Time{} }

func (i appFileInfo) IsDir() bool { return i.dir }

func (i appFileInfo) Sys() any { return nil }

type appFile struct {
	*bytes.Reader

	info appFileInfo
}

func (f *appFile) Stat() (fs.FileInfo, error) { return f.info, nil }

func (f *appFile) Close() error { return nil }

type appDir struct {
	entries []fs.DirEntry
	info    appFileInfo
}

func (d *appDir) Stat() (fs.FileInfo, error) { return d.info, nil }

func (d *appDir) Read([]byte) (int, error) { return 0, fs.ErrInvalid }

func (d *appDir) Close() error { return nil }

func (d *appDir) ReadDir(count int) ([]fs.DirEntry, error) {
	if count > 0 && len(d.entries) == 0 {
		return nil, io.EOF
	}
	if count <= 0 || count > len(d.entries) {
		count = len(d.entries)
	}
	batch := d.entries[:count]
	d.entries = d.entries[count:]
	return batch, nil
}
