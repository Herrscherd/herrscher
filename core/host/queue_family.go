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
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const (
	nsQueue        = "queue"
	paramQueueID   = "id"
	paramQueueText = "text"
)

const queueResource = contracts.Resource(nsSession)

type queueFamily struct {
	store       *state.State
	sessions    *sessionTable
	cliMessages *clitext.Messages
	lang        languageSource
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
	return mountNative(reg, node)
}

func (f queueFamily) node() (contracts.FamilyNode, error) {
	var failures []error
	name := func(text string) contracts.Name { return cli.TreeName(text, &failures) }
	node := contracts.Family(
		name(nsQueue), contracts.RoleMember,
		contracts.Leaf(name("list"), contracts.EffectRead, f.listRun).Role(contracts.RoleViewer).
			Param(paramName, clitext.CmdParamSessionName, true).SessionParam(paramName),
		contracts.Leaf(name("drop"), contracts.EffectWrite, f.dropRun).Access(queueResource).
			Param(paramName, clitext.CmdParamSessionName, true).
			Param(paramQueueID, clitext.CmdParamQueueID, true).SessionParam(paramName),
		contracts.Leaf(name("edit"), contracts.EffectWrite, f.editRun).Access(queueResource).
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
	kept := d.unclaimedParked()
	entries := d.queue.snapshot()
	views := make([]queueView, 0, len(kept)+len(entries))
	for index := range kept {
		views = append(views, keptView(kept[index]))
	}
	for index := range entries {
		views = append(views, queuedView(entries[index]))
	}
	return views
}

func keptView(item queued) queueView {
	return queueView{
		ID:          item.parkID,
		Author:      item.ev.Who,
		Origin:      item.ev.Origin,
		Preview:     clip(item.ev.Text),
		Attachments: len(item.ev.Attachments),
		Kept:        true,
	}
}

func queuedView(entry pendingInput) queueView {
	return queueView{
		ID:          entry.id,
		Author:      entry.item.ev.Who,
		Origin:      entry.item.ev.Origin,
		Since:       entry.since.UTC().Format(time.RFC3339),
		Preview:     clip(entry.item.ev.Text),
		Attachments: len(entry.item.ev.Attachments),
		Kept:        entry.item.parkID != "",
	}
}

func (l queueListing) MarshalJSON() ([]byte, error) {
	return json.Marshal(l.views)
}

func (l queueListing) RenderText(cliMessages *clitext.Messages, lang i18n.Language) (string, error) {
	if len(l.views) == 0 {
		return replyText(cliMessages, lang).Text(clitext.QueueListEmpty, clitext.Params{clitext.ParamName: l.name}), nil
	}
	rows := make([]string, 0, len(l.views))
	translator := replyText(cliMessages, lang)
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
		return contracts.Result{}, f.refusal(errQueueNotWaiting, messageID)
	}
	if err := driver.dropMessage(ctx, messageID); err != nil {
		return contracts.Result{}, f.refusal(err, messageID)
	}
	return cli.Data(replyText(f.cliMessages, f.lang()).Text(clitext.QueueDropped, clitext.Params{clitext.ParamID: messageID, clitext.ParamName: name}), nil)
}

func (f queueFamily) editRun(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	name := SessionSlug(input.Get(paramName))
	messageID := input.Get(paramQueueID)
	if _, ok := f.store.FindSession(name); !ok {
		return contracts.Result{}, &NotFoundError{Kind: kindSession, Name: name}
	}
	driver := f.sessions.lookup(name)
	if driver == nil {
		return contracts.Result{}, f.refusal(errQueueNotWaiting, messageID)
	}
	text := input.Get(paramQueueText)
	child, rest, routed, err := f.sessions.mentionOf(ctx, name, text, driver.queue.carriesAttachments(messageID))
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
	return cli.Data(replyText(f.cliMessages, f.lang()).Text(clitext.QueueEdited, clitext.Params{clitext.ParamID: messageID, clitext.ParamName: name}), nil)
}

func (f queueFamily) moveToChild(ctx context.Context, driver *sessionDriver, messageID, child, rest string) error {
	target := f.sessions.lookup(child)
	if target == nil {
		return errQueueNotWaiting
	}
	entry, idx, err := driver.queue.withdraw(messageID)
	if err != nil {
		return err
	}
	if err := driver.forgetParked(entry.item.parkID); err != nil {
		driver.queue.restore(idx, entry)
		return err
	}
	entry.item = entry.item.unparked()
	moved := entry.item
	moved.ev.Text = rest
	if err := target.enqueueAttempt(moved); err != nil {
		driver.queue.restore(idx, entry)
		return err
	}
	driver.queue.announceMoved(messageID)
	moved.read.settle()
	driver.ackMention(ctx, child)
	return nil
}

func (f queueFamily) refusal(err error, messageID string) error {
	lang := f.lang()
	switch {
	case errors.Is(err, errQueueGuaranteedDrop):
		return localizedHostError{text: renderText(f.cliMessages, lang, clitext.HostFaultQueueGuaranteedDrop, nil), cause: err}
	case errors.Is(err, errQueueKeptNotSaved):
		return localizedHostError{text: renderText(f.cliMessages, lang, clitext.HostFaultQueueKeptNotSaved, nil), cause: err}
	case errors.Is(err, errQueueNotWaiting):
		return localizedHostError{text: renderText(f.cliMessages, lang, clitext.HostFaultQueueNotWaiting, clitext.Params{clitext.ParamID: messageID}), cause: err}
	}
	return err
}
