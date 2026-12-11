package bridge

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/skills"
)

func writeAgentBudget(t *testing.T, agentsRoot, name, content string) {
	t.Helper()
	dir := filepath.Join(agentsRoot, name)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "skills-budget"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestSkillMenuNoticeIsLocalized(t *testing.T) {
	cases := []struct {
		lang i18n.Language
		want []string
	}{
		{lang: i18n.English, want: []string{"Skills hidden from this list: 3", "/work/.testbackend/skills, /home/.testbackend/skills"}},
		{lang: i18n.French, want: []string{"Compétences masquées de cette liste : 3", "/work/.testbackend/skills, /home/.testbackend/skills"}},
	}
	for _, tc := range cases {
		got := newSkillNotices(tc.lang, newBridgeMessages(testLogger())).MenuMore(3, []string{"/work/.testbackend/skills", "/home/.testbackend/skills"})
		for _, want := range tc.want {
			if !strings.Contains(got, want) {
				t.Fatalf("%s menu notice must contain %q, got %q", tc.lang, want, got)
			}
		}
	}
}

func TestSkillMenuNoticeIsSingularWhenOneSkillIsHidden(t *testing.T) {
	dirs := []string{"/work/.testbackend/skills", "/home/.testbackend/skills"}
	cases := []struct {
		lang i18n.Language
		want string
	}{
		{lang: i18n.English, want: "Skill hidden from this list: 1. Each skill is a folder with a SKILL.md file, and the hidden one sits in these directories: /work/.testbackend/skills, /home/.testbackend/skills."},
		{lang: i18n.French, want: "Compétence masquée de cette liste : 1. Chaque compétence est un dossier contenant un fichier SKILL.md, et la masquée se trouve dans ces dossiers : /work/.testbackend/skills, /home/.testbackend/skills."},
	}
	for _, tc := range cases {
		got := newSkillNotices(tc.lang, newBridgeMessages(testLogger())).MenuMore(1, dirs)
		if got != tc.want {
			t.Fatalf("%s menu notice for one hidden skill: got %q, want %q", tc.lang, got, tc.want)
		}
	}
}

func TestSkillExpansionCutIsLocalized(t *testing.T) {
	cases := []struct {
		lang i18n.Language
		want string
	}{
		{lang: i18n.English, want: "The pdf-fill skill is cut here"},
		{lang: i18n.French, want: "La compétence pdf-fill est coupée"},
	}
	for _, tc := range cases {
		got := newSkillNotices(tc.lang, newBridgeMessages(testLogger())).ExpansionCut("pdf-fill", "/skills/pdf-fill/SKILL.md")
		if !strings.Contains(got, tc.want) || !strings.Contains(got, "/skills/pdf-fill/SKILL.md") {
			t.Fatalf("%s expansion notice must name the skill and its file, got %q", tc.lang, got)
		}
	}
}

func TestAgentSkillBudgetFollowsEachAgent(t *testing.T) {
	root := t.TempDir()
	writeAgentBudget(t, root, "alpha", `{"menuTokens":300,"expansionTokens":2000}`)
	writeAgentBudget(t, root, "beta", `{"menuTokens":900}`)
	if err := os.MkdirAll(filepath.Join(root, "gamma"), 0o700); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name string
		want skills.Budget
	}{
		{name: "alpha", want: skills.Budget{Menu: 300, Expansions: 2000}},
		{name: "beta", want: skills.Budget{Menu: 900}},
		{name: "gamma", want: skills.Budget{}},
		{name: "", want: skills.Budget{}},
	}
	for _, tc := range cases {
		got, err := AgentSkillBudget(root, tc.name)
		if err != nil {
			t.Fatalf("agent %q: %v", tc.name, err)
		}
		if got != tc.want {
			t.Fatalf("agent %q budget = %+v, want %+v", tc.name, got, tc.want)
		}
	}
}

