package gitenv

import (
	"slices"
	"strings"
)

type keyRoles struct {
	alias           bool
	program         bool
	steers          bool
	transport       string
	submoduleUpdate bool
	fixed           string
	pinned          bool
}

func classify(key, value string) keyRoles {
	lower := strings.ToLower(key)
	last := lastSegment(lower)
	alias := strings.HasPrefix(lower, "alias.")
	fixed, pinned := fixedValue(lower, last)
	return keyRoles{
		alias:           alias,
		program:         runsProgram(lower, last) || (alias && strings.HasPrefix(value, "!")),
		steers:          steersGitKey(lower, last),
		transport:       transportSegment(last),
		submoduleUpdate: isSubmoduleUpdate(lower),
		fixed:           fixed,
		pinned:          pinned,
	}
}

func (roles keyRoles) refusedOnCommandLine(verb string) bool {
	if roles.alias || roles.program || roles.steers {
		return true
	}
	return roles.runsTransportIn(verb)
}

func (roles keyRoles) refusedInEnvironment() bool {
	return roles.alias || roles.program || roles.steers || roles.transport != ""
}

func (roles keyRoles) runsTransportIn(verb string) bool {
	switch roles.transport {
	case uploadPackSegment, gitProxySegment:
		return true
	case receivePackSegment:
		return verb == pushVerb
	case uploadArchiveSegment:
		return verb == archiveVerb
	}
	return false
}

func transportSegment(last string) string {
	switch last {
	case uploadPackSegment, gitProxySegment, receivePackSegment, uploadArchiveSegment:
		return last
	}
	return ""
}

func runsProgram(lower, last string) bool {
	switch {
	case endsWithCommandVariable(last), last == "textconv", last == "browser", last == "viewer", last == "tool":
		return true
	case lower == "help.format", lower == "interactive.difffilter":
		return true
	}
	return hasPrefixIn(lower, "pager.", "browser.", "man.", "difftool.", "mergetool.")
}

func steersGitKey(lower, last string) bool {
	switch {
	case endsWithCommandVariable(last), strings.EqualFold(lower, hooksKey), strings.EqualFold(lower, templateDirKey), strings.EqualFold(lower, worktreeKey):
		return true
	}
	return hasPrefixIn(lower, "protocol.", "include")
}

func fixedValue(lower, last string) (string, bool) {
	switch {
	case hasPrefixIn(lower, "pager."), lower == "log.showsignature", last == "required" && hasPrefixIn(lower, "filter."), last == "fsmonitor":
		return disabledValue, true
	case last == "textconv":
		return "cat", true
	case lower == "help.format":
		return "man", true
	}
	return "", false
}

func hasPrefixIn(value string, prefixes ...string) bool {
	return slices.ContainsFunc(prefixes, func(prefix string) bool {
		return strings.HasPrefix(value, prefix)
	})
}
