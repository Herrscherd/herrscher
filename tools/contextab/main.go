// Command contextab measures the #209 context reductions against each other on a fixed task set.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Herrscherd/herrscher-contracts/i18n"
)

type exitCode int

const (
	exitOK    exitCode = 0
	exitFail  exitCode = 1
	exitUsage exitCode = 2
)

const defaultMaxUSD = 5.0

type options struct {
	herrscher  string
	state      string
	root       string
	instance   string
	backend    string
	backendCLI string
	model      string
	maxUSD     float64
	jsonOut    string
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := run(ctx, os.Args[1:], os.Stdout, os.Stderr, os.Getenv)
	stop()
	os.Exit(int(code))
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer, getenv func(string) string) exitCode {
	lang := defaultLanguage(getenv)
	msgs := loadCatalogue()
	opts, err := parseOptions(args, stderr, msgs.For(lang))
	if errors.Is(err, flag.ErrHelp) {
		return exitOK
	}
	if err != nil {
		return fail(stderr, msgs, lang, err, exitUsage)
	}
	camp := campaign{
		cli:        herrscherCLI{bin: opts.herrscher, root: opts.root, state: opts.state, instance: opts.instance},
		root:       opts.root,
		state:      opts.state,
		backend:    opts.backend,
		backendCLI: opts.backendCLI,
		model:      opts.model,
		maxUSD:     opts.maxUSD,
		runID:      newRunID(time.Now()),
		turnWait:   turnTimeout,
		poll:       pollInterval,
		version:    execVersion,
	}
	rep, err := camp.measure(ctx)
	if err != nil {
		return fail(stderr, msgs, lang, err, exitFail)
	}
	table, err := renderTable(rep, msgs.For(lang))
	if err != nil {
		return fail(stderr, msgs, lang, messageError{key: msgErrReport, cause: err}, exitFail)
	}
	if _, err := io.WriteString(stdout, table); err != nil {
		return fail(stderr, msgs, lang, messageError{key: msgErrReport, cause: err}, exitFail)
	}
	if opts.jsonOut != "" {
		if err := writeReport(opts.jsonOut, rep); err != nil {
			return fail(stderr, msgs, lang, messageError{key: msgErrReport, cause: err}, exitFail)
		}
	}
	return exitOK
}

func fail(stderr io.Writer, msgs catalogue, lang i18n.Language, err error, code exitCode) exitCode {
	if _, writeErr := fmt.Fprintln(stderr, failureText(msgs, lang, err)); writeErr != nil {
		return exitFail
	}
	return code
}

func parseOptions(args []string, output io.Writer, tran *translator) (options, error) {
	var opts options
	flags := flag.NewFlagSet("contextab", flag.ContinueOnError)
	flags.SetOutput(output)
	flags.Usage = func() {
		if _, err := fmt.Fprintln(output, tran.Text(msgUsage, nil)); err != nil {
			return
		}
		flags.PrintDefaults()
	}
	flags.StringVar(&opts.herrscher, "herrscher", "", tran.Text(msgFlagHerrscher, nil))
	flags.StringVar(&opts.state, "state", "", tran.Text(msgFlagState, nil))
	flags.StringVar(&opts.root, "root", "", tran.Text(msgFlagRoot, nil))
	flags.StringVar(&opts.instance, "instance", "", tran.Text(msgFlagInstance, nil))
	flags.StringVar(&opts.backend, "backend", "", tran.Text(msgFlagBackend, nil))
	flags.StringVar(&opts.backendCLI, "backend-cli", "", tran.Text(msgFlagBackendCLI, nil))
	flags.StringVar(&opts.model, "model", "", tran.Text(msgFlagModel, nil))
	flags.Float64Var(&opts.maxUSD, "max-usd", defaultMaxUSD, tran.Text(msgFlagMaxUSD, nil))
	flags.StringVar(&opts.jsonOut, "json", "", tran.Text(msgFlagJSON, nil))
	if err := flags.Parse(args); err != nil {
		return options{}, messageError{key: msgErrFlags, cause: err}
	}
	required := []struct{ name, value string }{
		{"herrscher", opts.herrscher},
		{"state", opts.state},
		{"root", opts.root},
		{"instance", opts.instance},
		{"backend", opts.backend},
		{"model", opts.model},
	}
	for _, field := range required {
		if field.value == "" {
			return options{}, messageError{key: msgErrRequired, params: params{paramName: field.name}}
		}
	}
	if opts.maxUSD <= 0 {
		return options{}, messageError{key: msgErrMaxUSD}
	}
	return opts, nil
}

func writeReport(path string, rep report) error {
	raw, err := json.MarshalIndent(rep, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(raw, '\n'), filePerm)
}
