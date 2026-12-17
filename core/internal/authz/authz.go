// Package authz decides whether a caller may run a verb. It is pure: no files,
// no sockets, no clock, no state. The daemon wires it in core/host/authz.go;
// everything worth arguing about is decided here, where a test can argue back.
//
// The shape mirrors core/internal/approval, and for the same reason: a security
// decision that can only be exercised through a live daemon is a decision
// nobody reviews.
package authz

import (
	"slices"
	"sort"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

// Role names a set of verbs. The roles are defined here and not configurable:
// what a role model buys is naming a set of rights, not inventing a language to
// describe new ones. What an operator configures is who holds which.
type Role string

const (
	// RoleNone is the absence of a role, which is not a role that allows
	// nothing. It means the daemon does not decide, and whatever the entry
	// point already enforces stands alone. It is what an install that
	// configured nothing gives its humans, so an upgrade changes nothing for
	// them.
	RoleNone Role = ""
	// RoleOwner runs everything, the role family included.
	RoleOwner Role = "owner"
	// RoleOperator runs everything except role, so a delegate cannot elevate
	// itself. That is the difference between delegating and abdicating.
	RoleOperator Role = "operator"
	// RoleMember is a human who works sessions: it runs what viewer runs and
	// what a session runs, and never configures the daemon or answers an
	// approval.
	RoleMember Role = "member"
	// RoleViewer runs only what reads.
	RoleViewer Role = "viewer"
	// RoleAgent is what a connection on a session's command socket holds.
	RoleAgent Role = "agent"
	// RoleSteward is a session the operator trusts to configure the daemon: it runs everything an operator does except role and answering approvals.
	RoleSteward Role = "steward"
)

const (
	roleFamily        = "role *"
	deviceFamily      = "device *"
	vaultFamily       = "vault *"
	personFamily      = "person *"
	connFamily        = "connection *"
	orgFamily         = "org *"
	projectFamily     = "project *"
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
	Subject      Subject
	Person       string
	AccessAnswer bool
}

func (req Request) class() ConnectorClass {
	if req.Connector == NotConnector && req.Contributed && req.Access != nil && req.Access.Level == contracts.LevelAdmin {
		return ConnectorOperatorOnly
	}
	return req.Connector
}

// Undeclared reports whether a plugin verb carries no declared resource and level, which only the owner may run.
func Undeclared(req Request, role Role) bool {
	return req.Contributed && req.Access == nil && role != RoleOwner && role != RoleNone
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
	Held       Role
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

func definitionOf(role Role) (definition, bool) {
	switch role {
	case RoleOwner:
		return definition{allowAll: true, plugins: true}, true
	case RoleOperator:
		return definition{allowAll: true, deny: append([]string{roleFamily, "device approve", vaultFamily, "settings set"}, mcpWrites()...), exempt: roleMapVerbs(), plugins: true}, true
	case RoleMember:
		return definition{allow: append(append(viewerVerbs(), agentVerbs()...), memberVerbs()...), deny: agentDenies(), exempt: append([]string{connectionRequest}, memberConnectionVerbs()...)}, true
	case RoleViewer:
		return definition{allow: viewerVerbs()}, true
	case RoleAgent:
		return definition{allow: append(append(agentVerbs(), sessionLifecycleVerbs()...), sessionTitleVerbs()...), deny: agentDenies(), exempt: []string{connectionRequest}, plugins: true}, true
	case RoleSteward:
		return definition{allowAll: true, deny: append(neverForSessions(), stewardAsks()...), plugins: true}, true
	case RoleNone:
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
		"commands", "whoami", "ui contributions", "ui catalog", "settings describe",
		"session send", "session seed", "session handoff",
		"session delegate", "session fanout", "session route", "session seal", "session merge", "session done", "session relay",
		"session list", "session info", "session log", "session history", "session context", "session watch", "session who", "session scrollback", "session checkpoints",
		"session pr open", "session pr status", "session pr checks", "session pr comments", "session pr reply",
		"session pr ready", "session pr resolve", "session pr comment-line",
		"session issue open", "session issue comment",
		"agent list", "agent show",
		"models list",
		"memory search", "memory locate", "memory record", "memory unlink", "memory restore",
		"approve ask", "approve list", "approve granted", "approve rules",
		"health", "usage", "skill list", "schedule list", "host list", "plugin list", "connect status", "setup check", "env get", "env request",
		"config get", "session issue list", "session issue show",
		connectionRequest,
	}
}

func agentDenies() []string {
	return append([]string{
		approveAllow, approveDeny, "approve rule", "approve mode",
		"host add", "host check", "host provision", "host rm", roleFamily, deviceFamily, personFamily, connFamily, vaultFamily,
		"schedule add", "schedule rm", "schedule run", "schedule pause", "schedule resume",
		"service *", "set *", "plugin add", "plugin rm",
		"memory forget",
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
	return isSessionLifecycle(verb) || verb == "session end"
}

// StewardAct reports whether a steward's run of path is announced as a steward act rather than a direct one.
func StewardAct(role Role, path []string, contributed bool, class ConnectorClass) bool {
	return role == RoleSteward && (!AgentRuns(path, contributed, class) || isSessionLifecycle(strings.Join(path, " ")))
}

func viewerVerbs() []string {
	return []string{
		"commands", "whoami", "routes",
		"ui contributions", "ui catalog", "ui prefs get", "settings describe", "ui apps list", "ui apps get",
		"session list", "session info", "session log", "session history", "session context", "session watch", "session who", "session scrollback", "session checkpoints",
		"agent list", "agent show",
		"models list",
		"approve list", "approve granted", "approve rules",
		"host list",
		"schedule list",
		"memory search", "memory locate",
		"session issue list", "session issue show",
		"health", "usage", "skill list", "config get", "env get", "plugin list", "connect status", "setup check",
		"session pr status", "session pr show", "session pr checks", "session pr comments", "worktree list", "worktree branches", "session get-mode",
		"org join", "org leave", "org members", "org usage",
		"project list", "project show", "project join",
	}
}

func memberVerbs() []string {
	return append([]string{"session changes", "session commits", "ui prefs set", "ui prefs reset", "settings get", "ui apps set", "ui apps delete", "org create", "org invite", "org remove", "project add", "project remove", "project role", "project host-add", "project visibility", "project abbrev-set", "project abbrev-clear", "project element", "project invite", "project invite-revoke"}, memberConnectionVerbs()...)
}

func memberConnectionVerbs() []string {
	return []string{"connection move", "connection share", "connection unshare", "connection default"}
}

func levelsOf(role Role) []contracts.Level {
	switch role {
	case RoleOwner, RoleOperator, RoleSteward:
		return []contracts.Level{contracts.LevelRead, contracts.LevelWrite, contracts.LevelSend, contracts.LevelAdmin}
	case RoleMember, RoleAgent:
		return []contracts.Level{contracts.LevelRead, contracts.LevelWrite, contracts.LevelSend}
	case RoleViewer:
		return []contracts.Level{contracts.LevelRead}
	case RoleNone:
	}
	return nil
}

func levelRefused(req Request, role Role) bool {
	return req.Access != nil && !req.Contributed && req.Connector == NotConnector && !slices.Contains(levelsOf(role), req.Access.Level)
}

func neverForSessions() []string {
	return append([]string{roleFamily, deviceFamily, personFamily, connFamily, orgFamily, projectFamily, approveAllow, approveDeny, approveDefaults, vaultFamily, "ui prefs *", "ui apps *", "settings get", "settings set"}, append(mcpWrites(), mcpHeader)...)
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
	return append([]string{"approve rule", "approve mode", sessionCreate, "config set", "config unset", "env set", "env unset"}, mcpWrites()...)
}

func isNeverForSessions(verb string, class ConnectorClass) bool {
	if class == ConnectorOperatorOnly {
		return true
	}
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
func Escalable(req Request, role Role) bool {
	if (role != RoleAgent && role != RoleSteward) || req.Principal.Session == "" {
		return false
	}
	if Undeclared(req, role) {
		return false
	}
	verb := strings.Join(req.Path, " ")
	if isUnnamedRefused(verb) && req.Subject.Session == "" {
		return false
	}
	if req.Subject.Session != "" && !req.Subject.InSubtree {
		return isSessionLifecycle(verb) && !req.Contributed && !otherPerson(req)
	}
	return !permits(role, verb, req.Contributed, req.class()) && !isNeverForSessions(verb, req.class())
}

func otherPerson(req Request) bool {
	return req.Subject.Person != "" && req.Subject.Person != req.Person
}

// Decide answers whether the request may run, and why not when it may not.
func Decide(req Request, role Role) (bool, Refusal) {
	verb := strings.Join(req.Path, " ")
	if role == RoleNone {
		return decideWithoutRole(req, verb)
	}
	if req.AccessAnswer {
		if req.Principal.Session == "" {
			return true, Refusal{}
		}
		return false, Refusal{Kind: RefusalNeverForSession, Verb: verb}
	}
	if Undeclared(req, role) {
		return false, Refusal{}
	}
	if req.Principal.Session != "" && isUnnamedRefused(verb) && req.Subject.Session == "" {
		return false, Refusal{Kind: RefusalSessionUnnamed, Verb: verb, Principal: req.Principal.ID}
	}
	if !permits(role, verb, req.Contributed, req.class()) {
		return false, refusal(req, role, verb)
	}
	if levelRefused(req, role) {
		return false, Refusal{Kind: RefusalNoLevel, Verb: verb, Principal: req.Principal.ID, Held: role, Level: req.Access.Level}
	}
	if req.Principal.Session != "" && req.Subject.Session != "" && !req.Subject.InSubtree {
		return false, Refusal{Kind: RefusalOtherSession, Verb: verb, Session: req.Subject.Session, OwnSession: req.Principal.Session}
	}
	if req.Person != "" && req.Subject.Person != "" && req.Subject.Person != req.Person && !ownerOverridesPerson(role, verb) {
		return false, Refusal{Kind: RefusalOtherPerson, Verb: verb, Session: req.Subject.Session, Owner: req.Subject.Person, Principal: req.Principal.ID, Person: req.Person}
	}
	return true, Refusal{}
}

func ownerOverridesPerson(role Role, verb string) bool {
	return role == RoleOwner && isFollowVerb(verb)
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

func permits(role Role, verb string, contributed bool, class ConnectorClass) bool {
	def, ok := definitionOf(role)
	if !ok {
		return false
	}
	if class != NotConnector {
		return connectorPermits(role, class)
	}
	for _, p := range def.deny {
		if match(p, verb) && !slices.Contains(def.exempt, verb) {
			return false
		}
	}
	if def.allowAll {
		return true
	}
	if contributed && def.plugins {
		return true
	}
	for _, p := range def.allow {
		if match(p, verb) {
			return true
		}
	}
	return false
}

func connectorPermits(role Role, class ConnectorClass) bool {
	switch role {
	case RoleOwner, RoleOperator:
		return true
	case RoleAgent, RoleSteward:
		return class == ConnectorRead || class == ConnectorPropose || class == ConnectorSend
	case RoleViewer, RoleMember:
		return class == ConnectorRead
	case RoleNone:
	}
	return false
}

func isSessionCreate(verb string) bool {
	return verb == sessionCreate
}

func refusal(req Request, role Role, verb string) Refusal {
	if role == RoleAgent || role == RoleSteward {
		return sessionRefusal(verb, req.class())
	}
	for _, candidate := range []Role{RoleViewer, RoleMember, RoleOperator, RoleOwner} {
		if permits(candidate, verb, req.Contributed, req.class()) {
			return Refusal{Kind: RefusalNeedsRole, Verb: verb, Principal: req.Principal.ID, Held: role, Needed: candidate}
		}
	}
	return Refusal{Kind: RefusalNoRole, Verb: verb}
}

func sessionRefusal(verb string, class ConnectorClass) Refusal {
	if isNeverForSessions(verb, class) {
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

// RoleOf resolves the role a principal holds, given the assignment table.
// The caller flattens the stored assignments down to principal and role name
// before calling: the display label decides nothing, so the pure package has no
// reason to know the shape it is stored in.
//
// Three rules carry the defaults. local is always owner. A session is agent,
// or steward when the table grants it that. A gateway principal takes its
// assignment, or viewer when the table holds a human grant, or no role when
// it holds none. That last one is what makes an upgrade a no-op for humans, and
// the first human grant a cliff: the verb that writes it says so.
func RoleOf(principal Principal, assignments map[string]string) Role {
	if principal.ID == LocalPrincipal {
		return RoleOwner
	}
	if principal.Session != "" {
		if Role(assignments[principal.ID]) == RoleSteward {
			return RoleSteward
		}
		return RoleAgent
	}
	if strings.HasPrefix(principal.ID, DevicePrefix) {
		if name, ok := assignments[principal.ID]; ok && Grantable(name) {
			return Role(name)
		}
		return RoleViewer
	}
	if !HoldsHumanAssignment(assignments) {
		return RoleNone
	}
	if name, ok := assignments[principal.ID]; ok && Grantable(name) {
		return Role(name)
	}
	return RoleViewer
}

// HoldsHumanAssignment reports whether the table grants a role to anyone but a session, which is what turns every other human into a viewer.
func HoldsHumanAssignment(assignments map[string]string) bool {
	for principal := range assignments {
		if !strings.HasPrefix(principal, SessionPrefix) {
			return true
		}
	}
	return false
}

// SessionGrantableRoles lists the roles a session principal can be granted, for a message that has to name the choice.
func SessionGrantableRoles() []string {
	return []string{string(RoleSteward)}
}

// GrantableToSession reports whether name is a role an operator may assign to a session principal: steward alone.
func GrantableToSession(name string) bool {
	return Role(name) == RoleSteward
}

// MappableRole reports whether name may be the role a group is mapped to.
func MappableRole(name string) bool {
	return Role(name) == RoleMember || Role(name) == RoleViewer
}

// MappedRole returns the highest role the mappings give to any of groups.
func MappedRole(groups []string, mappings map[string]string) (Role, bool) {
	best := -1
	for _, group := range groups {
		name, ok := mappings[group]
		if !ok || !MappableRole(name) {
			continue
		}
		if idx := slices.Index(roleOrder(), Role(name)); idx > best {
			best = idx
		}
	}
	if best < 0 {
		return "", false
	}
	return roleOrder()[best], true
}

// Highest returns the higher of two roles, a role outside the human ladder counting below viewer.
func Highest(held, mapped Role) Role {
	if slices.Index(roleOrder(), mapped) > slices.Index(roleOrder(), held) {
		return mapped
	}
	return held
}

func roleOrder() []Role {
	return []Role{RoleViewer, RoleMember, RoleOperator, RoleOwner}
}

// Grantable reports whether name is a role an operator may assign. agent is
// not: it is what the entry point already answers, and writing it into the
// table by hand would be claiming a human is a session.
func Grantable(name string) bool {
	switch Role(name) {
	case RoleOwner, RoleOperator, RoleMember, RoleViewer:
		return true
	case RoleNone, RoleAgent, RoleSteward:
	}
	return false
}

// GrantableRoles lists them, sorted, for a message that has to name the choice.
func GrantableRoles() []string {
	out := []string{string(RoleOwner), string(RoleOperator), string(RoleMember), string(RoleViewer)}
	sort.Strings(out)
	return out
}

// Known reports whether name is a role this package defines at all, grantable
// or not. The daemon calls it when it reads the table, and says once what it
// found: a name nobody defines falls back to viewer, and falling back in
// silence is how a typo becomes a permission nobody can explain.
func Known(name string) bool {
	_, ok := definitionOf(Role(name))
	return ok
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

// Describe returns what a role runs, for `role show` and `role list`; the caller puts it in words.
func Describe(role Role) Scope {
	def, ok := definitionOf(role)
	if !ok {
		return Scope{}
	}
	return Scope{
		Defined:        true,
		AllowAll:       def.allowAll,
		Allow:          def.allow,
		Deny:           def.deny,
		Plugins:        def.plugins && !def.allowAll,
		ConnectorReads: !def.allowAll,
	}
}

func readWords() []string {
	return []string{"list", "show", "get", "read", "status", "info", "checks", "comments", "log", "history", "search", "locate", "who", "scrollback", "watch", "checkpoints"}
}

// Writes reports whether a verb changes something, which is what the daemon announces when a session runs it.
// A verb that declared itself read only is a read. Among the daemon's own verbs, so is what a viewer runs and a verb whose
// last word names a read; a plugin's verb is a read only when it declared it. approve ask and env request say so on their own.
// A connector verb is declared read only exactly when its class is a read.
func Writes(path []string, contributed, declaredRead bool) bool {
	verb := strings.Join(path, " ")
	if declaredRead || verb == "approve ask" || verb == "env request" || len(path) == 0 {
		return false
	}
	if contributed {
		return true
	}
	last, _, _ := strings.Cut(path[len(path)-1], "-")
	if slices.Contains(readWords(), last) {
		return false
	}
	return !permits(RoleViewer, verb, contributed, NotConnector)
}

// AgentRuns reports whether a plain session runs the verb without asking, which is what tells a read from a configuration change.
func AgentRuns(path []string, contributed bool, class ConnectorClass) bool {
	return permits(RoleAgent, strings.Join(path, " "), contributed, class)
}
