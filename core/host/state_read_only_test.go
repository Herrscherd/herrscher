package host

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/daemonclient"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type readOnlyStateFile struct {
	path    string
	content []byte
	mtime   time.Time
}

func writeStateWithIncarnation(t *testing.T) readOnlyStateFile {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "state.json")
	content := []byte(`{"instanceID":"inst","operator_lang":"fr","workspace":"` + dir + `","sessions":[{"name":"alpha","incarnation":"inc_alpha","channelID":"123","type":"text","cmd":"banyan","gateways":["chat"]}]}`)
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatal(err)
	}
	mtime := time.Now().Add(-time.Hour).Truncate(time.Second)
	if err := os.Chtimes(path, mtime, mtime); err != nil {
		t.Fatal(err)
	}
	return readOnlyStateFile{path: path, content: content, mtime: mtime}
}

func (f readOnlyStateFile) requireUntouched(t *testing.T) {
	t.Helper()
	info, err := os.Stat(f.path)
	if err != nil {
		t.Fatal(err)
	}
	after, err := os.ReadFile(f.path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(after, f.content) || !info.ModTime().Equal(f.mtime) {
		t.Fatalf("a read-only client rewrote the state (mtime %v, was %v):\n%s", info.ModTime(), f.mtime, after)
	}
}

func readStoredOperatorLanguage(t *testing.T, path string) {
	t.Helper()
	if lang, err := StoredOperatorLanguage(path); err != nil || lang != "fr" {
		t.Fatalf("StoredOperatorLanguage = %q, %v, want fr", lang, err)
	}
}

func readServedInstance(t *testing.T, path string) {
	t.Helper()
	if got, err := daemonclient.ServedInstance(path, ""); err != nil || got != "inst" {
		t.Fatalf("ServedInstanceID = %q, %v, want inst", got, err)
	}
}

func readStoredInstance(t *testing.T, path string) {
	t.Helper()
	if got, err := daemonclient.StoredInstance(path); err != nil || got != "inst" {
		t.Fatalf("StoredInstanceID = %q, %v, want inst", got, err)
	}
}

func readPersistedSessions(t *testing.T, path string) {
	t.Helper()
	t.Setenv("HERRSCHER_STATE_DIR", filepath.Dir(path))
	incarnations := func(sessions []state.Session) []string {
		listed := make([]string, 0, len(sessions))
		for index := range sessions {
			listed = append(listed, sessions[index].Incarnation)
		}
		return listed
	}
	got, err := persistedNames(clitext.NewMessages(), incarnations)
	if err != nil || !slices.Equal(got, []string{"inc_alpha"}) {
		t.Fatalf("persisted incarnations = %v, %v, want inc_alpha", got, err)
	}
}

func runOperatorReadVerb(t *testing.T, path string) {
	t.Helper()
	reg, err := NewRegistry(t.Context(), clitext.NewMessages(), nil, Options{Runtime: testRuntime(t), StatePath: path, Warnings: io.Discard})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := reg.Dispatch(t.Context(), []string{"session", "list"}); err != nil {
		t.Fatal(err)
	}
}

func TestReadOnlyClientsLeaveAStateWithAMissingIncarnationUntouched(t *testing.T) {
	readers := []struct {
		name string
		read func(t *testing.T, path string)
	}{
		{"stored operator language", readStoredOperatorLanguage},
		{"served instance", readServedInstance},
		{"stored instance", readStoredInstance},
		{"persisted sessions", readPersistedSessions},
		{"operator read verb", runOperatorReadVerb},
	}
	for _, reader := range readers {
		t.Run(reader.name, func(t *testing.T) {
			file := writeStateWithIncarnation(t)
			reader.read(t, file.path)
			file.requireUntouched(t)
		})
	}
}
