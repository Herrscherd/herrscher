package host

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/control"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func alphaFormat0State(t *testing.T, from string) string {
	t.Helper()
	return writeFormat0State(t, []map[string]any{{"name": "alpha", "channelID": "c1", "type": "channel", "cmd": "claude", "worktree": from, "gateways": []string{"chat"}}}, nil)
}

func TestMigrationRefusesAnInstanceIDAnotherDaemonOnThisMachineHolds(t *testing.T) {
	_, from := bareSessionRepo(t, "alpha")
	path := alphaFormat0State(t, from)
	layout := testRuntime(t)
	release, err := lockInstance(newHostMessages(), layout, "alice")
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	inputs := hubMigrationInputs(t.Context(), newHostMessages(), Options{Instance: IDSetting{Value: "alice"}, DefaultGateways: []string{"chat"}, Runtime: layout})
	err = migrateHubState(t.Context(), newHostMessages(), discardAnnouncer(), loadForMigration(t, path), inputs)
	assertRefusedUntouched(t, path, err, "HERRSCHER_INSTANCE_ID")
	if refusal, _ := errors.AsType[*stateMigrationRefusedError](err); refusal.key != clitext.MigrationInstanceRunning {
		t.Fatalf("refusal key = %s, want %s", refusal.key, clitext.MigrationInstanceRunning)
	}
	if _, statErr := os.Stat(from); statErr != nil {
		t.Fatalf("the worktree moved despite the refusal: %v", statErr)
	}
}

func TestMigrationRefusesAnInstanceIDWhoseFolderHoldsWorktreesOfNoSessionOfThisState(t *testing.T) {
	for _, foreign := range []string{"worktree", "branch"} {
		repo, from := bareSessionRepo(t, "alpha")
		if foreign == "worktree" {
			gitIn(t.Context(), t, repo, "worktree", "add", "-q", filepath.Join(repo, ".herrscher-sessions", "alice", "y"), "-b", "session/alice/y")
		} else {
			gitIn(t.Context(), t, repo, "branch", "session/alice/y")
		}
		path := alphaFormat0State(t, from)
		err := migrateHubState(t.Context(), newHostMessages(), discardAnnouncer(), loadForMigration(t, path), migrationInputs{ids: instanceRequest("alice"), defaultGateways: []string{"chat"}})
		assertRefusedUntouched(t, path, err, "HERRSCHER_INSTANCE_ID")
		if refusal, _ := errors.AsType[*stateMigrationRefusedError](err); refusal.key != clitext.MigrationInstanceInUse || !strings.Contains(fmt.Sprint(refusal.params[clitext.ParamTarget]), "y") {
			t.Fatalf("%s: refusal = %v, want %s naming y", foreign, err, clitext.MigrationInstanceInUse)
		}
	}
}

func TestAResumedMigrationCountsTheSessionsItAlreadyMovedAsItsOwn(t *testing.T) {
	repo, from := bareSessionRepo(t, "alpha")
	to := filepath.Join(repo, ".herrscher-sessions", "alice", "alpha")
	if err := os.MkdirAll(filepath.Dir(to), 0o750); err != nil {
		t.Fatal(err)
	}
	gitIn(t.Context(), t, repo, "worktree", "move", from, to)
	gitIn(t.Context(), t, repo, "branch", "-m", "session/alpha", "session/alice/alpha")
	path := alphaFormat0State(t, from)
	if err := migrateHubState(t.Context(), newHostMessages(), discardAnnouncer(), loadForMigration(t, path), migrationInputs{ids: instanceRequest("alice"), defaultGateways: []string{"chat"}}); err != nil {
		t.Fatal(err)
	}
}

