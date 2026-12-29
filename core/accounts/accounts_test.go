package accounts

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/backend"
	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/declaration"
)

func newStore(t *testing.T) Store {
	t.Helper()
	return Store{Root: filepath.Join(t.TempDir(), "accounts")}
}

func mustName(t *testing.T, raw string) contracts.ProfileName {
	t.Helper()
	name, err := contracts.ParseProfileName(raw)
	if err != nil {
		t.Fatalf("ParseProfileName(%q): %v", raw, err)
	}
	return name
}

func TestCreateMakesAPrivateDirAndRefusesADuplicate(t *testing.T) {
	store := newStore(t)
	dir, err := store.Create(backendfixture.Kind, mustName(t, "perso"))
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	info, err := os.Stat(dir)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o700 {
		t.Fatalf("profile dir mode %v, want 0700", info.Mode().Perm())
	}
	if _, err := store.Create(backendfixture.Kind, mustName(t, "perso")); !errors.Is(err, ErrExists) {
		t.Fatalf("second Create = %v, want ErrExists", err)
	}
}

func TestResolvePrefersSessionOverDefaultAndFallsBackToNative(t *testing.T) {
	store := newStore(t)
	for _, name := range []string{"perso", "boulot"} {
		if _, err := store.Create(backendfixture.Kind, mustName(t, name)); err != nil {
			t.Fatal(err)
		}
	}
	if err := store.SetDefault(context.Background(), backendfixture.Kind, mustName(t, "perso")); err != nil {
		t.Fatal(err)
	}

	name, dir, err := store.Resolve("boulot", backendfixture.Kind)
	if err != nil || name != "boulot" || dir != dirOf(t, store, backendfixture.Kind, mustName(t, "boulot")) {
		t.Fatalf("session choice: got %q %q %v, want boulot", name, dir, err)
	}
	name, _, err = store.Resolve("", backendfixture.Kind)
	if err != nil || name != "perso" {
		t.Fatalf("default choice: got %q %v, want perso", name, err)
	}
	name, dir, err = store.Resolve(contracts.NativeProfile, backendfixture.Kind)
	if err != nil || name != "" || dir != "" {
		t.Fatalf("native choice: got %q %q %v, want no profile", name, dir, err)
	}
}

func TestResolveRefusesAMissingProfile(t *testing.T) {
	store := newStore(t)
	if _, _, err := store.Resolve("fantome", backendfixture.Kind); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Resolve of a missing profile = %v, want ErrNotFound", err)
	}
}

func TestRemoveRefusesAProfileInUse(t *testing.T) {
	store := newStore(t)
	name := mustName(t, "perso")
	if _, err := store.Create(backendfixture.Kind, name); err != nil {
		t.Fatal(err)
	}
	if err := store.Remove(context.Background(), backendfixture.Kind, name, true); !errors.Is(err, ErrInUse) {
		t.Fatalf("Remove while in use = %v, want ErrInUse", err)
	}
	if _, err := os.Stat(dirOf(t, store, backendfixture.Kind, name)); err != nil {
		t.Fatalf("profile dir should survive a refused remove: %v", err)
	}
}

func TestRemoveOfANonDefaultProfileWritesNoDefaults(t *testing.T) {
	store := newStore(t)
	name := mustName(t, "perso")
	if _, err := store.Create(backendfixture.Kind, name); err != nil {
		t.Fatal(err)
	}
	if err := store.Remove(context.Background(), backendfixture.Kind, name, false); err != nil {
		t.Fatalf("Remove: %v", err)
	}
	if _, err := os.Stat(store.defaultsPath()); !os.IsNotExist(err) {
		t.Fatalf("defaults file written although no default changed: %v", err)
	}
}

