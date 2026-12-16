// Package gitref refuses git refs that git would read as options or reject as names.
package gitref

import (
	"errors"
	"strings"
)

// ErrLooksLikeFlag reports a ref that git would read as an option.
var ErrLooksLikeFlag = errors.New("ref looks like a flag")

// ErrBadBranch reports a branch name that git does not accept as a ref name.
var ErrBadBranch = errors.New("branch name is not a valid ref name")

// CheckBase refuses a base ref git would read as an option; an empty base passes.
func CheckBase(base string) error {
	if strings.HasPrefix(base, "-") {
		return ErrLooksLikeFlag
	}
	return nil
}

// CheckBranch refuses a branch name git would read as an option or reject as a ref name.
func CheckBranch(branch string) error {
	if strings.HasPrefix(branch, "-") {
		return ErrLooksLikeFlag
	}
	if !validBranchName(branch) {
		return ErrBadBranch
	}
	return nil
}

func validBranchName(branch string) bool {
	if branch == "" || branch == "@" || branch == "HEAD" || strings.HasSuffix(branch, ".") || strings.HasSuffix(branch, "/") || strings.HasPrefix(branch, "/") {
		return false
	}
	if strings.Contains(branch, "..") || strings.Contains(branch, "//") || strings.Contains(branch, "@{") || strings.HasSuffix(branch, ".lock") {
		return false
	}
	for _, r := range branch {
		if r < 0x20 || r == 0x7f || strings.ContainsRune(" ~^:?*[\\", r) {
			return false
		}
	}
	for _, component := range strings.Split(branch, "/") {
		if strings.HasPrefix(component, ".") {
			return false
		}
	}
	return true
}
