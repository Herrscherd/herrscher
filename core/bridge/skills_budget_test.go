package bridge

import (
	"io/fs"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/skills"
)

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

func TestSkillMenuAboveItsFloorIsAccepted(t *testing.T) {
	isolateBridgeConfig(t, `{}`)
	workspace := t.TempDir()
	writeDemoSkill(t, workspace, "DEMO BODY\n")
	eng, err := budgetedSkillSession(plainBackend{}, workspace, sequenceBudget(SkillBudget{Menu: 100_000})).resolve()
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

		floor := eng.MenuFloor(notes.MenuMore)
		var menu string
		found := false
		for budget := floor; budget <= floor+4096 && !found; budget++ {
			eng.LimitMenu(budget)
			menu = eng.Menu("", notes.MenuMore)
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

func TestUnusableSkillsBudgetNamesTheAgentInEachLanguage(t *testing.T) {
	cases := []struct {
		lang i18n.Language
		want string
	}{
		{lang: i18n.English, want: "The skills budget of agent alpha cannot be read"},
		{lang: i18n.French, want: "Le budget des compétences de l'agent alpha est illisible"},
	}
	for _, tc := range cases {
		got := budgetRefusalText(unusableBudget(skillsBudget), newBridgeMessages(testLogger()), tc.lang)
		if !strings.Contains(got, tc.want) {
			t.Fatalf("%s refusal must contain %q, got %q", tc.lang, tc.want, got)
		}
	}
}

func TestABudgetNeverNamesThePathOfItsFile(t *testing.T) {
	stored := &BudgetFileError{Err: &fs.PathError{Op: "read", Path: "/srv/agents/alpha/skills-budget", Err: errBudgetFile}}
	refused := &budgetError{kind: skillsBudget, agent: "alpha", err: stored}
	for _, lang := range []i18n.Language{i18n.English, i18n.French} {
		got := budgetRefusalText(refused, newBridgeMessages(testLogger()), lang)
		if strings.Contains(got, "/srv/agents") || !strings.Contains(got, errBudgetFile.Error()) {
			t.Fatalf("%s refusal = %q, want the cause without the path", lang, got)
		}
	}
}

func TestSessionWithoutABudgetReaderIsUnbounded(t *testing.T) {
	budget, err := Budgets{}.skillReader()()
	if err != nil || budget != (SkillBudget{}) {
		t.Fatalf("no skills budget reader gave %+v, %v, want no limit", budget, err)
	}
	if read := (Budgets{}).recallReader(testMessages()); read != nil {
		t.Fatal("no memory budget reader must leave the recall unread")
	}
}
