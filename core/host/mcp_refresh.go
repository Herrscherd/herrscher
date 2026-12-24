package host

import (
	"context"
	"errors"
	"strings"

	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/manager"
	"github.com/Herrscherd/herrscher/core/localized"
)

type mcpRefresher interface {
	ChangeMCPUse(ctx context.Context, change func() error) error
}

// ChangeMCPUse carries the change to the sessions that run and says which of them could not follow it.
func (s mcpSessions) ChangeMCPUse(ctx context.Context, change func() error) error {
	err := s.refresher.ChangeMCPUse(ctx, change)
	if rollback, ok := errors.AsType[*manager.MCPRollbackError](err); ok {
		return s.rollbackFailure(rollback)
	}
	if refresh, ok := errors.AsType[*manager.MCPRefreshError](err); ok {
		return s.refreshFailure(refresh)
	}
	return err
}

func (s mcpSessions) refreshFailure(refresh *manager.MCPRefreshError) error {
	lang := i18n.Resolve(s.lang())
	return localizedHostError{text: s.refreshText(lang, refresh), cause: refresh}
}

func (s mcpSessions) refreshText(lang i18n.Language, refresh *manager.MCPRefreshError) string {
	params := clitext.Params{clitext.ParamSession: refresh.Session}
	header, err := s.messages.Text(lang, clitext.MCPErrRefresh, params)
	if err != nil {
		return refresh.Error()
	}
	return header + ": " + s.problemText(lang, refresh.Err)
}

func (s mcpSessions) rollbackFailure(rollback *manager.MCPRollbackError) error {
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
	return localizedHostError{text: text + s.messages.CauseDetail(lang, causes), cause: rollback}
}

func (s mcpSessions) problemText(lang i18n.Language, err error) string {
	if joined, ok := err.(interface{ Unwrap() []error }); ok {
		parts := make([]string, 0, len(joined.Unwrap()))
		for _, inner := range joined.Unwrap() {
			parts = append(parts, s.problemText(lang, inner))
		}
		return strings.Join(parts, "; ")
	}
	if refresh, ok := errors.AsType[*manager.MCPRefreshError](err); ok {
		return s.refreshText(lang, refresh)
	}
	key, params, ok := manager.MaterializeProblem(err, "")
	if !ok {
		return err.Error()
	}
	text, textErr := s.messages.Text(lang, key, params)
	if textErr != nil {
		return err.Error()
	}
	return text
}
