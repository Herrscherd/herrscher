// Package authz decides whether a caller may run a verb. It is pure: no files,
// no sockets, no clock, no state. The daemon wires it in core/host/authz.go;
// everything worth arguing about is decided here, where a test can argue back.
//
// The shape mirrors core/internal/approval, and for the same reason: a security
// decision that can only be exercised through a live daemon is a decision
// nobody reviews.
package authz

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/localized"
)

// Role is a standing that a human holds. The roles are defined here and not
// configurable: what a role model buys is naming a set of rights, not inventing
// a language to describe new ones. What an operator configures is who holds
// which. A session is never a Role: see Holder.
type Role uint8

// The roles a human can hold, from the most powerful to none.
const (
	RoleOwner Role = iota + 1
	RoleOperator
	RoleMember
	RoleViewer
	RoleNone
)

// ErrUnknownRole reports a role name this package does not define.
var ErrUnknownRole = errors.New("unknown role")

type roleError struct {
	key  localized.Key
	name string
	text string
}

func unknownRole(key localized.Key, name, reason string) error {
	return &roleError{key: key, name: name, text: ErrUnknownRole.Error() + ": " + reason}
}

func (f *roleError) Error() string {
	return f.text
}

func (f *roleError) Unwrap() error {
	return ErrUnknownRole
}

func (f *roleError) MessageKey() localized.Key {
	return f.key
}

func (f *roleError) MessageParams() localized.Params {
	return localized.Params{clitext.ParamName: f.name}
}

// String is the name stored in the assignment table; RoleNone is the empty name.
func (r Role) String() string {
	switch r {
	case RoleOwner:
		return "owner"
	case RoleOperator:
		return "operator"
	case RoleMember:
		return "member"
	case RoleViewer:
		return "viewer"
	case RoleNone:
	}
	return ""
}

// MarshalText writes the role's stored name.
func (r Role) MarshalText() ([]byte, error) {
	return []byte(r.String()), nil
}

// UnmarshalText reads a stored name through ParseRole, so an unknown name is an error.
func (r *Role) UnmarshalText(text []byte) error {
	role, err := ParseRole(string(text))
	if err != nil {
		return err
	}
	*r = role
	return nil
}

func (r Role) valid() bool {
	return r >= RoleOwner && r <= RoleNone
}

// ParseRole is the only way in from a stored name. The empty name is RoleNone;
// any other name that is not a role is an error, never a fallback.
func ParseRole(name string) (Role, error) {
	if name == "" {
		return RoleNone, nil
	}
	for _, role := range []Role{RoleOwner, RoleOperator, RoleMember, RoleViewer} {
		if role.String() == name {
			return role, nil
		}
	}
	return 0, unknownRole(clitext.AuthzRoleUnknown, name, fmt.Sprintf("%q", name))
}

const noneName = "none"

type holderKind uint8

const (
	holdsHuman holderKind = iota + 1
	holdsAgent
	holdsSteward
)

// Holder is who a call is decided for: a human with a Role, or a session that
// is an agent or a steward. Its zero value is invalid and runs nothing.
type Holder struct {
	kind holderKind
	role Role
}

// Human is a human holding role. Human(RoleNone) is a human with no assignment.
// A value that is not a role is refused as the zero Holder, which runs nothing.
func Human(role Role) Holder {
	if !role.valid() {
		return Holder{}
	}
	return Holder{kind: holdsHuman, role: role}
}

// Agent is what a connection on a session's command socket holds.
func Agent() Holder {
	return Holder{kind: holdsAgent}
}

// Steward is a session the operator trusts to configure the daemon.
func Steward() Holder {
	return Holder{kind: holdsSteward}
}

// String is the name of the holder in messages: a role's name, none for a
// human with no assignment, agent or steward.
func (h Holder) String() string {
	switch h.kind {
	case holdsHuman:
		if h.role == RoleNone {
			return noneName
		}
		return h.role.String()
	case holdsAgent:
		return "agent"
	case holdsSteward:
		return "steward"
	}
	return ""
}

