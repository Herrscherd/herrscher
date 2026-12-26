package forgecmd

import (
	"cmp"
	"context"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/checkout"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge"
)

const verbEnd = "end"

type unclosedError struct {
	cause error
}

func (e *unclosedError) Error() string { return e.cause.Error() }

func (e *unclosedError) Unwrap() error { return e.cause }

func (c commands) end(name naming) contracts.LeafNode {
	return c.onPull(name(verbEnd), contracts.EffectAdmin, func(ctx context.Context, asked request) (contracts.Result, error) {
		ended, err := c.Desk.End(ctx, asked.session, c.closeSession)
		if err != nil {
			return contracts.Result{}, err
		}
		return cli.Data(c.endedText(asked, ended))
	}).Role(contracts.RoleOperator).Sessions(contracts.SessionAsks).Stewards(contracts.SessionAll).Access(authz.SessionResource).Unnamed(true)
}

func (c commands) closeSession(ctx context.Context, session string) error {
	if err := c.Close(ctx, session); err != nil {
		return &unclosedError{cause: err}
	}
	return nil
}

func (c commands) endedText(asked request, ended sessionforge.Ended) (string, error) {
	closed, err := c.say(asked.language, clitext.SessionEnded, clitext.Params{clitext.ParamName: asked.session})
	if err != nil {
		return "", err
	}
	remote, err := remoteText(c.Messages, asked.language, ended)
	if err != nil {
		return "", err
	}
	local, err := localText(c.Messages, asked.language, ended)
	if err != nil {
		return "", err
	}
	return strings.Join([]string{closed, remote, local}, "\n"), nil
}

func remoteText(messages *clitext.Messages, language i18n.Language, ended sessionforge.Ended) (string, error) {
	branch := clitext.Params{clitext.ParamBranch: ended.Branch}
	switch ended.Remote {
	case sessionforge.BranchDeleted:
		return say(messages, language, clitext.SessionEndRemoteDeleted, branch)
	case sessionforge.BranchNotDeleted:
		text, err := say(messages, language, clitext.SessionEndRemoteFailed, branch)
		if err != nil {
			return "", err
		}
		return text + messages.CauseDetail(language, lineError{cmp.Or(checkout.Reason(ended.RemoteCause), ended.RemoteCause)}), nil
	case sessionforge.BranchKept, sessionforge.BranchUnverified, sessionforge.BranchCheckedOut:
	}
	return say(messages, language, clitext.SessionEndRemoteKept, branch)
}

func localText(messages *clitext.Messages, language i18n.Language, ended sessionforge.Ended) (string, error) {
	branch := clitext.Params{clitext.ParamBranch: ended.Branch}
	switch ended.Local {
	case sessionforge.BranchDeleted:
		return say(messages, language, clitext.SessionEndLocalDeleted, branch)
	case sessionforge.BranchCheckedOut:
		branch[clitext.ParamPath] = ended.CheckedOutAt
		return say(messages, language, clitext.SessionEndLocalCheckedOut, branch)
	case sessionforge.BranchUnverified, sessionforge.BranchNotDeleted:
		return say(messages, language, clitext.SessionEndLocalUnverified, branch)
	case sessionforge.BranchKept:
	}
	return say(messages, language, clitext.SessionEndLocalKept, branch)
}

// RetiredText tells what became of the branches of a session that closed after its pull request merged.
func RetiredText(messages *clitext.Messages, language i18n.Language, ended sessionforge.Ended) (string, error) {
	remote, err := remoteText(messages, language, ended)
	if err != nil {
		return "", err
	}
	local, err := localText(messages, language, ended)
	if err != nil {
		return "", err
	}
	return strings.Join([]string{remote, local}, "\n"), nil
}

// RetirementRefused tells that the branches of a session that closed are kept, with the reason they could not be deleted.
func RetirementRefused(messages *clitext.Messages, language i18n.Language, session string, cause error) (string, error) {
	kept, err := say(messages, language, clitext.SessionCloseRetireRefused, clitext.Params{clitext.ParamName: session})
	if err != nil {
		return "", err
	}
	return kept + messages.CauseDetail(language, lineError{cmp.Or(checkout.Reason(cause), cause)}), nil
}