func TestAnOperatorCommandWritesItsConfiguredIDWithTheFirstChangeItSaves(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	store, err := state.LoadState(path)
	if err != nil {
		t.Fatal(err)
	}
	got, err := operatorInstanceID(t.Context(), newHostMessages(), discardAnnouncer(), store, Options{Instance: IDSetting{Value: "work"}})
	if err != nil || got != "work" {
		t.Fatalf("operatorInstanceID = %q, %v, want work", got, err)
	}
	if _, statErr := os.Stat(path); !os.IsNotExist(statErr) {
		t.Fatalf("resolving the id alone wrote %s: %v", path, statErr)
	}
	if addErr := store.AddSession(state.Session{Name: "a", ChannelID: "c1", Gateways: []string{"chat"}}); addErr != nil {
		t.Fatal(addErr)
	}
	if stored := loadForMigration(t, path).InstanceID; stored != "work" {
		t.Fatalf("the state saved by the command records the id %q, want work", stored)
	}
	_, _, err = resolveInstanceID(newHostMessages(), discardAnnouncer(), loadForMigration(t, path), idRequest{instance: IDSetting{Value: ""}, owner: IDSetting{Value: "999912345678"}}, nil)
	if mismatch, ok := errors.AsType[*instanceIDMismatchError](err); !ok || mismatch.Have != "work" {
		t.Fatalf("serve with only an owner after the command = %v, want the mismatch that keeps work", err)
	}
}

func TestAnOperatorCommandNeverWritesAGeneratedID(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	_, err := operatorInstanceID(t.Context(), newHostMessages(), discardAnnouncer(), loadForMigration(t, path), Options{})
	if unset, ok := errors.AsType[*instanceUnsetError](err); !ok || unset.path != path {
		t.Fatalf("operatorInstanceID with no id anywhere = %v, want the refusal that asks to start serve", err)
	}
}

func TestServeRefusesToPickAnIDForAStateWhoseSessionsRecordNone(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	if err := state.NewState(path).AddSession(state.Session{Name: "a", ChannelID: "c1", Gateways: []string{"chat"}}); err != nil {
		t.Fatal(err)
	}
	for _, owner := range []string{"", "999912345678"} {
		_, _, err := resolveInstanceID(newHostMessages(), discardAnnouncer(), loadForMigration(t, path), idRequest{instance: IDSetting{Value: ""}, owner: IDSetting{Value: owner}}, nil)
		if _, ok := errors.AsType[*sessionsWithoutInstanceError](err); !ok {
			t.Fatalf("serve with owner %q = %v, want the refusal naming the missing id", owner, err)
		}
		if !strings.Contains(err.Error(), "HERRSCHER_INSTANCE_ID") {
			t.Fatalf("refusal %q gives no way out", err)
		}
	}
	if stored := loadForMigration(t, path).InstanceID; stored != "" {
		t.Fatalf("a refused start wrote the id %q", stored)
	}
	if got, _, err := resolveInstanceID(newHostMessages(), discardAnnouncer(), loadForMigration(t, path), idRequest{instance: IDSetting{Value: "work"}, owner: IDSetting{Value: ""}}, nil); err != nil || got != "work" {
		t.Fatalf("serve with HERRSCHER_INSTANCE_ID=work = %q, %v, want work", got, err)
	}
}

func TestReadCommandsRunOnAFreshStateWithNoInstanceIDAndWriteNothing(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	reg, err := NewRegistry(t.Context(), clitext.NewMessages(), NewMessages(), nil, Options{Runtime: testRuntime(t), StatePath: path, Warnings: io.Discard})
	if err != nil {
		t.Fatalf("NewRegistry with no id anywhere = %v, want a registry for the read commands", err)
	}
	for _, argv := range [][]string{{"models", "list"}, {"session", "list"}, {"role", "list"}} {
		if _, dispatchErr := reg.Dispatch(t.Context(), argv); dispatchErr != nil {
			t.Fatalf("%v on a fresh state = %v, want it to run", argv, dispatchErr)
		}
	}
	for _, argv := range [][]string{{"memory", "search", "--text", "x"}, {"mcp", "weight", "--agent", "none"}, {"schedule", "list"}} {
		_, dispatchErr := reg.Dispatch(t.Context(), argv)
		if _, unset := errors.AsType[*instanceUnsetError](dispatchErr); unset {
			t.Fatalf("%v on a fresh state = %v, want it to run without an instance id", argv, dispatchErr)
		}
	}
	_, err = reg.Dispatch(t.Context(), []string{"session", "create", "--name", "a"})
	if unset, ok := errors.AsType[*instanceUnsetError](err); !ok || unset.path != path {
		t.Fatalf("session create on a fresh state = %v, want the refusal that asks to start serve", err)
	}
	if stored := loadForMigration(t, path).InstanceID; stored != "" {
		t.Fatalf("commands on a fresh state wrote the id %q", stored)
	}
}

