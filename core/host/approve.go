package host

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/localized"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const approvalPickPrefix = "herrscher-approval:"

const subjectMaxLen = 200

const (
	maxPendingPerSession = 8
	maxPendingApprovals  = 40
)

type pendingApproval struct {
	id       string
	session  string
	req      approval.Request
	asked    time.Time
	deadline time.Time
	answer   chan approvalVerdict
}

type approvalVerdict struct {
	decision approval.Decision
	reason   string
	scope    approvalScope
	closed   string
}

type approvalScope uint8

const (
	scopeOnce approvalScope = iota + 1
	scopeSession
	scopeAlways
	scopeDeny
)

func approvalScopes() []approvalScope {
	return []approvalScope{scopeOnce, scopeSession, scopeAlways, scopeDeny}
}

func (s approvalScope) String() string {
	switch s {
	case scopeOnce:
		return verbAllow
	case scopeSession:
		return "allow-session"
	case scopeAlways:
		return "allow-always"
	case scopeDeny:
		return verbDeny
	}
	return ""
}

type approvalAnswer struct {
	scope  approvalScope
	reason string
}

func (a approvalAnswer) decision() approval.Decision {
	if a.scope == scopeDeny {
		return approval.Deny
	}
	return approval.Allow
}

type notificationSettings interface {
	Notifications() state.Notifications
}

type approvalRules interface {
	AddApprovalRuleFrom(rendered, origin string) error
}

type approvalLedger interface {
	RecordApproval(now time.Time) error
}

type riskJudge func(ctx context.Context, req approval.Request) (approval.Risk, error)

// PendingApproval is one waiting request, as an operator sees it.
type PendingApproval struct {
	ID       string         `json:"id"`
	Session  string         `json:"session"`
	Tool     string         `json:"tool"`
	Subject  string         `json:"subject"`
	Age      time.Duration  `json:"age"`
	Deadline time.Time      `json:"deadline"`
	Risk     *approval.Risk `json:"risk"`
}

type approvalTable struct {
	mu            sync.Mutex
	m             map[string]*pendingApproval
	judge         riskJudge
	rules         approvalRules
	ledger        approvalLedger
	notifications notificationSettings
	warn          io.Writer
	messages      *clitext.Messages
	lang          languageSource
	reg           *cli.Registry
}

func newApprovalTable(warn io.Writer, reg *cli.Registry) *approvalTable {
	messages := clitext.NewMessages()
	return &approvalTable{
		m:        make(map[string]*pendingApproval),
		judge:    registryRiskJudge(messages),
		warn:     warningWriter(warn),
		messages: messages,
		lang:     fixedLanguageSource(i18n.English),
		reg:      reg,
	}
}

func (t *approvalTable) withRules(rules approvalRules) *approvalTable {
	t.rules = rules
	return t
}

func (t *approvalTable) withNotifications(settings notificationSettings) *approvalTable {
	t.notifications = settings
	return t
}

func (t *approvalTable) withLedger(ledger approvalLedger) *approvalTable {
	t.ledger = ledger
	return t
}

func (t *approvalTable) countGrant(answer approvalAnswer) {
	if t.ledger == nil || answer.decision() != approval.Allow {
		return
	}
	if err := t.ledger.RecordApproval(time.Now()); err != nil {
		warnTo(t.messages, t.warn, t.lang(), clitext.ApprovalLedgerFailed, map[string]any{"Error": err.Error()})
	}
}

func (t *approvalTable) withMessages(messages *clitext.Messages, lang languageSource) *approvalTable {
	t.messages = messages
	t.lang = lang
	return t
}

func (t *approvalTable) text(key clitext.Key, params map[string]any) string {
	return t.messages.For(t.lang()).Text(key, params)
}

type denial struct {
	key    clitext.Key
	params map[string]any
	cause  error
}

func (d denial) refused() bool {
	return d.key != ""
}

