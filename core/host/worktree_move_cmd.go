package host

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strconv"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/instanceid"
	"github.com/Herrscherd/herrscher/core/internal/sessionmove"
	"github.com/Herrscherd/herrscher/core/internal/worktree"
)

var (
	errMoveForeignPath = errors.New("the move may only act on a session worktree this instance recorded under its repository")
	errMoveManifest    = errors.New("the move manifest is not valid JSON")
)

func runWorktreeMove(ctx context.Context, cliMessages *clitext.Messages, f worktreeFlags) error {
	if f.repo == "" || f.worktreePath == "" {
		return &worktreeFlagsError{Sub: f.sub}
	}
	if !instanceid.Validate(f.instance) {
		text := renderText(cliMessages, clitext.ClientLanguage(), clitext.WorktreeInstanceInvalid, clitext.Params{clitext.ParamValue: strconv.Quote(f.instance)})
		return &worktreeInstanceError{text: text}
	}
	if !worktree.OwnsSessionPath(f.repo, f.instance, f.worktreePath) {
		return errMoveForeignPath
	}
	want, err := decodeMoveManifest(f.manifest)
	if err != nil {
		return err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	return sessionmove.Serve(ctx, sessionmove.Request{
		Op:    sessionmove.Op(f.op),
		Dir:   f.worktreePath,
		Home:  home,
		Token: f.token,
		Want:  want,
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
