package host

import (
	"context"
	"errors"
	"log/slog"
	"slices"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/errortext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/session/mention"
	"github.com/Herrscherd/herrscher/core/internal/session/sessioncmd"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/localized"
)

type mentionRoute struct {
	child string
	args  []string
}

type mentionDesk struct {
	hostVoice

	store *state.State
	reg   *cli.Registry
	door  *frontDoor
}

func (d *mentionDesk) routeOf(ctx context.Context, args []string) (mentionRoute, bool, error) {
	path, input, ok := d.reg.Index().Resolve(args)
	if !ok || !slices.Equal(path, []string{nsSession, verbSend}) || d.reg.Index().Rejects(args) {
		return mentionRoute{}, false, nil
	}
	route, routed, err := d.route(ctx, input.Get(paramName), input.Get("text"), input.Get("attachments") != "")
	if err != nil || !routed {
		return mentionRoute{}, false, err
	}
	return mentionRoute{child: route.Child, args: sessioncmd.RedirectSend(args, route.Child, route.Text)}, true, nil
}

func (d *mentionDesk) route(ctx context.Context, parent, text string, attached bool) (mention.Route, bool, error) {
	principal := authz.PrincipalFrom(ctx)
	if principal.Session != "" || principal.ID == "" || principal.OnlyClaimed() || d.store == nil {
		return mention.Route{}, false, nil
	}
	route, routed, err := mention.New(d.childrenOf, mentionAccess{door: d.door}).Route(ctx, parent, text, attached)
	return route, routed, d.refused(ctx, parent, err)
}

func (d *mentionDesk) refused(ctx context.Context, parent string, err error) error {
	_, ambiguous := errors.AsType[*mention.AmbiguousError](err)
	_, empty := errors.AsType[*mention.EmptyError](err)
	if !ambiguous && !empty {
		return err
	}
	return errortext.Localize(d.messages, clitext.CallerLanguage(ctx, d.languages.session(parent)), err)
}

func (d *mentionDesk) childrenOf(parent string) []mention.Child {
	var children []mention.Child
	sessions := d.store.SnapshotSessions()
	for index := range sessions {
		if session := &sessions[index]; session.Parent == parent && !session.Archived {
			children = append(children, mention.Child{Name: session.Name, Agent: session.Agent})
		}
	}
	return children
}

type mentionAccess struct {
	door *frontDoor
}

func (a mentionAccess) Writes(ctx context.Context, child, text string) error {
	_, err := a.door.authorize(ctx, sessioncmd.SendArgs(child, text))
	return err
}

func (a mentionAccess) Lists(ctx context.Context) bool {
	_, err := a.door.authorize(ctx, []string{nsSession, verbList})
	return err == nil
}

func (a mentionAccess) Refused(ctx context.Context, child string, cause error) error {
	return a.door.accessRefused(ctx, child, cause)
}

type botPermit func(ctx context.Context, session, gatewayKind string) error

func (t *sessionTable) relayFrom(parent string, routed mention.Resolver, permit botPermit) mentionRelay {
	return func(ctx context.Context, inbound gateway.Inbound) (string, bool, error) {
		kind := inbound.Conversation.Gateway
		if routed == nil || kind == "" || inbound.AuthorID == "" {
			return "", false, nil
		}
		ctx = authz.WithPrincipal(ctx, authz.Principal{ID: kind + ":" + inbound.AuthorID})
		if err := permit(ctx, parent, kind); err != nil {
			return "", false, err
		}
		route, mentioned, err := routed(ctx, parent, inbound.Text, len(inbound.Attachments) > 0)
		if err != nil || !mentioned {
			return "", false, err
		}
		err = permit(ctx, route.Child, kind)
		if err != nil {
			return "", false, err
		}
		inbound.Text = route.Text
		return route.Child, true, t.Submit(context.WithoutCancel(ctx), route.Child, inbound)
	}
}

func (d *mentionDesk) ack(ctx context.Context, child string) contracts.Result {
	text, err := d.messages.Text(clitext.CallerLanguage(ctx, d.languages.operator), clitext.MentionRouted, localized.Params{clitext.ParamName: child})
	if err != nil {
		slog.Warn("mention acknowledgement not rendered, the message was sent", "child", child, "err", err)
		return contracts.Result{}
	}
	return contracts.RenderedResult(text)
}
