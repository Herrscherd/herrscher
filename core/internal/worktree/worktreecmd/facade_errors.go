package worktreecmd

import (
	"fmt"
	"strconv"

	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/localized"
)

// ErrForeignPath refuses a move on a folder that is no worktree of a session of the instance that asks.
var ErrForeignPath = localized.NewSentinel(clitext.HostFaultMoveForeignPath, "the move may only act on a session worktree this instance recorded under its repository")

var (
	errFacadeOrder         = localized.NewSentinel(clitext.HostFaultWorktreeSubcommand, "worktree: want one of create, pre-existing, remove, materialize")
	errMaterializeWorktree = localized.NewSentinel(clitext.HostFaultWorktreeMaterializeRequired, "worktree materialize: --worktree is required")
)

// MissingFlagsError refuses an Order that does not say what it acts on.
type MissingFlagsError struct {
	Order string
}

func (e *MissingFlagsError) Error() string {
	return fmt.Sprintf("worktree %s: --repo and --name are required", e.Order)
}

// UnknownOrderError refuses an Order the [Facade] does not know.
type UnknownOrderError struct {
	Order string
}

func (e *UnknownOrderError) Error() string {
	return fmt.Sprintf("worktree: unknown subcommand %q (want create, pre-existing, remove or materialize)", e.Order)
}

// InvalidInstanceError refuses an order that names no valid instance of Herrscher.
type InvalidInstanceError struct {
	Instance string
}

func (e *InvalidInstanceError) Error() string {
	return fmt.Sprintf("--instance %q is not a valid instance", e.Instance)
}

// Phrase says the refusal in lang.
func (e *InvalidInstanceError) Phrase(messages *clitext.Messages, lang i18n.Language) string {
	return messages.For(lang).Text(clitext.WorktreeInstanceInvalid, clitext.Params{clitext.ParamValue: strconv.Quote(e.Instance)})
}
