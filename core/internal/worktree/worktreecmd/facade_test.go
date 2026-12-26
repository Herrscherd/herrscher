package worktreecmd_test

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/gitenv/gitenvtest"
	"github.com/Herrscherd/herrscher/core/instance"
	"github.com/Herrscherd/herrscher/core/internal/worktree/worktreecmd"
)

const checkedStep = "account"

type facadeWorld struct {
	out          bytes.Buffer
	materialized map[string]string
	provisioned  map[string]string
	steps        []worktreecmd.MoveStep
	refusal      error
	sent         string
}

func readInto(dst map[string]string, refusal error) func(context.Context, string, io.Reader) error {
	return func(_ context.Context, worktree string, src io.Reader) error {
		sent, err := io.ReadAll(src)
		dst[worktree] = string(sent)
		return errors.Join(err, refusal)
	}
}

func (w *facadeWorld) run(t *testing.T, args ...string) error {
	t.Helper()
	w.out.Reset()
	w.materialized, w.provisioned = make(map[string]string), make(map[string]string)
	return worktreecmd.Facade{
		Messages:         clitext.NewMessages(),
		ValidInstance:    instance.ValidID,
		In:               strings.NewReader(cmp.Or(w.sent, "sent")),
		Out:              &w.out,
		Materialize:      readInto(w.materialized, w.refusal),
		ProvisionServers: readInto(w.provisioned, w.refusal),
		NeedsNoWorktree:  func(op string) bool { return op == checkedStep },
		Move: func(_ context.Context, step worktreecmd.MoveStep) error {
			w.steps = append(w.steps, step)
			return w.refusal
		},
	}.Run(t.Context(), args)
}

func (w *facadeWorld) answer(t *testing.T, args ...string) map[string]any {
	t.Helper()
	if err := w.run(t, args...); err != nil {
		t.Fatalf("worktree %v: %v", args, err)
	}
	var reply map[string]any
	if err := json.Unmarshal(w.out.Bytes(), &reply); err != nil {
		t.Fatalf("worktree %v answered %q: %v", args, w.out.String(), err)
	}
	return reply
}

func TestTheFacadeCreatesAndRemovesASessionWorktree(t *testing.T) {
	repo := gitenvtest.NewRepo(t, "main")
	world := &facadeWorld{}
	named := []string{"--repo", repo, "--name", "s1", "--instance", "inst"}

	if reply := world.answer(t, append([]string{"pre-existing"}, named...)...); reply["preExisting"] != false {
		t.Fatalf("pre-existing = %v, a fresh repository holds no worktree", reply)
	}
	want := filepath.Join(repo, ".herrscher-sessions", "inst", "s1")
	if reply := world.answer(t, append([]string{"create"}, named...)...); reply["path"] != want {
		t.Fatalf("create = %v, want the path %q", reply, want)
	}
	if _, err := os.Stat(want); err != nil {
		t.Fatalf("worktree not on disk: %v", err)
	}
	if reply := world.answer(t, append([]string{"pre-existing"}, named...)...); reply["preExisting"] != true {
		t.Fatalf("pre-existing = %v, want the worktree that was just created", reply)
	}
	if reply := world.answer(t, append([]string{"remove", "--force"}, named...)...); reply["removed"] != true {
		t.Fatalf("remove = %v, want it removed", reply)
	}
	if _, err := os.Stat(want); !os.IsNotExist(err) {
		t.Fatalf("worktree still there: %v", err)
	}
}

func TestTheFacadeNamesTheBranchItCreatedAndDropsIt(t *testing.T) {
	repo := gitenvtest.NewRepo(t, "main")
	world := &facadeWorld{}
	created, ok := world.answer(t, "create", "--repo", repo, "--name", "s1", "--instance", "inst", "--branch", "feat")["created"].(map[string]any)
	if !ok || created["branch"] != "feat" {
		t.Fatalf("created = %v, want the branch feat", created)
	}
	start, ok := created["start"].(string)
	if !ok || start != gitenvtest.Git(t, repo, "rev-parse", "main") {
		t.Fatalf("start = %v, want the tip of main", created["start"])
	}
	world.answer(t, "remove", "--repo", repo, "--name", "s1", "--instance", "inst", "--force")
	if reply := world.answer(t, "drop-branch", "--repo", repo, "--branch", "feat", "--start", start); reply["dropped"] != true {
		t.Fatalf("drop-branch = %v, want the branch dropped", reply)
	}
}

func TestTheFacadeAnswersThatABranchAlreadyExists(t *testing.T) {
	repo := gitenvtest.NewRepo(t, "main")
	gitenvtest.Git(t, repo, "branch", "feat")
	reply := (&facadeWorld{}).answer(t, "create", "--repo", repo, "--name", "s1", "--instance", "inst", "--branch", "feat", "--base", "main")
	if reply["refused"] != "branch_exists" {
		t.Fatalf("create = %v, want the refusal the driving daemon reads", reply)
	}
}

func TestTheFacadeRefusesAnOrderItDoesNotKnow(t *testing.T) {
	err := (&facadeWorld{}).run(t, "frobnicate", "--repo", "/x", "--name", "s")
	if unknown, ok := errors.AsType[*worktreecmd.UnknownOrderError](err); !ok || unknown.Order != "frobnicate" {
		t.Fatalf("err = %v, want the order frobnicate refused", err)
	}
	if err := (&facadeWorld{}).run(t); err == nil {
		t.Fatal("want an error without an order")
	}
	if worktreecmd.IsFacade([]string{"list"}) || worktreecmd.IsFacade(nil) || !worktreecmd.IsFacade([]string{"create"}) {
		t.Fatal("the facade must serve create, and neither list nor a bare worktree")
	}
}

