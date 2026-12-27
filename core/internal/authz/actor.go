package authz

import (
	"fmt"
	"strings"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/localized"
)

// LocalPersonID is the person who runs this machine, created on the first start.
const LocalPersonID = "local"

// ErrCallerUnlinked reports a caller that is linked to no person and holds no project right.
var ErrCallerUnlinked = localized.NewSentinel(clitext.HostFaultCallerUnlinked, "the caller is linked to no person and holds no project right")

// Actor is the caller of an operation: its principal, the person it acts for (empty when it is linked to no person), and whether it is a guest. A session opened by a session of a guest is a guest too.
type Actor struct {
	Principal string
	Person    string
	Guest     bool
}

// PersonActor is the actor of a person acting under their own name.
func PersonActor(person string) Actor {
	return Actor{Principal: person, Person: person}
}

// SessionOwner is the person a session opened by the actor belongs to: nobody for a guest, the local person when the actor is linked to none, and the actor's person otherwise.
func (actor Actor) SessionOwner() string {
	switch {
	case actor.Guest:
		return ""
	case actor.Person == "":
		return LocalPersonID
	default:
		return actor.Person
	}
}

// Linked reports whether the actor acts for a registered person.
func (actor Actor) Linked() bool {
	return actor.Person != ""
}

// IsLocal reports whether the actor acts for the person who runs this machine.
func (actor Actor) IsLocal() bool {
	return actor.Person == LocalPersonID
}

// RequireLinked refuses an actor that acts for no person with ErrCallerUnlinked.
func (actor Actor) RequireLinked() error {
	if actor.Linked() {
		return nil
	}
	return fmt.Errorf("%w: %q", ErrCallerUnlinked, actor.Principal)
}

const unlinkedLabelPrefix = "principal:"

// Label names the actor in journals and as the creator of a schedule: its person when linked, its principal otherwise, prefixed so that no principal can pass for a person.
func (actor Actor) Label() string {
	if actor.Linked() {
		return actor.Person
	}
	return unlinkedLabelPrefix + actor.Principal
}

// UnlinkedLabel returns the principal that label names when it is the label of an actor linked to no person.
func UnlinkedLabel(label string) (string, bool) {
	return strings.CutPrefix(label, unlinkedLabelPrefix)
}
