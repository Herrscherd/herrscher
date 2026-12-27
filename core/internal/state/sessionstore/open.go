package sessionstore

import "github.com/Herrscherd/herrscher/core/internal/state"

// Open returns the test that tells whether a session is stored and not archived.
func Open(store *state.State) func(session string) bool {
	return func(session string) bool {
		sess, ok := store.FindSession(session)
		return ok && !sess.Archived
	}
}
