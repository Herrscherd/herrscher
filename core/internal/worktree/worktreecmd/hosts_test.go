package worktreecmd_test

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/worktree"
	"github.com/Herrscherd/herrscher/core/internal/worktree/worktreecmd"
)

const alphaInventory = `{"worktrees":[{"host":"","path":"/srv/alpha/work/.herrscher-sessions/ab12/s1","repo":"/srv/alpha/work","session":null,"missing":false,"broken":false,"branch":"session/s1","base":"main","head":"c0ffee","dirty":false,"merged":false,"baseStale":false}],"unreachable":["gamma"]}`

type noHosts struct{}

func (noHosts) Names() []string { return nil }

func (noHosts) List(context.Context, string, worktree.Holdings) ([]byte, error) {
	return nil, errors.New("no declared host")
}

func (noHosts) Discard(context.Context, string, worktree.Holdings, string, bool) error {
	return errors.New("no declared host")
}

type fakeHosts struct {
	mu        sync.Mutex
	answers   map[string]string
	down      map[string]bool
	asked     []string
	discarded []string
	refusal   error
	held      []worktree.Occupant
}

func (f *fakeHosts) Names() []string {
	return slices.Sorted(maps.Keys(f.answers))
}

func (f *fakeHosts) List(_ context.Context, host string, held worktree.Holdings) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.held = held.Occupants
	f.asked = append(f.asked, host)
	if f.down[host] {
		return nil, errors.New("no route to " + host)
	}
	return []byte(f.answers[host]), nil
}

func (f *fakeHosts) Discard(_ context.Context, host string, held worktree.Holdings, path string, force bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.held = held.Occupants
	f.discarded = append(f.discarded, host+" "+path+" "+strconv.FormatBool(force))
	return f.refusal
}

func textOf(t *testing.T, registry *cli.Registry, line string) string {
	t.Helper()
	result, err := registry.Dispatch(t.Context(), append([]string{worktreecmd.FamilyName}, strings.Fields(line)...))
	if err != nil {
		t.Fatalf("worktree %s: %v", line, err)
	}
	out, err := cli.Render(clitext.NewMessages(), result, nil, false, i18n.English)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestListNamesTheUnreachableHostAndKeepsTheOthers(t *testing.T) {
	hosts := &fakeHosts{answers: map[string]string{"alpha": alphaInventory, "beta": ""}, down: map[string]bool{"beta": true}}
	registry := registryWithHosts(t, newSingleRepository(t), &fakeRules{}, hosts)

	view := answer(t, registry, "list")
	if got := anyStrings(view["unreachable"]); !slices.Equal(got, []string{"beta"}) {
		t.Fatalf("unreachable = %v, want [beta]", got)
	}
	worktrees, ok := view["worktrees"].([]any)
	if !ok || len(worktrees) != 1 {
		t.Fatalf("worktrees = %v, want the one of alpha", view["worktrees"])
	}
	if host := fieldOf(worktrees[0], "host"); host != "alpha" {
		t.Fatalf("host = %v, want alpha", host)
	}
}

func TestListDoesNotAskTheHostsOfAHost(t *testing.T) {
	hosts := &fakeHosts{answers: map[string]string{"alpha": alphaInventory}}
	registry := registryWithHosts(t, newSingleRepository(t), &fakeRules{}, hosts)

	view := answer(t, registry, "list")
	if !slices.Equal(hosts.asked, []string{"alpha"}) {
		t.Fatalf("asked %v, want only the declared host", hosts.asked)
	}
	if _, named := view["unreachable"]; named {
		t.Fatalf("the unreachable hosts of alpha leaked into the answer: %v", view["unreachable"])
	}
}

func TestListTextNamesTheHostOfEachWorktreeAndTheUnreachableOnes(t *testing.T) {
	hosts := &fakeHosts{answers: map[string]string{"alpha": alphaInventory, "beta": ""}, down: map[string]bool{"beta": true}}
	registry := registryWithHosts(t, newSingleRepository(t), &fakeRules{}, hosts)

	out := textOf(t, registry, "list")
	if !strings.Contains(out, "alpha /srv/alpha/work/.herrscher-sessions/ab12/s1 session/s1") {
		t.Fatalf("the worktree of alpha is not named with its host:\n%s", out)
	}
	if !strings.Contains(out, "unreachable hosts: beta") {
		t.Fatalf("the unreachable host is not named:\n%s", out)
	}
}

func TestDeleteOnAHostGoesThroughTheHosts(t *testing.T) {
	hosts := &fakeHosts{answers: map[string]string{"alpha": alphaInventory}}
	registry := registryWithHosts(t, newSingleRepository(t), &fakeRules{}, hosts)
	path := "/srv/alpha/work/.herrscher-sessions/ab12/s1"

	requireAnswer(t, answer(t, registry, "delete --host=alpha --path="+path), `{"deleted":true,"path":"`+path+`"}`)
	if !slices.Equal(hosts.discarded, []string{"alpha " + path + " false"}) {
		t.Fatalf("discarded %v, want the worktree on alpha without force", hosts.discarded)
	}
}

func TestDeleteOnAHostReturnsTheRefusalOfTheHost(t *testing.T) {
	refusal := &worktree.RefusedError{Refusal: worktree.RefusedUncommitted, Subject: "/srv/alpha/work/.herrscher-sessions/ab12/s1"}
	hosts := &fakeHosts{answers: map[string]string{"alpha": alphaInventory}, refusal: refusal}
	registry := registryWithHosts(t, newSingleRepository(t), &fakeRules{}, hosts)

	_, err := run(t, registry, "delete --host=alpha --path="+refusal.Subject)
	want := "worktree " + refusal.Subject + " has uncommitted changes"
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("err = %v, want the refusal of the catalog %q", err, want)
	}
}

