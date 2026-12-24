package host

import (
	"bytes"
	"errors"
	"io/fs"
	"log/slog"
	"maps"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state/skilllibrary"
)

const skillPromoteStranger = "chat:stranger"

func skillPromoteMemory(t *testing.T) *fakeMemory {
	t.Helper()
	nodes := map[string]contracts.Node{
		"agents/ana/skills/deploy": {Key: "agents/ana/skills/deploy", Kind: contracts.KindSkill, Title: "Deploy the branch", Body: "step one", Meta: map[string]string{contracts.MetaState: contracts.StateActive}},
		"skills/common":            {Key: "skills/common", Kind: contracts.KindSkill, Title: "Common", Body: "common body"},
		"agents/ana/skills/old":    {Key: "agents/ana/skills/old", Kind: contracts.KindSkill, Title: "Old", Body: "x", Meta: map[string]string{contracts.MetaState: contracts.StateArchived}},
		"agents/ana/skills/empty":  {Key: "agents/ana/skills/empty", Kind: contracts.KindSkill, Title: "Empty", Body: "  "},
		"skills/bad name":          {Key: "skills/bad name", Kind: contracts.KindSkill, Title: "Bad", Body: "body"},
		"notes/ana":                {Key: "notes/ana", Kind: contracts.NodeKind("note"), Title: "Note", Body: "a note"},
	}
	return useFakeMemory(t, &fakeMemory{nodes: nodes})
}

func TestPromoteCopiesALearnedSkillAsALearnedSourceAndLeavesTheMemory(t *testing.T) {
	st := skillTestStore(t)
	h := skillTestHub(t, st)
	mem := skillPromoteMemory(t)
	before := maps.Clone(mem.nodes)

	text := skillTestMustRun(t, h, authz.LocalPrincipal, "skill", "promote", "agents/ana/skills/deploy")
	if !strings.Contains(text, "deploy") || !strings.Contains(text, "not modified") {
		t.Fatalf("promote = %q, want the name and the untouched memory", text)
	}
	skill, err := skillLibraryOf(st).Get("deploy")
	if err != nil || skill.Source() != skilllibrary.SourceLearned {
		t.Fatalf("promoted skill = %v, %v; want learned", skill.Source(), err)
	}
	content, err := skillLibraryOf(st).OpenVersion("deploy", 1)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if closeErr := content.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	})
	rendered, err := fs.ReadFile(content.FS(), skillMarkdownFile)
	if err != nil {
		t.Fatal(err)
	}
	want := "---\nname: deploy\ndescription: Deploy the branch\n---\nstep one\n"
	if string(rendered) != want {
		t.Fatalf("promoted SKILL.md = %q, want %q", rendered, want)
	}
	if !maps.EqualFunc(mem.nodes, before, func(a, b contracts.Node) bool { return a.Body == b.Body && a.Title == b.Title }) {
		t.Fatal("promote changed the memory")
	}
}

func TestPromoteTakesTheNameFromTheKeyOrFromAs(t *testing.T) {
	st := skillTestStore(t)
	h := skillTestHub(t, st)
	skillPromoteMemory(t)

	skillTestMustRun(t, h, authz.LocalPrincipal, "skill", "promote", "skills/common", "--as=shared")
	if _, err := skillLibraryOf(st).Get("shared"); err != nil {
		t.Fatalf("--as did not name the skill: %v", err)
	}
	skillTestMustRun(t, h, authz.LocalPrincipal, "skill", "promote", "skills/bad name", "--as=fine")
	if _, err := skillLibraryOf(st).Get("fine"); err != nil {
		t.Fatalf("--as did not rescue an unusable key: %v", err)
	}
}

func TestPromoteRefusesWhatCannotBeProjected(t *testing.T) {
	st := skillTestStore(t)
	h := skillTestHub(t, st)
	skillPromoteMemory(t)
	reasons := map[string]string{
		"skills/missing":          "no memory at key",
		"agents/ana/skills/old":   "is archived or not active",
		"agents/ana/skills/empty": "has no body",
		"skills/bad name":         "cannot name a skill folder",
		"notes/ana":               "is not a skill",
	}
	for key, reason := range reasons {
		_, err := skillTestRun(t, h, authz.LocalPrincipal, "skill", "promote", key)
		if err == nil || !strings.Contains(err.Error(), reason) {
			t.Fatalf("promote of %q: err = %v, want the reason %q", key, err, reason)
		}
	}
	if _, err := skillLibraryOf(st).Get("ana"); err == nil {
		t.Fatal("a refused promote left a skill behind")
	}
}

func TestPromoteRefusesAnExistingName(t *testing.T) {
	st := skillTestStore(t)
	h := skillTestHub(t, st)
	skillPromoteMemory(t)
	skillTestMustRun(t, h, authz.LocalPrincipal, "skill", "create", "common", "--body="+skillTestBody("common", "library"))
	if _, err := skillTestRun(t, h, authz.LocalPrincipal, "skill", "promote", "skills/common"); err == nil {
		t.Fatal("promote over an existing name succeeded")
	}
	skill, err := skillLibraryOf(st).Get("common")
	if err != nil || len(skill.Versions()) != 1 {
		t.Fatalf("existing name gained versions: %v", err)
	}
}

func TestPromoteIsRefusedToASessionAndToAPrincipalWithoutAPerson(t *testing.T) {
	st := skillTestStore(t)
	h := skillTestHub(t, st)
	skillPromoteMemory(t)
	for _, principal := range []string{authz.SessionPrefix + "revue", skillPromoteStranger} {
		if _, err := skillTestRun(t, h, principal, "skill", "promote", "skills/common"); err == nil {
			t.Fatalf("%s promoted a skill", principal)
		}
	}
	if _, err := skillLibraryOf(st).Get("common"); err == nil {
		t.Fatal("a refused promote left a skill behind")
	}
}

func TestPromoteAnUnreadableMemoryHidesItsCauseFromALinkedPerson(t *testing.T) {
	st := skillTestStore(t)
	h := skillTestHub(t, st)
	mem := skillPromoteMemory(t)
	mem.recallErr = errors.New("open /srv/herrscher/memory/ana.db: permission denied")
	var logs bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })

	_, err := skillTestRun(t, h, skillTestAlice, "skill", "promote", "agents/ana/skills/deploy")
	if err == nil || strings.Contains(err.Error(), "/srv") || strings.Contains(err.Error(), "permission denied") {
		t.Fatalf("linked promote err = %v, want the neutral unknown-key reply without the cause", err)
	}
	if got := logs.String(); !strings.Contains(got, "permission denied") || !strings.Contains(got, "agents/ana/skills/deploy") {
		t.Fatalf("daemon log = %q, want the key and the cause hidden from the linked person", got)
	}
	_, err = skillTestRun(t, h, authz.LocalPrincipal, "skill", "promote", "agents/ana/skills/deploy")
	if err == nil || !strings.Contains(err.Error(), "permission denied") {
		t.Fatalf("local promote err = %v, want the cause for the local operator", err)
	}
}
