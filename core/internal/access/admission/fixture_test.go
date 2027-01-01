package admission

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvaldesk"
	"github.com/Herrscherd/herrscher/core/internal/approval/consent"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/localized"
)

const (
	leo      = "chat:leo"
	sam      = "chat:sam"
	stranger = "chat:zoe"
	question = "q1"
	answer   = "oak-answer"
)

var errOwnerCommand = localized.NewSentinel(clitext.FaultRoleNeedsLocal, "only the owner runs this")

type town struct {
	persons  map[string]string
	owners   map[string]string
	guests   []string
	parents  map[string]string
	roles    map[string]authz.Holder
	groups   map[string]authz.Role
	failure  error
	unlinked error
}

func newTown() *town {
	return &town{
		persons: map[string]string{leo: "leo", sam: "sam"},
		owners:  map[string]string{"api": "leo", "worker": "leo", "samshop": "sam", "lobby": ""},
		guests:  []string{"lobby"},
		parents: map[string]string{"worker": "api"},
		roles:   make(map[string]authz.Holder),
		groups:  make(map[string]authz.Role),
	}
}

func (t *town) Linked(identity string) (string, bool) {
	person, linked := t.persons[identity]
	return person, linked
}

func (t *town) LinkOwner(identity string) error {
	if t.unlinked != nil {
		return t.unlinked
	}
	t.persons[identity] = authz.LocalPersonID
	return nil
}

func (t *town) Acting(principal authz.Principal) string {
	if principal.Session != "" {
		return t.owners[principal.Session]
	}
	return t.persons[principal.ID]
}

func (t *town) OwnerOf(session string) string { return t.owners[session] }
func (t *town) Guest(session string) bool     { return slices.Contains(t.guests, session) }

func (t *town) InSubtree(caller, target string) bool {
	return caller == target || t.parents[target] == caller
}

func (t *town) Assignments() (map[string]authz.Holder, error) { return t.roles, t.failure }
func (t *town) Mappings() (map[string]authz.Role, error)      { return t.groups, t.failure }

type offers struct{}

func (offers) Asked(id string) bool               { return id == question }
func (offers) IsPick(value string) bool           { return value == answer }
func (offers) Picked(value string) (string, bool) { return question, value == answer }

type silentRoom struct{}

func (silentRoom) Show(context.Context, approvaldesk.Waiting)          {}
func (silentRoom) Remind(context.Context, string)                      {}
func (silentRoom) Close(string, approvaldesk.Outcome)                  {}
func (silentRoom) Agreed(string, approval.Request) bool                { return false }
func (silentRoom) Agree(string, approval.Request) bool                 { return true }
func (silentRoom) Risk(string, approval.Request) (approval.Risk, bool) { return 0, false }
func (silentRoom) RecordRisk(string, approval.Request, approval.Risk)  {}
func (silentRoom) Audience(string) approvaldesk.Audience               { return silentRoom{} }
func (silentRoom) RecordApproval(time.Time, bool) error                { return nil }

type world struct {
	*Gate

	town    *town
	desk    *approvaldesk.Desk
	posture consent.Posture
	owner   string
	checked error
	faults  []error
	told    []contracts.Notice
}

func newWorld(t *testing.T) *world {
	t.Helper()
	reg := cli.NewRegistry(clitext.NewMessages())
	if err := reg.MountNative(commandTree(t)...); err != nil {
		t.Fatal(err)
	}
	scene := &world{town: newTown()}
	scene.desk = approvaldesk.New(approvaldesk.Needs{
		Sessions:      silentRoom{},
		Ledger:        silentRoom{},
		Tree:          reg.Index(),
		Hides:         func(approval.Request) bool { return false },
		ReminderAfter: func() time.Duration { return 0 },
		Report:        func(approvaldesk.Trouble) {},
		Now:           time.Now,
		NewID:         func() string { return "a1" },
	})
	scene.Gate = New(Needs{
		Commands:      reg,
		VerbOf:        reg.Index().Verb,
		People:        scene.town,
		DeclaresOwner: func(identity string) bool { return identity == scene.owner },
		LinkFailed:    func(_ string, err error) { scene.faults = append(scene.faults, err) },
		Refusals:      NewRefusals(nil, []error{errOwnerCommand}),
		Check:         func(context.Context, Call) error { return scene.checked },
		Canonical:     func([]string, command.Input) (string, bool) { return "", false },
		Choices:       ChoiceVerbs{Pick: []string{"session", "pick"}, Send: []string{"session", "send"}},
		Questions:     offers{},
		Waiting:       scene.desk,
		Consent: consent.New(consent.Needs{
			Messages:  clitext.NewMessages(),
			Language:  func() i18n.Language { return i18n.English },
			Desk:      scene.desk,
			PostureOf: func(string) consent.Posture { return scene.posture },
		}),
		Announce: func(_ string, notice contracts.Notice) { scene.told = append(scene.told, notice) },
	})
	return scene
}