func TestAgentSkillBudgetMalformedIsALocalizedError(t *testing.T) {
	root := t.TempDir()
	writeAgentBudget(t, root, "alpha", `{"menuToken":300}`)

	_, err := AgentSkillBudget(root, "alpha")
	if err == nil {
		t.Fatal("a skills-budget file with an unknown field must be refused, not ignored")
	}
	if _, ok := errors.AsType[*agent.BudgetError](err); !ok {
		t.Fatalf("the error must be the typed skills budget error, got %T", err)
	}
	english := skillBudgetText(err, newBridgeMessages(testLogger()), i18n.English)
	if !strings.Contains(english, "The skills budget of agent alpha cannot be read") {
		t.Fatalf("english error must name the agent, got %q", english)
	}
	french := skillBudgetText(err, newBridgeMessages(testLogger()), i18n.French)
	if !strings.Contains(french, "Le budget des compétences de l'agent alpha est illisible") {
		t.Fatalf("french error must name the agent, got %q", french)
	}
}

func TestSkillMenuAboveItsFloorIsAccepted(t *testing.T) {
	isolateBridgeConfig(t, `{}`)
	workspace := t.TempDir()
	writeDemoSkill(t, workspace, "DEMO BODY\n")
	eng, err := newSkillSession(testLogger(), plainBackend{}, workspace, sequenceBudget(skills.Budget{Menu: 100_000})).resolve()
	if err != nil || eng == nil {
		t.Fatalf("a menu budget above its floor must build the engine, got %v, %v", eng, err)
	}
}

func TestSkillMenuNoticeIsSingularWhenExactlyOneSkillIsHidden(t *testing.T) {
	cases := []struct {
		lang i18n.Language
		want string
		none string
	}{
		{lang: i18n.English, want: "Skill hidden from this list: 1.", none: "Skills hidden from this list"},
		{lang: i18n.French, want: "Compétence masquée de cette liste : 1.", none: "Compétences masquées de cette liste"},
	}
	for _, tc := range cases {
		root := t.TempDir()
		writeTestSkill(t, root, "alpha", "first skill", "BODY\n")
		writeTestSkill(t, root, "beta", strings.Repeat("a long description of the second skill ", 12), "BODY\n")
		eng := skills.NewEngine([]string{root})
		notes := newSkillNotices(tc.lang, newBridgeMessages(testLogger()))

		floor := eng.MenuFloor(notes)
		var menu string
		found := false
		for budget := floor; budget <= floor+4096 && !found; budget++ {
			eng.SetBudget(skills.Budget{Menu: budget})
			menu = eng.Menu("", notes)
			listed := strings.Count(menu, "- alpha: ") + strings.Count(menu, "- beta: ")
			found = listed == 1
		}
		if !found {
			t.Fatalf("%s: no menu budget hides exactly one of the two skills", tc.lang)
		}
		if !strings.Contains(menu, tc.want) {
			t.Fatalf("%s menu with one hidden skill must carry the singular notice %q, got %q", tc.lang, tc.want, menu)
		}
		if strings.Contains(menu, tc.none) {
			t.Fatalf("%s menu with one hidden skill must not use the plural notice, got %q", tc.lang, menu)
		}
	}
}

func TestUnreadableSkillsBudgetReplyNeverNamesTheAgentsRoot(t *testing.T) {
	cases := []struct {
		name string
		lang i18n.Language
		want string
	}{
		{"en", i18n.English, "The skills budget of agent alpha cannot be read ("},
		{"fr", i18n.French, "Le budget des compétences de l'agent alpha est illisible ("},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			if err := os.MkdirAll(filepath.Join(root, "alpha", "skills-budget"), 0o700); err != nil {
				t.Fatal(err)
			}
			reply := refusedBudgetReply(t, root, tc.lang)
			if !strings.Contains(reply, tc.want) {
				t.Fatalf("reply = %q, want %q", reply, tc.want)
			}
			if strings.Contains(reply, root) {
				t.Fatalf("reply = %q, must not name the agents root to the channel", reply)
			}
		})
	}
}

