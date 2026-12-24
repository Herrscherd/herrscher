package approval

import (
	"slices"
	"time"
)

// Origin says where a standing rule comes from.
type Origin string

const (
	// OriginAgreement is the origin of a rule kept when a human allowed a request for good.
	OriginAgreement Origin = "agreement"
	// OriginManual is the origin of a rule written by hand.
	OriginManual Origin = "manual"
	// OriginSession is the origin of a rule that binds one session.
	OriginSession Origin = "session"
	// OriginLocked is the origin of a rule the configuration locks.
	OriginLocked Origin = "locked"
)

// StandingRule is a rule as it is written, its origin, and the time it was added when that is known.
type StandingRule struct {
	Rule   string
	Origin Origin
	Added  time.Time
}

// RuleStore keeps the rules that stand for every session, and those that bind one.
type RuleStore interface {
	ApprovalRules() []StandingRule
	AddApprovalRule(rule string, origin Origin) error
	RemoveApprovalRule(rule string) (bool, error)
	SessionApprovalRules(session string) ([]string, bool)
	AddSessionApprovalRule(session, rule string) (bool, error)
	RemoveSessionApprovalRule(session, rule string) (bool, error)
}

// UnreadableRule is a standing rule no request can be held to, since it does not parse.
type UnreadableRule struct {
	Rule   string
	Origin Origin
	Cause  error
}

// RuleBook reads and changes the standing rules. The rules the configuration locks stay in force whatever the store says.
type RuleBook struct {
	store  RuleStore
	locked func() []string
}

// NewRuleBook returns the book of the rules kept in store, under the rules that locked gives at the time of each call.
func NewRuleBook(store RuleStore, locked func() []string) *RuleBook {
	return &RuleBook{store: store, locked: locked}
}

// Standing returns the rules that bind every session, the locked ones first.
func (b *RuleBook) Standing() []StandingRule {
	locked, _ := b.lockedRules()
	standing := make([]StandingRule, 0, len(locked))
	for _, rule := range locked {
		standing = append(standing, StandingRule{Rule: rule.String(), Origin: OriginLocked})
	}
	for _, stored := range b.store.ApprovalRules() {
		if !names(standing, stored.Rule) {
			standing = append(standing, stored)
		}
	}
	return standing
}

// OfSession returns the rules that bind session alone.
func (b *RuleBook) OfSession(session string) ([]StandingRule, error) {
	rules, found := b.store.SessionApprovalRules(session)
	if !found {
		return nil, &UnknownSessionError{Session: session}
	}
	own := make([]StandingRule, 0, len(rules))
	for _, rule := range rules {
		own = append(own, StandingRule{Rule: rule, Origin: OriginSession})
	}
	return own, nil
}

// Add makes the rule that spec writes bind every session.
func (b *RuleBook) Add(spec string) (Rule, error) {
	rule, err := ParseRule(spec)
	if err != nil {
		return Rule{}, err
	}
	return rule, b.store.AddApprovalRule(rule.String(), OriginManual)
}

// Agree keeps rule for every session, since a human allowed it for good.
func (b *RuleBook) Agree(rule Rule) error {
	return b.store.AddApprovalRule(rule.String(), OriginAgreement)
}

// Remove drops the rule that spec writes from those that bind every session. A locked rule is refused.
func (b *RuleBook) Remove(spec string) (Rule, error) {
	rule, err := ParseRule(spec)
	if err != nil {
		return Rule{}, err
	}
	if b.locks(rule) {
		return Rule{}, &LockedRuleError{Rule: rule.String()}
	}
	removed, err := b.store.RemoveApprovalRule(rule.String())
	return removedRule(rule, removed, err)
}

// AddToSession makes the rule that spec writes bind session alone.
func (b *RuleBook) AddToSession(session, spec string) (Rule, error) {
	rule, err := b.ruleOfSession(session, spec)
	if err != nil {
		return Rule{}, err
	}
	_, err = b.store.AddSessionApprovalRule(session, rule.String())
	return rule, err
}

// RemoveFromSession drops the rule that spec writes from those that bind session.
func (b *RuleBook) RemoveFromSession(session, spec string) (Rule, error) {
	rule, err := b.ruleOfSession(session, spec)
	if err != nil {
		return Rule{}, err
	}
	removed, err := b.store.RemoveSessionApprovalRule(session, rule.String())
	return removedRule(rule, removed, err)
}

// Policy returns the policy the standing rules hold session to, and the rules it had to leave out.
func (b *RuleBook) Policy(session string) (Policy, []UnreadableRule) {
	standing := b.store.ApprovalRules()
	own, _ := b.store.SessionApprovalRules(session)
	for _, rule := range own {
		standing = append(standing, StandingRule{Rule: rule, Origin: OriginSession})
	}
	policy, unreadable := parseStanding(standing)
	locked, unreadableLocked := b.lockedRules()
	return append(policy, locked...), append(unreadable, unreadableLocked...)
}

func (b *RuleBook) ruleOfSession(session, spec string) (Rule, error) {
	if _, found := b.store.SessionApprovalRules(session); !found {
		return Rule{}, &UnknownSessionError{Session: session}
	}
	return ParseRule(spec)
}

func (b *RuleBook) lockedRules() (Policy, []UnreadableRule) {
	written := b.locked()
	standing := make([]StandingRule, 0, len(written))
	for _, rule := range written {
		standing = append(standing, StandingRule{Rule: rule, Origin: OriginLocked})
	}
	return parseStanding(standing)
}

func (b *RuleBook) locks(rule Rule) bool {
	locked, _ := b.lockedRules()
	return slices.Contains(locked, rule)
}

func parseStanding(standing []StandingRule) (Policy, []UnreadableRule) {
	var policy Policy
	var unreadable []UnreadableRule
	for _, stood := range standing {
		rule, err := ParseRule(stood.Rule)
		if err != nil {
			unreadable = append(unreadable, UnreadableRule{Rule: stood.Rule, Origin: stood.Origin, Cause: err})
			continue
		}
		policy = append(policy, rule)
	}
	return policy, unreadable
}

func names(standing []StandingRule, rule string) bool {
	return slices.ContainsFunc(standing, func(stood StandingRule) bool { return stood.Rule == rule })
}

func removedRule(rule Rule, removed bool, err error) (Rule, error) {
	if err != nil {
		return Rule{}, err
	}
	if !removed {
		return Rule{}, &UnknownRuleError{Rule: rule.String()}
	}
	return rule, nil
}
