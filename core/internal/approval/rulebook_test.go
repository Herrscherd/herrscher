package approval

import (
	"errors"
	"slices"
	"testing"
)

type memoryRules struct {
	standing []StandingRule
	sessions map[string][]string
}

func (m *memoryRules) ApprovalRules() []StandingRule { return slices.Clone(m.standing) }

func (m *memoryRules) AddApprovalRule(rule string, origin Origin) error {
	m.standing = append(m.standing, StandingRule{Rule: rule, Origin: origin})
	return nil
}

func (m *memoryRules) RemoveApprovalRule(rule string) (bool, error) {
	kept := slices.DeleteFunc(slices.Clone(m.standing), func(stood StandingRule) bool { return stood.Rule == rule })
	removed := len(kept) != len(m.standing)
	m.standing = kept
	return removed, nil
}

func (m *memoryRules) SessionApprovalRules(session string) ([]string, bool) {
	rules, found := m.sessions[session]
	return rules, found
}

func (m *memoryRules) AddSessionApprovalRule(session, rule string) (bool, error) {
	m.sessions[session] = append(m.sessions[session], rule)
	return true, nil
}

func (m *memoryRules) RemoveSessionApprovalRule(session, rule string) (bool, error) {
	kept := slices.DeleteFunc(slices.Clone(m.sessions[session]), func(own string) bool { return own == rule })
	removed := len(kept) != len(m.sessions[session])
	m.sessions[session] = kept
	return removed, nil
}

func bookLocking(store *memoryRules, locked ...string) *RuleBook {
	return NewRuleBook(store, func() []string { return locked })
}

func TestALockedRuleIsListedOnceAndNeverRemoved(t *testing.T) {
	store := &memoryRules{standing: []StandingRule{{Rule: "deny Bash(rm*)", Origin: OriginManual}, {Rule: "allow Read", Origin: OriginManual}}}
	book := bookLocking(store, "deny Bash(rm*)")
	want := []StandingRule{{Rule: "deny Bash(rm*)", Origin: OriginLocked}, {Rule: "allow Read", Origin: OriginManual}}
	if got := book.Standing(); !slices.Equal(got, want) {
		t.Fatalf("standing = %+v, want %+v", got, want)
	}
	_, err := book.Remove("deny Bash(rm*)")
	refused, ok := errors.AsType[*LockedRuleError](err)
	if !ok || refused.Rule != "deny Bash(rm*)" || len(store.standing) != 2 {
		t.Fatalf("remove = %v, stored %+v, want a locked rule refused and nothing dropped", err, store.standing)
	}
}

func TestRemovingARuleThatDoesNotStandIsRefused(t *testing.T) {
	book := bookLocking(&memoryRules{sessions: map[string][]string{"review": nil}})
	_, everywhere := book.Remove("allow Read")
	_, session := book.RemoveFromSession("review", "allow Read")
	for _, err := range []error{everywhere, session} {
		if refused, ok := errors.AsType[*UnknownRuleError](err); !ok || refused.Rule != "allow Read" {
			t.Fatalf("remove = %v, want the unknown rule named", err)
		}
	}
}

func TestARuleOfAnUnknownSessionIsRefusedBeforeItIsRead(t *testing.T) {
	book := bookLocking(&memoryRules{})
	_, listed := book.OfSession("gone")
	_, added := book.AddToSession("gone", "not a rule")
	_, removed := book.RemoveFromSession("gone", "not a rule")
	for _, err := range []error{listed, added, removed} {
		if refused, ok := errors.AsType[*UnknownSessionError](err); !ok || refused.Session != "gone" {
			t.Fatalf("err = %v, want the unknown session named", err)
		}
	}
}

func TestAnAgreementIsKeptForEverySessionUnderItsOwnOrigin(t *testing.T) {
	store := &memoryRules{}
	if err := bookLocking(store).Agree(Rule{Decision: Allow, Tool: "Read"}); err != nil {
		t.Fatal(err)
	}
	if want := []StandingRule{{Rule: "allow Read", Origin: OriginAgreement}}; !slices.Equal(store.standing, want) {
		t.Fatalf("stored = %+v, want %+v", store.standing, want)
	}
}

func TestThePolicyOfASessionGathersEveryRuleAndNamesTheUnreadableOnes(t *testing.T) {
	store := &memoryRules{
		standing: []StandingRule{{Rule: "ask Bash", Origin: OriginManual}, {Rule: "broken", Origin: OriginManual}},
		sessions: map[string][]string{"review": {"allow Read"}, "other": {"allow Write"}},
	}
	policy, unreadable := bookLocking(store, "deny Bash(rm*)", "torn").Policy("review")
	want := Policy{{Decision: Ask, Tool: "Bash"}, {Decision: Allow, Tool: "Read"}, {Decision: Deny, Tool: "Bash", Pattern: "rm*"}}
	if !slices.Equal(policy, want) {
		t.Fatalf("policy = %v, want %v", policy, want)
	}
	if len(unreadable) != 2 || unreadable[0].Rule != "broken" || unreadable[0].Origin != OriginManual || unreadable[1].Rule != "torn" || unreadable[1].Origin != OriginLocked {
		t.Fatalf("unreadable = %+v, want broken from the store and torn from the locked rules", unreadable)
	}
}
