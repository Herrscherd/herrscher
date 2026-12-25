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
	"github.com/Herrscherd/herrscher/core/internal/session/parkedturns"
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
	if driver := f.sessions.lookup(name); driver != nil {
		views = driver.queueViews()
	}
	return contracts.DataResult(queueListing{name: name, views: views}), nil
}

type queueListing struct {
	name  string
	views []queueView
}

func (d *sessionDriver) queueViews() []queueView {
	kept := d.parked.Waiting()
	entries := d.queue.Messages()
	views := make([]queueView, 0, len(kept)+len(entries))
	for index := range kept {
		views = append(views, keptView(&kept[index]))
	}
	for index := range entries {
		views = append(views, queuedView(entries[index]))
	}
	return views
}

func keptView(turn *parkedturns.Turn) queueView {
	return queueView{
		ID:          turn.ID,
		Author:      turn.Event.Who,
		Origin:      turn.Event.Origin,
		Preview:     clitext.Excerpt(turn.Event.Text),
		Attachments: len(turn.Event.Attachments),
		Kept:        true,
	}
}

func queuedView(entry turnqueue.Entry[queued]) queueView {
	return queueView{
		ID:          entry.ID,
		Author:      entry.Item.ev.Who,
		Origin:      entry.Item.ev.Origin,
		Since:       entry.Since.UTC().Format(time.RFC3339),
		Preview:     clitext.Excerpt(entry.Item.ev.Text),
		Attachments: len(entry.Item.ev.Attachments),
		Kept:        entry.Item.parkID != "",
	}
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
	driver := f.sessions.lookup(name)
	if driver == nil {
		return contracts.Result{}, f.refusal(turnqueue.ErrNotWaiting, messageID)
	}
	if err := driver.dropMessage(ctx, messageID); err != nil {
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
	driver := f.sessions.lookup(name)
	if driver == nil {
		return contracts.Result{}, f.refusal(turnqueue.ErrNotWaiting, messageID)
	}
	text := input.Get(paramQueueText)
	child, rest, routed, err := f.sessions.mentionOf(ctx, name, text, driver.carriesAttachments(messageID))
	if err != nil {
		return contracts.Result{}, err
	}
	if routed {
		if err := f.moveToChild(ctx, driver, messageID, child, rest); err != nil {
			return contracts.Result{}, f.refusal(err, messageID)
		}
	} else if err := driver.editQueued(messageID, text); err != nil {
		return contracts.Result{}, f.refusal(err, messageID)
	}
	return cli.Data(f.messages.For(f.lang()).Text(clitext.QueueEdited, clitext.Params{clitext.ParamID: messageID, clitext.ParamName: name}), nil)
}

func (f queueFamily) moveToChild(ctx context.Context, driver *sessionDriver, messageID, child, rest string) error {
	target := f.sessions.lookup(child)
	if target == nil {
		return turnqueue.ErrNotWaiting
	}
	withdrawn, err := driver.queue.Withdraw(messageID)
	if err != nil {
		return err
	}
	item := withdrawn.Item()
	if err := driver.parked.Forget(item.parkID); err != nil {
		withdrawn.Restore(item)
		return err
	}
	item = item.unparked()
	moved := item
	moved.ev.Text = rest
	if err := target.enqueueAttempt(moved); err != nil {
		withdrawn.Restore(item)
		return err
	}
	withdrawn.Confirm()
	moved.read.Settle()
	driver.ackMention(ctx, child)
	return nil
}

func (f queueFamily) refusal(err error, messageID string) error {
	lang := f.lang()
	switch {
	case errors.Is(err, turnqueue.ErrGuaranteed):
		return cli.Phrase(f.messages.Line(lang, clitext.HostFaultQueueGuaranteedDrop, nil), err)
	case errors.Is(err, errQueueKeptNotSaved):
		return cli.Phrase(f.messages.Line(lang, clitext.HostFaultQueueKeptNotSaved, nil), err)
	case errors.Is(err, turnqueue.ErrNotWaiting):
		return cli.Phrase(f.messages.Line(lang, clitext.HostFaultQueueNotWaiting, clitext.Params{clitext.ParamID: messageID}), err)
	}
	return err
}

func (d *sessionDriver) carriesAttachments(messageID string) bool {
	item, err := d.queue.Message(messageID)
	return err == nil && len(item.ev.Attachments) > 0
}