func (t *approvalTable) denialText(cause denial, request string) string {
	params := map[string]any{clitext.ParamRequest: request}
	for name, value := range cause.params {
		params[name] = value
	}
	return t.messages.CausedText(t.lang(), cause.cause, cause.key, params)
}

func (t *approvalTable) warnf(format string, args ...any) {
	obs.LogWriteFailure(fmt.Fprintf(t.warn, format, args...))
}

func (t *approvalTable) rated(ctx context.Context, sessions *sessionTable, session string, req approval.Request, fallback approval.Decision) approval.Decision {
	if risk, ok := sessions.verdict(session, req); ok {
		return risk.Decision()
	}
	if t.judge == nil {
		warnTo(t.messages, t.warn, t.lang(), clitext.ApprovalSmartNoModel, displayedRequestParams(req))
		return fallback
	}
	risk, err := t.judge(ctx, req)
	if errors.Is(err, errNoRiskModel) {
		warnTo(t.messages, t.warn, t.lang(), clitext.ApprovalSmartNoModel, displayedRequestParams(req))
		return fallback
	}
	if err != nil {
		params := displayedRequestParams(req)
		params["Detail"] = err
		warnTo(t.messages, t.warn, t.lang(), clitext.ApprovalSmartRateFailed, params)
		return fallback
	}
	sessions.setVerdict(session, req, risk)
	return risk.Decision()
}

func settledWithoutAsking(ctx context.Context, approvals *approvalTable, sessions *sessionTable, session string, req approval.Request, mode approval.Mode, decided approval.Decision, matched bool) approval.Decision {
	if approval.RequiresHuman(req, approvals.reg.Index()) {
		return approval.Ask
	}
	if sessions.remembers(session, req) {
		return approval.Allow
	}
	if approval.Judged(mode, req.Tool, decided, matched) {
		return approvals.rated(ctx, sessions, session, req, decided)
	}
	return decided
}

func askApproval(ctx context.Context, approvals *approvalTable, sessions *sessionTable, session string, req approval.Request, pol approval.Policy, mode approval.Mode, wait, bound time.Duration) (approval.Decision, string) {
	decision, cause := decideApproval(ctx, approvals, sessions, session, req, pol, mode, wait, bound)
	if decision == approval.Allow {
		return approval.Allow, ""
	}
	return decision, approvals.denialText(cause, describeRequest(req))
}

func decideApproval(ctx context.Context, approvals *approvalTable, sessions *sessionTable, session string, req approval.Request, pol approval.Policy, mode approval.Mode, wait, bound time.Duration) (approval.Decision, denial) {
	raw, matched := pol.Decide(req)
	decided := approval.Apply(mode, req.Tool, raw, matched)
	if decided == approval.Deny {
		return approval.Deny, modeDenial(mode)
	}
	decided = settledWithoutAsking(ctx, approvals, sessions, session, req, mode, decided, matched)
	if decided == approval.Allow {
		return approval.Allow, denial{}
	}

	if wait <= 0 {
		wait = state.DefaultApprovalWait
	}
	if bound > 0 && wait > bound {
		approvals.warnWaitTruncated(wait, bound)
		wait = bound
	}

	now := time.Now()
	pending := &pendingApproval{
		id:       newApprovalID(),
		session:  session,
		req:      req,
		asked:    now,
		deadline: now.Add(wait),
		answer:   make(chan approvalVerdict, 1),
	}
	release, refusal := registerApproval(approvals, pending)
	if refusal.refused() {
		return approval.Deny, refusal
	}
	defer release()
	publishAnswer := answerPublisher(sessions, session, pending.id)

	octx, cancel := context.WithTimeout(ctx, wait)
	askApprovalOn(octx, sessions, session, pending.id, req, pending.deadline)
	cancel()

	verdict, refused := approvals.awaitVerdict(ctx, pending, wait, func() { sessions.remindApproval(ctx, session, pending.id) })
	if buffered, ok := closeApproval(approvals, pending); ok {
		verdict, refused = buffered, denial{}
	}
	if refused.refused() {
		publishAnswer(verdict.closed)
		return approval.Deny, refused
	}
	if verdict.decision != approval.Allow {
		publishAnswer(approval.Deny.String())
		return approval.Deny, operatorDenial(verdict.reason)
	}
	publishAnswer(approval.Allow.String())
	approvals.remember(sessions, pending, verdict.scope)
	return approval.Allow, denial{}
}

