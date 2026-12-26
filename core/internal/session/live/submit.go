package live

import (
	"context"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/session/exchange"
)

// Submit gives the session that runs under name a message written by a person.
func (t *Table) Submit(ctx context.Context, name string, inbound contracts.Inbound) error {
	return t.SubmitFrom(ctx, name, inbound, exchange.Exchange{})
}

// SubmitFrom gives the session that runs under name a message, with the session that sent it when there is one.
func (t *Table) SubmitFrom(ctx context.Context, name string, inbound contracts.Inbound, sent exchange.Exchange) error {
	session := t.Lookup(name)
	if session == nil {
		return &NotRunningError{Name: name}
	}
	return session.Engine.Submit(ctx, inbound, sent, nil)
}

// SendBetween gives target a message that the session from wrote.
func (t *Table) SendBetween(ctx context.Context, target, from, text string) error {
	return t.SubmitFrom(
		ctx, target,
		contracts.Inbound{Author: "session " + from, AuthorID: authz.LocalPersonID, Text: text},
		exchange.Exchange{From: from, Genre: exchange.Message},
	)
}

// SubmitRouted gives child a message written to parent, and tells those who follow parent which session took it.
func (t *Table) SubmitRouted(ctx context.Context, parent, child string, inbound contracts.Inbound) error {
	if err := t.Submit(context.WithoutCancel(ctx), child, inbound); err != nil {
		return err
	}
	if session := t.Lookup(parent); session != nil {
		session.Relayed(ctx, child)
	}
	return nil
}
