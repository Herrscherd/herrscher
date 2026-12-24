package host

import (
	"errors"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/skilllibrary"
)

func skillTestActivateLeaf(t *testing.T, st *state.State) contracts.Command {
	t.Helper()
	leaf, err := skillActivateLeaf(clitext.NewMessages(), func() i18n.Language { return i18n.English }, st)
	if err != nil {
		t.Fatal(err)
	}
	return leaf
}

func skillActivateAs(t *testing.T, h *hub, principal string, argv ...string) error {
	t.Helper()
	ctx := principalCtx(t, principal)
	full := append([]string{"skill", "activate"}, argv...)
	if _, err := h.authorize(ctx, full); err != nil {
		return err
	}
	_, err := dispatchText(ctx, h.reg, full)
	return err
}

func TestSkillActivateRefusesAPrivateSkillOfAnotherPersonLikeAnUnknownOne(t *testing.T) {
	st := authzState(t, nil, map[string]string{skillTestAlice: "owner", skillTestBob: "member"})
	h := skillTestHub(t, st, skillTestActivateLeaf(t, st))
	skillTestMustRun(t, h, skillTestBob, "skill", "create", "secret", "--body="+skillTestBody("secret", "x"))

	for _, caller := range []string{skillTestAlice, authz.LocalPrincipal} {
		for _, format := range [][]string{nil, {"--json"}} {
			hidden := skillActivateAs(t, h, caller, append([]string{"secret", "--default"}, format...)...)
			unknown := skillActivateAs(t, h, caller, append([]string{"ghost", "--default"}, format...)...)
			if hidden == nil || unknown == nil || strings.ReplaceAll(hidden.Error(), "secret", "ghost") != unknown.Error() {
				t.Fatalf("%s activate of a hidden skill (%v) = %v, of an unknown one = %v: they must answer alike", caller, format, hidden, unknown)
			}
		}
	}
	if st.SkillDefaultUseHas("secret") {
		t.Fatal("a hidden skill was written to the default set")
	}
}

func TestSkillActivateOfAnOrgSkillSucceedsForAMemberOfTheOrg(t *testing.T) {
	st := authzState(t, nil, map[string]string{skillTestAlice: "owner"})
	if err := st.CreateOrg(skillTestOrg, skillTestAliceOwner); err != nil {
		t.Fatal(err)
	}
	h := skillTestHub(t, st, skillTestActivateLeaf(t, st))
	skillTestMustRun(t, h, skillTestAlice, "skill", "create", "team", "--owner", "org:"+skillTestOrg, "--body="+skillTestBody("team", "shared"))

	if err := skillActivateAs(t, h, skillTestAlice, "team", "--default"); err != nil {
		t.Fatalf("activate of an org skill by a member = %v, want it activated", err)
	}
	if !st.SkillDefaultUseHas("team") {
		t.Fatal("team is not in the default set after its activation")
	}
}

func TestSkillActivateOffOfASkillThatBecameInvisibleStillSucceeds(t *testing.T) {
	st := authzState(t, nil, map[string]string{skillTestAlice: "owner", skillTestBob: "member"})
	h := skillTestHub(t, st, skillTestActivateLeaf(t, st))
	skillTestMustRun(t, h, skillTestBob, "skill", "create", "secret", "--body="+skillTestBody("secret", "x"))
	if err := st.SetSkillDefaultUse(state.SkillActivation{Name: "secret"}, true); err != nil {
		t.Fatal(err)
	}

	if err := skillActivateAs(t, h, skillTestAlice, "secret", "--default", "--off"); err != nil {
		t.Fatalf("off of a hidden skill still in the set = %v, want it removed", err)
	}
	if st.SkillDefaultUseHas("secret") {
		t.Fatal("secret is still in the default set after --off")
	}
}

func TestSkillActivateOfAnUnreadableRecordAnswersTheMemberAsUnknownAndTheOperatorWithItsCause(t *testing.T) {
	for name, damage := range map[string]func(*testing.T, *state.State, string){
		"malformed record":                   skillTestCorruptRecord,
		"record that the system cannot read": skillTestReplaceRecordByDirectory,
	} {
		t.Run(name, func(t *testing.T) {
			st := authzState(t, nil, map[string]string{skillTestAlice: "owner"})
			h := skillTestHub(t, st, skillTestActivateLeaf(t, st))
			skillTestMustRun(t, h, skillTestAlice, "skill", "create", "broken", "--body="+skillTestBody("broken", "x"))
			damage(t, st, "broken")

			member := skillActivateAs(t, h, skillTestAlice, "broken", "--default")
			unknown := skillActivateAs(t, h, skillTestAlice, "ghost", "--default")
			if member == nil || unknown == nil || strings.ReplaceAll(member.Error(), "broken", "ghost") != unknown.Error() {
				t.Fatalf("member activate of an unreadable skill = %v, of an unknown one = %v: they must answer alike", member, unknown)
			}
			operator := skillActivateAs(t, h, authz.LocalPrincipal, "broken", "--default")
			if !errors.As(operator, new(*skilllibrary.CorruptError)) {
				t.Fatalf("operator activate of an unreadable skill = %v, want its cause", operator)
			}
			if st.SkillDefaultUseHas("broken") {
				t.Fatal("an unreadable skill was written to the default set")
			}
		})
	}
}
