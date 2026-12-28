package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"strconv"
	"time"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/daemonclient"
	"github.com/Herrscherd/herrscher/core/daemonlink"
	"github.com/Herrscherd/herrscher/core/gitenv"
	"github.com/Herrscherd/herrscher/core/health"
	"github.com/Herrscherd/herrscher/core/health/healthcmd"
	"github.com/Herrscherd/herrscher/core/host"
	"github.com/Herrscherd/herrscher/core/statedir"
	"github.com/Herrscherd/herrscher/core/termpaint"
)

const (
	healthWatchInterval = 15 * time.Second
)

type healthOptions struct {
	service string
	deep    bool
	watch   bool
	asJSON  bool
	quiet   bool
	repo    string
	pal     termpaint.Palette
}

func runHealth(ctx context.Context, layout host.RuntimeLayout, messages *clitext.Messages, args []string) error {
	lang := clitext.ClientLanguage()
	opts, err := healthOptionsFrom(messages, lang, args)
	if err != nil {
		return err
	}
	opts.pal = outputPalette(os.Stdout)
	if cwd, cwdErr := os.Getwd(); cwdErr == nil {
		opts.repo = checkoutOrigin(ctx, cwd)
	}
	statePath := statedir.DefaultStatePath()
	if opts.watch {
		return watchHealth(ctx, layout, messages, statePath, opts, lang)
	}
	code, err := checkHealth(ctx, layout, messages, readServedInstance(statePath), opts, lang, os.Stdout)
	if err != nil {
		return err
	}
	if code != int(health.ExitHealthy) {
		return exitStatusError{code: code}
	}
	return nil
}

func checkoutOrigin(ctx context.Context, dir string) string {
	origin, err := gitenv.Origin(ctx, dir)
	if err != nil {
		return ""
	}
	return origin
}

func watchHealth(ctx context.Context, layout host.RuntimeLayout, messages *clitext.Messages, statePath string, opts healthOptions, lang i18n.Language) error {
	ticker := time.NewTicker(healthWatchInterval)
	defer ticker.Stop()
	return watchServedInstance(ctx, statePath, ticker.C, func(served servedInstance) error {
		if _, err := checkHealth(ctx, layout, messages, served, opts, lang, os.Stdout); err != nil {
			return err
		}
		return writeRefreshed(messages, os.Stdout, lang)
	})
}

type servedInstance struct {
	id         string
	unreadable error
}

func readServedInstance(statePath string) servedInstance {
	id, err := daemonclient.StoredInstance(statePath)
	return servedInstance{id: id, unreadable: err}
}

func (s servedInstance) unreadableNotice(messages *clitext.Messages, lang i18n.Language) (string, bool) {
	if s.unreadable == nil {
		return "", false
	}
	return daemonclient.UnreadableText(messages, lang, s.unreadable), true
}

func watchServedInstance(ctx context.Context, statePath string, ticks <-chan time.Time, check func(served servedInstance) error) error {
	for {
		if err := check(readServedInstance(statePath)); err != nil {
			return err
		}
		select {
		case <-ctx.Done():
			return nil
		case <-ticks:
		}
	}
}

func writeRefreshed(messages *clitext.Messages, writer io.Writer, lang i18n.Language) error {
	text, err := messages.Text(lang, clitext.HealthWatchRefreshedAt, clitext.Params{clitext.ParamTime: time.Now().Format(time.TimeOnly)})
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(writer, text)
	return err
}

func daemonDownText(messages *clitext.Messages, lang i18n.Language, socket string) (string, error) {
	return messages.Text(lang, clitext.HealthDaemonDown, clitext.Params{clitext.ParamSocket: termpaint.Escape(socket).String()})
}

func daemonDownNotice(messages *clitext.Messages, lang i18n.Language, layout host.RuntimeLayout, served servedInstance, socketText func(*clitext.Messages, i18n.Language, string) (string, error)) (string, error) {
	if text, unreadable := served.unreadableNotice(messages, lang); unreadable {
		return text, nil
	}
	if served.id == "" {
		return messages.Text(lang, clitext.HealthDaemonUnnamed, nil)
	}
	return socketText(messages, lang, daemonlink.CommandPath(layout, served.id))
}

