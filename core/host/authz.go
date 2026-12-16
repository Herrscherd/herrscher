package host

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type corePrincipalKey struct{}

func withSessionPrincipal(ctx context.Context, session string) context.Context {
	principal := authz.SessionPrincipal(session)
	ctx = contracts.WithPrincipal(ctx, principal.ID)
	return context.WithValue(ctx, corePrincipalKey{}, principal)
}

// WithLocalOperator carries the local operator principal into a command run in this process.
func WithLocalOperator(ctx context.Context) context.Context {
	ctx = contracts.WithPrincipal(ctx, authz.LocalPrincipal)
	return context.WithValue(ctx, corePrincipalKey{}, authz.Principal{ID: authz.LocalPrincipal})
}

const unverifiedPrefix = "unverified:"

func principalOf(ctx context.Context) authz.Principal {
	if p, ok := ctx.Value(corePrincipalKey{}).(authz.Principal); ok {
		return p
	}
	raw := contracts.PrincipalFrom(ctx)
	if raw == "" {
		return authz.Principal{}
	}
	if authz.Reserved(raw) {
		return authz.Principal{ID: unverifiedPrefix + raw}
	}
	return authz.Principal{ID: raw, Groups: contracts.PrincipalGroupsFrom(ctx)}
}

type asSession struct {
	disp     resultDispatcher
	session  string
	lang     languageSource
	messages *clitext.Messages
}

func (asSession) cancelsOnHangUp() bool { return true }

func (a asSession) Dispatch(ctx context.Context, args []string) (string, error) {
	res, err := a.disp.Dispatch(withSessionPrincipal(ctx, a.session), args)
	return cli.Render(a.messages, res, err, a.lang())
}

type asOperator struct {
	disp     resultDispatcher
	lang     languageSource
	messages *clitext.Messages
}

func (a asOperator) Dispatch(ctx context.Context, args []string) (string, error) {
	res, err := a.disp.Dispatch(WithLocalOperator(ctx), args)
	return cli.Render(a.messages, res, err, a.lang())
}

func sessionArgs() map[string]string {
	return map[string]string{
		"session seed":        paramName,
		"session send":        paramName,
		"session scrollback":  paramName,
		"session interrupt":   paramName,
		"session pick":        paramName,
		"session compact":     paramName,
		"session seen":        paramName,
		"session who":         paramName,
		"session log":         paramName,
		"session history":     paramName,
		"session context":     paramName,
		"session watch":       paramName,
		"session follow":      paramName,
		"session unfollow":    paramName,
		"attach":              paramName,
		"session close":       paramName,
		"session archive":     paramName,
		"session rename":      paramName,
		"session resume":      paramName,
		"session switch":      paramName,
		"session handoff":     paramName,
		"session set-budget":  paramName,
		"session set-compact": paramName,
		"session set-account": paramName,
		"session lang":        paramName,
		"session set-title":   paramName,
		"session accounts":    paramName,
		"session set-mode":    paramName,
		"session get-mode":    paramName,
		"session shell":       paramName,
		"session revert":      paramName,
		"session checkpoints": paramName,
		"session rewind":      paramName,
		"session undo":        paramName,
		"session fork":        paramName,
		"session move":        paramName,
		"session git":         paramName,
		"session commit":      paramName,

		"session pr approve":         paramName,
		"session pr request-changes": paramName,
		"session pr merge":           paramName,
		"session pr ready":           paramName,
		"session pr resolve":         paramName,
		"session pr comment-line":    paramName,
		"session push":               paramName,
		"session set-project":        paramName,
		"session pr open":            paramName,
		"session end":                paramName,
		"session pr status":          paramName,
		"session pr show":            paramName,
		"session changes":            paramName,
		"session commits":            paramName,
		"session pr checks":          paramName,
		"session pr comments":        paramName,
		"session pr reply":           paramName,
		"session issue list":         paramName,
		"session issue show":         paramName,
		"session issue open":         paramName,
		"session issue comment":      paramName,
		"approve ask":                paramSession,
		"mcp header":                 paramSession,
		"approve mode":               paramSession,
		"approve rules":              paramSession,
		"schedule add":               paramSession,
		"connection revoke":          paramSession,
	}
}

