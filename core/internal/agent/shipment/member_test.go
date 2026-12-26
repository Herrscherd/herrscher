package shipment_test

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/agent/shipment"
	"github.com/Herrscherd/herrscher/internal/localname"
)

const linkedFile = "notes.md"

func linkedWorktree(t *testing.T, target string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("creating symbolic links needs privileges on Windows")
	}
	dst := t.TempDir()
	if err := os.Symlink(target, filepath.Join(dst, linkedFile)); err != nil {
		t.Fatal(err)
	}
	return dst
}

func TestUnpackRefusesAMemberOutsideTheWorktree(t *testing.T) {
	dst := filepath.Join(t.TempDir(), "wt")
	if err := os.Mkdir(dst, 0o700); err != nil {
		t.Fatal(err)
	}
	err := shipment.Unpack(t.Context(), dst, archiveOf(t, archiveMember{"../escaped", "bad"}))
	unsafe, ok := errors.AsType[*shipment.UnsafeMemberError](err)
	if !ok || unsafe.Member != "../escaped" || unsafe.Root != dst {
		t.Fatalf("Unpack = %v, want the member ../escaped refused outside %s", err, dst)
	}
	if !errors.Is(err, localname.ErrNotLocal) {
		t.Fatalf("Unpack = %v, want localname.ErrNotLocal wrapped", err)
	}
	if _, statErr := os.Stat(filepath.Join(filepath.Dir(dst), "escaped")); statErr == nil {
		t.Fatal("the member escaped the destination")
	}
}

func TestUnpackRefusesAWriteThroughALinkedFolder(t *testing.T) {
	outside := t.TempDir()
	dst := linkedWorktree(t, outside)
	if err := shipment.Unpack(t.Context(), dst, archiveOf(t, archiveMember{linkedFile + "/victim.txt", "bad"})); err == nil {
		t.Fatal("want a refusal for a member that resolves through a symlink")
	}
	if _, err := os.Stat(filepath.Join(outside, "victim.txt")); err == nil {
		t.Fatal("the member was written through the symlink, outside the destination")
	}
}

func TestUnpackRefusesALinkedMember(t *testing.T) {
	target := filepath.Join(t.TempDir(), "outside")
	if err := os.WriteFile(target, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	dst := linkedWorktree(t, target)
	err := shipment.Unpack(t.Context(), dst, archiveOf(t, archiveMember{linkedFile, "PAYLOAD"}))
	if linked, ok := errors.AsType[*agent.SymlinkedFileError](err); !ok || linked.Path != filepath.Join(dst, linkedFile) {
		t.Fatalf("Unpack = %v, want the symbolic link refused", err)
	}
	if stopped, ok := errors.AsType[*shipment.UnpackError](err); !ok || stopped.Member != linkedFile {
		t.Fatalf("Unpack = %v, want it to name the member %s", err, linkedFile)
	}
	if got := readFile(t, target); got != "keep" {
		t.Fatalf("the link target was written: %q", got)
	}
}

func TestUnpackNeverWritesThroughALinkToAFileOfTheWorktree(t *testing.T) {
	dst := linkedWorktree(t, "hook")
	hook := filepath.Join(dst, "hook")
	if err := os.WriteFile(hook, []byte("KEEP"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := shipment.Unpack(t.Context(), dst, archiveOf(t, archiveMember{linkedFile, "TOKN"})); err == nil {
		t.Fatal("a member whose path is a link must be refused, not written")
	}
	if got := readFile(t, hook); got != "KEEP" {
		t.Fatalf("the file the link points to was written through it: %q", got)
	}
}

func TestUnpackRefusesWhatIsNoArchive(t *testing.T) {
	dst := t.TempDir()
	err := shipment.Unpack(t.Context(), dst, strings.NewReader(strings.Repeat("no archive ", 100)))
	if broken, ok := errors.AsType[*shipment.UnpackError](err); !ok || broken.Member != "" || broken.Worktree != dst {
		t.Fatalf("Unpack = %v, want the archive itself refused", err)
	}
}

func TestAnUnpackRefusalIsSaidInTheLanguageOfTheOperator(t *testing.T) {
	dst := t.TempDir()
	err := shipment.Unpack(t.Context(), dst, archiveOf(t, archiveMember{"../escaped", "bad"}))
	if err == nil {
		t.Fatal("want a refusal")
	}
	messages := clitext.NewMessages()
	french, translated := messages.ErrorText(i18n.French, err)
	if want := "extraction de ../escaped impossible : élément d'archive refusé : ../escaped sortirait de " + dst; !translated || french != want {
		t.Fatalf("refusal = %q, want %q", french, want)
	}
	if english, _ := messages.ErrorText(i18n.English, err); english != err.Error() {
		t.Fatalf("the catalog says %q and the log %q", english, err)
	}
}

func TestEveryShipmentErrorReadsTheSameInTheLogAndInEnglish(t *testing.T) {
	cause := errors.New("boom")
	messages := clitext.NewMessages()
	for _, err := range []error{
		&shipment.StageError{Agent: "scout", Cause: cause},
		&shipment.PackError{Agent: "scout", Cause: cause},
		&shipment.UnpackError{Worktree: "/wt", Cause: cause},
		&shipment.UnpackError{Worktree: "/wt", Member: "a.md", Cause: cause},
		&shipment.UnsafeMemberError{Member: "../a", Root: "/wt", Cause: cause},
	} {
		if english, translated := messages.ErrorText(i18n.English, err); !translated || english != err.Error() {
			t.Errorf("%T: the catalog says %q and the log %q", err, english, err)
		}
		if !errors.Is(err, cause) {
			t.Errorf("%T hides its cause", err)
		}
	}
}
