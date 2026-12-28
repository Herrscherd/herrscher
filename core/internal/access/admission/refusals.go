package admission

import (
	"errors"
	"slices"
	"strings"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/localized"
)

// Refusals lists the refusals by which commands turn a caller away for its role.
type Refusals struct {
	needsRole []error
	ownerOnly []error
}

// NewRefusals returns the refusals of this package together with those the commands declare: needsRole asks for a higher role, and ownerOnly for the owner or for this machine.
func NewRefusals(needsRole, ownerOnly []error) Refusals {
	return Refusals{
		needsRole: slices.Concat([]error{ErrScopedAnswerRole}, needsRole),
		ownerOnly: slices.Concat([]error{ErrHumanAnswerRole}, ownerOnly),
	}
}

// Sentinels lists every refusal that is one fixed error.
func (r Refusals) Sentinels() []error {
	return slices.Concat([]error{ErrIdentityUnlinked}, r.needsRole, r.ownerOnly)
}

// Check fails when a command declares a refusal that is not listed.
func (r Refusals) Check(index cli.CommandIndex) error {
	var unknown []error
	leaves := index.Leaves()
	for position := range leaves {
		refusal := leaves[position].RoleRefusal
		if refusal != "" && r.named(refusal) == nil {
			unknown = append(unknown, &UnknownRefusalError{Path: strings.Join(leaves[position].Path, " "), Key: refusal})
		}
	}
	return errors.Join(unknown...)
}

func (r Refusals) named(key string) error {
	for _, refusal := range slices.Concat(r.needsRole, r.ownerOnly) {
		if keyed, ok := errors.AsType[localized.SentinelError](refusal); ok && string(keyed.Key()) == key {
			return refusal
		}
	}
	return nil
}

// Contains reports whether err turns the caller away for who it is, rather than for a fault.
func (r Refusals) Contains(err error) bool {
	return isDenied(err) || isForSomeoneElse(err) || matchesAny(err, r.Sentinels())
}

// ChatReason names the short reason a chat shows for err. It tells nothing that the full text names.
func (r Refusals) ChatReason(err error) clitext.Key {
	switch {
	case errors.Is(err, ErrIdentityUnlinked):
		return clitext.AccessRefusalIdentityUnlinked
	case matchesAny(err, r.needsRole):
		return clitext.AccessRefusalNeedsRole
	}
	denied, found := errors.AsType[*DeniedError](err)
	if !found || denied.Reason != "" || denied.Cause != nil {
		return clitext.AccessRefusalGeneric
	}
	if denied.Refusal.Kind == authz.RefusalOtherPerson {
		return clitext.AccessRefusalOtherPerson
	}
	if denied.Refusal.Kind == authz.RefusalNeedsRole {
		return clitext.AccessRefusalNeedsRole
	}
	return clitext.AccessRefusalGeneric
}

func matchesAny(err error, sentinels []error) bool {
	return slices.ContainsFunc(sentinels, func(sentinel error) bool { return errors.Is(err, sentinel) })
}
