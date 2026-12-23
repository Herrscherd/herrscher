package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"golang.org/x/term"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/host"
	"github.com/Herrscherd/herrscher/core/termpaint"
	usagecore "github.com/Herrscherd/herrscher/core/usage"
)

const (
	usageVerb         = "usage"
	usageViewLimits   = "limits"
	usageViewCost     = "cost"
	usageViewTokens   = "tokens"
	usageViewCompact  = "compaction"
	usageParamRange   = "--range"
	usageParamAccount = "--account"
	usageParamVendor  = "--vendor"
	usageExitDown     = 1
)

type usageOptions struct {
	view    string
	rng     string
	account string
	vendor  string
	asJSON  bool
}

func runUsage(ctx context.Context, layout host.RuntimeLayout, messages *clitext.Messages, hostMessages *host.Messages, args []string) error {
	lang := clitext.ClientLanguage()
	opts, err := parseUsageArgs(messages, lang, args)
	if err != nil {
		return err
	}
	served := readServedInstance(host.DefaultStatePath())
	snapshot, err := fetchUsage(ctx, hostMessages, layout, served.id, opts)
	if host.IsDaemonNotRunning(err) {
		return usageDaemonDown(layout, messages, lang, served)
	}
	if err != nil {
		return err
	}
	return writeUsage(os.Stdout, messages, snapshot, opts, lang, outputPalette(os.Stdout))
}

func outputPalette(out *os.File) termpaint.Palette {
	if os.Getenv("NO_COLOR") != "" || os.Getenv("TERM") == "dumb" || !term.IsTerminal(int(out.Fd())) {
		return termpaint.Palette{}
	}
	return termpaint.ANSIPalette()
}

func usageDaemonDownText(messages *clitext.Messages, lang i18n.Language, socket string) (string, error) {
	return messages.Text(lang, clitext.HealthDaemonDown, clitext.Params{clitext.ParamSocket: termpaint.Escape(socket).String()})
}

func usageDaemonDown(layout host.RuntimeLayout, messages *clitext.Messages, lang i18n.Language, served servedInstance) error {
	text, err := daemonDownNotice(messages, lang, layout, served, usageDaemonDownText)
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintln(os.Stderr, text); err != nil {
		return err
	}
	return exitStatusError{code: usageExitDown}
}

func parseUsageArgs(messages *clitext.Messages, lang i18n.Language, args []string) (usageOptions, error) {
	input, err := host.ParseUsage(messages, args)
	if err != nil {
		return usageOptions{}, cli.Localize(messages, err, lang)
	}
	opts := usageOptions{view: usageViewLimits, asJSON: input.JSON}
	for _, name := range input.Rest {
		if !isUsageView(name) {
			return opts, renderError(messages, lang, errUnknownArgument, clitext.SpendModeUnknown, clitext.Params{clitext.ParamName: strconv.Quote(name), clitext.ParamViews: clitext.Choices(usageViews())})
		}
		opts.view = name
	}
	values := []struct {
		name string
		dst  *string
	}{{usageParam(usageParamRange), &opts.rng}, {usageParam(usageParamAccount), &opts.account}, {usageParam(usageParamVendor), &opts.vendor}}
	for _, value := range values {
		text, given := input.Lookup(value.name)
		if !given {
			continue
		}
		if text == "" {
			return opts, renderError(messages, lang, usagecore.ErrEmptyValue, clitext.FlagNeedsValue, clitext.Params{clitext.ParamCommand: usageVerb, clitext.ParamName: value.name})
		}
		*value.dst = text
	}
	return opts, validateUsageOptions(messages, lang, opts)
}

func usageParam(flag string) string {
	return strings.TrimPrefix(flag, "--")
}

func validateUsageOptions(messages *clitext.Messages, lang i18n.Language, opts usageOptions) error {
	if opts.rng != "" {
		if _, err := usagecore.ParseRange(opts.rng); err != nil {
			return renderError(messages, lang, err, clitext.SpendRangeUnknown, clitext.Params{clitext.ParamName: strconv.Quote(opts.rng)})
		}
	}
	if _, err := usagecore.ParseAccountKey(opts.account); err != nil {
		return renderError(messages, lang, err, clitext.SpendAccountInvalid, clitext.Params{clitext.ParamName: strconv.Quote(opts.account)})
	}
	return nil
}

func usageViews() []string {
	return []string{usageViewLimits, usageViewCost, usageViewTokens, usageViewCompact}
}

func isUsageView(name string) bool {
	return slices.Contains(usageViews(), name)
}

func fetchUsage(ctx context.Context, hostMessages *host.Messages, layout host.RuntimeLayout, instance string, opts usageOptions) (usagecore.Snapshot, error) {
	argv := []string{usageVerb}
	if opts.rng != "" {
		argv = append(argv, usageParamRange, opts.rng)
	}
	if opts.account != "" {
		argv = append(argv, usageParamAccount, opts.account)
	}
	if opts.vendor != "" {
		argv = append(argv, usageParamVendor, opts.vendor)
	}
	out, err := host.DaemonDispatch(ctx, hostMessages, layout, instance, argv)
	if err != nil {
		return usagecore.Snapshot{}, err
	}
	return usagecore.Decode([]byte(out))
}

func writeUsage(writer io.Writer, messages *clitext.Messages, snapshot usagecore.Snapshot, opts usageOptions, lang i18n.Language, pal termpaint.Palette) error {
	if opts.asJSON {
		raw, err := usagecore.Encode(snapshot)
		if err != nil {
			return err
		}
		_, err = fmt.Fprintln(writer, string(raw))
		return err
	}
	lines, err := usageLines(messages, snapshot, opts.view, lang, pal)
	if err != nil {
		return err
	}
	for _, line := range lines {
		if _, err := fmt.Fprintln(writer, line); err != nil {
			return err
		}
	}
	return nil
}

func usageLines(messages *clitext.Messages, snapshot usagecore.Snapshot, view string, lang i18n.Language, pal termpaint.Palette) ([]string, error) {
	switch view {
	case usageViewCost:
		return usagecore.CostLines(snapshot, messages, lang, time.Local, pal)
	case usageViewTokens:
		return usagecore.TokenLines(snapshot, messages, lang, pal)
	case usageViewCompact:
		return usagecore.CompactionLines(snapshot, messages, lang, pal)
	default:
		return usagecore.LimitLines(snapshot, messages, lang, pal)
	}
}
