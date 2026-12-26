// Package worktreerules holds the rules a project sets for its worktrees and branches. Every rule is parsed once, when it is
// written, so a Rules value that exists is always valid, and an unset rule answers with its default.
package worktreerules

import (
	"encoding/json"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/Herrscherd/herrscher/core/internal/gitref"
)

// InvalidError is the refusal of a value that its rule does not accept.
type InvalidError struct {
	Rule  string
	Value string
}

// Error names the rule and the value it refused.
func (e *InvalidError) Error() string {
	return fmt.Sprintf("worktreerules: %s does not accept %q", e.Rule, e.Value)
}

// Rule names as the commands and the JSON spell them.
const (
	RuleBase       = "base"
	RuleTemplate   = "template"
	RuleAfterMerge = "after-merge"
	RulePush       = "push"
	RuleForbidden  = "forbidden"
)

// ResetWord given as the value of a rule restores its default.
const ResetWord = "default"

// Base choices: the base a new worktree starts from.
const (
	BaseOrigin = "origin"
	BaseHead   = "head"
)

// AfterMerge choices: what happens to the worktree and its local branch once their pull request is merged.
const (
	AfterMergeKeep   = "keep"
	AfterMergeDelete = "delete"
)

// Push choices: whether a session pushes its branch at the end of each turn.
const (
	PushManual  = "manual"
	PushTurnEnd = "turn-end"
)

// DefaultTemplate is the branch name proposed for an issue when the project sets none.
const DefaultTemplate = "{type}/{issue}-{titre}"

func defaultForbidden() []string {
	return []string{"master", "release/*"}
}

var placeholder = regexp.MustCompile(`\{([a-z]+)\}`)

// Template is the pattern of the branch proposed for an issue. Its placeholders are {type}, {issue} and {titre}.
type Template struct {
	text string
}

// ParseTemplate reads a branch template and refuses one that uses an unknown placeholder or that yields an invalid git
// branch name for a sample issue.
func ParseTemplate(text string) (Template, error) {
	for _, match := range placeholder.FindAllStringSubmatch(text, -1) {
		if !slices.Contains(templatePlaceholders(), match[1]) {
			return Template{}, &InvalidError{Rule: RuleTemplate, Value: text}
		}
	}
	if !strings.Contains(text, "{issue}") && !strings.Contains(text, "{titre}") {
		return Template{}, &InvalidError{Rule: RuleTemplate, Value: text}
	}
	candidate := Template{text: text}
	if err := gitref.CheckBranch(candidate.Render(sampleValues())); err != nil {
		return Template{}, &InvalidError{Rule: RuleTemplate, Value: text}
	}
	return candidate, nil
}

func sampleValues() Values {
	return Values{Type: "feat", Issue: "1", Title: "titre"}
}

func templatePlaceholders() []string {
	return []string{"type", "issue", "titre"}
}

// Values fills a template: the kind of the issue, its number and the slug of its title.
type Values struct {
	Type  string
	Issue string
	Title string
}

// Render fills the template with values. A title that is empty leaves no trailing dash.
func (t Template) Render(values Values) string {
	text := t.Text()
	text = strings.NewReplacer("{type}", values.Type, "{issue}", values.Issue, "{titre}", values.Title).Replace(text)
	return strings.TrimRight(text, "-")
}

// Text returns the template as written, or the default template when none is set.
func (t Template) Text() string {
	if t.text == "" {
		return DefaultTemplate
	}
	return t.text
}

// Rules are the rules of one project. The zero Rules holds every default.
type Rules struct {
	base         string
	template     Template
	afterMerge   string
	push         string
	forbidden    []string
	forbiddenSet bool
}

// Update is the change a write asks for. A nil field leaves its rule as it is, and the value ResetWord restores its default.
type Update struct {
	Base       *string
	Template   *string
	AfterMerge *string
	Push       *string
	Forbidden  *[]string
}

// Updated returns the rules with update applied. It refuses the whole update when one of its values is invalid.
func (r Rules) Updated(update Update) (Rules, error) {
	next := r.Clone()
	for _, apply := range []func(*Rules, Update) error{applyChoices, applyTemplate, applyForbidden} {
		if err := apply(&next, update); err != nil {
			return Rules{}, err
		}
	}
	renames := update.Template != nil || update.Forbidden != nil
	if renames && next.Forbids(next.template.Render(sampleValues())) {
		return Rules{}, &InvalidError{Rule: RuleTemplate, Value: next.template.Text()}
	}
	return next, nil
}

func applyChoices(next *Rules, update Update) error {
	for _, choice := range []struct {
		rule    string
		asked   *string
		target  *string
		allowed []string
	}{
		{RuleBase, update.Base, &next.base, []string{BaseOrigin, BaseHead}},
		{RuleAfterMerge, update.AfterMerge, &next.afterMerge, []string{AfterMergeKeep, AfterMergeDelete}},
		{RulePush, update.Push, &next.push, []string{PushManual, PushTurnEnd}},
	} {
		if choice.asked == nil {
			continue
		}
		value, err := parseChoice(choice.rule, *choice.asked, choice.allowed...)
		if err != nil {
			return err
		}
		*choice.target = value
	}
	return nil
}

func applyTemplate(next *Rules, update Update) error {
	if update.Template == nil {
		return nil
	}
	template, err := parseTemplateValue(*update.Template)
	if err != nil {
		return err
	}
	next.template = template
	return nil
}

