package host

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/projects"
	"github.com/Herrscherd/herrscher/core/internal/skilllibrary"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/skillview"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/skilltest"
)

func sessionReasonsState(t *testing.T, dir string) (*state.State, string) {
	t.Helper()
	statePath := filepath.Join(t.TempDir(), "state.json")
	st := state.NewState(statePath)
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "lead", ChannelID: "c1", Agent: "builder", Dir: dir}, nil); err != nil {
		t.Fatal(err)
	}
	for _, activation := range []skilllibrary.Activation{{Name: "web"}, {Name: "cond", Condition: "ready.txt"}, {Name: "broken"}} {
		if _, err := st.SetSkillAgentUse("builder", activation, true); err != nil {
			t.Fatal(err)
		}
	}
	return st, statePath
}

func brokenSessionReasons(t *testing.T) *state.State {
	t.Helper()
	skillTestLearned(t)
	notAFolder := filepath.Join(t.TempDir(), "session")
	if err := os.WriteFile(notAFolder, []byte("not a folder"), 0o600); err != nil {
		t.Fatal(err)
	}
	st, statePath := sessionReasonsState(t, notAFolder)
	library := skillview.LibraryRoot(statePath)
	for _, name := range []string{"web", "cond", "broken"} {
		skilltest.Create(t, library, name)
	}
	if err := os.WriteFile(filepath.Join(library, "broken", "skill.json"), []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	base := skillview.ProjectionBase(statePath)
	if err := os.MkdirAll(base, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(base, ".manifest-lead.json"), []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	return st
}

func TestSkillSessionReasonsAreShownBesideHealthySkills(t *testing.T) {
	h := skillTestHub(t, brokenSessionReasons(t))
	list := skillTestMustRun(t, h, authz.LocalPrincipal, "skill", "list", "--session", "lead")
	for _, want := range []string{"loaded", "its condition cannot be checked"} {
		if !strings.Contains(list, want) {
			t.Fatalf("skill list --session = %q, want %q", list, want)
		}
	}
	web := skillTestMustRun(t, h, authz.LocalPrincipal, "skill", "show", "web", "--session", "lead")
	if !strings.Contains(web, "loaded") {
		t.Fatalf("skill show web --session = %q, want the healthy skill loaded", web)
	}
	cond := skillTestMustRun(t, h, authz.LocalPrincipal, "skill", "show", "cond", "--session", "lead")
	if !strings.Contains(cond, "its condition cannot be checked") {
		t.Fatalf("skill show cond --session = %q, want the unknown condition", cond)
	}
}

func TestSkillListSessionGivesEachSkillItsOwnReason(t *testing.T) {
	h := skillTestHub(t, brokenSessionReasons(t))
	encoded := skillTestMustRun(t, h, authz.LocalPrincipal, "skill", "list", "--session", "lead", "--json")
	var rows []struct {
		Name   string `json:"name"`
		Reason string `json:"reason"`
		Cause  string `json:"cause"`
	}
	if err := json.Unmarshal([]byte(encoded), &rows); err != nil {
		t.Fatalf("%s does not decode: %v", encoded, err)
	}
	reasons := make(map[string]string)
	causes := make(map[string]string)
	for _, row := range rows {
		reasons[row.Name], causes[row.Name] = row.Reason, row.Cause
	}
	for name, want := range map[string]string{"web": "active", "cond": "condition_unknown", "broken": "unreadable"} {
		if reasons[name] != want {
			t.Errorf("reason of %s = %q, want %q", name, reasons[name], want)
		}
	}
	if causes["cond"] == "" || causes["broken"] == "" {
		t.Errorf("causes = %v, want one beside the unknown condition and the unreadable record", causes)
	}
}

func TestSkillShowSessionNamesTheUnreadableProjection(t *testing.T) {
	st := brokenSessionReasons(t)
	h := skillTestHub(t, st)
	encoded := skillTestMustRun(t, h, authz.LocalPrincipal, "skill", "show", "web", "--session", "lead", "--json")
	var view struct {
		Reason          string `json:"reason"`
		ProjectionRoot  string `json:"projectionRoot"`
		ProjectionFault string `json:"projectionFault"`
	}
	if err := json.Unmarshal([]byte(encoded), &view); err != nil {
		t.Fatalf("%s does not decode: %v", encoded, err)
	}
	if view.Reason != "active" {
		t.Errorf("reason = %q, want active beside the unreadable projection", view.Reason)
	}
	root := filepath.Join(skillview.ProjectionBase(st.Path()), "lead")
	if view.ProjectionRoot != root || view.ProjectionFault == "" {
		t.Errorf("projection = %q %q, want %s with its fault", view.ProjectionRoot, view.ProjectionFault, root)
	}
	text := skillTestMustRun(t, h, authz.LocalPrincipal, "skill", "show", "web", "--session", "lead")
	if !strings.Contains(text, root) {
		t.Errorf("skill show web --session = %q, want the unreadable root %s", text, root)
	}
}

func TestSkillShowSessionOfAnUnreadableRecordGivesItsCause(t *testing.T) {
	h := skillTestHub(t, brokenSessionReasons(t))
	_, plain := skillTestRun(t, h, authz.LocalPrincipal, "skill", "show", "broken")
	_, inSession := skillTestRun(t, h, authz.LocalPrincipal, "skill", "show", "broken", "--session", "lead")
	if plain == nil || inSession == nil || plain.Error() != inSession.Error() {
		t.Fatalf("skill show broken = %v, with --session = %v, want the same cause", plain, inSession)
	}
	if !strings.Contains(inSession.Error(), "broken") {
		t.Fatalf("skill show broken --session = %v, want the damaged skill named", inSession)
	}
}

func TestSkillListSessionRootFaultHasAPathAndNoName(t *testing.T) {
	st := brokenSessionReasons(t)
	h := skillTestHub(t, st)
	encoded := skillTestMustRun(t, h, authz.LocalPrincipal, "skill", "list", "--session", "lead", "--json")
	var rows []map[string]any
	if err := json.Unmarshal([]byte(encoded), &rows); err != nil {
		t.Fatalf("%s does not decode: %v", encoded, err)
	}
	var faults []map[string]any
	for _, row := range rows {
		if _, faulted := row["fault"]; faulted {
			faults = append(faults, row)
		}
	}
	if len(faults) != 1 {
		t.Fatalf("fault rows = %v, want the projection root once", faults)
	}
	if _, named := faults[0]["name"]; named {
		t.Fatalf("root row %v carries a name, want its path only", faults[0])
	}
	if got, want := faults[0]["path"], filepath.Join(skillview.ProjectionBase(st.Path()), "lead"); got != want {
		t.Fatalf("root row path = %v, want %s", got, want)
	}
}

func TestSkillSessionReadsConditionsInTheDirectoryTheBridgeRunsIn(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "ready.txt"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	st, statePath := sessionReasonsState(t, dir)
	skilltest.Create(t, skillview.LibraryRoot(statePath), "cond")
	show := skillTestMustRun(t, skillTestHub(t, st), authz.LocalPrincipal, "skill", "show", "cond", "--session", "lead")
	if strings.Contains(show, "not met") || !strings.Contains(show, "loaded") {
		t.Fatalf("skill show cond --session = %q, want the condition met in the session directory", show)
	}
}

func TestSkillListShowsUsesOnlyToTheLocalOperator(t *testing.T) {
	skillTestLearned(t)
	st := skillTestStore(t)
	if err := st.AddProject(projects.Project{Name: "open"}); err != nil {
		t.Fatal(err)
	}
	h := skillTestHub(t, st)
	skillTestMustRun(t, h, authz.LocalPrincipal, "skill", "create", "mine", "--owner", "project:open", "--body="+skillTestBody("mine", "one"))
	if _, err := st.SetSkillAgentUse("builder", skilllibrary.Activation{Name: "mine"}, true); err != nil {
		t.Fatal(err)
	}
	local := skillTestMustRun(t, h, authz.LocalPrincipal, "skill", "list", "--json")
	member := skillTestMustRun(t, h, skillTestAlice, "skill", "list", "--json")
	if !strings.Contains(local, `"uses"`) {
		t.Fatalf("local skill list = %s, want the uses", local)
	}
	if strings.Contains(member, `"uses"`) {
		t.Fatalf("member skill list = %s, a linked person must not list the uses", member)
	}
}
