package manager

import (
	"context"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/launchcmd"
	"github.com/Herrscherd/herrscher/core/internal/session/roster"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const effortParam = "effort"

func (h *Handler) sessionEffortRun(_ context.Context, input contracts.Input) (contracts.Result, error) {
	name, ok := input.Lookup(nameParam)
	if !ok {
		return contracts.Result{}, h.failure(clitext.HostErrMissingName, nil, ErrMissingName)
	}
	release, err := h.claimSession(name)
	if err != nil {
		return contracts.Result{}, err
	}
	defer release()
	prior, exists := h.st.FindSession(name)
	if !exists {
		return contracts.Result{}, &roster.NotFoundError{Name: name}
	}
	effort := input.Get(effortParam)
	if refusal := h.checkEffort(launchcmd.WithEffort(prior.Cmd, ""), prior.ModelID, effort); refusal != nil {
		return contracts.Result{}, refusal
	}
	if failure := h.setSessionCmd(name, launchcmd.WithEffort(prior.Cmd, effort)); failure != nil {
		return contracts.Result{}, h.causedBy(clitext.HostErrPersist, clitext.Params{}, failure)
	}
	sess, _ := h.st.FindSession(name)
	if failure := h.sup.RestartWithin(sess, supervisorGrace); failure != nil {
		return contracts.Result{}, h.revertEffort(name, prior, failure)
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
			return &roster.NotFoundError{Name: name}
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