func TestRemoveClearsTheDefaultPointingAtIt(t *testing.T) {
	store := newStore(t)
	name := mustName(t, "perso")
	if _, err := store.Create(backendfixture.Kind, name); err != nil {
		t.Fatal(err)
	}
	if err := store.SetDefault(context.Background(), backendfixture.Kind, name); err != nil {
		t.Fatal(err)
	}
	if err := store.Remove(context.Background(), backendfixture.Kind, name, false); err != nil {
		t.Fatalf("Remove: %v", err)
	}
	if def, err := store.Default(backendfixture.Kind); err != nil || def != "" {
		t.Fatalf("default after remove = %q %v, want empty", def, err)
	}
}

func TestListMarksTheDefault(t *testing.T) {
	store := newStore(t)
	for _, name := range []string{"perso", "boulot"} {
		if _, err := store.Create(backendfixture.Kind, mustName(t, name)); err != nil {
			t.Fatal(err)
		}
	}
	if err := store.SetDefault(context.Background(), backendfixture.Kind, mustName(t, "boulot")); err != nil {
		t.Fatal(err)
	}
	profiles, err := store.List()
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(profiles) != 2 || profiles[0].Name != "boulot" || !profiles[0].Default || profiles[1].Default {
		t.Fatalf("List = %+v, want boulot as the only default", profiles)
	}
}

func TestStatusReadsEachVendorsAnswer(t *testing.T) {
	cases := []struct {
		vendor string
		out    string
		want   bool
	}{
		{backendfixture.Kind, "Logged in as the test account", true},
		{backendfixture.Kind, "Not logged in", false},
	}
	for _, tc := range cases {
		run := func(_ context.Context, _ string, env map[string]string) ([]byte, error) {
			if len(env) != 1 {
				t.Fatalf("%s status env = %v, want only the home variable", tc.vendor, env)
			}
			return []byte(tc.out), nil
		}
		env, err := declaration.ProfileEnv(tc.vendor, "/tmp/home")
		if err != nil {
			t.Fatal(err)
		}
		got, err := Status(context.Background(), run, tc.vendor, env)
		if err != nil || got.Connected != tc.want {
			t.Fatalf("Status(%s, %q) = %+v %v, want connected %v", tc.vendor, tc.out, got, err, tc.want)
		}
	}
}