func TestARefusalOfAResumedMigrationGivesNoRemedyThatChangesThePinnedID(t *testing.T) {
	repo, from := bareSessionRepo(t, "alpha")
	gitIn(t.Context(), t, repo, "branch", "session/alice/y")
	path := writeFormat0State(t, []map[string]any{{"name": "alpha", "channelID": "c1", "type": "channel", "cmd": "claude", "worktree": from, "gateways": []string{"chat"}}}, map[string]any{"instanceID": "alice"})
	err := migrateHubState(t.Context(), newHostMessages(), discardAnnouncer(), loadForMigration(t, path), migrationInputs{defaultGateways: []string{"chat"}})
	for _, lang := range []i18n.Language{i18n.English, i18n.French} {
		text, _ := stateFormatText(clitext.NewMessages(), lang, err)
		if strings.Contains(text, "HERRSCHER_INSTANCE_ID") || !strings.Contains(text, "session/alice/y") {
			t.Fatalf("%s: refusal %q, want the branch to remove and no other id to set", lang, text)
		}
	}
}

func TestAMigrationRefusedForADaemonHoldingThePinnedIDSaysToStopIt(t *testing.T) {
	_, from := bareSessionRepo(t, "alpha")
	path := writeFormat0State(t, []map[string]any{{"name": "alpha", "channelID": "c1", "type": "channel", "cmd": "claude", "worktree": from, "gateways": []string{"chat"}}}, map[string]any{"instanceID": "alice"})
	layout := testRuntime(t)
	release, err := lockInstance(newHostMessages(), layout, "alice")
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	inputs := hubMigrationInputs(t.Context(), newHostMessages(), Options{DefaultGateways: []string{"chat"}, Runtime: layout})
	err = migrateHubState(t.Context(), newHostMessages(), discardAnnouncer(), loadForMigration(t, path), inputs)
	assertRefusedUntouched(t, path, err, "Stop the other daemon")
	if text, _ := stateFormatText(clitext.NewMessages(), i18n.English, err); strings.Contains(text, "no id was written") {
		t.Fatalf("refusal %q claims no id was written", text)
	}
}

func TestAnInstanceIDMismatchNamesTheStoredIDAndOrphansOnlyRealSessions(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	if err := state.NewState(path).SetInstanceID("u5"); err != nil {
		t.Fatal(err)
	}
	_, _, err := resolveInstanceID(newHostMessages(), discardAnnouncer(), loadForMigration(t, path), idRequest{instance: IDSetting{Value: ""}, owner: IDSetting{Value: "999912345678"}}, nil)
	if err == nil || !strings.Contains(err.Error(), "HERRSCHER_INSTANCE_ID=u5") || strings.Contains(err.Error(), "orphan") {
		t.Fatalf("mismatch on a state with no session = %v, want the remedy and no orphaned session", err)
	}
	store := loadForMigration(t, path)
	if addErr := store.AddSession(state.Session{Name: "a", ChannelID: "c1", Gateways: []string{"chat"}}); addErr != nil {
		t.Fatal(addErr)
	}
	_, _, err = resolveInstanceID(newHostMessages(), discardAnnouncer(), loadForMigration(t, path), idRequest{instance: IDSetting{Value: ""}, owner: IDSetting{Value: "999912345678"}}, nil)
	if err == nil || !strings.Contains(err.Error(), "HERRSCHER_INSTANCE_ID=u5") || !strings.Contains(err.Error(), "orphan") {
		t.Fatalf("mismatch on a state with a session = %v, want the remedy and the orphaned sessions", err)
	}
	if fr := (&instanceIDMismatchError{Have: "u5", Want: "u1"}).render(newHostMessages(), i18n.French); !strings.Contains(fr, "HERRSCHER_INSTANCE_ID=u5") {
		t.Fatalf("french mismatch %q gives no remedy", fr)
	}
}

