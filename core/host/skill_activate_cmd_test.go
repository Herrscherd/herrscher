package host

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func skillActivateRegistry(t *testing.T, st *state.State) *cli.Registry {
	t.Helper()
	messages := clitext.NewMessages()
	lang := func() i18n.Language { return i18n.English }
	leaf, err := skillActivateLeaf(messages, lang, st)
	if err != nil {
		t.Fatal(err)
	}
	node, err := skillFamilyNode(messages, lang, leaf)
	if err != nil {
		t.Fatal(err)
	}
	reg := cli.NewRegistry(messages)
	if err := reg.MountNative(node); err != nil {
		t.Fatal(err)
	}
	return reg
}

func runSkillActivate(t *testing.T, reg *cli.Registry, argv ...string) (string, error) {
	t.Helper()
	return dispatchText(t.Context(), reg, append([]string{"skill", "activate"}, argv...))
}

func TestSkillActivateOffRemovesASkillTheLibraryNoLongerHolds(t *testing.T) {
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := st.SetSkillDefaultUse(state.SkillActivation{Name: "web"}, true); err != nil {
		t.Fatal(err)
	}
	reg := skillActivateRegistry(t, st)

	if _, err := runSkillActivate(t, reg, "web", "--default", "--off"); err != nil {
		t.Fatalf("off on a skill in the set = %v, want it removed without the library", err)
	}
	if st.SkillDefaultUseHas("web") {
		t.Fatal("web is still in the default set after --off")
	}
}

func TestSkillActivateOffNamesAnUnknownSkillThatIsNotInTheSet(t *testing.T) {
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	reg := skillActivateRegistry(t, st)

	_, err := runSkillActivate(t, reg, "ghost", "--default", "--off")
	if err == nil || !strings.Contains(err.Error(), "no skill ghost in the library") {
		t.Fatalf("off on an unknown skill = %v, want the unknown-skill refusal", err)
	}
}

func TestSkillActivateNamesAnInvalidSkillNameApart(t *testing.T) {
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	reg := skillActivateRegistry(t, st)

	_, err := runSkillActivate(t, reg, "a/b", "--default")
	if err == nil || !strings.Contains(err.Error(), "is not a valid skill name") {
		t.Fatalf("activate of a malformed name = %v, want the invalid-name refusal", err)
	}
}

func TestSkillActivateReportsTheCleanedConditionItRecords(t *testing.T) {
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	createHostLibrarySkill(t, skillLibraryRoot(st.Path()), "web")
	reg := skillActivateRegistry(t, st)
	const typed = "docs//a/../b.md"

	text, err := runSkillActivate(t, reg, "web", "--default", "--when", typed)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(text, typed) || !strings.Contains(text, "docs/b.md") {
		t.Fatalf("text = %q, want the recorded condition docs/b.md and not the typed one", text)
	}

	res, err := reg.Dispatch(t.Context(), []string{"skill", "activate", "web", "--default", "--when", typed, "--json"})
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := cli.Render(clitext.NewMessages(), res, nil, true, i18n.English)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(encoded, `"condition":"docs/b.md"`) || !strings.Contains(encoded, `"active":true`) {
		t.Fatalf("json = %s, want the recorded condition and active true", encoded)
	}
}
