package instance

import "github.com/Herrscherd/herrscher/core/clitext"

// Source names where a requested instance id or owner id came from, so a refusal names the setting to change; the zero value means no setting gave one.
type Source int

// The places an instance id or an owner id is read from.
const (
	FromFlag Source = iota + 1
	FromEnv
	FromConfig
)

// String names the source for logs and test output.
func (s Source) String() string {
	switch s {
	case FromFlag:
		return "flag"
	case FromEnv:
		return "env"
	case FromConfig:
		return "config"
	}
	return "unset"
}

// Setting is one requested id with the place it was read from; the zero value requests nothing.
type Setting struct {
	Value string
	From  Source
}

// FirstSetting is the first setting with a value, in the order given, or the zero Setting.
func FirstSetting(settings ...Setting) Setting {
	for _, setting := range settings {
		if setting.Value != "" {
			return setting
		}
	}
	return Setting{}
}

// Request is the identity the settings ask for: an instance id, or else the owner id to derive one from. ByFlag says the command that asks takes the instance flag.
type Request struct {
	Instance Setting
	Owner    Setting
	ByFlag   bool
}

func (r Request) resolve() (string, error) {
	if asked := r.Instance.Value; asked != "" {
		if !ValidID(asked) {
			return "", &InvalidRequestError{Value: asked, source: r.sourceKey()}
		}
		return asked, nil
	}
	owner := r.Owner.Value
	if owner == "" {
		return "", nil
	}
	derived := derivedFrom(owner)
	if !ValidID(derived) {
		return "", &InvalidRequestError{Value: owner, Derived: derived, source: r.sourceKey()}
	}
	return derived, nil
}

func (r Request) remedyKey() clitext.Key {
	if r.ByFlag {
		return clitext.ServeInstanceIDRemedyFlag
	}
	return clitext.ServeInstanceIDRemedyEnv
}

func (r Request) sourceKey() clitext.Key {
	if r.Instance.Value != "" {
		return instanceSourceKey(r.Instance.From)
	}
	return ownerSourceKey(r.Owner.From)
}

func instanceSourceKey(from Source) clitext.Key {
	switch from {
	case FromFlag:
		return clitext.ServeIDSourceInstanceFlag
	case FromEnv:
		return clitext.ServeIDSourceInstanceEnv
	case FromConfig:
		return clitext.ServeIDSourceInstanceConfig
	}
	return clitext.ServeIDSourceInstanceUnknown
}

func ownerSourceKey(from Source) clitext.Key {
	switch from {
	case FromEnv:
		return clitext.ServeIDSourceOwnerEnv
	case FromConfig:
		return clitext.ServeIDSourceOwnerConfig
	case FromFlag:
	}
	return clitext.ServeIDSourceOwnerUnknown
}
