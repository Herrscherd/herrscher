// Package access decides who may do what: it keeps the role each person and each session holds, and the role each group gives.
package access

import "fmt"

// Refusal says why a change of the roles was refused.
type Refusal int

const (
	// RefusedNoPrincipal says that nobody was named.
	RefusedNoPrincipal Refusal = iota + 1
	// RefusedLocal says that the principal is the local operator, who is always the owner.
	RefusedLocal
	// RefusedSessionRole says that a session cannot hold the role.
	RefusedSessionRole
	// RefusedNoRole says that no role was named.
	RefusedNoRole
	// RefusedUnknownRole says that no person can hold the role.
	RefusedUnknownRole
	// RefusedNotHeld says that the principal holds no role.
	RefusedNotHeld
	// RefusedNoGroup says that no group was named.
	RefusedNoGroup
	// RefusedOwnerMapping says that a group cannot give the owner role.
	RefusedOwnerMapping
	// RefusedMappedRole says that a group cannot give the role.
	RefusedMappedRole
	// RefusedNotMapped says that the group gives no role.
	RefusedNotMapped
)

// RefusedError is a change of the roles that was refused. Subject is the principal, the role or the group the refusal is about, and Choices are the roles that would have been accepted.
type RefusedError struct {
	Refusal Refusal
	Subject string
	Choices []string
}

// Error returns the refusal as developers and logs read it.
func (e *RefusedError) Error() string {
	return fmt.Sprintf("access: change of the roles refused (%d): %q", e.Refusal, e.Subject)
}

func refuse(refusal Refusal, subject string) error {
	return &RefusedError{Refusal: refusal, Subject: subject}
}

func offer[T fmt.Stringer](refusal Refusal, subject string, choices []T) error {
	return &RefusedError{Refusal: refusal, Subject: subject, Choices: Names(choices)}
}

// Names returns the name of each value.
func Names[T fmt.Stringer](values []T) []string {
	names := make([]string, len(values))
	for index, value := range values {
		names[index] = value.String()
	}
	return names
}