func (t *approvalTable) awaitVerdict(ctx context.Context, pending *pendingApproval, wait time.Duration, remind func()) (approvalVerdict, denial) {
	expiry := time.NewTimer(wait)
	defer expiry.Stop()
	var reminder <-chan time.Time
	if after := t.reminderAfter(); after > 0 && remind != nil {
		timer := time.NewTimer(after)
		defer timer.Stop()
		reminder = timer.C
	}
	for {
		select {
		case verdict := <-pending.answer:
			return verdict, denial{}
		case <-reminder:
			reminder = nil
			select {
			case verdict := <-pending.answer:
				return verdict, denial{}
			default:
			}
			remind()
		case <-expiry.C:
			return approvalVerdict{closed: approvalExpired}, denial{key: clitext.ApprovalTimeout, params: map[string]any{"Wait": humanWait(wait)}}
		case <-ctx.Done():
			return approvalVerdict{closed: approvalEnded}, denial{key: clitext.ApprovalEnded}
		}
	}
}

func (t *approvalTable) reminderAfter() time.Duration {
	if t.notifications == nil {
		return 0
	}
	return t.notifications.Notifications().Remind
}

func humanWait(wait time.Duration) string {
	if wait < time.Second {
		return strconv.FormatInt(wait.Milliseconds(), 10) + "ms"
	}
	rest := wait.Round(time.Second)
	if rest < time.Minute {
		return strconv.FormatInt(int64(rest/time.Second), 10) + "s"
	}
	var out strings.Builder
	for _, unit := range []struct {
		size   time.Duration
		symbol string
	}{{time.Hour, "h"}, {time.Minute, "m"}, {time.Second, "s"}} {
		if count := rest / unit.size; count > 0 {
			out.WriteString(strconv.FormatInt(int64(count), 10) + unit.symbol)
			rest %= unit.size
		}
	}
	return out.String()
}

func closeApproval(approvals *approvalTable, pending *pendingApproval) (approvalVerdict, bool) {
	approvals.mu.Lock()
	defer approvals.mu.Unlock()
	delete(approvals.m, pending.id)
	select {
	case verdict := <-pending.answer:
		return verdict, true
	default:
		return approvalVerdict{}, false
	}
}

func modeDenial(mode approval.Mode) denial {
	if mode == approval.ModePlan {
		return denial{key: clitext.ApprovalPlanMode}
	}
	return denial{key: clitext.ApprovalPolicyDenied}
}

func operatorDenial(reason string) denial {
	if reason == "" {
		return denial{key: clitext.ApprovalDenied}
	}
	return denial{key: clitext.ApprovalOperatorRefused, cause: localized.CauseError(reason)}
}

func registerApproval(approvals *approvalTable, pending *pendingApproval) (func(), denial) {
	approvals.mu.Lock()
	defer approvals.mu.Unlock()
	if len(approvals.m) >= maxPendingApprovals {
		return nil, denial{key: clitext.ApprovalFleetFull, params: map[string]any{"Limit": maxPendingApprovals}}
	}
	mine := 0
	for _, other := range approvals.m {
		if other.session == pending.session {
			mine++
		}
	}
	if mine >= maxPendingPerSession {
		return nil, denial{key: clitext.ApprovalSessionFull, params: map[string]any{"Session": pending.session, "Limit": maxPendingPerSession}}
	}
	approvals.m[pending.id] = pending
	return func() {
		approvals.mu.Lock()
		delete(approvals.m, pending.id)
		approvals.mu.Unlock()
	}, denial{}
}

func (t *approvalTable) warnWaitTruncated(configured, bound time.Duration) {
	warnTo(t.messages, t.warn, t.lang(), clitext.ApproveWaitTruncated, map[string]any{clitext.ParamWait: configured.String(), clitext.ParamBound: bound.Round(time.Second).String()})
}

