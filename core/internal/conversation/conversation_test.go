package conversation

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher-contracts/backend"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/internal/atomicfile"
)

func writeLines(t *testing.T, home, dir, token string, lines ...string) {
	t.Helper()
	path := transcriptOf(t, home, dir, token)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
}

func store(home string) Store {
	return Store{Backend: backendfixture.Kind, Home: home}
}

func TestPositionIsTheLastMessageUUID(t *testing.T) {
	home, dir := t.TempDir(), "/work/tree"
	writeLines(t, home, dir, "tok", `{"uuid":"a","sessionId":"tok"}`, `{"type":"attachment"}`, `{"uuid":"b","sessionId":"tok"}`)

	got, err := store(home).Position(dir, "tok")
	if err != nil || got != "b" {
		t.Fatalf("Position = %q, %v; want b", got, err)
	}
}

func TestPositionWithoutTokenIsTheStart(t *testing.T) {
	got, err := store(t.TempDir()).Position("/work/tree", "")
	if err != nil || got != Start {
		t.Fatalf("Position = %q, %v; want start", got, err)
	}
}

func TestPositionWithoutTranscriptIsUnsupported(t *testing.T) {
	_, err := store(t.TempDir()).Position("/work/tree", "thread-of-another-backend")
	if !errors.Is(err, ErrUnsupported) {
		t.Fatalf("a token with no transcript must be unsupported, err = %v", err)
	}
}

func TestForkCopiesTheTranscriptUpToThePositionUnderANewID(t *testing.T) {
	home := t.TempDir()
	writeLines(t, home, "/src", "old", `{"uuid":"a","sessionId":"old"}`, `{"uuid":"b","sessionId":"old"}`, `{"uuid":"c","sessionId":"old"}`)

	token, err := store(home).Fork("/src", "old", "b", "/dst", "new")
	if err != nil || token != "new" {
		t.Fatalf("Fork = %q, %v", token, err)
	}
	raw, err := os.ReadFile(transcriptOf(t, home, "/dst", "new"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), `"uuid":"c"`) || !strings.Contains(string(raw), `"sessionId":"new"`) {
		t.Fatalf("forked transcript wrong: %s", raw)
	}
	original, err := os.ReadFile(transcriptOf(t, home, "/src", "old"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(original), `"uuid":"c"`) {
		t.Fatal("the source transcript must be left whole")
	}
}

func TestForkToTheStartLeavesNoTranscript(t *testing.T) {
	token, err := store(t.TempDir()).Fork("/src", "", Start, "/dst", "new")
	if err != nil || token != "" {
		t.Fatalf("Fork to the start = %q, %v; want no resume token", token, err)
	}
}

func TestNewTokenIsAUUIDAndUnique(t *testing.T) {
	first, err := NewToken()
	if err != nil {
		t.Fatal(err)
	}
	second, err := NewToken()
	if err != nil {
		t.Fatal(err)
	}
	if len(first) != 36 || first == second || first[14] != '4' {
		t.Fatalf("tokens = %q, %q", first, second)
	}
}

func transcriptOf(t *testing.T, home, dir, token string) string {
	t.Helper()
	path, err := store(home).TranscriptPath(dir, token)
	if err != nil {
		t.Fatal(err)
	}
	return path
}

func TestTokenMustBeASingleFileName(t *testing.T) {
	for _, token := range []string{"", ".", "..", "../../../../../../.config/evil", "a/b", `a\b`, "a\x00b"} {
		if _, err := store("/home/u").TranscriptPath("/wt/x", token); !errors.Is(err, ErrInvalidToken) {
			t.Fatalf("TranscriptPath(%q) err = %v, want ErrInvalidToken", token, err)
		}
		if _, err := store("/home/u").Position("/wt/x", token); token != "" && !errors.Is(err, ErrInvalidToken) {
			t.Fatalf("Position(%q) err = %v, want ErrInvalidToken", token, err)
		}
	}
}

func TestForkRefusesATokenThatEscapesTheProjectsDirectory(t *testing.T) {
	home := t.TempDir()
	writeLines(t, home, "/src", "old", `{"uuid":"a","sessionId":"old"}`)
	if _, err := store(home).Fork("/src", "../../../../evil", "a", "/dst", "new"); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("Fork with an escaping source token err = %v, want ErrInvalidToken", err)
	}
	if _, err := store(home).Fork("/src", "old", "a", "/dst", "../../evil"); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("Fork with an escaping new token err = %v, want ErrInvalidToken", err)
	}
}

