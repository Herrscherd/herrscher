package live

import (
	"context"
	"errors"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/session/exchange"
	"github.com/Herrscherd/herrscher/core/internal/session/readledger"
	"github.com/Herrscherd/herrscher/core/internal/session/salon"
)

// Cursors keeps where each session stopped reading its salons.
type Cursors interface {
	ReadCursor(session, kind, channel string) (string, bool)
	SettledReads(session, kind, channel string) []string
	SetReadCursor(session, kind, channel, cursor string, settled ...string) (bool, error)
}

func (s *Session) listener() *salon.Listener {
	return salon.New(salon.Needs{
		Sources: s.Audience.Sources,
		Cursors: ownCursors{session: s},
		Held:    func(kind, channel string) []string { return s.Backlog.KeptMessages(kind, channel) },
		Take:    s.take,
		Behind: func(channel string) {
			s.warn(nil, clitext.WarnSessionReadEmpty, clitext.Params{clitext.ParamName: s.Name, clitext.ParamChannel: channel})
		},
		After: s.needs.After,
		Log:   s.needs.Log.With("component", "poll", "session", s.Name),
	})
}

func (s *Session) take(ctx context.Context, inbound gateway.Inbound, read *readledger.Entry) error {
	if s.relay(ctx, inbound) {
		read.Settle()
		return nil
	}
	return s.Engine.Submit(ctx, inbound, exchange.Exchange{}, read)
}

func (s *Session) relay(ctx context.Context, inbound gateway.Inbound) bool {
	if s.needs.Relay == nil {
		return false
	}
	child, relayed, err := s.needs.Relay(ctx, inbound)
	switch {
	case errors.Is(err, gateway.ErrStaySilent):
		return true
	case err != nil:
		s.Voice.Say(ctx, contracts.Event{Body: contracts.StatusTextEvent{Text: s.needs.ErrorText(s.Tongue.Language(), err)}})
		return true
	case relayed:
		s.Relayed(ctx, child)
	}
	return relayed
}

// Relayed tells whoever follows the session that child took the message they sent.
func (s *Session) Relayed(ctx context.Context, child string) {
	s.Voice.Say(ctx, contracts.Event{Body: contracts.StatusTextEvent{Text: s.Tongue.Text(clitext.MentionRouted, clitext.Params{clitext.ParamName: child})}})
}

func (s *Session) warn(cause error, key clitext.Key, params clitext.Params) {
	s.needs.Warn(s.Tongue.Language(), cause, key, params)
}

type ownCursors struct {
	session *Session
}

func (c ownCursors) Saved(kind, channel string) (string, bool) {
	if c.session.needs.Cursors == nil {
		return "", false
	}
	return c.session.needs.Cursors.ReadCursor(c.session.Name, kind, channel)
}

func (c ownCursors) Settled(kind, channel string) []string {
	if c.session.needs.Cursors == nil {
		return nil
	}
	return c.session.needs.Cursors.SettledReads(c.session.Name, kind, channel)
}

func (c ownCursors) Keep(kind, channel, cursor string, settled []string) {
	if c.session.needs.Cursors == nil {
		return
	}
	if _, err := c.session.needs.Cursors.SetReadCursor(c.session.Name, kind, channel, cursor, settled...); err != nil {
		c.session.warn(err, clitext.WarnSessionReadCursor, clitext.Params{clitext.ParamName: c.session.Name})
	}
}
