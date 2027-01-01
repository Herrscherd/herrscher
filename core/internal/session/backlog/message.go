package backlog

import (
	"context"
	"errors"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/session/turnqueue"
)

// Message is one message that waits, as shown to people. Since is zero for a kept one that is not back in the queue.
type Message struct {
	ID          string
	Author      string
	Origin      string
	Text        string
	Attachments int
	Since       time.Time
	Kept        bool
}

// Waiting lists the messages that wait: the kept ones first, then the queue in its order.
func (b *Backlog) Waiting() []Message {
	kept := b.kept.Waiting()
	entries := b.queue.Messages()
	messages := make([]Message, 0, len(kept)+len(entries))
	for index := range kept {
		messages = append(messages, messageOf(kept[index].ID, keptItem(&kept[index]), time.Time{}))
	}
	for index := range entries {
		messages = append(messages, messageOf(entries[index].ID, entries[index].Item, entries[index].Since))
	}
	return messages
}

func messageOf(identifier string, item Item, since time.Time) Message {
	input := item.input()
	return Message{
		ID:          identifier,
		Author:      input.Who,
		Origin:      input.Origin,
		Text:        input.Text,
		Attachments: len(input.Attachments),
		Since:       since,
		Kept:        item.kept(),
	}
}

// KeptMessages lists the messages of a conversation that are kept, so that a salon does not read them twice.
func (b *Backlog) KeptMessages(gateway, conversation string) []string {
	return b.kept.Messages(gateway, conversation)
}

// CarriesAttachments reports whether a queued message has attachments.
func (b *Backlog) CarriesAttachments(messageID string) bool {
	item, err := b.queue.Message(messageID)
	return err == nil && len(item.input().Attachments) > 0
}

// Drop withdraws a message that waits.
func (b *Backlog) Drop(ctx context.Context, messageID string) error {
	withdrawn, err := b.queue.Withdraw(messageID)
	if err == nil {
		return b.dropWithdrawn(ctx, withdrawn)
	}
	if !errors.Is(err, turnqueue.ErrNotWaiting) {
		return err
	}
	return b.dropKept(ctx, messageID)
}

func (b *Backlog) dropWithdrawn(ctx context.Context, withdrawn *turnqueue.Withdrawn[Item]) error {
	item, err := b.releaseWithdrawn(withdrawn)
	if err != nil {
		return err
	}
	item.Read.Settle()
	withdrawn.Confirm()
	if item.kept() {
		b.abandon(ctx, item)
	}
	return nil
}

func (b *Backlog) releaseWithdrawn(withdrawn *turnqueue.Withdrawn[Item]) (Item, error) {
	item := withdrawn.Item()
	if err := b.kept.Forget(item.keptID); err != nil {
		b.logStillStored(err)
		withdrawn.Restore(item)
		return Item{}, ErrNotSaved
	}
	return item, nil
}

func (b *Backlog) dropKept(ctx context.Context, messageID string) error {
	turn, found, err := b.kept.Drop(messageID)
	if err != nil {
		b.logStillStored(err)
		return ErrNotSaved
	}
	if !found {
		return turnqueue.ErrNotWaiting
	}
	b.abandon(ctx, keptItem(&turn))
	return nil
}

// Edit changes the text of a queued message.
func (b *Backlog) Edit(messageID, text string) error {
	item, err := b.queue.Message(messageID)
	if err != nil {
		return err
	}
	if item.kept() {
		if err := b.editKept(item.keptID, item, text); err != nil {
			return err
		}
	}
	return b.queue.Edit(messageID, func(item *Item) { *item = item.withText(text) })
}

func (b *Backlog) editKept(keptID string, item Item, text string) error {
	item = item.withText(text)
	edited, err := b.kept.Edit(keptID, item.Event)
	if err != nil || !edited {
		b.log.Error("a kept turn cannot be edited in the store", "err", err)
		return ErrNotSaved
	}
	return nil
}

// HandOver moves a queued message to the backlog of another session, with a new text. The message stays here when the
// other backlog refuses it.
func (b *Backlog) HandOver(messageID string, target *Backlog, text string) error {
	withdrawn, err := b.queue.Withdraw(messageID)
	if err != nil {
		return err
	}
	item, err := b.releaseWithdrawn(withdrawn)
	if err != nil {
		return err
	}
	item = item.released()
	moved := item.withText(text)
	if err := target.Offer(moved); err != nil {
		withdrawn.Restore(item)
		return err
	}
	withdrawn.Confirm()
	item.Read.Settle()
	return nil
}
