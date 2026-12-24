package host

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAnAcceptThatCannotCloseItsProposalSaysTheVersionIsActive(t *testing.T) {
	st := skillTestStore(t)
	h := skillTestHub(t, st)
	skillTestMustRun(t, h, skillTestAlice, "skill", "create", "notes", "--body="+skillTestBody("notes", "one"))
	skillTestMustRun(t, h, skillTestAlice, "skill", "propose", "notes", "--body="+skillTestBody("notes", "two"))
	proposalDir := filepath.Join(skillLibraryRoot(st.Path()), "notes", "proposals", "1")
	if err := os.Chmod(proposalDir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(proposalDir, 0o700); err != nil {
			t.Error(err)
		}
	})
	_, err := skillTestRun(t, h, skillTestAlice, "skill", "accept", "notes", "1")
	if err == nil {
		t.Fatal("accept with an unwritable proposal succeeded")
	}
	for _, want := range []string{"version 2 of notes is active", "proposal 1 stays open", "skill refuse notes 1"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("accept = %q, want it to contain %q", err, want)
		}
	}
	if strings.Contains(err.Error(), st.Path()) || strings.Contains(err.Error(), skillLibraryRoot(st.Path())) {
		t.Fatalf("accept = %q, a server path reached the person", err)
	}
	encoded, err := skillTestJSONRun(principalCtx(t, skillTestAlice), t, h, "skill", "proposal", "notes", "1", "--json")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(encoded, `"status":"open"`) {
		t.Fatalf("proposal after the partial accept = %s, want status open", encoded)
	}
}

func TestAPlainOrgMemberProposesButCannotAcceptOrRefuse(t *testing.T) {
	st := skillTestStore(t)
	if err := st.CreateOrg(skillTestOrg, skillTestAliceOwner); err != nil {
		t.Fatal(err)
	}
	skillTestJoinOrg(t, st)
	h := skillTestHub(t, st)
	skillTestMustRun(t, h, skillTestAlice, "skill", "create", "team", "--owner", "org:"+skillTestOrg, "--body="+skillTestBody("team", "one"))
	skillTestMustRun(t, h, skillTestBob, "skill", "propose", "team", "--body="+skillTestBody("team", "two"))
	for _, verb := range [][]string{{"accept", "team", "1"}, {"refuse", "team", "1"}} {
		_, err := skillTestRun(t, h, skillTestBob, append([]string{"skill"}, verb...)...)
		if err == nil || !strings.Contains(err.Error(), "you may not change skill team") {
			t.Fatalf("plain member %v = %v, want the may-not-change message", verb, err)
		}
	}
	text := skillTestMustRun(t, h, skillTestAlice, "skill", "show", "team")
	if !strings.Contains(text, "version 1") || strings.Contains(text, "version 2") {
		t.Fatalf("show after a plain member's decisions = %q, want version 1 only", text)
	}
	encoded, err := skillTestJSONRun(principalCtx(t, skillTestBob), t, h, "skill", "proposal", "team", "1", "--json")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(encoded, `"status":"open"`) {
		t.Fatalf("proposal after a plain member's decisions = %s, want status open", encoded)
	}
}

func TestAMalformedNumberOnAHiddenSkillSaysTheSameAsOnAVisibleOne(t *testing.T) {
	st := skillTestStore(t)
	h := skillTestHub(t, st)
	skillTestMustRun(t, h, skillTestAlice, "skill", "create", "notes", "--body="+skillTestBody("notes", "private"))
	_, visible := skillTestRun(t, h, skillTestAlice, "skill", "proposal", "notes", "abc")
	if visible == nil || !strings.Contains(visible.Error(), "abc is not a proposal number") {
		t.Fatalf("malformed number for the owner = %v, want the not-a-proposal-number message", visible)
	}
	for _, name := range []string{"notes", "ghost"} {
		_, hidden := skillTestRun(t, h, skillTestBob, "skill", "proposal", name, "abc")
		if hidden == nil || hidden.Error() != visible.Error() {
			t.Fatalf("malformed number on %s for a stranger = %v, want exactly %v", name, hidden, visible)
		}
	}
}