func notASessionArgs() map[string]bool {
	return map[string]bool{
		"session create name":          true,
		"agent create name":            true,
		"project create name":          true,
		"project show name":            true,
		"agent show name":              true,
		"agent set-soul name":          true,
		"agent set-reply name":         true,
		"agent rename name":            true,
		"agent delete name":            true,
		"agent set-description name":   true,
		"agent set-color name":         true,
		"agent set-avatar name":        true,
		"agent set-language name":      true,
		"agent set-tags name":          true,
		"agent set-model name":         true,
		"agent set-host name":          true,
		"agent set-account name":       true,
		"agent set-fallback name":      true,
		"agent set-budget name":        true,
		"agent set-memory-budget name": true,
		"agent set-default name":       true,
		"host add name":                true,
		"host check name":              true,
		"host provision name":          true,
		"host set name":                true,
		"host trust name":              true,
		"host rm name":                 true,
		"approve allow session":        true,
		"approve rule session":         true,
		"schedule add name":            true,
		"schedule rm name":             true,
		"device pair name":             true,
		"schedule run name":            true,
		"schedule pause name":          true,
		"schedule resume name":         true,
		"mcp add name":                 true,
		"mcp remove name":              true,
		"mcp restart name":             true,
		"mcp connect name":             true,
		"mcp enable name":              true,
		"mcp disable name":             true,
		"mcp rule name":                true,
		"mcp enable session":           true,
		"mcp disable session":          true,
		"mcp header name":              true,
		"vault set name":               true,
		"vault rm name":                true,
	}
}

type admission struct {
	session string
	verb    string
	subject string
	how     string
}

const (
	admittedAsked   = "asked"
	admittedSteward = "steward"
	admittedDirect  = "direct"
)

func (h *hub) authorize(ctx context.Context, args []string) (admission, error) {
	principal := h.identified(principalOf(ctx))
	unlinked, err := h.unlinkedIdentity(principal)
	if err != nil {
		return admission{}, err
	}
	if unlinked != "" {
		answers, answerErr := h.answersPlainChoice(principal, args)
		if answerErr != nil {
			return admission{}, answerErr
		}
		if answers {
			return admission{}, nil
		}
		return admission{}, h.localized(errIdentityUnlinked)
	}
	holder, err := h.holderOf(principal)
	if err != nil {
		return admission{}, err
	}
	return h.authorizeHeld(ctx, args, principal, holder)
}

func (h *hub) authorizeHeld(ctx context.Context, args []string, principal authz.Principal, holder authz.Holder) (admission, error) {
	if err := h.refuseHolderless(principal, holder, args); err != nil {
		return admission{}, err
	}
	path, input, ok, err := h.reg.Index().Resolve(args)
	if err != nil {
		return admission{}, err
	}
	if !ok {
		return admission{}, nil
	}
	if namesNoRule(path, input) {
		return admission{}, errApproveRuleUsesRules
	}
	if guardErr := h.guardSession(ctx, principal, path, input, args); guardErr != nil {
		return admission{}, guardErr
	}
	if principal.Session == "" {
		path = choiceAnsweredAsMessage(path, input)
	}
	contributed := h.isContributedCommand(args) || h.reg.Contributed(path)
	req := authz.Request{
		Principal:    principal,
		Path:         path,
		Contributed:  contributed,
		ReadOnly:     h.reg.ReadOnly(path),
		Access:       h.reg.AccessOf(path),
		Connector:    h.verbClass(path),
		Subject:      h.subjectOf(principal, path, input),
		Person:       personOf(h.st, principal),
		AccessAnswer: h.answersAccessQuestion(path, input),
	}
	actsThrough, err := h.actsThroughMapping(principal)
	if err != nil {
		return admission{}, err
	}
	if actsThrough && !personlessMayReach(req.Subject.Person) {
		return admission{}, h.localized(errIdentityUnlinked)
	}
	return h.verdict(ctx, args, holder, path, input, req)
}

func (h *hub) refuseHolderless(principal authz.Principal, holder authz.Holder, args []string) error {
	if holder != authz.Human(authz.RoleNone) {
		return nil
	}
	return h.refuseWithoutRoles(principal, args)
}

func (h *hub) guardSession(ctx context.Context, principal authz.Principal, path []string, input contracts.Input, args []string) error {
	if principal.Session == "" {
		return nil
	}
	return h.guardSessionCall(ctx, principal.Session, path, input, args)
}

func (h *hub) verdict(ctx context.Context, args []string, holder authz.Holder, path []string, input contracts.Input, req authz.Request) (admission, error) {
	principal := req.Principal
	subject := h.callSubject(path, input, args)
	shown := h.displaySubject(path, input, subject)
	allowed, why := authz.Decide(req, holder)
	escalable := !allowed && authz.Escalable(req, holder) && h.desk != nil
	if !allowed && authz.Undeclared(req, holder) {
		return admission{}, h.localized(errVerbUndeclared)
	}
	if !allowed && !escalable {
		return admission{}, h.localized(&accessDeniedError{Refusal: why})
	}
	if !req.AccessAnswer {
		if err := h.refuseUnsafeAnswer(principal, holder, path, input); err != nil {
			return admission{}, err
		}
	}
	if allowed {
		return h.admitted(principal.Session, path, shown, holder, req.Contributed, req.Connector)
	}
	return h.escalate(ctx, principal.Session, path, subject, shown)
}

