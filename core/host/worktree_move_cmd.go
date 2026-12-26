package host

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strconv"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/accounts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/instance"
	"github.com/Herrscherd/herrscher/core/internal/conversation"
	"github.com/Herrscherd/herrscher/core/internal/sessionmove"
	"github.com/Herrscherd/herrscher/core/internal/worktree"
	"github.com/Herrscherd/herrscher/core/localized"
)

var (
	errMoveForeignPath = localized.NewSentinel(clitext.HostFaultMoveForeignPath, "the move may only act on a session worktree this instance recorded under its repository")
	errMoveManifest    = localized.NewSentinel(clitext.HostFaultMoveManifest, "the move manifest is not valid JSON")
)

func runWorktreeMove(ctx context.Context, messages *clitext.Messages, input contracts.Input) error {
	step := sessionmove.Op(input.Get(worktreeParamOp))
	repo := input.Get(worktreeParamRepo)
	instID := input.Get(worktreeParamInstance)
	worktreePath := input.Get(worktreeParamWorktree)
	if step != sessionmove.OpAccount && (repo == "" || worktreePath == "") {
		return &worktreeFlagsError{Sub: worktreeSubMove}
	}
	if !instance.ValidID(instID) {
		text := messages.Line(clitext.ClientLanguage(), clitext.WorktreeInstanceInvalid, clitext.Params{clitext.ParamValue: strconv.Quote(instID)})
		return &worktreeInstanceError{text: text}
	}
	if step != sessionmove.OpAccount && !worktree.OwnsSessionPath(repo, instID, worktreePath) {
		return errMoveForeignPath
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	req, err := worktreeMoveRequest(messages, input, home)
	if err != nil {
		return err
	}
	return sessionmove.Serve(ctx, req, os.Stdin, os.Stdout, os.Stderr)
}

func worktreeMoveRequest(messages *clitext.Messages, input contracts.Input, home string) (sessionmove.Request, error) {
	want, err := decodeMoveManifest(input.Get(worktreeParamManifest))
	if err != nil {
		return sessionmove.Request{}, err
	}
	backend := input.Get(worktreeParamBackend)
	return sessionmove.Request{
		Op:      sessionmove.Op(input.Get(worktreeParamOp)),
		Dir:     input.Get(worktreeParamWorktree),
		Home:    home,
		Backend: backend,
		Token:   input.Get(worktreeParamToken),
		Want:    want,
		Profile: input.Get(worktreeParamProfile),
		Target:  input.Get(worktreeParamTarget),
		Copy:    input.Get(worktreeParamCopy),
		Stores: func(profile string) (conversation.Store, error) {
			return conversationStoreOf(messages, backend, profile)
		},
		Usable: func(ctx context.Context, profile string) error {
			return requireConnectedProfile(ctx, accounts.OSRunner, messages, backend, profile)
		},
	}, nil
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
