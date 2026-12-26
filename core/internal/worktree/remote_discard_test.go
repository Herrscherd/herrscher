package worktree

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"

	"github.com/Herrscherd/herrscher/core/clitext"
)

const discardedPath = "/srv/work/proj/.herrscher-sessions/inst/s1"

type capturingCommander struct {
	reply string
	input string
}

func newCapturingCommander(t *testing.T, reply string) *capturingCommander {
	t.Helper()
	return &capturingCommander{reply: reply, input: filepath.Join(t.TempDir(), "request.json")}
}

func (c *capturingCommander) Command(ctx context.Context, _ string, _ ...string) *exec.Cmd {
	return exec.CommandContext(ctx, "sh", "-c", "cat > '"+c.input+"'; printf '%s' '"+c.reply+"'")
}

func (c *capturingCommander) Describe() string { return "fake" }

func (c *capturingCommander) request(t *testing.T, into any) {
	t.Helper()
	raw, err := os.ReadFile(c.input)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, into); err != nil {
		t.Fatalf("the request is not JSON: %v\n%s", err, raw)
	}
}

func TestDiscardReadsEveryRefusalOfTheHostAsTheSameRefusal(t *testing.T) {
	for _, refusal := range []Refusal{RefusedOccupied, RefusedWorktreePath, RefusedBrokenWorktree, RefusedOrphanCommit, RefusedUncommitted, RefusedReserved} {
		reply := `{"refused":"` + string(refusal) + `","about":"` + discardedPath + `"}`
		remote := NewRemote(clitext.NewMessages(), newCapturingCommander(t, reply), "hs", "inst")
		err := remote.Discard(context.Background(), []string{"/srv/work/proj"}, nil, discardedPath, false)
		refused, ok := errors.AsType[*RefusedError](err)
		if !ok || refused.Refusal != refusal || refused.Subject != discardedPath {
			t.Fatalf("refusal %q came back as %v, want the same refusal about the path", refusal, err)
		}
	}
}

func TestDiscardRefusesAnUnknownRefusalAsAnUnreadableReply(t *testing.T) {
	reply := `{"refused":"the branch is merged","about":"` + discardedPath + `"}`
	remote := NewRemote(clitext.NewMessages(), newCapturingCommander(t, reply), "hs", "inst")
	err := remote.Discard(context.Background(), []string{"/srv/work/proj"}, nil, discardedPath, false)
	if err == nil {
		t.Fatal("an unknown refusal was taken for a success")
	}
	if _, refused := errors.AsType[*RefusedError](err); refused {
		t.Fatalf("an unknown refusal was taken for a known one: %v", err)
	}
}

func TestDiscardRefusesAnEmptyReplyAsAnUnreadableOne(t *testing.T) {
	remote := NewRemote(clitext.NewMessages(), newCapturingCommander(t, `{}`), "hs", "inst")
	if err := remote.Discard(context.Background(), []string{"/srv/work/proj"}, nil, discardedPath, false); err == nil {
		t.Fatal("an empty reply was taken for a removal")
	}
}

func TestDiscardAcceptsARemoval(t *testing.T) {
	remote := NewRemote(clitext.NewMessages(), newCapturingCommander(t, `{"removed":true}`), "hs", "inst")
	if err := remote.Discard(context.Background(), []string{"/srv/work/proj"}, nil, discardedPath, false); err != nil {
		t.Fatal(err)
	}
}

func TestDiscardSendsThePathAndTheSessionsPlacedOnTheHost(t *testing.T) {
	commander := newCapturingCommander(t, `{"removed":true}`)
	occupants := []Occupant{{Session: "s1", Path: discardedPath, Archived: true}}
	remote := NewRemote(clitext.NewMessages(), commander, "hs", "inst")
	if err := remote.Discard(context.Background(), []string{"/srv/work/proj"}, occupants, discardedPath, true); err != nil {
		t.Fatal(err)
	}
	var sent DiscardRequest
	commander.request(t, &sent)
	if !slices.Equal(sent.Repos, []string{"/srv/work/proj"}) || sent.Path != discardedPath || !sent.Force {
		t.Fatalf("request = %+v, want the repos, the path and force", sent)
	}
	if !slices.Equal(sent.Occupants, []OccupantRequest{{Session: "s1", Path: discardedPath, Archived: true}}) {
		t.Fatalf("occupants = %+v, want the session placed on the host", sent.Occupants)
	}
}

func TestListWorktreesSendsTheSessionsPlacedOnTheHost(t *testing.T) {
	commander := newCapturingCommander(t, `{"worktrees":[]}`)
	occupants := []Occupant{{Session: "s1", Path: discardedPath}}
	remote := NewRemote(clitext.NewMessages(), commander, "hs", "inst")
	if _, err := remote.ListWorktrees(context.Background(), []string{"/srv/work/proj"}, occupants); err != nil {
		t.Fatal(err)
	}
	var sent InventoryRequest
	commander.request(t, &sent)
	if !slices.Equal(sent.Occupants, []OccupantRequest{{Session: "s1", Path: discardedPath}}) {
		t.Fatalf("occupants = %+v, want the session placed on the host", sent.Occupants)
	}
}

func TestOccupantsOnKeepsOnlyTheSessionsPlacedOnTheHost(t *testing.T) {
	workspaces := &fakeWorkspaces{root: "/srv/work", occupants: []Occupant{
		{Session: "here", Path: "/srv/a", Host: "alpha"},
		{Session: "local", Path: "/srv/b"},
		{Session: "old", Path: "/srv/c", Host: "alpha", Archived: true},
		{Session: "other", Path: "/srv/d", Host: "beta"},
	}}
	inventory := NewInventory(InventoryNeeds{Workspaces: workspaces, Checkouts: NewWorktreer(clitext.NewMessages(), "inst"), Log: slog.Default()})
	want := []Occupant{{Session: "here", Path: "/srv/a"}, {Session: "old", Path: "/srv/c", Archived: true}}
	if got := inventory.OccupantsOn("alpha"); !slices.Equal(got, want) {
		t.Fatalf("OccupantsOn(alpha) = %+v, want %+v", got, want)
	}
}
