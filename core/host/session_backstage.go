package host

import (
	"context"

	"github.com/Herrscherd/herrscher/core/internal/session/backstage"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/sessionstore"
)

func newBackstage(store *state.State, journals string, sessions *sessionTable) *backstage.Reader {
	return backstage.New(sessionstore.Backstage{Store: store, Journals: journals}, sessions.readable)
}

func (t *sessionTable) readable(ctx context.Context, session string) (bool, error) {
	err := t.admitRead(ctx, session)
	if err == nil {
		return true, nil
	}
	if roleRefusals().Contains(err) {
		return false, nil
	}
	return false, err
}
