package worktreecmd_test

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/worktree/worktreecmd"
)

const alphaInventory = `{"worktrees":[{"host":"","path":"/srv/alpha/work/.herrscher-sessions/ab12/s1","repo":"/srv/alpha/work","session":null,"missing":false,"broken":false,"branch":"session/s1","base":"main","head":"c0ffee","dirty":false,"merged":false,"baseStale":false}],"unreachable":["gamma"]}`

type noHosts struct{}

func (noHosts) Names() []string { return nil }

func (noHosts) List(context.Context, string, []string) ([]byte, error) {
	return nil, errors.New("no declared host")
}

func (noHosts) RemoveAt(context.Context, string, string, string, bool) error {
	return errors.New("no declared host")
}

type fakeHosts struct {
	mu      sync.Mutex
	answers map[string]string
	down    map[string]bool
	asked   []string
	removed []string
}

func (f *fakeHosts) Names() []string {
	return slices.Sorted(maps.Keys(f.answers))
}

func (f *fakeHosts) List(_ context.Context, host string, _ []string) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.asked = append(f.asked, host)
	if f.down[host] {
		return nil, errors.New("no route to " + host)
	}
	return []byte(f.answers[host]), nil
}

func (f *fakeHosts) RemoveAt(_ context.Context, host, _, path string, _ bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.removed = append(f.removed, host+" "+path)
	return nil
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
	if host := worktrees[0].(map[string]any)["host"]; host != "alpha" {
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
	if !slices.Equal(hosts.removed, []string{"alpha " + path}) {
		t.Fatalf("removed %v, want the worktree on alpha", hosts.removed)
	}
}

func anyStrings(value any) []string {
	list, _ := value.([]any)
	var out []string
	for _, item := range list {
		text, _ := item.(string)
		out = append(out, text)
	}
	return out
}
