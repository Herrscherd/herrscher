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

func (d *live.Session) salonListener() *salon.Listener {
	return salon.New(salon.Needs{
		Sources: func() []audience.Source { return d.Audience.Sources() },
		Cursors: salonCursors{driver: d},
		Held:    func(kind, channel string) []string { return d.Backlog.KeptMessages(kind, channel) },
		Take:    d.takeRead,
		Behind:  d.warnEmptyReadCursor,
		After:   time.After,
		Log:     obs.Stderr(false).With("component", "poll", keySession, d.Name),
	})
}

func (d *live.Session) takeRead(ctx context.Context, inbound contracts.Inbound, read *readledger.Entry) error {
	if d.relayMention(ctx, inbound.Conversation.Gateway, inbound) {
		read.Settle()
		return nil
	}
	return d.Engine.Submit(ctx, inbound, exchange.Exchange{}, read)
}

func (d *live.Session) warnEmptyReadCursor(channel string) {
	warnTo(d.messages, d.warnings, d.Tongue.Language(), clitext.WarnSessionReadEmpty, map[string]any{clitext.ParamName: d.Name, clitext.ParamChannel: channel})
}

type readCursors interface {
	ReadCursor(session, kind, channel string) (string, bool)
	SettledReads(session, kind, channel string) []string
	SetReadCursor(session, kind, channel, cursor string, settled ...string) (bool, error)
}

type salonCursors struct {
	driver *live.Session
}

func (c salonCursors) Saved(kind, channel string) (string, bool) {
	if c.driver.cursors == nil {
		return "", false
	}
	return c.driver.cursors.ReadCursor(c.driver.Name, kind, channel)
}

func (c salonCursors) Settled(kind, channel string) []string {
	if c.driver.cursors == nil {
		return nil
	}
	return c.driver.cursors.SettledReads(c.driver.Name, kind, channel)
}

func (c salonCursors) Keep(kind, channel, cursor string, settled []string) {
	driver := c.driver
	if driver.cursors == nil {
		return
	}
	end := driver.persists.Begin()
	defer end()
	if _, err := driver.cursors.SetReadCursor(driver.Name, kind, channel, cursor, settled...); err != nil {
		warnToCaused(driver.messages, driver.warnings, driver.Tongue.Language(), err, clitext.WarnSessionReadCursor, map[string]any{clitext.ParamName: driver.Name})
	}
}