func TestARegistryThatOwnsTheStateMigratesAFormat0State(t *testing.T) {
	path := writeFormat0State(t, []map[string]any{}, nil)
	if _, err := NewRegistry(t.Context(), clitext.NewMessages(), NewMessages(), nil, Options{Runtime: testRuntime(t), StatePath: path, Instance: IDSetting{Value: "inst"}, Warnings: io.Discard, OwnsState: true}); err != nil {
		t.Fatalf("NewRegistry owning a format 0 state = %v, want it migrated", err)
	}
	migrated := loadForMigration(t, path)
	if migrated.Outdated() || migrated.InstanceID != "inst" || migrated.Format != state.CurrentFormat {
		t.Fatalf("state after the registry = format %d id %q, want format %d id inst", migrated.Format, migrated.InstanceID, state.CurrentFormat)
	}
}

func TestAMigrationReportsAnInstanceClaimThatFailsForAnotherReasonAsItself(t *testing.T) {
	_, from := bareSessionRepo(t, "alpha")
	path := alphaFormat0State(t, from)
	cause := errors.New("runtime folder unreadable")
	inputs := migrationInputs{ids: instanceRequest("alice"), defaultGateways: []string{"chat"}, claim: func(string) (func(), error) { return nil, cause }}
	err := migrateHubState(t.Context(), newHostMessages(), discardAnnouncer(), loadForMigration(t, path), inputs)
	if !errors.Is(err, cause) {
		t.Fatalf("migration = %v, want the claim failure itself", err)
	}
	if refusal, ok := errors.AsType[*stateMigrationRefusedError](err); ok && refusal.key == clitext.MigrationInstanceRunning {
		t.Fatalf("migration = %v, want no claim that another daemon holds the id", err)
	}
	if !loadForMigration(t, path).Outdated() {
		t.Fatal("a failed claim rewrote the state")
	}
}

func TestAStartRefusedByTheInstanceLockWritesNoID(t *testing.T) {
	starts := map[string]func(path string, layout RuntimeLayout) error{
		"serve": func(path string, layout RuntimeLayout) error {
			return RunHub(t.Context(), clitext.NewMessages(), NewMessages(), nil, nil, Options{StatePath: path, Runtime: layout, Owner: IDSetting{Value: "999912345678"}, Warnings: io.Discard})
		},
		"prompt owning the state": func(path string, layout RuntimeLayout) error {
			_, err := NewRegistry(t.Context(), clitext.NewMessages(), NewMessages(), nil, Options{StatePath: path, Runtime: layout, Owner: IDSetting{Value: "999912345678"}, Warnings: io.Discard, OwnsState: true})
			return err
		},
	}
	for name, start := range starts {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "state.json")
			layout := testRuntime(t)
			release, err := lockInstance(newHostMessages(), layout, "u12345678")
			if err != nil {
				t.Fatal(err)
			}
			defer release()
			if startErr := start(path, layout); startErr == nil {
				t.Fatal("start with the id held by another daemon succeeded")
			}
			if stored := loadForMigration(t, path).InstanceID; stored != "" {
				t.Fatalf("a start refused by the instance lock wrote the id %q", stored)
			}
		})
	}
}