// Levels are the access levels the holder reaches, for a call that declares one.
func (h Holder) Levels() []contracts.Level {
	switch h {
	case Human(RoleOwner), Human(RoleOperator), Steward():
		return []contracts.Level{contracts.LevelRead, contracts.LevelWrite, contracts.LevelSend, contracts.LevelAdmin}
	case Human(RoleMember), Agent():
		return []contracts.Level{contracts.LevelRead, contracts.LevelWrite, contracts.LevelSend}
	case Human(RoleViewer):
		return []contracts.Level{contracts.LevelRead}
	}
	return nil
}

func (h Holder) isSession() bool {
	return h == Agent() || h == Steward()
}

const (
	roleFamily        = "role *"
	deviceFamily      = "device *"
	vaultFamily       = "vault *"
	personFamily      = "person *"
	connFamily        = "connection *"
	orgFamily         = "org *"
	attachProject     = "session open-project"
	connectionRequest = "connection request"
	sessionCreate     = "session create"
	approveAllow      = "approve allow"
	approveDeny       = "approve deny"
	approveDefaults   = "approve defaults"
)

// LocalPrincipal is the caller on the daemon's operator socket, which any process of the daemon's uid reaches, an approved agent shell included.
const LocalPrincipal = "local"

// SessionPrefix marks a principal minted for a session. Only the core mints
// one, from the listener a connection arrived on.
const SessionPrefix = "session:"

// DevicePrefix marks a principal minted for a paired device. Only a client
// certificate the daemon's own authority verified mints one.
const DevicePrefix = "device:"

// Principal is who is calling. It is never declared by the caller: it is
// derived from the entry point, because locally the agent and the daemon share
// a uid, so any secret the agent can read it can also replay. Where the
// connection arrives is the one thing an agent does not get to author.
type Principal struct {
	ID      string
	Session string
	Groups  []string
}

// SessionPrincipal is the principal a session's own command socket carries.
func SessionPrincipal(session string) Principal {
	return Principal{ID: SessionPrefix + session, Session: session}
}

// DevicePrincipal is the principal of the paired device with the given id. The
// caller must have verified the device's client certificate first.
func DevicePrincipal(id string) Principal {
	return Principal{ID: DevicePrefix + id}
}

// Reserved reports whether id names a principal only the core mints, so a
// caller that merely claims it must not be believed.
func Reserved(id string) bool {
	return id == LocalPrincipal || strings.HasPrefix(id, SessionPrefix) || strings.HasPrefix(id, DevicePrefix)
}

// Subject is the session a verb names, resolved by the caller from the parsed
// arguments. InSubtree reports that it is the calling session itself or one
// whose parent chain reaches it.
type Subject struct {
	Session   string
	InSubtree bool
	Person    string
}

// ConnectorClass is how a verb of a connector family is gated, derived by the
// caller from what the connector declares: the [Effect] of an operation, or
// the host's own verbs of the family. Its zero value is a verb no connector
// owns, gated by the role's lists alone.
//
// [Effect]: https://pkg.go.dev/github.com/Herrscherd/herrscher-contracts#Effect
type ConnectorClass int

const (
	// NotConnector is a verb no connector owns.
	NotConnector ConnectorClass = iota
	// ConnectorRead is a read: every role that reads runs it, a session
	// within the access its agent holds.
	ConnectorRead
	// ConnectorAsk changes the service or the catalogue: only the owner and an
	// operator run it, and a session's call, a steward's included, is put to
	// the operator.
	ConnectorAsk
	// ConnectorSend runs at once under the send grant, without per-call approval.
	ConnectorSend
	// ConnectorOperatorOnly is the operator's alone: an admin operation, an
	// access grant, the journal's usage and its prune. It is never put to the
	// operator on a session's behalf.
	ConnectorOperatorOnly
	// ConnectorPropose keeps a proposal in the family's ledger and writes nothing remote.
	ConnectorPropose
)

// Request is one invocation awaiting a verdict, with the access its verb declares.
type Request struct {
	Principal    Principal
	Path         []string
	Contributed  bool
	ReadOnly     bool
	Access       *contracts.Access
	Connector    ConnectorClass
	Rule         Rule
	Subject      Subject
	Person       string
	AccessAnswer bool
}

