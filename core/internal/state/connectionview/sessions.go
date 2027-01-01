package connectionview

import (
	"time"

	"github.com/Herrscherd/herrscher/core/internal/connection"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

// Bind picks the connection a session runs on, and stores it when the session had none yet.
func Bind(store *state.State, directory *connection.Directory, sess state.Session, now time.Time) (state.Session, error) {
	connID, err := directory.Bind(connection.Use{Person: sess.Person, Vendor: sess.Vendor, Connection: sess.Connection}, now)
	if err != nil {
		return sess, err
	}
	if connID != sess.Connection {
		if err := store.SetSessionConnection(sess.Name, connID); err != nil {
			return sess, err
		}
	}
	sess.Connection = connID
	return sess, nil
}

// KeepsAccess returns the test that tells whether the person of a session may still use its connection, or nothing without a store.
func KeepsAccess(store *state.State, name string) func() bool {
	if store == nil {
		return nil
	}
	return func() bool {
		sess, ok := store.FindSession(name)
		return !ok || sess.Connection == "" || store.RightOn(sess.Connection, sess.Person).Kept
	}
}
