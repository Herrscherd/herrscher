package manager

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/session/roster"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
)

func (h *Handler) sessionSwitchRun(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	name, ok := input.Lookup(nameParam)
	if !ok {
		return contracts.Result{}, h.failure(clitext.HostErrMissingName, nil, ErrMissingName)
	}
	vendor := input.Get("vendor")
	cmd, cmdSupplied := input.Lookup("cmd")
	cmdSupplied = cmdSupplied && cmd != ""
	handoff, handoffErr := parseHandoffFlag(input.Get("handoff"))
	if handoffErr != nil {
		return contracts.Result{}, handoffErr
	}
	prior, exists := h.st.FindSession(name)
	if !exists {
		return contracts.Result{}, &roster.NotFoundError{Name: name}
	}
	modelID := prior.ModelID
	if v, supplied := input.Lookup("model"); supplied {
		modelID = v
	}
	if err := h.checkModel(vendor, modelID); err != nil {
		return contracts.Result{}, err
	}
	if err := h.checkSpawnSource(cmdSupplied, modelID); err != nil {
		return contracts.Result{}, err
	}
	if err := h.checkSwitchTarget(prior, vendor, cmd, modelID); err != nil {
		return contracts.Result{}, err
	}
	release, err := h.claimSession(name)
	if err != nil {
		return contracts.Result{}, err
	}
	defer release()
	var targeted bool
	persistErr := h.persisted(func() error {
		var err error
		targeted, err = h.st.SetBackendTarget(name, vendor, cmd, modelID)
		return err
	})
	if !targeted {
		return contracts.Result{}, &roster.NotFoundError{Name: name}
	}
	if persistErr != nil {
		return contracts.Result{}, h.causedBy(clitext.HostErrPersist, clitext.Params{}, persistErr)
	}
	sess, _ := h.st.FindSession(name)
	switchNote := h.switchApprovalsNote(sess)
	if err := h.prepareSwitched(ctx, sess); err != nil {
		return contracts.Result{}, h.abandonSwitch(name, prior, err)
	}
	if err := h.sup.RestartWithin(sess, supervisorGrace); err != nil {
		return contracts.Result{}, h.revertSwitch(name, prior, err)
	}
	if sess.ResumeToken != "" {
		return contracts.DataResult(h.text(clitext.SessionSwitchedKept, clitext.Params{clitext.ParamName: name, clitext.ParamVendor: vendor, clitext.ParamNote: switchNote})), nil
	}
	return contracts.DataResult(h.switchReply(ctx, name, vendor, handoff, switchNote)), nil
}

func (h *Handler) checkSwitchTarget(prior state.Session, vendor, cmd, modelID string) error {
	if h.vendorInstalled != nil && !h.vendorInstalled(vendor) {
		return ErrVendorNotInstalled
	}
	if err := h.checkEffectiveBackend(vendor, cmd, modelID); err != nil {
		return err
	}
	if vendor == prior.Vendor && cmd == prior.Cmd {
		return ErrSwitchSameRuntime
	}
	return nil
}

func (h *Handler) claimSession(name string) (func(), error) {
	if h.sessionClaim == nil {
		return func() {}, nil
	}
	release, ok := h.sessionClaim(name)
	if !ok {
		return nil, ErrSessionInTurn
	}
	return release, nil
}

func (h *Handler) claimStart(name string) (func(), error) {
	if h.sessionStart == nil {
		return func() {}, nil
	}
	release, ok := h.sessionStart(name)
	if !ok {
		return nil, ErrSessionInTurn
	}
	return release, nil
}

func (h *Handler) prepareSwitched(ctx context.Context, sess state.Session) error {
	err := h.prepareHooked(ctx, sess.Name)
	if err == nil || h.needsItsWorkspace(sess, err) {
		return err
	}
	h.log.Warn("workspace not fully prepared", "session", sess.Name, "err", err)
	return nil
}

func (h *Handler) needsItsWorkspace(sess state.Session, err error) bool {
	if _, undeclared := errors.AsType[*agent.UnknownBackendError](err); undeclared {
		return true
	}
	return (sess.Agent != "" || sess.Approvals != "") && h.gateFor(sess.Vendor).enforced
}

func (h *Handler) prepareHooked(ctx context.Context, name string) error {
	err := h.RefreshMCP(ctx, name)
	if err != nil && agent.IsFileRefusal(err) {
		h.log.Warn("workspace not fully prepared", "session", name, "err", err)
		return nil
	}
	return err
}