// Rule is the access a mounted command declares in the command tree. A Request whose Rule is mounted is decided by it, not by
// the lists of this package: its Level is the level of the leaf's effect, which every holder must hold unless the leaf acts on
// the caller itself (Self).
type Rule struct {
	Mounted  bool
	Role     contracts.Role
	Sessions contracts.SessionAccess
	Stewards contracts.SessionAccess
	Level    contracts.Level
	Self     bool
}

func (rule Rule) reaches(holder Holder) bool {
	switch holder {
	case Agent():
		return rule.Sessions == contracts.SessionAll || rule.Sessions == contracts.SessionReads && rule.Level == contracts.LevelRead
	case Steward():
		return rule.Stewards == contracts.SessionAll
	}
	return holder.kind == holdsHuman && contractRole(holder.role).Covers(rule.Role)
}

func contractRole(role Role) contracts.Role {
	switch role {
	case RoleOwner:
		return contracts.RoleOwner
	case RoleOperator:
		return contracts.RoleOperator
	case RoleMember:
		return contracts.RoleMember
	case RoleViewer:
		return contracts.RoleViewer
	case RoleNone:
	}
	return contracts.RoleNone
}

func (rule Rule) sessionAccess(holder Holder) contracts.SessionAccess {
	if holder == Steward() {
		return rule.Stewards
	}
	return rule.Sessions
}

func (req Request) class() ConnectorClass {
	if req.Connector == NotConnector && req.Contributed && req.Access != nil && req.Access.Level == contracts.LevelAdmin {
		return ConnectorOperatorOnly
	}
	return req.Connector
}

func (req Request) classed() Request {
	req.Connector = req.class()
	return req
}

// Undeclared reports whether a plugin verb carries no declared resource and level, which only the owner may run.
func Undeclared(req Request, holder Holder) bool {
	return req.Contributed && req.Access == nil && holder != Human(RoleOwner) && holder != Human(RoleNone)
}

// RefusalKind names why Decide refuses a call, so the host words the refusal in the caller's language.
type RefusalKind int

const (
	// RefusalNone is the zero value, given when Decide allows the call.
	RefusalNone RefusalKind = iota
	// RefusalOtherSession is a session that is neither the caller's own nor one it delegated.
	RefusalOtherSession
	// RefusalOtherPerson is a session that belongs to another person than the one the caller acts for.
	RefusalOtherPerson
	// RefusalNeverForSession is a verb never run for a session, even with the operator's approval.
	RefusalNeverForSession
	// RefusalSessionCreate is a session asking to open a session, which it must delegate instead.
	RefusalSessionCreate
	// RefusalSessionAlone is a verb a session may not run alone.
	RefusalSessionAlone
	// RefusalNeedsRole is a verb that a role above the caller's runs.
	RefusalNeedsRole
	// RefusalNoRole is a verb no role may run.
	RefusalNoRole
	// RefusalNoLevel is a verb whose declared level the caller's role does not reach.
	RefusalNoLevel
	// RefusalSessionUnnamed is a session lifecycle verb that names no session, so its target cannot be placed in the subtree.
	RefusalSessionUnnamed
	// RefusalNoPrincipal is a call that names no identity and asks for a verb that changes something.
	RefusalNoPrincipal
	// RefusalAttachOther is a session asking to attach another session to a project, even one it delegated: only its own session is attached by it.
	RefusalAttachOther
)

// Refusal is the reason Decide gives for refusing a call, and the facts its wording names.
type Refusal struct {
	Kind       RefusalKind
	Verb       string
	Session    string
	OwnSession string
	Owner      string
	Principal  string
	Person     string
	Held       Holder
	Needed     Role
	Level      contracts.Level
}

type definition struct {
	allowAll bool
	allow    []string
	deny     []string
	exempt   []string
	plugins  bool
}

