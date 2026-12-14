package host

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strconv"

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

func runWorktreeMove(ctx context.Context, cliMessages *clitext.Messages, opts worktreeFlags) error {
	if opts.repo == "" || opts.worktreePath == "" {
		return &worktreeFlagsError{Sub: opts.sub}
	}
	if !instanceid.Validate(opts.instance) {
		text := renderText(cliMessages, clitext.ClientLanguage(), clitext.WorktreeInstanceInvalid, clitext.Params{clitext.ParamValue: strconv.Quote(opts.instance)})
		return &worktreeInstanceError{text: text}
	}
	if !worktree.OwnsSessionPath(opts.repo, opts.instance, opts.worktreePath) {
		return errMoveForeignPath
	}
	want, err := decodeMoveManifest(opts.manifest)
	if err != nil {
		return err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	return sessionmove.Serve(ctx, sessionmove.Request{
		Op:      sessionmove.Op(opts.op),
		Dir:     opts.worktreePath,
		Home:    home,
		Backend: opts.backend,
		Token:   opts.token,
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