func (t *approvalTable) requestOf(approvalID string) (approval.Request, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	pending := t.m[approvalID]
	if pending == nil {
		return approval.Request{}, false
	}
	return pending.req, true
}

func settleApproval(approvals *approvalTable, approvalID string, answer approvalAnswer) bool {
	if !deliverApproval(approvals, approvalID, answer) {
		return false
	}
	approvals.countGrant(answer)
	return true
}

func deliverApproval(approvals *approvalTable, approvalID string, answer approvalAnswer) bool {
	approvals.mu.Lock()
	defer approvals.mu.Unlock()
	pending := approvals.m[approvalID]
	if pending == nil || !time.Now().Before(pending.deadline) {
		return false
	}
	select {
	case pending.answer <- approvalVerdict{decision: answer.decision(), reason: answer.reason, scope: answer.scope}:
		return true
	default:
		return false
	}
}

func (t *approvalTable) remember(sessions *sessionTable, pending *pendingApproval, scope approvalScope) {
	switch scope {
	case scopeSession:
		if driver := sessions.lookup(pending.session); driver != nil {
			driver.remember(pending.req)
			return
		}
		params := displayedRequestParams(pending.req)
		params["Session"] = pending.session
		warnTo(t.messages, t.warn, t.lang(), clitext.ApprovalSessionNotRunning, params)
	case scopeAlways:
		t.addRule(pending.req)
	case scopeOnce, scopeDeny:
	}
}

func (t *approvalTable) addRule(req approval.Request) {
	if hidesSubject(req) {
		warnTo(t.messages, t.warn, t.lang(), clitext.ApprovalSecretNotRuled, displayedRequestParams(req))
		return
	}
	rule, ok := approval.RuleFor(req.Tool, req.Subject)
	if !ok {
		warnTo(t.messages, t.warn, t.lang(), clitext.ApprovalNoExactSubject, displayedRequestParams(req))
		return
	}
	if t.rules == nil {
		warnTo(t.messages, t.warn, t.lang(), clitext.ApprovalNoRuleStore, displayedRequestParams(req))
		return
	}
	if err := t.rules.AddApprovalRuleFrom(rule.String(), state.OriginAgreement); err != nil {
		warnToCaused(t.messages, t.warn, t.lang(), err, clitext.ApprovalRuleNotSaved, map[string]any{clitext.ParamRequest: displayedRequest(req), "Rule": rule.String()})
	}
}

func hidesSubject(req approval.Request) bool {
	return req.Subject != "" && displayedSubject(req) != req.Subject
}

func (s *sessionTable) verdict(session string, req approval.Request) (approval.Risk, bool) {
	if s == nil {
		return 0, false
	}
	driver := s.lookup(session)
	if driver == nil {
		return 0, false
	}
	return driver.verdict(req)
}

func (s *sessionTable) setVerdict(session string, req approval.Request, risk approval.Risk) {
	if s == nil {
		return
	}
	if driver := s.lookup(session); driver != nil {
		driver.setVerdict(req, risk)
	}
}

func (s *sessionTable) remembers(session string, req approval.Request) bool {
	if s == nil {
		return false
	}
	driver := s.lookup(session)
	return driver != nil && driver.remembered(req)
}

func pendingApprovals(approvals *approvalTable, sessions *sessionTable) []PendingApproval {
	approvals.mu.Lock()
	defer approvals.mu.Unlock()
	out := make([]PendingApproval, 0, len(approvals.m))
	for _, pending := range approvals.m {
		entry := PendingApproval{
			ID:       pending.id,
			Session:  pending.session,
			Tool:     pending.req.Tool,
			Subject:  clip(displayedSubject(pending.req)),
			Age:      time.Since(pending.asked).Truncate(time.Second),
			Deadline: approvalDeadline(pending.deadline),
		}
		if risk, ok := sessions.verdict(pending.session, pending.req); ok {
			entry.Risk = &risk
		}
		out = append(out, entry)
	}
	return out
}