func definitionOf(holder Holder) (definition, bool) {
	switch holder {
	case Human(RoleOwner):
		return definition{allowAll: true, plugins: true}, true
	case Human(RoleOperator):
		return definition{allowAll: true, deny: append([]string{roleFamily, "device approve", vaultFamily}, mcpWrites()...), exempt: roleMapVerbs(), plugins: true}, true
	case Human(RoleMember):
		return definition{allow: append(append(viewerVerbs(), agentVerbs()...), memberVerbs()...), deny: agentDenies(), exempt: append([]string{connectionRequest}, memberConnectionVerbs()...)}, true
	case Human(RoleViewer):
		return definition{allow: viewerVerbs()}, true
	case Agent():
		allow := append(append(agentVerbs(), sessionLifecycleVerbs()...), sessionTitleVerbs()...)
		allow = append(allow, attachProject)
		return definition{allow: allow, deny: agentDenies(), exempt: []string{connectionRequest}, plugins: true}, true
	case Steward():
		return definition{allowAll: true, deny: append(neverForSessions(), stewardAsks()...), plugins: true}, true
	}
	return definition{}, false
}

const (
	roleMapAdd    = "role map add"
	roleMapRemove = "role map remove"
	roleMapList   = "role map list"
)

func roleMapVerbs() []string {
	return []string{roleMapAdd, roleMapRemove, roleMapList}
}

func agentVerbs() []string {
	return []string{
		"session send", "session seed", "session handoff",
		"session delegate", "session fanout", "session route", "session seal", "session merge", "session done", "session relay",
		"session list", "session info", "session log", "session history", "session context", "session watch", "session who", "session scrollback", "session checkpoints",
		"session pr open", "session pr status", "session pr checks", "session pr comments", "session pr reply",
		"session pr ready", "session pr resolve", "session pr comment-line",
		"session issue open", "session issue comment",
		"agent list", "agent show",
		"memory restore",
		"approve ask", "approve list", "approve granted", "approve rules",
		"schedule list", "host list", "connect status",
		"session issue list", "session issue show",
		connectionRequest,
	}
}

func agentDenies() []string {
	return append([]string{
		approveAllow, approveDeny, "approve rule", "approve mode",
		"host add", "host check", "host provision", "host rm", roleFamily, deviceFamily, personFamily, connFamily, vaultFamily,
		"schedule add", "schedule rm", "schedule run", "schedule pause", "schedule resume",
		sessionCreate,
		"session resume",
		"session switch", "session set-budget",
	}, append(mcpWrites(), mcpHeader)...)
}

func sessionLifecycleVerbs() []string {
	return []string{"session close", "session archive", "session interrupt"}
}

func sessionTitleVerbs() []string {
	return []string{"session set-title"}
}

func isSessionLifecycle(verb string) bool {
	return slices.Contains(sessionLifecycleVerbs(), verb)
}

func isUnnamedRefused(verb string) bool {
	return isSessionLifecycle(verb) || verb == "session end" || verb == attachProject
}

// StewardAct reports whether a steward's run of path is announced as a steward act rather than a direct one.
func StewardAct(holder Holder, req Request) bool {
	return holder == Steward() && (!AgentRuns(req) || isSessionLifecycle(strings.Join(req.Path, " ")))
}

func viewerVerbs() []string {
	return []string{
		"session list", "session info", "session log", "session history", "session context", "session watch", "session who", "session scrollback", "session checkpoints",
		"agent list", "agent show",
		"approve list", "approve granted", "approve rules",
		"host list",
		"schedule list",
		"session issue list", "session issue show",
		"connect status",
		"session pr status", "session pr show", "session pr checks", "session pr comments", "session get-mode",
		"org join", "org leave", "org members", "org usage",
	}
}

func memberVerbs() []string {
	return append([]string{"session changes", "session commits", "org create", "org invite", "org remove"}, memberConnectionVerbs()...)
}

func memberConnectionVerbs() []string {
	return []string{"connection move", "connection share", "connection unshare", "connection default"}
}

func levelRefused(req Request, holder Holder) bool {
	level, judged := req.level()
	return judged && !slices.Contains(holder.Levels(), level)
}

func (req Request) level() (contracts.Level, bool) {
	if req.Rule.Mounted {
		return req.Rule.Level, !req.Rule.Self
	}
	if req.Access == nil || req.Contributed || req.Connector != NotConnector {
		return 0, false
	}
	return req.Access.Level, true
}

