package skillcmd

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestASessionProposalLeavesTheSkillAsItWasAndIsRecordedAsAnAgentOne(t *testing.T) {
	b := newBench(t)
	b.mustRun(t, alice, "create", "notes", "--body="+markdown("notes", "one"))
	if _, err := b.run(t, leadSession, "propose", "notes", "--body="+markdown("notes", "two"), "--note=agent idea"); err != nil {
		t.Fatalf("session propose: %v", err)
	}
	versions := b.mustRun(t, alice, "versions", "notes")
	if strings.Contains(versions, "version 2") {
		t.Fatalf("a proposal made version 2: %q", versions)
	}
	detail := b.mustRun(t, alice, "proposal", "notes", "1")
	if !strings.Contains(detail, "agent idea") {
		t.Fatalf("proposal = %q, want its note", detail)
	}
	encoded := b.mustRunJSON(t, alice, "proposal", "notes", "1")
	if !strings.Contains(encoded, `"origin":"agent"`) || !strings.Contains(encoded, `"status":"open"`) {
		t.Fatalf("proposal json = %s, want origin agent and status open", encoded)
	}
}

func TestTheOwnerAcceptsAProposalAndADecidedOneCannotBeDecidedAgain(t *testing.T) {
	b := newBench(t)
	b.mustRun(t, alice, "create", "notes", "--body="+markdown("notes", "one"))
	b.mustRun(t, alice, "propose", "notes", "--body="+markdown("notes", "two"))
	b.mustRun(t, alice, "accept", "notes", "1")
	text := b.mustRun(t, alice, "show", "notes")
	if !strings.Contains(text, "version 2") || !strings.Contains(text, "two") {
		t.Fatalf("show after accept = %q, want version 2 with the proposed body", text)
	}
	if _, err := b.run(t, alice, "accept", "notes", "1"); err == nil || !strings.Contains(err.Error(), "is no longer open") {
		t.Fatalf("accept of a decided proposal = %v, want the no-longer-open message", err)
	}
	if _, err := b.run(t, alice, "refuse", "notes", "1"); err == nil || !strings.Contains(err.Error(), "is no longer open") {
		t.Fatalf("refuse of a decided proposal = %v, want the no-longer-open message", err)
	}
	if got := b.mustRun(t, alice, "show", "notes"); !strings.Contains(got, "version 2") || strings.Contains(got, "version 3") {
		t.Fatalf("show after the rejected second decisions = %q, want version 2 only", got)
	}
}

func TestAMovedBaseRefusesAcceptUntilTheExpectedVersionIsNamed(t *testing.T) {
	b := newBench(t)
	b.mustRun(t, alice, "create", "notes", "--body="+markdown("notes", "one"))
	b.mustRun(t, alice, "propose", "notes", "--body="+markdown("notes", "two"))
	b.mustRun(t, alice, "edit", "notes", "--body="+markdown("notes", "three"), "--expect", "1")
	_, err := b.run(t, alice, "accept", "notes", "1")
	if err == nil {
		t.Fatal("accept on a moved base succeeded")
	}
	if !strings.Contains(err.Error(), "1") || !strings.Contains(err.Error(), "2") {
		t.Fatalf("moved refusal = %q, want both version numbers", err)
	}
	if strings.Contains(b.mustRun(t, alice, "show", "notes"), "version 3") {
		t.Fatal("the refused accept made a version")
	}
	b.mustRun(t, alice, "accept", "notes", "1", "--expect", "2")
}

func TestARefusedProposalKeepsItsReasonAndCannotBeAccepted(t *testing.T) {
	b := newBench(t)
	b.mustRun(t, alice, "create", "notes", "--body="+markdown("notes", "one"))
	b.mustRun(t, alice, "propose", "notes", "--body="+markdown("notes", "two"))
	b.mustRun(t, alice, "refuse", "notes", "1", "--reason=off topic")
	encoded := b.mustRunJSON(t, alice, "proposal", "notes", "1")
	if !strings.Contains(encoded, `"reason":"off topic"`) || !strings.Contains(encoded, `"status":"refused"`) {
		t.Fatalf("refused proposal json = %s, want its reason and status refused", encoded)
	}
	if _, err := b.run(t, alice, "accept", "notes", "1"); err == nil {
		t.Fatal("a refused proposal was accepted")
	}
}

func TestAStrangerSeesEveryProposalVerbAsAnUnknownSkill(t *testing.T) {
	b := newBench(t)
	b.mustRun(t, alice, "create", "notes", "--body="+markdown("notes", "private"))
	b.mustRun(t, alice, "propose", "notes", "--body="+markdown("notes", "two"))
	_, missing := b.run(t, bob, "show", "ghost")
	if missing == nil {
		t.Fatal("show of a missing skill succeeded")
	}
	want := strings.ReplaceAll(missing.Error(), "ghost", "notes")
	verbs := [][]string{
		{"proposals", "notes"},
		{"proposal", "notes", "1"},
		{"propose", "notes", "--body=" + markdown("notes", "three")},
		{"accept", "notes", "1"},
		{"refuse", "notes", "1"},
	}
	for _, verb := range verbs {
		_, err := b.run(t, bob, verb[0], verb[1:]...)
		assertStrangerUnknown(t, verb, err, want)
		_, err = b.run(t, bob, verb[0], append(slices.Clone(verb[1:]), "--json")...)
		assertStrangerUnknown(t, append(verb, "--json"), err, want)
	}
}