func answerApprovalPick(approvals *approvalTable, session, value string) (bool, error) {
	if !strings.HasPrefix(value, approvalPickPrefix) {
		return false, nil
	}
	approvalID, answer, ok := parseApprovalPick(value)
	if !ok {
		return false, errApprovalPickMalformed
	}
	answer.reason = strings.TrimSpace(answer.reason)
	if owner, known := approvalSession(approvals, approvalID); known && owner != session {
		return false, nil
	}
	if !settleApproval(approvals, approvalID, answer) {
		return false, requestNotWaitingRefusal(approvals.messages, approvalID)
	}
	return true, nil
}

func approvalPickMalformed(value string) bool {
	if !strings.HasPrefix(value, approvalPickPrefix) {
		return false
	}
	_, _, ok := parseApprovalPick(value)
	return !ok
}

func approvalPickNotOwned(approvals *approvalTable, session, value string) bool {
	approvalID, _, ok := parseApprovalPick(value)
	if !ok {
		return false
	}
	owner, known := approvalSession(approvals, approvalID)
	return known && owner != session
}

func parseApprovalPick(value string) (string, approvalAnswer, bool) {
	rest, prefixed := strings.CutPrefix(value, approvalPickPrefix)
	approvalID, verdict, ok := strings.Cut(rest, ":")
	if !prefixed || !ok {
		return "", approvalAnswer{}, false
	}
	word, reason, _ := strings.Cut(verdict, ":")
	scope, known := scopeNamed(word)
	if !known {
		return "", approvalAnswer{}, false
	}
	return approvalID, approvalAnswer{scope: scope, reason: reason}, true
}

func scopeNamed(word string) (approvalScope, bool) {
	for _, scope := range approvalScopes() {
		if scope.String() == word {
			return scope, true
		}
	}
	return 0, false
}

func approvalSession(approvals *approvalTable, approvalID string) (string, bool) {
	approvals.mu.Lock()
	defer approvals.mu.Unlock()
	pending := approvals.m[approvalID]
	if pending == nil {
		return "", false
	}
	return pending.session, true
}

func newApprovalID() string {
	return rand.Text()
}

func describeRequest(req approval.Request) string {
	return describeSubject(req.Tool, req.Subject)
}

func displayedRequest(req approval.Request) string {
	return describeSubject(req.Tool, displayedSubject(req))
}

func describeSubject(tool, subject string) string {
	if subject == "" {
		return tool
	}
	return tool + "(" + clip(subject) + ")"
}

func requestParams(req approval.Request) map[string]any {
	return map[string]any{clitext.ParamRequest: describeRequest(req)}
}

func displayedRequestParams(req approval.Request) map[string]any {
	return map[string]any{clitext.ParamRequest: displayedRequest(req)}
}

func clip(text string) string {
	text = strings.ReplaceAll(strings.ReplaceAll(text, "\r", " "), "\n", " ")
	runes := []rune(text)
	if len(runes) > subjectMaxLen {
		return string(runes[:subjectMaxLen]) + "…"
	}
	return string(runes)
}

func approvalChoices(approvalID string, req approval.Request) []contracts.Choice {
	scopes := approvalScopes()
	choices := make([]contracts.Choice, 0, len(scopes))
	for _, scope := range scopes {
		if scope == scopeAlways && hidesSubject(req) {
			continue
		}
		choices = append(choices, contracts.Choice{Label: scopeLabel(scope, req), Value: approvalPickPrefix + approvalID + ":" + scope.String()})
	}
	return choices
}

func scopeLabel(scope approvalScope, req approval.Request) string {
	if scope != scopeAlways || hidesSubject(req) {
		return scope.String()
	}
	rule, ok := approval.RuleFor(req.Tool, req.Subject)
	if !ok {
		return scope.String()
	}
	return scope.String() + " " + rule.Tool + "(" + rule.Pattern + ")"
}