func neverForSessions() []string {
	return append([]string{roleFamily, deviceFamily, personFamily, connFamily, orgFamily, approveAllow, approveDeny, approveDefaults, vaultFamily}, append(mcpWrites(), mcpHeader)...)
}

const (
	mcpAdd     = "mcp add"
	mcpRemove  = "mcp remove"
	mcpRestart = "mcp restart"
	mcpImport  = "mcp import"
	mcpEnable  = "mcp enable"
	mcpDisable = "mcp disable"
	mcpRule    = "mcp rule"
	mcpHeader  = "mcp header"
)

func mcpWrites() []string {
	return []string{mcpAdd, mcpRemove, mcpRestart, mcpImport, mcpEnable, mcpDisable, mcpRule}
}

func stewardAsks() []string {
	return append([]string{"approve rule", "approve mode", sessionCreate}, mcpWrites()...)
}

func isNeverForSessions(req Request, holder Holder) bool {
	if req.Connector == ConnectorOperatorOnly {
		return true
	}
	if req.Rule.Mounted {
		return req.Rule.sessionAccess(holder) == contracts.SessionNever
	}
	verb := strings.Join(req.Path, " ")
	for _, pattern := range neverForSessions() {
		if match(pattern, verb) {
			return true
		}
	}
	return false
}

// Escalable reports whether a request the role refuses may be put to the operator instead:
// a session asking for a verb its role does not run, inside its own subtree, and never a verb
// that grants rights or answers an approval. A session lifecycle verb (close, archive, interrupt)
// aimed at a session outside its subtree is also put to the operator, unless that session belongs to another person.
func Escalable(req Request, holder Holder) bool {
	if !holder.isSession() || req.Principal.Session == "" {
		return false
	}
	if Undeclared(req, holder) {
		return false
	}
	verb := strings.Join(req.Path, " ")
	if isUnnamedRefused(verb) && req.Subject.Session == "" {
		return false
	}
	if req.Subject.Session != "" && !req.Subject.InSubtree {
		return isSessionLifecycle(verb) && !req.Contributed && !otherPerson(req)
	}
	classed := req.classed()
	return !permits(holder, classed) && !isNeverForSessions(classed, holder)
}

func otherPerson(req Request) bool {
	return req.Subject.Person != "" && req.Subject.Person != req.Person
}

// Decide answers whether the request may run, and why not when it may not.
func Decide(req Request, holder Holder) (bool, Refusal) {
	verb := strings.Join(req.Path, " ")
	if holder == Human(RoleNone) {
		return decideWithoutRole(req, verb)
	}
	if req.AccessAnswer {
		if req.Principal.Session == "" {
			return true, Refusal{}
		}
		return false, Refusal{Kind: RefusalNeverForSession, Verb: verb}
	}
	if Undeclared(req, holder) {
		return false, Refusal{}
	}
	if req.Principal.Session != "" && isUnnamedRefused(verb) && req.Subject.Session == "" {
		return false, Refusal{Kind: RefusalSessionUnnamed, Verb: verb, Principal: req.Principal.ID}
	}
	if !permits(holder, req.classed()) {
		return false, refusal(req, holder, verb)
	}
	if levelRefused(req, holder) {
		level, _ := req.level()
		return false, Refusal{Kind: RefusalNoLevel, Verb: verb, Principal: req.Principal.ID, Held: holder, Level: level}
	}
	if req.Principal.Session != "" && verb == attachProject && req.Subject.Session != req.Principal.Session {
		return false, Refusal{Kind: RefusalAttachOther, Verb: verb, Session: req.Subject.Session, OwnSession: req.Principal.Session}
	}
	if req.Principal.Session != "" && req.Subject.Session != "" && !req.Subject.InSubtree {
		return false, Refusal{Kind: RefusalOtherSession, Verb: verb, Session: req.Subject.Session, OwnSession: req.Principal.Session}
	}
	if req.Person != "" && req.Subject.Person != "" && req.Subject.Person != req.Person && !ownerOverridesPerson(holder, verb) {
		return false, Refusal{Kind: RefusalOtherPerson, Verb: verb, Session: req.Subject.Session, Owner: req.Subject.Person, Principal: req.Principal.ID, Person: req.Person}
	}
	return true, Refusal{}
}

