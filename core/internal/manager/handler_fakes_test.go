package manager

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/session/home"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
	"github.com/Herrscherd/herrscher/core/internal/worktree"
)

type fakeChannelAdmin struct {
	created     []string
	parents     []string
	archived    []string
	channelKind string
	kinds       map[string]string
	kindErr     error
	idPrefix    string
	archiveErr  error
}

func (f *fakeChannelAdmin) Kind(_ context.Context, id string) (string, error) {
	if f.kindErr != nil {
		return "", f.kindErr
	}
	if k, ok := f.kinds[id]; ok {
		return k, nil
	}
	return f.channelKind, nil
}

func (f *fakeChannelAdmin) CreateUnder(_ context.Context, parentID, name string) (string, error) {
	f.created = append(f.created, name)
	f.parents = append(f.parents, parentID)
	prefix := f.idPrefix
	if prefix == "" {
		prefix = "new-"
	}
	return prefix + name, nil
}

func (f *fakeChannelAdmin) ForumPost(_ context.Context, forumID, name, _ string) (string, error) {
	f.created = append(f.created, "forum:"+name)
	f.parents = append(f.parents, forumID)
	return "post-" + name, nil
}

func (f *fakeChannelAdmin) Archive(_ context.Context, id string) error {
	if f.archiveErr != nil {
		return f.archiveErr
	}
	f.archived = append(f.archived, id)
	return nil
}

func (f *fakeChannelAdmin) ChannelRef(id string) string { return "REF(" + id + ")" }

type bareChannels struct{ *fakeChannelAdmin }

func (bareChannels) ChannelRef(channelID string) string { return channelID }

type fakeSup struct {
	started, stopped []string
	startedCmds      []string
	restarted        []state.Session
	stopErrs         []error
}

func (f *fakeSup) StartWithin(s state.Session, _ time.Duration) error {
	f.started = append(f.started, s.Name)
	f.startedCmds = append(f.startedCmds, s.Cmd)
	return nil
}

func (f *fakeSup) StopWithin(name string, _ time.Duration) error {
	f.stopped = append(f.stopped, name)
	if len(f.stopErrs) > 0 {
		err := f.stopErrs[0]
		f.stopErrs = f.stopErrs[1:]
		return err
	}
	return nil
}

func (f *fakeSup) RestartWithin(s state.Session, grace time.Duration) error {
	f.restarted = append(f.restarted, s)
	if err := f.StopWithin(s.Name, grace); err != nil {
		return err
	}
	return f.StartWithin(s, grace)
}

type fakeWT struct {
	branch       string
	createdRepos []string
	created      []string
	removed      []string
	path         string
	removeErr    error
	createdBase  string
	headBase     string
	unapplied    bool
	notGit       bool
	preExisting  bool
	scratched    []string
	scratchErr   error
	removedScrap []string
	scratchBase  string
	checkoutErr  error
	newBranch    string
	dropped      []worktree.BranchCreation
}

func (f *fakeWT) Checkout(_ context.Context, repo, name, base string) (worktree.Checkout, error) {
	if f.checkoutErr != nil {
		return worktree.Checkout{}, f.checkoutErr
	}
	f.createdRepos = append(f.createdRepos, repo)
	f.created = append(f.created, name)
	f.createdBase = base
	if f.notGit {
		return worktree.Checkout{}, nil
	}
	applied := base
	if base == "" {
		applied = f.headBase
	}
	if f.unapplied {
		applied = ""
	}
	return worktree.Checkout{Path: f.path, Base: applied}, nil
}

func (f *fakeWT) CheckoutBranch(ctx context.Context, repo, name, branch, base string) (worktree.Checkout, error) {
	f.newBranch = branch
	return f.Checkout(ctx, repo, name, base)
}

func (f *fakeWT) DropBranch(_ context.Context, _ string, created worktree.BranchCreation) (bool, error) {
	f.dropped = append(f.dropped, created)
	return true, nil
}

func (f *fakeWT) Path(repo, name string) string {
	return filepath.Join(repo, ".herrscher-sessions", "inst", name)
}

func (f *fakeWT) PreExisting(context.Context, string, string) bool { return f.preExisting }

func (f *fakeWT) Claim(string) (worktree.Claim, error) { return worktree.Claim{}, nil }
func (f *fakeWT) Branch(name string) string            { return "session/inst/" + name }
func (f *fakeWT) BranchAt(context.Context, string) (string, error) {
	if f.branch != "" {
		return f.branch, nil
	}
	return "", errors.New("no git in the fake")
}

func (f *fakeWT) RemoveAt(_ context.Context, _, path string, force bool) error {
	if f.removeErr != nil && !force {
		return f.removeErr
	}
	f.removed = append(f.removed, path)
	return nil
}

func (f *fakeWT) Scratch(root, name string) (string, error) {
	if f.scratchErr != nil {
		return "", f.scratchErr
	}
	f.scratched = append(f.scratched, name)
	p := f.ScratchPath(root, name)
	if err := os.MkdirAll(p, 0o700); err != nil {
		return "", err
	}
	return p, nil
}

func (f *fakeWT) ScratchPath(root, name string) string {
	if f.scratchBase != "" {
		root = f.scratchBase
	}
	return filepath.Join(root, ".herrscher-scratch", name)
}

func (f *fakeWT) RemoveScratchAt(root, path string) error {
	name := filepath.Base(path)
	f.removedScrap = append(f.removedScrap, name)
	return os.RemoveAll(f.ScratchPath(root, name))
}

type fakeForge struct {
	cloneDir string
	cloneErr error
	cloned   []string
}

func (f *fakeForge) Clone(_ context.Context, spec, _ string) (string, error) {
	f.cloned = append(f.cloned, spec)
	if f.cloneErr != nil {
		return "", f.cloneErr
	}
	return f.cloneDir, nil
}

const testInstance = "inst"

func homesOf(needs home.Needs) *home.Desk {
	needs.Messages = clitext.NewMessages()
	return home.New(needs)
}

func newTestHandler(t *testing.T, channelKind string) (*Handler, *fakeChannelAdmin, *fakeSup, *fakeWT, *fakeForge, *state.State) {
	t.Helper()
	d := &fakeChannelAdmin{channelKind: channelKind}
	sup := &fakeSup{}
	wt := &fakeWT{path: t.TempDir(), scratchBase: t.TempDir()}
	fg := &fakeForge{}
	st := state.NewState(t.TempDir() + "/s.json")
	st.ApplyDefaults(nil, "", "")
	st.InstanceID = testInstance
	agents := agent.NewStore(t.TempDir())
	h := NewHandler(clitext.NewMessages(), homesOf(home.Needs{Home: d}), sup, wt, fg, agents, st, nil, noCallGated("agent exposes no permission hook"), t.TempDir(), []string{"chat"}, registrySource(st), transcripts.NewCache(quietLog()))
	launchWorld(h)
	return h, d, sup, wt, fg, st
}

func args(kv ...string) contracts.Input {
	m := make(map[string]string)
	for i := 0; i+1 < len(kv); i += 2 {
		m[kv[i]] = kv[i+1]
	}
	return contracts.Input{Args: m}
}

func speaking(lang i18n.Language) func() i18n.Language {
	return func() i18n.Language { return lang }
}