func (h *hub) admitted(session string, path []string, subject string, holder authz.Holder, contributed bool, class authz.ConnectorClass) (admission, error) {
	if session == "" {
		return admission{}, nil
	}
	if err := h.selfRestarts.admit(session, strings.Join(path, " ")); err != nil {
		return admission{}, err
	}
	if !authz.Writes(path, contributed, h.reg.ReadOnly(path)) {
		return admission{}, nil
	}
	how := admittedDirect
	if authz.StewardAct(holder, path, contributed, class) {
		how = admittedSteward
	}
	return admission{session: session, verb: strings.Join(path, " "), subject: subject, how: how}, nil
}

func (h *hub) displaySubject(path []string, input contracts.Input, subject string) string {
	if h.reg == nil || (!h.reg.Secretive(path) && !h.reg.Masks(path, input)) {
		return subject
	}
	return verbSubject(h.reg.Redacted(path, input))
}

func (h *hub) escalate(ctx context.Context, session string, path []string, subject, shown string) (admission, error) {
	req := approval.Request{Tool: approval.VerbTool, Subject: subject, Shown: shown}
	decision, cause := h.desk.decideVerb(ctx, session, req)
	if decision != approval.Allow {
		h.announce(session, selfToolsRefusedNotice(h.desk.approvals, cause, strings.Join(path, " ")))
		return admission{}, &accessDeniedError{Reason: h.desk.approvals.denialText(cause, describeRequest(req))}
	}
	if err := h.selfRestarts.admit(session, strings.Join(path, " ")); err != nil {
		return admission{}, err
	}
	return admission{session: session, verb: strings.Join(path, " "), subject: shown, how: admittedAsked}, nil
}

func selfToolsRefusedNotice(approvals *approvalTable, cause denial, verb string) contracts.Notice {
	return contracts.Notice{Code: contracts.CodeSelfToolsRefused, Args: []contracts.Arg{contracts.Text(subjectParam, verb), contracts.Text(detailParam, withoutHostHead(approvals.denialText(cause, verb)))}}
}

func withoutHostHead(text string) string {
	for _, head := range []string{"herrscher : ", "herrscher: "} {
		if rest, found := strings.CutPrefix(text, head); found {
			return rest
		}
	}
	return text
}

func namesNoRule(path []string, input contracts.Input) bool {
	if strings.Join(path, " ") != "approve rule" {
		return false
	}
	return noRuleNamed(ruleArgs(input))
}

func noRuleNamed(removal, raw string) bool {
	return removal == "" && raw == ""
}

func ruleArgs(input contracts.Input) (string, string) {
	return strings.TrimSpace(input.Get("rm")), firstOf(input.Get("rule"), input.Rest)
}

func unprintable(char rune) bool {
	return !strconv.IsPrint(char)
}

func (h *hub) callSubject(path []string, input contracts.Input, args []string) string {
	if canonical, ok := h.connectors.subject(path, input); ok {
		return canonical
	}
	return verbSubject(args)
}

func verbSubject(args []string) string {
	quoted := make([]string, 0, len(args))
	for _, token := range args {
		if token == "" || strings.ContainsAny(token, " \t\"'\\") || strings.ContainsFunc(token, unprintable) {
			token = strconv.Quote(token)
		}
		quoted = append(quoted, token)
	}
	return strings.Join(quoted, " ")
}

func namedSession(path []string, input contracts.Input) string {
	arg, ok := sessionArgs()[strings.Join(path, " ")]
	if !ok {
		return ""
	}
	name := strings.TrimSpace(input.Get(arg))
	if name == "" && len(input.Rest) > 0 {
		name = strings.TrimSpace(input.Rest[0])
	}
	return name
}

func (h *hub) subjectOf(principal authz.Principal, path []string, input contracts.Input) authz.Subject {
	name := namedSession(path, input)
	if name == "" {
		return authz.Subject{}
	}
	subject := authz.Subject{Session: name}
	if h.st != nil {
		subject.Person = h.st.PersonOfSession(name)
	}
	if principal.Session != "" {
		subject.InSubtree = h.inSubtree(principal.Session, name)
	}
	return subject
}

