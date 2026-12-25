package skillcmd

import (
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/contextwindow"
	"github.com/Herrscherd/herrscher/core/internal/skilllibrary"
)

func learned(key, description string, meta map[string]string) contracts.Node {
	return contracts.Node{Key: key, Kind: contracts.KindSkill, Title: description, Body: "corps", Meta: meta}
}

func described(name, description string) string {
	return "---\nname: " + name + "\ndescription: " + description + "\n---\nbody\n"
}

func onlyRow(t *testing.T, b *bench) row {
	t.Helper()
	rows := b.rows(t, local)
	if len(rows) != 1 {
		t.Fatalf("the skill list = %+v, want one row", rows)
	}
	return rows[0]
}

func offers(rows []row) map[string]bool {
	offered := make(map[string]bool, len(rows))
	for at := range rows {
		offered[rows[at].Origin+"/"+rows[at].Name] = rows[at].Offered
	}
	return offered
}

func assertOffers(t *testing.T, b *bench, want map[string]bool) {
	t.Helper()
	if offered := offers(b.rows(t, local)); !maps.Equal(offered, want) {
		t.Fatalf("the skills and whether each is offered = %v, want %v", offered, want)
	}
}

func TestTheSkillListCarriesLearnedAndInstalledSkills(t *testing.T) {
	b := newBench(t)
	installed := b.install(t, "ship", described("ship", "Ship the branch"))
	b.memory = holding(learned("deploy", "", map[string]string{contracts.MetaApproved: "yes", contracts.MetaLastSeen: "2026-12-01"}))
	rows := b.rows(t, local)
	if deploy := rowNamed(t, rows, "deploy"); deploy.Origin != originLearned || !deploy.Approved || deploy.LastSeen != "2026-12-01" {
		t.Fatalf("learned skill = %+v", deploy)
	}
	if ship := rowNamed(t, rows, "ship"); ship.Origin != originInstalled || ship.Description != "Ship the branch" || ship.Path != installed {
		t.Fatalf("installed skill = %+v", ship)
	}
}

func TestALearnedSkillIsNamedByItsKeyAndLabelledByItsTail(t *testing.T) {
	b := newBench(t)
	b.memory = holding(learned("agents/alpha/skills/deploy", "Deploy the branch", nil))
	if listed := onlyRow(t, b); listed.Name != "agents/alpha/skills/deploy" || listed.Label != "deploy" || listed.Description != "Deploy the branch" {
		t.Fatalf("learned skill = %+v, want the key as name, the tail as label and the menu description", listed)
	}
}

func TestEachSkillOfTheSameTailHasADistinctName(t *testing.T) {
	b := newBench(t)
	b.install(t, "deploy", described("deploy", "Installed"))
	b.memory = holding(learned("agents/alpha/skills/deploy", "Alpha", nil), learned("agents/beta/skills/deploy", "Beta", nil))
	rows := b.rows(t, local)
	origins := make(map[string]string, len(rows))
	for at := range rows {
		if rows[at].Label != "deploy" {
			t.Fatalf("row %+v, want label deploy", rows[at])
		}
		origins[rows[at].Name] = rows[at].Origin
	}
	want := map[string]string{
		"agents/alpha/skills/deploy": originLearned,
		"agents/beta/skills/deploy":  originLearned,
		"deploy":                     originInstalled,
	}
	if len(rows) != len(want) || !maps.Equal(origins, want) {
		t.Fatalf("names and origins = %v in %d rows, want %v", origins, len(rows), want)
	}
}

