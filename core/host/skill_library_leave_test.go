package host

import (
	"errors"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/organisation"
	"github.com/Herrscherd/herrscher/core/internal/skilllibrary"
)

func TestTheLastMemberCannotLeaveAnOrgThatStillHoldsASkill(t *testing.T) {
	st := skillTestStore(t)
	if err := st.CreateOrg(skillTestOrg, skillTestAliceOwner); err != nil {
		t.Fatal(err)
	}
	h := skillTestHub(t, st)
	skillTestMustRun(t, h, skillTestAlice, "skill", "create", "team", "--owner", "org:"+skillTestOrg, "--body="+skillTestBody("team", "shared"))
	err := leaveOrgHoldingSkills(t.Context(), clitext.NewMessages(), st, skillTestOrg, skillTestAliceOwner)
	if !errors.Is(err, organisation.ErrOwnsSkills) {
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
	if err := leaveOrgHoldingSkills(t.Context(), clitext.NewMessages(), st, skillTestOrg, skillTestBobOwner); err != nil {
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
	if err := leaveOrgHoldingSkills(t.Context(), clitext.NewMessages(), st, skillTestOrg, skillTestAliceOwner); err != nil {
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
	if err := leaveOrgHoldingSkills(t.Context(), clitext.NewMessages(), st, skillTestOrg, skillTestAliceOwner); err != nil {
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

func TestTheLastMemberIsRefusedAndNamesAnUnreadableSkillToTheLocalOperator(t *testing.T) {
	st := skillTestStore(t)
	if err := st.CreateOrg(skillTestOrg, skillTestAliceOwner); err != nil {
		t.Fatal(err)
	}
	h := skillTestHub(t, st)
	skillTestMustRun(t, h, skillTestBob, "skill", "create", "secret", "--body="+skillTestBody("secret", "mine"))
	skillTestCorruptRecord(t, st, "secret")
	err := leaveOrgHoldingSkills(principalCtx(t, authz.LocalPrincipal), clitext.NewMessages(), st, skillTestOrg, skillTestAliceOwner)
	if !errors.Is(err, organisation.ErrOwnsSkills) || !strings.Contains(err.Error(), "secret") {
		t.Fatalf("the operator left next to an unreadable skill = %v, want a refusal naming secret", err)
	}
}

func TestTheLastMemberIsRefusedWithoutNamingAThirdPartysUnreadableSkill(t *testing.T) {
	st := skillTestStore(t)
	if err := st.CreateOrg(skillTestOrg, skillTestAliceOwner); err != nil {
		t.Fatal(err)
	}
	h := skillTestHub(t, st)
	skillTestMustRun(t, h, skillTestBob, "skill", "create", "secret", "--body="+skillTestBody("secret", "mine"))
	skillTestCorruptRecord(t, st, "secret")
	err := leaveOrgHoldingSkills(principalCtx(t, skillTestAlice), clitext.NewMessages(), st, skillTestOrg, skillTestAliceOwner)
	if !errors.Is(err, organisation.ErrOwnsSkills) {
		t.Fatalf("the last member left next to an unreadable skill = %v, want a refusal", err)
	}
	if strings.Contains(err.Error(), "secret") || !strings.Contains(err.Error(), skillTestOrg) {
		t.Fatalf("the refusal = %q, want the organisation named and no skill name", err)
	}
	useFakeMemory(t, &fakeMemory{nodes: make(map[string]contracts.Node)})
	if skillTestLists(principalCtx(t, skillTestAlice), t, h, "secret") {
		t.Fatal("a member lists the unreadable skill of a third party")
	}
}

func TestLeavingAnUnknownOrgSaysItIsUnknownNotInvalidOwner(t *testing.T) {
	st := skillTestStore(t)
	for _, org := range []string{"ghost", "   "} {
		err := leaveOrgHoldingSkills(principalCtx(t, skillTestAlice), clitext.NewMessages(), st, org, skillTestAliceOwner)
		if !errors.Is(err, organisation.ErrUnknown) || errors.Is(err, skilllibrary.ErrInvalidOwner) {
			t.Fatalf("leave %q = %v, want organisation unknown", org, err)
		}
	}
}
