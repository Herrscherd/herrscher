//go:build linux

package agent

import (
	"bytes"
	"encoding/binary"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
)

func stagedTemplateEntries() []string {
	return []string{
		".claude",
		".claude/CLAUDE.md",
		".claude/settings.json",
		".grok",
		".grok/hooks",
		".grok/hooks/herrscher-approve.json",
		".herrscher",
		".herrscher/mcp-footprint.json",
		".herrscher/tmp",
		"AGENTS.md",
	}
}

func stagedTemplateRootNames() []string {
	return []string{".claude", ".grok", ".herrscher", "AGENTS.md"}
}

type stagedEntry struct {
	dir  bool
	size int64
}

func TestStageAgentLeavesOnlyTheTemplateInAnEmptyStagingDirectory(t *testing.T) {
	a := profiledAgent(t, "")
	dst := t.TempDir()
	identityBefore := directoryIdentity(t, dst)
	rootEvents := watchRootEntries(t, dst)

	files, err := a.StageAgent(dst, t.TempDir(), "/bin/herrscher")
	if err != nil {
		t.Fatal(err)
	}

	for _, name := range rootEvents.drain(t) {
		if !slices.Contains(stagedTemplateRootNames(), name) {
			t.Fatalf("StageAgent touched %q at the root of the staging directory, a name the template never writes, even transiently", name)
		}
	}
	tree := snapshotTree(t, dst)
	if got := slices.Sorted(maps.Keys(tree)); !slices.Equal(got, stagedTemplateEntries()) {
		t.Fatalf("the staging directory holds %v after StageAgent, want exactly the template %v", got, stagedTemplateEntries())
	}
	for rel, entry := range tree {
		if !entry.dir && entry.size == 0 {
			t.Fatalf("the template file %s is empty", rel)
		}
	}
	if identityAfter := directoryIdentity(t, dst); identityAfter.ino != identityBefore.ino {
		t.Fatalf("the staging directory was replaced during StageAgent: inode %d became %d", identityBefore.ino, identityAfter.ino)
	}
	for _, rel := range providerRels() {
		if _, inMemory := files[rel]; !inMemory {
			t.Fatalf("StageAgent returned no in-memory content for %s", rel)
		}
		if _, onDisk := tree[rel]; onDisk {
			t.Fatalf("StageAgent wrote the provider file %s into the staging directory", rel)
		}
	}
}

type dirIdentity struct {
	ino   uint64
	mtime int64
}

func directoryIdentity(t *testing.T, dir string) dirIdentity {
	t.Helper()
	info, err := os.Lstat(dir)
	if err != nil {
		t.Fatal(err)
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		t.Fatal("the platform does not report inode numbers")
	}
	return dirIdentity{ino: stat.Ino, mtime: info.ModTime().UnixNano()}
}

func snapshotTree(t *testing.T, root string) map[string]stagedEntry {
	t.Helper()
	tree := make(map[string]stagedEntry)
	err := filepath.WalkDir(root, func(path string, _ fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if path == root {
			return nil
		}
		info, err := os.Lstat(path)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		tree[filepath.ToSlash(rel)] = stagedEntry{dir: info.IsDir(), size: info.Size()}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return tree
}

type rootWatch struct {
	fd int
}

func watchRootEntries(t *testing.T, dir string) rootWatch {
	t.Helper()
	fd, err := syscall.InotifyInit1(syscall.IN_CLOEXEC | syscall.IN_NONBLOCK)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := syscall.Close(fd); err != nil {
			t.Errorf("close inotify descriptor: %v", err)
		}
	})
	const mask = syscall.IN_CREATE | syscall.IN_DELETE | syscall.IN_MOVED_FROM | syscall.IN_MOVED_TO | syscall.IN_CLOSE_WRITE | syscall.IN_MODIFY | syscall.IN_ATTRIB
	if _, err := syscall.InotifyAddWatch(fd, dir, mask); err != nil {
		t.Fatal(err)
	}
	return rootWatch{fd: fd}
}

func (w rootWatch) drain(t *testing.T) []string {
	t.Helper()
	var names []string
	buf := make([]byte, 64*1024)
	for {
		n, err := syscall.Read(w.fd, buf)
		if err == syscall.EAGAIN {
			return names
		}
		if err != nil {
			t.Fatal(err)
		}
		for offset := 0; offset+syscall.SizeofInotifyEvent <= n; {
			nameLen := int(binary.NativeEndian.Uint32(buf[offset+12:]))
			name := string(bytes.TrimRight(buf[offset+syscall.SizeofInotifyEvent:offset+syscall.SizeofInotifyEvent+nameLen], "\x00"))
			if name != "" {
				names = append(names, strings.Clone(name))
			}
			offset += syscall.SizeofInotifyEvent + nameLen
		}
	}
}