func TestTheScopeOfALearnedSkillFollowsItsKeyAndItsApproval(t *testing.T) {
	approved := map[string]string{contracts.MetaApproved: "true"}
	cases := []struct {
		name    string
		key     string
		meta    map[string]string
		sharing string
		scope   string
		agents  []string
	}{
		{"private to its agent", "agents/alpha/skills/deploy", nil, sharingPrivate, scopeAgent, []string{"alpha"}},
		{"approved for the project", "agents/alpha/skills/deploy", approved, sharingApproved, scopeProject, nil},
		{"outside the skills directory", "agents/alpha/notes/deploy", nil, sharingPrivate, scopeAgent, nil},
		{"outside the agent layout", "notes/alpha/skills/deploy", nil, sharingPrivate, scopeAgent, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			b := newBench(t)
			b.memory = holding(learned(tc.key, "Deploy", tc.meta))
			listed := onlyRow(t, b)
			if listed.Name != tc.key || listed.Label != "deploy" || listed.Sharing != tc.sharing || listed.Scope != tc.scope || !slices.Equal(listed.Agents, tc.agents) {
				t.Fatalf("row = %+v, want sharing %s and scope %s for the agents %v", listed, tc.sharing, tc.scope, tc.agents)
			}
		})
	}
}

func TestTheMenuDescriptionIsNormalizedAsTheEngineWritesIt(t *testing.T) {
	for _, typed := range []string{"Deploy the branch", "  Deploy   the branch "} {
		b := newBench(t)
		b.memory = holding(learned("agents/alpha/skills/deploy", typed, nil))
		want := contextwindow.EstimateBytes(len("- deploy: Deploy the branch\n"))
		if listed := onlyRow(t, b); listed.Description != "Deploy the branch" || listed.MenuTokens != want {
			t.Fatalf("row = %+v, want the description without extra spaces and %d menu tokens", listed, want)
		}
	}
}

func TestAnInstalledSkillIsOfTheUserWithItsVersionAndMenuTokens(t *testing.T) {
	b := newBench(t)
	b.install(t, "rust-book", "---\nname: rust-book\ndescription: Rust\nversion: 14\n---\nbody\n")
	listed := onlyRow(t, b)
	if listed.Version != "14" || listed.MenuTokens != contextwindow.EstimateBytes(len("- rust-book: Rust\n")) {
		t.Fatalf("installed row = %+v, want version 14 and its menu tokens", listed)
	}
	if listed.Scope != scopeUser || len(listed.Agents) != 0 {
		t.Fatalf("installed row = %+v, want scope user with no owner", listed)
	}
}

func TestTheConfiguredFoldersAreUserSkills(t *testing.T) {
	b := newBench(t)
	root := t.TempDir()
	folder := filepath.Join(root, "ship")
	writeFile(t, filepath.Join(folder, skilllibrary.MarkdownFile), described("ship", "Ship"), 0o600)
	b.settings.Roots = []string{root}
	listed := onlyRow(t, b)
	if listed.Origin != originConfig || listed.Scope != scopeUser || listed.Name != folder || listed.Label != "ship" || listed.Path != folder || !listed.Offered {
		t.Fatalf("configured row = %+v, want the config origin, scope user and the folder as name", listed)
	}
}

func TestNoSkillIsOfferedWhenSkillsAreSwitchedOff(t *testing.T) {
	b := newBench(t)
	b.install(t, "ship", described("ship", "Ship"))
	b.memory = holding(learned("agents/alpha/skills/deploy", "Deploy", nil))
	b.settings.Offered = false
	assertOffers(t, b, map[string]bool{
		originLearned + "/agents/alpha/skills/deploy": false,
		originInstalled + "/ship":                     false,
	})
}

func TestEachAgentIsOfferedItsOwnSkillAndTheInstalledOneBehindIt(t *testing.T) {
	b := newBench(t)
	b.install(t, "deploy", described("deploy", "Installed"))
	b.memory = holding(learned("agents/alpha/skills/deploy", "Alpha", nil), learned("agents/beta/skills/deploy", "Beta", nil))
	assertOffers(t, b, map[string]bool{
		originLearned + "/agents/alpha/skills/deploy": true,
		originLearned + "/agents/beta/skills/deploy":  true,
		originInstalled + "/deploy":                   true,
	})
}

