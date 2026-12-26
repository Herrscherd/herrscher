// Package accountview reads which local account profiles the stored sessions use.
package accountview

import "github.com/Herrscherd/herrscher/core/internal/state"

// UsesLocalAccounts reports whether a session runs on this machine, and so on its account profiles.
func UsesLocalAccounts(session *state.Session) bool {
	return session.Host == ""
}

// UsesProfile reports whether a session runs on a local profile of a vendor, by its name or by following the default when the profile is the default.
func UsesProfile(session *state.Session, vendor, profile string, isDefault bool) bool {
	return session.Vendor == vendor && UsesLocalAccounts(session) && (session.Account == profile || (isDefault && session.Account == ""))
}

// ProfileUsers lists the sessions using a profile of a vendor, with those that follow the default when the profile is the default.
func ProfileUsers(sessions []state.Session, vendor, profile string, isDefault bool) []string {
	return namesWhere(sessions, func(session *state.Session) bool {
		return UsesProfile(session, vendor, profile, isDefault)
	})
}

// ResumingUnderDefault lists the sessions of a vendor that would resume their conversation under its default profile.
func ResumingUnderDefault(sessions []state.Session, vendor string) []string {
	return namesWhere(sessions, func(session *state.Session) bool {
		return session.ResumeToken != "" && UsesProfile(session, vendor, "", true)
	})
}

func namesWhere(sessions []state.Session, wanted func(*state.Session) bool) []string {
	var names []string
	for index := range sessions {
		if session := &sessions[index]; wanted(session) {
			names = append(names, session.Name)
		}
	}
	return names
}