func applyForbidden(next *Rules, update Update) error {
	if update.Forbidden == nil {
		return nil
	}
	forbidden, err := parseForbidden(*update.Forbidden)
	if err != nil {
		return err
	}
	next.forbidden = forbidden
	next.forbiddenSet = forbidden != nil
	return nil
}

func parseTemplateValue(text string) (Template, error) {
	if text == ResetWord {
		return Template{}, nil
	}
	return ParseTemplate(text)
}

func parseChoice(rule, text string, choices ...string) (string, error) {
	if text == ResetWord {
		return "", nil
	}
	if !slices.Contains(choices, text) {
		return "", &InvalidError{Rule: rule, Value: text}
	}
	return text, nil
}

func parseForbidden(patterns []string) ([]string, error) {
	if len(patterns) == 1 && patterns[0] == ResetWord {
		return nil, nil
	}
	kept := make([]string, 0, len(patterns))
	for _, pattern := range patterns {
		if _, err := path.Match(pattern, ""); err != nil || pattern == "" {
			return nil, &InvalidError{Rule: RuleForbidden, Value: pattern}
		}
		kept = append(kept, pattern)
	}
	return kept, nil
}

// Clone returns rules that share nothing with r.
func (r Rules) Clone() Rules {
	clone := r
	clone.forbidden = slices.Clone(r.forbidden)
	return clone
}

// IsZero reports whether every rule keeps its default.
func (r Rules) IsZero() bool {
	return r.base == "" && r.template == Template{} && r.afterMerge == "" && r.push == "" && !r.forbiddenSet
}

// BaseRule returns the base new worktrees start from, origin by default.
func (r Rules) BaseRule() string {
	if r.base == "" {
		return BaseOrigin
	}
	return r.base
}

// Template returns the branch template of the project.
func (r Rules) Template() Template {
	return r.template
}

// AfterMergeRule returns what happens once a pull request is merged, keep by default.
func (r Rules) AfterMergeRule() string {
	if r.afterMerge == "" {
		return AfterMergeKeep
	}
	return r.afterMerge
}

// PushRule returns when a session pushes its branch, manual by default.
func (r Rules) PushRule() string {
	if r.push == "" {
		return PushManual
	}
	return r.push
}

// Forbidden returns the branch patterns no agent may commit to or push, the defaults unless the project sets others.
func (r Rules) Forbidden() []string {
	if !r.forbiddenSet {
		return defaultForbidden()
	}
	return slices.Clone(r.forbidden)
}

// Forbids reports whether a branch is forbidden to agents, as a default branch of the repository or by a pattern.
func (r Rules) Forbids(branch string, defaultBranches ...string) bool {
	if branch == "" {
		return false
	}
	if slices.Contains(defaultBranches, branch) {
		return true
	}
	for _, pattern := range r.Forbidden() {
		if matchesPattern(pattern, branch) {
			return true
		}
	}
	return false
}

func matchesPattern(pattern, branch string) bool {
	if prefix, deep := strings.CutSuffix(pattern, "/*"); deep {
		return strings.HasPrefix(branch, prefix+"/") && len(branch) > len(prefix)+1
	}
	matched, err := path.Match(pattern, branch)
	return err == nil && matched
}

// Entry is one rule as the commands show it: its value, a string or a list of strings, and whether it is the default.
type Entry struct {
	Rule    string `json:"rule"`
	Value   any    `json:"value"`
	Default bool   `json:"default"`
}

// Entries lists every rule with its effective value, in a fixed order.
func (r Rules) Entries() []Entry {
	return []Entry{
		{Rule: RuleBase, Value: r.BaseRule(), Default: r.base == ""},
		{Rule: RuleTemplate, Value: r.template.Text(), Default: r.template == Template{}},
		{Rule: RuleAfterMerge, Value: r.AfterMergeRule(), Default: r.afterMerge == ""},
		{Rule: RulePush, Value: r.PushRule(), Default: r.push == ""},
		{Rule: RuleForbidden, Value: r.Forbidden(), Default: !r.forbiddenSet},
	}
}

type stored struct {
	Base       string    `json:"base,omitempty"`
	Template   string    `json:"template,omitempty"`
	AfterMerge string    `json:"after_merge,omitempty"`
	Push       string    `json:"push,omitempty"`
	Forbidden  *[]string `json:"forbidden,omitempty"`
}

// MarshalJSON writes the rules that are set, and nothing for the defaults.
func (r Rules) MarshalJSON() ([]byte, error) {
	out := stored{Base: r.base, Template: r.template.text, AfterMerge: r.afterMerge, Push: r.push}
	if r.forbiddenSet {
		forbidden := r.forbidden
		out.Forbidden = &forbidden
	}
	return json.Marshal(out)
}

// UnmarshalJSON reads rules written by MarshalJSON, refusing any value that the commands refuse.
func (r *Rules) UnmarshalJSON(data []byte) error {
	var saved stored
	if err := json.Unmarshal(data, &saved); err != nil {
		return err
	}
	update := Update{}
	if saved.Base != "" {
		update.Base = &saved.Base
	}
	if saved.Template != "" {
		update.Template = &saved.Template
	}
	if saved.AfterMerge != "" {
		update.AfterMerge = &saved.AfterMerge
	}
	if saved.Push != "" {
		update.Push = &saved.Push
	}
	if saved.Forbidden != nil {
		update.Forbidden = saved.Forbidden
	}
	parsed, err := Rules{}.Updated(update)
	if err != nil {
		return err
	}
	*r = parsed
	return nil
}
