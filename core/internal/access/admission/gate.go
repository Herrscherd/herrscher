package admission

import (
	"context"
	"slices"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvaldesk"
	"github.com/Herrscherd/herrscher/core/internal/approval/consent"
	"github.com/Herrscherd/herrscher/core/internal/authz"
)

// People knows the person behind each caller, and the roles given to them.
type People interface {
	Linked(identity string) (string, bool)
	LinkOwner(identity string) error
	Acting(principal authz.Principal) string
	OwnerOf(session string) string
	Guest(session string) bool
	InSubtree(caller, target string) bool
	Assignments() (map[string]authz.Holder, error)
	Mappings() (map[string]authz.Role, error)
}

// Questions are the questions about a connection that wait for an answer.
type Questions interface {
	Asked(id string) bool
	IsPick(value string) bool
	Picked(value string) (string, bool)
}

// ChoiceVerbs are the paths of the commands that give a session what a person chose, and what a person wrote.
type ChoiceVerbs struct {
	Pick []string
	Send []string
}

// Needs holds what the gate reads to judge a call.
type Needs struct {
	Commands      *cli.Registry
	VerbOf        func(path []string) authz.Verb
	People        People
	DeclaresOwner func(identity string) bool
	LinkFailed    func(identity string, err error)
	Refusals      Refusals
	Check         func(ctx context.Context, call Call) error
	Canonical     func(path []string, input command.Input) (string, bool)
	Choices       ChoiceVerbs
	Questions     Questions
	Consent       *consent.Broker
	Waiting       *approvaldesk.Desk
	Restarts      *Restarts
	Announce      func(session string, notice contracts.Notice)
}

// Gate decides whether a caller may run a command.
type Gate struct {
	Needs
}

// New returns the gate that judges with needs.
func New(needs Needs) *Gate {
	return &Gate{Needs: needs}
}

// Call is one command a caller wants to run.
type Call struct {
	Principal authz.Principal
	Path      []string
	Input     command.Input
	Args      []string
}

// Means says what let a session run a command.
type Means int

// A session runs a command by its own right, by the steward role it was given, or because a person was asked.
const (
	Direct Means = iota
	Steward
	Asked
)

// Grant is what an admitted call may do. Session is empty when nobody is told of the call.
type Grant struct {
	Session  string
	Subject  string
	Means    Means
	Restarts bool
	Holder   authz.Holder
}

// Authorize judges the command line args for the caller that ctx carries.
func (g *Gate) Authorize(ctx context.Context, args []string) (Grant, error) {
	principal := g.Identified(authz.PrincipalFrom(ctx))
	unlinked, err := g.Unlinked(principal)
	if err != nil {
		return Grant{}, err
	}
	if unlinked {
		if g.answersPlainChoice(principal, args) {
			return Grant{}, nil
		}
		return Grant{}, ErrIdentityUnlinked
	}
	holder, err := g.HolderOf(principal)
	if err != nil {
		return Grant{}, err
	}
	return g.AuthorizeHeld(ctx, args, principal, holder)
}

// AuthorizeHeld judges the command line args for a caller whose role is already known.
func (g *Gate) AuthorizeHeld(ctx context.Context, args []string, principal authz.Principal, holder authz.Holder) (Grant, error) {
	path, input, mounted := g.Commands.Index().Resolve(args)
	call := Call{Principal: principal, Path: path, Input: input, Args: args}
	if holder == authz.Human(authz.RoleNone) && mounted {
		if err := g.refuseWithoutRoles(call); err != nil {
			return Grant{}, err
		}
	}
	if !mounted {
		return Grant{}, nil
	}
	if err := g.Check(ctx, call); err != nil {
		return Grant{}, err
	}
	if principal.Session == "" && g.isPlainChoice(path, input) {
		call.Path = g.Choices.Send
	}
	req := authz.RequestOf(g.VerbOf(call.Path))
	req.Principal = principal
	req.Subject = g.subjectOf(call)
	req.Person = g.People.Acting(principal)
	req.AccessAnswer = g.answersQuestion(call)
	mapped, err := g.actsThroughMapping(principal)
	if err != nil {
		return Grant{}, err
	}
	if mapped && !personlessMayReach(req.Subject.Person) {
		return Grant{}, ErrIdentityUnlinked
	}
	return g.verdict(ctx, call, holder, req)
}

