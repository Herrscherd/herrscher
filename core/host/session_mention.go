package host

import (
	"context"
	"log/slog"
	"slices"
	"strings"
	"unicode"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/localized"
)

const (
	mentionMark = "@"
	textFlag    = "--text"
	nameFlag    = "--" + paramName
	sendVerb    = "send"
	sessionsKey = "Sessions"
)

type mentionRoute struct {
	child string
	args  []string
}

func (h *hub) mentionRouteOf(ctx context.Context, args []string) (mentionRoute, bool, error) {
	path, input, ok := h.reg.Index().Resolve(args)
	if !ok || !slices.Equal(path, []string{nsSession, sendVerb}) {
		return mentionRoute{}, false, nil
	}
	child, rest, routed, err := h.routeMention(ctx, input.Get(paramName), input.Get("text"), input.Get("attachments") != "")
	if err != nil || !routed {
		return mentionRoute{}, false, err
	}
	routedArgs, ok := withSendTarget(args, child, rest)
	if !ok {
		return mentionRoute{}, false, nil
	}
	return mentionRoute{child: child, args: routedArgs}, true, nil
}

func (h *hub) routeMention(ctx context.Context, parent, text string, attached bool) (string, string, bool, error) {
	principal := principalOf(ctx)
	if principal.Session != "" || principal.ID == "" || strings.HasPrefix(principal.ID, unverifiedPrefix) || h.st == nil {
		return "", "", false, nil
	}
	handle, rest, ok := splitMention(text)
	if !ok {
		return "", "", false, nil
	}
	permitted, denied := h.splitWritable(ctx, mentionMatches(h.st.SnapshotSessions(), parent, handle), rest)
	switch {
	case len(permitted) > 1:
		return "", "", false, wrapHost(h.messages, nil, msgMentionAmbiguous, mentionParams(handle, quotedNames(permitted)))
	case len(permitted) == 1:
		if rest == "" && !attached {
			return "", "", false, wrapHost(h.messages, nil, msgMentionEmpty, localized.Params{nameParam: handle})
		}
		return permitted[0], rest, true, nil
	case len(denied) > 0 && h.sessionListVisible(ctx):
		return "", "", false, h.accessRefused(ctx, denied[0].child, denied[0].err)
	}
	return "", "", false, nil
}

type writeDenial struct {
	child string
	err   error
}

func (h *hub) splitWritable(ctx context.Context, children []string, text string) ([]string, []writeDenial) {
	var permitted []string
	var denied []writeDenial
	for _, child := range children {
		if _, err := h.authorize(ctx, sendArgs(child, text)); err != nil {
			denied = append(denied, writeDenial{child: child, err: err})
			continue
		}
		permitted = append(permitted, child)
	}
	return permitted, denied
}

func (h *hub) sessionListVisible(ctx context.Context) bool {
	_, err := h.authorize(ctx, []string{nsSession, "list"})
	return err == nil
}

type mentionResolver func(ctx context.Context, parent, text string, attached bool) (string, string, bool, error)

func (t *sessionTable) sendRouted(ctx context.Context, parent, child string, inbound contracts.Inbound) error {
	if err := t.Submit(context.WithoutCancel(ctx), child, inbound); err != nil {
		return err
	}
	if driver := t.lookup(parent); driver != nil {
		driver.ackMention(ctx, child)
	}
	return nil
}

func (d *sessionDriver) relayMention(ctx context.Context, kind string, inbound contracts.Inbound) bool {
	if d.sessions == nil || d.sessions.routes == nil || kind == "" || inbound.AuthorID == "" {
		return false
	}
	ctx = withIdentityPrincipal(ctx, authz.Principal{ID: kind + ":" + inbound.AuthorID})
	child, rest, routed, err := d.sessions.routes(ctx, d.name, inbound.Text, len(inbound.Attachments) > 0)
	if err != nil {
		d.fanOutHost(ctx, d.mentionStatus(err))
		return true
	}
	if !routed {
		return false
	}
	inbound.Text = rest
	if err := d.sessions.sendRouted(ctx, d.name, child, inbound); err != nil {
		d.fanOutHost(ctx, d.mentionStatus(err))
	}
	return true
}

func (t *sessionTable) mentionOf(ctx context.Context, parent, text string) (string, string, bool, error) {
	if t.routes == nil {
		return "", text, false, nil
	}
	return t.routes(ctx, parent, text, false)
}

func (d *sessionDriver) ackMention(ctx context.Context, child string) {
	d.fanOutHost(ctx, contracts.Event{T: eventwire.EventStatus, Text: d.hostText(msgMentionRouted, mentionParams(child, ""))})
}

func (d *sessionDriver) mentionStatus(err error) contracts.Event {
	text := localizeHostError(d.messages, d.cliMessages, d.textLanguage()(), err).Error()
	return contracts.Event{T: eventwire.EventStatus, Text: text}
}

func sendArgs(session, text string) []string {
	return []string{nsSession, sendVerb, nameFlag, session, textFlag, text}
}

func (h *hub) mentionAck(ctx context.Context, child string) contracts.Result {
	text, err := h.messages.Text(clitext.CallerLanguage(ctx, h.textLanguage()), catalogKey(msgMentionRouted), mentionParams(child, ""))
	if err != nil {
		slog.Warn("mention acknowledgement not rendered, the message was sent", "child", child, "err", err)
		return contracts.Result{}
	}
	return contracts.RenderedResult(text)
}

func splitMention(text string) (string, string, bool) {
	body, marked := strings.CutPrefix(strings.TrimLeftFunc(text, unicode.IsSpace), mentionMark)
	if !marked {
		return "", "", false
	}
	end := strings.IndexFunc(body, unicode.IsSpace)
	if end < 0 {
		end = len(body)
	}
	handle := strings.TrimSuffix(strings.TrimSuffix(body[:end], ":"), ",")
	if handle == "" {
		return "", "", false
	}
	return handle, strings.TrimSpace(body[end:]), true
}

func mentionMatches(sessions []state.Session, parent, handle string) []string {
	var names []string
	for idx := range sessions {
		child := sessions[idx]
		if child.Parent != parent || child.Archived {
			continue
		}
		if child.Name == handle || child.Agent == handle {
			names = append(names, child.Name)
		}
	}
	return names
}

func quotedNames(names []string) string {
	quoted := make([]string, len(names))
	for idx, name := range names {
		quoted[idx] = `"` + name + `"`
	}
	return strings.Join(quoted, ", ")
}

func withSendTarget(args []string, child, text string) ([]string, bool) {
	routed, named := setFlagValue(slices.Clone(args), nameFlag, child)
	routed, texted := setFlagValue(routed, textFlag, text)
	return routed, named && texted
}

func setFlagValue(args []string, flag, value string) ([]string, bool) {
	for idx, arg := range args {
		if arg == flag && idx+1 < len(args) {
			args[idx+1] = value
			return args, true
		}
		if strings.HasPrefix(arg, flag+"=") {
			args[idx] = flag + "=" + value
			return args, true
		}
	}
	return args, false
}

func mentionParams(name, sessions string) localized.Params {
	return localized.Params{nameParam: name, sessionsKey: sessions}
}