func assertStrangerUnknown(t *testing.T, args []string, err error, want string) {
	t.Helper()
	if err == nil {
		t.Fatalf("%v as a stranger succeeded", args)
	}
	if err.Error() != want {
		t.Fatalf("%v as a stranger = %q, want the unknown-skill message %q", args, err, want)
	}
}

func TestAProposalOnAPluginSkillIsRefused(t *testing.T) {
	b := newBench(t)
	b.ship(t, "core")
	_, err := b.run(t, alice, "propose", "core", "--body="+markdown("core", "mine"))
	if err == nil || !strings.Contains(err.Error(), "comes from a plugin and is read-only") {
		t.Fatalf("a proposal on a plugin skill = %v, want the read-only message", err)
	}
	if _, err := os.Stat(filepath.Join(b.root, "core", "proposals")); err == nil {
		t.Fatal("a refused proposal left a proposals directory")
	}
}

func TestAProposalNumberMustBeAPositiveInteger(t *testing.T) {
	b := newBench(t)
	b.mustRun(t, alice, "create", "notes", "--body="+markdown("notes", "one"))
	for _, id := range []string{"abc", "0", "-1"} {
		_, err := b.run(t, alice, "proposal", "notes", id)
		if err == nil || !strings.Contains(err.Error(), id+" is not a proposal number") {
			t.Fatalf("proposal %q = %v, want the not-a-proposal-number message", id, err)
		}
		_, err = b.run(t, alice, "accept", "notes", id)
		if err == nil || !strings.Contains(err.Error(), id+" is not a proposal number") {
			t.Fatalf("accept %q = %v, want the not-a-proposal-number message", id, err)
		}
	}
	if _, err := b.run(t, alice, "proposal", "notes", "9"); err == nil || !strings.Contains(err.Error(), "no proposal 9 on notes") {
		t.Fatalf("unknown number = %v, want the no-proposal message", err)
	}
}

func TestASessionOfTheLocalOperatorCannotProposeFromADisk(t *testing.T) {
	b := newBench(t)
	b.mustRun(t, alice, "create", "notes", "--body="+markdown("notes", "one"))
	folder := t.TempDir()
	_, err := b.run(t, opsSession, "propose", "notes", "--from="+folder)
	want := "--from reads the daemon's disk: a session cannot use it, give the content with --body"
	if err == nil || err.Error() != want {
		t.Fatalf("session propose --from = %v, want %q", err, want)
	}
	if _, err := b.run(t, alice, "proposal", "notes", "1"); err == nil {
		t.Fatal("the refused session proposal was recorded")
	}
}

func TestAnUnreadableProposalNeverFailsTheListAndOnlyTheOperatorSeesIt(t *testing.T) {
	b := newBench(t)
	b.mustRun(t, alice, "create", "notes", "--body="+markdown("notes", "one"))
	b.mustRun(t, alice, "propose", "notes", "--body="+markdown("notes", "two"))
	if err := os.MkdirAll(filepath.Join(b.root, "notes", "proposals", "7"), 0o755); err != nil {
		t.Fatal(err)
	}
	member := b.mustRunJSON(t, alice, "proposals")
	if !strings.Contains(member, `"skill":"notes"`) || strings.Contains(member, `"id":7`) {
		t.Fatalf("member list = %s, want the open proposal and no unreadable entry", member)
	}
	operator := b.mustRunJSON(t, opsSession, "proposals")
	if !strings.Contains(operator, `"skill":"notes","id":7`) {
		t.Fatalf("operator list = %s, want the unreadable proposal 7 named", operator)
	}
}

func TestAProjectReaderProposesButCannotAcceptOrRefuse(t *testing.T) {
	b := newBench(t)
	b.project(t, "atlas", circle{writers: []string{aliceOwner}, readers: []string{bobOwner}})
	b.mustRun(t, alice, "create", "notes", "--owner", "project:atlas", "--body="+markdown("notes", "one"))
	b.mustRun(t, bob, "propose", "notes", "--body="+markdown("notes", "two"))
	if _, err := b.run(t, bob, "accept", "notes", "1"); err == nil {
		t.Fatal("a project reader accepted a proposal")
	}
	if _, err := b.run(t, bob, "refuse", "notes", "1"); err == nil {
		t.Fatal("a project reader refused a proposal")
	}
	if got := b.mustRun(t, alice, "show", "notes"); !strings.Contains(got, "version 1") || strings.Contains(got, "two") {
		t.Fatalf("show after a reader's decisions = %q, want version 1 unchanged", got)
	}
	encoded := b.mustRunJSON(t, bob, "proposal", "notes", "1")
	if !strings.Contains(encoded, `"status":"open"`) {
		t.Fatalf("proposal after a reader's decisions = %s, want status open", encoded)
	}
}
