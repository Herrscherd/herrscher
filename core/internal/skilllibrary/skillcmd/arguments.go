package skillcmd

import (
	"context"
	"io/fs"
	"os"
	"strconv"
	"strings"

	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/skilllibrary"
)

const (
	ownerMe      = "me"
	ownerProject = "project:"
	ownerOrg     = "org:"
	ownerPerson  = "person:"
)

func (c commands) reader(ctx context.Context) authz.Actor {
	actor, err := c.Acting(ctx)
	if err != nil {
		return authz.Actor{}
	}
	return actor
}

func (c commands) writer(ctx context.Context) (authz.Actor, error) {
	actor, err := c.Acting(ctx)
	if err == nil {
		err = actor.RequireLinked()
	}
	if err != nil {
		return authz.Actor{}, c.failure(err, clitext.HostFaultSkillNoPerson, nil)
	}
	return actor, nil
}

func (c commands) nameOf(input command.Input) (string, error) {
	name := cli.FirstOperand("", input.Rest)
	if name == "" {
		return "", c.failure(nil, clitext.HostFaultSkillNameMissing, nil)
	}
	return name, nil
}

func (c commands) nameAndWriter(ctx context.Context, input command.Input) (string, authz.Actor, error) {
	name, err := c.nameOf(input)
	if err != nil {
		return "", authz.Actor{}, err
	}
	actor, err := c.writer(ctx)
	return name, actor, err
}

func (c commands) proposalIDOf(input command.Input) (int, error) {
	if len(input.Rest) < 2 || strings.TrimSpace(input.Rest[1]) == "" {
		return 0, c.failure(nil, clitext.HostFaultSkillProposalMissingID, nil)
	}
	raw := strings.TrimSpace(input.Rest[1])
	proposalID, err := strconv.Atoi(raw)
	if err != nil || proposalID < 1 {
		return 0, c.failure(err, clitext.HostFaultSkillProposalNumber, clitext.Params{clitext.ParamName: raw})
	}
	return proposalID, nil
}

func (c commands) nameAndProposal(input command.Input) (string, int, error) {
	name, err := c.nameOf(input)
	if err != nil {
		return "", 0, err
	}
	proposalID, err := c.proposalIDOf(input)
	return name, proposalID, err
}

func (c commands) versionOf(raw string) (int, error) {
	number, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || number < 1 {
		return 0, c.failure(err, clitext.HostFaultSkillNumber, clitext.Params{clitext.ParamName: raw})
	}
	return number, nil
}

func (c commands) expectedOf(input command.Input) (int, error) {
	raw := input.Get(paramExpect)
	if raw == "" {
		return 0, nil
	}
	return c.versionOf(raw)
}

func (c commands) contentOf(ctx context.Context, actor authz.Actor, input command.Input) (fs.FS, func() error, error) {
	body, from := input.Get(paramBody), input.Get(paramFrom)
	if (body == "") == (from == "") {
		return nil, nil, c.failure(nil, clitext.HostFaultSkillContent, nil)
	}
	if body != "" {
		return skilllibrary.Body(body), func() error { return nil }, nil
	}
	if authz.PrincipalFrom(ctx).Session != "" {
		return nil, nil, c.failure(nil, clitext.HostFaultSkillFromSession, nil)
	}
	if !actor.IsLocal() {
		return nil, nil, c.failure(nil, clitext.HostFaultSkillFromLocal, nil)
	}
	root, err := os.OpenRoot(from)
	if err != nil {
		return nil, nil, c.unreadableSource(from, err)
	}
	return root.FS(), root.Close, nil
}

func (c commands) ownerOf(actor authz.Actor, raw string) (skilllibrary.Owner, error) {
	text := strings.TrimSpace(raw)
	if text == "" || text == ownerMe {
		return c.validOwner(skilllibrary.OwnerPerson, actor.Person)
	}
	if name, ok := strings.CutPrefix(text, ownerProject); ok {
		return c.projectOwner(actor, name)
	}
	if name, ok := strings.CutPrefix(text, ownerOrg); ok {
		return c.validOwner(skilllibrary.OwnerOrg, name)
	}
	return skilllibrary.Owner{}, c.failure(nil, clitext.HostFaultSkillOwnerBad, nil)
}

func (c commands) projectOwner(actor authz.Actor, name string) (skilllibrary.Owner, error) {
	unknown := c.failure(nil, clitext.HostFaultSkillOwnerNone, clitext.Params{clitext.ParamName: name})
	projectID, found := c.Projects.ProjectID(name)
	if !found {
		return skilllibrary.Owner{}, unknown
	}
	owner, err := c.validOwner(skilllibrary.OwnerProject, projectID)
	if err != nil {
		return skilllibrary.Owner{}, err
	}
	if !c.Desk.Reads(actor, owner) {
		return skilllibrary.Owner{}, unknown
	}
	return owner, nil
}

func (c commands) validOwner(kind skilllibrary.OwnerKind, id string) (skilllibrary.Owner, error) {
	owner, err := skilllibrary.NewOwner(kind, id)
	if err != nil {
		return skilllibrary.Owner{}, c.failure(err, clitext.HostFaultSkillOwnerBad, nil)
	}
	return owner, nil
}

func (c commands) ownerLabel(actor authz.Actor, owner skilllibrary.Owner) string {
	switch owner.Kind() {
	case skilllibrary.OwnerProject:
		if name, ok := c.Projects.ProjectName(owner.ID()); ok {
			return ownerProject + name
		}
		return ownerProject + owner.ID()
	case skilllibrary.OwnerOrg:
		return ownerOrg + owner.ID()
	case skilllibrary.OwnerPerson:
		if owner.ID() == actor.Person {
			return ownerMe
		}
		return ownerPerson + owner.ID()
	}
	return ""
}

func sourceLabel(source skilllibrary.Source) string {
	word, err := source.MarshalText()
	if err != nil {
		return ""
	}
	return string(word)
}
