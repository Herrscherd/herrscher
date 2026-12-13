package host

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/keyproxy"
)

const accessPickPrefix = "herrscher-access:"

const accessLevel = contracts.LevelRead

type accessScope uint8

const (
	accessOnce accessScope = iota + 1
	accessAlways
	accessDeny
)

func accessScopes() []accessScope {
	return []accessScope{accessOnce, accessAlways, accessDeny}
}

func (s accessScope) String() string {
	switch s {
	case accessOnce:
		return "once"
	case accessAlways:
		return "always"
	case accessDeny:
		return "deny"
	}
	return ""
}

func accessScopeNamed(word string) (accessScope, bool) {
	for _, scope := range accessScopes() {
		if scope.String() == word {
			return scope, true
		}
	}
	return 0, false
}

type accessRequest struct {
	id         string
	connection string
	person     string
	owner      string
	answer     chan accessScope
}

type accessKey struct {
	connection string
	person     string
}

type accessTable struct {
	mu      sync.Mutex
	pending map[string]*accessRequest
	granted map[accessKey]bool
}

func newAccessTable() *accessTable {
	return &accessTable{pending: make(map[string]*accessRequest), granted: make(map[accessKey]bool)}
}

func (t *accessTable) add(req *accessRequest) func() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.pending[req.id] = req
	return func() {
		t.mu.Lock()
		defer t.mu.Unlock()
		delete(t.pending, req.id)
	}
}

func (t *accessTable) lookup(requestID string) (*accessRequest, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	req, ok := t.pending[requestID]
	return req, ok
}

func (t *accessTable) settle(req *accessRequest, scope accessScope) bool {
	select {
	case req.answer <- scope:
		return true
	default:
		return false
	}
}

func (t *accessTable) grant(connection, person string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.granted[accessKey{connection: connection, person: person}] = true
}

func (t *accessTable) takeGrant(connection, person string) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	key := accessKey{connection: connection, person: person}
	if !t.granted[key] {
		return false
	}
	delete(t.granted, key)
	return true
}

func (s *sessionTable) ownerDriver(store *state.State, owner string) *sessionDriver {
	s.mu.Lock()
	names := make([]string, 0, len(s.m))
	for name := range s.m {
		names = append(names, name)
	}
	s.mu.Unlock()
	for _, name := range names {
		if store.PersonOfSession(name) == owner {
			return s.lookup(name)
		}
	}
	return nil
}

func (s *sessionTable) askAccess(ctx context.Context, store *state.State, connection, person string, wait time.Duration) (accessScope, error) {
	if s == nil || s.access == nil || store == nil {
		return 0, errAccessUnanswered
	}
	owner := store.ConnectionOwner(connection)
	driver := s.ownerDriver(store, owner)
	if owner == "" || driver == nil {
		return 0, errAccessUnanswered
	}
	req := &accessRequest{id: newApprovalID(), connection: connection, person: person, owner: owner, answer: make(chan accessScope, 1)}
	release := s.access.add(req)
	defer release()
	driver.askAccess(ctx, req)
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case scope := <-req.answer:
		return scope, nil
	case <-timer.C:
		return 0, errAccessUnanswered
	case <-ctx.Done():
		return 0, errAccessUnanswered
	}
}

func (d *sessionDriver) askAccess(ctx context.Context, req *accessRequest) {
	prompt := d.hostText("access.prompt", map[string]any{clitext.ParamPerson: req.person, clitext.ParamConnection: req.connection})
	opts := accessChoices(req.id)
	for _, gateway := range d.gateways {
		d.announceApproval(ctx, gateway, nil, prompt, "", opts)
	}
}

func accessChoices(requestID string) []contracts.Choice {
	scopes := accessScopes()
	choices := make([]contracts.Choice, 0, len(scopes))
	for _, scope := range scopes {
		choices = append(choices, contracts.Choice{Label: scope.String(), Value: accessPickPrefix + requestID + ":" + scope.String()})
	}
	return choices
}

func parseAccessPick(value string) (string, accessScope, bool) {
	rest, prefixed := strings.CutPrefix(value, accessPickPrefix)
	requestID, word, ok := strings.Cut(rest, ":")
	if !prefixed || !ok {
		return "", 0, false
	}
	scope, known := accessScopeNamed(word)
	return requestID, scope, known
}

