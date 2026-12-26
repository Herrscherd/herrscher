// Package queuecmd holds the commands that list, drop and edit the messages that wait for a session.
package queuecmd

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/session/backlog"
	"github.com/Herrscherd/herrscher/core/internal/session/live"
	"github.com/Herrscherd/herrscher/core/internal/session/mention"
	"github.com/Herrscherd/herrscher/core/internal/session/roster"
	"github.com/Herrscherd/herrscher/core/internal/session/turnqueue"
	"github.com/Herrscherd/herrscher/core/internal/slug"
)

const (
	familyName = "queue"
	paramName  = "name"
	paramID    = "id"
	paramText  = "text"
)

// Needs is what the commands of the queue ask of the daemon.
type Needs struct {
	Messages *clitext.Messages
	Language func() i18n.Language
	Recorded func(name string) bool
	Live     *live.Table
	Mentions mention.Resolver
}

type waitingMessage struct {
	ID          string `json:"id"`
	Author      string `json:"author"`
	Origin      string `json:"origin"`
	Since       string `json:"since"`
	Preview     string `json:"preview"`
	Attachments int    `json:"attachments"`
	Kept        bool   `json:"kept"`
}

func stateKey(message waitingMessage) clitext.Key {
	if message.Kept {
		return clitext.QueueStateKept
	}
	return clitext.QueueStateWaiting
}

// Family returns the commands that read and change the messages a session has not read yet.
func Family(needs Needs) (contracts.FamilyNode, error) {
	var failures []error
	name := func(text string) contracts.Name { return cli.TreeName(text, &failures) }
	node := contracts.Family(
		name(familyName), contracts.RoleMember,
		contracts.Leaf(name("list"), contracts.EffectRead, needs.list).Role(contracts.RoleViewer).
			Param(paramName, clitext.CmdParamSessionName, true).SessionParam(paramName),
		contracts.Leaf(name("drop"), contracts.EffectWrite, needs.drop).Access(authz.SessionResource).
			Param(paramName, clitext.CmdParamSessionName, true).
			Param(paramID, clitext.CmdParamQueueID, true).SessionParam(paramName),
		contracts.Leaf(name("edit"), contracts.EffectWrite, needs.edit).Access(authz.SessionResource).
			Param(paramName, clitext.CmdParamSessionName, true).
			Param(paramID, clitext.CmdParamQueueID, true).
			Param(paramText, clitext.CmdParamQueueText, true).SessionParam(paramName),
	).Sessions(contracts.SessionNever).Stewards(contracts.SessionNever)
	if len(failures) > 0 {
		return contracts.FamilyNode{}, errors.Join(failures...)
	}
	return node, nil
}

func (needs Needs) recorded(input contracts.Input) (string, error) {
	name := slug.Of(input.Get(paramName))
	if !needs.Recorded(name) {
		return "", &roster.NotFoundError{Name: name}
	}
	return name, nil
}

func (needs Needs) list(_ context.Context, input contracts.Input) (contracts.Result, error) {
	name, err := needs.recorded(input)
	if err != nil {
		return contracts.Result{}, err
	}
	var views []waitingMessage
	if session := needs.Live.Lookup(name); session != nil {
		views = viewsOf(session.Backlog.Waiting())
	}
	return contracts.DataResult(listing{name: name, views: views}), nil
}

type listing struct {
	name  string
	views []waitingMessage
}

func viewsOf(waiting []backlog.Message) []waitingMessage {
	views := make([]waitingMessage, 0, len(waiting))
	for index := range waiting {
		views = append(views, viewOf(&waiting[index]))
	}
	return views
}

func viewOf(message *backlog.Message) waitingMessage {
	view := waitingMessage{
		ID:          message.ID,
		Author:      message.Author,
		Origin:      message.Origin,
		Preview:     clitext.Excerpt(message.Text),
		Attachments: message.Attachments,
		Kept:        message.Kept,
	}
	if !message.Since.IsZero() {
		view.Since = message.Since.UTC().Format(time.RFC3339)
	}
	return view
}