func (h *hub) unlinkedIdentity(principal authz.Principal) (string, error) {
	if h.st == nil || principal.ID == "" || principal.Session != "" || principal.ID == authz.LocalPrincipal {
		return "", nil
	}
	if _, linked := h.st.PersonOf(principal.ID); linked {
		return "", nil
	}
	_, mapped, err := h.mappedRole(principal)
	if err != nil || mapped {
		return "", err
	}
	if strings.HasPrefix(principal.ID, authz.DevicePrefix) {
		assignments, err := h.assignments()
		if err != nil {
			return "", err
		}
		if !authz.HoldsHumanAssignment(assignments) {
			return "", nil
		}
	}
	return principal.ID, nil
}

func personOf(store *state.State, principal authz.Principal) string {
	if store == nil || principal.ID == authz.LocalPrincipal {
		return ""
	}
	actor, err := actorOfPrincipal(store, principal)
	if err != nil {
		return ""
	}
	return actor.Person
}

func actorOfPrincipal(store *state.State, principal authz.Principal) (state.Actor, error) {
	if principal.Session != "" {
		return store.ActorOfPrincipal(authz.SessionPrincipal(principal.Session).ID)
	}
	return store.ActorOfPrincipal(principal.ID)
}

func requiredPersonOf(store *state.State, principal authz.Principal) (string, error) {
	actor, err := actorOfPrincipal(store, principal)
	if err != nil {
		return "", err
	}
	if err := actor.RequireLinked(); err != nil {
		return "", err
	}
	return actor.Person, nil
}

func (h *hub) inSubtree(caller, target string) bool {
	return inSubtreeOf(h.st, caller, target)
}

func inSubtreeOf(store *state.State, caller, target string) bool {
	return slices.Contains(lineageOf(store, target), caller)
}

func lineageOf(store *state.State, target string) []string {
	lineage := []string{target}
	if store == nil {
		return lineage
	}
	parents := make(map[string]string)
	sessions := store.SnapshotSessions()
	for idx := range sessions {
		s := sessions[idx]
		parents[s.Name] = s.Parent
	}
	cur := target
	for {
		parent, ok := parents[cur]
		if !ok || parent == "" || slices.Contains(lineage, parent) {
			return lineage
		}
		lineage = append(lineage, parent)
		cur = parent
	}
}

func (h *hub) refuseWithoutRoles(principal authz.Principal, args []string) error {
	if principal.ID == authz.LocalPrincipal {
		return nil
	}
	path, input, ok, err := h.reg.Index().Resolve(args)
	if err != nil {
		return err
	}
	if !ok || len(path) == 0 {
		return nil
	}
	switch path[0] {
	case "device":
		return h.localized(errDeviceNeedsRoles)
	case "role":
		return h.localized(errRoleNeedsLocal)
	case nsPerson:
		return h.localized(errPersonNeedsOperator)
	case nsConnection:
		return h.localized(errConnectionNeedsOperator)
	}
	return h.refuseUnsafeAnswer(principal, authz.Human(authz.RoleNone), path, input)
}

func (h *hub) refuseUnsafeAnswer(principal authz.Principal, holder authz.Holder, path []string, input contracts.Input) error {
	if principal.ID == authz.LocalPrincipal || len(path) != 2 {
		return nil
	}
	approvalID, scope, answers, err := answeredApproval(path, input)
	if err != nil || !answers {
		return err
	}
	if (scope == scopeSession || scope == scopeAlways) && holder != authz.Human(authz.RoleOwner) && holder != authz.Human(authz.RoleOperator) {
		return h.localized(errScopedAnswerRole)
	}
	if h.approvals == nil {
		return nil
	}
	request, found := h.approvals.requestOf(approvalID)
	if !found {
		return nil
	}
	if approval.RequiresHuman(request) && holder != authz.Human(authz.RoleOwner) {
		return h.localized(errHumanAnswerRole)
	}
	if holder != authz.Human(authz.RoleOwner) && request.Person != "" && personOf(h.st, principal) != request.Person {
		return h.localized(&approvalPersonError{person: request.Person})
	}
	return nil
}

func answeredApproval(path []string, input contracts.Input) (string, approvalScope, bool, error) {
	switch {
	case path[0] == "approve" && path[1] == verbAllow:
		approvalID, scope, err := allowOperands(input)
		return approvalID, scope, err == nil, err
	case path[0] == "approve" && path[1] == verbDeny:
		return firstOf(input.Get("id"), input.Rest), scopeDeny, true, nil
	case path[0] == nsSession && path[1] == verbPick:
		approvalID, answer, ok := parseApprovalPick(input.Get("value"))
		return approvalID, answer.scope, ok, nil
	}
	return "", 0, false, nil
}

