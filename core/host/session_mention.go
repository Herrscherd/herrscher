package host

import (
	"context"
	"log/slog"
	"slices"
	"strings"
	"unicode"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/localized"
)

const (
	mentionMark        = "@"
	mentionPunctuation = ",:."
	textFlag           = "--text"
	nameFlag           = "--" + paramName
	sessionsKey        = "Sessions"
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
	child, rest, routed, err := h.routeMention(ctx, input.Get(paramName), input.Get("text"), input.Get("attachments") != "")
	if err != nil || !routed {
		return mentionRoute{}, false, err
	}
	return mentionRoute{child: child, args: withSendTarget(args, child, rest)}, true, nil
}

func (h *hub) routeMention(ctx context.Context, parent, text string, attached bool) (string, string, bool, error) {
	principal := authz.PrincipalFrom(ctx)
	if principal.Session != "" || principal.ID == "" || principal.OnlyClaimed() || h.st == nil {
		return "", "", false, nil
	}
	sessions := h.st.SnapshotSessions()
	for _, candidate := range mentionCandidates(text) {
		if children := mentionMatches(sessions, parent, candidate.handle); len(children) > 0 {
			return h.routeMentionTo(ctx, candidate, children, attached)
		}
	}
	return "", "", false, nil
}

func (h *hub) routeMentionTo(ctx context.Context, candidate mentionCandidate, children []string, attached bool) (string, string, bool, error) {
	permitted, denied := h.splitWritable(ctx, children, candidate.rest)
	switch {
	case len(permitted) > 1:
		return "", "", false, h.messages.CausedFailure(i18n.English, nil, clitext.MentionAmbiguous, mentionParams(candidate.handle, quotedNames(permitted)))
	case len(permitted) == 1:
		if candidate.rest == "" && !attached {
			return "", "", false, h.messages.CausedFailure(i18n.English, nil, clitext.MentionEmpty, localized.Params{clitext.ParamName: candidate.handle})
		}
		return permitted[0], candidate.rest, true, nil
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
	ctx = authz.WithPrincipal(ctx, authz.Principal{ID: kind + ":" + inbound.AuthorID})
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

func (t *sessionTable) mentionOf(ctx context.Context, parent, text string, attached bool) (string, string, bool, error) {
	if t.routes == nil {
		return "", text, false, nil
	}
	return t.routes(ctx, parent, text, attached)
}

func (d *sessionDriver) ackMention(ctx context.Context, child string) {
	d.fanOutHost(ctx, contracts.Event{T: eventwire.EventStatus, Text: d.hostText(clitext.MentionRouted, mentionParams(child, ""))})
}

func (d *sessionDriver) mentionStatus(err error) contracts.Event {
	text := localizeHostError(d.messages, d.cliMessages, d.textLanguage()(), err).Error()
	return contracts.Event{T: eventwire.EventStatus, Text: text}
}

func sendArgs(session, text string) []string {
	return []string{nsSession, verbSend, inlineFlag(nameFlag, session), inlineFlag(textFlag, text)}
}

func (h *hub) mentionAck(ctx context.Context, child string) contracts.Result {
	text, err := h.messages.Text(clitext.CallerLanguage(ctx, h.textLanguage()), clitext.MentionRouted, mentionParams(child, ""))
	if err != nil {
		slog.Warn("mention acknowledgement not rendered, the message was sent", "child", child, "err", err)
		return contracts.Result{}
	}
	return contracts.RenderedResult(text)
}

type mentionCandidate struct {
	handle string
	rest   string
}

func mentionCandidates(text string) []mentionCandidate {
	body, marked := strings.CutPrefix(strings.TrimLeftFunc(text, unicode.IsSpace), mentionMark)
	if !marked {
		return nil
	}
	end := strings.IndexFunc(body, unicode.IsSpace)
	if end < 0 {
		end = len(body)
	}
	word, tail := body[:end], body[end:]
	candidates := []mentionCandidate{{handle: word, rest: strings.TrimSpace(tail)}}
	if cut := strings.IndexAny(word, mentionPunctuation); cut > 0 {
		candidates = append(candidates, mentionCandidate{handle: word[:cut], rest: strings.TrimSpace(word[cut+1:] + tail)})
	}
	return slices.DeleteFunc(candidates, func(candidate mentionCandidate) bool { return candidate.handle == "" })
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

func withSendTarget(args []string, child, text string) []string {
	kept := withoutFlag(withoutFlag(args, nameFlag), textFlag)
	return append(kept, inlineFlag(nameFlag, child), inlineFlag(textFlag, text))
}

func withoutFlag(args []string, flag string) []string {
	kept := make([]string, 0, len(args)+1)
	for idx := 0; idx < len(args); idx++ {
		switch {
		case args[idx] == flag:
			if idx+1 < len(args) && !strings.HasPrefix(args[idx+1], "--") {
				idx++
			}
		case !strings.HasPrefix(args[idx], flag+"="):
			kept = append(kept, args[idx])
		}
	}
	return kept
}

func inlineFlag(flag, value string) string {
	return flag + "=" + value
}

func mentionParams(name, sessions string) localized.Params {
	return localized.Params{clitext.ParamName: name, sessionsKey: sessions}
}
