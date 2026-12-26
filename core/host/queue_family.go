package host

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
	"github.com/Herrscherd/herrscher/core/internal/session/turnqueue"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const (
	nsQueue        = "queue"
	paramQueueID   = "id"
	paramQueueText = "text"
)

type queueFamily struct {
	store    *state.State
	sessions *sessionTable
	messages *clitext.Messages
	lang     languageSource
}

type queueView struct {
	ID          string `json:"id"`
	Author      string `json:"author"`
	Origin      string `json:"origin"`
	Since       string `json:"since"`
	Preview     string `json:"preview"`
	Attachments int    `json:"attachments"`
	Kept        bool   `json:"kept"`
}

func queueStateKey(view queueView) clitext.Key {
	if view.Kept {
		return clitext.QueueStateKept
	}
	return clitext.QueueStateWaiting
}

func mountQueueFamily(reg *cli.Registry, family queueFamily) error {
	node, err := family.node()
	if err != nil {
		return err
	}
	return reg.MountNative(node)
}

func (f queueFamily) node() (contracts.FamilyNode, error) {
	var failures []error
	name := func(text string) contracts.Name { return cli.TreeName(text, &failures) }
	node := contracts.Family(
		name(nsQueue), contracts.RoleMember,
		contracts.Leaf(name("list"), contracts.EffectRead, f.listRun).Role(contracts.RoleViewer).
			Param(paramName, clitext.CmdParamSessionName, true).SessionParam(paramName),
		contracts.Leaf(name("drop"), contracts.EffectWrite, f.dropRun).Access(authz.SessionResource).
			Param(paramName, clitext.CmdParamSessionName, true).
			Param(paramQueueID, clitext.CmdParamQueueID, true).SessionParam(paramName),
		contracts.Leaf(name("edit"), contracts.EffectWrite, f.editRun).Access(authz.SessionResource).
			Param(paramName, clitext.CmdParamSessionName, true).
			Param(paramQueueID, clitext.CmdParamQueueID, true).
			Param(paramQueueText, clitext.CmdParamQueueText, true).SessionParam(paramName),
	).Sessions(contracts.SessionNever).Stewards(contracts.SessionNever)
	if len(failures) > 0 {
		return contracts.FamilyNode{}, errors.Join(failures...)
	}
	return node, nil
}

func (f queueFamily) listRun(_ context.Context, input contracts.Input) (contracts.Result, error) {
	name := SessionSlug(input.Get(paramName))
	if _, ok := f.store.FindSession(name); !ok {
		return contracts.Result{}, &NotFoundError{Kind: kindSession, Name: name}
	}
	var views []queueView
	if driver := f.sessions.Lookup(name); driver != nil {
		views = queueViews(driver.Backlog.Waiting())
	}
	return contracts.DataResult(queueListing{name: name, views: views}), nil
}

type queueListing struct {
	name  string
	views []queueView
}

func queueViews(waiting []backlog.Message) []queueView {
	views := make([]queueView, 0, len(waiting))
	for index := range waiting {
		views = append(views, queueViewOf(&waiting[index]))
	}
	return views
}

func queueViewOf(message *backlog.Message) queueView {
	view := queueView{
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

func (l queueListing) MarshalJSON() ([]byte, error) {
	return json.Marshal(l.views)
}

func (l queueListing) RenderText(messages *clitext.Messages, lang i18n.Language) (string, error) {
	if len(l.views) == 0 {
		return messages.For(lang).Text(clitext.QueueListEmpty, clitext.Params{clitext.ParamName: l.name}), nil
	}
	rows := make([]string, 0, len(l.views))
	translator := messages.For(lang)
	for _, view := range l.views {
		rows = append(rows, translator.Text(clitext.QueueListRow, clitext.Params{
			clitext.ParamID:           view.ID,
			clitext.ParamState:        translator.Text(queueStateKey(view), nil),
			clitext.ParamQueueAuthor:  view.Author,
			clitext.ParamOrigin:       view.Origin,
			clitext.ParamWhen:         view.Since,
			clitext.ParamQueuePreview: view.Preview,
			clitext.ParamQueueAttach:  view.Attachments,
		}))
	}
	return strings.Join(rows, "\n"), nil
}

func (f queueFamily) dropRun(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	name := SessionSlug(input.Get(paramName))
	messageID := input.Get(paramQueueID)
	if _, ok := f.store.FindSession(name); !ok {
		return contracts.Result{}, &NotFoundError{Kind: kindSession, Name: name}
	}
	driver := f.sessions.Lookup(name)
	if driver == nil {
		return contracts.Result{}, f.refusal(turnqueue.ErrNotWaiting, messageID)
	}
	if err := driver.Backlog.Drop(ctx, messageID); err != nil {
		return contracts.Result{}, f.refusal(err, messageID)
	}
	return cli.Data(f.messages.For(f.lang()).Text(clitext.QueueDropped, clitext.Params{clitext.ParamID: messageID, clitext.ParamName: name}), nil)
}

func (f queueFamily) editRun(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	name := SessionSlug(input.Get(paramName))
	messageID := input.Get(paramQueueID)
	if _, ok := f.store.FindSession(name); !ok {
		return contracts.Result{}, &NotFoundError{Kind: kindSession, Name: name}
	}
	driver := f.sessions.Lookup(name)
	if driver == nil {
		return contracts.Result{}, f.refusal(turnqueue.ErrNotWaiting, messageID)
	}
	text := input.Get(paramQueueText)
	child, rest, routed, err := f.sessions.mentionOf(ctx, name, text, driver.Backlog.CarriesAttachments(messageID))
	if err != nil {
		return contracts.Result{}, err
	}
	if routed {
		if err := f.moveToChild(ctx, driver, messageID, child, rest); err != nil {
			return contracts.Result{}, f.refusal(err, messageID)
		}
	} else if err := driver.Backlog.Edit(messageID, text); err != nil {
		return contracts.Result{}, f.refusal(err, messageID)
	}
	return cli.Data(f.messages.For(f.lang()).Text(clitext.QueueEdited, clitext.Params{clitext.ParamID: messageID, clitext.ParamName: name}), nil)
}

func (f queueFamily) moveToChild(ctx context.Context, driver *live.Session, messageID, child, rest string) error {
	target := f.sessions.Lookup(child)
	if target == nil {
		return turnqueue.ErrNotWaiting
	}
	if err := driver.Backlog.HandOver(messageID, target.Backlog, rest); err != nil {
		return err
	}
	driver.Relayed(ctx, child)
	return nil
}

func (f queueFamily) refusal(err error, messageID string) error {
	lang := f.lang()
	switch {
	case errors.Is(err, turnqueue.ErrGuaranteed):
		return cli.Phrase(f.messages.Line(lang, clitext.HostFaultQueueGuaranteedDrop, nil), err)
	case errors.Is(err, backlog.ErrNotSaved):
		return cli.Phrase(f.messages.Line(lang, clitext.HostFaultQueueKeptNotSaved, nil), err)
	case errors.Is(err, turnqueue.ErrNotWaiting):
		return cli.Phrase(f.messages.Line(lang, clitext.HostFaultQueueNotWaiting, clitext.Params{clitext.ParamID: messageID}), err)
	}
	return err
}
