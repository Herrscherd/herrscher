package host

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state/skilllibrary"
)

func TestTheDamagedSkillErrorKeepsItsCauseOutOfTheText(t *testing.T) {
	cause := errors.New("unexpected end of JSON input")
	err := skillLibraryError(clitext.NewMessages(), true, "secret", 0, &skilllibrary.CorruptError{Skill: "secret", Err: cause})
	var corrupt *skilllibrary.CorruptError
	if !errors.As(err, &corrupt) {
		t.Fatalf("the operator's error = %v, want the CorruptError still reachable", err)
	}
	if !errors.Is(err, cause) {
		t.Fatalf("the operator's error = %v, want the cause still in the chain", err)
	}
	if strings.Contains(err.Error(), cause.Error()) {
		t.Fatalf("the operator's error text = %q, want no raw cause", err)
	}
	if !strings.Contains(err.Error(), "secret") {
		t.Fatalf("the operator's error text = %q, want the skill named", err)
	}
}

func TestTheOperatorReadsADamagedSkillThroughTheCatalogue(t *testing.T) {
	st := skillTestStore(t)
	h := skillTestHub(t, st)
	skillTestMustRun(t, h, skillTestBob, "skill", "create", "secret", "--body="+skillTestBody("secret", "mine"))
	skillTestCorruptRecord(t, st, "secret")
	commands := [][]string{
		{"skill", "show", "secret"},
		{"skill", "versions", "secret"},
		{"skill", "edit", "secret", "--body=" + skillTestBody("secret", "new")},
	}
	for _, args := range commands {
		_, err := skillTestRun(t, h, authz.LocalPrincipal, args...)
		if err == nil {
			t.Fatalf("%v as the operator read a damaged skill", args)
		}
		if !strings.Contains(err.Error(), "secret") || !strings.Contains(err.Error(), "damaged") {
			t.Fatalf("%v as the operator = %q, want the catalogue message naming the skill", args, err)
		}
		if strings.Contains(err.Error(), "unexpected end of JSON input") || strings.Contains(err.Error(), "unreadable") {
			t.Fatalf("%v as the operator = %q, want no raw cause", args, err)
		}
	}
}

func TestCreatingOverADamagedSkillStaysTakenAndAMemberStillSeesUnknown(t *testing.T) {
	st := skillTestStore(t)
	h := skillTestHub(t, st)
	skillTestMustRun(t, h, skillTestBob, "skill", "create", "secret", "--body="+skillTestBody("secret", "mine"))
	skillTestCorruptRecord(t, st, "secret")
	_, taken := skillTestRun(t, h, skillTestAlice, "skill", "create", "secret", "--body="+skillTestBody("secret", "other"))
	_, unknown := skillTestRun(t, h, skillTestAlice, "skill", "show", "missing")
	_, damaged := skillTestRun(t, h, skillTestAlice, "skill", "show", "secret")
	if taken == nil || unknown == nil || damaged == nil {
		t.Fatalf("create = %v, unknown show = %v, damaged show = %v, want all refused", taken, unknown, damaged)
	}
	if got, want := damaged.Error(), strings.ReplaceAll(unknown.Error(), "missing", "secret"); got != want {
		t.Fatalf("a member's show of a damaged skill = %q, want the unknown-skill message %q", got, want)
	}
	if !strings.Contains(taken.Error(), "secret") {
		t.Fatalf("create over a damaged skill = %q, want the taken-name refusal", taken)
	}
}

func TestAPlainMemberCannotCreateOnAnOrgAndAnAdminCan(t *testing.T) {
	st := skillTestStore(t)
	if err := st.CreateOrg(skillTestOrg, skillTestAliceOwner); err != nil {
		t.Fatal(err)
	}
	skillTestJoinOrg(t, st)
	h := skillTestHub(t, st)
	if _, err := skillTestRun(t, h, skillTestBob, "skill", "create", "team", "--owner", "org:"+skillTestOrg, "--body="+skillTestBody("team", "mine")); err == nil {
		t.Fatal("a plain member created a skill for the org")
	}
	if _, err := os.Stat(filepath.Join(skillLibraryRoot(st.Path()), "team")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("a refused create left the skill on disk: %v", err)
	}
	if rows := skillTestJSONRows(principalCtx(t, authz.LocalPrincipal), t, st); containsSkillName(rows, "team") {
		t.Fatalf("a refused create left the skill in the library: %+v", rows)
	}
	skillTestMustRun(t, h, skillTestAlice, "skill", "create", "team", "--owner", "org:"+skillTestOrg, "--body="+skillTestBody("team", "shared"))
}
