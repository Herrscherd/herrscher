package operatorpost

import (
	"context"
	"errors"
	"log/slog"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/internal/deadline"
	"github.com/Herrscherd/herrscher/core/internal/quiet"
)

// Room is a conversation of a gateway.
type Room struct {
	Gateway      gateway.Gateway
	Conversation contracts.Conversation
}

// Audience is the rooms a post goes to, and how to speak in them.
type Audience struct {
	Rooms []Room
	Lang  i18n.Language
	Quiet quiet.Gate
	Log   *slog.Logger
}

type privateRoom struct {
	poster gateway.OperatorPoster
	conv   contracts.Conversation
}

func (a Audience) privateRooms() []privateRoom {
	var rooms []privateRoom
	for _, room := range a.Rooms {
		if poster, private := gateway.OperatorPosterOf(room.Gateway); private {
			rooms = append(rooms, privateRoom{poster: poster, conv: room.Conversation})
		}
	}
	return rooms
}

// SendPrivately posts a notice to the operator alone in every room that can, and returns how to withdraw it and whether it landed somewhere.
func (l *Ledger) SendPrivately(ctx context.Context, audience Audience, notice contracts.Notice, wait Wait) (func(context.Context) bool, bool, error) {
	rooms := audience.privateRooms()
	conversations := make([]contracts.Conversation, 0, len(rooms))
	for _, room := range rooms {
		conversations = append(conversations, room.conv)
	}
	reserved, err := l.reserve(pendingIn(conversations, wait))
	if err != nil {
		audience.Log.Warn("the link for the operator was not posted: its ledger refused the reservation", "err", err)
		return func(context.Context) bool { return true }, false, nil
	}
	posts, landed, held := audience.postPrivately(ctx, rooms, notice, wait)
	var unrecorded, unconfirmed error
	if err := l.settle(reserved, posts); err != nil {
		audience.Log.Warn("the ledger of the posts for the operator was not updated", "err", err)
		if len(posts) > 0 {
			unrecorded = ErrLinkUnrecorded
		}
	}
	if !landed && len(posts) > 0 {
		unconfirmed = ErrLinkUnconfirmed
	}
	remaining := posts
	withdraw := func(withdrawCtx context.Context) bool {
		remaining = l.withdraw(withdrawCtx, audience.Log, remaining)
		return len(remaining) == 0
	}
	return withdraw, landed, errors.Join(unrecorded, unconfirmed, held)
}

func pendingIn(conversations []contracts.Conversation, wait Wait) []Record {
	pending := make([]Record, 0, len(conversations))
	for _, conv := range conversations {
		pending = append(pending, Record{Gateway: conv.Gateway, Conversation: conv.ID, Abandon: wait})
	}
	return pending
}

func (a Audience) postPrivately(ctx context.Context, rooms []privateRoom, notice contracts.Notice, wait Wait) ([]post, bool, error) {
	if a.Quiet.Holds(notice, false) {
		return nil, false, quiet.ErrHeld
	}
	var posts []post
	landed := false
	for _, room := range rooms {
		posted, err := room.poster.PostNoticeForOperator(ctx, room.conv, a.Lang, notice)
		if err != nil {
			a.Log.Warn("operator post failed", "gateway", room.conv.Gateway, "err", err)
		}
		if posted == "" {
			continue
		}
		posts = append(posts, post{poster: room.poster, conv: room.conv, id: posted, token: newToken(), abandon: wait})
		landed = landed || err == nil
	}
	return posts, landed, nil
}

func (l *Ledger) withdraw(ctx context.Context, log *slog.Logger, posts []post) []post {
	var withdrawn, left []post
	for _, sent := range posts {
		if err := withdrawOnce(ctx, sent.poster, sent.conv, sent.id); err != nil {
			log.Warn("operator post not withdrawn", "gateway", sent.conv.Gateway, "err", err)
			left = append(left, sent)
			continue
		}
		withdrawn = append(withdrawn, sent)
	}
	if err := l.forget(withdrawn); err != nil {
		log.Warn("the ledger of the posts for the operator was not updated", "err", err)
	}
	if err := l.keepVisible(left); err != nil {
		log.Warn("the posts for the operator that stay visible were not recorded", "err", err)
	}
	if err := l.disarm(left); err != nil {
		log.Warn("the abandon of the posts for the operator left by a resumed wait was not cleared", "err", err)
	}
	return left
}

// SendRecorded posts the notice of a wait in every room without waiting for the gateways, each given within to answer, and returns how to forget it once the wait is over; an error says the ledger refused it and nothing was sent.
func (l *Ledger) SendRecorded(ctx context.Context, audience Audience, notice contracts.Notice, wait Wait, within time.Duration) (func(context.Context), error) {
	conversations := make([]contracts.Conversation, 0, len(audience.Rooms))
	for _, room := range audience.Rooms {
		conversations = append(conversations, room.Conversation)
	}
	reserved, err := l.reserve(pendingIn(conversations, wait))
	if err != nil {
		return nil, err
	}
	var posts []post
	recorded := make(chan struct{})
	go func() {
		defer close(recorded)
		postCtx, cancel := context.WithTimeout(ctx, within)
		defer cancel()
		posts = audience.postEverywhere(postCtx, notice, wait)
		if err := l.settle(reserved, posts); err != nil {
			audience.Log.Warn("the ledger of the posts for the gateways was not updated", "err", err)
		}
	}()
	return func(forgetCtx context.Context) {
		deadline.Within(forgetCtx, func() {
			<-recorded
			if err := l.forget(posts); err != nil {
				audience.Log.Warn("the ledger of the posts for the gateways was not cleared", "err", err)
			}
		})
	}, nil
}

func (a Audience) postEverywhere(ctx context.Context, notice contracts.Notice, wait Wait) []post {
	if a.Quiet.Holds(notice, false) {
		return nil
	}
	var posts []post
	for _, room := range a.Rooms {
		sink, ok := gateway.Degrade(room.Gateway).(gateway.NoticeSink)
		if !ok {
			a.Log.Warn("operator notice not posted: the gateway cannot render a notice", "gateway", room.Conversation.Gateway)
			continue
		}
		posted, err := sink.Notify(ctx, room.Conversation, a.Lang, notice)
		if err != nil {
			a.Log.Warn("operator notice not posted", "gateway", room.Conversation.Gateway, "err", err)
			continue
		}
		posts = append(posts, post{conv: room.Conversation, id: posted, token: newToken(), abandon: wait})
	}
	return posts
}