func commandTree(t *testing.T) []command.TreeNode {
	t.Helper()
	var failures []error
	leaf := func(verb string, effect contracts.Effect) command.LeafNode {
		run := func(context.Context, command.Input) (contracts.Result, error) { return contracts.Result{}, nil }
		return command.Leaf(cli.TreeName(verb, &failures), effect, run)
	}
	named := func(node command.LeafNode) command.LeafNode {
		return node.Access(authz.SessionResource).Param("name", clitext.CmdParamSessionName, true).SessionParam("name")
	}
	nodes := []command.TreeNode{
		command.Family(
			cli.TreeName("session", &failures), contracts.RoleMember,
			leaf("list", contracts.EffectRead).Role(contracts.RoleViewer),
			named(leaf("send", contracts.EffectSend)).ValueParam("token", clitext.CmdParamSessionName, false).Secret(),
			named(leaf("create", contracts.EffectWrite)).SessionRefusal(clitext.HostFaultRefusalSessionCreate).Sessions(command.SessionAsks).Stewards(command.SessionAll),
			named(leaf("close", contracts.EffectWrite)).Lifecycle(true),
			named(leaf("pick", contracts.EffectSend)).Sessions(command.SessionNever).Stewards(command.SessionNever).
				Answers(true).ValueParam("value", clitext.CmdParamSessionName, true),
		).Sessions(command.SessionAll).Stewards(command.SessionAll),
		command.Family(
			cli.TreeName("approve", &failures), contracts.RoleOperator,
			leaf("allow", contracts.EffectAdmin).Answers(true).ValueParam("id", clitext.CmdParamSessionName, false).
				Param("session", clitext.CmdParamSessionName, false).Param("always", clitext.CmdParamSessionName, false),
			leaf("deny", contracts.EffectAdmin).Answers(true).ValueParam("id", clitext.CmdParamSessionName, false),
		).Sessions(command.SessionNever).Stewards(command.SessionNever),
		command.Family(
			cli.TreeName("role", &failures), contracts.RoleOwner,
			leaf("grant", contracts.EffectAdmin).HumanDecides(cli.AlwaysHuman),
		).Sessions(command.SessionNever).Stewards(command.SessionNever).RoleRefusal(string(errOwnerCommand.Key())),
		command.Family(
			cli.TreeName("daemon", &failures), contracts.RoleOwner,
			leaf("restart", contracts.EffectWrite).Restarts(true),
		).Sessions(command.SessionAll).Stewards(command.SessionAll),
	}
	if err := errors.Join(failures...); err != nil {
		t.Fatal(err)
	}
	return nodes
}

func (w *world) as(t *testing.T, principal authz.Principal, line string) (Grant, error) {
	t.Helper()
	return w.Authorize(authz.WithPrincipal(t.Context(), principal), strings.Fields(line))
}

func (w *world) mustAdmit(t *testing.T, principal authz.Principal, line string) Grant {
	t.Helper()
	grant, err := w.as(t, principal, line)
	if err != nil {
		t.Fatalf("%s: %q refused: %v", principal.ID, line, err)
	}
	return grant
}

func (w *world) mustRefuse(t *testing.T, principal authz.Principal, line string, want error) {
	t.Helper()
	if _, err := w.as(t, principal, line); !errors.Is(err, want) {
		t.Fatalf("%s: %q = %v, want %v", principal.ID, line, err, want)
	}
}

func (w *world) mustRefuseFor(t *testing.T, principal authz.Principal, line string, want authz.RefusalKind) {
	t.Helper()
	_, err := w.as(t, principal, line)
	denied, found := errors.AsType[*DeniedError](err)
	if !found || denied.Refusal.Kind != want {
		t.Fatalf("%s: %q = %v, want the refusal %d", principal.ID, line, err, want)
	}
}

func human(identity string) authz.Principal { return authz.Principal{ID: identity} }
