package worktreecmd

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/worktree"
)

// Facade answers, on the machine that holds a repository, the worktree orders a daemon sends from another machine. It
// works on the file system of this machine and answers on Out in JSON. Materialize puts the agent files it reads in a
// worktree, ProvisionServers gives a worktree the MCP servers it reads, and Move runs one step of a session move, which
// acts on no worktree when NeedsNoWorktree says so of its op.
type Facade struct {
	Messages         *clitext.Messages
	ValidInstance    func(id string) bool
	In               io.Reader
	Out              io.Writer
	Materialize      func(ctx context.Context, worktree string, files io.Reader) error
	ProvisionServers func(ctx context.Context, worktree string, servers io.Reader) error
	NeedsNoWorktree  func(op string) bool
	Move             func(ctx context.Context, step MoveStep) error
}

// MoveStep is one step of a session move, as the machine that drives the move asked for it.
type MoveStep struct {
	Op       string
	Worktree string
	Backend  string
	Token    string
	Manifest string
	Profile  string
	Target   string
	Copy     string
}

const (
	facadeCreate      = "create"
	facadePreExisting = "pre-existing"
	facadeRemove      = "remove"
	facadeMove        = "move"
	facadeMaterialize = "materialize"
	facadeDropBranch  = "drop-branch"
	facadeInventory   = worktree.InventorySub
	facadeDiscard     = worktree.DiscardSub
)

const (
	paramName     = "name"
	paramInstance = "instance"
	paramStart    = "start"
	paramWorktree = "worktree"
	paramOp       = "op"
	paramBackend  = "backend"
	paramToken    = "token"
	paramManifest = "manifest"
	paramProfile  = "profile"
	paramTarget   = "target"
	paramCopy     = "copy"
	paramMCP      = "mcp"
)

type facadeOrder struct {
	values   []string
	switches []string
}

func facadeOrders() map[string]facadeOrder {
	return map[string]facadeOrder{
		facadeCreate:      {values: []string{paramRepo, paramName, paramInstance, paramBase, paramBranch}},
		facadePreExisting: {values: []string{paramRepo, paramName, paramInstance}},
		facadeRemove:      {values: []string{paramRepo, paramName, paramInstance}, switches: []string{paramForce}},
		facadeDropBranch:  {values: []string{paramRepo, paramBranch, paramStart}},
		facadeMove:        {values: []string{paramRepo, paramInstance, paramWorktree, paramOp, paramBackend, paramToken, paramManifest, paramProfile, paramTarget, paramCopy}},
		facadeMaterialize: {values: []string{paramWorktree}, switches: []string{paramMCP}},
		facadeInventory:   {values: []string{paramInstance}},
		facadeDiscard:     {values: []string{paramInstance}},
	}
}

// IsFacade reports whether args name an order of the [Facade], rather than a command of the daemon.
func IsFacade(args []string) bool {
	if len(args) == 0 {
		return false
	}
	_, declared := facadeOrders()[args[0]]
	return declared
}

// ParseFacade reads args, which start with the order they carry.
func ParseFacade(messages *clitext.Messages, args []string) (command.Input, error) {
	if len(args) == 0 {
		return command.Input{}, errFacadeOrder
	}
	order, declared := facadeOrders()[args[0]]
	if !declared {
		return command.Input{}, &UnknownOrderError{Order: args[0]}
	}
	node, err := order.leaf(args[0])
	if err != nil {
		return command.Input{}, err
	}
	return cli.ParseLeaf(messages, FamilyName, args[0], node, cli.BareSwitches(args[1:], order.switches...))
}

func (o facadeOrder) leaf(verb string) (command.LeafNode, error) {
	name, err := command.ParseName(verb)
	if err != nil {
		return command.LeafNode{}, err
	}
	node := command.Leaf(name, contracts.EffectAdmin, cli.ParseOnly).Role(contracts.RoleOperator)
	for _, param := range o.values {
		node = node.ValueParam(param, "", false)
	}
	for _, param := range o.switches {
		node = node.Param(param, "", false)
	}
	return node, nil
}

// Run answers the order args carry.
func (f Facade) Run(ctx context.Context, args []string) error {
	input, err := ParseFacade(f.Messages, args)
	if err != nil {
		return err
	}
	switch args[0] {
	case facadeMove:
		return f.move(ctx, input)
	case facadeMaterialize:
		return f.materialize(ctx, input)
	case facadeDropBranch:
		return f.dropBranch(ctx, input)
	case facadeInventory:
		return f.inventory(ctx, input)
	case facadeDiscard:
		return f.discard(ctx, input)
	default:
		return f.session(ctx, args[0], input)
	}
}

