package ciloop_test

import (
	"path/filepath"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	contractsforge "github.com/Herrscherd/herrscher-contracts/forge"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/ciloop"
	"github.com/Herrscherd/herrscher/core/internal/forge"
	"github.com/Herrscherd/herrscher/core/internal/forge/forgefake"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const (
	session         = "alpha"
	checksPageLimit = 5
	readLimit       = time.Minute
)

type sequenceEntropy struct{ next byte }

func (e *sequenceEntropy) Read(p []byte) (int, error) {
	for i := range p {
		p[i] = e.next
	}
	e.next++
	return len(p), nil
}

type harness struct {
	t        *testing.T
	st       *state.State
	client   *forgefake.Fake
	messages *clitext.Messages
	loop     *ciloop.Loop

	accept  bool
	hand    func(task string) bool
	tasks   []string
	notices []contracts.Notice
	red     []string
	reds    []ciloop.Red
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	return newHarnessOn(t, stateWithPullRequest(t, t.TempDir()))
}

func newHarnessOn(t *testing.T, st *state.State) *harness {
	t.Helper()
	h := &harness{t: t, st: st, client: &forgefake.Fake{}, messages: clitext.NewMessages(), accept: true}
	h.hand = h.keep
	h.loop = ciloop.New(ciloop.Needs{
		Messages: h.messages,
		Language: func(string) i18n.Language { return i18n.English },
		Sessions: st,
		Seed:     func(_, task string) bool { return h.hand(task) },
		Notify: func(_ string, notice contracts.Notice) bool {
			h.notices = append(h.notices, notice)
			return true
		},
		Red: func(name string, _ contractsforge.PullRequest, red ciloop.Red) {
			h.red = append(h.red, name)
			h.reds = append(h.reds, red)
		},
		Entropy: &sequenceEntropy{next: 0x61},
		Limit:   readLimit,
	})
	return h
}

func stateWithPullRequest(t *testing.T, dir string) *state.State {
	t.Helper()
	st, err := state.LoadState(filepath.Join(dir, "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: session, PullRequest: forgefake.Number, PullRequestState: contracts.PullRequestOpen}, nil); err != nil {
		t.Fatal(err)
	}
	return st
}

func (h *harness) keep(task string) bool {
	h.tasks = append(h.tasks, task)
	return h.accept
}

func (h *harness) pull(head string, checks contracts.ChecksState) contractsforge.PullRequest {
	h.t.Helper()
	return forgefake.PullAt(h.t, head, checks)
}

func (h *harness) record(pull contractsforge.PullRequest) {
	h.t.Helper()
	if err := h.st.RefreshPullRequest(session, forge.NewPullRequestRecord(forgefake.Number, pull)); err != nil {
		h.t.Fatal(err)
	}
}

func (h *harness) observe(pull contractsforge.PullRequest) {
	h.t.Helper()
	h.record(pull)
	h.loop.Observe(h.t.Context(), session, h.client, pull)
}

func (h *harness) nudge() ciloop.Nudge {
	h.t.Helper()
	nudge, ok := h.st.CINudgeOf(session)
	if !ok {
		h.t.Fatal("session alpha missing")
	}
	return nudge
}
