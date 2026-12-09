// Package gitref refuses git refs that git would read as options.
package gitref

import (
	"errors"
	"strings"
)

// ErrLooksLikeFlag reports a ref that git would read as an option.
var ErrLooksLikeFlag = errors.New("ref looks like a flag")

// CheckBase refuses a base ref git would read as an option; an empty base passes.
func CheckBase(base string) error {
	if strings.HasPrefix(base, "-") {
		return ErrLooksLikeFlag
	}
	return nil
}

// CheckBranch refuses a branch name git would read as an option, since git takes the value of -b even when it starts with a dash.
func CheckBranch(branch string) error {
	if strings.HasPrefix(branch, "-") {
		return ErrLooksLikeFlag
	}
	return nil
}
