package host

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/localized"
	"github.com/Herrscherd/herrscher/internal/atomicfile"
)

const (
	verbPropose            = "propose"
	proposeVerbPrefix      = "propose-"
	verbProposals          = "proposals"
	verbKeep               = "keep"
	verbIgnore             = "ignore"
	paramConnectorProposal = "proposal"
	proposalsFile          = "proposals.json"
	maxWaitingProposals    = 100
)

var (
	errConnectorProposalName      = localized.NewSentinel(clitext.HostFaultConnectorProposalName, "name a proposal (see the proposals verb of its family)")
	errConnectorProposalMissing   = localized.NewSentinel(clitext.HostFaultConnectorProposalMissing, "no proposal of that identifier is waiting")
	errConnectorProposalOperation = localized.NewSentinel(clitext.HostFaultConnectorProposalOperation, "the proposal names an operation this connector does not propose")
	errConnectorProposalBusy      = localized.NewSentinel(clitext.HostFaultConnectorProposalBusy, "the proposal is being decided: try again once it is done")
	errConnectorProposalsRead     = localized.NewSentinel(clitext.HostFaultConnectorProposalsRead, "the waiting proposals cannot be read from their ledger")
	errConnectorProposalsWrite    = localized.NewSentinel(clitext.HostFaultConnectorProposalsWrite, "the waiting proposals cannot be written to their ledger")
)

type proposalsFullError struct {
	Limit int
}

func (e *proposalsFullError) Error() string {
	return fmt.Sprintf("the family already holds %d waiting proposals", e.Limit)
}

func (e *proposalsFullError) MessageKey() clitext.Key { return clitext.HostFaultConnectorProposalsFull }

func (e *proposalsFullError) MessageParams() map[string]any {
	return map[string]any{clitext.ParamCount: e.Limit}
}

type proposal struct {
	ID        string            `json:"id"`
	Operation string            `json:"operation"`
	Proposer  string            `json:"proposer,omitempty"`
	Created   string            `json:"created"`
	Target    string            `json:"target"`
	Paths     map[string]string `json:"paths,omitempty"`
	Values    map[string]string `json:"values,omitempty"`
}

func (p proposal) request() connectors.Request {
	return connectors.Request{
		Operation: p.Operation,
		Target:    p.Target,
		Paths:     nonNilValues(p.Paths),
		Values:    nonNilValues(p.Values),
		Local:     make(map[string]string),
	}
}

func nonNilValues(values map[string]string) map[string]string {
	if values == nil {
		return make(map[string]string)
	}
	return maps.Clone(values)
}

type proposalLedger struct {
	mu   sync.Mutex
	path string
}

func newProposalLedger(dir string) *proposalLedger {
	return &proposalLedger{path: filepath.Join(dir, proposalsFile)}
}

func (l *proposalLedger) add(item proposal, limit int) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	items, err := l.load()
	if err != nil {
		return err
	}
	if len(items) >= limit {
		return &proposalsFullError{Limit: limit}
	}
	return l.save(append(items, item))
}

func (l *proposalLedger) all() ([]proposal, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.load()
}

func (l *proposalLedger) find(identifier string) (proposal, bool, error) {
	items, err := l.all()
	if err != nil {
		return proposal{}, false, err
	}
	index := slices.IndexFunc(items, func(item proposal) bool { return item.ID == identifier })
	if index < 0 {
		return proposal{}, false, nil
	}
	return items[index], true, nil
}

func (l *proposalLedger) remove(identifier string) (bool, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	items, err := l.load()
	if err != nil {
		return false, err
	}
	kept := slices.DeleteFunc(slices.Clone(items), func(item proposal) bool { return item.ID == identifier })
	if len(kept) == len(items) {
		return false, nil
	}
	return true, l.save(kept)
}

