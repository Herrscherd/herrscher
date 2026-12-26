package host

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/instance"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/redact"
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
func RunWorktree(ctx context.Context, messages *clitext.Messages, args []string) error {
	if len(args) == 0 {
		return errWorktreeSubcommand
	}
	sub := args[0]
	input, err := parseWorktree(messages, sub, args[1:])
	if err != nil {
		return err
	}
	if sub == worktreeSubMove {
		return runWorktreeMove(ctx, messages, input)
	}
	needsRepo := sub != worktreeSubMaterialize && !readsRequest(sub)
	needsName := worktreeNamed(sub)
	if (needsRepo && input.Get(worktreeParamRepo) == "") || (needsName && input.Get(paramName) == "") {
		return &worktreeFlagsError{Sub: sub}
	}
	instID := input.Get(worktreeParamInstance)
	if namespacedWorktreeSub(sub) && !instance.ValidID(instID) {
		text := messages.Line(clitext.ClientLanguage(), clitext.WorktreeInstanceInvalid, clitext.Params{clitext.ParamValue: strconv.Quote(instID)})
		return &worktreeInstanceError{text: text}
	}
	return runWorktreeSub(ctx, messages, sub, input)
}

const (
	worktreeSubCreate      = "create"
	worktreeSubPreExisting = "pre-existing"
	worktreeSubRemove      = "remove"
	worktreeSubMove        = "move"
	worktreeSubMaterialize = "materialize"
	worktreeSubDropBranch  = "drop-branch"
	worktreeSubInventory   = worktree.InventorySub
	worktreeSubDiscard     = worktree.DiscardSub
)

