// Package homenotice tells a notice in the conversation of a session, whether the session runs or not.
package homenotice

import (
	"context"
	"errors"
	"log/slog"
	"sync"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/internal/noticeroute"
	"github.com/Herrscherd/herrscher/core/internal/session/delivery"
	"github.com/Herrscherd/herrscher/core/internal/session/home"
)

// Needs is everything a Teller is built from. Announce says a notice to whoever follows the session outside its gateways. Holds says whether a notice is kept off the gateways for now, and may be nil.
type Needs struct {
	Gateways []plugin.GatewaySet
	Announce func(session string, notice contracts.Notice)
	Holds    func(notice contracts.Notice) bool
	Enabled  func(kind string) bool
	Routes   func() noticeroute.Policy
	Log      *slog.Logger
}

// Teller tells notices in the conversations of sessions.
type Teller struct {
	needs      Needs
	delivering sync.WaitGroup
}

// New returns the teller built from needs.
func New(needs Needs) *Teller {
	return &Teller{needs: needs}
}

// Wait returns once every notice handed to a gateway was shown or given up.
func (t *Teller) Wait() {
	t.delivering.Wait()
}

// Notify announces the notice of session, then shows it on the gateway that serves its conversation, without waiting for the gateway.
func (t *Teller) Notify(ctx context.Context, session string, under home.Ref, gateways []string, channelID string, lang i18n.Language, notice contracts.Notice) {
	t.needs.Announce(session, notice)
	if t.held(notice) || len(t.needs.Gateways) == 0 {
		return
	}
	serving, ok := servingSession(t.needs.Gateways, under, gateways)
	if !ok {
		t.needs.Log.Warn("session notice dropped, no gateway for the home", "code", notice.Code)
		return
	}
	sink, ok := serving.Gateway.(gateway.NoticeSink)
	if !ok {
		t.needs.Log.Warn("session notice dropped, gateway has no notice sink", "code", notice.Code)
		return
	}
	conversation := contracts.Conversation{Gateway: serving.Gateway.Manifest().Kind, ID: channelID}
	if !t.admits(notice, conversation.Gateway) {
		t.needs.Log.Debug("session notice not sent, its event is cut for this gateway", "code", notice.Code, "gateway", conversation.Gateway)
		return
	}
	t.delivering.Go(func() { t.deliver(ctx, sink, conversation, lang, notice) })
}

func (t *Teller) admits(notice contracts.Notice, surface string) bool {
	if t.needs.Enabled != nil && !t.needs.Enabled(surface) {
		return false
	}
	return t.needs.Routes == nil || t.needs.Routes().Admits(notice, surface)
}

func (t *Teller) held(notice contracts.Notice) bool {
	return t.needs.Holds != nil && t.needs.Holds(notice)
}

func (t *Teller) deliver(ctx context.Context, sink gateway.NoticeSink, conversation contracts.Conversation, lang i18n.Language, notice contracts.Notice) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), delivery.NoticeWait)
	defer cancel()
	if _, err := sink.Notify(ctx, conversation, lang, notice); err != nil && !errors.Is(err, gateway.ErrNoticeFallbackPosted) {
		t.needs.Log.Warn("session notice not rendered by the gateway", "code", notice.Code, "err", err)
	}
}

func servingSession(running []plugin.GatewaySet, under home.Ref, gateways []string) (plugin.GatewaySet, bool) {
	if len(gateways) != 1 {
		return home.ServedBy(running, under)
	}
	for index := range running {
		if chatGateway := running[index].Gateway; chatGateway != nil && chatGateway.Manifest().Kind == gateways[0] {
			return running[index], true
		}
	}
	return plugin.GatewaySet{}, false
}