func dirOf(t *testing.T, store Store, vendor string, name contracts.ProfileName) string {
	t.Helper()
	dir, err := store.Dir(vendor, name)
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestDirRefusesAVendorWithoutAProfileHome(t *testing.T) {
	store := newStore(t)
	if _, err := store.Dir("victim", mustName(t, "perso")); !errors.Is(err, backend.ErrNoProfileHome) {
		t.Fatalf("Dir of an unknown vendor = %v, want ErrNoProfileHome", err)
	}
}

func TestRemoveRefusesAnUnknownVendorAndKeepsItsDirectory(t *testing.T) {
	store := newStore(t)
	victim := filepath.Join(store.Root, "victim", "perso")
	if err := os.MkdirAll(victim, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := store.Remove(context.Background(), "victim", mustName(t, "perso"), false); !errors.Is(err, backend.ErrNoProfileHome) {
		t.Fatalf("Remove of an unknown vendor = %v, want ErrNoProfileHome", err)
	}
	if _, err := os.Stat(victim); err != nil {
		t.Fatalf("directory of the unknown vendor was touched: %v", err)
	}
}

func TestResolveMissingProfileNeverFallsBackToTheDefault(t *testing.T) {
	store := newStore(t)
	if _, err := store.Create(backendfixture.Kind, mustName(t, "perso")); err != nil {
		t.Fatal(err)
	}
	if err := store.SetDefault(context.Background(), backendfixture.Kind, mustName(t, "perso")); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(dirOf(t, store, backendfixture.Kind, mustName(t, "perso"))); err != nil {
		t.Fatal(err)
	}
	if _, _, err := store.Resolve("", backendfixture.Kind); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Resolve of a removed default = %v, want ErrNotFound and no silent fallback", err)
	}
}

func TestAnswerFallsBackToStderrWhenStdoutIsEmpty(t *testing.T) {
	cases := []struct {
		name   string
		stdout string
		stderr string
		want   string
	}{
		{name: "stdout wins", stdout: `{"loggedIn":true}`, stderr: "warning", want: `{"loggedIn":true}`},
		{name: "stderr when stdout is blank", stdout: " \n", stderr: "Logged in using Orchard", want: "Logged in using Orchard"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := string(answerOf([]byte(tc.stdout), []byte(tc.stderr))); got != tc.want {
				t.Errorf("answerOf() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestStatusStderrAnswerIsRecognised(t *testing.T) {
	out := answerOf(nil, []byte("Logged in as the test account\n"))
	status, err := parseLoginStatus(backendfixture.Kind, out)
	if err != nil || !status.Connected {
		t.Fatalf("parseLoginStatus(stderr) = %+v, %v, want connected, nil", status, err)
	}
}

func TestUnrecognisedAnswerIsNotTakenForLoggedOut(t *testing.T) {
	run := func(context.Context, string, map[string]string) ([]byte, error) {
		return answerOf(nil, []byte("error: boom\n")), nil
	}
	status, err := Status(context.Background(), run, backendfixture.Kind, nil)
	if err == nil || status.Connected {
		t.Fatalf("Status(error answer) = %+v, %v, want not connected and an error", status, err)
	}
}

func TestAddCommandNamesTheVendorAndTheAccount(t *testing.T) {
	got := AddCommand(backendfixture.Kind, "work")
	if want := "herrscher account add " + backendfixture.Kind + " work"; got != want {
		t.Fatalf("AddCommand() = %q, want %q", got, want)
	}
}

func TestStatusEnvDropsTheKeysADeclarationNames(t *testing.T) {
	kept := inheritedEnv(backendfixture.Kind, []string{backendfixture.GatewayKeyEnv + "=daemon", "HOME=/home/x"})
	if len(kept) != 1 || kept[0] != "HOME=/home/x" {
		t.Fatalf("env = %q, want the declared status keys dropped", kept)
	}
	if got := inheritedEnv("otherkind", []string{backendfixture.GatewayKeyEnv + "=k"}); len(got) != 1 {
		t.Fatalf("env = %q, want an undeclared kind's environment untouched", got)
	}
}

func TestSetDefaultWritesPrivatelyPastAStrayStagingName(t *testing.T) {
	store := newStore(t)
	name := mustName(t, "work")
	if _, err := store.Create(backendfixture.Kind, name); err != nil {
		t.Fatalf("Create: %v", err)
	}
	if err := os.Mkdir(filepath.Join(store.Root, defaultsFileName)+".tmp", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := store.SetDefault(context.Background(), backendfixture.Kind, name); err != nil {
		t.Fatalf("SetDefault blocked by a stray staging name: %v", err)
	}
	info, err := os.Stat(filepath.Join(store.Root, defaultsFileName))
	if err != nil {
		t.Fatalf("stat defaults: %v", err)
	}
	if info.Mode().Perm() != fileMode {
		t.Fatalf("defaults mode = %v; want %v", info.Mode().Perm(), fileMode)
	}
	if got, err := store.Default(backendfixture.Kind); err != nil || got != "work" {
		t.Fatalf("Default = %q, %v; want work", got, err)
	}
}

func TestReadsSurviveAReadOnlyAccountsDirectoryWithAStaleStagingFile(t *testing.T) {
	store := newStore(t)
	name := mustName(t, "work")
	if _, err := store.Create(backendfixture.Kind, name); err != nil {
		t.Fatal(err)
	}
	if err := store.SetDefault(context.Background(), backendfixture.Kind, name); err != nil {
		t.Fatal(err)
	}
	stale := filepath.Join(store.Root, "."+defaultsFileName+".4242520")
	if err := os.WriteFile(stale, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(stale, old, old); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(store.Root, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(store.Root, 0o700); err != nil {
			t.Error(err)
		}
	})
	if got, err := store.Default(backendfixture.Kind); err != nil || got != "work" {
		t.Fatalf("Default on a read-only accounts directory = %q, %v; want work", got, err)
	}
	if _, err := store.List(); err != nil {
		t.Fatalf("List on a read-only accounts directory: %v", err)
	}
}
