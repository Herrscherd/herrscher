package modelcatalog

import (
	"fmt"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
)

// UnknownModelError refuses a model no backend serves under the route policy, and names the backends that wait for a login.
type UnknownModelError struct {
	Model  string
	Policy string
	Logins []PendingLogin
}

// Error says the refusal in English.
func (e *UnknownModelError) Error() string {
	text := fmt.Sprintf("unknown model %q (not offered under route policy %q)", e.Model, e.Policy)
	if len(e.Logins) == 0 {
		return text
	}
	return text + "; not signed in: " + joinLogins(e.Logins)
}

// Phrase says the refusal in the language of the reader.
func (e *UnknownModelError) Phrase(messages *clitext.Messages, lang i18n.Language) string {
	params := map[string]any{clitext.ParamModel: e.Model, "Policy": e.Policy}
	if len(e.Logins) == 0 {
		return messages.For(lang).Text(clitext.ModelUnknown, params)
	}
	params["Logins"] = joinLogins(e.Logins)
	return messages.For(lang).Text(clitext.ModelUnknownSignedOut, params)
}

// BackendMismatchError refuses a model that another backend than the requested one serves.
type BackendMismatchError struct {
	Model     string
	Owner     string
	Requested string
}

// Error says the refusal in English.
func (e *BackendMismatchError) Error() string {
	return fmt.Sprintf("model %q belongs to backend %q, but backend %q was requested; pick a model offered by %q or switch the vendor", e.Model, e.Owner, e.Requested, e.Requested)
}

// Phrase says the refusal in the language of the reader.
func (e *BackendMismatchError) Phrase(messages *clitext.Messages, lang i18n.Language) string {
	return messages.For(lang).Text(clitext.ModelBackendMismatch, map[string]any{clitext.ParamModel: e.Model, "Owner": e.Owner, "Requested": e.Requested})
}

// UnsupportedEffortError refuses an effort level the model does not offer.
type UnsupportedEffortError struct {
	Model   string
	Effort  string
	Offered []string
}

// Error says the refusal in English.
func (e *UnsupportedEffortError) Error() string {
	if len(e.Offered) == 0 {
		return fmt.Sprintf("model %q takes no effort level, drop --effort", e.Model)
	}
	return fmt.Sprintf("effort %q is not offered by model %q (offered: %s)", e.Effort, e.Model, clitext.Choices(e.Offered).Text(i18n.English))
}

// Phrase says the refusal in the language of the reader.
func (e *UnsupportedEffortError) Phrase(messages *clitext.Messages, lang i18n.Language) string {
	if len(e.Offered) == 0 {
		return messages.For(lang).Text(clitext.ModelEffortNone, map[string]any{clitext.ParamModel: e.Model})
	}
	return messages.For(lang).Text(clitext.ModelEffortUnsupported, map[string]any{clitext.ParamModel: e.Model, "Effort": e.Effort, "Offered": clitext.Choices(e.Offered).Text(lang)})
}

// EffortNeedsModelError refuses an effort level given without any model.
type EffortNeedsModelError struct {
	Effort string
}

// Error says the refusal in English.
func (e *EffortNeedsModelError) Error() string {
	return fmt.Sprintf("effort %q needs a model, pass --model or set a default model", e.Effort)
}

// Phrase says the refusal in the language of the reader.
func (e *EffortNeedsModelError) Phrase(messages *clitext.Messages, lang i18n.Language) string {
	return messages.For(lang).Text(clitext.ModelEffortNeedsModel, map[string]any{"Effort": e.Effort})
}

// EffortAlreadySetError refuses an effort level the launch command already sets.
type EffortAlreadySetError struct{}

// Error says the refusal in English.
func (e *EffortAlreadySetError) Error() string {
	return "the command already sets --effort, drop one of the two"
}

// Phrase says the refusal in the language of the reader.
func (e *EffortAlreadySetError) Phrase(messages *clitext.Messages, lang i18n.Language) string {
	return messages.For(lang).Text(clitext.ModelEffortSet, nil)
}
