package host

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/skilllibrary"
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
	node, err := skillFamilyNode(messages, lang, st, leaf)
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
	return dispatchText(principalCtx(t, authz.LocalPrincipal), reg, append([]string{"skill", "activate"}, argv...))
}

func TestSkillActivateOffRemovesASkillTheLibraryNoLongerHolds(t *testing.T) {
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := st.SetSkillDefaultUse(skilllibrary.Activation{Name: "web"}, true); err != nil {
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
	if err == nil || !strings.Contains(err.Error(), "no skill named ghost in the library") {
		t.Fatalf("off on an unknown skill = %v, want the unknown-skill refusal", err)
	}
}

func TestSkillActivateNamesAnInvalidSkillNameApart(t *testing.T) {
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	reg := skillActivateRegistry(t, st)

	_, err := runSkillActivate(t, reg, "a/b", "--default")
	if err == nil || !strings.Contains(err.Error(), "must be one visible directory name") {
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

	res, err := reg.Dispatch(principalCtx(t, authz.LocalPrincipal), []string{"skill", "activate", "web", "--default", "--when", typed, "--json"})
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

func skillActivateAgentState(t *testing.T) *state.State {
	t.Helper()
	t.Setenv("HERRSCHER_STATE_DIR", t.TempDir())
	if _, err := agent.NewStore(DefaultAgentsRoot()).Create(agent.CreateSpec{Name: "writer"}); err != nil {
		t.Fatal(err)
	}
	st := state.NewState(DefaultStatePath())
	createHostLibrarySkill(t, skillLibraryRoot(st.Path()), "web")
	createHostLibrarySkill(t, skillLibraryRoot(st.Path()), "pdf-fill")
	return st
}

func skillActivateJSON(t *testing.T, reg *cli.Registry, argv ...string) string {
	t.Helper()
	res, err := reg.Dispatch(principalCtx(t, authz.LocalPrincipal), append([]string{"skill", "activate"}, append(argv, "--json")...))
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := cli.Render(clitext.NewMessages(), res, nil, true, i18n.English)
	if err != nil {
		t.Fatal(err)
	}
	return encoded
}

func TestSkillActivateOffOnAnAgentWithoutSetSaysItNoLongerInherits(t *testing.T) {
	st := skillActivateAgentState(t)
	reg := skillActivateRegistry(t, st)

	text, err := runSkillActivate(t, reg, "web", "--agent", "writer", "--off")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text, "no longer inherits from its parent session") {
		t.Fatalf("text = %q, want the notice that the agent now has its own empty set", text)
	}
	if encoded := skillActivateJSON(t, reg, "web", "--agent", "writer", "--off"); !strings.Contains(encoded, `"no_longer_inherits":true`) {
		t.Fatalf("json = %s, want no_longer_inherits true", encoded)
	}
}

func TestSkillActivateOffOfTheLastSkillSaysItNoLongerInherits(t *testing.T) {
	st := skillActivateAgentState(t)
	reg := skillActivateRegistry(t, st)
	if _, err := runSkillActivate(t, reg, "web", "--agent", "writer"); err != nil {
		t.Fatal(err)
	}

	text, err := runSkillActivate(t, reg, "web", "--agent", "writer", "--off")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text, "no longer inherits from its parent session") {
		t.Fatalf("text = %q, want the notice after the last skill is removed", text)
	}
}

func TestSkillActivateOffKeepsSilenceWhileTheSetHoldsOtherSkills(t *testing.T) {
	st := skillActivateAgentState(t)
	reg := skillActivateRegistry(t, st)
	if _, err := runSkillActivate(t, reg, "web", "--agent", "writer"); err != nil {
		t.Fatal(err)
	}
	if _, err := runSkillActivate(t, reg, "pdf-fill", "--agent", "writer"); err != nil {
		t.Fatal(err)
	}

	text, err := runSkillActivate(t, reg, "web", "--agent", "writer", "--off")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(text, "no longer inherits") || !strings.Contains(text, "skill web is inactive for agent writer") {
		t.Fatalf("text = %q, want the plain inactive reply with no inheritance notice", text)
	}
	if encoded := skillActivateJSON(t, reg, "web", "--agent", "writer", "--off"); !strings.Contains(encoded, `"no_longer_inherits":false`) {
		t.Fatalf("json = %s, want no_longer_inherits false", encoded)
	}
}

func TestSkillActivateAgentWhenReplyNamesTheCondition(t *testing.T) {
	st := skillActivateAgentState(t)
	reg := skillActivateRegistry(t, st)

	text, err := runSkillActivate(t, reg, "web", "--agent", "writer", "--when", "docs/b.md")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text, "skill web is active for agent writer when docs/b.md exists") {
		t.Fatalf("text = %q, want the conditioned agent reply", text)
	}
}
