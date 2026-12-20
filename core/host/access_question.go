package host

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/declaration"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/keyproxy"
	"github.com/Herrscherd/herrscher/core/localized"
)

const accessPickPrefix = "herrscher-access:"

const verbPick = "pick"

const accessLevel = contracts.LevelRead

const (
	accessQuestionTTL = 24 * time.Hour
	accessOnceTTL     = time.Hour
	accessDenyTTL     = 24 * time.Hour
	accessTool        = "access"
)

var (
	errAccessAsked            = localized.NewSentinel(clitext.HostFaultAccessAsked, "herrscher: an access question was sent to the owner of this connection: try again once they answer")
	errAccessDenied           = localized.NewSentinel(clitext.HostFaultAccessDenied, "herrscher: the owner of this connection refused to share it: the question is not asked again for a day")
	errAccessNotOwner         = localized.NewSentinel(clitext.HostFaultAccessNotOwner, "herrscher: only the owner of this connection, or a holder of the manage right, answers its access question")
	errAccessSessionScope     = localized.NewSentinel(clitext.HostFaultAccessSession, "herrscher: --session does not apply to an access question: answer it with allow, allow --always or deny")
	errConnectionRequestLevel = localized.NewSentinel(clitext.HostFaultConnectionLevelUnknown, "herrscher: unknown level for this connection")
)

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

func accessScopeOf(scope approvalScope) (accessScope, error) {
	switch scope {
	case scopeOnce:
		return accessOnce, nil
	case scopeAlways:
		return accessAlways, nil
	case scopeDeny:
		return accessDeny, nil
	case scopeSession:
		return 0, errAccessSessionScope
	}
	return 0, errAccessSessionScope
}

type accessQuestion struct {
	id         string
	connection string
	person     string
	level      contracts.Level
	origin     string
	owner      string
	session    string
	asked      time.Time
	expires    time.Time
}

type accessTable struct {
	mu        sync.Mutex
	clock     func() time.Time
	questions map[string]*accessQuestion
}

func newAccessTable() *accessTable {
	return &accessTable{clock: time.Now, questions: make(map[string]*accessQuestion)}
}

func (t *accessTable) now() time.Time {
	return t.clock()
}

func (t *accessTable) open(question *accessQuestion) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.pruneLocked()
	for _, held := range t.questions {
		if held.connection == question.connection && held.person == question.person && held.level == question.level {
			return false
		}
	}
	t.questions[question.id] = question
	return true
}

func (t *accessTable) has(questionID string) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.pruneLocked()
	_, ok := t.questions[questionID]
	return ok
}

func (t *accessTable) take(questionID string) (*accessQuestion, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.pruneLocked()
	question, ok := t.questions[questionID]
	if !ok {
		return nil, false
	}
	delete(t.questions, questionID)
	return question, true
}

func (t *accessTable) restore(question *accessQuestion) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.questions[question.id] = question
}

func (t *accessTable) pending() []*accessQuestion {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.pruneLocked()
	out := make([]*accessQuestion, 0, len(t.questions))
	for _, question := range t.questions {
		out = append(out, question)
	}
	return out
}

func (t *accessTable) pruneLocked() {
	now := t.clock()
	for questionID, question := range t.questions {
		if !now.Before(question.expires) {
			delete(t.questions, questionID)
		}
	}
}

func (s *sessionTable) ownerDriver(store *state.State, approvers []string) (string, *sessionDriver) {
	s.mu.Lock()
	names := make([]string, 0, len(s.m))
	drivers := make(map[string]*sessionDriver, len(s.m))
	for name, driver := range s.m {
		names = append(names, name)
		drivers[name] = driver
	}
	s.mu.Unlock()
	slices.Sort(names)
	var chosen string
	var chosenAt time.Time
	for _, name := range names {
		if !slices.Contains(approvers, store.PersonOfSession(name)) {
			continue
		}
		activeAt := s.lastActivity(name)
		if chosen == "" || activeAt.After(chosenAt) {
			chosen, chosenAt = name, activeAt
		}
	}
	return chosen, drivers[chosen]
}