func ownerOverridesPerson(holder Holder, verb string) bool {
	return holder == Human(RoleOwner) && isFollowVerb(verb)
}

func isFollowVerb(verb string) bool {
	return verb == "session follow" || verb == "session unfollow"
}

func decideWithoutRole(req Request, verb string) (bool, Refusal) {
	if req.Principal.ID == "" && !req.ReadOnly {
		return false, Refusal{Kind: RefusalNoPrincipal, Verb: verb}
	}
	return true, Refusal{}
}

func permits(holder Holder, req Request) bool {
	if req.Connector != NotConnector {
		return connectorPermits(holder, req.Connector)
	}
	if req.Rule.Mounted {
		return req.Rule.reaches(holder)
	}
	def, ok := definitionOf(holder)
	if !ok {
		return false
	}
	verb := strings.Join(req.Path, " ")
	if forbidden(def, verb) {
		return false
	}
	if def.allowAll {
		return true
	}
	if req.Contributed && def.plugins {
		return true
	}
	for _, p := range def.allow {
		if match(p, verb) {
			return true
		}
	}
	return false
}

func forbidden(def definition, verb string) bool {
	for _, p := range def.deny {
		if match(p, verb) && !slices.Contains(def.exempt, verb) {
			return true
		}
	}
	return false
}

func connectorPermits(holder Holder, class ConnectorClass) bool {
	switch holder {
	case Human(RoleOwner), Human(RoleOperator):
		return true
	case Agent(), Steward():
		return class == ConnectorRead || class == ConnectorPropose || class == ConnectorSend
	case Human(RoleViewer), Human(RoleMember):
		return class == ConnectorRead
	}
	return false
}

func isSessionCreate(verb string) bool {
	return verb == sessionCreate
}

func refusal(req Request, holder Holder, verb string) Refusal {
	if holder.isSession() {
		return sessionRefusal(req.classed(), holder)
	}
	for _, candidate := range []Role{RoleViewer, RoleMember, RoleOperator, RoleOwner} {
		if permits(Human(candidate), req.classed()) {
			return Refusal{Kind: RefusalNeedsRole, Verb: verb, Principal: req.Principal.ID, Held: holder, Needed: candidate}
		}
	}
	return Refusal{Kind: RefusalNoRole, Verb: verb}
}

func sessionRefusal(req Request, holder Holder) Refusal {
	verb := strings.Join(req.Path, " ")
	if isNeverForSessions(req, holder) {
		return Refusal{Kind: RefusalNeverForSession, Verb: verb}
	}
	if isSessionCreate(verb) {
		return Refusal{Kind: RefusalSessionCreate, Verb: verb}
	}
	return Refusal{Kind: RefusalSessionAlone, Verb: verb}
}

func match(pattern, verb string) bool {
	if pattern == verb {
		return true
	}
	if family, ok := strings.CutSuffix(pattern, " *"); ok {
		return verb == family || strings.HasPrefix(verb, family+" ")
	}
	return false
}

// ParseSessionHolder is the only way in from a stored name for a session.
func ParseSessionHolder(name string) (Holder, error) {
	switch name {
	case Steward().String():
		return Steward(), nil
	case Agent().String():
		return Agent(), nil
	}
	return Holder{}, unknownRole(clitext.AuthzRoleNotSessionHolder, name, fmt.Sprintf("%q is not a session holder", name))
}

// GrantableToSession reports whether an operator may grant holder to a session:
// steward alone. A session that holds nothing is an agent, not a grant.
func GrantableToSession(holder Holder) bool {
	return slices.Contains(SessionGrantableHolders(), holder)
}

