package bridge

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/eventwire"
)

func TestSkillActivatedOnOneTurnIsExpandedOnTheNext(t *testing.T) {
	isolateBridgeConfig(t, `{}`)
	workspace := t.TempDir()
	writeBridgeSkill(t, workspace, "demo", "name: demo\ndescription: a demo\n", "DEMO-BODY-MARKER\n")
	backend := &captureBackend{reply: `<use-skill>demo</use-skill>`}
	in := make(chan contracts.Event, 2)
	in <- contracts.Event{T: eventwire.EventInput, Text: "first"}
	in <- contracts.Event{T: eventwire.EventInput, Text: "second"}
	close(in)
	runHubTurnsCtl(context.Background(), in, &recordSink{}, backend, nil, &turnController{}, sessionAffordances(newSkillSession(backend, workspace, nil)), nil)
	if len(backend.contexts) != 2 {
		t.Fatalf("turns = %d, want two", len(backend.contexts))
	}
	if strings.Contains(backend.contexts[0], "DEMO-BODY-MARKER") {
		t.Fatal("first turn expanded the skill before it was activated")
	}
	if !strings.Contains(backend.contexts[1], "DEMO-BODY-MARKER") {
		t.Fatalf("second turn context = %q, want the body of the skill activated on the first turn", backend.contexts[1])
	}
}

func requireSkillsOff(t *testing.T, session *skillSession) {
	t.Helper()
	if _, err := session.resolve(); !errors.Is(err, errSkillsOff) {
		t.Fatalf("resolve error = %v, want errSkillsOff", err)
	}
}

func TestSkillSessionWarnsOnceWhileTheConfigStaysUnreadable(t *testing.T) {
	isolateBridgeConfig(t, `{not json`)
	path := filepath.Join(os.Getenv("HERRSCHER_STATE_DIR"), "config.json")
	buf := captureLog(t)
	session := newSkillSession(plainBackend{}, t.TempDir(), nil)
	for range 3 {
		requireSkillsOff(t, session)
	}
	if got := strings.Count(buf.String(), "config unreadable"); got != 1 {
		t.Fatalf("warnings while unchanged = %d, want 1", got)
	}
	if err := os.WriteFile(path, []byte(`{}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := session.resolve(); err != nil {
		t.Fatalf("resolve on a valid config: %v", err)
	}
	if err := os.WriteFile(path, []byte(`{not json`), 0o600); err != nil {
		t.Fatal(err)
	}
	requireSkillsOff(t, session)
	if got := strings.Count(buf.String(), "config unreadable"); got != 2 {
		t.Fatalf("warnings after a fix and a new break = %d, want 2", got)
	}
}

func TestSkillSessionWarnsForEachDistinctUnreadableConfig(t *testing.T) {
	isolateBridgeConfig(t, `{not json`)
	path := filepath.Join(os.Getenv("HERRSCHER_STATE_DIR"), "config.json")
	buf := captureLog(t)
	session := newSkillSession(plainBackend{}, t.TempDir(), nil)
	requireSkillsOff(t, session)
	if err := os.WriteFile(path, []byte(`{"skills": `), 0o600); err != nil {
		t.Fatal(err)
	}
	requireSkillsOff(t, session)
	if got := strings.Count(buf.String(), "config unreadable"); got != 2 {
		t.Fatalf("warnings for two distinct unreadable configs with no clean read between = %d, want 2", got)
	}
}
