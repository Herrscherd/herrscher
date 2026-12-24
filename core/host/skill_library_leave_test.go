package host

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestTheLastMemberCannotLeaveAnOrgThatStillHoldsASkill(t *testing.T) {
	st := skillTestStore(t)
	if err := st.CreateOrg(skillTestOrg, skillTestAliceOwner); err != nil {
		t.Fatal(err)
	}
	h := skillTestHub(t, st)
	skillTestMustRun(t, h, skillTestAlice, "skill", "create", "team", "--owner", "org:"+skillTestOrg, "--body="+skillTestBody("team", "shared"))
	err := leaveOrgHoldingSkills(t.Context(), newHostMessages(), st, skillTestOrg, skillTestAliceOwner)
	if !errors.Is(err, state.ErrOrgOwnsSkills) {
		t.Fatalf("the last member left = %v, want ErrOrgOwnsSkills", err)
	}
	skillTestMustRun(t, h, skillTestAlice, "skill", "show", "team")
}

func TestAMemberLeavesWhileAnotherRemainsEvenWhenTheOrgHoldsASkill(t *testing.T) {
	st := skillTestStore(t)
	if err := st.CreateOrg(skillTestOrg, skillTestAliceOwner); err != nil {
		t.Fatal(err)
	}
	skillTestJoinOrg(t, st)
	h := skillTestHub(t, st)
	skillTestMustRun(t, h, skillTestAlice, "skill", "create", "team", "--owner", "org:"+skillTestOrg, "--body="+skillTestBody("team", "shared"))
	if err := leaveOrgHoldingSkills(t.Context(), newHostMessages(), st, skillTestOrg, skillTestBobOwner); err != nil {
		t.Fatalf("a member left next to another member: %v", err)
	}
	skillTestMustRun(t, h, skillTestAlice, "skill", "show", "team")
}

func TestTheLastMemberLeavesOnceTheSkillIsSharedElsewhere(t *testing.T) {
	st := skillTestStore(t)
	if err := st.CreateOrg(skillTestOrg, skillTestAliceOwner); err != nil {
		t.Fatal(err)
	}
	h := skillTestHub(t, st)
	skillTestMustRun(t, h, skillTestAlice, "skill", "create", "team", "--owner", "org:"+skillTestOrg, "--body="+skillTestBody("team", "shared"))
	skillTestMustRun(t, h, skillTestAlice, "skill", "share", "team", "--owner", "me")
	if err := leaveOrgHoldingSkills(t.Context(), newHostMessages(), st, skillTestOrg, skillTestAliceOwner); err != nil {
		t.Fatalf("the last member could not leave after sharing the skill elsewhere: %v", err)
	}
}

func TestARecreatedOrgInheritsNoSkillOfTheOldOne(t *testing.T) {
	st := skillTestStore(t)
	if err := st.CreateOrg(skillTestOrg, skillTestAliceOwner); err != nil {
		t.Fatal(err)
	}
	h := skillTestHub(t, st)
	skillTestMustRun(t, h, skillTestAlice, "skill", "create", "team", "--owner", "org:"+skillTestOrg, "--body="+skillTestBody("team", "shared"))
	skillTestMustRun(t, h, skillTestAlice, "skill", "share", "team", "--owner", "me")
	if err := leaveOrgHoldingSkills(t.Context(), newHostMessages(), st, skillTestOrg, skillTestAliceOwner); err != nil {
		t.Fatal(err)
	}
	if err := st.CreateOrg(skillTestOrg, skillTestBobOwner); err != nil {
		t.Fatal(err)
	}
	skillTestMustRun(t, h, skillTestAlice, "skill", "show", "team")
	if _, err := skillTestRun(t, h, skillTestBob, "skill", "show", "team"); err == nil {
		t.Fatal("the recreated org's member reads a skill of the old org")
	}
}

func TestTheLastMemberIsRefusedAndNamesAnUnreadableSkill(t *testing.T) {
	st := skillTestStore(t)
	if err := st.CreateOrg(skillTestOrg, skillTestAliceOwner); err != nil {
		t.Fatal(err)
	}
	h := skillTestHub(t, st)
	skillTestMustRun(t, h, skillTestAlice, "skill", "create", "team", "--owner", "org:"+skillTestOrg, "--body="+skillTestBody("team", "shared"))
	if err := os.WriteFile(filepath.Join(skillLibraryRoot(st.Path()), "team", "skill.json"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	err := leaveOrgHoldingSkills(t.Context(), newHostMessages(), st, skillTestOrg, skillTestAliceOwner)
	if !errors.Is(err, state.ErrOrgOwnsSkills) || !strings.Contains(err.Error(), "team") {
		t.Fatalf("the last member left next to an unreadable skill = %v, want a refusal naming team", err)
	}
}
