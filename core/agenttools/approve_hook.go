package agenttools

import (
	"context"
	"io"
	"log/slog"
	"os"
	"slices"
	"time"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/daemonclient"
	"github.com/Herrscherd/herrscher/core/daemonlink"
	"github.com/Herrscherd/herrscher/core/errortext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvalhook"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvecmd"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/rtk"
	"github.com/Herrscherd/herrscher/core/internal/runtimedir"
	"github.com/Herrscherd/herrscher/core/language"
	"github.com/Herrscherd/herrscher/core/statedir"
)

// HookAnswerWait is the longest an approval hook waits for its answer, so a CLI must let the hook run longer.
func HookAnswerWait() time.Duration {
	return approval.HookAnswerWait
}

// BridgeApprovalWait is how long the bridge waits for an approval answer: below the hook's own bound, so the refusal the operator sees is the bridge's.
func BridgeApprovalWait() time.Duration {
	return approval.BridgeAnswerWait
}

// HookOptions are the switches the materialized approval hook was written with.
type HookOptions struct {
	RTK bool
}

// ParseHookOptions reads the switches the hook command carries after `approve hook`.
func ParseHookOptions(args []string) HookOptions {
	return HookOptions{RTK: slices.Contains(args, agent.HookRTKFlag)}
}

// RunApprovalHook answers one tool call from the operator's daemon.
func RunApprovalHook(ctx context.Context, layout runtimedir.Layout, messages *clitext.Messages, stdin io.Reader, out, errOut io.Writer, options HookOptions) error {
	lang := language.Client(slog.Default(), "")
	served, servedErr := daemonclient.ServedInstance(statedir.DefaultStatePath(), "")
	socket := func() string { return daemonlink.CommandTarget(layout, served) }
	needs := approvalhook.Needs{
		Messages:   messages,
		Language:   lang,
		Getenv:     os.Getenv,
		AnswerWait: approval.HookAnswerWait,
		Socket:     socket,
		Out:        out,
		Warn:       errOut,
		Ask:        AskDaemon(layout, socket),
	}
	if options.RTK {
		needs.Rewrite = rtk.Rewrite
	}
	hook := approvalhook.New(needs)
	if servedErr != nil {
		return hook.Refuse(errortext.Of(messages, lang, servedErr))
	}
	return hook.Answer(ctx, stdin)
}

// AskDaemon returns what puts a hook's call to the daemon that listens on socket.
func AskDaemon(layout runtimedir.Layout, socket func() string) func(context.Context, approvalhook.Call) (string, bool, error) {
	return func(ctx context.Context, call approvalhook.Call) (string, bool, error) {
		return daemonlink.Forward(authz.WithCallerToken(ctx, call.Token), layout, socket(), approvecmd.AskArgs(call.Session, call.Request))
	}
}