// ParseAssignment is the only way in from a stored assignment. A session holds
// only what GrantableToSession allows; a human holds a grantable role.
func ParseAssignment(principal, name string) (Holder, error) {
	if strings.HasPrefix(principal, SessionPrefix) {
		holder, err := ParseSessionHolder(name)
		if err != nil {
			return Holder{}, err
		}
		if !GrantableToSession(holder) {
			return Holder{}, unknownRole(clitext.AuthzRoleSessionCannotHold, name, fmt.Sprintf("a session cannot hold %q", name))
		}
		return holder, nil
	}
	role, err := ParseRole(name)
	if err != nil {
		return Holder{}, err
	}
	if !Grantable(role) {
		return Holder{}, unknownRole(clitext.AuthzRoleNotGrantable, name, fmt.Sprintf("%q is not grantable", name))
	}
	return Human(role), nil
}

// ParseAssignments parses the whole assignment table, failing on the first entry that is not valid.
func ParseAssignments(raw map[string]string) (map[string]Holder, error) {
	out := make(map[string]Holder, len(raw))
	for _, principal := range slices.Sorted(maps.Keys(raw)) {
		holder, err := ParseAssignment(principal, raw[principal])
		if err != nil {
			return nil, err
		}
		out[principal] = holder
	}
	return out, nil
}

// ParseMappings parses the group-to-role table; a name that is not a role is an error.
func ParseMappings(raw map[string]string) (map[string]Role, error) {
	out := make(map[string]Role, len(raw))
	for group, name := range raw {
		role, err := ParseRole(name)
		if err != nil {
			return nil, err
		}
		out[group] = role
	}
	return out, nil
}

// HoldsHumanAssignment reports whether the table grants a role to anyone but a session, which is what turns every other human into a viewer.
func HoldsHumanAssignment(assignments map[string]Holder) bool {
	for principal := range assignments {
		if !strings.HasPrefix(principal, SessionPrefix) {
			return true
		}
	}
	return false
}

// HolderOf resolves who a principal is for the call, given the assignment table.
// local is always owner. A session is steward when the table grants it that,
// and agent otherwise. A device or a human takes its assignment, or viewer when
// the table holds a human grant, or no role when it holds none. That last one
// is what makes an upgrade a no-op for humans, and the first human grant a
// cliff: the verb that writes it says so.
func HolderOf(principal Principal, assignments map[string]Holder) Holder {
	if principal.ID == LocalPrincipal {
		return Human(RoleOwner)
	}
	if principal.Session != "" {
		if assignments[principal.ID] == Steward() {
			return Steward()
		}
		return Agent()
	}
	if strings.HasPrefix(principal.ID, DevicePrefix) {
		if holder, ok := assignments[principal.ID]; ok {
			return holder
		}
		return Human(RoleViewer)
	}
	if !HoldsHumanAssignment(assignments) {
		return Human(RoleNone)
	}
	if holder, ok := assignments[principal.ID]; ok {
		return holder
	}
	return Human(RoleViewer)
}

// SessionGrantableHolders lists the holders a session may be granted, for a message that has to name them.
func SessionGrantableHolders() []Holder {
	return []Holder{Steward()}
}

// MappableRole reports whether role may be the role a group is mapped to.
func MappableRole(role Role) bool {
	return role == RoleMember || role == RoleViewer
}

// MappableRoles lists the roles a group may be mapped to, sorted by name.
func MappableRoles() []Role {
	var out []Role
	for _, role := range []Role{RoleOwner, RoleOperator, RoleMember, RoleViewer} {
		if MappableRole(role) {
			out = append(out, role)
		}
	}
	return sortedByName(out)
}

func sortedByName(roles []Role) []Role {
	slices.SortFunc(roles, func(a, b Role) int { return strings.Compare(a.String(), b.String()) })
	return roles
}

// MappedRole returns the highest role the mappings give to any of groups.
func MappedRole(groups []string, mappings map[string]Role) (Role, bool) {
	best := -1
	for _, group := range groups {
		role, ok := mappings[group]
		if !ok || !MappableRole(role) {
			continue
		}
		if idx := slices.Index(roleOrder(), role); idx > best {
			best = idx
		}
	}
	if best < 0 {
		return RoleNone, false
	}
	return roleOrder()[best], true
}

