package skillcmd

import (
	"bytes"
	"errors"
	"io/fs"
	"log/slog"
	"maps"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/skilllibrary"
)

func promotable() memory {
	return holding(
		contracts.Node{Key: "agents/ana/skills/deploy", Kind: contracts.KindSkill, Title: "Deploy the branch", Body: "step one", Meta: map[string]string{contracts.MetaState: contracts.StateActive}},
		contracts.Node{Key: "skills/common", Kind: contracts.KindSkill, Title: "Common", Body: "common body"},
		contracts.Node{Key: "agents/ana/skills/old", Kind: contracts.KindSkill, Title: "Old", Body: "x", Meta: map[string]string{contracts.MetaState: contracts.StateArchived}},
		contracts.Node{Key: "agents/ana/skills/empty", Kind: contracts.KindSkill, Title: "Empty", Body: "  "},
		contracts.Node{Key: "skills/bad name", Kind: contracts.KindSkill, Title: "Bad", Body: "body"},
		contracts.Node{Key: "notes/ana", Kind: contracts.NodeKind("note"), Title: "Note", Body: "a note"},
	)
}

func TestPromoteCopiesALearnedSkillAsALearnedSourceAndLeavesTheMemory(t *testing.T) {
	b := newBench(t)
	b.memory = promotable()
	before := maps.Clone(b.memory.nodes)

	text := b.mustRun(t, local, "promote", "agents/ana/skills/deploy")
	if !strings.Contains(text, "deploy") || !strings.Contains(text, "not modified") {
		t.Fatalf("promote = %q, want the name and the untouched memory", text)
	}
	skill, err := b.library.Get("deploy")
	if err != nil || skill.Source() != skilllibrary.SourceLearned {
		t.Fatalf("promoted skill = %v, %v; want learned", skill.Source(), err)
	}
	content, err := b.library.OpenVersion("deploy", 1)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if closeErr := content.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	})
	rendered, err := fs.ReadFile(content.FS(), skilllibrary.MarkdownFile)
	if err != nil {
		t.Fatal(err)
	}
	want := "---\nname: deploy\ndescription: Deploy the branch\n---\nstep one\n"
	if string(rendered) != want {
		t.Fatalf("promoted SKILL.md = %q, want %q", rendered, want)
	}
	if !maps.EqualFunc(b.memory.nodes, before, func(a, b contracts.Node) bool { return a.Body == b.Body && a.Title == b.Title }) {
		t.Fatal("promote changed the memory")
	}
}

func TestPromoteTakesTheNameFromTheKeyOrFromAs(t *testing.T) {
	b := newBench(t)
	b.memory = promotable()

	b.mustRun(t, local, "promote", "skills/common", "--as=shared")
	if _, err := b.library.Get("shared"); err != nil {
		t.Fatalf("--as did not name the skill: %v", err)
	}
	b.mustRun(t, local, "promote", "skills/bad name", "--as=fine")
	if _, err := b.library.Get("fine"); err != nil {
		t.Fatalf("--as did not rescue an unusable key: %v", err)
	}
}

func TestPromoteRefusesWhatCannotBeProjected(t *testing.T) {
	b := newBench(t)
	b.memory = promotable()
	reasons := map[string]string{
		"skills/missing":          "no memory at key",
		"agents/ana/skills/old":   "is archived or not active",
		"agents/ana/skills/empty": "has no body",
		"skills/bad name":         "cannot name a skill folder",
		"notes/ana":               "is not a skill",
	}
	for key, reason := range reasons {
		_, err := b.run(t, local, "promote", key)
		if err == nil || !strings.Contains(err.Error(), reason) {
			t.Fatalf("promote of %q: err = %v, want the reason %q", key, err, reason)
		}
	}
	if _, err := b.library.Get("ana"); err == nil {
		t.Fatal("a refused promote left a skill behind")
	}
}

func TestPromoteRefusesAnExistingName(t *testing.T) {
	b := newBench(t)
	b.memory = promotable()
	b.mustRun(t, local, "create", "common", "--body="+markdown("common", "library"))
	if _, err := b.run(t, local, "promote", "skills/common"); err == nil {
		t.Fatal("promote over an existing name succeeded")
	}
	skill, err := b.library.Get("common")
	if err != nil || len(skill.Versions()) != 1 {
		t.Fatalf("existing name gained versions: %v", err)
	}
}

func TestPromoteAnUnreadableMemoryHidesItsCauseFromALinkedPerson(t *testing.T) {
	b := newBench(t)
	b.memory = promotable()
	b.memory.recallErr = errors.New("open /srv/herrscher/memory/ana.db: permission denied")
	var logs bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })

	_, err := b.run(t, alice, "promote", "agents/ana/skills/deploy")
	if err == nil || strings.Contains(err.Error(), "/srv") || strings.Contains(err.Error(), "permission denied") {
		t.Fatalf("linked promote err = %v, want the neutral unknown-key reply without the cause", err)
	}
	if got := logs.String(); !strings.Contains(got, "permission denied") || !strings.Contains(got, "agents/ana/skills/deploy") {
		t.Fatalf("daemon log = %q, want the key and the cause hidden from the linked person", got)
	}
	_, err = b.run(t, local, "promote", "agents/ana/skills/deploy")
	if err == nil || !strings.Contains(err.Error(), "permission denied") {
		t.Fatalf("local promote err = %v, want the cause for the local operator", err)
	}
}