func (l *proposalLedger) load() ([]proposal, error) {
	raw, err := os.ReadFile(l.path)
	if errors.Is(err, fs.ErrNotExist) {
		return []proposal{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errConnectorProposalsRead, err)
	}
	var items []proposal
	if err := json.Unmarshal(raw, &items); err != nil {
		return nil, fmt.Errorf("%w: %w", errConnectorProposalsRead, err)
	}
	if items == nil {
		items = []proposal{}
	}
	return items, nil
}

func (l *proposalLedger) save(items []proposal) error {
	raw, err := json.Marshal(items)
	if err != nil {
		return fmt.Errorf("%w: %w", errConnectorProposalsWrite, err)
	}
	if err := os.MkdirAll(filepath.Dir(l.path), operatorPostsDirMode); err != nil {
		return fmt.Errorf("%w: %w", errConnectorProposalsWrite, err)
	}
	if err := atomicfile.Write(l.path, raw, operatorPostsFileMode); err != nil {
		return fmt.Errorf("%w: %w", errConnectorProposalsWrite, err)
	}
	return nil
}

func (v *connectorVerbs) proposable() bool {
	return slices.ContainsFunc(v.connector().Operations(), func(spec contracts.OperationSpec) bool { return spec.Proposable })
}

func (v *connectorVerbs) proposedOperation(path []string) (contracts.OperationSpec, bool) {
	if len(path) != familyVerbWords || path[0] != v.family || !strings.HasPrefix(path[1], proposeVerbPrefix) {
		return contracts.OperationSpec{}, false
	}
	spec, ok := v.connector().Operation(strings.TrimPrefix(path[1], proposeVerbPrefix))
	return spec, ok && spec.Proposable
}

func (v *connectorVerbs) proposeCommand(spec contracts.OperationSpec) (contracts.Cmd, error) {
	return v.paramsBuilder(proposeVerbPrefix+spec.Name, clitext.CmdHelpConnectorPropose, spec).Do(func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
		return v.propose(ctx, spec, input)
	})
}

func (v *connectorVerbs) proposalCommands() ([]contracts.Cmd, error) {
	var decls cli.Declared
	decls.Add(contracts.New(v.family, verbProposals).Help(clitext.CmdHelpConnectorProposals).Reads().Do(v.listProposals))
	decls.Add(contracts.New(v.family, verbKeep).Help(clitext.CmdHelpConnectorKeep).
		ValueParam(paramConnectorProposal, clitext.CmdParamConnectorProposal, false).
		Do(v.keep))
	decls.Add(contracts.New(v.family, verbIgnore).Help(clitext.CmdHelpConnectorIgnore).
		ValueParam(paramConnectorProposal, clitext.CmdParamConnectorProposal, false).
		Do(v.ignore))
	return decls.Result()
}

func (v *connectorVerbs) propose(ctx context.Context, spec contracts.OperationSpec, input contracts.Input) (contracts.Result, error) {
	request, err := v.request(spec, input)
	if err != nil {
		return contracts.Result{}, err
	}
	if len(request.Local) > 0 {
		return contracts.Result{}, errConnectorLocalForbidden
	}
	caller, err := v.caller(ctx)
	if err != nil {
		return contracts.Result{}, err
	}
	if err := v.service.Admit(ctx, caller, request); err != nil {
		return contracts.Result{}, v.localizedFailure(ctx, err)
	}
	item := proposal{
		ID:        newRecordToken(),
		Operation: spec.Name,
		Proposer:  caller.Session,
		Created:   time.Now().UTC().Format(time.RFC3339),
		Target:    request.Target,
		Paths:     request.Paths,
		Values:    request.Values,
	}
	if err := v.pending.add(item, maxWaitingProposals); err != nil {
		return contracts.Result{}, v.localizedFailure(ctx, err)
	}
	return contracts.DataResult(v.text(ctx, clitext.HostConnectorProposed, clitext.Params{clitext.ParamID: item.ID, clitext.ParamInstance: request.Target})), nil
}

