package host

import (
	"context"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/session/audience"
	"github.com/Herrscherd/herrscher/core/internal/session/exchange"
	"github.com/Herrscherd/herrscher/core/internal/session/readledger"
	"github.com/Herrscherd/herrscher/core/internal/session/salon"
)

func (d *sessionDriver) salonListener() *salon.Listener {
	return salon.New(salon.Needs{
		Sources: func() []audience.Source { return d.audience.Sources() },
		Cursors: salonCursors{driver: d},
		Held:    func(kind, channel string) []string { return d.backlog.KeptMessages(kind, channel) },
		Take:    d.takeRead,
		Behind:  d.warnEmptyReadCursor,
		After:   time.After,
		Log:     obs.Stderr(false).With("component", "poll", keySession, d.name),
	})
}

func (d *sessionDriver) takeRead(ctx context.Context, inbound contracts.Inbound, read *readledger.Entry) error {
	if d.relayMention(ctx, inbound.Conversation.Gateway, inbound) {
		read.Settle()
		return nil
	}
	return d.engine.Submit(ctx, inbound, exchange.Exchange{}, read)
}

func (d *sessionDriver) warnEmptyReadCursor(channel string) {
	warnTo(d.messages, d.warnings, d.tongue.Language(), clitext.WarnSessionReadEmpty, map[string]any{clitext.ParamName: d.name, clitext.ParamChannel: channel})
}

type readCursors interface {
	ReadCursor(session, kind, channel string) (string, bool)
	SettledReads(session, kind, channel string) []string
	SetReadCursor(session, kind, channel, cursor string, settled ...string) (bool, error)
}

type salonCursors struct {
	driver *sessionDriver
}

func (c salonCursors) Saved(kind, channel string) (string, bool) {
	if c.driver.cursors == nil {
		return "", false
	}
	return c.driver.cursors.ReadCursor(c.driver.name, kind, channel)
}

func (c salonCursors) Settled(kind, channel string) []string {
	if c.driver.cursors == nil {
		return nil
	}
	return c.driver.cursors.SettledReads(c.driver.name, kind, channel)
}

func (c salonCursors) Keep(kind, channel, cursor string, settled []string) {
	driver := c.driver
	if driver.cursors == nil {
		return
	}
	end := driver.persists.Begin()
	defer end()
	if _, err := driver.cursors.SetReadCursor(driver.name, kind, channel, cursor, settled...); err != nil {
		warnToCaused(driver.messages, driver.warnings, driver.tongue.Language(), err, clitext.WarnSessionReadCursor, map[string]any{clitext.ParamName: driver.name})
	}
}
