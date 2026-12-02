package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/connectors/connectorstest"
	"github.com/Herrscherd/herrscher/core/host"
)

func TestATypedSignInGetsItsSecretsAndTheHostStoresNone(t *testing.T) {
	stateDir := t.TempDir()
	t.Setenv("HERRSCHER_STATE_DIR", stateDir)
	t.Setenv("PROTON_PASSWORD", "hunter2")
	t.Setenv("PROTON_CODE", "246810")
	fake := connectorstest.New(t, "drive")

	err := runConnectorAdd(t.Context(), testMessages(), fake.Connector(), []string{"pd", "--kind", "typed", "--username", "alice", "--secret-env", "PROTON_PASSWORD", "--code-env", "PROTON_CODE"})
	if err != nil {
		t.Fatalf("drive add: %v", err)
	}
	runs := fake.SignIns()
	if len(runs) != 1 || runs[0].Linked() || runs[0].Secrets["secret"].Reveal() != "hunter2" || runs[0].Secrets["code"].Reveal() != "246810" || runs[0].Config.Settings.Get("username") != "alice" {
		t.Fatalf("sign ins = %+v, want one terminal sign in with the password, the code and the username", runs)
	}
	dir := host.ConnectorDir(host.DefaultStatePath(), "drive")
	instance, findErr := connectors.Open(dir, "drive").Find("pd")
	if findErr != nil || instance.Kind != connectorstest.KindTyped || instance.Settings["username"] != "alice" {
		t.Fatalf("Find(pd) = %+v, %v, want the typed instance with its username", instance, findErr)
	}
	if _, statErr := os.Stat(filepath.Join(dir, "secrets.json")); statErr == nil {
		t.Fatal("a sign in only secret was stored")
	}
	catalogue, err := os.ReadFile(filepath.Join(dir, "drives.json"))
	if err != nil || strings.Contains(string(catalogue), "hunter2") || strings.Contains(string(catalogue), "246810") {
		t.Fatalf("drives.json = %q, %v, want neither the password nor the code", catalogue, err)
	}
}

func TestAKeySecretIsReadFromTheVariableTheOperatorNames(t *testing.T) {
	t.Setenv("HERRSCHER_STATE_DIR", t.TempDir())
	t.Setenv("BUCKET_SECRET", "s3cr3t")
	fake := connectorstest.New(t, "drive")

	if err := runConnectorAdd(t.Context(), testMessages(), fake.Connector(), []string{"bucket", "--kind", "keyed", "--region", "eu", "--secret-env", "BUCKET_SECRET"}); err != nil {
		t.Fatalf("drive add: %v", err)
	}
	raw, err := os.ReadFile(filepath.Join(host.ConnectorDir(host.DefaultStatePath(), "drive"), "secrets.json"))
	if err != nil || string(raw) != `{"bucket":"s3cr3t"}` {
		t.Fatalf("secrets.json = %q, %v, want the secret under the instance", raw, err)
	}
	if err := runConnectorAdd(t.Context(), testMessages(), fake.Connector(), []string{"other", "--kind", "keyed", "--region", "eu", "--secret-env", "UNSET_SECRET"}); err == nil {
		t.Fatal("an add whose variable holds nothing succeeded")
	}
	if err := runConnectorAdd(t.Context(), testMessages(), fake.Connector(), []string{"spaced", "--kind", "keyed", "--region", "e u", "--secret-env", "BUCKET_SECRET"}); err == nil {
		t.Fatal("an add with a setting holding a space succeeded")
	}
}
