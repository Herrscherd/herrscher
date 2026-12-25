package skillcmd

import (
	"errors"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/skilllibrary"
)

func TestActivateOffRemovesASkillTheLibraryNoLongerHolds(t *testing.T) {
	b := newBench(t)
	if err := b.uses.SetSkillDefaultUse(skilllibrary.Activation{Name: "web"}, true); err != nil {
		t.Fatal(err)
	}

	if _, err := b.run(t, local, "activate", "web", "--default", "--off"); err != nil {
		t.Fatalf("off on a skill in the set = %v, want it removed without the library", err)
	}
	if b.uses.SkillDefaultUseHas("web") {
		t.Fatal("web is still in the default set after --off")
	}
}

func TestActivateOffNamesAnUnknownSkillThatIsNotInTheSet(t *testing.T) {
	b := newBench(t)

	_, err := b.run(t, local, "activate", "ghost", "--default", "--off")
	if err == nil || !strings.Contains(err.Error(), "no skill named ghost in the library") {
		t.Fatalf("off on an unknown skill = %v, want the unknown-skill refusal", err)
	}
}

func TestActivateNamesAnInvalidSkillNameApart(t *testing.T) {
	b := newBench(t)

	_, err := b.run(t, local, "activate", "a/b", "--default")
	if err == nil || !strings.Contains(err.Error(), "must be one visible directory name") {
		t.Fatalf("activate of a malformed name = %v, want the invalid-name refusal", err)
	}
}

func TestActivateReportsTheCleanedConditionItRecords(t *testing.T) {
	b := newBench(t)
	b.mustRun(t, local, "create", "web", "--body="+markdown("web", "x"))
	const typed = "docs//a/../b.md"

	text := b.mustRun(t, local, "activate", "web", "--default", "--when", typed)
	if strings.Contains(text, typed) || !strings.Contains(text, "docs/b.md") {
		t.Fatalf("text = %q, want the recorded condition docs/b.md and not the typed one", text)
	}

	encoded := b.mustRunJSON(t, local, "activate", "web", "--default", "--when", typed)
	if !strings.Contains(encoded, `"condition":"docs/b.md"`) || !strings.Contains(encoded, `"active":true`) {
		t.Fatalf("json = %s, want the recorded condition and active true", encoded)
	}
}

func benchWithTwoSkills(t *testing.T) *bench {
	t.Helper()
	b := newBench(t)
	b.mustRun(t, local, "create", "web", "--body="+markdown("web", "x"))
	b.mustRun(t, local, "create", "pdf-fill", "--body="+markdown("pdf-fill", "x"))
	return b
}

func TestActivateOffOnAnAgentWithoutSetSaysItNoLongerInherits(t *testing.T) {
	b := benchWithTwoSkills(t)

	text := b.mustRun(t, local, "activate", "web", "--agent", "writer", "--off")
	if !strings.Contains(text, "no longer inherits from its parent session") {
		t.Fatalf("text = %q, want the notice that the agent now has its own empty set", text)
	}
	if encoded := b.mustRunJSON(t, local, "activate", "web", "--agent", "writer", "--off"); !strings.Contains(encoded, `"no_longer_inherits":true`) {
		t.Fatalf("json = %s, want no_longer_inherits true", encoded)
	}
}

func TestActivateOffOfTheLastSkillSaysItNoLongerInherits(t *testing.T) {
	b := benchWithTwoSkills(t)
	b.mustRun(t, local, "activate", "web", "--agent", "writer")

	text := b.mustRun(t, local, "activate", "web", "--agent", "writer", "--off")
	if !strings.Contains(text, "no longer inherits from its parent session") {
		t.Fatalf("text = %q, want the notice after the last skill is removed", text)
	}
}

func TestActivateOffKeepsSilenceWhileTheSetHoldsOtherSkills(t *testing.T) {
	b := benchWithTwoSkills(t)
	b.mustRun(t, local, "activate", "web", "--agent", "writer")
	b.mustRun(t, local, "activate", "pdf-fill", "--agent", "writer")

	text := b.mustRun(t, local, "activate", "web", "--agent", "writer", "--off")
	if strings.Contains(text, "no longer inherits") || !strings.Contains(text, "skill web is inactive for agent writer") {
		t.Fatalf("text = %q, want the plain inactive reply with no inheritance notice", text)
	}
	if encoded := b.mustRunJSON(t, local, "activate", "web", "--agent", "writer", "--off"); !strings.Contains(encoded, `"no_longer_inherits":false`) {
		t.Fatalf("json = %s, want no_longer_inherits false", encoded)
	}
}