func TestListDropsTheEntriesOfAHostThatAreNotTrusted(t *testing.T) {
	reply := `{"worktrees":[` +
		`{"path":"relative/s1","repo":"/srv/alpha/work","branch":"session/s1"},` +
		`{"path":"/srv/alpha/work/.herrscher-sessions/ab12/s2","repo":"/srv/alpha/work","branch":"session/s2\u001b[2J"},` +
		`{"path":"/srv/alpha/work/.herrscher-sessions/ab12/s3","repo":"/srv/alpha/work","branch":"session/s3","base":"main\nx"},` +
		`{"path":"/srv/alpha/work/.herrscher-sessions/ab12/s5","repo":"/srv/alpha/work","branch":"session/s5","session":"s5\u0007"},` +
		`{"path":"/srv/alpha/work/.herrscher-sessions/ab12/s6","repo":"/srv/alpha/work","branch":"session/s6","head":"c0\u0007"},` +
		`{"path":"/srv/alpha/work/.herrscher-sessions/ab12/s4","repo":"/srv/alpha/work","branch":"session/s4","base":"main"}` +
		`]}`
	hosts := &fakeHosts{answers: map[string]string{"alpha": reply}}
	registry := registryWithHosts(t, newSingleRepository(t), &fakeRules{}, hosts)

	worktrees, ok := answer(t, registry, "list")["worktrees"].([]any)
	if !ok || len(worktrees) != 1 {
		t.Fatalf("worktrees = %v, want only the trusted entry", worktrees)
	}
	if path := fieldOf(worktrees[0], "path"); path != "/srv/alpha/work/.herrscher-sessions/ab12/s4" {
		t.Fatalf("kept %v, want s4", path)
	}
}

func fieldOf(entry any, field string) any {
	fields, ok := entry.(map[string]any)
	if !ok {
		return nil
	}
	return fields[field]
}

func anyStrings(value any) []string {
	list, ok := value.([]any)
	if !ok {
		return nil
	}
	var out []string
	for _, item := range list {
		if text, isText := item.(string); isText {
			out = append(out, text)
		}
	}
	return out
}

func TestAHostIsToldOnlyTheSessionsPlacedOnIt(t *testing.T) {
	workspace := newSingleRepository(t)
	workspace.occupants = []worktree.Occupant{
		{Session: "there", Path: "/srv/alpha/work/.herrscher-sessions/ab12/s1", Host: "alpha"},
		{Session: "elsewhere", Path: "/srv/beta/work/.herrscher-sessions/ab12/s2", Host: "beta"},
	}
	want := []worktree.Occupant{{Session: "there", Path: "/srv/alpha/work/.herrscher-sessions/ab12/s1"}}
	for _, line := range []string{"list", "delete --host=alpha --path=/srv/alpha/work/.herrscher-sessions/ab12/s1"} {
		hosts := &fakeHosts{answers: map[string]string{"alpha": alphaInventory}}
		answer(t, registryWithHosts(t, workspace, &fakeRules{}, hosts), line)
		if !slices.Equal(hosts.held, want) {
			t.Errorf("%s told alpha %+v, want %+v", line, hosts.held, want)
		}
	}
}