// Highest returns the higher of a held holder and a mapped role. Only a human
// ranks on the ladder, and a role outside it counts below viewer.
func Highest(held Holder, mapped Role) Holder {
	if held.kind != holdsHuman {
		return held
	}
	if slices.Index(roleOrder(), mapped) > slices.Index(roleOrder(), held.role) {
		return Human(mapped)
	}
	return held
}

func roleOrder() []Role {
	return []Role{RoleViewer, RoleMember, RoleOperator, RoleOwner}
}

// Grantable reports whether role is one an operator may assign. A session is
// not: it holds steward or nothing, and writing a role into the table by hand
// would be claiming a human is a session.
func Grantable(role Role) bool {
	switch role {
	case RoleOwner, RoleOperator, RoleMember, RoleViewer:
		return true
	case RoleNone:
	}
	return false
}

// GrantableRoles lists them, sorted by name, for a message that has to name the choice.
func GrantableRoles() []Role {
	return sortedByName([]Role{RoleOwner, RoleOperator, RoleMember, RoleViewer})
}

// Scope is what a role runs, as data: the verbs it allows and refuses, and what it adds beyond them.
type Scope struct {
	Defined        bool
	AllowAll       bool
	Allow          []string
	Deny           []string
	Plugins        bool
	ConnectorReads bool
}

// Verb is one command as the host knows it: the facts a Request is built from.
type Verb struct {
	Path        []string
	Contributed bool
	ReadOnly    bool
	Access      *contracts.Access
	Connector   ConnectorClass
	Rule        Rule
}

// RequestOf is the one construction of the Request a verb is judged by. authorize adds the caller's principal, subject and
// person to it; Describe judges the bare verb.
func RequestOf(verb Verb) Request {
	return Request{Path: verb.Path, Contributed: verb.Contributed, ReadOnly: verb.ReadOnly, Access: verb.Access, Connector: verb.Connector, Rule: verb.Rule}
}

// Describe returns what a holder runs among verbs, for `role show`. A verb is in Allow when Decide allows RequestOf(verb) for
// the holder, and in Deny otherwise. That request names no principal, session or argument, so the guards that depend on one
// are not in the description (command-tree.md, « Décisions hors arbre »). The caller puts it in words.
func Describe(holder Holder, verbs []Verb) Scope {
	def, ok := definitionOf(holder)
	scope := Scope{Defined: ok}
	if ok {
		scope.AllowAll = def.allowAll
		scope.Plugins = def.plugins && !def.allowAll
		scope.ConnectorReads = !def.allowAll
	}
	for _, verb := range verbs {
		name := strings.Join(verb.Path, " ")
		if allowed, _ := Decide(RequestOf(verb), holder); allowed {
			scope.Allow = append(scope.Allow, name)
		} else {
			scope.Deny = append(scope.Deny, name)
		}
	}
	slices.Sort(scope.Allow)
	slices.Sort(scope.Deny)
	return scope
}

func readWords() []string {
	return []string{"list", "show", "get", "read", "status", "info", "checks", "comments", "log", "history", "search", "locate", "who", "scrollback", "watch", "checkpoints"}
}

// Writes reports whether a verb changes something, which the daemon announces when a session runs it unless the command
// declares it is not announced.
// A verb that declared itself read only is a read. Among the daemon's own verbs, so is what a viewer runs and a verb whose
// last word names a read; a plugin's verb is a read only when it declared it. approve ask says so on its own.
// A connector verb is declared read only exactly when its class is a read.
func Writes(req Request) bool {
	verb := strings.Join(req.Path, " ")
	if req.ReadOnly || verb == "approve ask" || len(req.Path) == 0 {
		return false
	}
	if req.Contributed {
		return true
	}
	last, _, _ := strings.Cut(req.Path[len(req.Path)-1], "-")
	if slices.Contains(readWords(), last) {
		return false
	}
	req.Connector = NotConnector
	return !permits(Human(RoleViewer), req)
}

// AgentRuns reports whether a plain session runs the verb without asking, which is what tells a read from a configuration change.
func AgentRuns(req Request) bool {
	return permits(Agent(), req)
}
