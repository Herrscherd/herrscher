package jsonl

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

type appender func(record string) (Appended, error)

func rootForm(t *testing.T, dir, name string, rotation Rotation) appender {
	t.Helper()
	root := openTestRoot(t, dir)
	return func(record string) (Appended, error) {
		return AppendRotatedIn(root, name, []byte(record), 0o600, rotation)
	}
}

func heldForm(t *testing.T, dir, name string, rotation Rotation) appender {
	t.Helper()
	writer, err := New(filepath.Join(dir, name), 0o600, rotation).Hold()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if closeErr := writer.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	})
	return func(record string) (Appended, error) {
		return writer.Append([]byte(record + "\n"))
	}
}

var forms = map[string]func(t *testing.T, dir, name string, rotation Rotation) appender{
	"root": rootForm,
	"held": heldForm,
}

func blockRename(t *testing.T, dir, name string) {
	t.Helper()
	if err := os.Mkdir(filepath.Join(dir, Generation(name, 1)), 0o700); err != nil {
		t.Fatal(err)
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestRotationDefersWhenTheRenameFailsWithinTheBound(t *testing.T) {
	for label, form := range forms {
		t.Run(label, func(t *testing.T) {
			dir := t.TempDir()
			const name = "journal.jsonl"
			blockRename(t, dir, name)
			add := form(t, dir, name, Rotation{Bytes: 10, Generations: 1})
			for _, record := range []string{"aaaa", "bbbb"} {
				if _, err := add(record); err != nil {
					t.Fatal(err)
				}
			}

			appended, err := add("cccc")
			if err != nil {
				t.Fatalf("append past the size with the rename blocked = %v, want the record kept", err)
			}
			if appended.RotationDeferred == nil || errors.Is(appended.RotationDeferred, ErrRotationBlocked) {
				t.Fatalf("RotationDeferred = %v, want a deferred rotation that is not blocked", appended.RotationDeferred)
			}
			if appended.Written != len("cccc\n") {
				t.Fatalf("Written = %d, want %d", appended.Written, len("cccc\n"))
			}
			if got := readFile(t, filepath.Join(dir, name)); got != "aaaa\nbbbb\ncccc\n" {
				t.Fatalf("current file = %q, want the three records kept in it", got)
			}
		})
	}
}

func TestRotationRefusesPastTwiceTheSizeAndRecoversWhenTheRenameCanRun(t *testing.T) {
	for label, form := range forms {
		t.Run(label, func(t *testing.T) {
			dir := t.TempDir()
			const name = "journal.jsonl"
			path := filepath.Join(dir, name)
			if err := os.WriteFile(path, []byte("xxxxxxxxxxxxxxxxxxxxxxxx\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			blockRename(t, dir, name)
			add := form(t, dir, name, Rotation{Bytes: 10, Generations: 1})

			if _, err := add("dddd"); !errors.Is(err, ErrRotationBlocked) {
				t.Fatalf("append past twice the size = %v, want ErrRotationBlocked", err)
			}
			if got := readFile(t, path); got != "xxxxxxxxxxxxxxxxxxxxxxxx\n" {
				t.Fatalf("refused append changed the current file to %q", got)
			}

			if err := os.Remove(filepath.Join(dir, Generation(name, 1))); err != nil {
				t.Fatal(err)
			}
			if _, err := add("eeee"); err != nil {
				t.Fatalf("append once the rename can run = %v, want the writer still usable", err)
			}
			if got := readFile(t, path); got != "eeee\n" {
				t.Fatalf("current file = %q, want only the new record after the rotation", got)
			}
			if got := readFile(t, filepath.Join(dir, Generation(name, 1))); got != "xxxxxxxxxxxxxxxxxxxxxxxx\n" {
				t.Fatalf("rotated file = %q, want the old records", got)
			}
		})
	}
}
