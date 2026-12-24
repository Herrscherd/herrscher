package host

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/rtk"
	"github.com/Herrscherd/herrscher/core/language"
)

const (
	condenseKeep        = 50
	condenseExitUsage   = 2
	condenseFilterParam = "filter"
)

func condenseLeaf() (contracts.LeafNode, error) {
	var failures []error
	node := contracts.Leaf(cli.TreeName(condenseVerb, &failures), contracts.EffectWrite, refuseTerminal([]string{condenseVerb})).
		Role(contracts.RoleOperator).
		Sessions(contracts.SessionNever).
		Stewards(contracts.SessionNever).
		ValueParam(condenseFilterParam, clitext.CmdParamCondenseFilter, true).
		Help(string(clitext.CommandHelpKey([]string{condenseVerb})))
	return node, errors.Join(failures...)
}

// RunCondense runs the command that follows `condense --filter <filter> --` once, prints its output condensed by rtk and the path of the file that keeps the complete output, and returns the command's exit code.
func RunCondense(ctx context.Context, cliMessages *clitext.Messages, messages *clitext.Messages, stdout, stderr io.Writer, args []string) int {
	lang := language.Client(slog.Default(), "")
	filter, argv, ok := parseCondense(cliMessages, args)
	if !ok {
		obs.LogWriteFailure(fmt.Fprintln(stderr, messages.For(lang).Text(clitext.CondenseUsage, nil)))
		return condenseExitUsage
	}
	session := strings.TrimSpace(os.Getenv(SessionVar))
	if session == "" {
		obs.LogWriteFailure(fmt.Fprintln(stderr, messages.For(lang).Text(clitext.CondenseNoSession, map[string]any{clitext.ParamVariable: SessionVar})))
		return condenseExitUsage
	}
	job := rtk.Job{
		StateDir: filepath.Dir(DefaultStatePath()),
		Session:  session,
		Binary:   rtkBinaryPath(),
		Filter:   filter,
		Argv:     argv,
		Keep:     condenseKeep,
		Stdout:   stdout,
		Marker: func(path string) string {
			return messages.For(lang).Text(clitext.CondenseMarker, map[string]any{clitext.ParamVaultPath: path})
		},
		Skipped: func(limit int64) string {
			return messages.For(lang).Text(clitext.CondenseSkipped, map[string]any{clitext.ParamLimit: limit})
		},
	}
	code, err := rtk.Run(ctx, job)
	if err != nil {
		obs.LogWriteFailure(fmt.Fprintln(stderr, messages.CausedText(lang, err, clitext.CondenseFailed, nil)))
	}
	return code
}

func parseCondense(cliMessages *clitext.Messages, args []string) (string, []string, bool) {
	head, argv, found := splitAtCondenseSplit(args)
	if !found || len(argv) == 0 {
		return "", nil, false
	}
	leaf, err := condenseLeaf()
	if err != nil {
		return "", nil, false
	}
	_, input, err := cli.ParseNode(cliMessages, leaf, append([]string{condenseVerb}, head...))
	if err != nil {
		return "", nil, false
	}
	filter := input.Args[condenseFilterParam]
	if filter == "" {
		return "", nil, false
	}
	return filter, argv, true
}

func splitAtCondenseSplit(args []string) ([]string, []string, bool) {
	for index, arg := range args {
		if arg == condenseSplit {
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
