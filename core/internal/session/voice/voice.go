// Package voice is how a session speaks to its followers: it signs each event, shows it in the
// conversations that follow the session, sends the files of a reply and keeps the words of the host for
// after the quiet hours.
package voice

import (
	"context"
	"log/slog"
	"math"
	"sync/atomic"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher/core/internal/noticeroute"
	"github.com/Herrscherd/herrscher/core/internal/session/audience"
	"github.com/Herrscherd/herrscher/core/internal/session/delivery"
	"github.com/Herrscherd/herrscher/core/internal/session/outfiles"
)

const keySession = "session"

// Quiet is the quiet hours of the operator.
type Quiet interface {
	Active() bool
	HoldsEvent(event contracts.Event) bool
}

// Needs is what the voice of a session asks of its host. Senders holds, by gateway kind, the gateways that
// take files. Publish gets every event once, whoever follows the session.
type Needs struct {
	Session   string
	Audience  *audience.Audience
	Delivery  *delivery.Delivery
	Quiet     Quiet
	Signature *Signature
	Tongue    *Tongue
	Files     *outfiles.Box
	Senders   map[string]gateway.FileSender
	Publish   func(event contracts.Event)
	Log       *slog.Logger
}

// Voice is the way a session speaks. It is safe for concurrent use.
type Voice struct {
	needs     Needs
	notices   outfiles.Notices
	elsewhere atomic.Bool
	origin    atomic.Pointer[noticeroute.Origin]
}

// New returns the voice of a session.
func New(needs Needs) *Voice {
	return &Voice{needs: needs, notices: outfiles.Notices{Text: needs.Tongue.Text}}
}

// Answer makes what follows the answer to a message that came from origin. The conversations of the
// session show nothing of it when origin does not follow the session.
func (v *Voice) Answer(origin contracts.Conversation) {
	elsewhere := origin.Gateway != "" && !v.needs.Audience.Follows(origin.Gateway)
	v.elsewhere.Store(elsewhere)
	if elsewhere {
		v.origin.Store(nil)
		return
	}
	v.origin.Store(&noticeroute.Origin{Surface: origin.Gateway, Known: true})
}

// Unanswered makes what follows an answer to no message: nothing of it is known to come from a surface.
func (v *Voice) Unanswered() {
	v.elsewhere.Store(false)
	v.origin.Store(nil)
}

// Origin returns the surface the message being answered came from.
func (v *Voice) Origin() noticeroute.Origin {
	if origin := v.origin.Load(); origin != nil {
		return *origin
	}
	return noticeroute.Origin{}
}

// Elsewhere says whether the message being answered came from outside of the session's conversations.
func (v *Voice) Elsewhere() bool {
	return v.elsewhere.Load()
}

// Publish signs event and publishes it. No conversation shows it.
func (v *Voice) Publish(event contracts.Event) {
	v.needs.Publish(v.needs.Signature.Stamp(event))
}

// Show publishes event and shows it in the conversations of the session.
func (v *Voice) Show(ctx context.Context, event contracts.Event) {
	v.speak(ctx, event, contracts.TurnFilesEvent{}, v.needs.Quiet.HoldsEvent)
}

// ShowNotice shows notice as Show does an event.
func (v *Voice) ShowNotice(ctx context.Context, notice contracts.Notice) {
	v.Show(ctx, contracts.Event{Body: contracts.StatusNoticeEvent{Notice: notice}})
}

// Say shows an event in the words of the host: the conversations get it after the quiet hours.
func (v *Voice) Say(ctx context.Context, event contracts.Event) {
	v.speak(ctx, event, contracts.TurnFilesEvent{}, func(event contracts.Event) bool {
		return v.needs.Quiet.HoldsEvent(event) || v.needs.Quiet.Active()
	})
}

// Notify gives notice to the gateways of the session that show notices, and fallback to the others.
func (v *Voice) Notify(ctx context.Context, notice contracts.Notice, fallback func() contracts.Event) {
	v.needs.Delivery.Notify(ctx, notice, fallback)
}

// NotifyFromAgent gives the gateways the notice whose code event carries, and publishes event.
func (v *Voice) NotifyFromAgent(ctx context.Context, event contracts.Event) {
	backend, isNotice := event.Body.(contracts.BackendNoticeEvent)
	if !isNotice || backend.Code < 0 || backend.Code > math.MaxUint16 {
		v.needs.Log.Warn("backend notice dropped, its body is not a notice of a valid code", keySession, v.needs.Session)
		return
	}
	v.Notify(ctx, contracts.Notice{Code: contracts.Code(backend.Code)}, nil)
	v.Publish(event)
}

func (v *Voice) speak(ctx context.Context, event contracts.Event, files contracts.TurnFilesEvent, held func(contracts.Event) bool) contracts.Event {
	if v.Elsewhere() {
		shown := outfiles.Under(event, v.notices.Elsewhere(files))
		v.Publish(shown)
		return shown
	}
	shown := outfiles.Under(event, v.notices.Missing(files, v.carriesFiles()))
	v.Publish(shown)
	for _, room := range v.needs.Audience.Rooms(audience.ClassOf(event)) {
		v.speakIn(ctx, room, event, files, held(event))
	}
	return shown
}

func (v *Voice) speakIn(ctx context.Context, room audience.Room, event contracts.Event, files contracts.TurnFilesEvent, held bool) {
	if !v.needs.Delivery.Admits(room, event) {
		return
	}
	sender, canSend := v.needs.Senders[room.Kind()]
	reply := v.inRoom(event, files, canSend)
	if held {
		v.needs.Delivery.Hold(ctx, room, reply)
	} else {
		v.needs.Delivery.Emit(ctx, room, reply)
	}
	if canSend {
		v.sendFiles(ctx, room, sender, files.Files)
	}
}
