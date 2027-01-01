package host

import (
	"context"
	"log/slog"
	"path/filepath"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/operatorpost"
	"github.com/Herrscherd/herrscher/core/internal/session/audience"
	"github.com/Herrscherd/herrscher/core/internal/session/delivery"
	"github.com/Herrscherd/herrscher/core/internal/session/live"
	"github.com/Herrscherd/herrscher/internal/atomicfile"
)

func operatorLedgerIn(dir string) *operatorpost.Ledger {
	path := filepath.Join(dir, connectors.OperatorPostsFile)
	return operatorpost.NewLedger(operatorpost.Needs{Path: path, Aside: path + connectors.CorruptSuffix, Write: atomicfile.Write, Log: slog.Default()})
}

func gatewaysAmong(sets []Deps) []gateway.Gateway {
	gateways := make([]gateway.Gateway, 0, len(sets))
	for _, set := range sets {
		if set.Gateway != nil {
			gateways = append(gateways, set.Gateway)
		}
	}
	return gateways
}

func currentGateways(sets func() []Deps) func() []gateway.Gateway {
	return func() []gateway.Gateway { return gatewaysAmong(sets()) }
}

func postsForOperator(session *live.Session) bool {
	for _, room := range operatorRooms(session) {
		if _, private := gateway.OperatorPosterOf(room.Gateway); private {
			return true
		}
	}
	return false
}

func operatorRooms(session *live.Session) []operatorpost.Room {
	var rooms []operatorpost.Room
	for _, room := range session.Audience.Rooms(audience.Stream) {
		if room.Gateway != nil {
			rooms = append(rooms, operatorpost.Room{Gateway: room.Gateway, Conversation: session.Audience.Conversation(room)})
		}
	}
	return rooms
}

func (t *sessionTable) operatorAudience(session *live.Session, lang i18n.Language) operatorpost.Audience {
	return operatorpost.Audience{Rooms: operatorRooms(session), Lang: lang, Quiet: t.quiet, Log: obs.Stderr(false).With(keySession, session.Name)}
}

func (t *sessionTable) postToOperator(ctx context.Context, session string, notice contracts.Notice, wait operatorpost.Wait, ledger *operatorpost.Ledger) (func(context.Context) bool, bool, error) {
	driver := t.Lookup(session)
	if driver == nil {
		return func(context.Context) bool { return true }, false, nil
	}
	return ledger.SendPrivately(ctx, t.operatorAudience(driver, driver.Tongue.Language()), notice, wait)
}

func (t *sessionTable) tellGatewaysRecorded(ctx context.Context, session string, notice contracts.Notice, wait operatorpost.Wait, ledger *operatorpost.Ledger) func(context.Context) {
	forgetNothing := func(context.Context) {}
	driver := t.Lookup(session)
	if driver == nil {
		return forgetNothing
	}
	if wait.Code == 0 {
		driver.Delivery.Tell(ctx, notice)
		return forgetNothing
	}
	forget, err := ledger.SendRecorded(ctx, t.operatorAudience(driver, driver.Tongue.Spoken()), notice, wait, delivery.NoticeWait)
	if err != nil {
		slog.Warn("the notice for the gateways was not recorded: its ledger refused the reservation", "err", err)
		driver.Delivery.Tell(ctx, notice)
		return forgetNothing
	}
	return forget
}

func (t *sessionTable) withdrawLeftPosts(ctx context.Context, sets []Deps) {
	if _, err := t.ledger.WithdrawLeft(ctx, operatorpost.Restart{Gateways: gatewaysAmong(sets), Quiet: t.quiet, Cut: gatewayCutOf(t.store)}); err != nil {
		slog.Warn("the posts for the operator left by the previous run stay in their conversations", "err", err)
	}
}
