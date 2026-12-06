package host

import (
	"time"

	"github.com/Herrscherd/herrscher/core/internal/state"
)

func bindSessionConnection(store *state.State, sess state.Session, now time.Time) (state.Session, error) {
	connID, err := store.BindSessionConnection(sess.Name, sess.Vendor, now)
	if err != nil {
		return sess, err
	}
	sess.Connection = connID
	return sess, nil
}