func refusedBudgetReply(t *testing.T, root string, lang i18n.Language) string {
	t.Helper()
	_, budgetErr := AgentSkillBudget(root, "alpha")
	if budgetErr == nil {
		t.Fatal("a skills-budget that cannot be read must be refused")
	}
	sink := &recordSink{}
	if err := refuseBudget(testLogger(), sink, contracts.Event{T: eventwire.EventInput, Text: "go"}, budgetErr, affordances{log: testLogger(), skillMessages: newBridgeMessages(testLogger())}, lang); err != nil {
		t.Fatalf("refuseBudget: %v", err)
	}
	return replyText(t, sink)
}

func TestDanglingSkillsBudgetLinkIsRefusedWithoutThePath(t *testing.T) {
	cases := []struct {
		name string
		lang i18n.Language
		want string
	}{
		{"en", i18n.English, "The skills budget of agent alpha cannot be read ("},
		{"fr", i18n.French, "Le budget des compétences de l'agent alpha est illisible ("},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			dir := filepath.Join(root, "alpha")
			if err := os.MkdirAll(dir, 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(filepath.Join(root, "gone", "budget.json"), filepath.Join(dir, "skills-budget")); err != nil {
				t.Skipf("symlinks unavailable: %v", err)
			}
			reply := refusedBudgetReply(t, root, tc.lang)
			if !strings.Contains(reply, tc.want) {
				t.Fatalf("reply = %q, want %q", reply, tc.want)
			}
			if strings.Contains(reply, root) {
				t.Fatalf("reply = %q, must not name the agents root to the channel", reply)
			}
		})
	}
}

func TestDanglingAgentHomeIsRefusedWithoutThePath(t *testing.T) {
	cases := []struct {
		name string
		lang i18n.Language
		want string
	}{
		{"en", i18n.English, "The skills budget directory of agent alpha cannot be read ("},
		{"fr", i18n.French, "Le répertoire du budget des compétences de l'agent alpha est illisible ("},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			if err := os.Symlink(filepath.Join(root, "gone"), filepath.Join(root, "alpha")); err != nil {
				t.Skipf("symlinks unavailable: %v", err)
			}
			reply := refusedBudgetReply(t, root, tc.lang)
			if !strings.Contains(reply, tc.want) {
				t.Fatalf("reply = %q, want %q", reply, tc.want)
			}
			if strings.Contains(reply, root) {
				t.Fatalf("reply = %q, must not name the agents root to the channel", reply)
			}
		})
	}
}

func TestAbsentAgentDirectoryGivesNoBudgetReply(t *testing.T) {
	budget, err := AgentSkillBudget(t.TempDir(), "alpha")
	if err != nil || budget != (skills.Budget{}) {
		t.Fatalf("an absent agent directory must give no budget, got %+v, %v", budget, err)
	}
}

func TestAbsentAgentsRootGivesNoBudgetReply(t *testing.T) {
	budget, err := AgentSkillBudget(filepath.Join(t.TempDir(), "agents"), "alpha")
	if err != nil || budget != (skills.Budget{}) {
		t.Fatalf("an absent agents root must give no budget, got %+v, %v", budget, err)
	}
}

func TestDanglingAgentsRootIsRefusedWithoutThePath(t *testing.T) {
	cases := []struct {
		name string
		lang i18n.Language
		want string
	}{
		{"en", i18n.English, "The skills budget directory of agent alpha cannot be read ("},
		{"fr", i18n.French, "Le répertoire du budget des compétences de l'agent alpha est illisible ("},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			parent := t.TempDir()
			root := filepath.Join(parent, "agents")
			if err := os.Symlink(filepath.Join(parent, "gone"), root); err != nil {
				t.Skipf("symlinks unavailable: %v", err)
			}
			reply := refusedBudgetReply(t, root, tc.lang)
			if !strings.Contains(reply, tc.want) {
				t.Fatalf("reply = %q, want %q", reply, tc.want)
			}
			if strings.Contains(reply, parent) || strings.Contains(reply, root) {
				t.Fatalf("reply = %q, must not name the agents root to the channel", reply)
			}
		})
	}
}
