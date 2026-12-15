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

func TestAppendLineStartsALineAfterATornOne(t *testing.T) {
	path := filepath.Join(t.TempDir(), "journal.jsonl")
	if err := os.WriteFile(path, []byte(`{"torn"`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := New(path, 0o600, Rotation{}).AppendLine([]byte(`{"whole":1}`)); err != nil {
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
	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if closeErr := root.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	})
	const name = "journal.jsonl"
	rotation := Rotation{Bytes: 10, Generations: 2}
	for index := range 5 {
		if _, err = AppendRotatedIn(root, name, []byte(fmt.Sprintf(`{"r":%d}`, index)), 0o600, rotation); err != nil {
			t.Fatal(err)
		}
	}
	for _, file := range []string{name, Generation(name, 1), Generation(name, 2)} {
		info, statErr := root.Stat(file)
		if statErr == nil && info.Size() > rotation.Bytes {
			t.Fatalf("%s holds %d bytes, past the rotation size of %d", file, info.Size(), rotation.Bytes)
		}
	}
	if _, statErr := root.Stat(Generation(name, 3)); statErr == nil {
		t.Fatal("a third generation exists, past the two kept")
	}
	lines, err := Lines(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	if last := string(lines[len(lines)-1]); last != `{"r":4}` {
		t.Fatalf("newest record = %q, want {\"r\":4}", last)
	}
}

func TestRotationStartsANewFileAtTheThreshold(t *testing.T) {
	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if closeErr := root.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	})
	const name = "journal.jsonl"
	rotation := Rotation{Bytes: 10, Generations: 1}
	for _, record := range []string{"aaaa", "bbbb", "cccc"} {
		if _, err = AppendRotatedIn(root, name, []byte(record), 0o600, rotation); err != nil {
			t.Fatal(err)
		}
	}
	older, err := os.ReadFile(filepath.Join(dir, Generation(name, 1)))
	if err != nil || string(older) != "aaaa\nbbbb\n" {
		t.Fatalf("rotated file = %q, %v; want the two records that fit", older, err)
	}
	current, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil || string(current) != "cccc\n" {
		t.Fatalf("current file = %q, %v; want only the record past the threshold", current, err)
	}
}

func TestConcurrentAppendsFromSeparateJournalsKeepEveryLine(t *testing.T) {
	path := filepath.Join(t.TempDir(), "participants.log")
	const writers, rounds = 8, 300
	var wg sync.WaitGroup
	errs := make(chan error, writers*rounds)
	for writer := range writers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for round := range rounds {
				_, err := New(path, 0o600, Rotation{}).AppendLine([]byte(fmt.Sprintf("writer %d round %d", writer, round)))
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
		if _, appendErr := writer.Append([]byte(record)); appendErr != nil {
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
