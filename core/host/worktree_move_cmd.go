package host

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strconv"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/instanceid"
	"github.com/Herrscherd/herrscher/core/internal/sessionmove"
	"github.com/Herrscherd/herrscher/core/internal/worktree"
	"github.com/Herrscherd/herrscher/core/localized"
)

var (
	errMoveForeignPath = localized.NewSentinel(clitext.HostFaultMoveForeignPath, "the move may only act on a session worktree this instance recorded under its repository")
	errMoveManifest    = localized.NewSentinel(clitext.HostFaultMoveManifest, "the move manifest is not valid JSON")
)

func runWorktreeMove(ctx context.Context, cliMessages *clitext.Messages, input contracts.Input) error {
	repo := input.Get(worktreeParamRepo)
	instance := input.Get(worktreeParamInstance)
	worktreePath := input.Get(worktreeParamWorktree)
	if repo == "" || worktreePath == "" {
		return &worktreeFlagsError{Sub: worktreeSubMove}
	}
	if !instanceid.Validate(instance) {
		text := renderText(cliMessages, clitext.ClientLanguage(), clitext.WorktreeInstanceInvalid, clitext.Params{clitext.ParamValue: strconv.Quote(instance)})
		return &worktreeInstanceError{text: text}
	}
	if !worktree.OwnsSessionPath(repo, instance, worktreePath) {
		return errMoveForeignPath
	}
	want, err := decodeMoveManifest(input.Get(worktreeParamManifest))
	if err != nil {
		return err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	return sessionmove.Serve(ctx, sessionmove.Request{
		Op:      sessionmove.Op(input.Get(worktreeParamOp)),
		Dir:     worktreePath,
		Home:    home,
		Backend: input.Get(worktreeParamBackend),
		Token:   input.Get(worktreeParamToken),
		Want:    want,
	}, os.Stdin, os.Stdout, os.Stderr)
}

func decodeMoveManifest(raw string) (sessionmove.Manifest, error) {
	var manifest sessionmove.Manifest
	if raw == "" {
		return manifest, nil
	}
	if err := json.Unmarshal([]byte(raw), &manifest); err != nil {
		return sessionmove.Manifest{}, fmt.Errorf("%w: %w", errMoveManifest, err)
	}
	return manifest, nil
}
