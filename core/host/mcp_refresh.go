package host

import (
	"context"
	"errors"
	"strings"

	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/agent/provision"
	"github.com/Herrscherd/herrscher/core/localized"
)

type mcpRefresher interface {
	ChangeMCPUse(ctx context.Context, change func() error) error
}

func (s mcpSessions) ChangeMCPUse(ctx context.Context, change func() error) error {
	err := s.refresher.ChangeMCPUse(ctx, change)
	if rollback, ok := errors.AsType[*provision.RollbackError](err); ok {
		return s.rollbackFailure(rollback)
	}
	if refresh, ok := errors.AsType[*provision.RefreshError](err); ok {
		return s.refreshFailure(refresh)
	}
	return err
}

func (s mcpSessions) refreshFailure(refresh *provision.RefreshError) error {
	lang := i18n.Resolve(s.lang())
	return cli.Phrase(s.refreshText(lang, refresh), refresh)
}

func (s mcpSessions) refreshText(lang i18n.Language, refresh *provision.RefreshError) string {
	params := clitext.Params{clitext.ParamSession: refresh.Session}
	header, err := s.messages.Text(lang, clitext.MCPErrRefresh, params)
	if err != nil {
		return refresh.Error()
	}
	return header + ": " + s.problemText(lang, refresh.Err)
}

func (s mcpSessions) rollbackFailure(rollback *provision.RollbackError) error {
	lang := i18n.Resolve(s.lang())
	text, err := s.messages.Text(lang, clitext.MCPErrRollback, nil)
	if err != nil {
		return rollback
	}
	also, err := s.messages.Text(lang, clitext.MCPErrRollbackAlso, nil)
	if err != nil {
		return rollback
	}
	alsoText := also + s.messages.CauseDetail(lang, localized.CauseError(s.problemText(lang, rollback.Rollback)))
	causes := errors.Join(localized.CauseError(s.problemText(lang, rollback.Cause)), localized.CauseError(alsoText))
	return cli.Phrase(text+s.messages.CauseDetail(lang, causes), rollback)
}

func (s mcpSessions) problemText(lang i18n.Language, err error) string {
	if joined, ok := err.(interface{ Unwrap() []error }); ok {
		parts := make([]string, 0, len(joined.Unwrap()))
		for _, inner := range joined.Unwrap() {
			parts = append(parts, s.problemText(lang, inner))
		}
		return strings.Join(parts, "; ")
	}
	if refresh, ok := errors.AsType[*provision.RefreshError](err); ok {
		return s.refreshText(lang, refresh)
	}
	key, params, ok := agent.MaterializeProblem(err, "")
	if !ok {
		return err.Error()
	}
	text, textErr := s.messages.Text(lang, key, params)
	if textErr != nil {
		return err.Error()
	}
	return text
}
