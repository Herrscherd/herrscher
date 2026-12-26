package rewind_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/gitenv"
	"github.com/Herrscherd/herrscher/core/internal/checkpoint"
	"github.com/Herrscherd/herrscher/core/internal/checkpoint/rewind"
	"github.com/Herrscherd/herrscher/core/internal/conversation"
)

const (
	source      = "alpha"
	sourceToken = "tok-1"
	frame       = "frame.txt"
)

var errUnknown = errors.New("no such session")

type resumed struct {
	name, token string
}

type rig struct {
	t         *testing.T
	repo      string
	store     *checkpoint.Store
	sessions  map[string]rewind.Session
	busy      bool
	held      int
	daemon    bool
	forkErr   error
	resumeErr error
	bare      bool
	resumes   []resumed
	discarded []string
	talks     conversation.Store
	desk      *rewind.Desk
}

func newRig(t *testing.T) *rig {
	t.Helper()
	repo := t.TempDir()
	r := &rig{t: t, repo: repo, store: &checkpoint.Store{}, daemon: true, talks: conversation.Store{Backend: backendfixture.Kind, Home: t.TempDir()}}
	r.git(r.t.Context(), "init", "-q")
	r.write(repo, "v1\n")
	r.git(r.t.Context(), "add", "-A")
	r.git(r.t.Context(), "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-m", "init")
	r.sessions = map[string]rewind.Session{source: {Name: source, Key: "inc-alpha", Worktree: repo, Dir: repo, ResumeToken: sourceToken}}
	r.desk = rewind.NewDesk(rewind.Needs{
		Messages:      clitext.NewMessages(),
		Store:         r.store,
		Find:          r.find,
		ClaimIdle:     r.claimIdle,
		Conversations: func(rewind.Session) (conversation.Store, error) { return r.talks, nil },
		Daemon:        func(context.Context) (rewind.Daemon, bool) { return r, r.daemon },
	})
	return r
}

func (r *rig) find(name string) (rewind.Session, error) {
	session, ok := r.sessions[name]
	if !ok {
		return rewind.Session{}, errUnknown
	}
	return session, nil
}

func (r *rig) claimIdle(string) (func(), bool) {
	if r.busy {
		return nil, false
	}
	r.held++
	return func() { r.held-- }, true
}

func (r *rig) Fork(ctx context.Context, _, name, base string) error {
	if r.forkErr != nil {
		return r.forkErr
	}
	fork := rewind.Session{Name: name, Key: "inc-" + name}
	if !r.bare {
		fork.Worktree = filepath.Join(r.t.TempDir(), name)
		fork.Dir = fork.Worktree
		r.git(ctx, "worktree", "add", "-q", fork.Worktree, "-b", name, base)
	}
	r.sessions[name] = fork
	return nil
}

func (r *rig) Discard(_ context.Context, name string) error {
	r.discarded = append(r.discarded, name)
	delete(r.sessions, name)
	return nil
}

func (r *rig) Resume(name, token string) error {
	r.resumes = append(r.resumes, resumed{name: name, token: token})
	return r.resumeErr
}

func (r *rig) git(ctx context.Context, args ...string) {
	r.t.Helper()
	cmd := gitenv.Command(ctx, args...)
	cmd.Dir = r.repo
	if out, err := cmd.CombinedOutput(); err != nil {
		r.t.Fatalf("git %v: %s: %v", args, out, err)
	}
}

func (r *rig) write(dir, content string) {
	r.t.Helper()
	if err := os.WriteFile(filepath.Join(dir, frame), []byte(content), 0o600); err != nil {
		r.t.Fatal(err)
	}
}

func (r *rig) requireFrame(dir, want string) {
	r.t.Helper()
	raw, err := os.ReadFile(filepath.Join(dir, frame))
	if err != nil {
		r.t.Fatal(err)
	}
	if string(raw) != want {
		r.t.Fatalf("the worktree holds %q, want %q", raw, want)
	}
}

func (r *rig) take(text string) {
	r.t.Helper()
	if err := r.desk.Take(r.t.Context(), r.sessions[source], "turn of "+text, text); err != nil {
		r.t.Fatal(err)
	}
}

func (r *rig) hush() {
	silent := r.sessions[source]
	silent.ResumeToken = ""
	r.sessions[source] = silent
}

func (r *rig) says(messages ...string) {
	r.t.Helper()
	var lines strings.Builder
	for _, id := range messages {
		fmt.Fprintf(&lines, `{"uuid":%q,"sessionId":%q,"type":"user"}`+"\n", id, sourceToken)
	}
	path := r.transcript(r.repo, sourceToken)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		r.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(lines.String()), 0o600); err != nil {
		r.t.Fatal(err)
	}
}

func (r *rig) transcript(dir, token string) string {
	r.t.Helper()
	path, err := r.talks.TranscriptPath(dir, token)
	if err != nil {
		r.t.Fatal(err)
	}
	return path
}

func (r *rig) requireSaid(dir, token string, want int) {
	r.t.Helper()
	raw, err := os.ReadFile(r.transcript(dir, token))
	if err != nil {
		r.t.Fatal(err)
	}
	if got := strings.Count(string(raw), "\n"); got != want {
		r.t.Fatalf("the conversation %s holds %d messages, want %d: %s", token, got, want, raw)
	}
	if !strings.Contains(string(raw), `"sessionId":"`+token+`"`) {
		r.t.Fatalf("the conversation does not bear its own identifier %s: %s", token, raw)
	}
}

func (r *rig) requireResumed(name string) string {
	r.t.Helper()
	if len(r.resumes) != 1 || r.resumes[0].name != name {
		r.t.Fatalf("resumed %+v, want %s alone", r.resumes, name)
	}
	return r.resumes[0].token
}

func (r *rig) requireFreed() {
	r.t.Helper()
	if r.held != 0 {
		r.t.Fatalf("the session is still held %d times", r.held)
	}
}

func (r *rig) requirePosition(want string) {
	r.t.Helper()
	points, err := r.desk.Points(r.t.Context(), source)
	if err != nil {
		r.t.Fatal(err)
	}
	if len(points) != 1 || points[0].Conversation != want {
		r.t.Fatalf("points = %+v, want one at the message %s", points, want)
	}
}
