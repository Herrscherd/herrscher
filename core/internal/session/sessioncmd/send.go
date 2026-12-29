package sessioncmd

import (
	"context"
	"encoding/json"
	"net/url"
	"path/filepath"
	"strings"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/session/exchange"
	"github.com/Herrscherd/herrscher/core/internal/session/home"
	"github.com/Herrscherd/herrscher/core/localized"
)

const (
	familySession    = "session"
	verbSend         = "send"
	paramText        = "text"
	paramAuthor      = "author"
	paramAttachments = "attachments"
	paramOrigin      = "origin"
	ownAuthor        = "you"
	flagMark         = "--"
	flagValueMark    = "="
)

var (
	// ErrOriginForged refuses an origin that anyone but the operator gives to a message.
	ErrOriginForged = localized.NewSentinel(clitext.HostFaultSessionOriginForged, "only the operator names the gateway a message comes from: a session or a device sends it without origin")
	// ErrOriginUnknown refuses an origin that is neither the terminal nor a gateway that runs.
	ErrOriginUnknown = localized.NewSentinel(clitext.HostFaultSessionOriginUnknown, "the origin of a message is terminal or the kind of a gateway this daemon runs")
)

// SendNeeds is what the command that writes to a session asks of the daemon.
type SendNeeds struct {
	Messages    *clitext.Messages
	Limit       time.Duration
	RunsGateway func(kind string) bool
	Submit      func(ctx context.Context, name string, inbound gateway.Inbound, sent exchange.Exchange) error
}

// Send returns the command that gives a session a message.
func Send(name func(verb string) command.Name, needs SendNeeds) command.LeafNode {
	return command.Leaf(name(verbSend), contracts.EffectSend, func(ctx context.Context, input command.Input) (contracts.Result, error) {
		return contracts.Result{}, needs.send(ctx, input)
	}).Bound(needs.Limit).Sessions(command.SessionAll).Access(authz.SessionResource).SessionParam(paramName).
		Param(paramName, clitext.CmdParamSessionName, true).
		Param(paramText, clitext.CmdParamSessionSendText, true).
		Param(paramAuthor, clitext.CmdParamSessionSendAuthor, false).
		Param(paramAttachments, clitext.CmdParamSessionSendAttachments, false).
		Param(paramOrigin, clitext.CmdParamSessionSendOrigin, false)
}

func (needs SendNeeds) send(ctx context.Context, input command.Input) error {
	files, err := attachmentsOf(needs.Messages, input.Get(paramAttachments))
	if err != nil {
		return err
	}
	origin, err := originOf(ctx, needs.RunsGateway, input.Get(paramOrigin))
	if err != nil {
		return err
	}
	author, sent := authorOf(ctx, input.Get(paramAuthor))
	return needs.Submit(ctx, input.Get(paramName), gateway.Inbound{
		Author:       author,
		AuthorID:     authz.LocalPersonID,
		Text:         input.Get(paramText),
		Attachments:  files,
		Conversation: origin,
	}, sent)
}

func authorOf(ctx context.Context, named string) (string, exchange.Exchange) {
	if from := authz.PrincipalFrom(ctx).Session; from != "" {
		return from, exchange.Exchange{From: from, Genre: exchange.Message}
	}
	if named == "" {
		return ownAuthor, exchange.Exchange{}
	}
	return named, exchange.Exchange{}
}

func originOf(ctx context.Context, runsGateway func(kind string) bool, requested string) (contracts.Conversation, error) {
	if requested == "" {
		return contracts.Conversation{}, nil
	}
	if authz.PrincipalFrom(ctx).ID != authz.LocalPrincipal {
		return contracts.Conversation{}, ErrOriginForged
	}
	if requested != home.Terminal && !runsGateway(requested) {
		return contracts.Conversation{}, ErrOriginUnknown
	}
	return contracts.Conversation{Gateway: requested}, nil
}

func attachmentsOf(messages *clitext.Messages, raw string) ([]contracts.Attachment, error) {
	if raw == "" {
		return nil, nil
	}
	var paths []string
	if err := json.Unmarshal([]byte(raw), &paths); err != nil {
		return nil, messages.CausedFailure(i18n.English, err, clitext.DaemonAttachments, nil)
	}
	files := make([]contracts.Attachment, 0, len(paths))
	for _, path := range paths {
		files = append(files, contracts.Attachment{
			Filename: filepath.Base(path),
			URL:      (&url.URL{Scheme: "file", Path: path}).String(),
		})
	}
	return files, nil
}

// SendArgs returns the command line that sends text to child.
func SendArgs(child, text string) []string {
	return []string{familySession, verbSend, inlineFlag(paramName, child), inlineFlag(paramText, text)}
}

// RedirectSend returns a copy of the command line args that sends text to child instead.
func RedirectSend(args []string, child, text string) []string {
	kept := withoutFlag(withoutFlag(args, paramName), paramText)
	return append(kept, inlineFlag(paramName, child), inlineFlag(paramText, text))
}

func withoutFlag(args []string, param string) []string {
	flag := flagMark + param
	kept := make([]string, 0, len(args)+1)
	for index := 0; index < len(args); index++ {
		switch {
		case args[index] == flag:
			if index+1 < len(args) && !strings.HasPrefix(args[index+1], flagMark) {
				index++
			}
		case !strings.HasPrefix(args[index], flag+flagValueMark):
			kept = append(kept, args[index])
		}
	}
	return kept
}

func inlineFlag(param, value string) string {
	return flagMark + param + flagValueMark + value
}
