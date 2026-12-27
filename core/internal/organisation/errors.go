package organisation

import (
	"errors"
	"fmt"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/localized"
)

var (
	// ErrExists reports an add of an organisation name that is already registered.
	ErrExists = localized.NewSentinel(clitext.StateFaultOrgExists, "the organisation already exists")
	// ErrUnknown reports a reference to an organisation that the daemon does not hold.
	ErrUnknown = localized.NewSentinel(clitext.StateFaultOrgUnknown, "no such organisation")
	// ErrNotMember reports an action by a person who is not a member of the organisation.
	ErrNotMember = localized.NewSentinel(clitext.StateFaultOrgNotMember, "the person is not a member of the organisation")
	// ErrRole reports an action by a member whose role in the organisation is too low.
	ErrRole = localized.NewSentinel(clitext.StateFaultOrgRole, "the person's role in the organisation is too low for this action")
	// ErrRoleWord reports a word that names no role of an organisation.
	ErrRoleWord = localized.NewSentinel(clitext.HostFaultOrgRoleWord, "herrscher: the organisation role is not a known role")
	// ErrLastAdmin reports a departure that would leave an organisation with members and no admin.
	ErrLastAdmin = localized.NewSentinel(clitext.StateFaultOrgLastAdmin, "the last admin cannot leave while other members remain")
	// ErrOwnsConnections reports a departure of the last member of an organisation that still owns connections.
	ErrOwnsConnections = localized.NewSentinel(clitext.StateFaultOrgOwnsConnections, "the organisation still owns connections, so its last member cannot leave")
	// ErrOwnsSkills reports a departure of the last member of an organisation that may still hold skills of the library.
	ErrOwnsSkills = localized.NewSentinel(clitext.StateFaultOrgOwnsSkills, "the organisation still holds skills, so its last member cannot leave")
	// ErrAlreadyOwns reports a move of a connection the organisation already owns.
	ErrAlreadyOwns = localized.NewSentinel(clitext.StateFaultConnectionAlreadyInOrg, "the connection already belongs to this organisation")
	// ErrInviteUnknown reports an invitation that is not held, or was already used.
	ErrInviteUnknown = localized.NewSentinel(clitext.ProjectInviteUnknown, "no such invitation, or it was already used")
	// ErrInviteExpired reports an invitation past its expiry, which is then dropped.
	ErrInviteExpired = localized.NewSentinel(clitext.ProjectInviteExpired, "the invitation has expired")
	// ErrPersonExists reports an add of a person identifier that is already registered.
	ErrPersonExists = localized.NewSentinel(clitext.StateFaultPersonExists, "the person is already registered")
	// ErrPersonUnknown reports a link to a person that is not registered.
	ErrPersonUnknown = localized.NewSentinel(clitext.StateFaultUnknownPerson, "no such person")
	// ErrIdentityLinked reports an identity that another person already holds.
	ErrIdentityLinked = localized.NewSentinel(clitext.StateFaultIdentityLinked, "the identity is already linked to a person")
)

// RefusalError is an action an organisation refuses, for the reason Cause gives. Person is the person refused, and Required the role they lack, when the reason is about one.
type RefusalError struct {
	Cause    error
	Org      string
	Person   string
	Required Role
}

// Error names the organisation, and the person and the role the action needs when the refusal is about them.
func (e *RefusalError) Error() string {
	switch {
	case e.Required != "":
		return fmt.Sprintf("%s: %q needs the role %q in organisation %q", e.Cause, e.Person, e.Required, e.Org)
	case e.Person != "":
		return fmt.Sprintf("%s: %q in %q", e.Cause, e.Person, e.Org)
	}
	return fmt.Sprintf("%s: %q", e.Cause, e.Org)
}

// Unwrap returns the reason of the refusal.
func (e *RefusalError) Unwrap() error { return e.Cause }

// Unknown reports that no organisation has the name org.
func Unknown(org string) error {
	return &RefusalError{Cause: ErrUnknown, Org: org}
}

// PersonError is a change of the registered people that is refused, for the reason Cause gives. Identity is the identity another person holds, when the reason is about one.
type PersonError struct {
	Cause    error
	Person   string
	Identity string
}

// Error names the person, and the identity when the refusal is about one.
func (e *PersonError) Error() string {
	if e.Identity != "" {
		return fmt.Sprintf("%s: %q belongs to %q", e.Cause, e.Identity, e.Person)
	}
	return fmt.Sprintf("%s: %q", e.Cause, e.Person)
}

// Unwrap returns the reason of the refusal.
func (e *PersonError) Unwrap() error { return e.Cause }

// UnknownPerson reports that no person has the identifier person.
func UnknownPerson(person string) error {
	return &PersonError{Cause: ErrPersonUnknown, Person: person}
}

type phrase struct {
	cause  error
	key    clitext.Key
	params map[string]any
}

// Explain gives err the words of the operator when it is a refusal of this package, and returns any other error as it is.
func Explain(messages *clitext.Messages, err error) error {
	for _, known := range phrasesOf(err) {
		if errors.Is(err, known.cause) {
			return messages.CausedFailure(i18n.English, err, known.key, known.params)
		}
	}
	return err
}

func phrasesOf(err error) []phrase {
	if refusal, ok := errors.AsType[*RefusalError](err); ok {
		return refusal.phrases()
	}
	if refusal, ok := errors.AsType[*PersonError](err); ok {
		return refusal.phrases()
	}
	return []phrase{
		{ErrInviteExpired, clitext.OrgInviteExpired, nil},
		{ErrInviteUnknown, clitext.OrgInviteUnknown, nil},
	}
}

func (e *RefusalError) phrases() []phrase {
	named := map[string]any{clitext.ParamName: e.Org}
	return []phrase{
		{ErrExists, clitext.OrgExists, named},
		{ErrUnknown, clitext.OrgUnknown, named},
		{ErrNotMember, clitext.OrgNotMember, map[string]any{clitext.ParamName: e.Org, clitext.ParamPerson: e.Person}},
		{ErrRole, clitext.OrgRole, map[string]any{clitext.ParamName: e.Org, clitext.ParamRole: string(e.Required)}},
		{ErrLastAdmin, clitext.OrgLastAdmin, named},
		{ErrOwnsConnections, clitext.OrgOwnsConnections, named},
	}
}

func (e *PersonError) phrases() []phrase {
	named := map[string]any{clitext.ParamName: e.Person}
	return []phrase{
		{ErrPersonExists, clitext.PersonExists, named},
		{ErrPersonUnknown, clitext.PersonUnknown, named},
		{ErrIdentityLinked, clitext.PersonIdentityLinked, map[string]any{clitext.ParamName: e.Identity}},
	}
}
