// Package issuetrigger opens one session per forge issue that matches a configured trigger.
package issuetrigger

import (
	"slices"
	"strings"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

// Filter selects the issues of one repository by a label or by a mention of one login.
type Filter struct {
	key       string
	labels    []string
	mentioned contracts.ForgeLogin
}

// LabelFilter selects the issues that carry label.
func LabelFilter(label string) Filter {
	return Filter{key: "label:" + label, labels: []string{label}}
}

// MentionFilter selects the issues that mention login.
func MentionFilter(login contracts.ForgeLogin) Filter {
	return Filter{key: "mention:" + login.String(), mentioned: login}
}

// Key identifies the filter in the persisted watches of its repository.
func (f Filter) Key() string { return f.key }

// Matches reports whether issue, whose texts may mention a login, is selected by the filter. A label filter reads the labels of the issue, a mention filter reads the texts.
func (f Filter) Matches(issue contracts.Issue, texts []string) bool {
	if !f.mentioned.IsZero() {
		return slices.ContainsFunc(texts, func(text string) bool { return mentions(text, f.mentioned) })
	}
	return slices.ContainsFunc(f.labels, func(label string) bool {
		return slices.ContainsFunc(issue.Labels, func(own string) bool { return strings.EqualFold(own, label) })
	})
}

func mentions(text string, login contracts.ForgeLogin) bool {
	lowered := strings.ToLower(text)
	needle := "@" + strings.ToLower(login.String())
	for from := 0; ; {
		found := strings.Index(lowered[from:], needle)
		if found < 0 {
			return false
		}
		start := from + found
		end := start + len(needle)
		if (start == 0 || !isLoginByte(lowered[start-1])) && (end == len(lowered) || !isLoginByte(lowered[end])) {
			return true
		}
		from = end
	}
}

func isLoginByte(b byte) bool {
	return b >= 'a' && b <= 'z' || b >= '0' && b <= '9' || b == '-' || b == '_'
}

func (f Filter) query(since time.Time) contracts.IssueQuery {
	return contracts.IssueQuery{
		Labels:       f.labels,
		Mentioned:    f.mentioned,
		UpdatedSince: since,
		Sort:         contracts.IssueSortUpdated,
		Direction:    contracts.SortAscending,
	}
}

// Trusted reports whether actor may open sessions: an owner, a member or a collaborator.
func Trusted(actor contracts.ForgeActor) bool {
	switch actor.Association {
	case contracts.AssociationOwner, contracts.AssociationMember, contracts.AssociationCollaborator:
		return true
	case contracts.AssociationNone, contracts.AssociationContributor, contracts.AssociationFirstTimer, contracts.AssociationOther:
		return false
	}
	return false
}
