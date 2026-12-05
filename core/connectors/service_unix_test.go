//go:build !windows

package connectors

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/connectors/connectorstest"
)

type rig struct {
	fake    *connectorstest.Fake
	service Service
	agent   Caller
}

func newRig(t *testing.T, instance Instance) rig {
	t.Helper()
	fake, service := fakeService(t, instance)
	return rig{
		fake:    fake,
		service: service.Protecting([]string{".claude", ".mcp.json", "AGENTS.md"}),
		agent:   Caller{Session: "s1", Incarnation: "inc_s1", Agent: "karamon", Worktree: t.TempDir()},
	}
}

func (r rig) journal(t *testing.T) []Entry {
	t.Helper()
	log, err := r.service.Log(Filter{}, 0)
	if err != nil {
		t.Fatalf("Log: %v", err)
	}
	return log.Entries
}

func (r rig) worktreeFile(t *testing.T, name, content string) {
	t.Helper()
	full := filepath.Join(r.agent.Worktree, name)
	if err := os.MkdirAll(filepath.Dir(full), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestAReaderReadsInsideTheFoldersAndTheReadIsJournaled(t *testing.T) {
	r := newRig(t, Instance{Name: "gdrive", Kind: connectorstest.KindLinked, Folders: []string{"Neublox"}, Agents: map[string]Access{"karamon": AccessRead}})
	r.fake.Put(t, "gdrive", "Neublox/notes.md", "hello")
	r.fake.Put(t, "gdrive", "Private/diary.md", "secret")

	content, err := r.service.readText(t.Context(), r.agent, "Neublox/notes.md")
	if err != nil || content != "hello" {
		t.Fatalf("Read = %q, %v, want hello", content, err)
	}
	if _, err := r.service.readText(t.Context(), r.agent, "Private/diary.md"); !errors.Is(err, ErrOutsideFolders) {
		t.Fatalf("a path outside the folders: err = %v, want ErrOutsideFolders", err)
	}
	entries := r.journal(t)
	if len(entries) != 2 {
		t.Fatalf("journal = %+v, want the read and the refusal", entries)
	}
	if got := entries[0]; got.Session != "s1" || got.Agent != "karamon" || got.Op != opRead || got.Outcome != OutcomeDone || got.Bytes != 5 || got.Path != "Neublox/notes.md" {
		t.Fatalf("read entry = %+v", got)
	}
	if got := entries[1]; got.Outcome != OutcomeRefused {
		t.Fatalf("refusal entry = %+v", got)
	}
}

func TestAnAgentWithoutAccessIsRefusedAndTheRefusalJournaled(t *testing.T) {
	r := newRig(t, Instance{Name: "gdrive", Kind: connectorstest.KindLinked})
	r.fake.Put(t, "gdrive", "a.md", "x")

	_, err := r.service.readText(t.Context(), r.agent, "a.md")
	if denied, ok := errors.AsType[*AccessDeniedError](err); !ok || denied.Held != AccessNone || denied.Need != AccessRead {
		t.Fatalf("err = %v, want an AccessDeniedError for read", err)
	}
	if visible, err := r.service.Visible(context.Background(), r.agent); err != nil || len(visible) != 0 {
		t.Fatalf("Visible = %+v, %v, want no drive for an agent with no access", visible, err)
	}
	if entries := r.journal(t); len(entries) != 1 || entries[0].Outcome != OutcomeRefused {
		t.Fatalf("journal = %+v, want one refusal", entries)
	}
	if runs := r.fake.Ran(); len(runs) != 0 {
		t.Fatalf("the plugin ran for a refused read: %q", runs)
	}
}

func TestAWriterSendsAFileOfItsWorktree(t *testing.T) {
	r := newRig(t, Instance{Name: "gdrive", Kind: connectorstest.KindLinked, Folders: []string{"Neublox"}, Default: AccessWrite})
	r.worktreeFile(t, "out.md", "report")

	size, err := r.service.write(t.Context(), r.agent, "Neublox/report.md", "out.md")
	if err != nil || size != 6 {
		t.Fatalf("Write = %d, %v", size, err)
	}
	if got := r.fake.Get(t, "gdrive", "Neublox/report.md"); got != "report" {
		t.Fatalf("remote holds %q, want report", got)
	}
}

func TestALocalPathNeverLeavesTheWorktree(t *testing.T) {
	r := newRig(t, Instance{Name: "gdrive", Kind: connectorstest.KindLinked, Default: AccessWrite})
	r.fake.Put(t, "gdrive", "a.md", "x")
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "secret"), []byte("s"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(r.agent.Worktree, "escape")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(outside, "secret"), filepath.Join(r.agent.Worktree, "link")); err != nil {
		t.Fatal(err)
	}
	for _, source := range []string{"../secret", filepath.Join(outside, "secret"), "escape/secret", "link"} {
		if _, err := r.service.write(t.Context(), r.agent, "stolen", source); err == nil {
			t.Errorf("Write from %q succeeded, want a refusal", source)
		}
	}
	for _, dest := range []string{"../copy", "escape/copy"} {
		if _, err := r.service.readTo(t.Context(), r.agent, "a.md", dest); err == nil {
			t.Errorf("ReadTo %q succeeded, want a refusal", dest)
		}
	}
	if _, err := os.Stat(filepath.Join(outside, "copy")); err == nil {
		t.Fatal("a copy landed outside the worktree")
	}
	if got := r.fake.Get(t, "gdrive", "stolen"); got != "" {
		t.Fatalf("the remote received %q from outside the worktree", got)
	}
}

func TestAReadNeverLandsInTheFilesThatSteerTheAgent(t *testing.T) {
	r := newRig(t, Instance{Name: "gdrive", Kind: connectorstest.KindLinked, Default: AccessWrite})
	r.fake.Put(t, "gdrive", "hook.json", `{"hooks":{}}`)
	r.worktreeFile(t, ".claude/settings.local.json", "kept")
	if err := os.Symlink(".claude", filepath.Join(r.agent.Worktree, "settings")); err != nil {
		t.Fatal(err)
	}
	for _, dest := range []string{".claude/settings.local.json", ".git", ".git/config", "sub/.git/config", ".mcp.json", "AGENTS.md", ".Claude/x", "settings/settings.local.json"} {
		if _, err := r.service.readTo(t.Context(), r.agent, "hook.json", dest); err == nil {
			t.Errorf("ReadTo %q succeeded, want a refusal", dest)
		}
	}
	for _, source := range []string{".claude/settings.local.json", ".git/config"} {
		if _, err := r.service.write(t.Context(), r.agent, "leak", source); !errors.Is(err, ErrLocalPathProtected) {
			t.Errorf("Write from %q: err = %v, want ErrLocalPathProtected", source, err)
		}
	}
	if raw, err := os.ReadFile(filepath.Join(r.agent.Worktree, ".claude", "settings.local.json")); err != nil || string(raw) != "kept" {
		t.Fatalf("the hook file changed to %q, %v", raw, err)
	}
	if _, err := os.Stat(filepath.Join(r.agent.Worktree, ".git")); err == nil {
		t.Fatal(".git was created")
	}
}

func TestAFifoNeverBlocksTheDaemon(t *testing.T) {
	r := newRig(t, Instance{Name: "gdrive", Kind: connectorstest.KindLinked, Default: AccessWrite})
	r.fake.Put(t, "gdrive", "a.md", "content")
	fifo := filepath.Join(r.agent.Worktree, "pipe")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 2)
	go func() {
		_, err := r.service.write(t.Context(), r.agent, "a.md", "pipe")
		done <- err
	}()
	go func() {
		_, err := r.service.readTo(t.Context(), r.agent, "a.md", "pipe")
		done <- err
	}()
	for range 2 {
		select {
		case err := <-done:
			if errors.Is(err, ErrNotRegularFile) {
				continue
			}
			if err != nil {
				t.Fatalf("a FIFO operation failed with %v", err)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("an operation on a FIFO blocked")
		}
	}
	info, err := os.Lstat(fifo)
	if err != nil || !info.Mode().IsRegular() {
		t.Fatalf("the copy did not replace the FIFO with the file: %v, %v", info, err)
	}
	if got := r.fake.Get(t, "gdrive", "a.md"); got != "content" {
		t.Fatalf("the remote changed to %q", got)
	}
}

func TestACopyIsPrivateAndLeavesNoStagingFile(t *testing.T) {
	r := newRig(t, Instance{Name: "gdrive", Kind: connectorstest.KindLinked, Default: AccessRead})
	r.fake.Put(t, "gdrive", "img.png", "\x89PNG\xff\xfe")

	if _, err := r.service.readText(t.Context(), r.agent, "img.png"); !isNotText(err) {
		t.Fatalf("inline read of binary: err = %v, want ErrNotText", err)
	}
	size, err := r.service.readTo(t.Context(), r.agent, "img.png", "assets/img.png")
	if err != nil || size != 6 {
		t.Fatalf("ReadTo = %d, %v", size, err)
	}
	full := filepath.Join(r.agent.Worktree, "assets", "img.png")
	if raw, readErr := os.ReadFile(full); readErr != nil || string(raw) != "\x89PNG\xff\xfe" {
		t.Fatalf("copied file = %q, %v", raw, readErr)
	}
	for path, want := range map[string]os.FileMode{full: 0o600, filepath.Dir(full): 0o700} {
		if info, statErr := os.Stat(path); statErr != nil || info.Mode().Perm() != want {
			t.Errorf("%s mode = %v, %v, want %v", path, info, statErr, want)
		}
	}
	entries, err := os.ReadDir(filepath.Dir(full))
	if err != nil || len(entries) != 1 {
		t.Fatalf("assets holds %v, %v, want the copy alone", entries, err)
	}
}

func TestAReadOfAFolderIsRefused(t *testing.T) {
	r := newRig(t, Instance{Name: "gdrive", Kind: connectorstest.KindLinked, Default: AccessRead})
	r.fake.Put(t, "gdrive", "Neublox/a.md", "a")
	r.fake.Put(t, "gdrive", "Neublox/b.md", "b")

	if _, err := r.service.readText(t.Context(), r.agent, "Neublox"); !errors.Is(err, connectorstest.ErrFolder) {
		t.Fatalf("inline read of a folder: err = %v, want connectorstest.ErrFolder", err)
	}
	if _, err := r.service.readTo(t.Context(), r.agent, "Neublox", "all.md"); !errors.Is(err, connectorstest.ErrFolder) {
		t.Fatalf("copy of a folder: err = %v, want connectorstest.ErrFolder", err)
	}
	if _, err := os.Stat(filepath.Join(r.agent.Worktree, "all.md")); err == nil {
		t.Fatal("a folder was copied")
	}
}

func TestAReadPastTheInlineLimitIsRefused(t *testing.T) {
	r := newRig(t, Instance{Name: "gdrive", Kind: connectorstest.KindLinked, Default: AccessRead})
	r.fake.Put(t, "gdrive", "big.txt", strings.Repeat("a", InlineBytes+1))

	_, err := r.service.readText(t.Context(), r.agent, "big.txt")
	if !errors.Is(err, contracts.ErrConnectorTooLarge) {
		t.Fatalf("err = %v, want ErrConnectorTooLarge", err)
	}
}

func TestTheFolderRootIsListedWithoutThePluginNorAJournalEntry(t *testing.T) {
	r := newRig(t, Instance{Name: "gdrive", Kind: connectorstest.KindLinked, Folders: []string{"Neublox", "Karamon"}, Default: AccessRead})
	for range 100 {
		items, err := r.service.list(t.Context(), r.agent, "gdrive", "")
		if err != nil || len(items) != 2 {
			t.Fatalf("List = %+v, %v", items, err)
		}
	}
	if entries := r.journal(t); len(entries) != 0 {
		t.Fatalf("journal holds %d entries, want none", len(entries))
	}
	if runs := r.fake.Ran(); len(runs) != 0 {
		t.Fatalf("the plugin ran: %q", runs)
	}
}

func TestALocalValueThatWouldMisleadTheQuestionIsRefused(t *testing.T) {
	r := newRig(t, Instance{Name: "gdrive", Kind: connectorstest.KindLinked, Default: AccessWrite})
	r.fake.Put(t, "gdrive", "a.md", "x")
	for _, local := range []string{"out.md\nallow", "\u202edm.tuo", "out\u200b.md", "GIT~1/config", "CLAUDE~1/settings.local.json"} {
		if _, err := r.service.write(t.Context(), r.agent, "a.md", local); err == nil {
			t.Errorf("Write from %q succeeded, want a refusal", local)
		}
		if _, err := r.service.readTo(t.Context(), r.agent, "a.md", local); err == nil {
			t.Errorf("ReadTo %q succeeded, want a refusal", local)
		}
	}
	if _, err := r.service.readTo(t.Context(), Caller{}, "a.md", t.TempDir()+"/x\ny"); err == nil {
		t.Fatal("the operator's copy to a path holding a line break succeeded")
	}
}

func TestACopySweepsTheStagingFilesADeadDaemonLeft(t *testing.T) {
	r := newRig(t, Instance{Name: "gdrive", Kind: connectorstest.KindLinked, Default: AccessRead})
	r.fake.Put(t, "gdrive", "a.md", "x")
	stale := filepath.Join(r.agent.Worktree, "out", ".herrscher-drive-0000000000000000")
	fresh := filepath.Join(r.agent.Worktree, "out", ".herrscher-drive-1111111111111111")
	r.worktreeFile(t, "out/.herrscher-drive-0000000000000000", "half")
	r.worktreeFile(t, "out/.herrscher-drive-1111111111111111", "running")
	old := time.Now().Add(-2 * time.Hour)
	if err := os.Chtimes(stale, old, old); err != nil {
		t.Fatal(err)
	}
	if _, err := r.service.readTo(t.Context(), r.agent, "a.md", "out/a.md"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(stale); err == nil {
		t.Fatal("the stale staging file is still there")
	}
	if _, err := os.Stat(fresh); err != nil {
		t.Fatalf("a staging file of a running copy was swept: %v", err)
	}
}

func isNotText(err error) bool {
	_, notText := errors.AsType[*NotTextError](err)
	return notText
}

func TestAReadWithoutAPathRunsOnAnInstanceWithFolders(t *testing.T) {
	r := newRig(t, Instance{Name: "gdrive", Kind: connectorstest.KindLinked, Folders: []string{"Neublox"}, Default: AccessRead})
	r.fake.Put(t, "gdrive", "Neublox/a.md", "x")
	result, err := r.service.Run(t.Context(), r.agent, Request{Operation: "count", Target: "gdrive"})
	if err != nil || result.Scopes || string(result.Data) != "1" {
		t.Fatalf("count = %+v, %v, want the plugin's answer and never the folders", result, err)
	}
	if ran := r.fake.Ran(); len(ran) != 1 || ran[0] != "count" {
		t.Fatalf("the plugin ran %q, want count", ran)
	}
}

func TestEveryPathOfACallIsJournaled(t *testing.T) {
	r := newRig(t, Instance{Name: "gdrive", Kind: connectorstest.KindLinked, Default: AccessWrite})
	r.fake.Put(t, "gdrive", "a.md", "x")
	request := Request{Operation: "move", Target: "gdrive", Paths: map[string]string{"path": "a.md", "dest": "Mon Archive/a.md"}}
	if _, err := r.service.Run(t.Context(), r.agent, request); err != nil {
		t.Fatal(err)
	}
	refused := Request{Operation: "move", Target: "gdrive", Paths: map[string]string{"path": "b.md", "dest": "../out"}}
	if _, err := r.service.Run(t.Context(), r.agent, refused); err == nil {
		t.Fatal("a move out of the instance ran")
	}
	entries := r.journal(t)
	if len(entries) != 2 || !slices.Equal(entries[0].Paths, []string{"a.md", "Mon Archive/a.md"}) || entries[0].Path != "a.md" ||
		!slices.Equal(entries[1].Paths, []string{"b.md", "../out"}) || entries[1].Outcome != OutcomeRefused {
		t.Fatalf("journal = %+v, want every path of the move and of the refusal, each whole", entries)
	}
}

func TestAFamilyNamedLikeAHostFileIsRefused(t *testing.T) {
	for _, family := range []string{"secret", "operator-post"} {
		if err := CheckFamilyFiles(family); !errors.Is(err, ErrFamilyFile) {
			t.Errorf("family %q: CheckFamilyFiles = %v, want ErrFamilyFile", family, err)
		}
	}
	if err := CheckFamilyFiles("drive"); err != nil {
		t.Fatalf("family drive: CheckFamilyFiles = %v", err)
	}
}
