package manager

import (
	"context"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/modelcatalog"
)

const effortParam = "effort"

func (h *Handler) sessionEffortRun(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	name, ok := input.Lookup(nameParam)
	if !ok {
		return contracts.Result{}, h.failure(clitext.HostErrMissingName, nil, ErrMissingName)
	}
	prior, exists := h.st.FindSession(name)
	if !exists {
		return contracts.Result{}, &SessionNotFoundError{Name: name}
	}
	effort := input.Get(effortParam)
	if err := h.checkEffort(modelcatalog.ReplaceEffort(prior.Cmd, ""), prior.ModelID, effort); err != nil {
		return contracts.Result{}, err
	}
	release, err := h.claimSession(name)
	if err != nil {
		return contracts.Result{}, err
	}
	defer release()
	if err = h.setSessionCmd(name, modelcatalog.ReplaceEffort(prior.Cmd, effort)); err != nil {
		return contracts.Result{}, h.causedBy(clitext.HostErrPersist, clitext.Params{}, err)
	}
	sess, _ := h.st.FindSession(name)
	if err = h.sup.RestartWithin(sess, supervisorGrace); err != nil {
		return contracts.Result{}, h.revertEffort(name, prior, err)
	}
	return contracts.DataResult(h.text(clitext.SessionEffortSet, clitext.Params{clitext.ParamName: name, clitext.ParamEffort: effort})), nil
}

func (h *Handler) setSessionCmd(name, cmd string) error {
	return h.persisted(func() error {
		found, err := h.st.SetSessionCmd(name, cmd)
		if err != nil {
			return err
		}
		if !found {
			return &SessionNotFoundError{Name: name}
		}
		return nil
	})
}

func (h *Handler) revertEffort(name string, prior state.Session, restartErr error) error {
	if err := h.setSessionCmd(name, prior.Cmd); err != nil {
		return restartLostError(h.messages, h.currentLanguage(), name, restartErr, err)
	}
	sess, _ := h.st.FindSession(name)
	if err := h.sup.RestartWithin(sess, supervisorGrace); err != nil {
		return restartLostError(h.messages, h.currentLanguage(), name, restartErr, err)
	}
	return h.messages.CausedFailure(h.currentLanguage(), restartErr, clitext.SessionSwitchRestartRestored, clitext.Params{clitext.ParamName: name, clitext.ParamVendor: prior.Vendor})
}