func (h *Handler) abandonSwitch(name string, prior state.Session, cause error) error {
	if err := h.restoreTarget(name, prior.Vendor, prior.Cmd, prior.ModelID, prior.ResumeToken); err != nil {
		return errors.Join(cause, err)
	}
	return h.messages.CausedFailure(h.currentLanguage(), cause, clitext.SessionSwitchPrepareKept, clitext.Params{clitext.ParamName: name, clitext.ParamVendor: prior.Vendor})
}

func (h *Handler) revertSwitch(name string, prior state.Session, restartErr error) error {
	if rbErr := h.rollbackSwitch(name, prior.Vendor, prior.Cmd, prior.ModelID, prior.ResumeToken); rbErr != nil {
		return restartLostError(h.messages, h.currentLanguage(), name, restartErr, rbErr)
	}
	return h.messages.CausedFailure(h.currentLanguage(), restartErr, clitext.SessionSwitchRestartRestored, clitext.Params{clitext.ParamName: name, clitext.ParamVendor: prior.Vendor})
}

func parseHandoffFlag(word string) (HandoffMode, error) {
	if word == "" {
		return HandoffNone, nil
	}
	mode, ok := ParseHandoffMode(word)
	if !ok {
		return "", &cli.InvalidValueError{Field: "handoff", Value: word, Hint: "use " + clitext.Choices(HandoffModeNames()).Text(i18n.English)}
	}
	return mode, nil
}

func (h *Handler) switchReply(ctx context.Context, name, vendor string, handoff HandoffMode, switchNote string) string {
	if handoff == HandoffNone {
		return h.text(clitext.SessionSwitchedNoResume, clitext.Params{clitext.ParamName: name, clitext.ParamVendor: vendor, clitext.ParamNote: switchNote})
	}
	seedText := buildHandoffSeed(
		transcripts.Last(h.log, transcripts.Path(h.partDir, name), sessionLogTranscriptCap),
		handoff,
	)
	if seedText != "" && h.seed != nil && !h.injectSeed(ctx, name, seedText) {
		return h.text(clitext.SessionSwitchUnconfirmed, clitext.Params{clitext.ParamName: name, clitext.ParamVendor: vendor, clitext.ParamHandoff: string(handoff), clitext.ParamNote: switchNote})
	}
	return h.text(clitext.SessionSwitchedResumed, clitext.Params{clitext.ParamName: name, clitext.ParamVendor: vendor, clitext.ParamHandoff: string(handoff), clitext.ParamNote: switchNote})
}

const seedRetryDelay = 150 * time.Millisecond

func (h *Handler) injectSeed(ctx context.Context, name, task string) bool {
	return DeliverSeed(ctx, h.seed, h.refuseSeed, name, task)
}

// DeliverHandoff sends the earlier turns recorded in transcript to the live session name through seed, so a
// backend that keeps no transcript of its own carries the conversation on. It reports true when there is nothing
// to send.
func DeliverHandoff(ctx context.Context, log *slog.Logger, seed func(name, task string) bool, refuse func(name, task string), transcript, name string) bool {
	text := buildHandoffSeed(transcripts.Last(log, transcript, sessionLogTranscriptCap), HandoffFull)
	if text == "" {
		return true
	}
	return DeliverSeed(ctx, seed, refuse, name, text)
}

// DeliverSeed hands a task to a session, retrying while it is not ready; refuse is called once when it gives up.
func DeliverSeed(ctx context.Context, seed func(name, task string) bool, refuse func(name, task string), name, task string) bool {
	for range 20 {
		if seed(name, task) {
			return true
		}
		select {
		case <-ctx.Done():
			announceSeedRefusal(refuse, name, task)
			return false
		case <-time.After(seedRetryDelay):
		}
	}
	announceSeedRefusal(refuse, name, task)
	return false
}

func announceSeedRefusal(refuse func(name, task string), name, task string) {
	if refuse != nil {
		refuse(name, task)
	}
}

func (h *Handler) rollbackSwitch(name, oldVendor, oldCmd, oldModelID, oldToken string) error {
	persistErr := h.restoreTarget(name, oldVendor, oldCmd, oldModelID, oldToken)
	sess, _ := h.st.FindSession(name)
	return errors.Join(persistErr, h.sup.RestartWithin(sess, supervisorGrace))
}

func (h *Handler) restoreTarget(name, vendor, cmd, modelID, token string) error {
	return h.persisted(func() error {
		_, err := h.st.SetBackendTarget(name, vendor, cmd, modelID)
		return errors.Join(err, h.st.SetResumeToken(name, token))
	})
}