func TestASessionWriteWithNoLocalIDReachesTheDaemonNamedByTheCommandSocket(t *testing.T) {
	layout := testRuntime(t)
	socket := layout.Socket("herrscher-command-agent")
	var config net.ListenConfig
	listener, err := config.Listen(t.Context(), "unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { logCleanup(listener.Close()) })
	t.Setenv(control.CommandSocketVar, socket)
	received := make(chan string, 1)
	go answerOneCommand(listener, received)
	path := filepath.Join(t.TempDir(), "state.json")
	reg, err := NewRegistry(t.Context(), clitext.NewMessages(), NewMessages(), nil, Options{Runtime: layout, StatePath: path, Warnings: io.Discard})
	if err != nil {
		t.Fatal(err)
	}
	if _, dispatchErr := reg.Dispatch(t.Context(), []string{"session", "create", "--name", "a"}); dispatchErr != nil {
		t.Fatalf("session create with the command socket set = %v, want it forwarded", dispatchErr)
	}
	select {
	case line := <-received:
		if !strings.Contains(line, `"create"`) {
			t.Fatalf("daemon received %q, want the session create", line)
		}
	default:
		t.Fatal("session create never dialed the daemon of the command socket")
	}
}

func answerOneCommand(listener net.Listener, received chan<- string) {
	conn, err := listener.Accept()
	if err != nil {
		return
	}
	defer func() { logCleanup(conn.Close()) }()
	line, err := bufio.NewReader(conn).ReadString('\n')
	if err != nil {
		return
	}
	received <- line
	_, writeErr := conn.Write([]byte(`{"ok":"created"}` + "\n"))
	logCleanup(writeErr)
}

func TestAnInstanceIDMismatchNamesTheSettingThatAskedForTheOtherID(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	if err := state.NewState(path).SetInstanceID("u5"); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		ids   idRequest
		named map[i18n.Language]string
	}{
		{ids: idRequest{instance: IDSetting{Value: "other", From: IDFromFlag}, instanceFlag: true}, named: map[i18n.Language]string{i18n.English: "asked for by the -instance flag", i18n.French: "demandé par le drapeau -instance"}},
		{ids: idRequest{instance: IDSetting{Value: "other", From: IDFromEnv}, instanceFlag: true}, named: map[i18n.Language]string{i18n.English: "asked for by HERRSCHER_INSTANCE_ID;", i18n.French: "demandé par HERRSCHER_INSTANCE_ID ;"}},
		{ids: idRequest{instance: IDSetting{Value: "other", From: IDFromConfig}, instanceFlag: true}, named: map[i18n.Language]string{i18n.English: `asked for by "instance" in config.json`, i18n.French: "demandé par « instance » dans config.json"}},
		{ids: idRequest{owner: IDSetting{Value: "999912345678", From: IDFromConfig}, instanceFlag: true}, named: map[i18n.Language]string{i18n.English: `asked for by the owner id in "owner" of config.json`, i18n.French: "demandé par l'identifiant du propriétaire dans « owner » de config.json"}},
	}
	for _, tc := range cases {
		_, _, err := resolveInstanceID(newHostMessages(), discardAnnouncer(), loadForMigration(t, path), tc.ids, nil)
		mismatch, ok := errors.AsType[*instanceIDMismatchError](err)
		if !ok {
			t.Fatalf("resolve with %+v = %v, want the mismatch", tc.ids, err)
		}
		for lang, named := range tc.named {
			text := mismatch.render(newHostMessages(), lang)
			flagWins := map[i18n.Language]string{i18n.English: "The -instance flag wins over HERRSCHER_INSTANCE_ID", i18n.French: "Le drapeau -instance l'emporte sur HERRSCHER_INSTANCE_ID"}[lang]
			if !strings.Contains(text, named) || !strings.Contains(text, flagWins) || !strings.Contains(text, "-instance u5") {
				t.Fatalf("%s mismatch %q, want it to name %q and say the flag wins", lang, text, named)
			}
		}
	}
}

