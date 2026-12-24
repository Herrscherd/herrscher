package connectors

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/localized"
	"github.com/Herrscherd/herrscher/internal/atomicfile"
)

const (
	proposalsFile       = "proposals.json"
	maxWaitingProposals = 100
)

var (
	// ErrProposalMissing reports an identifier no waiting proposal has.
	ErrProposalMissing = localized.NewSentinel(clitext.HostFaultConnectorProposalMissing, "no proposal of that identifier is waiting")
	// ErrProposalOperation reports a proposal of an operation its connector no longer lets a session propose.
	ErrProposalOperation = localized.NewSentinel(clitext.HostFaultConnectorProposalOperation, "the proposal names an operation this connector does not propose")
	// ErrProposalBusy reports a proposal another decision holds.
	ErrProposalBusy = localized.NewSentinel(clitext.HostFaultConnectorProposalBusy, "the proposal is being decided: try again once it is done")

	errProposalsRead  = localized.NewSentinel(clitext.HostFaultConnectorProposalsRead, "the waiting proposals cannot be read from their ledger")
	errProposalsWrite = localized.NewSentinel(clitext.HostFaultConnectorProposalsWrite, "the waiting proposals cannot be written to their ledger")
)

// ProposalsFullError reports a family that already holds as many waiting proposals as it may.
type ProposalsFullError struct {
	Limit int
}

func (e *ProposalsFullError) Error() string {
	return fmt.Sprintf("the family already holds %d waiting proposals", e.Limit)
}

// MessageKey is the catalogue key of the refusal.
func (e *ProposalsFullError) MessageKey() clitext.Key { return clitext.HostFaultConnectorProposalsFull }

// MessageParams are the values the text of the refusal takes.
func (e *ProposalsFullError) MessageParams() map[string]any {
	return map[string]any{clitext.ParamCount: e.Limit}
}

// Proposal is an operation a session asks the operator to run in its place.
type Proposal struct {
	ID        string            `json:"id"`
	Operation string            `json:"operation"`
	Proposer  string            `json:"proposer,omitempty"`
	Created   string            `json:"created"`
	Target    string            `json:"target"`
	Paths     map[string]string `json:"paths,omitempty"`
	Values    map[string]string `json:"values,omitempty"`
}

func (p Proposal) request() Request {
	return Request{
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

// Propose keeps request for the operator to decide, once caller is known to be allowed to make it. Nothing reaches the connector.
func (s Service) Propose(ctx context.Context, caller Caller, request Request) (Proposal, error) {
	if err := s.Admit(ctx, caller, request); err != nil {
		return Proposal{}, err
	}
	item := Proposal{
		ID:        rand.Text(),
		Operation: request.Operation,
		Proposer:  caller.Session,
		Created:   time.Now().UTC().Format(time.RFC3339),
		Target:    request.Target,
		Paths:     request.Paths,
		Values:    request.Values,
	}
	return item, s.proposals.add(item)
}

// Proposals lists the proposals waiting for the operator, the oldest first.
func (s Service) Proposals() ([]Proposal, error) { return s.proposals.all() }

// Decide hands the waiting proposal of that identifier to run and removes it once run succeeds. No other decision takes the proposal meanwhile.
func (s Service) Decide(identifier string, run func(spec contracts.OperationSpec, request Request) error) error {
	item, err := s.proposals.claim(identifier)
	if err != nil {
		return err
	}
	defer s.proposals.release(identifier)
	spec, declared := s.connector.Operation(item.Operation)
	if !declared || !spec.Proposable {
		return ErrProposalOperation
	}
	if err := run(spec, item.request()); err != nil {
		return err
	}
	_, err = s.proposals.remove(identifier)
	return err
}

// Ignore removes the waiting proposal of that identifier and runs nothing.
func (s Service) Ignore(identifier string) error { return s.proposals.ignore(identifier) }

type proposalLedger struct {
	decisions sync.Mutex
	claimed   map[string]struct{}
	mu        sync.Mutex
	path      string
}

func newProposalLedger(dir string) *proposalLedger {
	return &proposalLedger{path: filepath.Join(dir, proposalsFile), claimed: make(map[string]struct{})}
}

func (l *proposalLedger) claim(identifier string) (Proposal, error) {
	l.decisions.Lock()
	defer l.decisions.Unlock()
	if _, busy := l.claimed[identifier]; busy {
		return Proposal{}, ErrProposalBusy
	}
	items, err := l.all()
	if err != nil {
		return Proposal{}, err
	}
	index := slices.IndexFunc(items, func(item Proposal) bool { return item.ID == identifier })
	if index < 0 {
		return Proposal{}, ErrProposalMissing
	}
	l.claimed[identifier] = struct{}{}
	return items[index], nil
}

func (l *proposalLedger) release(identifier string) {
	l.decisions.Lock()
	defer l.decisions.Unlock()
	delete(l.claimed, identifier)
}

func (l *proposalLedger) ignore(identifier string) error {
	l.decisions.Lock()
	defer l.decisions.Unlock()
	if _, busy := l.claimed[identifier]; busy {
		return ErrProposalBusy
	}
	removed, err := l.remove(identifier)
	if err != nil {
		return err
	}
	if !removed {
		return ErrProposalMissing
	}
	return nil
}

func (l *proposalLedger) add(item Proposal) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	items, err := l.load()
	if err != nil {
		return err
	}
	if len(items) >= maxWaitingProposals {
		return &ProposalsFullError{Limit: maxWaitingProposals}
	}
	return l.save(append(items, item))
}

func (l *proposalLedger) all() ([]Proposal, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.load()
}

func (l *proposalLedger) remove(identifier string) (bool, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	items, err := l.load()
	if err != nil {
		return false, err
	}
	kept := slices.DeleteFunc(slices.Clone(items), func(item Proposal) bool { return item.ID == identifier })
	if len(kept) == len(items) {
		return false, nil
	}
	return true, l.save(kept)
}

func (l *proposalLedger) load() ([]Proposal, error) {
	raw, err := os.ReadFile(l.path)
	if errors.Is(err, fs.ErrNotExist) {
		return []Proposal{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errProposalsRead, err)
	}
	var items []Proposal
	if err := json.Unmarshal(raw, &items); err != nil {
		return nil, fmt.Errorf("%w: %w", errProposalsRead, err)
	}
	if items == nil {
		items = []Proposal{}
	}
	return items, nil
}

func (l *proposalLedger) save(items []Proposal) error {
	raw, err := json.Marshal(items)
	if err != nil {
		return fmt.Errorf("%w: %w", errProposalsWrite, err)
	}
	if err := os.MkdirAll(filepath.Dir(l.path), dirMode); err != nil {
		return fmt.Errorf("%w: %w", errProposalsWrite, err)
	}
	if err := atomicfile.Write(l.path, raw, fileMode); err != nil {
		return fmt.Errorf("%w: %w", errProposalsWrite, err)
	}
	return nil
}
