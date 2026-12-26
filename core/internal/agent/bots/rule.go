// Package bots holds the rules that decide how one agent answers on one gateway: whether it is active, which triggers it answers, and how many messages the people who reach it may send.
package bots

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

const (
	switchOn       = "on"
	switchOff      = "off"
	triggerMention = "mentions"
	triggerReply   = "replies"
	triggerPrivate = "private"
	limitAdmitted  = "whole numbers from 0"
)

// ErrNegativeLimit reports a limit below zero, where zero already means no limit.
var ErrNegativeLimit = errors.New("a bot limit is a whole number, zero or more")

// ValueError reports a value a bot rule does not accept, with a description of the values it does accept.
type ValueError struct {
	Field    string
	Value    string
	Admitted []string
}

func (e *ValueError) Error() string {
	return fmt.Sprintf("bot rule %s: %q is not accepted", e.Field, e.Value)
}

// Triggers is the set of things that address a bot: a mention, a reply to one of its messages and a private message.
type Triggers struct {
	Mentions bool `json:"mentions"`
	Replies  bool `json:"replies"`
	Private  bool `json:"private"`
}

// Rule is how an agent answers on one gateway. Hourly and PerMinute are zero when no limit applies.
type Rule struct {
	Active    bool     `json:"active"`
	AnswersTo Triggers `json:"answersTo"`
	Hourly    int      `json:"hourly"`
	PerMinute int      `json:"perMinute"`
}

// DefaultRule is the rule of an agent that has no rule file: active, answering every trigger, without limits.
func DefaultRule() Rule {
	return Rule{Active: true, AnswersTo: Triggers{Mentions: true, Replies: true, Private: true}}
}

// Ignores lists the triggers the rule does not answer, for a gateway to drop.
func (r Rule) Ignores() contracts.BotTriggers {
	return contracts.BotTriggers{
		Mentions: !r.AnswersTo.Mentions,
		Replies:  !r.AnswersTo.Replies,
		Private:  !r.AnswersTo.Private,
	}
}

// Names lists the triggers the set holds, in the order a person reads them.
func (t Triggers) Names() []string {
	names := make([]string, 0, len(TriggerNames()))
	for _, name := range TriggerNames() {
		if t.has(name) {
			names = append(names, name)
		}
	}
	return names
}

func (t Triggers) has(name string) bool {
	switch name {
	case triggerMention:
		return t.Mentions
	case triggerReply:
		return t.Replies
	case triggerPrivate:
		return t.Private
	default:
		return false
	}
}

// SwitchNames lists the words a switch accepts.
func SwitchNames() []string { return []string{switchOn, switchOff} }

// TriggerNames lists the triggers a rule accepts, in the order a person reads them.
func TriggerNames() []string { return []string{triggerMention, triggerReply, triggerPrivate} }

// ParseSwitch reads on or off.
func ParseSwitch(field, text string) (bool, error) {
	switch strings.TrimSpace(text) {
	case switchOn:
		return true, nil
	case switchOff:
		return false, nil
	default:
		return false, &ValueError{Field: field, Value: text, Admitted: SwitchNames()}
	}
}

// ParseTriggers reads a comma-separated list of triggers, where an empty text is the empty set.
func ParseTriggers(field, text string) (Triggers, error) {
	var triggers Triggers
	for _, part := range strings.Split(text, ",") {
		name := strings.TrimSpace(part)
		if name == "" {
			continue
		}
		if !slices.Contains(TriggerNames(), name) {
			return Triggers{}, &ValueError{Field: field, Value: name, Admitted: TriggerNames()}
		}
		triggers = triggers.with(name)
	}
	return triggers, nil
}

func (t Triggers) with(name string) Triggers {
	switch name {
	case triggerMention:
		t.Mentions = true
	case triggerReply:
		t.Replies = true
	case triggerPrivate:
		t.Private = true
	}
	return t
}

// ParseLimit reads a limit: a whole number, where zero removes the limit.
func ParseLimit(field, text string) (int, error) {
	value, err := strconv.Atoi(strings.TrimSpace(text))
	if err != nil || value < 0 {
		return 0, &ValueError{Field: field, Value: text, Admitted: []string{limitAdmitted}}
	}
	return value, nil
}

// Encode writes the rule as the file of one agent and gateway.
func (r Rule) Encode() ([]byte, error) {
	return json.MarshalIndent(r, "", "  ")
}

// Decode reads a rule file, and refuses a file that holds a negative limit.
func Decode(raw []byte) (Rule, error) {
	var rule Rule
	if err := json.Unmarshal(raw, &rule); err != nil {
		return Rule{}, fmt.Errorf("bot rule file: %w", err)
	}
	if rule.Hourly < 0 || rule.PerMinute < 0 {
		return Rule{}, ErrNegativeLimit
	}
	return rule, nil
}