const (
	worktreeParamRepo     = "repo"
	worktreeParamInstance = "instance"
	worktreeParamBase     = "base"
	worktreeParamBranch   = "branch"
	worktreeParamStart    = "start"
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
		return worktreeDeclaration{values: []string{worktreeParamRepo, paramName, worktreeParamInstance, worktreeParamBase, worktreeParamBranch}}, true
	case worktreeSubPreExisting:
		return worktreeDeclaration{values: []string{worktreeParamRepo, paramName, worktreeParamInstance}}, true
	case worktreeSubRemove:
		return worktreeDeclaration{values: []string{worktreeParamRepo, paramName, worktreeParamInstance}, flags: []string{worktreeParamForce}}, true
	case worktreeSubDropBranch:
		return worktreeDeclaration{values: []string{worktreeParamRepo, worktreeParamBranch, worktreeParamStart}}, true
	case worktreeSubMove:
		return worktreeDeclaration{values: []string{worktreeParamRepo, worktreeParamInstance, worktreeParamWorktree, worktreeParamOp, worktreeParamBackend, worktreeParamToken, worktreeParamManifest, worktreeParamProfile, worktreeParamTarget, worktreeParamCopy}}, true
	case worktreeSubMaterialize:
		return worktreeDeclaration{values: []string{worktreeParamWorktree}, flags: []string{worktreeParamMCP}}, true
	case worktreeSubInventory, worktreeSubDiscard:
		return worktreeDeclaration{values: []string{worktreeParamInstance}}, true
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

func readsRequest(sub string) bool {
	return sub == worktreeSubInventory || sub == worktreeSubDiscard
}

func worktreeNamed(sub string) bool {
	return sub != worktreeSubMaterialize && sub != worktreeSubDropBranch && !readsRequest(sub)
}

func namespacedWorktreeSub(sub string) bool {
	return sub == worktreeSubCreate || sub == worktreeSubPreExisting || sub == worktreeSubRemove || readsRequest(sub)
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

func runWorktreeSub(ctx context.Context, messages *clitext.Messages, sub string, input contracts.Input) error {
	worktrees := worktree.NewWorktreer(messages, input.Get(worktreeParamInstance))
	switch sub {
	case worktreeSubCreate:
		return createWorktree(ctx, worktrees, input)
	case worktreeSubPreExisting:
		return emitJSON(map[string]bool{"preExisting": worktrees.PreExisting(ctx, input.Get(worktreeParamRepo), input.Get(paramName))})
	case worktreeSubRemove:
		return removeWorktree(ctx, worktrees, input)
	case worktreeSubDropBranch:
		created := worktree.BranchCreation{Branch: input.Get(worktreeParamBranch), Start: input.Get(worktreeParamStart)}
		dropped, err := worktrees.DropBranch(ctx, input.Get(worktreeParamRepo), created)
		if err != nil {
			return err
		}
		return emitJSON(map[string]bool{"dropped": dropped})
	case worktreeSubInventory:
		return inventoryWorktrees(ctx, messages, input.Get(worktreeParamInstance), os.Stdin, os.Stdout)
	case worktreeSubDiscard:
		return discardWorktree(ctx, messages, input.Get(worktreeParamInstance), os.Stdin, os.Stdout)
	case worktreeSubMaterialize:
		if input.Bool(worktreeParamMCP) {
			return provisionWorktreeMCP(ctx, messages, clitext.ClientLanguage(), input.Get(worktreeParamWorktree), os.Stdin)
		}
		return materializeWorktree(ctx, messages, clitext.ClientLanguage(), input.Get(worktreeParamWorktree), os.Stdin)
	default:
		return &unknownWorktreeSubcommandError{Sub: sub}
	}
}

type createdBranchJSON struct {
	Branch string `json:"branch"`
	Start  string `json:"start"`
}

type checkoutJSON struct {
	Path    string             `json:"path"`
	Base    string             `json:"base"`
	Refused string             `json:"refused,omitempty"`
	Created *createdBranchJSON `json:"created,omitempty"`
}

func createWorktree(ctx context.Context, wt *worktree.Worktreer, input contracts.Input) error {
	checkout, err := checkoutOf(ctx, wt, input)
	if refused, ok := errors.AsType[*worktree.RefusedError](err); ok && refused.Refusal == worktree.RefusedBranchExists {
		return emitJSON(checkoutJSON{Refused: worktree.BranchExistsRefusal})
	}
	if err != nil {
		return err
	}
	reply := checkoutJSON{Path: checkout.Path, Base: checkout.Base}
	if checkout.Created.Branch != "" {
		reply.Created = &createdBranchJSON{Branch: checkout.Created.Branch, Start: checkout.Created.Start}
	}
	return emitJSON(reply)
}

func checkoutOf(ctx context.Context, worktrees *worktree.Worktreer, input contracts.Input) (worktree.Checkout, error) {
	repo, name, base := input.Get(worktreeParamRepo), input.Get(paramName), input.Get(worktreeParamBase)
	if branch := input.Get(worktreeParamBranch); branch != "" {
		return worktrees.CheckoutBranch(ctx, repo, name, branch, base)
	}
	return worktrees.Checkout(ctx, repo, name, base)
}

func removeWorktree(ctx context.Context, wt *worktree.Worktreer, input contracts.Input) error {
	if err := wt.Remove(ctx, input.Get(worktreeParamRepo), input.Get(paramName), input.Bool(worktreeParamForce)); err != nil {
		return err
	}
	return emitJSON(map[string]bool{"removed": true})
}

func materializeWorktree(ctx context.Context, messages *clitext.Messages, lang i18n.Language, worktreePath string, src io.Reader) error {
	if worktreePath == "" {
		return errWorktreeMaterializeRequired
	}
	if err := agent.CheckProviderFiles(ctx, worktreePath); err != nil {
		return localizedMCPProfileError(messages, lang, "", err)
	}
	archive, err := readArchive(messages, src, worktreePath)
	if err != nil {
		return LocalizeError(messages, lang, err)
	}
	settings, err := agent.PlanStagedSettings(worktreePath, archive.settings)
	if err != nil {
		return localizedMCPProfileError(messages, lang, "", err)
	}
	if err := extractTar(messages, bytes.NewReader(archive.files), worktreePath); err != nil {
		return LocalizeError(messages, lang, err)
	}
	if err := settings.Apply(); err != nil {
		return localizedMCPProfileError(messages, lang, "", err)
	}
	if err := agent.RecordProviderFiles(worktreePath); err != nil {
		return localizedMCPProfileError(messages, lang, "", err)
	}
	if err := agent.EnsureGitExcludes(ctx, worktreePath); err != nil {
		return err
	}
	return emitJSON(map[string]bool{"materialized": true})
}

func provisionWorktreeMCP(ctx context.Context, messages *clitext.Messages, lang i18n.Language, worktreePath string, src io.Reader) error {
	if worktreePath == "" {
		return errWorktreeMaterializeRequired
	}
	var payload mcpPayload
	if err := json.NewDecoder(src).Decode(&payload); err != nil {
		return localizedMCPProfileError(messages, lang, "", redact.JSONError(err))
	}
	if err := sessionWorkspaces(payload.SelfToolsOff).ProvisionMCP(ctx, agent.SessionWorkspace{Worktree: worktreePath, Kind: payload.Kind, Selection: agent.MCPSelection{Servers: payload.Servers}}); err != nil {
		return localizedMCPProfileError(messages, lang, "", err)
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