func TestPositionFindsTheLastMessageBeyondTheTailWindow(t *testing.T) {
	home, dir := t.TempDir(), "/work/tree"
	filler := `{"type":"attachment","pad":"` + strings.Repeat("x", 4096) + `"}`
	var lines []string
	lines = append(lines, `{"uuid":"early","sessionId":"tok"}`)
	for range 100 {
		lines = append(lines, filler)
	}
	lines = append(lines, `{"uuid":"late","sessionId":"tok"}`)
	for range 30 {
		lines = append(lines, filler)
	}
	lines = append(lines, "", "   ")
	writeLines(t, home, dir, "tok", lines...)

	got, err := store(home).Position(dir, "tok")
	if err != nil || got != "late" {
		t.Fatalf("Position = %q, %v; want late", got, err)
	}
}

func TestPositionIgnoresATrailingLineCutMidWrite(t *testing.T) {
	home, dir := t.TempDir(), "/work/tree"
	path := transcriptOf(t, home, dir, "tok")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	content := "{\"uuid\":\"a\",\"sessionId\":\"tok\"}\n{\"uuid\":\"b\",\"sessionId\":\"tok\"}\n{\"uuid\":\"c\",\"sess"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	got, err := store(home).Position(dir, "tok")
	if err != nil || got != "b" {
		t.Fatalf("Position = %q, %v; want b", got, err)
	}
}

func TestPositionOfALongTranscriptWithoutMessagesIsTheStart(t *testing.T) {
	home, dir := t.TempDir(), "/work/tree"
	filler := `{"type":"attachment","pad":"` + strings.Repeat("x", 4096) + `"}`
	lines := make([]string, 100)
	for index := range lines {
		lines[index] = filler
	}
	writeLines(t, home, dir, "tok", lines...)

	got, err := store(home).Position(dir, "tok")
	if err != nil || got != Start {
		t.Fatalf("Position = %q, %v; want start", got, err)
	}
}

type escapingFormat struct {
	backend.ConversationFormat
}

func (escapingFormat) File(string, string) string { return "../evil.jsonl" }

func TestStoreRefusesABackendThatKeepsNoConversationOrNamesAFileOutside(t *testing.T) {
	previous := plugin.Default
	t.Cleanup(func() { plugin.Default = previous })
	plugin.Default = plugin.Registry{}
	backendfixture.Declare(&plugin.Default)
	escaping := plugin.Default.Backends()[0]
	declared := *escaping.Declaration
	declared.Conversations = escapingFormat{}
	escaping.Manifest.Kind, escaping.Declaration = "escaping", &declared
	plugin.Default.Register(escaping)
	for _, kind := range []string{"", "unknown", "escaping"} {
		kept := Store{Backend: kind, Home: t.TempDir()}
		if _, err := kept.TranscriptPath("/wt/x", "tok"); !errors.Is(err, ErrUnsupported) {
			t.Errorf("TranscriptPath of backend %q err = %v, want ErrUnsupported", kind, err)
		}
		if _, err := kept.Fork("/src", "tok", "a", "/dst", "new"); !errors.Is(err, ErrUnsupported) {
			t.Errorf("Fork of backend %q err = %v, want ErrUnsupported", kind, err)
		}
	}
}

func writeIn(t *testing.T, s Store, token string, lines ...string) {
	t.Helper()
	path, err := s.TranscriptPath("/src", token)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestCarryCopiesTheTranscriptIntoAnotherProfile(t *testing.T) {
	from := Store{Backend: backendfixture.Kind, Profile: t.TempDir()}
	to := Store{Backend: backendfixture.Kind, Profile: t.TempDir()}
	writeIn(t, from, "old", `{"uuid":"a","sessionId":"old"}`, `{"uuid":"b","sessionId":"old"}`, `{"uuid":"c","sessionId":"old"}`)

	carried, err := from.Carry("/src", "old", "b", to, "/src", "new")
	if err != nil || carried != "new" {
		t.Fatalf("Carry = %q, %v", carried, err)
	}
	position, err := to.Position("/src", "new")
	if err != nil || position != "b" {
		t.Fatalf("carried conversation ends at %q, %v; want b", position, err)
	}
	if _, err := from.Position("/src", "new"); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("the carried copy must not appear in the source profile, err = %v", err)
	}
}

func TestCarryToTheStartCopiesNothing(t *testing.T) {
	from := Store{Backend: backendfixture.Kind, Profile: t.TempDir()}
	to := Store{Backend: backendfixture.Kind, Profile: t.TempDir()}
	carried, err := from.Carry("/src", "", Start, to, "/src", "new")
	if err != nil || carried != "" {
		t.Fatalf("Carry to the start = %q, %v; want no token", carried, err)
	}
}

