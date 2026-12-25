// Package instance decides which instance id a daemon serves under: the one its state recorded, the one its settings ask for, or a fresh one.
// The id names the branches, the worktree folders and the channels of the daemon, so several daemons can share one machine.
package instance

import (
	"crypto/rand"
	"regexp"
	"strings"
)

const (
	ownerPrefix     = "u"
	maxOwnerSuffix  = 8
	generatedPrefix = "h"
	generatedLength = 8
)

var idRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,15}$`)

// ValidID reports whether id is a well-formed instance id.
func ValidID(id string) bool {
	return idRe.MatchString(id)
}

func derivedFrom(owner string) string {
	return ownerPrefix + owner[max(0, len(owner)-maxOwnerSuffix):]
}

func generate() string {
	return generatedPrefix + strings.ToLower(rand.Text()[:generatedLength])
}
