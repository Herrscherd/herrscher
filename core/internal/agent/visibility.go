package agent

import (
	"fmt"
	"strings"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/localized"
)

const (
	visibilityEveryoneWord = "everyone"
	visibilityOwnerWord    = "owner"
	visibilityOrgPrefix    = "org:"
)

// InOrganisation reports whether a person is a member of an organisation.
type InOrganisation func(org, person string) bool

type visibilityKind uint8

const (
	kindEveryone visibilityKind = iota
	kindOwner
	kindOrg
)

// Visibility says who may make an agent work: everyone, the local person alone, or the members of one organisation. The zero value is everyone, the default of an agent that sets none.
type Visibility struct {
	kind visibilityKind
	org  string
}

// VisibilityEveryone lets every person make the agent work.
func VisibilityEveryone() Visibility { return Visibility{kind: kindEveryone} }

// VisibilityOwner lets only the local person make the agent work.
func VisibilityOwner() Visibility { return Visibility{kind: kindOwner} }

// ParseVisibility reads a visibility word: everyone, owner, or org:<name>. An empty word is everyone.
func ParseVisibility(text string) (Visibility, error) {
	word := strings.TrimSpace(text)
	switch word {
	case "", visibilityEveryoneWord:
		return VisibilityEveryone(), nil
	case visibilityOwnerWord:
		return VisibilityOwner(), nil
	}
	org, found := strings.CutPrefix(word, visibilityOrgPrefix)
	if found && strings.TrimSpace(org) != "" {
		return Visibility{kind: kindOrg, org: strings.TrimSpace(org)}, nil
	}
	return Visibility{}, &ProfileValueError{Field: string(FieldVisibility), Value: text}
}

// String writes the visibility as the word ParseVisibility reads back.
func (v Visibility) String() string {
	switch v.kind {
	case kindOwner:
		return visibilityOwnerWord
	case kindOrg:
		return visibilityOrgPrefix + v.org
	case kindEveryone:
	}
	return visibilityEveryoneWord
}

// Organisation names the organisation a visibility is limited to, and false when it is not limited to one.
func (v Visibility) Organisation() (string, bool) {
	return v.org, v.kind == kindOrg
}

// Admits reports whether person may make an agent with this visibility work. The local person always does, and so does everyone when the visibility is everyone.
func (v Visibility) Admits(person string, belongs InOrganisation) bool {
	if person == authz.LocalPersonID {
		return true
	}
	switch v.kind {
	case kindEveryone:
		return true
	case kindOrg:
		return person != "" && belongs != nil && belongs(v.org, person)
	case kindOwner:
	}
	return false
}

// EffectiveVisibility is the visibility that applies to the agent: owner alone when its visibility file cannot be read, so that an unreadable file closes the agent.
func (a Agent) EffectiveVisibility() Visibility {
	if a.VisibilityErr != nil {
		return VisibilityOwner()
	}
	return a.Visibility
}

// MayUse is the rule of who may make an agent work: it refuses person with a VisibilityRefusedError when the visibility of current excludes them.
func MayUse(person string, current Agent, belongs InOrganisation) error {
	if current.EffectiveVisibility().Admits(person, belongs) {
		return nil
	}
	return &VisibilityRefusedError{Agent: current.Name}
}

// UnknownOrganisationError refuses a visibility that names an organisation the daemon does not know.
type UnknownOrganisationError struct {
	Name string
}

func (e *UnknownOrganisationError) Error() string {
	return fmt.Sprintf("no organisation %q", e.Name)
}

// MessageKey names the reply of the refusal.
func (e *UnknownOrganisationError) MessageKey() localized.Key {
	return clitext.HostErrVisibilityOrg
}

// MessageParams gives the organisation the refusal names.
func (e *UnknownOrganisationError) MessageParams() localized.Params {
	return localized.Params{clitext.ParamName: e.Name}
}

// VisibilityRefusedError refuses the use of an agent to a person its visibility excludes.
type VisibilityRefusedError struct {
	Agent string
}

func (e *VisibilityRefusedError) Error() string {
	return fmt.Sprintf("agent %q is not visible to this person", e.Agent)
}

// MessageKey names the reply of the refusal.
func (e *VisibilityRefusedError) MessageKey() localized.Key {
	return clitext.HostErrAgentVisibility
}

// MessageParams gives the agent the refusal names.
func (e *VisibilityRefusedError) MessageParams() localized.Params {
	return localized.Params{clitext.ParamAgent: e.Agent}
}
