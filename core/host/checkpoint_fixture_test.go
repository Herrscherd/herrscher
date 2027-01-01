package host

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/conversation"
	"github.com/Herrscherd/herrscher/core/internal/session/turn"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const alphaToken = "tok-1"

type relaunch struct {
	name, token string
}

type checkpointFixture struct {
	t          *testing.T
	repo       string
	talks      conversation.Store
	st         *state.State
	sessions   *sessionTable
	hub        *hub
	reg        *cli.Registry
	warnings   *bytes.Buffer
	relaunches []relaunch
}

func newCheckpointFixture(t *testing.T) *checkpointFixture {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	repo := t.TempDir()
	gitIn(t.Context(), t, repo, "init", "-q")
	writeFrame(t, repo, "v1\n")
	gitIn(t.Context(), t, repo, "add", "-A")
	gitIn(t.Context(), t, repo, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-m", "init")
	st, err := state.LoadState(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	messages := clitext.NewMessages()
	f := &checkpointFixture{
		t:        t,
		repo:     repo,
		talks:    conversation.Store{Backend: backendfixture.Kind, Home: home},
		st:       st,
		sessions: newSessionTable(tableNeeds{messages: messages}),
		reg:      cli.NewRegistry(messages),
		warnings: &bytes.Buffer{},
	}
	f.addSession("alpha", repo)
	f.hub = testHub(t, hubNeeds{store: st, sessions: f.sessions, warnings: f.warnings})
	commands, err := sessionRepoCommands(messages, fixedLanguage(i18n.English), st, newRewindDesk(st, f.sessions, nil, f), newBackstage(st, "", nil))
	if err != nil {
		t.Fatal(err)
	}
	if err := mountSessionFamily(f.reg, commands...); err != nil {
		t.Fatal(err)
	}
	return f
}

func (f *checkpointFixture) addSession(name, worktree string) {
	f.t.Helper()
	session := state.Session{Person: authz.LocalPersonID, Name: name, ChannelID: "chan-" + name, Worktree: worktree}
	if err := f.st.AddSessionInSlot(session, nil); err != nil {
		f.t.Fatal(err)
	}
}

func (f *checkpointFixture) addSessionIn(name string) string {
	f.t.Helper()
	worktree := filepath.Join(f.t.TempDir(), name)
	gitIn(f.t.Context(), f.t, f.repo, "worktree", "add", "-q", worktree, "-b", "work/"+name)
	f.addSession(name, worktree)
	return worktree
}

func (f *checkpointFixture) rename(from, to string) {
	f.t.Helper()
	if err := f.st.RenameSession(from, to); err != nil {
		f.t.Fatal(err)
	}
}

func (f *checkpointFixture) takeAlpha(text string) {
	f.t.Helper()
	sess, ok := f.st.FindSession("alpha")
	if !ok {
		f.t.Fatal("no session alpha to take a checkpoint of")
	}
	f.hub.records.takeCheckpoint(f.t.Context(), sess, turn.NewID(), text)
	if f.warnings.Len() > 0 {
		f.t.Fatalf("taking a checkpoint of alpha warned: %s", f.warnings)
	}
}

func (f *checkpointFixture) run(args ...string) (string, error) {
	f.t.Helper()
	return dispatchText(f.t.Context(), f.reg, append([]string{nsSession}, args...))
}

type listedCheckpoint struct {
	Index int    `json:"index"`
	Text  string `json:"text"`
	Files []struct {
		Path  string `json:"path"`
		Added int    `json:"added"`
	} `json:"files"`
}

func (f *checkpointFixture) list(name string) []listedCheckpoint {
	f.t.Helper()
	out, err := f.run("checkpoints", "--name", name, "--json")
	if err != nil {
		f.t.Fatal(err)
	}
	var listed []listedCheckpoint
	if err := json.Unmarshal([]byte(out), &listed); err != nil {
		f.t.Fatalf("not json: %q: %v", out, err)
	}
	return listed
}

func (f *checkpointFixture) says(messages ...string) {
	f.t.Helper()
	if err := f.st.SetResumeToken("alpha", alphaToken); err != nil {
		f.t.Fatal(err)
	}
	var lines strings.Builder
	for _, id := range messages {
		fmt.Fprintf(&lines, `{"uuid":%q,"sessionId":%q,"type":"user"}`+"\n", id, alphaToken)
	}
	path := f.transcript(f.repo, alphaToken)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(lines.String()), 0o600); err != nil {
		f.t.Fatal(err)
	}
}

func (f *checkpointFixture) transcript(dir, token string) string {
	f.t.Helper()
	path, err := f.talks.TranscriptPath(dir, token)
	if err != nil {
		f.t.Fatal(err)
	}
	return path
}

func (f *checkpointFixture) requireRelaunched(name, dir string, messages int) {
	f.t.Helper()
	if len(f.relaunches) != 1 || f.relaunches[0].name != name || f.relaunches[0].token == alphaToken {
		f.t.Fatalf("relaunched %+v, want %s alone on a conversation of its own", f.relaunches, name)
	}
	raw, err := os.ReadFile(f.transcript(dir, f.relaunches[0].token))
	if err != nil {
		f.t.Fatal(err)
	}
	if got := strings.Count(string(raw), "\n"); got != messages {
		f.t.Fatalf("%s resumes on %d messages, want %d: %s", name, got, messages, raw)
	}
}

func (f *checkpointFixture) CreateCoordinated(ctx context.Context, spec gateway.CreateSession, _, _ string) (contracts.Result, error) {
	worktree := filepath.Join(f.t.TempDir(), spec.Name)
	gitIn(ctx, f.t, f.repo, "worktree", "add", "-q", worktree, "-b", spec.Name, spec.Base)
	f.addSession(spec.Name, worktree)
	return contracts.DataResult(spec.Name), nil
}

func (f *checkpointFixture) Close(_ context.Context, name string, _ bool) (contracts.Result, error) {
	_, err := f.st.RemoveSession(name)
	return contracts.Result{}, err
}

func (f *checkpointFixture) RestartWithResume(name, token string) error {
	f.relaunches = append(f.relaunches, relaunch{name: name, token: token})
	return nil
}
