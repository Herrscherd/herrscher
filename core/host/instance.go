package host

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/instance"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/warnsink"
)

type instanceStore struct{ state *state.State }

func (s instanceStore) Recorded() instance.Record {
	return instance.Record{ID: s.state.InstanceID, Path: s.state.Path(), InUse: len(s.state.SnapshotSessions()) > 0}
}

func (s instanceStore) Keep(id string) error { return s.state.SetInstanceID(id) }

func (s instanceStore) Adopt(id string) { s.state.AdoptInstanceID(id) }

func instanceKeeper(messages *clitext.Messages, log *slog.Logger, options Options, hostState *state.State) *instance.Keeper {
	return instance.NewKeeper(instanceStore{hostState}, func(id string) {
		text := messages.Line(options.operatorLanguage(), clitext.InstanceGenerated, clitext.Params{clitext.ParamValue: id})
		log.Info("instance id", "key", clitext.InstanceGenerated, "change", text)
		obs.LogWriteFailure(fmt.Fprintln(warnsink.Writer(options.Warnings), text))
	})
}

func operatorInstanceID(messages *clitext.Messages, options Options, hostState *state.State) (string, error) {
	keeper := instanceKeeper(messages, obs.Stderr(false), options, hostState)
	if options.OwnsState {
		return keeper.Register(options.Instance)
	}
	return keeper.Borrow(options.Instance)
}

func serveInstanceID(ctx context.Context, messages *clitext.Messages, log *slog.Logger, options Options, hostState *state.State) (string, func(), error) {
	return instanceKeeper(messages, log, options, hostState).Claim(options.Instance, func(id string) (func(), error) {
		return claimInstance(ctx, messages, options.Runtime, id)
	})
}