func TestActivateAgentWhenReplyNamesTheCondition(t *testing.T) {
	b := benchWithTwoSkills(t)

	text := b.mustRun(t, local, "activate", "web", "--agent", "writer", "--when", "docs/b.md")
	if !strings.Contains(text, "skill web is active for agent writer when docs/b.md exists") {
		t.Fatalf("text = %q, want the conditioned agent reply", text)
	}
}

func (b *bench) activate(t *testing.T, principal string, args ...string) error {
	t.Helper()
	_, err := b.run(t, principal, "activate", args...)
	return err
}

func TestActivateRefusesAPrivateSkillOfAnotherPersonLikeAnUnknownOne(t *testing.T) {
	b := newBench(t)
	b.mustRun(t, bob, "create", "secret", "--body="+markdown("secret", "x"))

	for _, caller := range []string{alice, local} {
		for _, format := range [][]string{nil, {"--json"}} {
			hidden := b.activate(t, caller, append([]string{"secret", "--default"}, format...)...)
			unknown := b.activate(t, caller, append([]string{"ghost", "--default"}, format...)...)
			if hidden == nil || unknown == nil || strings.ReplaceAll(hidden.Error(), "secret", "ghost") != unknown.Error() {
				t.Fatalf("%s activate of a hidden skill (%v) = %v, of an unknown one = %v: they must answer alike", caller, format, hidden, unknown)
			}
		}
	}
	if b.uses.SkillDefaultUseHas("secret") {
		t.Fatal("a hidden skill was written to the default set")
	}
}

func TestActivateOfAnOrgSkillSucceedsForAMemberOfTheOrg(t *testing.T) {
	b := newBench(t)
	b.org(t, acme, circle{writers: []string{aliceOwner}})
	b.mustRun(t, alice, "create", "team", "--owner", "org:"+acme, "--body="+markdown("team", "shared"))

	if err := b.activate(t, alice, "team", "--default"); err != nil {
		t.Fatalf("activate of an org skill by a member = %v, want it activated", err)
	}
	if !b.uses.SkillDefaultUseHas("team") {
		t.Fatal("team is not in the default set after its activation")
	}
}

func TestActivateOffOfASkillThatBecameInvisibleStillSucceeds(t *testing.T) {
	b := newBench(t)
	b.mustRun(t, bob, "create", "secret", "--body="+markdown("secret", "x"))
	if err := b.uses.SetSkillDefaultUse(skilllibrary.Activation{Name: "secret"}, true); err != nil {
		t.Fatal(err)
	}

	if err := b.activate(t, alice, "secret", "--default", "--off"); err != nil {
		t.Fatalf("off of a hidden skill still in the set = %v, want it removed", err)
	}
	if b.uses.SkillDefaultUseHas("secret") {
		t.Fatal("secret is still in the default set after --off")
	}
}

func TestActivateOfAnUnreadableRecordAnswersTheMemberAsUnknownAndTheOperatorWithItsCause(t *testing.T) {
	for name, damage := range map[string]func(*bench, *testing.T, string){
		"malformed record":                   (*bench).corruptRecord,
		"record that the system cannot read": (*bench).replaceRecordByFolder,
	} {
		t.Run(name, func(t *testing.T) {
			b := newBench(t)
			b.mustRun(t, alice, "create", "broken", "--body="+markdown("broken", "x"))
			damage(b, t, "broken")

			member := b.activate(t, alice, "broken", "--default")
			unknown := b.activate(t, alice, "ghost", "--default")
			if member == nil || unknown == nil || strings.ReplaceAll(member.Error(), "broken", "ghost") != unknown.Error() {
				t.Fatalf("member activate of an unreadable skill = %v, of an unknown one = %v: they must answer alike", member, unknown)
			}
			operator := b.activate(t, local, "broken", "--default")
			if !errors.As(operator, new(*skilllibrary.CorruptError)) {
				t.Fatalf("operator activate of an unreadable skill = %v, want its cause", operator)
			}
			if b.uses.SkillDefaultUseHas("broken") {
				t.Fatal("an unreadable skill was written to the default set")
			}
		})
	}
}