func (s *sessionTable) lastActivity(name string) time.Time {
	if s.transcriptTs == nil {
		return time.Time{}
	}
	parsed, err := time.Parse(time.RFC3339Nano, s.transcriptTs(name))
	if err != nil {
		return time.Time{}
	}
	return parsed
}

func (s *sessionTable) askAccess(ctx context.Context, store *state.State, connection, person string, level contracts.Level, origin string) error {
	if s == nil || s.access == nil || store == nil {
		return errConnectionNotShared
	}
	owner := store.ConnectionOwner(connection)
	session, driver := s.ownerDriver(store, store.ConnectionApprovers(connection))
	now := s.access.now()
	question := &accessQuestion{
		id:         newApprovalID(),
		connection: connection,
		person:     person,
		level:      level,
		origin:     origin,
		owner:      owner,
		session:    session,
		asked:      now,
		expires:    now.Add(accessQuestionTTL),
	}
	if s.access.open(question) && driver != nil {
		go driver.askAccess(context.WithoutCancel(ctx), question)
	}
	return errAccessAsked
}

func (d *sessionDriver) askAccess(ctx context.Context, question *accessQuestion) {
	prompt := d.hostText(msgAccessPrompt, map[string]any{clitext.ParamPerson: question.person, clitext.ParamConnection: question.connection})
	hint := d.hostText(msgApprovalHint, map[string]any{commandParam: "approve allow|deny " + question.id, "Help": "approve --help"})
	events := []contracts.Event{
		{T: eventwire.EventApproval, Value: question.id, Text: question.expires.UTC().Format(time.RFC3339)},
		{T: eventwire.EventApprovalSubject, Value: question.id, Text: question.connection + " " + question.person},
	}
	d.publishApproval(events)
	opts := accessChoices(question.id)
	for _, gateway := range d.boundGateways() {
		d.announceApproval(ctx, gateway, nil, prompt, hint, opts)
	}
}

func accessChoices(questionID string) []contracts.Choice {
	scopes := accessScopes()
	choices := make([]contracts.Choice, 0, len(scopes))
	for _, scope := range scopes {
		choices = append(choices, contracts.Choice{Label: scope.String(), Value: accessPickPrefix + questionID + ":" + scope.String()})
	}
	return choices
}

func parseAccessPick(value string) (string, accessScope, bool) {
	rest, prefixed := strings.CutPrefix(value, accessPickPrefix)
	questionID, word, ok := strings.Cut(rest, ":")
	if !prefixed || !ok {
		return "", 0, false
	}
	scope, known := accessScopeNamed(word)
	return questionID, scope, known
}

func answerAccessPick(ctx context.Context, store *state.State, sessions *sessionTable, value string) error {
	questionID, scope, ok := parseAccessPick(value)
	if !ok {
		return errNoPendingChoice
	}
	return answerAccessQuestion(ctx, store, sessions, questionID, scope)
}

func answerAccessQuestion(ctx context.Context, store *state.State, sessions *sessionTable, questionID string, scope accessScope) error {
	if sessions == nil || sessions.access == nil || store == nil {
		return errNoPendingChoice
	}
	question, taken := sessions.access.take(questionID)
	if !taken {
		return errNoPendingChoice
	}
	answered := false
	defer func() {
		if !answered {
			sessions.access.restore(question)
		}
	}()
	if err := requireManage(ctx, store, question.connection); err != nil {
		if errors.Is(err, errConnectionRight) {
			return errAccessNotOwner
		}
		return err
	}
	if err := applyAccessAnswer(ctx, store, sessions, question, scope); err != nil {
		return err
	}
	answered = true
	answerPublisher(sessions, question.session, questionID)(scope.String())
	return nil
}

