// Package whoamicmd declares the whoami command: it says who git and the daemon take the caller for.
package whoamicmd

import (
	"context"
	"os"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/forgeport"
	"github.com/Herrscherd/herrscher/core/identity"
	"github.com/Herrscherd/herrscher/core/internal/access"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/obs"
)

const commandName = "whoami"

// Needs is everything the command is built from. Whois says what the instance knows of a principal, and Language is the language of the operator.
type Needs struct {
	Messages *clitext.Messages
	Language func() i18n.Language
	Whois    func(principal authz.Principal) (access.Identity, error)
}

// Command declares the whoami command built from needs.
func Command(needs Needs) (command.LeafNode, error) {
	name, err := command.ParseName(commandName)
	if err != nil {
		return command.LeafNode{}, err
	}
	return command.Leaf(name, contracts.EffectRead, needs.answer).Core(true).Role(contracts.RoleViewer).Sessions(command.SessionReads), nil
}

// Parse reads the arguments of the command against its declaration, without any daemon.
func Parse(messages *clitext.Messages, args []string) (command.Input, error) {
	node, err := Command(Needs{Messages: messages})
	if err != nil {
		return command.Input{}, err
	}
	_, input, err := cli.ParseNode(messages, node, append([]string{commandName}, args...))
	return input, err
}

// FromGit answers with the identity git describes for the current directory. It needs no daemon.
func FromGit(ctx context.Context) contracts.Result {
	who := here(ctx)
	return cli.Rendered(who, func(messages *clitext.Messages, lang i18n.Language) (string, error) {
		return gitReport(messages, lang, who), nil
	})
}

func (n Needs) answer(ctx context.Context, _ command.Input) (contracts.Result, error) {
	known, err := n.Whois(authz.PrincipalFrom(ctx))
	if err != nil {
		return contracts.Result{}, err
	}
	who, lang := here(ctx), n.Language()
	view := daemonView{Identity: who, Person: known.Person, PersonName: known.Name, Role: known.Role, Organisations: known.Organisations}
	return cli.Rendered(view, func(*clitext.Messages, i18n.Language) (string, error) {
		return daemonReport(n.Messages, lang, who, known), nil
	}), nil
}

func here(ctx context.Context) identity.Identity {
	folder, err := os.Getwd()
	obs.LogCleanup(err)
	return identity.FromDir(ctx, folder, forgeport.IdentityKey())
}
