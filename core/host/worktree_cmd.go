package host

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strconv"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/instanceid"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/worktree"
	"github.com/Herrscherd/herrscher/core/internal/worktree/worktreecmd"
)

// RunWorktree is the machine-facing façade over the worktree manager. It exists
// so a daemon can drive worktree lifecycle on another machine: the manager's
// work is filesystem work (Lstat, ReadDir, symlink resolution), so it belongs
// where the filesystem is, and the herrscher binary is already over there.
//
// Answered locally rather than forwarded to a daemon, for the same reason
// whoami is: there is no daemon on the far side, and the caller of this verb is
// a daemon on another machine that reads its JSON.
func RunWorktree(ctx context.Context, cliMessages *clitext.Messages, hostMessages *clitext.Messages, args []string) error {
	if len(args) == 0 {
		return errWorktreeSubcommand
	}
	sub := args[0]
	input, err := parseWorktree(cliMessages, sub, args[1:])
	if err != nil {
		return err
	}
	if sub == worktreeSubMove {
		return runWorktreeMove(ctx, cliMessages, hostMessages, input)
	}
	if sub != worktreeSubMaterialize && (input.Get(worktreeParamRepo) == "" || input.Get(paramName) == "") {
		return &worktreeFlagsError{Sub: sub}
	}
	instance := input.Get(worktreeParamInstance)
	if namespacedWorktreeSub(sub) && !instanceid.Validate(instance) {
		text := cliMessages.Line(clitext.ClientLanguage(), clitext.WorktreeInstanceInvalid, clitext.Params{clitext.ParamValue: strconv.Quote(instance)})
		return &worktreeInstanceError{text: text}
	}
	return runWorktreeSub(ctx, cliMessages, hostMessages, sub, input)
}

const (
	worktreeSubCreate      = "create"
	worktreeSubPreExisting = "pre-existing"
	worktreeSubRemove      = "remove"
	worktreeSubMove        = "move"
	worktreeSubMaterialize = "materialize"
)

const (
	worktreeParamRepo     = "repo"
	worktreeParamInstance = "instance"
	worktreeParamBase     = "base"
	worktreeParamForce    = "force"
	worktreeParamWorktree = "worktree"
	worktreeParamOp       = "op"
	worktreeParamBackend  = "backend"
	worktreeParamToken    = "token"
	worktreeParamManifest = "manifest"
	worktreeParamProfile  = "profile"
	worktreeParamTarget   = "target"
	worktreeParamCopy     = "copy"
	worktreeParamMCP      = "mcp"
)

type worktreeDeclaration struct {
	values []string
	flags  []string
}

func worktreeDeclarationOf(sub string) (worktreeDeclaration, bool) {
	switch sub {
	case worktreeSubCreate:
		return worktreeDeclaration{values: []string{worktreeParamRepo, paramName, worktreeParamInstance, worktreeParamBase}}, true
	case worktreeSubPreExisting:
		return worktreeDeclaration{values: []string{worktreeParamRepo, paramName, worktreeParamInstance}}, true
	case worktreeSubRemove:
		return worktreeDeclaration{values: []string{worktreeParamRepo, paramName, worktreeParamInstance}, flags: []string{worktreeParamForce}}, true
	case worktreeSubMove:
		return worktreeDeclaration{values: []string{worktreeParamRepo, worktreeParamInstance, worktreeParamWorktree, worktreeParamOp, worktreeParamBackend, worktreeParamToken, worktreeParamManifest, worktreeParamProfile, worktreeParamTarget, worktreeParamCopy}}, true
	case worktreeSubMaterialize:
		return worktreeDeclaration{values: []string{worktreeParamWorktree}, flags: []string{worktreeParamMCP}}, true
	}
	return worktreeDeclaration{}, false
}

// IsWorktreeFacade reports whether args name a worktree subcommand that RunWorktree serves.
func IsWorktreeFacade(args []string) bool {
	if len(args) == 0 {
		return false
	}
	_, declared := worktreeDeclarationOf(args[0])
	return declared
}

func namespacedWorktreeSub(sub string) bool {
	return sub == worktreeSubCreate || sub == worktreeSubPreExisting || sub == worktreeSubRemove
}

func worktreeLeaf(sub string, declaration worktreeDeclaration) (contracts.LeafNode, error) {
	name, err := contracts.ParseName(sub)
	if err != nil {
		return contracts.LeafNode{}, err
	}
	node := contracts.Leaf(name, contracts.EffectAdmin, cli.ParseOnly).Role(contracts.RoleOperator)
	for _, param := range declaration.values {
		node = node.ValueParam(param, "", false)
	}
	for _, param := range declaration.flags {
		node = node.Param(param, "", false)
	}
	return node, nil
}

