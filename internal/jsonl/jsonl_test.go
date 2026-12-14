package jsonl

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
)

func TestWriteLineStartsALineAfterATornOne(t *testing.T) {
	path := filepath.Join(t.TempDir(), "journal.jsonl")
	if err := os.WriteFile(path, []byte(`{"torn"`), 0o600); err != nil {
		t.Fatal(err)
	}
	file, err := os.OpenFile(path, os.O_APPEND|os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = WriteLine(file, []byte(`{"whole":1}`)); err != nil {
		t.Fatal(err)
	}
	if err = file.Close(); err != nil {
		t.Fatal(err)
	}
	records, err := Lines(path)
	if err != nil {
		t.Fatal(err)
	}
	got := make([]string, 0, len(records))
	for _, record := range records {
		got = append(got, string(record))
	}
	if want := []string{`{"torn"`, `{"whole":1}`}; !slices.Equal(got, want) {
		t.Fatalf("records = %q, want %q", got, want)
	}
}

func TestRotationKeepsEachFileWithinItsSize(t *testing.T) {
	path := filepath.Join(t.TempDir(), "journal.jsonl")
	journal := New(path, 0o600, Rotation{Bytes: 10, Generations: 2})
	for index := range 5 {
		if err := journal.Append([]byte(fmt.Sprintf("r%d:\n", index))); err != nil {
			t.Fatal(err)
		}
	}
	for _, file := range journal.Files() {
		info, err := os.Stat(file)
		if err == nil && info.Size() > 10 {
			t.Fatalf("%s holds %d bytes, past the rotation size of 10", file, info.Size())
		}
	}
	if _, err := os.Stat(Generation(path, 3)); err == nil {
		t.Fatal("a third generation exists, past the two kept")
	}
	records, err := journal.Records()
	if err != nil {
		t.Fatal(err)
	}
	if last := string(records[len(records)-1]); last != "r4:" {
		t.Fatalf("newest record = %q, want r4:", last)
	}
}

func TestRotationStartsANewFileAtTheThreshold(t *testing.T) {
	path := filepath.Join(t.TempDir(), "journal.jsonl")
	journal := New(path, 0o600, Rotation{Bytes: 10, Generations: 1})
	if err := journal.Append([]byte("aaaa\n")); err != nil {
		t.Fatal(err)
	}
	if err := journal.Append([]byte("bbbb\n")); err != nil {
		t.Fatal(err)
	}
	if err := journal.Append([]byte("cccc\n")); err != nil {
		t.Fatal(err)
	}
	older, err := os.ReadFile(Generation(path, 1))
	if err != nil || string(older) != "aaaa\nbbbb\n" {
		t.Fatalf("rotated file = %q, %v; want the two records that fit", older, err)
	}
	current, err := os.ReadFile(path)
	if err != nil || string(current) != "cccc\n" {
		t.Fatalf("current file = %q, %v; want only the record past the threshold", current, err)
	}
}

func TestConcurrentAppendsWithoutRotationKeepEveryLine(t *testing.T) {
	path := filepath.Join(t.TempDir(), "participants.log")
	journal := New(path, 0o600, Rotation{})
	const writers, rounds = 8, 50
	var wg sync.WaitGroup
	errs := make(chan error, writers*rounds)
	for writer := range writers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for round := range rounds {
				_, err := journal.AppendLine([]byte(fmt.Sprintf("writer %d round %d", writer, round)))
				errs <- err
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("AppendLine: %v", err)
		}
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if lines := strings.Count(string(raw), "\n"); lines != writers*rounds {
		t.Fatalf("journal holds %d lines, want %d", lines, writers*rounds)
	}
}

func TestHeldWriterRotatesAtTheThreshold(t *testing.T) {
	path := filepath.Join(t.TempDir(), "log.jsonl")
	writer, err := New(path, 0o600, Rotation{Bytes: 10, Generations: 1}).Hold()
	if err != nil {
		t.Fatal(err)
	}
	for _, record := range []string{"aaaa\n", "bbbb\n", "cccc\n"} {
		if appendErr := writer.Append([]byte(record)); appendErr != nil {
			t.Fatalf("Append %q: %v", record, appendErr)
		}
	}
	if closeErr := writer.Close(); closeErr != nil {
		t.Fatal(closeErr)
	}
	rotated, err := os.ReadFile(Generation(path, 1))
	if err != nil || string(rotated) != "aaaa\nbbbb\n" {
		t.Fatalf("rotated generation = %q, %v; want the first two records", rotated, err)
	}
	current, err := os.ReadFile(path)
	if err != nil || string(current) != "cccc\n" {
		t.Fatalf("journal = %q, %v; want the record after the rotation", current, err)
	}
}

func TestAppendLineInAppendsWithinItsRootAndRepairsATornLine(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "day.jsonl"), []byte(`{"torn"`), 0o600); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if closeErr := root.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	})
	if _, err = AppendLineIn(root, "day.jsonl", []byte(`{"whole":1}`), 0o600); err != nil {
		t.Fatal(err)
	}
	records, err := Lines(filepath.Join(dir, "day.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	got := make([]string, 0, len(records))
	for _, record := range records {
		got = append(got, string(record))
	}
	if want := []string{`{"torn"`, `{"whole":1}`}; !slices.Equal(got, want) {
		t.Fatalf("records = %q, want %q", got, want)
	}
}

func TestAppendLineInRefusesAPathOutsideItsRoot(t *testing.T) {
	parent := t.TempDir()
	dir := filepath.Join(parent, "root")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if closeErr := root.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	})
	if _, err = AppendLineIn(root, "../escaped.jsonl", []byte(`{"x":1}`), 0o600); err == nil {
		t.Fatal("AppendLineIn wrote outside its root")
	}
	if _, statErr := os.Stat(filepath.Join(parent, "escaped.jsonl")); statErr == nil {
		t.Fatal("a file was created outside the root")
	}
}
