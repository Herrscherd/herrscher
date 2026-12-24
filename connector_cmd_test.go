package main

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/connectors/connectorstest"
	"github.com/Herrscherd/herrscher/core/host"
	"github.com/Herrscherd/herrscher/core/vault"
)

func TestAConnectorAddReadsTheDefaultFlag(t *testing.T) {
	fake := connectorstest.New(t, "drive")
	args := []string{"pd", "--kind", "typed", "--username", "alice", "--secret-env", "PROTON_PASSWORD", "--default"}
	request, err := connectorAddFromArgs(testMessages(), i18n.English, fake.Connector(), args)
	if err != nil {
		t.Fatalf("connectorAddFromArgs: %v", err)
	}
	if !request.makeDefault {
		t.Fatal("an add with --default must ask for the default connection")
	}
	plain, err := connectorAddFromArgs(testMessages(), i18n.English, fake.Connector(), args[:len(args)-1])
	if err != nil {
		t.Fatalf("connectorAddFromArgs without --default: %v", err)
	}
	if plain.makeDefault {
		t.Fatal("an add without --default must not ask for the default connection")
	}
}

func TestAConnectorAddKeepsTheNameThatFollowsTheDefaultFlag(t *testing.T) {
	fake := connectorstest.New(t, "drive")
	args := []string{"--kind", "typed", "--username", "alice", "--secret-env", "PROTON_PASSWORD", "--default", "pd"}
	request, err := connectorAddFromArgs(testMessages(), i18n.English, fake.Connector(), args)
	if err != nil {
		t.Fatalf("connectorAddFromArgs: %v", err)
	}
	if !request.makeDefault || request.name.String() != "pd" {
		t.Fatalf("request = %+v, want pd as the default connection", request)
	}
}

func TestATypedSignInGetsItsSecretsAndTheHostStoresNone(t *testing.T) {
	stateDir := t.TempDir()
	t.Setenv("HERRSCHER_STATE_DIR", stateDir)
	t.Setenv("PROTON_PASSWORD", "hunter2")
	t.Setenv("PROTON_CODE", "246810")
	fake := connectorstest.New(t, "drive")

	err := runConnectorAdd(t.Context(), testRuntime(t), testMessages(), clitext.NewMessages(), fake.Connector(), []string{"pd", "--kind", "typed", "--username", "alice", "--secret-env", "PROTON_PASSWORD", "--code-env", "PROTON_CODE"})
	if err != nil {
		t.Fatalf("drive add: %v", err)
	}
	runs := fake.SignIns()
	if len(runs) != 1 || runs[0].Linked() || runs[0].Secrets["secret"].Reveal() != "hunter2" || runs[0].Secrets["code"].Reveal() != "246810" || runs[0].Config.Settings.Get("username") != "alice" {
		t.Fatalf("sign ins = %+v, want one terminal sign in with the password, the code and the username", runs)
	}
	partDir := filepath.Dir(host.DefaultStatePath())
	instance, findErr := connectors.Open(partDir, "drive").Find("pd")
	if findErr != nil || instance.Kind != connectorstest.KindTyped || instance.Settings["username"] != "alice" {
		t.Fatalf("Find(pd) = %+v, %v, want the typed instance with its username", instance, findErr)
	}
	if _, valueErr := vaultValue(t, partDir, "connector.drive.pd"); !errors.Is(valueErr, vault.ErrNotFound) {
		t.Fatalf("a sign in only secret was stored: %v", valueErr)
	}
	catalogue, err := os.ReadFile(filepath.Join(connectors.DirOf(partDir, "drive"), "drives.json"))
	if err != nil || strings.Contains(string(catalogue), "hunter2") || strings.Contains(string(catalogue), "246810") {
		t.Fatalf("drives.json = %q, %v, want neither the password nor the code", catalogue, err)
	}
}

func TestAKeySecretIsReadFromTheVariableTheOperatorNames(t *testing.T) {
	stateDir := t.TempDir()
	t.Setenv("HERRSCHER_STATE_DIR", stateDir)
	t.Setenv("BUCKET_SECRET", "s3cr3t")
	fake := connectorstest.New(t, "drive")

	if err := runConnectorAdd(t.Context(), testRuntime(t), testMessages(), clitext.NewMessages(), fake.Connector(), []string{"bucket", "--kind", "keyed", "--region", "eu", "--secret-env", "BUCKET_SECRET"}); err != nil {
		t.Fatalf("drive add: %v", err)
	}
	value, err := vaultValue(t, stateDir, "connector.drive.bucket")
	if err != nil || value != `"s3cr3t"` {
		t.Fatalf("vault entry = %q, %v, want the secret under the instance", value, err)
	}
	assertNoFileHolds(t, stateDir, "s3cr3t")
	if err := runConnectorAdd(t.Context(), testRuntime(t), testMessages(), clitext.NewMessages(), fake.Connector(), []string{"other", "--kind", "keyed", "--region", "eu", "--secret-env", "UNSET_SECRET"}); err == nil {
		t.Fatal("an add whose variable holds nothing succeeded")
	}
	if err := runConnectorAdd(t.Context(), testRuntime(t), testMessages(), clitext.NewMessages(), fake.Connector(), []string{"spaced", "--kind", "keyed", "--region", "e u", "--secret-env", "BUCKET_SECRET"}); err == nil {
		t.Fatal("an add with a setting holding a space succeeded")
	}
}

func vaultValue(t *testing.T, dir, name string) (string, error) {
	t.Helper()
	opened, err := vault.Open(t.Context(), dir)
	if err != nil {
		t.Fatalf("open vault: %v", err)
	}
	return opened.Value(name)
}

func assertNoFileHolds(t *testing.T, dir, secret string) {
	t.Helper()
	err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil || entry.IsDir() {
			return walkErr
		}
		raw, readErr := os.ReadFile(path)
		if readErr != nil {
			return readErr
		}
		if strings.Contains(string(raw), secret) {
			t.Errorf("%s holds the secret in clear", path)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk %s: %v", dir, err)
	}
}