func checkHealth(ctx context.Context, layout host.RuntimeLayout, messages *clitext.Messages, served servedInstance, opts healthOptions, lang i18n.Language, writer io.Writer) (int, error) {
	snapshot, err := fetchHealth(ctx, layout, served.id, opts)
	if daemonlink.IsNotRunning(err) {
		text, textErr := daemonDownNotice(messages, lang, layout, served, daemonDownText)
		if textErr != nil {
			return 0, textErr
		}
		if _, writeErr := fmt.Fprintln(os.Stderr, text); writeErr != nil {
			return 0, writeErr
		}
		return int(health.ExitDown), nil
	}
	if err != nil {
		return 0, err
	}
	checks := snapshot.Checks
	if opts.service != "" {
		checks = snapshot.Find(opts.service)
		if len(checks) == 0 {
			return 0, renderError(messages, lang, errUnknownArgument, clitext.HealthUnknownService, clitext.Params{clitext.ParamName: strconv.Quote(opts.service)})
		}
	}
	code := int(health.Summarize(checks).ExitCode())
	if opts.quiet {
		return code, nil
	}
	return code, writeHealth(writer, messages, snapshot, checks, opts, lang)
}

func writeHealth(writer io.Writer, messages *clitext.Messages, snapshot health.Snapshot, checks []health.Check, opts healthOptions, lang i18n.Language) error {
	if opts.asJSON {
		snapshot.Checks = checks
		raw, err := health.Encode(snapshot)
		if err != nil {
			return err
		}
		_, err = fmt.Fprintln(writer, string(raw))
		return err
	}
	if opts.service != "" {
		return snapshot.Details(writer, messages, checks, lang, opts.pal)
	}
	return snapshot.Table(writer, messages, lang, opts.pal)
}

func fetchHealth(ctx context.Context, layout host.RuntimeLayout, instance string, opts healthOptions) (health.Snapshot, error) {
	argv := []string{healthcmd.Name}
	if opts.deep {
		argv = append(argv, "--"+healthcmd.ParamDeep)
	}
	if opts.watch {
		argv = append(argv, "--"+healthcmd.ParamWatch)
	}
	if opts.repo != "" {
		argv = append(argv, cli.FlagArg(healthcmd.ParamOrigin, opts.repo)...)
	}
	out, err := daemonlink.Dispatch(ctx, layout, daemonlink.CommandPath(layout, instance), argv)
	if err != nil {
		return health.Snapshot{}, err
	}
	return health.Decode([]byte(out))
}

func healthOptionsFrom(messages *clitext.Messages, lang i18n.Language, args []string) (healthOptions, error) {
	input, err := healthcmd.Parse(messages, args)
	if err != nil {
		return healthOptions{}, cli.Localize(messages, err, lang)
	}
	if _, given := input.Lookup(healthcmd.ParamOrigin); given {
		return healthOptions{}, unknownHealthArgument(messages, lang, "--"+healthcmd.ParamOrigin)
	}
	if len(input.Rest) > 1 {
		return healthOptions{}, unknownHealthArgument(messages, lang, input.Rest[1])
	}
	opts := healthOptions{
		deep:   input.Bool(healthcmd.ParamDeep),
		watch:  input.Bool(healthcmd.ParamWatch),
		quiet:  input.Bool(healthcmd.ParamQuiet),
		asJSON: input.JSON,
	}
	if len(input.Rest) == 1 {
		opts.service = input.Rest[0]
	}
	return opts, nil
}

func unknownHealthArgument(messages *clitext.Messages, lang i18n.Language, arg string) error {
	return renderError(messages, lang, errUnknownArgument, clitext.FlagUnknown, clitext.Params{clitext.ParamCommand: healthcmd.Name, clitext.ParamName: strconv.Quote(arg)})
}