func parseWorktree(messages *clitext.Messages, sub string, args []string) (contracts.Input, error) {
	declaration, ok := worktreeDeclarationOf(sub)
	if !ok {
		return contracts.Input{}, &unknownWorktreeSubcommandError{Sub: sub}
	}
	node, err := worktreeLeaf(sub, declaration)
	if err != nil {
		return contracts.Input{}, err
	}
	return cli.ParseLeaf(messages, worktreecmd.FamilyName, sub, node, cli.BareSwitches(args, declaration.flags...))
}

func runWorktreeSub(ctx context.Context, cliMessages *clitext.Messages, hostMessages *clitext.Messages, sub string, input contracts.Input) error {
	worktrees := worktree.NewWorktreer(cliMessages, input.Get(worktreeParamInstance))
	switch sub {
	case worktreeSubCreate:
		return createWorktree(ctx, worktrees, input)
	case worktreeSubPreExisting:
		return emitJSON(map[string]bool{"preExisting": worktrees.PreExisting(ctx, input.Get(worktreeParamRepo), input.Get(paramName))})
	case worktreeSubRemove:
		return removeWorktree(ctx, worktrees, input)
	case worktreeSubMaterialize:
		if input.Bool(worktreeParamMCP) {
			return provisionWorktreeMCP(ctx, cliMessages, clitext.ClientLanguage(), input.Get(worktreeParamWorktree), os.Stdin)
		}
		return materializeWorktree(ctx, hostMessages, cliMessages, clitext.ClientLanguage(), input.Get(worktreeParamWorktree), os.Stdin)
	default:
		return &unknownWorktreeSubcommandError{Sub: sub}
	}
}

func createWorktree(ctx context.Context, wt *worktree.Worktreer, input contracts.Input) error {
	checkout, err := wt.Checkout(ctx, input.Get(worktreeParamRepo), input.Get(paramName), input.Get(worktreeParamBase))
	if err != nil {
		return err
	}
	return emitJSON(map[string]string{"path": checkout.Path, "base": checkout.Base})
}

func removeWorktree(ctx context.Context, wt *worktree.Worktreer, input contracts.Input) error {
	if err := wt.Remove(ctx, input.Get(worktreeParamRepo), input.Get(paramName), input.Bool(worktreeParamForce)); err != nil {
		return err
	}
	return emitJSON(map[string]bool{"removed": true})
}

func materializeWorktree(ctx context.Context, messages *clitext.Messages, cliMessages *clitext.Messages, lang i18n.Language, worktreePath string, src io.Reader) error {
	if worktreePath == "" {
		return errWorktreeMaterializeRequired
	}
	if err := agent.CheckProviderFiles(ctx, worktreePath); err != nil {
		return localizedMCPProfileError(cliMessages, lang, "", err)
	}
	archive, err := readArchive(messages, src, worktreePath)
	if err != nil {
		return localizeHostError(messages, cliMessages, lang, err)
	}
	settings, err := agent.PlanStagedSettings(worktreePath, archive.settings)
	if err != nil {
		return localizedMCPProfileError(cliMessages, lang, "", err)
	}
	if err := extractTar(messages, bytes.NewReader(archive.files), worktreePath); err != nil {
		return localizeHostError(messages, cliMessages, lang, err)
	}
	if err := settings.Apply(); err != nil {
		return localizedMCPProfileError(cliMessages, lang, "", err)
	}
	if err := agent.RecordProviderFiles(worktreePath); err != nil {
		return localizedMCPProfileError(cliMessages, lang, "", err)
	}
	if err := agent.EnsureGitExcludes(ctx, worktreePath); err != nil {
		return err
	}
	return emitJSON(map[string]bool{"materialized": true})
}

func provisionWorktreeMCP(ctx context.Context, cliMessages *clitext.Messages, lang i18n.Language, worktreePath string, src io.Reader) error {
	if worktreePath == "" {
		return errWorktreeMaterializeRequired
	}
	var payload mcpPayload
	if err := json.NewDecoder(src).Decode(&payload); err != nil {
		return localizedMCPProfileError(cliMessages, lang, "", agent.RedactJSONError(err))
	}
	if err := (agent.Workspaces{SelfToolsOff: payload.SelfToolsOff}).ProvisionMCP(ctx, agent.SessionWorkspace{Worktree: worktreePath, Kind: payload.Kind, Selection: agent.MCPSelection{Servers: payload.Servers}}); err != nil {
		return localizedMCPProfileError(cliMessages, lang, "", err)
	}
	return emitJSON(map[string]bool{"provisioned": true})
}

func emitJSON(v any) error {
	payload, err := json.Marshal(v)
	if err != nil {
		return err
	}
	obs.LogWriteFailure(fmt.Fprintln(os.Stdout, string(payload)))
	return nil
}
