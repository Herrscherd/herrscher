package agenttools

import (
	"context"
	"io"
	"os"

	"github.com/Herrscherd/herrscher/core/accounts"
	"github.com/Herrscherd/herrscher/core/agentlaunch"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/instance"
	"github.com/Herrscherd/herrscher/core/internal/agent/shipment"
	"github.com/Herrscherd/herrscher/core/internal/conversation"
	"github.com/Herrscherd/herrscher/core/internal/sessionmove"
	"github.com/Herrscherd/herrscher/core/internal/worktree/worktreecmd"
)

// IsWorktreeFacade reports whether args name an order that RunWorktree answers.
func IsWorktreeFacade(args []string) bool { return worktreecmd.IsFacade(args) }

// RunWorktree answers the worktree orders of a daemon that runs on another machine. No daemon needs to run on this one.
func RunWorktree(ctx context.Context, messages *clitext.Messages, args []string) error {
	return worktreeFacade(messages, os.Stdin, os.Stdout).Run(ctx, args)
}

func worktreeFacade(messages *clitext.Messages, input io.Reader, out io.Writer) worktreecmd.Facade {
	return worktreecmd.Facade{
		Messages:      messages,
		ValidInstance: instance.ValidID,
		In:            input,
		Out:           out,
		Materialize:   shipment.Unpack,
		ProvisionServers: func(ctx context.Context, worktree string, servers io.Reader) error {
			return shipment.UnpackServers(ctx, sessionWorkspaces, worktree, servers)
		},
		NeedsNoWorktree: func(step string) bool { return sessionmove.Op(step) == sessionmove.OpAccount },
		Move: func(ctx context.Context, step worktreecmd.MoveStep) error {
			home, err := os.UserHomeDir()
			if err != nil {
				return err
			}
			request, err := moveRequest(messages, step, home)
			if err != nil {
				return err
			}
			return sessionmove.Serve(ctx, request, input, out, os.Stderr)
		},
	}
}

func moveRequest(messages *clitext.Messages, step worktreecmd.MoveStep, home string) (sessionmove.Request, error) {
	manifest, err := sessionmove.ParseManifest(step.Manifest)
	if err != nil {
		return sessionmove.Request{}, err
	}
	profiles := agentlaunch.LocalProfiles(messages)
	return sessionmove.Request{
		Op:      sessionmove.Op(step.Op),
		Dir:     step.Worktree,
		Home:    home,
		Backend: step.Backend,
		Token:   step.Token,
		Want:    manifest,
		Profile: step.Profile,
		Target:  step.Target,
		Copy:    step.Copy,
		Stores: func(profile string) (conversation.Store, error) {
			return profiles.Conversations(step.Backend, profile)
		},
		Usable: func(ctx context.Context, profile string) error {
			return profiles.Usable(ctx, accounts.OSRunner, step.Backend, profile)
		},
	}, nil
}
