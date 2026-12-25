package host

import (
	"context"
	"log/slog"
	"path/filepath"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/internal/operatorpost"
	"github.com/Herrscherd/herrscher/core/internal/session/audience"
	"github.com/Herrscherd/herrscher/core/internal/session/delivery"
	"github.com/Herrscherd/herrscher/internal/atomicfile"
)

func operatorLedgerIn(dir string) *operatorpost.Ledger {
	path := filepath.Join(dir, connectors.OperatorPostsFile)
	return operatorpost.NewLedger(operatorpost.Needs{Path: path, Aside: path + connectors.CorruptSuffix, Write: atomicfile.Write, Log: slog.Default()})
}

func gatewaysAmong(sets []Deps) []contracts.Gateway {
	gateways := make([]contracts.Gateway, 0, len(sets))
	for _, set := range sets {
		if set.Gateway != nil {
			gateways = append(gateways, set.Gateway)
		}
	}
	return gateways
}

func currentGateways(sets func() []Deps) func() []contracts.Gateway {
	return func() []contracts.Gateway { return gatewaysAmong(sets()) }
}

func (d *sessionDriver) postsForOperator() bool {
	for _, room := range d.operatorRooms() {
		if _, private := contracts.OperatorPosterOf(room.Gateway); private {
			return true
		}
	}
	return false
}

func (d *sessionDriver) operatorRooms() []operatorpost.Room {
	var rooms []operatorpost.Room
	for _, room := range d.audience.Rooms(audience.Stream) {
		if room.Gateway != nil {
			rooms = append(rooms, operatorpost.Room{Gateway: room.Gateway, Conversation: d.audience.Conversation(room)})
		}
	}
	return rooms
}

func (d *sessionDriver) operatorAudience(lang i18n.Language) operatorpost.Audience {
	return operatorpost.Audience{Rooms: d.operatorRooms(), Lang: lang, Quiet: d.quiet, Log: d.noticeLog.With(keySession, d.name)}
}

func (t *sessionTable) postToOperator(ctx context.Context, session string, notice contracts.Notice, wait operatorpost.Wait, ledger *operatorpost.Ledger) (func(context.Context) bool, bool, error) {
	driver := t.lookup(session)
	if driver == nil {
		return func(context.Context) bool { return true }, false, nil
	}
	return ledger.SendPrivately(ctx, driver.operatorAudience(driver.textLanguage()()), notice, wait)
}

func (t *sessionTable) tellGatewaysRecorded(ctx context.Context, session string, notice contracts.Notice, wait operatorpost.Wait, ledger *operatorpost.Ledger) func(context.Context) {
	forgetNothing := func(context.Context) {}
	driver := t.lookup(session)
	if driver == nil {
		return forgetNothing
	}
	if wait.Code == 0 {
		driver.delivery.Tell(ctx, notice)
		return forgetNothing
	}
	forget, err := ledger.SendRecorded(ctx, driver.operatorAudience(driver.tellLanguage()), notice, wait, delivery.NoticeWait)
	if err != nil {
		slog.Warn("the notice for the gateways was not recorded: its ledger refused the reservation", "err", err)
		driver.delivery.Tell(ctx, notice)
		return forgetNothing
	}
	return forget
}

func (t *sessionTable) withdrawLeftPosts(ctx context.Context, sets []Deps) {
	if _, err := t.ledger.WithdrawLeft(ctx, operatorpost.Restart{Gateways: gatewaysAmong(sets), Quiet: t.quiet}); err != nil {
		slog.Warn("the posts for the operator left by the previous run stay in their conversations", "err", err)
	}
}
