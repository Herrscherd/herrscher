package host

import "github.com/Herrscherd/herrscher/core/internal/state"

func chooseConnection(store *state.State, person, vendor string, live map[string]bool) string {
	if connID := store.DefaultConnection(person, vendor, live); connID != "" {
		return connID
	}
	if connID := sharedConnectionOf(store, person, vendor, live); connID != "" {
		return connID
	}
	for _, org := range store.OrgsOf(person) {
		if connID := orgConnectionOf(store, org, vendor, live); connID != "" {
			return connID
		}
	}
	return ""
}

func sharedConnectionOf(store *state.State, person, vendor string, live map[string]bool) string {
	for _, mark := range store.SnapshotConnectionMarks() {
		if mark.Type != vendor || !live[mark.ID] {
			continue
		}
		if _, shared := store.ShareOf(mark.ID, person); shared && store.KeepsOrgAccess(mark.ID, person) {
			return mark.ID
		}
	}
	return ""
}

func orgConnectionOf(store *state.State, org, vendor string, live map[string]bool) string {
	owner := state.OrgOwner(org)
	if connID := store.DefaultConnection(owner, vendor, live); connID != "" {
		return connID
	}
	for _, mark := range store.SnapshotConnectionMarks() {
		if mark.Owner == owner && mark.Type == vendor && live[mark.ID] {
			return mark.ID
		}
	}
	return ""
}

func sessionKeepsAccess(store *state.State, name string) func() bool {
	if store == nil {
		return nil
	}
	return func() bool {
		sess, ok := findSession(store, name)
		return !ok || sess.Connection == "" || store.KeepsOrgAccess(sess.Connection, sess.Person)
	}
}

func (d *sessionDriver) accessKept() bool {
	return d.keepsAccess == nil || d.keepsAccess()
}