func TestAnInvalidRequestedInstanceIDNamesTheSettingThatGaveIt(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	cases := map[string]struct {
		ids   idRequest
		named map[i18n.Language]string
	}{
		"flag":         {ids: idRequest{instance: IDSetting{Value: "Bad", From: IDFromFlag}, instanceFlag: true}, named: map[i18n.Language]string{i18n.English: `"Bad" asked for by the -instance flag`, i18n.French: "« Bad » demandé par le drapeau -instance"}},
		"config":       {ids: idRequest{instance: IDSetting{Value: "Bad", From: IDFromConfig}}, named: map[i18n.Language]string{i18n.English: `"Bad" asked for by "instance" in config.json`, i18n.French: "« Bad » demandé par « instance » dans config.json"}},
		"owner config": {ids: idRequest{owner: IDSetting{Value: "Owner!", From: IDFromConfig}}, named: map[i18n.Language]string{i18n.English: `built from the owner id in "owner" of config.json ("Owner!")`, i18n.French: "tiré de l'identifiant du propriétaire dans « owner » de config.json (« Owner! »)"}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			_, _, err := resolveInstanceID(newHostMessages(), discardAnnouncer(), loadForMigration(t, path), tc.ids, nil)
			invalid, ok := errors.AsType[*requestedInstanceInvalidError](err)
			if !ok {
				t.Fatalf("resolve = %v, want an invalid requested id", err)
			}
			for lang, named := range tc.named {
				checkInvalidIDText(t, invalid.render(newHostMessages(), lang), named)
			}
		})
	}
}

func checkInvalidIDText(t *testing.T, text, named string) {
	t.Helper()
	if !strings.Contains(text, named) {
		t.Fatalf("%q does not contain %q", text, named)
	}
	if strings.Contains(text, "HERRSCHER_INSTANCE_ID \"") {
		t.Fatalf("%q blames HERRSCHER_INSTANCE_ID", text)
	}
}

func TestAnInstanceIDMismatchOffersTheInstanceFlagOnlyToACallerThatTakesIt(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	if err := state.NewState(path).SetInstanceID("u5"); err != nil {
		t.Fatal(err)
	}
	callers := map[string]struct {
		ids      idRequest
		wantFlag bool
	}{
		"serve":                               {idRequest{instance: IDSetting{Value: "u1", From: IDFromFlag}, instanceFlag: true}, true},
		"serve with the id from its env file": {idRequest{instance: IDSetting{Value: "u1", From: IDFromEnv}, instanceFlag: true}, true},
		"operator":                            {idRequest{instance: IDSetting{Value: "u1", From: IDFromEnv}}, false},
	}
	for name, caller := range callers {
		for _, lang := range []i18n.Language{i18n.English, i18n.French} {
			_, _, err := resolveInstanceID(newHostMessages(), discardAnnouncer(), loadForMigration(t, path), caller.ids, nil)
			mismatch, ok := errors.AsType[*instanceIDMismatchError](err)
			if !ok {
				t.Fatalf("%s: resolve = %v, want a mismatch", name, err)
			}
			text := mismatch.render(newHostMessages(), lang)
			if !strings.Contains(text, "HERRSCHER_INSTANCE_ID=u5") {
				t.Fatalf("%s %s: %q gives no environment remedy", name, lang, text)
			}
			if got := strings.Contains(text, "herrscher serve -instance u5"); got != caller.wantFlag {
				t.Fatalf("%s %s: %q offers -instance = %v, want %v", name, lang, text, got, caller.wantFlag)
			}
		}
	}
}

func TestARefusalForLackOfAnInstanceIDNamesEverySettingThatSetsOne(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	for _, lang := range []i18n.Language{i18n.English, i18n.French} {
		unset := renderMigrationText(clitext.NewMessages(), lang, clitext.InstanceUnset, clitext.Params{clitext.ParamPath: path})
		for _, setting := range []string{"HERRSCHER_INSTANCE_ID", "HERRSCHER_OWNER_ID", "config.json", "herrscher serve", "--print"} {
			if !strings.Contains(unset, setting) {
				t.Fatalf("%s: %q does not name %s", lang, unset, setting)
			}
		}
		withSessions := (&sessionsWithoutInstanceError{path: path}).render(newHostMessages(), lang)
		for _, setting := range []string{"-instance", "HERRSCHER_INSTANCE_ID", "config.json"} {
			if !strings.Contains(withSessions, setting) {
				t.Fatalf("%s: %q does not name %s", lang, withSessions, setting)
			}
		}
	}
}
