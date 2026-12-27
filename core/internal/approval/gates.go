package approval

import (
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/localized"
)

var (
	// ErrNoChannel reports a backend that exposes no approval channel and does not say more.
	ErrNoChannel = localized.NewSentinel(clitext.SessionApprovalsNoChannel, "it exposes no approval channel")
	// ErrBackendUnnamed reports a session that names no backend.
	ErrBackendUnnamed = localized.NewSentinel(clitext.ApprovalBackendUnnamed, "no backend is named on this session, so nothing here can say what it enforces")
)

// UnknownBackendError reports a backend that this daemon does not carry, so nothing says what it enforces.
type UnknownBackendError struct {
	Vendor string
}

func (e *UnknownBackendError) Error() string {
	return "no backend named " + e.Vendor + " is compiled into this daemon"
}

// MessageKey returns the catalogue key that renders UnknownBackendError.
func (*UnknownBackendError) MessageKey() clitext.Key {
	return clitext.ApprovalBackendUnknown
}

// MessageParams returns the parameters of the message of UnknownBackendError.
func (e *UnknownBackendError) MessageParams() clitext.Params {
	return clitext.Params{clitext.ParamVendor: e.Vendor}
}

// UnheldModeError refuses the mode of a session whose backend leaves its tool calls ungated.
type UnheldModeError struct {
	Session string
	Mode    string
	Vendor  string
	Why     error
}

func (e *UnheldModeError) Error() string {
	return e.Phrase(clitext.NewMessages(), i18n.English)
}

// Phrase returns the refusal in lang.
func (e *UnheldModeError) Phrase(messages *clitext.Messages, lang i18n.Language) string {
	why, _ := messages.ErrorText(lang, e.Why)
	return messages.For(lang).Text(clitext.SessionModeUnsupported, clitext.Params{
		clitext.ParamName:   e.Session,
		clitext.ParamMode:   e.Mode,
		clitext.ParamVendor: messages.BackendName(lang, e.Vendor),
		clitext.ParamWhy:    why,
	})
}

func (e *UnheldModeError) Unwrap() error { return e.Why }

// HookError reports a mode that is saved but that could not be written where the backend of the session reads it.
type HookError struct {
	Note string
}

func (e *HookError) Error() string { return e.Note }

// MessageKey returns the catalogue key that renders HookError.
func (*HookError) MessageKey() clitext.Key { return clitext.HostFaultPostureHook }

// MessageParams returns the parameters of the message of HookError.
func (*HookError) MessageParams() clitext.Params { return nil }

// Gates answers why the tool calls of a provider's backend cannot be gated, nil when the host sees every one of them.
type Gates func(vendor string) error

// Ungated returns why the tool calls of vendor cannot be gated, nil when they are.
func (g Gates) Ungated(vendor string) error {
	return g(vendor)
}

// Gated reports whether the host sees every tool call of vendor.
func (g Gates) Gated(vendor string) bool {
	return g(vendor) == nil
}

// CheckMode refuses the name of a mode that is not one of Modes().
func (Gates) CheckMode(mode string) error {
	return CheckMode(mode)
}

// CheckSession refuses the mode that a person gives to session when its backend cannot hold it: only plan promises that nothing is written, the other modes merely run ungated.
func (g Gates) CheckSession(session, vendor, mode string) error {
	return g.check(session, vendor, mode, func(parsed Mode) bool { return parsed == ModePlan })
}

// CheckWorker refuses the mode of a worker whose backend cannot hold it: every mode but bypass gates its calls.
func (g Gates) CheckWorker(worker, vendor, mode string) error {
	return g.check(worker, vendor, mode, func(parsed Mode) bool { return parsed != ModeBypass })
}

func (g Gates) check(session, vendor, mode string, needsGate func(Mode) bool) error {
	parsed, known := ParseMode(mode)
	if !known {
		return &UnknownModeError{Mode: mode}
	}
	if !needsGate(parsed) {
		return nil
	}
	if why := g(vendor); why != nil {
		return &UnheldModeError{Session: session, Mode: mode, Vendor: vendor, Why: why}
	}
	return nil
}
