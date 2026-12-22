package host

import (
	"context"
	"slices"
	"strings"
	"unicode"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/localized"
)

const (
	mentionMark = "@"
	textFlag    = "--text"
	nameFlag    = "--" + paramName
	sessionsKey = "Sessions"
)

type mentionRoute struct {
	child string
	args  []string
}

func (h *hub) mentionRouteOf(ctx context.Context, args []string) (mentionRoute, bool, error) {
	principal := principalOf(ctx)
	if principal.Session != "" || strings.HasPrefix(principal.ID, unverifiedPrefix) || h.st == nil {
		return mentionRoute{}, false, nil
	}
	path, input, ok := h.reg.Index().Resolve(args)
	if !ok || !slices.Equal(path, []string{nsSession, "send"}) {
		return mentionRoute{}, false, nil
	}
	handle, rest, ok := splitMention(input.Get("text"))
	if !ok {
		return mentionRoute{}, false, nil
	}
	matches := mentionMatches(h.st.SnapshotSessions(), input.Get(paramName), handle)
	if len(matches) > 1 {
		return mentionRoute{}, false, wrapHost(h.messages, nil, msgMentionAmbiguous, mentionParams(handle, quotedNames(matches)))
	}
	if len(matches) == 0 {
		return mentionRoute{}, false, nil
	}
	routed, ok := withSendTarget(args, matches[0], rest)
	if !ok {
		return mentionRoute{}, false, nil
	}
	return mentionRoute{child: matches[0], args: routed}, true, nil
}

func (h *hub) mentionAck(child string) (contracts.Result, error) {
	text, err := h.messages.Text(h.textLanguage()(), catalogKey(msgMentionRouted), mentionParams(child, ""))
	if err != nil {
		return contracts.Result{}, err
	}
	return contracts.RenderedResult(text), nil
}

func splitMention(text string) (string, string, bool) {
	body, marked := strings.CutPrefix(strings.TrimLeftFunc(text, unicode.IsSpace), mentionMark)
	if !marked {
		return "", "", false
	}
	end := strings.IndexFunc(body, unicode.IsSpace)
	if end <= 0 {
		return "", "", false
	}
	rest := strings.TrimSpace(body[end:])
	if rest == "" {
		return "", "", false
	}
	return body[:end], rest, true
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