func TestAConfiguredSkillMaskedByAnInstalledOneIsNotOffered(t *testing.T) {
	b := newBench(t)
	b.install(t, "ship", described("ship", "Installed"))
	root := t.TempDir()
	folder := filepath.Join(root, "ship")
	writeFile(t, filepath.Join(folder, skilllibrary.MarkdownFile), described("ship", "Configured"), 0o600)
	b.settings.Roots = []string{root}
	assertOffers(t, b, map[string]bool{
		originInstalled + "/ship":   true,
		originConfig + "/" + folder: false,
	})
}

func TestAnArchivedOrEmptyLearnedSkillIsNotOffered(t *testing.T) {
	b := newBench(t)
	b.install(t, "deploy", described("deploy", "Installed"))
	empty := learned("agents/alpha/skills/deploy", "Empty", nil)
	empty.Body = " \n"
	b.memory = holding(
		learned("agents/alpha/skills/ship", "Archived", map[string]string{contracts.MetaState: contracts.StateArchived}),
		empty,
		learned("projects/p/skills/deploy", "Shared", nil),
	)
	assertOffers(t, b, map[string]bool{
		originLearned + "/agents/alpha/skills/ship":   false,
		originLearned + "/agents/alpha/skills/deploy": false,
		originLearned + "/projects/p/skills/deploy":   true,
		originInstalled + "/deploy":                   false,
	})
}

func TestTheSharedTwinOfAnEmptyPrivateSkillIsOffered(t *testing.T) {
	b := newBench(t)
	empty := learned("agents/alpha/skills/deploy", "Private", nil)
	empty.Body = " \n"
	b.memory = holding(learned("agents/alpha/skills/ship", "Ship", nil), empty, learned("projects/p/skills/deploy", "Shared", nil))
	assertOffers(t, b, map[string]bool{
		originLearned + "/agents/alpha/skills/ship":   true,
		originLearned + "/agents/alpha/skills/deploy": false,
		originLearned + "/projects/p/skills/deploy":   true,
	})
}

func TestOneSharedSkillIsOfferedPerLabel(t *testing.T) {
	b := newBench(t)
	b.memory = holding(learned("projects/p/skills/deploy", "Shared p", nil), learned("projects/q/skills/deploy", "Shared q", nil))
	assertOffers(t, b, map[string]bool{
		originLearned + "/projects/p/skills/deploy": true,
		originLearned + "/projects/q/skills/deploy": false,
	})
}

func TestTheRankIsTakenOverTheWholeListNotOnePage(t *testing.T) {
	const page = 50
	b := newBench(t)
	b.install(t, "ship", described("ship", "Installed"))
	nodes := []contracts.Node{learned("projects/p/skills/ship", "Shared", nil)}
	for at := range page {
		nodes = append(nodes, learned(fmt.Sprintf("agents/alpha/skills/s%02d", at), "Filler", nil))
	}
	b.memory = holding(nodes...)
	rows := b.rows(t, local)
	if rowNamed(t, rows, "ship").Offered {
		t.Fatalf("installed ship is offered although the shared ship wins in the whole list: %+v", rows)
	}
	if shown := len(rows) - 1; shown != page {
		t.Fatalf("%d learned rows listed, want the page of %d", shown, page)
	}
}

func TestASharedSkillStaysBesideThePrivateOnesOfItsName(t *testing.T) {
	b := newBench(t)
	b.install(t, "alpha", described("alpha", "Installed"))
	b.memory = holding(
		learned("agents/alpha/skills/alpha", "Alpha", nil),
		learned("agents/beta/skills/alpha", "Beta", nil),
		learned("projects/p/skills/shared", "Shared", nil),
		learned("agents/alpha/skills/shared", "Private", nil),
	)
	assertOffers(t, b, map[string]bool{
		originLearned + "/agents/alpha/skills/alpha":  true,
		originLearned + "/agents/beta/skills/alpha":   true,
		originLearned + "/projects/p/skills/shared":   true,
		originLearned + "/agents/alpha/skills/shared": true,
		originInstalled + "/alpha":                    true,
	})
}
