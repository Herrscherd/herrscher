package host

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/checkpoint"
	"github.com/Herrscherd/herrscher/core/internal/conversation"
	"github.com/Herrscherd/herrscher/core/internal/state"

	"github.com/Herrscherd/herrscher/core/gitenv"
)

const frameFile = "frame.go"

func gitIn(ctx context.Context, t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := gitenv.Command(ctx, args...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %s: %v", args, out, err)
	}
}

func checkpointRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	ctx := t.Context()
	gitIn(ctx, t, dir, "init", "-q")
	writeFrame(t, dir, "v1\n")
	gitIn(ctx, t, dir, "add", "-A")
	gitIn(ctx, t, dir, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-m", "init")
	return dir
}

func writeFrame(t *testing.T, dir, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, frameFile), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readFrame(t *testing.T, dir string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(dir, frameFile))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func checkpointState(t *testing.T, worktree string) *state.State {
	t.Helper()
	const name = "alpha"
	st, err := state.LoadState(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := st.AddSessionInSlot(state.Session{Person: state.LocalPersonID, Name: name, ChannelID: "chan-" + name, Worktree: worktree}, nil); err != nil {
		t.Fatal(err)
	}
	return st
}

func alphaCheckpointKey(t *testing.T, st *state.State) string {
	t.Helper()
	sess, ok := st.FindSession("alpha")
	if !ok || sess.Incarnation == "" {
		t.Fatal("session alpha has no incarnation to file its checkpoints under")
	}
	return sess.Incarnation
}

func checkpointRegistry(st *state.State, sessions *sessionTable) *cli.Registry {
	reg := cli.NewRegistry(clitext.NewMessages())
	if err := addSessionRepoVerbs(reg, clitext.NewMessages(), fixedLanguage(i18n.English), st, sessions, nil); err != nil {
		panic(err)
	}
	return reg
}

func TestCheckpointsListsMessagesWithTheFilesTheyTouched(t *testing.T) {
	repo := checkpointRepo(t)
	ctx := context.Background()
	checkpoints := &checkpoint.Store{}
	st := checkpointState(t, repo)
	if _, err := checkpoints.Take(ctx, repo, alphaCheckpointKey(t, st), checkpoint.Meta{Turn: "t1", Text: "ajoute une file"}); err != nil {
		t.Fatal(err)
	}
	writeFrame(t, repo, "v2\nv2b\n")
	reg := checkpointRegistry(st, newSessionTable(clitext.NewMessages(), clitext.NewMessages(), nil, nil))

	out, err := dispatchText(ctx, reg, []string{nsSession, verbCheckpoints, "--name", "alpha", "--json"})
	if err != nil {
		t.Fatal(err)
	}
	var views []checkpointView
	if err := json.Unmarshal([]byte(out), &views); err != nil {
		t.Fatalf("not json: %q: %v", out, err)
	}
	if len(views) != 1 || views[0].Index != 1 || views[0].Text != "ajoute une file" || views[0].Turn != "t1" {
		t.Fatalf("views = %+v", views)
	}
	if len(views[0].Files) != 1 || views[0].Files[0].Path != "frame.go" || views[0].Files[0].Added != 2 {
		t.Fatalf("files = %+v", views[0].Files)
	}
}

func TestCheckpointsRefusesASessionWithNoWorktreeWithItsOwnNotice(t *testing.T) {
	st := checkpointState(t, "")
	reg := checkpointRegistry(st, newSessionTable(clitext.NewMessages(), clitext.NewMessages(), nil, nil))

	_, err := reg.Dispatch(context.Background(), []string{nsSession, verbCheckpoints, "--name", "alpha"})
	if !errors.Is(err, errNotCheckpointable) {
		t.Fatalf("err = %v, want the not-checkpointable cause", err)
	}
	noticed, ok := errors.AsType[contracts.NoticeError](err)
	if !ok {
		t.Fatalf("err = %v carries no typed notice: a generic refusal reached the caller", err)
	}
	notice := noticed.Notice()
	if notice.Code != contracts.CodeSessionNotCheckpointable {
		t.Fatalf("notice code = %v, want CodeSessionNotCheckpointable", notice.Code)
	}
	if len(notice.Args) != 1 || fmt.Sprint(notice.Args[0].Value()) != "alpha" {
		t.Fatalf("notice args = %v, want the session name alpha", describeNoticeArgs(notice.Args))
	}
}

func TestSessionNotCheckpointableRendersInTheCallerLanguage(t *testing.T) {
	refusal := &sessionNotCheckpointableError{Name: "alpha"}
	messages := clitext.NewMessages()

	if got, want := refusal.Phrase(messages, i18n.English), `session "alpha" has no checkpoints: it runs in no worktree of its own, is a scratch session, or runs on another host`; got != want {
		t.Errorf("english = %q, want %q", got, want)
	}
	if got, want := refusal.Phrase(messages, i18n.French), "la session « alpha » n'a pas de points de contrôle : elle ne tourne dans aucun worktree propre, est un scratch ou tourne sur un autre hôte"; got != want {
		t.Errorf("french = %q, want %q", got, want)
	}
}

func TestRewindRestoresCodeAndRefusesConversation(t *testing.T) {
	repo := checkpointRepo(t)
	ctx := context.Background()
	checkpoints := &checkpoint.Store{}
	st := checkpointState(t, repo)
	if _, err := checkpoints.Take(ctx, repo, alphaCheckpointKey(t, st), checkpoint.Meta{Turn: "t1", Text: "avant"}); err != nil {
		t.Fatal(err)
	}
	writeFrame(t, repo, "v2\n")
	reg := checkpointRegistry(st, newSessionTable(clitext.NewMessages(), clitext.NewMessages(), nil, nil))

	_, err := reg.Dispatch(ctx, []string{nsSession, verbRewind, "--name", "alpha", "--to", "1", "--what", "both"})
	if err == nil || !strings.Contains(err.Error(), "not available") {
		t.Fatalf("conversation restore must be refused explicitly, err = %v", err)
	}
	if got := readFrame(t, repo); got != "v2\n" {
		t.Fatalf("refused rewind still touched the code: %q", got)
	}

	if _, err := reg.Dispatch(ctx, []string{nsSession, verbRewind, "--name", "alpha", "--to", "1", "--what", "code"}); err != nil {
		t.Fatal(err)
	}
	if got := readFrame(t, repo); got != "v1\n" {
		t.Fatalf("code not restored: %q", got)
	}

	if _, err := reg.Dispatch(ctx, []string{nsSession, verbUndo, "--name", "alpha"}); err != nil {
		t.Fatal(err)
	}
	if got := readFrame(t, repo); got != "v2\n" {
		t.Fatalf("undo did not bring the code back: %q", got)
	}
}

func TestRewindRefusedWhileTurnInFlight(t *testing.T) {
	repo := checkpointRepo(t)
	ctx := context.Background()
	checkpoints := &checkpoint.Store{}
	st := checkpointState(t, repo)
	if _, err := checkpoints.Take(ctx, repo, alphaCheckpointKey(t, st), checkpoint.Meta{Turn: "t1", Text: "avant"}); err != nil {
		t.Fatal(err)
	}
	sessions := newSessionTable(clitext.NewMessages(), clitext.NewMessages(), nil, nil)
	driver := newSessionDriver(clitext.NewMessages(), clitext.NewMessages(), "alpha", nil, nil, nil, io.Discard)
	if !driver.claimTurn() {
		t.Fatal("the fixture must put a turn in flight")
	}
	sessions.register("alpha", driver)
	reg := checkpointRegistry(st, sessions)

	_, err := reg.Dispatch(ctx, []string{nsSession, verbRewind, "--name", "alpha", "--to", "1", "--what", "code"})
	if err == nil || !strings.Contains(err.Error(), "has a turn in progress") {
		t.Fatalf("rewind during a turn must be refused, err = %v", err)
	}
}

type fakeForkHost struct {
	t        *testing.T
	repo     string
	st       *state.State
	restarts []restart
}

type restart struct {
	name, token string
}

type fakeRestarter struct {
	restarts []restart
}

func (f *fakeRestarter) RestartWithResume(name, token string) error {
	f.restarts = append(f.restarts, restart{name: name, token: token})
	return nil
}

func (f *fakeRestarter) RestartBridge(string) error {
	return nil
}

func (f *fakeForkHost) RestartWithResume(name, token string) error {
	f.restarts = append(f.restarts, restart{name: name, token: token})
	return nil
}

func (f *fakeForkHost) CreateCoordinated(ctx context.Context, spec contracts.CreateSession, _, _ string) (contracts.Result, error) {
	dir := filepath.Join(f.t.TempDir(), spec.Name)
	gitIn(ctx, f.t, f.repo, "worktree", "add", "-q", dir, "-b", spec.Name, spec.Base)
	if err := f.st.AddSessionInSlot(state.Session{Person: state.LocalPersonID, Name: spec.Name, ChannelID: "chan-" + spec.Name, Worktree: dir}, nil); err != nil {
		return contracts.Result{}, err
	}
	return contracts.DataResult(spec.Name), nil
}

func (f *fakeForkHost) Close(_ context.Context, _ string, _ bool) (contracts.Result, error) {
	return contracts.Result{}, nil
}

func TestForkCreatesOwnWorktreeAtCheckpointAndLeavesOriginal(t *testing.T) {
	repo := checkpointRepo(t)
	ctx := context.Background()
	checkpoints := &checkpoint.Store{}
	st := checkpointState(t, repo)
	if _, err := checkpoints.Take(ctx, repo, alphaCheckpointKey(t, st), checkpoint.Meta{Turn: "t1", Text: "avant", Conversation: conversation.Start}); err != nil {
		t.Fatal(err)
	}
	writeFrame(t, repo, "v2\n")
	host := &fakeForkHost{t: t, repo: repo, st: st}

	res, err := forkCheckpoint(ctx, clitext.NewMessages(), host, st, checkpoints, nil, contracts.Input{Args: map[string]string{paramName: "alpha", paramTo: "1"}})
	if err != nil {
		t.Fatal(err)
	}
	if out, isForked := res.Data().(forkedCheckpoint); !isForked || out.Name != "alpha-fork" {
		t.Fatalf("fork name = %q", out.Name)
	}
	fork, ok := st.FindSession("alpha-fork")
	if !ok || fork.Worktree == "" || fork.Worktree == repo {
		t.Fatalf("fork has no worktree of its own: %+v", fork)
	}
	if got := readFrame(t, fork.Worktree); got != "v1\n" {
		t.Fatalf("fork not at checkpoint: %q", got)
	}
	if got := readFrame(t, repo); got != "v2\n" {
		t.Fatalf("original session was touched: %q", got)
	}
}

func writeTranscript(t *testing.T, home, dir, token string, uuids ...string) {
	t.Helper()
	var b strings.Builder
	for _, id := range uuids {
		fmt.Fprintf(&b, `{"uuid":%q,"sessionId":%q,"type":"user"}`+"\n", id, token)
	}
	path, err := testConversations(home).TranscriptPath(dir, token)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(b.String()), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestRewindConversationResumesAtTheCheckpointPosition(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	repo := checkpointRepo(t)
	ctx := context.Background()
	checkpoints := &checkpoint.Store{}
	st := checkpointState(t, repo)
	if err := st.SetResumeToken("alpha", "tok-1"); err != nil {
		t.Fatal(err)
	}
	writeTranscript(t, home, repo, "tok-1", "u1", "u2", "u3")
	if _, err := checkpoints.Take(ctx, repo, alphaCheckpointKey(t, st), checkpoint.Meta{Turn: "t1", Text: "avant", Conversation: "u2"}); err != nil {
		t.Fatal(err)
	}
	restarter := &fakeRestarter{}
	reg := checkpointRegistry(st, newSessionTable(clitext.NewMessages(), clitext.NewMessages(), nil, nil))

	if _, err := reg.Dispatch(withRestarter(ctx, restarter), []string{nsSession, verbRewind, "--name", "alpha", "--to", "1", "--what", "conversation"}); err != nil {
		t.Fatal(err)
	}
	if len(restarter.restarts) != 1 || restarter.restarts[0].name != "alpha" || restarter.restarts[0].token == "" || restarter.restarts[0].token == "tok-1" {
		t.Fatalf("rewind must restart alpha on a forked conversation, restarts = %+v", restarter.restarts)
	}
	forked := restarter.restarts[0].token
	forkedPath, err := testConversations(home).TranscriptPath(repo, forked)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(forkedPath)
	if err != nil {
		t.Fatal(err)
	}
	if lines := strings.Count(string(raw), "\n"); lines != 2 || !strings.Contains(string(raw), `"sessionId":"`+forked+`"`) {
		t.Fatalf("forked transcript must stop at u2 under its new id, got %d lines: %s", lines, raw)
	}
	original, err := os.ReadFile(mustTranscript(t, home, repo, "tok-1"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(original), "\n") != 3 {
		t.Fatal("the original transcript must be left untouched")
	}
}

func TestForkCarriesTheConversationToTheCheckpoint(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	repo := checkpointRepo(t)
	ctx := context.Background()
	checkpoints := &checkpoint.Store{}
	st := checkpointState(t, repo)
	if err := st.SetResumeToken("alpha", "tok-1"); err != nil {
		t.Fatal(err)
	}
	writeTranscript(t, home, repo, "tok-1", "u1", "u2", "u3")
	if _, err := checkpoints.Take(ctx, repo, alphaCheckpointKey(t, st), checkpoint.Meta{Turn: "t1", Text: "avant", Conversation: "u1"}); err != nil {
		t.Fatal(err)
	}
	host := &fakeForkHost{t: t, repo: repo, st: st}

	if _, err := forkCheckpoint(ctx, clitext.NewMessages(), host, st, checkpoints, nil, contracts.Input{Args: map[string]string{paramName: "alpha", paramTo: "1"}}); err != nil {
		t.Fatal(err)
	}
	fork, _ := st.FindSession("alpha-fork")
	if len(host.restarts) != 1 || host.restarts[0].name != "alpha-fork" {
		t.Fatalf("the fork must resume its own conversation, restarts = %+v", host.restarts)
	}
	raw, err := os.ReadFile(mustTranscript(t, home, fork.Worktree, host.restarts[0].token))
	if err != nil {
		t.Fatalf("the fork transcript must live in the fork's own project directory: %v", err)
	}
	if strings.Count(string(raw), "\n") != 1 {
		t.Fatalf("the fork must stop at u1, got %q", raw)
	}
}

func TestForkRefusedWhenTheCheckpointHasNoConversationPosition(t *testing.T) {
	repo := checkpointRepo(t)
	ctx := context.Background()
	checkpoints := &checkpoint.Store{}
	st := checkpointState(t, repo)
	if _, err := checkpoints.Take(ctx, repo, alphaCheckpointKey(t, st), checkpoint.Meta{Turn: "t1", Text: "avant"}); err != nil {
		t.Fatal(err)
	}
	host := &fakeForkHost{t: t, repo: repo, st: st}

	_, err := forkCheckpoint(ctx, clitext.NewMessages(), host, st, checkpoints, nil, contracts.Input{Args: map[string]string{paramName: "alpha", paramTo: "1"}})
	if err == nil || !strings.Contains(err.Error(), "nothing was created") {
		t.Fatalf("fork without a conversation position must be refused, err = %v", err)
	}
	if _, ok := st.FindSession("alpha-fork"); ok {
		t.Fatal("a refused fork must not create a session")
	}
}

func TestFormatCheckpointsFollowsTheLanguage(t *testing.T) {
	if got := formatCheckpoints(clitext.NewMessages(), i18n.French, nil); got != "aucun point de contrôle" {
		t.Fatalf("formatCheckpoints(clitext.NewMessages(), fr, none) = %q", got)
	}
	if got := formatCheckpoints(clitext.NewMessages(), i18n.English, nil); got != "no checkpoints" {
		t.Fatalf("formatCheckpoints(clitext.NewMessages(), en, none) = %q", got)
	}
}

func mustTranscript(t *testing.T, home, dir, token string) string {
	t.Helper()
	path, err := testConversations(home).TranscriptPath(dir, token)
	if err != nil {
		t.Fatal(err)
	}
	return path
}

func testConversations(home string) conversation.Store {
	return conversation.Store{Backend: backendfixture.Kind, Home: home}
}

func addSessionRepoVerbs(reg *cli.Registry, cliMessages *clitext.Messages, lang languageSource, store *state.State, sessions *sessionTable, models *ModelDiscovery) error {
	repo, err := sessionRepoCommands(cliMessages, lang, store, "", sessions, models)
	if err != nil {
		return err
	}
	return mountSessionFamily(reg, repo...)
}

func TestHubDispatchForkReceivesTheForker(t *testing.T) {
	reg := cli.NewRegistry(clitext.NewMessages())
	h := testHub(t, &hub{messages: clitext.NewMessages(), cliMessages: clitext.NewMessages(), warnings: io.Discard, reg: reg})
	var failures []error
	hadForker := false
	fork := contracts.Leaf(sessionLeafNames(&failures)(verbFork), contracts.EffectWrite, func(ctx context.Context, _ contracts.Input) (contracts.Result, error) {
		_, hadForker = forkerFrom(ctx)
		return contracts.DataResult("forked"), nil
	}).Bound(sessionSpawnLimit).Reconciled(false)
	if err := reg.MountNative(contracts.Family(cli.TreeName(nsSession, &failures), contracts.RoleMember, fork)); err != nil {
		t.Fatal(err)
	}
	if len(failures) > 0 {
		t.Fatal(failures)
	}
	if _, err := h.Dispatch(WithLocalOperator(context.Background()), []string{"session", "fork"}); err != nil {
		t.Fatal(err)
	}
	if !hadForker {
		t.Fatal("session fork ran without the forker the hub hands it")
	}
}
