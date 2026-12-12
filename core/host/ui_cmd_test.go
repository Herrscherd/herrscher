package host

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"testing/fstest"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func uiTestProfiles(t *testing.T) uiProfiles {
	t.Helper()
	dir := t.TempDir()
	store, err := state.LoadState(dir + "/state.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, person := range []string{"alex", "sam"} {
		if err := store.AddPerson(state.Person{ID: person, Identities: []string{"chat:" + person}}); err != nil {
			t.Fatal(err)
		}
	}
	return uiProfiles{dir: dir + "/" + uiProfilesDir, store: store}
}

func uiProfileOf(ctx context.Context, t *testing.T, profiles uiProfiles) string {
	t.Helper()
	text, err := cli.Plain(profiles.get(ctx, contracts.Input{}))
	if err != nil {
		t.Fatalf("get = %v", err)
	}
	return text
}

func TestEachPersonKeepsTheirOwnInterfaceProfile(t *testing.T) {
	profiles := uiTestProfiles(t)
	alex := contracts.WithPrincipal(context.Background(), "chat:alex")
	sam := contracts.WithPrincipal(context.Background(), "chat:sam")
	if _, err := profiles.set(alex, contracts.Input{Args: map[string]string{uiProfileParam: `{"theme":"dark"}`}}); err != nil {
		t.Fatalf("set = %v", err)
	}
	if got := uiProfileOf(alex, t, profiles); got != `{"theme":"dark"}` {
		t.Fatalf("alex reads %q, want the profile alex saved", got)
	}
	if got := uiProfileOf(sam, t, profiles); got != "" {
		t.Fatalf("sam reads %q, want no profile", got)
	}
	if _, err := profiles.reset(alex, contracts.Input{}); err != nil {
		t.Fatalf("reset = %v", err)
	}
	if got := uiProfileOf(alex, t, profiles); got != "" {
		t.Fatalf("alex reads %q after reset, want no profile", got)
	}
	if _, err := profiles.reset(alex, contracts.Input{}); err != nil {
		t.Fatalf("a second reset = %v, want nil", err)
	}
}

func TestTheLocalSocketKeepsTheProfileOfTheLocalPerson(t *testing.T) {
	profiles := uiTestProfiles(t)
	if _, err := profiles.set(withLocalPrincipal(context.Background()), contracts.Input{Args: map[string]string{uiProfileParam: `[1]`}}); err != nil {
		t.Fatalf("set = %v", err)
	}
	if got := uiPersonOf(profiles.store, authz.Principal{ID: authz.LocalPrincipal}); got != state.LocalPersonID {
		t.Fatalf("the local socket is %q, want %q", got, state.LocalPersonID)
	}
	if got := uiProfileOf(withLocalPrincipal(context.Background()), t, profiles); got != `[1]` {
		t.Fatalf("the local socket reads %q, want its profile", got)
	}
}

func TestInterfaceProfilesRefuseWhatTheyCannotKeep(t *testing.T) {
	profiles := uiTestProfiles(t)
	cases := []struct {
		name    string
		caller  string
		profile string
		want    error
	}{
		{"caller linked to no person", "chat:nobody", `{}`, errUIProfileNoPerson},
		{"not JSON", "chat:alex", `{theme`, errUIProfileNotJSON},
		{"too large", "chat:alex", `"` + strings.Repeat("a", uiProfileMaxBytes) + `"`, errUIProfileTooLarge},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := contracts.WithPrincipal(context.Background(), tc.caller)
			if _, err := profiles.set(ctx, contracts.Input{Args: map[string]string{uiProfileParam: tc.profile}}); !errors.Is(err, tc.want) {
				t.Fatalf("set = %v, want %v", err, tc.want)
			}
		})
	}
	if _, err := profiles.get(contracts.WithPrincipal(context.Background(), "chat:nobody"), contracts.Input{}); !errors.Is(err, errUIProfileNoPerson) {
		t.Fatalf("get by an unlinked caller = %v, want %v", err, errUIProfileNoPerson)
	}
}

func uiTestPlugin(t *testing.T, kind string, verb []string) contracts.Plugin {
	t.Helper()
	declaration, err := json.Marshal(contracts.UIDeclaration{Widgets: []contracts.UIWidget{{
		ID: kind + ".count", Title: kind + ".count",
		Root: contracts.UIBlock{Type: contracts.BlockStat, Bind: &contracts.UIBinding{Verb: verb}},
	}}})
	if err != nil {
		t.Fatal(err)
	}
	catalog := []byte(`[{"id":"` + kind + `.count","other":"count"}]`)
	return contracts.Plugin{
		Manifest: contracts.Manifest{Kind: kind},
		Catalog:  fstest.MapFS{"en.json": {Data: catalog}, "fr.json": {Data: catalog}},
		UI:       fstest.MapFS{contracts.UIDeclarationFile: {Data: declaration}},
	}
}

func TestUIContributionsLeaveOutAnInterfaceBoundToAVerbItMayNotRead(t *testing.T) {
	noop := func(context.Context, contracts.Input) (contracts.Result, error) { return contracts.Result{}, nil }
	cmds := []contracts.Cmd{
		contracts.New("album", "count").Reads().Do(noop),
		contracts.New("album", "wipe").Do(noop),
		contracts.New("health").Reads().Do(noop),
		contracts.New("other", "count").Reads().Do(noop),
	}
	contributed := func(path []string) bool { return path[0] != "health" }
	plugins := []contracts.Plugin{
		uiTestPlugin(t, "album", []string{"album", "count"}),
		uiTestPlugin(t, "shared", []string{"health"}),
		uiTestPlugin(t, "writer", []string{"album", "wipe"}),
		uiTestPlugin(t, "thief", []string{"other", "count"}),
		{Manifest: contracts.Manifest{Kind: "plain"}},
	}
	got := uiContributionsOf(cmds, contributed, plugins, slog.New(slog.DiscardHandler))
	kinds := make([]string, 0, len(got))
	for index := range got {
		kinds = append(kinds, got[index].Kind)
	}
	if strings.Join(kinds, ",") != "album,shared" {
		t.Fatalf("contributions = %v, want album and shared only", kinds)
	}
}