func (v *connectorVerbs) keep(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	identifier, err := v.proposalID(input)
	if err != nil {
		return contracts.Result{}, err
	}
	item, err := v.claim(identifier)
	if err != nil {
		return contracts.Result{}, err
	}
	defer v.release(identifier)
	spec, ok := v.connector().Operation(item.Operation)
	if !ok || !spec.Proposable {
		return contracts.Result{}, errConnectorProposalOperation
	}
	request := v.withOccupations(spec, item.request())
	caller, err := v.caller(ctx)
	if err != nil {
		return contracts.Result{}, err
	}
	result, err := v.execute(ctx, spec, request, caller, input)
	if err != nil {
		return result, err
	}
	if _, err = v.pending.remove(identifier); err != nil {
		return contracts.Result{}, err
	}
	return result, nil
}

func (v *connectorVerbs) claim(identifier string) (proposal, error) {
	v.decisions.Lock()
	defer v.decisions.Unlock()
	if _, busy := v.claimed[identifier]; busy {
		return proposal{}, errConnectorProposalBusy
	}
	item, found, err := v.pending.find(identifier)
	if err != nil {
		return proposal{}, err
	}
	if !found {
		return proposal{}, errConnectorProposalMissing
	}
	v.claimed[identifier] = struct{}{}
	return item, nil
}

func (v *connectorVerbs) release(identifier string) {
	v.decisions.Lock()
	defer v.decisions.Unlock()
	delete(v.claimed, identifier)
}

func (v *connectorVerbs) ignore(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	identifier, err := v.proposalID(input)
	if err != nil {
		return contracts.Result{}, err
	}
	v.decisions.Lock()
	defer v.decisions.Unlock()
	if _, busy := v.claimed[identifier]; busy {
		return contracts.Result{}, errConnectorProposalBusy
	}
	removed, err := v.pending.remove(identifier)
	if err != nil {
		return contracts.Result{}, err
	}
	if !removed {
		return contracts.Result{}, errConnectorProposalMissing
	}
	return contracts.DataResult(v.text(ctx, clitext.HostConnectorIgnored, clitext.Params{clitext.ParamID: identifier})), nil
}

func (v *connectorVerbs) proposalID(input contracts.Input) (string, error) {
	rest := input.Rest
	identifier, flagged := input.Lookup(paramConnectorProposal)
	if !flagged && len(rest) > 0 {
		identifier, rest = rest[0], rest[1:]
	}
	if len(rest) > 0 {
		return "", errConnectorMixedForms
	}
	identifier = strings.TrimSpace(identifier)
	if identifier == "" {
		return "", errConnectorProposalName
	}
	return identifier, nil
}

func (v *connectorVerbs) listProposals(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	items, err := v.pending.all()
	if err != nil {
		return contracts.Result{}, err
	}
	if input.JSON {
		return connectorJSON(items)
	}
	if len(items) == 0 {
		return contracts.DataResult(v.text(ctx, clitext.HostConnectorNoProposals, clitext.Params{clitext.ParamFamily: v.family})), nil
	}
	lines := make([]string, 0, len(items))
	for _, item := range items {
		lines = append(lines, proposalLine(item))
	}
	return contracts.DataResult(strings.Join(lines, "\n")), nil
}

func proposalLine(item proposal) string {
	who := item.Proposer
	if who == "" {
		who = "operator"
	}
	return fmt.Sprintf("%s  %s  %s  %s  %s", item.ID, terminalText(item.Operation), terminalText(who), terminalText(item.Target), proposalArgs(item))
}

func proposalArgs(item proposal) string {
	pairs := make(map[string]string, len(item.Paths)+len(item.Values))
	maps.Copy(pairs, item.Paths)
	maps.Copy(pairs, item.Values)
	args := make([]string, 0, len(pairs))
	for _, name := range slices.Sorted(maps.Keys(pairs)) {
		args = append(args, terminalText(name)+"="+terminalText(pairs[name]))
	}
	return strings.Join(args, " ")
}
