package bridge

import (
	"context"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/backend"
	"github.com/Herrscherd/herrscher-contracts/memory"
)

type skillOrch struct {
	plainOrch

	learned []memory.Node
	used    [][]string
}

func (o *skillOrch) LearnedSkills(context.Context) ([]memory.Node, error) {
	return o.learned, nil
}

func (o *skillOrch) SkillUsed(_ context.Context, names []string) {
	o.used = append(o.used, append([]string(nil), names...))
}

func TestReportSkillUseForwardsOnlyWhatWasActivated(t *testing.T) {
	o := &skillOrch{}

	reportSkillUse(context.Background(), o, []string{"alpha", "beta"})
	reportSkillUse(context.Background(), o, nil)

	if len(o.used) != 1 {
		t.Fatalf("forwarded %d times, want 1 (an idle turn must not cost a memory write): %v", len(o.used), o.used)
	}
	if len(o.used[0]) != 2 || o.used[0][0] != "alpha" || o.used[0][1] != "beta" {
		t.Errorf("forwarded %v", o.used[0])
	}
}

func TestReportSkillUseIsSilentWithoutTheCapability(_ *testing.T) {
	reportSkillUse(context.Background(), plainOrch{}, []string{"alpha"})
	reportSkillUse(context.Background(), nil, []string{"alpha"})
}

func TestRunUntilClosedProjectsAndListsTheSkillsOfItsDirectory(t *testing.T) {
	t.Setenv("HERRSCHER_STATE_DIR", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	t.Chdir(t.TempDir())
	dir := t.TempDir()
	orch := &skillOrch{learned: []memory.Node{{Key: "agents/a/skills/brask-release", Kind: memory.KindSkill, Title: "release the Brask repository", Body: "Run make tag, then make ship ZONE=4."}}}
	in := make(chan contracts.Event, 1)
	in <- contracts.Event{Body: contracts.InputEvent{Text: "release it"}}
	close(in)
	be := &captureBackend{reply: "ok"}

	session := Session{Channel: "channel", Dir: dir, Skills: testSkills()}
	if err := RunUntilClosed(context.Background(), testLogger(), session, func(string) (backend.Backend, error) { return be, nil }, orch, in, make(chan contracts.Event, 8)); err != nil {
		t.Fatalf("RunUntilClosed: %v", err)
	}
	if len(be.contexts) != 1 || !strings.Contains(be.contexts[0], "brask-release") {
		t.Fatalf("turn context %q lists no skill of the session directory, the working directory being elsewhere", be.contexts)
	}
}