func answerAccessPick(ctx context.Context, store *state.State, table *accessTable, value string) error {
	requestID, scope, ok := parseAccessPick(value)
	if !ok {
		return errNoPendingChoice
	}
	req, pending := table.lookup(requestID)
	if !pending {
		return errNoPendingChoice
	}
	if err := requireManage(ctx, store, req.connection); err != nil {
		return errAccessNotOwner
	}
	if !table.settle(req, scope) {
		return errNoPendingChoice
	}
	return nil
}

type leaseMemo struct {
	ready bool
	lease keyproxy.Lease
	err   error
}

func accessLease(ctx context.Context, req BackendRequest) (keyproxy.Lease, error) {
	ledger := req.Shares
	if ledger == nil || ledger.sessions == nil || ledger.sessions.access == nil {
		return keyproxy.Lease{}, errConnectionNotShared
	}
	person := req.Person
	if person == "" {
		person = state.LocalPersonID
	}
	if ledger.sessions.access.takeGrant(req.Connection, person) {
		return sharedLease(req), nil
	}
	scope, err := ledger.sessions.askAccess(ctx, ledger.store, req.Connection, person, state.DefaultApprovalWait)
	if err != nil {
		return keyproxy.Lease{}, err
	}
	if scope == accessDeny {
		return keyproxy.Lease{}, errAccessDenied
	}
	if scope == accessAlways {
		if err := putAccessShare(ledger.store, req.Connection, person, state.ShareOriginAlways); err != nil {
			return keyproxy.Lease{}, err
		}
	}
	return sharedLease(req), nil
}

func sharedLease(req BackendRequest) keyproxy.Lease {
	return keyproxy.Lease{
		Connection: req.Connection,
		Session:    req.Session,
		Person:     req.Person,
		Level:      accessLevel,
		TTL:        relayLeaseTTL,
	}
}

func putAccessShare(store *state.State, connection, person, origin string) error {
	owner := store.ConnectionOwner(connection)
	share := state.Share{
		Connection: connection,
		Kind:       state.ShareToPerson,
		Target:     person,
		Level:      string(accessLevel),
		Origin:     origin,
		GrantedBy:  owner,
		CreatedAt:  time.Now(),
	}
	return store.PutShare(share, func() (map[string]bool, error) {
		return map[string]bool{connection: true}, nil
	})
}

func connectionRequestVerb(cliMessages *clitext.Messages, lang languageSource, store *state.State, sessions *sessionTable) contracts.Cmd {
	return contracts.New("connection", "request").
		Help(clitext.CmdHelpConnectionRequest).
		ValueParam(connRefParam, clitext.CmdParamConnectionRef, false).
		Do(func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
			return cli.Data(requestConnection(ctx, cliMessages, lang(), store, sessions, input))
		})
}

func requestConnection(ctx context.Context, cliMessages *clitext.Messages, lang i18n.Language, store *state.State, sessions *sessionTable, input contracts.Input) (string, error) {
	connID, err := connectionOperands(input)
	if err != nil {
		return "", err
	}
	person := personOf(store, principalOf(ctx))
	if person == "" {
		person = state.LocalPersonID
	}
	if store.ConnectionOwner(connID) == person {
		return replyText(cliMessages, lang).Text(clitext.HostConnectionAccessHeld, clitext.Params{clitext.ParamPerson: person, clitext.ParamConnection: connID}), nil
	}
	if _, held := store.ShareOf(connID, person); held {
		return replyText(cliMessages, lang).Text(clitext.HostConnectionAccessHeld, clitext.Params{clitext.ParamPerson: person, clitext.ParamConnection: connID}), nil
	}
	scope, err := sessions.askAccess(ctx, store, connID, person, state.DefaultApprovalWait)
	if err != nil {
		return "", err
	}
	switch scope {
	case accessOnce:
		sessions.access.grant(connID, person)
		return replyText(cliMessages, lang).Text(clitext.HostConnectionAccessOnce, clitext.Params{clitext.ParamPerson: person, clitext.ParamConnection: connID}), nil
	case accessAlways:
		if err := putAccessShare(store, connID, person, state.ShareOriginChat); err != nil {
			return "", err
		}
		return replyText(cliMessages, lang).Text(clitext.HostConnectionAccessAlways, clitext.Params{clitext.ParamPerson: person, clitext.ParamConnection: connID}), nil
	case accessDeny:
		return "", errAccessDenied
	}
	return "", errAccessDenied
}

var (
	errAccessUnanswered = errors.New("herrscher: nobody answered the access question for this connection, so it stays unshared")
	errAccessDenied     = errors.New("herrscher: the owner of this connection refused to share it")
	errAccessNotOwner   = errors.New("herrscher: only the owner of this connection answers its access question")
)