func TestCarryOfAMissingMessageLeavesTheTargetUntouched(t *testing.T) {
	from := Store{Backend: backendfixture.Kind, Profile: t.TempDir()}
	to := Store{Backend: backendfixture.Kind, Profile: t.TempDir()}
	writeIn(t, from, "old", `{"uuid":"a","sessionId":"old"}`)

	_, err := from.Carry("/src", "old", "zz", to, "/src", "new")
	if !errors.Is(err, ErrMessageNotFound) {
		t.Fatalf("err = %v, want ErrMessageNotFound", err)
	}
	if _, err := to.Position("/src", "new"); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("a failed carry must write nothing, err = %v", err)
	}
}

func TestCarryCurrentCopiesUpToTheCurrentPositionUnderTheGivenToken(t *testing.T) {
	from := Store{Backend: backendfixture.Kind, Profile: t.TempDir()}
	to := Store{Backend: backendfixture.Kind, Profile: t.TempDir()}
	writeIn(t, from, "old", `{"uuid":"a","sessionId":"old"}`, `{"uuid":"b","sessionId":"old"}`)

	carried, err := CarryCurrent(from, to, "/src", "old", "new")
	if err != nil || carried != "new" {
		t.Fatalf("CarryCurrent = %q, %v; want new", carried, err)
	}
	if position, err := to.Position("/src", carried); err != nil || position != "b" {
		t.Fatalf("carried conversation ends at %q, %v; want b", position, err)
	}
}

func TestCarryCurrentOfAFreshConversationCopiesNothing(t *testing.T) {
	from := Store{Backend: backendfixture.Kind, Profile: t.TempDir()}
	to := Store{Backend: backendfixture.Kind, Profile: t.TempDir()}

	carried, err := CarryCurrent(from, to, "/src", "", "new")
	if err != nil || carried != "" {
		t.Fatalf("CarryCurrent without messages = %q, %v; want no token", carried, err)
	}
}

func TestDiscardRemovesTheCarriedTranscriptAndToleratesItsAbsence(t *testing.T) {
	to := Store{Backend: backendfixture.Kind, Profile: t.TempDir()}
	writeIn(t, to, "new", `{"uuid":"a","sessionId":"new"}`)

	if err := to.Discard("/src", "new"); err != nil {
		t.Fatalf("Discard = %v", err)
	}
	if _, err := to.Position("/src", "new"); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("the discarded transcript must be gone, err = %v", err)
	}
	if err := to.Discard("/src", "new"); err != nil {
		t.Fatalf("discarding a missing transcript = %v, want nil", err)
	}
}

func TestCarryOfAnInvalidLineFailsFastWithoutAPartialCopy(t *testing.T) {
	from := Store{Backend: backendfixture.Kind, Profile: t.TempDir()}
	to := Store{Backend: backendfixture.Kind, Profile: t.TempDir()}
	writeIn(t, from, "old", `{"uuid":"a","sessionId":"old"}`, `not a message`, `{"uuid":"c","sessionId":"old"}`)

	failed := make(chan error, 1)
	go func() {
		_, err := from.Carry("/src", "old", "c", to, "/src", "new")
		failed <- err
	}()
	var err error
	select {
	case err = <-failed:
	case <-time.After(10 * time.Second):
		t.Fatal("a carry with an invalid line must not hang")
	}
	if !errors.Is(err, backendfixture.ErrInvalidTranscriptLine) {
		t.Fatalf("err = %v, want the invalid line surfaced", err)
	}
	if _, err := to.Position("/src", "new"); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("a carry that fails must leave no partial copy, err = %v", err)
	}
}

func TestCarryDiscardsTheCopyWhenTheWriteFailsAfterTheRename(t *testing.T) {
	from := Store{Backend: backendfixture.Kind, Profile: t.TempDir()}
	to := Store{Backend: backendfixture.Kind, Profile: t.TempDir()}
	writeIn(t, from, "old", `{"uuid":"a","sessionId":"old"}`, `{"uuid":"b","sessionId":"old"}`)
	failure := errors.New("directory sync refused")
	from.writeStream = func(path string, src io.Reader, perm os.FileMode) error {
		if err := atomicfile.WriteStream(path, src, perm); err != nil {
			return err
		}
		return failure
	}

	_, err := from.Carry("/src", "old", "b", to, "/src", "new")
	if !errors.Is(err, failure) {
		t.Fatalf("err = %v, want the sync failure", err)
	}
	if _, err := to.Position("/src", "new"); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("a renamed copy whose write failed must be discarded, err = %v", err)
	}
}
