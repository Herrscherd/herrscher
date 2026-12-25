package outfiles_test

import (
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/internal/session/outfiles"
	"github.com/Herrscherd/herrscher/core/outbox"
)

const maxBytes int64 = 1 << 20

func boxOver(root string) *outfiles.Box {
	return outfiles.NewBox(outfiles.Needs{Root: root, MaxBytes: maxBytes, Log: slog.New(slog.DiscardHandler)})
}

func turnFrame(t *testing.T, root string, names ...string) outbox.Frame {
	t.Helper()
	dir, err := outbox.NewTurnDir(root, "chan")
	if err != nil {
		t.Fatal(err)
	}
	return outbox.Frame{Dir: dir, Files: writeFiles(t, dir, names...)}
}

func writeFiles(t *testing.T, dir string, names ...string) []contracts.OutboundFile {
	t.Helper()
	files := make([]contracts.OutboundFile, 0, len(names))
	for _, name := range names {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte("png"), 0o600); err != nil {
			t.Fatal(err)
		}
		files = append(files, contracts.OutboundFile{Path: path, Name: name, ContentType: "image/png"})
	}
	return files
}

func announcing(t *testing.T, frame outbox.Frame) contracts.Event {
	t.Helper()
	value, err := outbox.Encode(frame)
	if err != nil {
		t.Fatal(err)
	}
	return contracts.Event{T: outbox.EventFiles, Value: value}
}

func namesOf(files []contracts.OutboundFile) []string {
	names := make([]string, 0, len(files))
	for _, file := range files {
		names = append(names, file.Name)
	}
	return names
}

func exists(t *testing.T, dir string) bool {
	t.Helper()
	_, err := os.Stat(dir)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return err == nil
}

func TestFilesOutsideTheRootAreIgnoredAndLeftAlone(t *testing.T) {
	foreign := turnFrame(t, t.TempDir(), "a.png")

	got := boxOver(t.TempDir()).Gather(outbox.Frame{}, announcing(t, foreign))

	if got.Dir != "" || len(got.Files) != 0 {
		t.Fatalf("gathered %+v, want nothing from outside the root", got)
	}
	if !exists(t, foreign.Dir) {
		t.Fatal("a directory outside the root was removed")
	}
}

func TestAnUnreadableAnnouncementKeepsTheFilesGathered(t *testing.T) {
	root := t.TempDir()
	gathered := turnFrame(t, root, "a.png")

	got := boxOver(root).Gather(gathered, contracts.Event{T: outbox.EventFiles, Value: "{"})

	if got.Dir != gathered.Dir || !slices.Equal(namesOf(got.Files), []string{"a.png"}) {
		t.Fatalf("gathered %+v, want the files announced before", got)
	}
}

func TestASecondDirectoryReplacesTheFirstAndRemovesIt(t *testing.T) {
	root := t.TempDir()
	first, second := turnFrame(t, root, "a.png"), turnFrame(t, root, "b.png")

	got := boxOver(root).Gather(first, announcing(t, second))

	if got.Dir != second.Dir || !slices.Equal(namesOf(got.Files), []string{"b.png"}) {
		t.Fatalf("gathered %+v, want only the later directory %q", got, second.Dir)
	}
	if exists(t, first.Dir) {
		t.Fatalf("the earlier directory %q is still there", first.Dir)
	}
}

func TestAnnouncementsOfOneDirectoryAddUp(t *testing.T) {
	root := t.TempDir()
	first := turnFrame(t, root, "a.png")
	first.Refused = []string{"old.bin"}
	second := outbox.Frame{Dir: first.Dir, Files: writeFiles(t, first.Dir, "b.png"), Refused: []string{"big.bin"}}

	got := boxOver(root).Gather(first, announcing(t, second))

	if got.Dir != first.Dir || !slices.Equal(namesOf(got.Files), []string{"a.png", "b.png"}) || !slices.Equal(got.Refused, []string{"old.bin", "big.bin"}) {
		t.Fatalf("gathered %+v, want both announcements", got)
	}
}

func TestAFileSwappedForALinkIsRefusedBeforeItLeaves(t *testing.T) {
	root := t.TempDir()
	frame := turnFrame(t, root, "a.png", "b.png")
	secret := writeFiles(t, t.TempDir(), "secret.png")[0]
	if err := os.Remove(frame.Files[0].Path); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(secret.Path, frame.Files[0].Path); err != nil {
		t.Fatal(err)
	}

	got := boxOver(root).Vet(frame)

	if !slices.Equal(namesOf(got.Files), []string{"b.png"}) || !slices.Equal(got.Refused, []string{"a.png"}) {
		t.Fatalf("vetted %+v, want a.png refused and b.png kept", got)
	}
}

func TestDroppingFilesRemovesTheirDirectory(t *testing.T) {
	root := t.TempDir()
	frame := turnFrame(t, root, "a.png")

	boxOver(root).Drop(frame)

	if exists(t, frame.Dir) {
		t.Fatalf("directory %q is still there", frame.Dir)
	}
}
