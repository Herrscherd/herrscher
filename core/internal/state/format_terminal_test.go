package state

import (
	"bytes"
	"os"
	"slices"
	"testing"
)

func terminalChannelFixture(t *testing.T) string {
	t.Helper()
	path, original := copyFixture(t, "format0-unbound")
	terminal := bytes.Replace(original, []byte(`"channelID": "1180000000000000201"`), []byte(`"channelID": "terminal/triage"`), 1)
	if bytes.Equal(terminal, original) {
		t.Fatal("the fixture no longer names the triage channel")
	}
	if err := os.WriteFile(path, terminal, privateFileMode); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestMigrateFormatBindsALegacyTerminalSessionToTheTerminalInsteadOfLeavingItDormant(t *testing.T) {
	for name, migration := range map[string]FormatMigration{
		"no channel gateway":       {InstanceID: "alice"},
		"channel gateways pending": {InstanceID: "alice", DefaultGateways: []string{"chat"}, DefersBinding: true},
		"channel gateway unbuilt":  {InstanceID: "alice", UnbuiltGateways: []string{"chat"}},
	} {
		path := terminalChannelFixture(t)
		changes, err := loadPinned(t, path, "alice").MigrateFormat(migration)
		if err != nil {
			t.Fatalf("%s: MigrateFormat = %v, want the terminal session bound", name, err)
		}
		want := []FormatChange{{Kind: ChangeGatewaysBound, Session: "triage", Value: terminalGateway}}
		if !slices.Equal(changes, want) {
			t.Fatalf("%s: changes = %+v, want %+v", name, changes, want)
		}
		reloaded, err := LoadState(path)
		if err != nil {
			t.Fatal(err)
		}
		if sess, _ := reloaded.FindSession("triage"); sess.Dormant || !slices.Equal(sess.Gateways, []string{terminalGateway}) {
			t.Fatalf("%s: triage after the migration = %+v, want it bound to the terminal and awake", name, sess)
		}
	}
}
