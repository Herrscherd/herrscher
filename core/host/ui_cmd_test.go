package host

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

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
	return newUIProfiles(filepath.Join(dir, uiProfilesDir), store)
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

func uiContributionKinds(cmds []contracts.Cmd, plugins []contracts.Plugin) string {
	got := uiContributionsOf(cmds, plugins, slog.New(slog.DiscardHandler))
	kinds := make([]string, 0, len(got))
	for index := range got {
		kinds = append(kinds, got[index].Kind)
	}
	return strings.Join(kinds, ",")
}

func uiNoop(context.Context, contracts.Input) (contracts.Result, error) {
	return contracts.Result{}, nil
}

func TestUIContributionsKeepAnInterfaceBoundToItsOwnOrASharedReadVerb(t *testing.T) {
	cmds := []contracts.Cmd{
		contracts.New("album", "count").Reads().Do(uiNoop),
		contracts.New("health").Reads().Do(uiNoop),
		contracts.New("memory", "search").Reads().Do(uiNoop),
	}
	plugins := []contracts.Plugin{
		uiTestPlugin(t, "album", []string{"album", "count"}),
		uiTestPlugin(t, "native", []string{"health"}),
		uiTestPlugin(t, "recall", []string{"memory", "search"}),
		{Manifest: contracts.Manifest{Kind: "plain"}},
	}
	if got := uiContributionKinds(cmds, plugins); got != "album,native,recall" {
		t.Fatalf("contributions = %q, want album, native and recall", got)
	}
}

func TestUIContributionsLeaveOutAnInterfaceBoundToAVerbThatWrites(t *testing.T) {
	cmds := []contracts.Cmd{contracts.New("health", "reset").Do(uiNoop)}
	plugins := []contracts.Plugin{uiTestPlugin(t, "writer", []string{"health", "reset"})}
	if got := uiContributionKinds(cmds, plugins); got != "" {
		t.Fatalf("contributions = %q, want none", got)
	}
}

func TestUIContributionsLeaveOutAnInterfaceBoundToAnotherPluginsVerb(t *testing.T) {
	cmds := []contracts.Cmd{contracts.New("album", "count").Reads().Do(uiNoop)}
	plugins := []contracts.Plugin{
		{Manifest: contracts.Manifest{Kind: "album"}},
		uiTestPlugin(t, "thief", []string{"album", "count"}),
	}
	if got := uiContributionKinds(cmds, plugins); got != "" {
		t.Fatalf("contributions = %q, want none", got)
	}
}

func TestTheLocalSocketLinkedToAPersonKeepsThatPersonsProfile(t *testing.T) {
	dir := t.TempDir()
	seeded, err := json.Marshal(&state.State{Format: state.CurrentFormat, People: []state.Person{{ID: "sam", Identities: []string{"chat:sam", authz.LocalPrincipal}}}})
	if err != nil {
		t.Fatal(err)
	}
	if writeErr := os.WriteFile(filepath.Join(dir, "state.json"), seeded, uiProfileFileMode); writeErr != nil {
		t.Fatal(writeErr)
	}
	store, err := state.LoadState(filepath.Join(dir, "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	profiles := newUIProfiles(filepath.Join(dir, uiProfilesDir), store)
	if _, err := profiles.set(withLocalPrincipal(context.Background()), contracts.Input{Args: map[string]string{uiProfileParam: `[2]`}}); err != nil {
		t.Fatalf("set = %v", err)
	}
	if got := uiProfileOf(contracts.WithPrincipal(context.Background(), "chat:sam"), t, profiles); got != `[2]` {
		t.Fatalf("sam reads %q, want the profile the local socket saved", got)
	}
}

func TestAnInterfaceProfileIsReadableByTheDaemonUserAlone(t *testing.T) {
	profiles := uiTestProfiles(t)
	alex := contracts.WithPrincipal(context.Background(), "chat:alex")
	if _, err := profiles.set(alex, contracts.Input{Args: map[string]string{uiProfileParam: `{}`}}); err != nil {
		t.Fatalf("set = %v", err)
	}
	path, err := profiles.pathOf(alex)
	if err != nil {
		t.Fatal(err)
	}
	for _, check := range []struct {
		path string
		want fs.FileMode
	}{{profiles.dir, uiProfileDirMode}, {path, uiProfileFileMode}} {
		info, err := os.Stat(check.path)
		if err != nil {
			t.Fatal(err)
		}
		if got := info.Mode().Perm(); got != check.want {
			t.Fatalf("%s mode = %o, want %o", check.path, got, check.want)
		}
	}
}

func TestInterfaceProfilesSweepTheStagingFilesAWriteLeftBehind(t *testing.T) {
	dir := t.TempDir()
	staging := filepath.Join(dir, ".616c6578.json.123456")
	if err := os.WriteFile(staging, []byte("{"), uiProfileFileMode); err != nil {
		t.Fatal(err)
	}
	abandoned := time.Now().Add(-time.Hour)
	if err := os.Chtimes(staging, abandoned, abandoned); err != nil {
		t.Fatal(err)
	}
	newUIProfiles(dir, nil)
	if _, err := os.Stat(staging); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("staging file still there: %v", err)
	}
}