func (h *hub) localized(err error) error {
	return localizeHostError(h.messages, h.cliMessages, h.textLanguage()(), err)
}

func withDevicePrincipal(ctx context.Context, principal authz.Principal) context.Context {
	ctx = contracts.WithPrincipal(ctx, principal.ID)
	return context.WithValue(ctx, corePrincipalKey{}, principal)
}

type asDevice struct {
	hub      *hub
	who      deviceIdentity
	lang     languageSource
	messages *clitext.Messages
}

func (asDevice) cancelsOnHangUp() bool { return true }

func (a asDevice) Dispatch(ctx context.Context, args []string) (string, error) {
	var res contracts.Result
	call, err := a.hub.beginDeviceCall(a.who, args)
	if err == nil {
		res, err = a.hub.Dispatch(withDevicePrincipal(ctx, a.who.principal), args)
	}
	a.hub.endDeviceCall(ctx, call, err)
	return cli.Render(a.messages, res, err, a.lang())
}

func (h *hub) deviceCommands(who deviceIdentity) asDevice {
	return asDevice{hub: h, who: who, lang: h.textLanguage(), messages: h.cliMessages}
}

func (h *hub) mayWatchEvents(principal authz.Principal) bool {
	holder, err := h.holderOf(principal)
	if err != nil || holder == authz.Human(authz.RoleNone) {
		return false
	}
	allowed, _ := authz.Decide(authz.Request{Principal: principal, Path: []string{nsSession, "watch"}}, holder)
	return allowed
}

func (h *hub) admitChat(ctx context.Context, name string) error {
	guest, err := h.admitSpeaker(ctx, "send", name)
	if err != nil {
		return h.accessRefused(ctx, name, err)
	}
	if guest && !h.guestMayTalkTo(name) {
		return h.accessRefused(ctx, name, h.localized(errIdentityUnlinked))
	}
	return nil
}

func (h *hub) admitCreate(ctx context.Context, name string) (bool, error) {
	guest, err := h.admitSpeaker(ctx, "create", name)
	return guest, h.accessRefused(ctx, name, err)
}

func isAccessRefusal(err error) bool {
	_, denied := errors.AsType[*accessDeniedError](err)
	_, otherPerson := errors.AsType[*approvalPersonError](err)
	return denied || otherPerson || errors.Is(err, errIdentityUnlinked) || errors.Is(err, errVerbUndeclared) || matchesAny(err, needsRoleRefusals()) || matchesAny(err, ownerOrLocalRefusals())
}

func isChatPrincipal(ctx context.Context) bool {
	if _, bound := ctx.Value(corePrincipalKey{}).(authz.Principal); bound {
		return false
	}
	return contracts.PrincipalFrom(ctx) != ""
}

func (h *hub) refusedDispatch(ctx context.Context, args []string, err error) error {
	session, resolveErr := h.targetSessionOf(args)
	if resolveErr != nil {
		return errors.Join(err, resolveErr)
	}
	return h.accessRefused(ctx, session, err)
}

func (h *hub) targetSessionOf(args []string) (string, error) {
	path, input, ok, err := h.reg.Index().Resolve(args)
	if err != nil {
		return "", err
	}
	if !ok {
		return "", nil
	}
	return namedSession(path, input), nil
}

type refusedAccessError struct {
	notice error
	cause  error
}

func (e refusedAccessError) Error() string { return e.notice.Error() }

func (e refusedAccessError) Unwrap() []error { return []error{e.notice, e.cause} }

func (h *hub) admitSpeaker(ctx context.Context, verb, name string) (bool, error) {
	principal := h.identified(principalOf(ctx))
	if principal.ID == "" {
		return false, nil
	}
	unlinked, err := h.unlinkedIdentity(principal)
	if err != nil {
		return false, err
	}
	if unlinked != "" && !strings.HasPrefix(principal.ID, unverifiedPrefix) {
		return true, nil
	}
	_, err = h.authorize(ctx, []string{nsSession, verb, "--" + paramName, name})
	return false, err
}

func (h *hub) guestMayTalkTo(name string) bool {
	return personlessMayReach(h.st.PersonOfSession(name))
}

func personlessMayReach(person string) bool {
	return person == "" || person == state.LocalPersonID
}

func (h *hub) actsThroughMapping(principal authz.Principal) (bool, error) {
	_, mapped, err := h.mappedRole(principal)
	return mapped, err
}
