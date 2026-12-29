// Package condensecmd runs the command that condenses the output of another one for the agent that reads it. It runs in the
// process of the agent, never in the daemon.
package condensecmd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/envx"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/rtk"
	"github.com/Herrscherd/herrscher/core/language"
)

// Name is the word the command starts with.
const Name = rtk.CondenseVerb

const (
	keptOutputs = 50
	exitUsage   = 2
)

var errNeverMounted = errors.New("condense runs in the process of its caller, never through the daemon")

// Needs is what the command works with. The complete outputs are kept under StateDir.
type Needs struct {
	Messages *clitext.Messages
	StateDir string
	Stdout   io.Writer
	Stderr   io.Writer
}

func neverMounted(context.Context, command.Input) (contracts.Result, error) {
	return contracts.Result{}, errNeverMounted
}

func leaf() (command.LeafNode, error) {
	var failures []error
	node := command.Leaf(cli.TreeName(rtk.CondenseVerb, &failures), contracts.EffectWrite, neverMounted).
		Role(contracts.RoleOperator).
		Sessions(command.SessionNever).
		Stewards(command.SessionNever).
		ValueParam(rtk.CondenseFilter, clitext.CmdParamCondenseFilter, true).
		Help(string(clitext.CommandHelpKey([]string{rtk.CondenseVerb})))
	return node, errors.Join(failures...)
}

// Run runs once the command that follows `condense --filter <filter> --`, prints its output condensed by rtk and the path
// of the file that keeps the complete output, and returns the exit code of the command.
func Run(ctx context.Context, needs Needs, args []string) int {
	messages := needs.Messages
	lang := language.Client(slog.Default(), "")
	filter, argv, ok := parse(messages, args)
	if !ok {
		obs.LogWriteFailure(fmt.Fprintln(needs.Stderr, messages.For(lang).Text(clitext.CondenseUsage, nil)))
		return exitUsage
	}
	session := strings.TrimSpace(os.Getenv(envx.SessionVar))
	if session == "" {
		obs.LogWriteFailure(fmt.Fprintln(needs.Stderr, messages.For(lang).Text(clitext.CondenseNoSession, clitext.Params{clitext.ParamVariable: envx.SessionVar})))
		return exitUsage
	}
	job := rtk.Job{
		StateDir: needs.StateDir,
		Session:  session,
		Binary:   rtkBinaryPath(),
		Filter:   filter,
		Argv:     argv,
		Keep:     keptOutputs,
		Stdout:   needs.Stdout,
		Marker: func(path string) string {
			return messages.For(lang).Text(clitext.CondenseMarker, clitext.Params{clitext.ParamVaultPath: path})
		},
		Skipped: func(limit int64) string {
			return messages.For(lang).Text(clitext.CondenseSkipped, clitext.Params{clitext.ParamLimit: limit})
		},
	}
	code, err := rtk.Run(ctx, job)
	if err != nil {
		obs.LogWriteFailure(fmt.Fprintln(needs.Stderr, messages.CausedText(lang, err, clitext.CondenseFailed, nil)))
	}
	return code
}

func parse(messages *clitext.Messages, args []string) (string, []string, bool) {
	head, argv, found := splitAtCommand(args)
	if !found || len(argv) == 0 {
		return "", nil, false
	}
	declared, err := leaf()
	if err != nil {
		return "", nil, false
	}
	_, input, err := cli.ParseNode(messages, declared, append([]string{rtk.CondenseVerb}, head...))
	if err != nil {
		return "", nil, false
	}
	filter := input.Args[rtk.CondenseFilter]
	if filter == "" {
		return "", nil, false
	}
	return filter, argv, true
}

func splitAtCommand(args []string) ([]string, []string, bool) {
	for index, arg := range args {
		if arg == rtk.CondenseSplit {
			return args[:index], args[index+1:], true
		}
	}
	return args, nil, false
}

func rtkBinaryPath() string {
	path, err := exec.LookPath(rtk.Binary)
	if err != nil {
		return ""
	}
	return path
}