func (g *Gate) refuseWithoutRoles(call Call) error {
	if call.Principal.ID == authz.LocalPrincipal || len(call.Path) == 0 {
		return nil
	}
	if facts, mounted := g.Commands.Index().Mounted(call.Path); mounted {
		if refusal := g.Refusals.named(facts.RoleRefusal); refusal != nil {
			return refusal
		}
	}
	return g.refuseUnsafeAnswer(call, authz.Human(authz.RoleNone))
}

func (g *Gate) verdict(ctx context.Context, call Call, holder authz.Holder, req authz.Request) (Grant, error) {
	allowed, why := authz.Decide(req, holder)
	if !allowed && (g.Consent == nil || !authz.Escalable(req, holder)) {
		return Grant{}, &DeniedError{Refusal: why}
	}
	if !req.AccessAnswer {
		if err := g.refuseUnsafeAnswer(call, holder); err != nil {
			return Grant{}, err
		}
	}
	if allowed {
		return g.admitted(call, holder, req)
	}
	return g.escalate(ctx, call)
}

func (g *Gate) admitted(call Call, holder authz.Holder, req authz.Request) (Grant, error) {
	session := call.Principal.Session
	if session == "" {
		return Grant{Holder: holder}, nil
	}
	restarts, err := g.admitRestart(session, req.Path)
	if err != nil {
		return Grant{}, err
	}
	if !authz.Writes(req) || !Announced(g.Commands.Index(), req.Path) {
		return Grant{Holder: holder}, nil
	}
	means := Direct
	if authz.StewardAct(holder, req) {
		means = Steward
	}
	return Grant{Session: session, Subject: g.Shown(call), Means: means, Restarts: restarts, Holder: holder}, nil
}

func (g *Gate) admitRestart(session string, path []string) (bool, error) {
	facts, mounted := g.Commands.Index().Mounted(path)
	if !mounted || !facts.Restarts {
		return false, nil
	}
	return true, g.Restarts.Admit(session)
}

// Announced reports whether a command that a session runs is told to the people who follow the session.
func Announced(index cli.CommandIndex, path []string) bool {
	facts, mounted := index.Mounted(path)
	return !mounted || facts.Announced
}

// MayRun reports whether a caller may run the command at path, whatever its arguments.
func (g *Gate) MayRun(principal authz.Principal, path []string) bool {
	holder, err := g.HolderOf(principal)
	if err != nil || holder == authz.Human(authz.RoleNone) {
		return false
	}
	req := authz.RequestOf(g.VerbOf(path))
	req.Principal = principal
	allowed, _ := authz.Decide(req, holder)
	return allowed
}

// Target returns the session that a command line names, or nothing when it names none.
func (g *Gate) Target(args []string) string {
	path, input, mounted := g.Commands.Index().Resolve(args)
	if !mounted {
		return ""
	}
	return g.sessionNamed(path, input)
}

func (g *Gate) sessionNamed(path []string, input command.Input) string {
	facts, mounted := g.Commands.Index().Mounted(path)
	if !mounted || facts.SessionParam == "" {
		return ""
	}
	return strings.TrimSpace(input.Get(facts.SessionParam))
}

func (g *Gate) subjectOf(call Call) authz.Subject {
	name := g.sessionNamed(call.Path, call.Input)
	if name == "" {
		return authz.Subject{}
	}
	caller := call.Principal.Session
	return authz.Subject{
		Session:   name,
		Person:    g.People.OwnerOf(name),
		InSubtree: caller != "" && g.People.InSubtree(caller, name),
	}
}

// Subject writes the call as the rules read it.
func (g *Gate) Subject(call Call) string {
	if canonical, ok := g.Canonical(call.Path, call.Input); ok {
		return canonical
	}
	if g.Commands.Index().Rejects(call.Args) {
		return g.redacted(call)
	}
	return cli.CommandLine(call.Args)
}

// Shown writes the call as a person reads it, without its secrets.
func (g *Gate) Shown(call Call) string {
	if g.Commands.Secretive(call.Path) || g.Commands.Masks(call.Path, call.Input) {
		return g.redacted(call)
	}
	return g.Subject(call)
}

func (g *Gate) redacted(call Call) string {
	return cli.CommandLine(g.Commands.Redacted(call.Path, call.Input))
}

func (g *Gate) isPlainChoice(path []string, input command.Input) bool {
	value := input.Get(paramValue)
	return slices.Equal(path, g.Choices.Pick) && !g.isPick(value)
}