func applyAccessAnswer(ctx context.Context, store *state.State, sessions *sessionTable, question *accessQuestion, scope accessScope) error {
	now := sessions.access.now()
	switch scope {
	case accessOnce:
		return store.PutAccessGrant(state.AccessGrant{Connection: question.connection, Person: question.person, Kind: state.AccessGrantOnce, Level: question.level, Expires: now.Add(accessOnceTTL)}, now)
	case accessAlways:
		grantor, err := grantorOf(ctx, store)
		if err != nil {
			return err
		}
		return putAccessShare(store, sessions.liveness, shareOffer{connection: question.connection, person: question.person, level: question.level, origin: question.origin, grantedBy: grantor, at: now})
	case accessDeny:
		if err := store.PutAccessGrant(state.AccessGrant{Connection: question.connection, Person: question.person, Kind: state.AccessGrantDenied, Expires: now.Add(accessDenyTTL)}, now); err != nil {
			return err
		}
		sessions.relay.revokePerson(question.connection, question.person)
		return nil
	}
	return errNoPendingChoice
}

func tokenLeaseLevel(req BackendRequest, vendor string) contracts.Level {
	_, upstreamDeclared := declaration.UpstreamOf(vendor)
	_, routed := declaration.Gateway(vendor)
	if req.Keys == nil || !upstreamDeclared || !routed {
		return contracts.LevelAdmin
	}
	return accessLevel
}

type leaseMemo struct {
	ready  bool
	lease  heldLease
	err    error
	refund func() error
}

func (req BackendRequest) keepOnceGrant(refund func() error) {
	if req.leases != nil {
		req.leases.refund = refund
	}
}

func (req BackendRequest) refundOnceGrant() error {
	if req.leases == nil || req.leases.refund == nil {
		return nil
	}
	refund := req.leases.refund
	req.leases.refund = nil
	return refund()
}

func accessLease(ctx context.Context, req BackendRequest, level contracts.Level) (heldLease, error) {
	ledger := req.Shares
	if ledger == nil || ledger.sessions == nil || ledger.sessions.access == nil || ledger.store == nil {
		return heldLease{}, errConnectionNotShared
	}
	person := req.Person
	if person == "" {
		return heldLease{}, state.ErrCallerUnlinked
	}
	if !ledger.store.RightOn(req.Connection, person).Kept {
		return heldLease{}, errConnectionNotShared
	}
	now := ledger.sessions.access.now()
	grant, spent, err := ledger.store.TakeOnceGrant(req.Connection, person, level, now)
	if err != nil {
		return heldLease{}, err
	}
	if spent {
		req.keepOnceGrant(func() error {
			return ledger.store.RestoreOnceGrant(grant, ledger.sessions.access.now())
		})
		return heldLease{
			Lease: sharedLease(req, level),
			stillHeld: func() bool {
				return ledger.store.RightOn(req.Connection, person).Kept && !ledger.store.AccessDenied(req.Connection, person, ledger.sessions.access.now())
			},
		}, nil
	}
	if ledger.store.AccessDenied(req.Connection, person, now) {
		return heldLease{}, errAccessDenied
	}
	return heldLease{}, ledger.sessions.askAccess(ctx, ledger.store, req.Connection, person, level, state.ShareOriginAlways)
}

func sharedLease(req BackendRequest, level contracts.Level) keyproxy.Lease {
	return keyproxy.Lease{
		Connection: req.Connection,
		Session:    req.Session,
		Person:     req.Person,
		Level:      level,
		TTL:        relayLeaseTTL,
	}
}

type shareOffer struct {
	connection string
	person     string
	level      contracts.Level
	origin     string
	grantedBy  string
	at         time.Time
}

func putAccessShare(store *state.State, live func() (map[string]bool, error), offer shareOffer) error {
	if live == nil {
		return state.ErrConnectionUnknown
	}
	share := state.Share{
		Connection: offer.connection,
		Kind:       state.ShareToPerson,
		Target:     offer.person,
		Level:      offer.level,
		Origin:     offer.origin,
		GrantedBy:  offer.grantedBy,
		CreatedAt:  offer.at,
	}
	return store.PutShare(share, live)
}

func connectionRequestVerb(messages *hostMessages, cliMessages *clitext.Messages, lang languageSource, store *state.State, catalog connectionCatalog, sessions *sessionTable) (contracts.Cmd, error) {
	return contracts.New("connection", "request").Access("connection", contracts.LevelSend).
		Help(clitext.CmdHelpConnectionRequest).
		ValueParam(connRefParam, clitext.CmdParamConnectionRef, false).
		ValueParam(connAccessParam, clitext.CmdParamConnectionAccess, false).
		Do(func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
			return cli.Data(requestConnection(ctx, messages, cliMessages, lang(), store, catalog, sessions, input))
		})
}

