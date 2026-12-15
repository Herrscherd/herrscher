package jsonl

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/Herrscherd/herrscher/internal/localname"
)

func TestConcurrentAppendLineInKeepsEveryRecordWhole(t *testing.T) {
	dir := t.TempDir()
	root := openTestRoot(t, dir)

	const writers = 16
	const perWriter = 200
	var wg sync.WaitGroup
	for writer := range writers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			appendTestRecords(t, root, writer, perWriter)
		}()
	}
	wg.Wait()

	data, err := os.ReadFile(filepath.Join(dir, "log.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	lines := bytes.Split(bytes.TrimSuffix(data, []byte("\n")), []byte("\n"))
	if len(lines) != writers*perWriter {
		t.Fatalf("got %d lines, want %d: concurrent appends lost or merged records", len(lines), writers*perWriter)
	}
	for _, line := range lines {
		if !json.Valid(line) {
			t.Fatalf("a record was torn by a concurrent append: %.80q", line)
		}
	}
}

func openTestRoot(t *testing.T, dir string) *os.Root {
	t.Helper()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := root.Close(); err != nil {
			t.Error(err)
		}
	})
	return root
}

func appendTestRecords(t *testing.T, root *os.Root, writer, count int) {
	t.Helper()
	payload := strings.Repeat("x", 1024)
	for seq := range count {
		line, err := json.Marshal(map[string]string{"w": strconv.Itoa(writer), "s": strconv.Itoa(seq), "p": payload})
		if err != nil {
			t.Error(err)
			return
		}
		if _, err = AppendLineIn(root, "log.jsonl", line, 0o600); err != nil {
			t.Error(err)
			return
		}
	}
}

func TestAppendRotatedInRotatesWithinItsRoot(t *testing.T) {
	dir := t.TempDir()
	root := openTestRoot(t, dir)
	rotation := Rotation{Bytes: 10, Generations: 2}
	for index := range 5 {
		if _, err := AppendRotatedIn(root, "journal.jsonl", []byte(fmt.Sprintf(`{"r":%d}`, index)), 0o600, rotation); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "journal.jsonl.1")); err != nil {
		t.Fatalf("no rotated generation written: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "journal.jsonl.3")); err == nil {
		t.Fatal("a third generation exists, past the two kept")
	}
	for _, name := range []string{"journal.jsonl", "journal.jsonl.1", "journal.jsonl.2"} {
		info, err := os.Stat(filepath.Join(dir, name))
		if err == nil && info.Size() > rotation.Bytes {
			t.Fatalf("%s holds %d bytes, past the rotation size of %d", name, info.Size(), rotation.Bytes)
		}
	}
	lines, err := Lines(filepath.Join(dir, "journal.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if last := string(lines[len(lines)-1]); last != `{"r":4}` {
		t.Fatalf("newest record = %q, want {\"r\":4}", last)
	}
}

func TestEveryRootAppendRefusesANameNotLocalToItsRoot(t *testing.T) {
	root := openTestRoot(t, t.TempDir())
	for _, name := range []string{"/abs.jsonl", "../escaped.jsonl"} {
		if _, err := AppendRotatedIn(root, name, []byte(`{"x":1}`), 0o600, Rotation{Bytes: 10, Generations: 1}); !errors.Is(err, localname.ErrNotLocal) {
			t.Errorf("AppendRotatedIn(%q) = %v, want ErrNotLocal", name, err)
		}
		if _, err := AppendLineIn(root, name, []byte(`{"x":1}`), 0o600); !errors.Is(err, localname.ErrNotLocal) {
			t.Errorf("AppendLineIn(%q) = %v, want ErrNotLocal", name, err)
		}
	}
}
