package host

import (
	"context"

	"github.com/Herrscherd/herrscher/core/internal/session/backstage"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/sessionstore"
)

func newBackstage(store *state.State, journals string, admit func(ctx context.Context, session string) error) *backstage.Reader {
	return backstage.New(sessionstore.Backstage{Store: store, Journals: journals}, func(ctx context.Context, session string) (bool, error) {
		return readable(ctx, session, admit)
	})
}

func readable(ctx context.Context, session string, admit func(ctx context.Context, session string) error) (bool, error) {
	if admit == nil {
		return false, nil
	}
	err := admit(ctx, session)
	if err == nil {
		return true, nil
	}
	if roleRefusals().Contains(err) {
		return false, nil
	}
	return false, err
}
