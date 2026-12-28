package host

import (
	"context"
	"errors"
	"log/slog"
	"slices"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/session/mention"
	"github.com/Herrscherd/herrscher/core/internal/session/sessioncmd"
	"github.com/Herrscherd/herrscher/core/localized"
)

type mentionRoute struct {
	child string
	args  []string
}

func (h *hub) mentionRouteOf(ctx context.Context, args []string) (mentionRoute, bool, error) {
	path, input, ok := h.reg.Index().Resolve(args)
	if !ok || !slices.Equal(path, []string{nsSession, verbSend}) || h.reg.Index().Rejects(args) {
		return mentionRoute{}, false, nil
	}
	route, routed, err := h.routeMention(ctx, input.Get(paramName), input.Get("text"), input.Get("attachments") != "")
	if err != nil || !routed {
		return mentionRoute{}, false, err
	}
	return mentionRoute{child: route.Child, args: sessioncmd.RedirectSend(args, route.Child, route.Text)}, true, nil
}

func (h *hub) routeMention(ctx context.Context, parent, text string, attached bool) (mention.Route, bool, error) {
	principal := authz.PrincipalFrom(ctx)
	if principal.Session != "" || principal.ID == "" || principal.OnlyClaimed() || h.st == nil {
		return mention.Route{}, false, nil
	}
	route, routed, err := mention.New(h.childrenOf, mentionAccess{hub: h}).Route(ctx, parent, text, attached)
	return route, routed, h.mentionRefused(ctx, parent, err)
}

func (h *hub) mentionRefused(ctx context.Context, parent string, err error) error {
	_, ambiguous := errors.AsType[*mention.AmbiguousError](err)
	_, empty := errors.AsType[*mention.EmptyError](err)
	if !ambiguous && !empty {
		return err
	}
	return LocalizeError(h.messages, clitext.CallerLanguage(ctx, h.languages.session(parent)), err)
}

func (h *hub) childrenOf(parent string) []mention.Child {
	var children []mention.Child
	sessions := h.st.SnapshotSessions()
	for index := range sessions {
		if session := &sessions[index]; session.Parent == parent && !session.Archived {
			children = append(children, mention.Child{Name: session.Name, Agent: session.Agent})
		}
	}
	return children
}

type mentionAccess struct {
	hub *hub
}

func (a mentionAccess) Writes(ctx context.Context, child, text string) error {
	_, err := a.hub.authorize(ctx, sessioncmd.SendArgs(child, text))
	return err
}

func (a mentionAccess) Lists(ctx context.Context) bool {
	_, err := a.hub.authorize(ctx, []string{nsSession, verbList})
	return err == nil
}

func (a mentionAccess) Refused(ctx context.Context, child string, cause error) error {
	return a.hub.accessRefused(ctx, child, cause)
}

func (t *sessionTable) relayFrom(parent string) mentionRelay {
	return func(ctx context.Context, inbound contracts.Inbound) (string, bool, error) {
		kind := inbound.Conversation.Gateway
		if t.routes == nil || kind == "" || inbound.AuthorID == "" {
			return "", false, nil
		}
		ctx = authz.WithPrincipal(ctx, authz.Principal{ID: kind + ":" + inbound.AuthorID})
		route, routed, err := t.routes(ctx, parent, inbound.Text, len(inbound.Attachments) > 0)
		if err != nil || !routed {
			return "", false, err
		}
		inbound.Text = route.Text
		return route.Child, true, t.Submit(context.WithoutCancel(ctx), route.Child, inbound)
	}
}

func (t *sessionTable) mentionOf(ctx context.Context, parent, text string, attached bool) (mention.Route, bool, error) {
	if t.routes == nil {
		return mention.Route{}, false, nil
	}
	return t.routes(ctx, parent, text, attached)
}

func (h *hub) mentionAck(ctx context.Context, child string) contracts.Result {
	text, err := h.messages.Text(clitext.CallerLanguage(ctx, h.languages.operator), clitext.MentionRouted, localized.Params{clitext.ParamName: child})
	if err != nil {
		slog.Warn("mention acknowledgement not rendered, the message was sent", "child", child, "err", err)
		return contracts.Result{}
	}
	return contracts.RenderedResult(text)
}