func TestTheFacadeRefusesAnOrderThatDoesNotSayWhatItActsOn(t *testing.T) {
	for _, args := range [][]string{
		{"create", "--repo", "/r"},
		{"pre-existing", "--name", "s"},
		{"remove"},
		{"drop-branch", "--branch", "b"},
		{"move", "--op", "capture", "--instance", "alice"},
	} {
		world := &facadeWorld{}
		if missing, ok := errors.AsType[*worktreecmd.MissingFlagsError](world.run(t, args...)); !ok || missing.Order != args[0] {
			t.Errorf("%v was not refused for its missing flags", args)
		}
	}
}

func TestTheFacadeRefusesAnEmptyOrInvalidInstance(t *testing.T) {
	repo := gitenvtest.NewRepo(t, "main")
	for _, name := range []string{"", "../x"} {
		world := &facadeWorld{}
		err := world.run(t, "create", "--repo", repo, "--name", "s1", "--instance", name)
		if refused, ok := errors.AsType[*worktreecmd.InvalidInstanceError](err); !ok || refused.Instance != name {
			t.Fatalf("instance %q: err = %v, want the invalid instance refusal", name, err)
		}
		text, translated := clitext.NewMessages().ErrorText(i18n.French, err)
		if !translated || !strings.Contains(text, "--instance "+strconv.Quote(name)) {
			t.Fatalf("instance %q: text = %q, want the localized refusal", name, text)
		}
		if err := world.run(t, "move", "--op", checkedStep, "--instance", name); err == nil || len(world.steps) != 0 {
			t.Fatalf("a move for the instance %q ran: %v", name, err)
		}
	}
	if entries, err := os.ReadDir(filepath.Join(repo, ".herrscher-sessions")); err == nil {
		t.Fatalf("a refused create left %v in the repository", entries)
	}
}

func TestTheFacadeHandsWhatItReceivesToTheRightReader(t *testing.T) {
	world := &facadeWorld{}
	if reply := world.answer(t, "materialize", "--worktree", "/wt"); reply["materialized"] != true {
		t.Fatalf("materialize = %v", reply)
	}
	if world.materialized["/wt"] != "sent" || len(world.provisioned) != 0 {
		t.Fatalf("materialized %v and provisioned %v, want the agent files only", world.materialized, world.provisioned)
	}
	if reply := world.answer(t, "materialize", "--worktree", "/wt", "--mcp"); reply["provisioned"] != true {
		t.Fatalf("materialize --mcp = %v", reply)
	}
	if world.provisioned["/wt"] != "sent" || len(world.materialized) != 0 {
		t.Fatalf("materialized %v and provisioned %v, want the servers only", world.materialized, world.provisioned)
	}
}

func TestTheFacadeAnswersNothingWhenTheMaterializationIsRefused(t *testing.T) {
	refusal := errors.New("refused")
	for _, args := range [][]string{{"materialize", "--worktree", "/wt"}, {"materialize", "--worktree", "/wt", "--mcp"}} {
		world := &facadeWorld{refusal: refusal}
		if err := world.run(t, args...); !errors.Is(err, refusal) || world.out.Len() != 0 {
			t.Fatalf("%v = %v and answered %q, want the refusal alone", args, err, world.out.String())
		}
	}
}

func TestTheFacadeMaterializesNothingWithoutAWorktree(t *testing.T) {
	for _, args := range [][]string{{"materialize"}, {"materialize", "--mcp"}} {
		world := &facadeWorld{}
		if err := world.run(t, args...); err == nil {
			t.Fatalf("%v was accepted without a worktree", args)
		}
		if len(world.materialized)+len(world.provisioned) != 0 {
			t.Fatalf("%v reached %v", args, slices.Collect(maps.Keys(world.materialized)))
		}
	}
}

func TestTheFacadeMovesOnlyASessionWorktreeOfTheInstance(t *testing.T) {
	world := &facadeWorld{}
	foreign := []string{"move", "--op", "capture", "--repo", t.TempDir(), "--instance", "alice", "--worktree", t.TempDir()}
	if err := world.run(t, foreign...); !errors.Is(err, worktreecmd.ErrForeignPath) || len(world.steps) != 0 {
		t.Fatalf("err = %v after %v, want ErrForeignPath and no step", err, world.steps)
	}
	repo := filepath.Join(t.TempDir(), "proj")
	owned := filepath.Join(repo, ".herrscher-sessions", "alice", "s1")
	if err := world.run(t, "move", "--op", "apply", "--repo", repo, "--instance", "alice", "--worktree", owned, "--manifest", "{}"); err != nil {
		t.Fatal(err)
	}
	if err := world.run(t, "move", "--op", checkedStep, "--instance", "alice", "--backend", "oak", "--profile", "pro"); err != nil {
		t.Fatal(err)
	}
	want := []worktreecmd.MoveStep{{Op: "apply", Worktree: owned, Manifest: "{}"}, {Op: checkedStep, Backend: "oak", Profile: "pro"}}
	if !slices.Equal(world.steps, want) {
		t.Fatalf("steps = %+v, want %+v", world.steps, want)
	}
}

func TestTheFacadeReadsASwitchBeforeAnotherArgument(t *testing.T) {
	input, err := worktreecmd.ParseFacade(clitext.NewMessages(), []string{"remove", "--force", "extra"})
	if err != nil {
		t.Fatalf("ParseFacade: %v", err)
	}
	if !input.Bool("force") {
		t.Fatalf("--force extra = %v, want force on", input.Args)
	}
}
