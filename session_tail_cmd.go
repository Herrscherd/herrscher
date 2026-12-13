package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/host"
	"github.com/Herrscherd/herrscher/core/sessiontail"
	"github.com/Herrscherd/herrscher/core/termpaint"
)

const (
	sessionTailSubcommand = "tail"
	sessionTailCommand    = "session tail"
	sessionTailFlagName   = "--name"
	sessionTailFlagLines  = "--lines"
	sessionTailFlagFollow = "--follow"
	sessionTailDownCode   = 1
)

type sessionTailOptions struct {
	name   string
	lines  string
	follow bool
	asJSON bool
	pal    termpaint.Palette
}

type sessionTailClient struct {
	dispatch  func(ctx context.Context, instance string, argv []string) (string, error)
	subscribe func(ctx context.Context, instance string) (<-chan host.DaemonEvent, error)
}

func liveSessionTail() sessionTailClient {
	return sessionTailClient{dispatch: host.DaemonDispatch, subscribe: host.SubscribeDaemonEvents}
}

func runSessionTail(ctx context.Context, args []string) error {
	lang := clitext.ClientLanguage()
	opts, unknown := parseSessionTailArgs(args)
	if unknown != "" {
		return renderError(lang, errUnknownArgument, clitext.FlagUnknown, clitext.Params{clitext.ParamCommand: sessionTailCommand, clitext.ParamName: strconv.Quote(unknown)})
	}
	if opts.name == "" {
		return renderError(lang, errUnknownArgument, clitext.SessionTailNeedsName, nil)
	}
	if _, err := sessiontail.ParseLines(opts.lines); err != nil {
		return renderError(lang, err, clitext.SessionTailLinesRange, clitext.Params{clitext.ParamMax: sessiontail.MaxLines})
	}
	opts.pal = outputPalette(os.Stdout)
	instance := host.ServedInstanceID(host.DefaultStatePath(), "")
	return liveSessionTail().run(ctx, instance, opts, lang, os.Stdout, os.Stderr)
}

func parseSessionTailArgs(args []string) (sessionTailOptions, string) {
	opts := sessionTailOptions{follow: true}
	for index := 0; index < len(args); index++ {
		consumed, ok := opts.apply(args, index)
		if !ok {
			return opts, args[index]
		}
		index += consumed
	}
	return opts, ""
}

func (o *sessionTailOptions) apply(args []string, index int) (int, bool) {
	flag, value, hasValue := strings.Cut(args[index], "=")
	switch flag {
	case sessionTailFlagName, sessionTailFlagLines:
		consumed := 0
		if !hasValue {
			if index+1 >= len(args) {
				return 0, false
			}
			value, consumed = args[index+1], 1
		}
		if flag == sessionTailFlagName {
			o.name = value
		} else {
			o.lines = value
		}
		return consumed, true
	case sessionTailFlagFollow:
		if !hasValue {
			value = "true"
		}
		follow, err := strconv.ParseBool(value)
		if err != nil {
			return 0, false
		}
		o.follow = follow
		return 0, true
	case argJSON:
		o.asJSON = true
		return 0, true
	}
	return 0, false
}

func (c sessionTailClient) run(ctx context.Context, instance string, opts sessionTailOptions, lang i18n.Language, stdout, stderr io.Writer) error {
	var events <-chan host.DaemonEvent
	if opts.follow {
		stream, err := c.subscribe(ctx, instance)
		if err != nil {
			return sessionTailUnreachable(instance, lang, stderr, err)
		}
		events = stream
	}
	out, err := c.dispatch(ctx, instance, sessionTailArgv(opts))
	if err != nil {
		return sessionTailUnreachable(instance, lang, stderr, err)
	}
	var history []sessiontail.Line
	if err := json.Unmarshal([]byte(out), &history); err != nil {
		return err
	}
	if len(history) == 0 && !opts.asJSON {
		if err := writeSessionTailText(stdout, lang, clitext.SessionTailEmpty, nil); err != nil {
			return err
		}
	}
	for _, line := range history {
		if err := writeSessionTailLine(stdout, line, lang, opts); err != nil {
			return err
		}
	}
	if !opts.follow {
		return nil
	}
	return c.follow(ctx, instance, opts, lang, stdout, stderr, events)
}

func (c sessionTailClient) follow(ctx context.Context, instance string, opts sessionTailOptions, lang i18n.Language, stdout, stderr io.Writer, events <-chan host.DaemonEvent) error {
	if err := writeSessionTailText(stderr, lang, clitext.SessionTailFollowing, sessionNameParams(opts.name)); err != nil {
		return err
	}
	for {
		select {
		case <-ctx.Done():
			return writeSessionTailText(stderr, lang, clitext.SessionTailStopped, sessionNameParams(opts.name))
		case event, open := <-events:
			if !open {
				return sessionTailEnded(instance, opts.name, lang, stderr)
			}
			if err := relaySessionEvent(stdout, event, opts, lang); err != nil {
				return err
			}
		}
	}
}

func sessionTailEnded(instance, name string, lang i18n.Language, stderr io.Writer) error {
	if err := writeSessionTailText(stderr, lang, clitext.SessionTailStopped, sessionNameParams(name)); err != nil {
		return err
	}
	return sessionTailDaemonDown(instance, lang, stderr)
}

func relaySessionEvent(writer io.Writer, event host.DaemonEvent, opts sessionTailOptions, lang i18n.Language) error {
	if event.Session != opts.name {
		return nil
	}
	line, ok := sessiontail.FromEvent(opts.name, event.Event, time.Now())
	if !ok {
		return nil
	}
	return writeSessionTailLine(writer, line, lang, opts)
}

func sessionNameParams(name string) clitext.Params {
	return clitext.Params{clitext.ParamName: name}
}

func sessionTailArgv(opts sessionTailOptions) []string {
	argv := []string{verbSession, sessionTailSubcommand, sessionTailFlagName, opts.name}
	if opts.lines != "" {
		argv = append(argv, sessionTailFlagLines, opts.lines)
	}
	return argv
}

func sessionTailUnreachable(instance string, lang i18n.Language, stderr io.Writer, cause error) error {
	if !host.IsDaemonNotRunning(cause) {
		return cause
	}
	return sessionTailDaemonDown(instance, lang, stderr)
}

func sessionTailDaemonDown(instance string, lang i18n.Language, stderr io.Writer) error {
	if err := writeSessionTailText(stderr, lang, clitext.SessionTailDaemonDown, clitext.Params{clitext.ParamSocket: host.CommandSocketPath(instance)}); err != nil {
		return err
	}
	return exitStatusError{code: sessionTailDownCode}
}

func writeSessionTailLine(writer io.Writer, line sessiontail.Line, lang i18n.Language, opts sessionTailOptions) error {
	if opts.asJSON {
		raw, err := json.Marshal(line)
		if err != nil {
			return err
		}
		_, err = fmt.Fprintln(writer, string(raw))
		return err
	}
	return sessiontail.Render(writer, line, lang, opts.pal)
}

func writeSessionTailText(writer io.Writer, lang i18n.Language, key clitext.Key, params clitext.Params) error {
	text, err := clitext.Text(lang, key, params)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(writer, text)
	return err
}
