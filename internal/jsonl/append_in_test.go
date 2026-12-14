package jsonl

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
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
