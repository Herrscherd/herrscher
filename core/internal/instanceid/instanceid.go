// Package instanceid resolves and validates the per-daemon instance identifier
// used to namespace global resources (git branches, worktree paths, channel
// titles) so multiple daemons can share one gateway home.
package instanceid

import (
	"crypto/rand"
	"errors"
	"fmt"
	"regexp"
	"strings"
)

const (
	maxOwnerSuffix  = 8
	generatedPrefix = "h"
	generatedLength = 8
)

var idRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,15}$`)

// InvalidIDError reports an instance id that is not a valid slug, given as Value or, when Owner is set, derived as Derived from the owner id Value.
type InvalidIDError struct {
	Value   string
	Derived string
	Owner   bool
}

// Error names the rejected value and the slug it must match.
func (e *InvalidIDError) Error() string {
	if e.Owner {
		return fmt.Sprintf("invalid instance id: owner id %q derives %q, want %s", e.Value, e.Derived, idRe.String())
	}
	return fmt.Sprintf("invalid instance id %q, want %s", e.Value, idRe.String())
}

// ErrUnconfigured reports that neither an explicit id nor an owner was given to derive one from.
var ErrUnconfigured = errors.New("no instance or owner id is configured")

// Validate reports whether id is a well-formed instanceID slug.
func Validate(id string) bool {
	return idRe.MatchString(id)
}

// Slugify derives a short instanceID from an owner identifier (e.g. a gateway
// account snowflake). It returns
// "u" + the last up-to-8 characters of owner, which keeps the result <=9 chars
// and within the validation regex. An empty owner yields an empty string.
func Slugify(owner string) string {
	if owner == "" {
		return ""
	}
	if len(owner) > maxOwnerSuffix {
		owner = owner[len(owner)-maxOwnerSuffix:]
	}
	return "u" + owner
}

// Resolve computes the instanceID from an explicit id, else from the owner id, else returns ErrUnconfigured; an invalid id is an *InvalidIDError.
func Resolve(explicit, owner string) (string, error) {
	if explicit != "" {
		if !Validate(explicit) {
			return "", &InvalidIDError{Value: explicit}
		}
		return explicit, nil
	}
	if owner == "" {
		return "", ErrUnconfigured
	}
	derived := Slugify(owner)
	if !Validate(derived) {
		return "", &InvalidIDError{Value: owner, Derived: derived, Owner: true}
	}
	return derived, nil
}

// Generate returns a fresh random instanceID, for a daemon that was given neither an id nor an owner.
func Generate() string {
	return generatedPrefix + strings.ToLower(rand.Text()[:generatedLength])
}
