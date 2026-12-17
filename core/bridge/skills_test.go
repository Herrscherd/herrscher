package bridge

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/skills"
)

type nativeBackend struct{}

func (nativeBackend) Respond(context.Context, contracts.Prompt, func(contracts.BackendEvent)) (string, error) {
	return "", nil
}
func (nativeBackend) Close() error       { return nil }
func (nativeBackend) NativeSkills() bool { return true }

type plainBackend struct{}

func (plainBackend) Respond(context.Context, contracts.Prompt, func(contracts.BackendEvent)) (string, error) {
	return "", nil
}
func (plainBackend) Close() error { return nil }

type captureBackend struct {
	reply     string
	contexts  []string
	texts     []string
	languages []i18n.Language
}

func (b *captureBackend) Respond(_ context.Context, p contracts.Prompt, _ func(contracts.BackendEvent)) (string, error) {
	b.contexts = append(b.contexts, p.Context)
	b.texts = append(b.texts, p.Content)
	b.languages = append(b.languages, p.Language)
	return b.reply, nil
}
func (b *captureBackend) Close() error { return nil }

func writeDemoSkill(t *testing.T, workspace, body string) {
	t.Helper()
	writeTestSkill(t, filepath.Join(workspace, ".testbackend", "skills"), "demo", "a demo", body)
}

func writeTestSkill(t *testing.T, root, name, description, body string) {
	t.Helper()
	dir := filepath.Join(root, name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	content := "---\nname: " + name + "\ndescription: " + description + "\n---\n" + body
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestSkillRootsOrder(t *testing.T) {
	roots := skills.Roots("/work/repo", []string{"/opt/x"})
	if roots[0] != filepath.Join(string(filepath.Separator), "work", "repo", ".testbackend", "skills") {
		t.Fatalf("workspace root must come first, got %v", roots)
	}
	if roots[len(roots)-1] != "/opt/x" {
		t.Fatalf("extra roots must come last, got %v", roots)
	}
}

func TestSkillSessionNilForNativeBackend(t *testing.T) {
	isolateBridgeConfig(t, `{}`)
	if eng, err := newSkillSession(testLogger(), nativeBackend{}, t.TempDir(), nil).resolve(); eng != nil || !errors.Is(err, errSkillsOff) {
		t.Fatalf("native backend must get no engine, err = %v", err)
	}
	if eng, err := newSkillSession(testLogger(), plainBackend{}, t.TempDir(), nil).resolve(); eng == nil || err != nil {
		t.Fatalf("non-native backend must get an engine")
	}
}

func TestHubInjectsSkillMenuAndExpandsOnMarker(t *testing.T) {
	root := t.TempDir()
	writeDemoSkill(t, root, "DEMO BODY\n")
	eng := skills.NewEngine([]string{filepath.Join(root, ".testbackend", "skills")})

	resp := &captureBackend{reply: "ok <use-skill>demo</use-skill>"}

	sink := &recordSink{}
	if err := runOneTurn(context.Background(), sink, resp, nil, contracts.Event{T: eventwire.EventInput, Text: "hi"}, nil, eng, affordances{log: testLogger(), messages: testMessages()}, nil, 0); err != nil {
		t.Fatalf("turn failed: %v", err)
	}
	last := sink.events[len(sink.events)-1]
	if last.T != eventwire.EventReply || last.Text != "ok" {
		t.Fatalf("marker must be stripped from the delivered reply, got %+v", last)
	}
	if !strings.Contains(resp.contexts[0], "demo: a demo") {
		t.Fatalf("turn 1 context missing menu:\n%s", resp.contexts[0])
	}
	if strings.Contains(resp.contexts[0], "DEMO BODY") {
		t.Fatalf("turn 1 must not carry body yet:\n%s", resp.contexts[0])
	}

	if err := runOneTurn(context.Background(), &recordSink{}, resp, nil, contracts.Event{T: eventwire.EventInput, Text: "again"}, nil, eng, affordances{log: testLogger(), messages: testMessages()}, nil, 0); err != nil {
		t.Fatalf("turn 2 failed: %v", err)
	}
	if !strings.Contains(resp.contexts[1], "DEMO BODY") {
		t.Fatalf("turn 2 context missing expanded body:\n%s", resp.contexts[1])
	}
}

func TestHubSkipsInjectionWhenEngineNil(t *testing.T) {
	resp := &captureBackend{reply: "ok"}
	if err := runOneTurn(context.Background(), &recordSink{}, resp, nil, contracts.Event{T: eventwire.EventInput, Text: "hi"}, nil, nil, affordances{log: testLogger(), messages: testMessages()}, nil, 0); err != nil {
		t.Fatalf("turn failed: %v", err)
	}
	if resp.contexts[0] != "" {
		t.Fatalf("nil engine must leave context empty, got %q", resp.contexts[0])
	}
}
