// Package bots holds the rules that decide how one agent answers on one gateway: whether it is active, which triggers it answers, and how many messages the people who reach it may send.
package bots

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/Herrscherd/herrscher-contracts/gateway"
)

const (
	switchOn       = "on"
	switchOff      = "off"
	triggerMention = "mentions"
	triggerReply   = "replies"
	triggerPrivate = "private"
	sessionJoint   = " · "
	ellipsis       = "…"
)

// MaxActivityTextRunes is the longest activity text a bot shows, in runes.
const MaxActivityTextRunes = 128

// ErrNegativeLimit reports a limit below zero, where zero already means no limit.
var ErrNegativeLimit = errors.New("a bot limit is a whole number, zero or more")

// Expectation says what a value must be when it is not one of the listed choices.
type Expectation int

// Expectation kinds, where ExpectsChoice means one of the ValueError choices.
const (
	ExpectsChoice Expectation = iota
	ExpectsWhole
	ExpectsAmount
	ExpectsLine
)

// ValueError reports a value a bot rule does not accept, with the choices it does accept or the kind of number it must be.
type ValueError struct {
	Field    string
	Value    string
	Admitted []string
	Expects  Expectation
	Max      int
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

// Rule is how an agent answers on one gateway. Hourly, PerMinute and Daily are zero when no limit applies; Daily is in dollars.
type Rule struct {
	Active       bool     `json:"active"`
	AnswersTo    Triggers `json:"answersTo"`
	Hourly       int      `json:"hourly"`
	PerMinute    int      `json:"perMinute"`
	Daily        float64  `json:"daily"`
	InheritImage bool     `json:"inheritImage"`
	InheritName  bool     `json:"inheritName"`
	Status       string   `json:"status"`
	Activity     string   `json:"activity"`
	ActivityText string   `json:"activityText"`
	ShowSession  bool     `json:"showSession"`
	Unknown      Unknown  `json:"unknown"`
}

// Unlimited is the rule without its limits, the one that applies to the operator.
func (r Rule) Unlimited() Rule {
	r.Hourly, r.PerMinute, r.Daily = 0, 0, 0
	return r
}

// Presence is what the bot shows next to its name, where session is the designation of the session running for the agent, or empty when none runs; an empty field keeps the default of the platform.
func (r Rule) Presence(session string) gateway.BotPresence {
	return gateway.BotPresence{Status: r.Status, Activity: r.Activity, Text: r.ShownText(session)}
}

// ShownText is the activity text the bot shows: the set text, followed by the session designation when the rule shows the session and one runs.
func (r Rule) ShownText(session string) string {
	if !r.ShowSession {
		return r.ActivityText
	}
	return ComposeActivityText(r.ActivityText, session)
}

// SessionNeedsActivity reports whether the rule shows a session without an activity, which the platform would not display.
func (r Rule) SessionNeedsActivity() bool {
	return r.ShowSession && r.Activity == ""
}

// ComposeActivityText joins the set text and the designation of a running session, one line cut to MaxActivityTextRunes runes with an ellipsis; an empty designation leaves the set text alone.
func ComposeActivityText(set, session string) string {
	designation := strings.Join(strings.Fields(session), " ")
	if designation == "" {
		return set
	}
	text := designation
	if set != "" {
		text = set + sessionJoint + designation
	}
	return truncateRunes(text, MaxActivityTextRunes)
}

func truncateRunes(text string, limit int) string {
	if utf8.RuneCountInString(text) <= limit {
		return text
	}
	kept := []rune(text)[:limit-1]
	return strings.TrimRight(string(kept), " ") + ellipsis
}

// Capped reports whether the rule holds a daily spending cap.
func (r Rule) Capped() bool { return r.Daily > 0 }

// DefaultRule is the rule of an agent that has no rule file: active, answering every trigger, without limits.
func DefaultRule() Rule {
	return Rule{Active: true, AnswersTo: Triggers{Mentions: true, Replies: true, Private: true}}
}

// Ignores lists the triggers the rule does not answer, for a gateway to drop.
func (r Rule) Ignores() gateway.BotTriggers {
	return gateway.BotTriggers{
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

// CheckChoice refuses a value that is not one of the admitted choices, where an empty value is always accepted.
func CheckChoice(field, value string, admitted []string) error {
	if value == "" || slices.Contains(admitted, value) {
		return nil
	}
	return &ValueError{Field: field, Value: value, Admitted: admitted}
}

// ParseActivityText reads the text of an activity: the edges are trimmed, and it is one line of at most MaxActivityTextRunes runes.
func ParseActivityText(field, text string) (string, error) {
	trimmed := strings.TrimSpace(text)
	if strings.ContainsAny(trimmed, "\r\n") || utf8.RuneCountInString(trimmed) > MaxActivityTextRunes {
		return "", &ValueError{Field: field, Value: trimmed, Expects: ExpectsLine, Max: MaxActivityTextRunes}
	}
	return trimmed, nil
}

// ParseLimit reads a limit: a whole number, where zero removes the limit.
func ParseLimit(field, text string) (int, error) {
	value, err := strconv.Atoi(strings.TrimSpace(text))
	if err != nil || value < 0 {
		return 0, &ValueError{Field: field, Value: text, Expects: ExpectsWhole}
	}
	return value, nil
}

// ParseAmount reads a sum of dollars, where zero removes the cap.
func ParseAmount(field, text string) (float64, error) {
	value, err := strconv.ParseFloat(strings.TrimSpace(text), 64)
	if err != nil || math.IsNaN(value) || math.IsInf(value, 0) || value < 0 {
		return 0, &ValueError{Field: field, Value: text, Expects: ExpectsAmount}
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
	if rule.Hourly < 0 || rule.PerMinute < 0 || rule.Daily < 0 {
		return Rule{}, ErrNegativeLimit
	}
	return rule, nil
}
