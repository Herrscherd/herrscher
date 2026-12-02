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
)

type exitCode int

const (
	exitOK    exitCode = 0
	exitFail  exitCode = 1
	exitUsage exitCode = 2
)

const (
	defaultModel  = "claude-haiku-5-5"
	defaultMaxUSD = 5.0
)

var errUsage = errors.New("contextab usage")

type options struct {
	herrscher string
	state     string
	root      string
	instance  string
	model     string
	maxUSD    float64
	jsonOut   string
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := run(ctx, os.Args[1:], os.Stdout, os.Stderr)
	stop()
	os.Exit(int(code))
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer) exitCode {
	opts, err := parseOptions(args, stderr)
	if err != nil {
		return fail(stderr, err, exitUsage)
	}
	camp := campaign{
		cli:      herrscherCLI{bin: opts.herrscher, root: opts.root, state: opts.state, instance: opts.instance},
		root:     opts.root,
		state:    opts.state,
		model:    opts.model,
		maxUSD:   opts.maxUSD,
		runID:    newRunID(time.Now()),
		turnWait: turnTimeout,
		poll:     pollInterval,
		version:  execVersion,
	}
	rep, err := camp.measure(ctx)
	if err != nil {
		return fail(stderr, err, exitFail)
	}
	if _, err := io.WriteString(stdout, renderTable(rep)); err != nil {
		return fail(stderr, err, exitFail)
	}
	if opts.jsonOut != "" {
		if err := writeReport(opts.jsonOut, rep); err != nil {
			return fail(stderr, err, exitFail)
		}
	}
	return exitOK
}

func fail(stderr io.Writer, err error, code exitCode) exitCode {
	if _, writeErr := fmt.Fprintln(stderr, err); writeErr != nil {
		return exitFail
	}
	return code
}

func parseOptions(args []string, output io.Writer) (options, error) {
	var opts options
	flags := flag.NewFlagSet("contextab", flag.ContinueOnError)
	flags.SetOutput(output)
	flags.StringVar(&opts.herrscher, "herrscher", "", "herrscher binary to measure")
	flags.StringVar(&opts.state, "state", "", "state directory of the running daemon")
	flags.StringVar(&opts.root, "root", "", "directory the daemon runs in: sessions and repositories are created under it")
	flags.StringVar(&opts.instance, "instance", "", "instance id recorded in the state")
	flags.StringVar(&opts.model, "model", defaultModel, "model of every session")
	flags.Float64Var(&opts.maxUSD, "max-usd", defaultMaxUSD, "spend ceiling in USD, read from the ledger before each turn and after each task")
	flags.StringVar(&opts.jsonOut, "json", "", "also write the full report to this file")
	if err := flags.Parse(args); err != nil {
		return options{}, fmt.Errorf("%w: %w", errUsage, err)
	}
	required := []struct{ name, value string }{
		{"herrscher", opts.herrscher},
		{"state", opts.state},
		{"root", opts.root},
		{"instance", opts.instance},
	}
	for _, field := range required {
		if field.value == "" {
			return options{}, fmt.Errorf("%w: -%s is required", errUsage, field.name)
		}
	}
	if opts.maxUSD <= 0 {
		return options{}, fmt.Errorf("%w: -max-usd must be positive", errUsage)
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