func (f Facade) move(ctx context.Context, input command.Input) error {
	step, repo, owner, path := input.Get(paramOp), input.Get(paramRepo), input.Get(paramInstance), input.Get(paramWorktree)
	onWorktree := !f.NeedsNoWorktree(step)
	if onWorktree && (repo == "" || path == "") {
		return &MissingFlagsError{Order: facadeMove}
	}
	if !f.ValidInstance(owner) {
		return &InvalidInstanceError{Instance: owner}
	}
	if onWorktree && !worktree.OwnsSessionPath(repo, owner, path) {
		return ErrForeignPath
	}
	return f.Move(ctx, MoveStep{
		Op:       step,
		Worktree: path,
		Backend:  input.Get(paramBackend),
		Token:    input.Get(paramToken),
		Manifest: input.Get(paramManifest),
		Profile:  input.Get(paramProfile),
		Target:   input.Get(paramTarget),
		Copy:     input.Get(paramCopy),
	})
}

func (f Facade) materialize(ctx context.Context, input command.Input) error {
	path := input.Get(paramWorktree)
	if path == "" {
		return errMaterializeWorktree
	}
	if input.Bool(paramMCP) {
		if err := f.ProvisionServers(ctx, path, f.In); err != nil {
			return err
		}
		return f.answer(map[string]bool{"provisioned": true})
	}
	if err := f.Materialize(ctx, path, f.In); err != nil {
		return err
	}
	return f.answer(map[string]bool{"materialized": true})
}

func (f Facade) dropBranch(ctx context.Context, input command.Input) error {
	repo := input.Get(paramRepo)
	if repo == "" {
		return &MissingFlagsError{Order: facadeDropBranch}
	}
	created := worktree.BranchCreation{Branch: input.Get(paramBranch), Start: input.Get(paramStart)}
	dropped, err := worktree.NewWorktreer(f.Messages, "").DropBranch(ctx, repo, created)
	if err != nil {
		return err
	}
	return f.answer(map[string]bool{"dropped": dropped})
}

func (f Facade) session(ctx context.Context, order string, input command.Input) error {
	repo, name, owner := input.Get(paramRepo), input.Get(paramName), input.Get(paramInstance)
	if repo == "" || name == "" {
		return &MissingFlagsError{Order: order}
	}
	if !f.ValidInstance(owner) {
		return &InvalidInstanceError{Instance: owner}
	}
	worktrees := worktree.NewWorktreer(f.Messages, owner)
	switch order {
	case facadePreExisting:
		return f.answer(map[string]bool{"preExisting": worktrees.PreExisting(ctx, repo, name)})
	case facadeRemove:
		if err := worktrees.Remove(ctx, repo, name, input.Bool(paramForce)); err != nil {
			return err
		}
		return f.answer(map[string]bool{"removed": true})
	default:
		return f.create(ctx, worktrees, input)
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

func (f Facade) create(ctx context.Context, worktrees *worktree.Worktreer, input command.Input) error {
	checkout, err := checkoutOf(ctx, worktrees, input)
	if refused, ok := errors.AsType[*worktree.RefusedError](err); ok && refused.Refusal == worktree.RefusedBranchExists {
		return f.answer(checkoutJSON{Refused: worktree.BranchExistsRefusal})
	}
	if err != nil {
		return err
	}
	reply := checkoutJSON{Path: checkout.Path, Base: checkout.Base}
	if checkout.Created.Branch != "" {
		reply.Created = &createdBranchJSON{Branch: checkout.Created.Branch, Start: checkout.Created.Start}
	}
	return f.answer(reply)
}

func checkoutOf(ctx context.Context, worktrees *worktree.Worktreer, input command.Input) (worktree.Checkout, error) {
	repo, name, base := input.Get(paramRepo), input.Get(paramName), input.Get(paramBase)
	if branch := input.Get(paramBranch); branch != "" {
		return worktrees.CheckoutBranch(ctx, repo, name, branch, base)
	}
	return worktrees.Checkout(ctx, repo, name, base)
}

func (f Facade) answer(reply any) error {
	encoded, err := json.Marshal(reply)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(f.Out, string(encoded))
	return err
}