func (l listing) MarshalJSON() ([]byte, error) {
	return json.Marshal(l.views)
}

func (l listing) RenderText(messages *clitext.Messages, lang i18n.Language) (string, error) {
	if len(l.views) == 0 {
		return messages.For(lang).Text(clitext.QueueListEmpty, clitext.Params{clitext.ParamName: l.name}), nil
	}
	rows := make([]string, 0, len(l.views))
	translator := messages.For(lang)
	for _, view := range l.views {
		rows = append(rows, translator.Text(clitext.QueueListRow, clitext.Params{
			clitext.ParamID:           view.ID,
			clitext.ParamState:        translator.Text(stateKey(view), nil),
			clitext.ParamQueueAuthor:  view.Author,
			clitext.ParamOrigin:       view.Origin,
			clitext.ParamWhen:         view.Since,
			clitext.ParamQueuePreview: view.Preview,
			clitext.ParamQueueAttach:  view.Attachments,
		}))
	}
	return strings.Join(rows, "\n"), nil
}

func (needs Needs) drop(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	name, err := needs.recorded(input)
	if err != nil {
		return contracts.Result{}, err
	}
	messageID := input.Get(paramID)
	session := needs.Live.Lookup(name)
	if session == nil {
		return contracts.Result{}, needs.refusal(turnqueue.ErrNotWaiting, messageID)
	}
	if err := session.Backlog.Drop(ctx, messageID); err != nil {
		return contracts.Result{}, needs.refusal(err, messageID)
	}
	return cli.Data(needs.Messages.For(needs.Language()).Text(clitext.QueueDropped, clitext.Params{clitext.ParamID: messageID, clitext.ParamName: name}), nil)
}

func (needs Needs) edit(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	name, err := needs.recorded(input)
	if err != nil {
		return contracts.Result{}, err
	}
	messageID := input.Get(paramID)
	session := needs.Live.Lookup(name)
	if session == nil {
		return contracts.Result{}, needs.refusal(turnqueue.ErrNotWaiting, messageID)
	}
	text := input.Get(paramText)
	route, routed, err := needs.Mentions(ctx, name, text, session.Backlog.CarriesAttachments(messageID))
	if err != nil {
		return contracts.Result{}, err
	}
	if routed {
		if err := needs.moveToChild(ctx, session, messageID, route); err != nil {
			return contracts.Result{}, needs.refusal(err, messageID)
		}
	} else if err := session.Backlog.Edit(messageID, text); err != nil {
		return contracts.Result{}, needs.refusal(err, messageID)
	}
	return cli.Data(needs.Messages.For(needs.Language()).Text(clitext.QueueEdited, clitext.Params{clitext.ParamID: messageID, clitext.ParamName: name}), nil)
}

func (needs Needs) moveToChild(ctx context.Context, session *live.Session, messageID string, route mention.Route) error {
	target := needs.Live.Lookup(route.Child)
	if target == nil {
		return turnqueue.ErrNotWaiting
	}
	if err := session.Backlog.HandOver(messageID, target.Backlog, route.Text); err != nil {
		return err
	}
	session.Relayed(ctx, route.Child)
	return nil
}

func (needs Needs) refusal(err error, messageID string) error {
	lang := needs.Language()
	switch {
	case errors.Is(err, turnqueue.ErrGuaranteed):
		return cli.Phrase(needs.Messages.Line(lang, clitext.HostFaultQueueGuaranteedDrop, nil), err)
	case errors.Is(err, backlog.ErrNotSaved):
		return cli.Phrase(needs.Messages.Line(lang, clitext.HostFaultQueueKeptNotSaved, nil), err)
	case errors.Is(err, turnqueue.ErrNotWaiting):
		return cli.Phrase(needs.Messages.Line(lang, clitext.HostFaultQueueNotWaiting, clitext.Params{clitext.ParamID: messageID}), err)
	}
	return err
}
