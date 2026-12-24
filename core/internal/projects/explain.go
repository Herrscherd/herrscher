package projects

import (
	"errors"
	"fmt"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/organisation"
)

// RefusalError is something asked of a project that did not happen, for the reason Cause gives. Project is empty when the caller did not name one.
type RefusalError struct {
	Project string
	Cause   error
}

// Error names the project when there is one, and the reason.
func (e *RefusalError) Error() string {
	if e.Project == "" {
		return e.Cause.Error()
	}
	return fmt.Sprintf("project %q: %s", e.Project, e.Cause)
}

// Unwrap returns the reason.
func (e *RefusalError) Unwrap() error { return e.Cause }

// Refused reports that something asked of project did not happen because of cause, and returns nil when cause is nil.
func Refused(project string, cause error) error {
	if cause == nil {
		return nil
	}
	return &RefusalError{Project: project, Cause: cause}
}

type phrase struct {
	cause  error
	key    clitext.Key
	params clitext.Params
}

// Explain gives err the words of a person who reads lang when it is a RefusalError, and returns any other error as it is.
func Explain(messages *clitext.Messages, lang i18n.Language, err error) error {
	refusal, ok := errors.AsType[*RefusalError](err)
	if !ok {
		return err
	}
	if noticed, isNoticed := errors.AsType[contracts.NoticeError](refusal.Cause); isNoticed {
		return noticed
	}
	if errors.Is(refusal, ErrUnknown) {
		return &NotFoundError{Name: refusal.Project}
	}
	if errors.Is(refusal, ErrExists) {
		return &ExistsError{Name: refusal.Project}
	}
	for _, known := range refusal.phrases(messages, lang) {
		if errors.Is(refusal, known.cause) {
			return messages.Failure(lang, refusal, known.key, known.params)
		}
	}
	return messages.CausedFailure(lang, refusal.Cause, clitext.HostErrPersist, clitext.Params{})
}

func (e *RefusalError) phrases(messages *clitext.Messages, lang i18n.Language) []phrase {
	named := clitext.Params{clitext.ParamProject: e.Project}
	return append(e.typedPhrases(messages, lang), []phrase{
		{ErrNotMember, clitext.ProjectNotMember, named},
		{ErrLastOwner, clitext.ProjectLastOwner, nil},
		{ErrMemberUnknown, clitext.ProjectMemberUnknown, nil},
		{ErrMemberListed, clitext.ProjectMemberListed, nil},
		{ErrHostUnregistered, clitext.ProjectHostUnknown, nil},
		{ErrHostUnknown, clitext.ProjectHostNotDeclared, named},
		{ErrElementUnknown, clitext.ProjectElementUnknown, nil},
		{ErrConnectionListed, clitext.ProjectConnectionListed, nil},
		{ErrHostListed, clitext.ProjectHostListed, nil},
		{authz.ErrCallerUnlinked, clitext.ProjectCallerUnlinked, nil},
		{ErrNotGoverned, clitext.ProjectNotGoverned, nil},
		{organisation.ErrInviteExpired, clitext.ProjectInviteExpired, nil},
		{organisation.ErrInviteUnknown, clitext.ProjectInviteUnknown, nil},
	}...)
}

func (e *RefusalError) typedPhrases(messages *clitext.Messages, lang i18n.Language) []phrase {
	if tooLow, ok := errors.AsType[*RoleError](e); ok {
		label := messages.For(lang).Text(tooLow.Required.LabelKey(), nil)
		return []phrase{{ErrRole, clitext.ProjectRoleTooLow, clitext.Params{clitext.ParamProject: e.Project, clitext.ParamRole: label}}}
	}
	if listed, ok := errors.AsType[*RepoListedError](e); ok {
		return []phrase{{ErrRepoListed, clitext.ProjectRepoAlready, clitext.Params{clitext.ParamRepo: listed.Repo, clitext.ParamProject: listed.Project}}}
	}
	return nil
}