func requestConnection(ctx context.Context, messages *hostMessages, cliMessages *clitext.Messages, lang i18n.Language, store *state.State, catalog connectionCatalog, sessions *sessionTable, input contracts.Input) (string, error) {
	connID, err := connectionOperands(input)
	if err != nil {
		return "", err
	}
	entries, err := connectionsOf(messages, catalog, store)
	if err != nil {
		return "", err
	}
	if _, known := findConnection(entries, connID); !known {
		return "", connectionStoreError(messages, state.ErrConnectionUnknown, connID)
	}
	level, err := requestLevelOf(cliMessages, input)
	if err != nil {
		return "", err
	}
	person, err := requiredPersonOf(store, principalOf(ctx))
	if err != nil {
		return "", err
	}
	params := clitext.Params{clitext.ParamPerson: person, clitext.ParamConnection: connID}
	right := store.RightOn(connID, person)
	if !right.Kept {
		return "", state.ErrConnectionNotMember
	}
	if right.Holds || right.Shared {
		return replyText(cliMessages, lang).Text(clitext.HostConnectionAccessHeld, params), nil
	}
	if store.AccessDenied(connID, person, sessions.accessNow()) {
		return "", errAccessDenied
	}
	if err := sessions.askAccess(ctx, store, connID, person, level, state.ShareOriginChat); err != nil && !errors.Is(err, errAccessAsked) {
		return "", err
	}
	return replyText(cliMessages, lang).Text(clitext.HostConnectionAccessAsked, params), nil
}

func requestLevelOf(cliMessages *clitext.Messages, input contracts.Input) (contracts.Level, error) {
	raw := strings.TrimSpace(input.Get(connAccessParam))
	if raw == "" {
		return accessLevel, nil
	}
	if level, err := contracts.ParseLevel(raw); err == nil {
		return level, nil
	}
	return 0, &cliKeyError{messages: cliMessages, key: clitext.HostFaultConnectionRequestLevel, params: clitext.Params{clitext.ParamChoices: clitext.Choices(connectionLevelNames())}, cause: errConnectionRequestLevel}
}

func (h *hub) answersAccessQuestion(path []string, input contracts.Input) bool {
	questionID, answers := h.accessAnswerTarget(path, input)
	return answers && isAccessQuestion(h.sessions, questionID)
}

func (h *hub) answersApproval(path []string) bool {
	facts, mounted := h.reg.Index().Mounted(path)
	return mounted && facts.Answers
}

func (h *hub) accessAnswerTarget(path []string, input contracts.Input) (string, bool) {
	switch {
	case h.answersApproval(path) && slices.Equal(path, []string{nsApprove, verbAllow}):
		questionID, _, err := allowOperands(input)
		return questionID, err == nil
	case h.answersApproval(path) && slices.Equal(path, []string{nsApprove, verbDeny}):
		return firstOf(input.Get("id"), input.Rest), true
	case slices.Equal(path, []string{nsSession, verbPick}):
		questionID, _, ok := parseAccessPick(input.Get("value"))
		return questionID, ok
	}
	return "", false
}

func accessPendingEntries(ctx context.Context, store *state.State, sessions *sessionTable, now time.Time) []PendingApproval {
	if sessions == nil || sessions.access == nil || store == nil {
		return nil
	}
	var entries []PendingApproval
	for _, question := range sessions.access.pending() {
		if requireManage(ctx, store, question.connection) != nil {
			continue
		}
		entries = append(entries, PendingApproval{ID: question.id, Session: question.session, Tool: accessTool, Subject: question.connection + " " + question.person, Age: now.Sub(question.asked)})
	}
	return entries
}

func (s *sessionTable) accessNow() time.Time {
	if s == nil || s.access == nil {
		return time.Now()
	}
	return s.access.now()
}
