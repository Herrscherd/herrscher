package host

import "github.com/Herrscherd/herrscher/core/clitext"

// IDSource names where a requested instance id or owner id came from, so a mismatch names the setting to change; the zero value means no setting gave one.
type IDSource int

// The places an instance id or an owner id is read from.
const (
	IDFromFlag IDSource = iota + 1
	IDFromEnv
	IDFromConfig
)

// String names the source for logs and test output.
func (s IDSource) String() string {
	switch s {
	case IDFromFlag:
		return "flag"
	case IDFromEnv:
		return "env"
	case IDFromConfig:
		return "config"
	}
	return "unset"
}

// IDSetting is one requested id with the place it was read from; the zero value requests nothing.
type IDSetting struct {
	Value string
	From  IDSource
}

// FirstIDSetting is the first setting with a value, in the order given, or the zero IDSetting.
func FirstIDSetting(settings ...IDSetting) IDSetting {
	for _, setting := range settings {
		if setting.Value != "" {
			return setting
		}
	}
	return IDSetting{}
}

type idRequest struct {
	instance     IDSetting
	owner        IDSetting
	instanceFlag bool
}

func (o Options) idRequest() idRequest {
	return idRequest{instance: o.Instance, owner: o.Owner, instanceFlag: o.InstanceFlag}
}

func (r idRequest) remedyKey() clitext.Key {
	if r.instanceFlag {
		return clitext.ServeInstanceIDRemedyFlag
	}
	return clitext.ServeInstanceIDRemedyEnv
}

func (r idRequest) requestKey() clitext.Key {
	if r.instance.Value != "" {
		return instanceSourceKey(r.instance.From)
	}
	return ownerSourceKey(r.owner.From)
}

func instanceSourceKey(from IDSource) clitext.Key {
	switch from {
	case IDFromFlag:
		return clitext.ServeIDSourceInstanceFlag
	case IDFromEnv:
		return clitext.ServeIDSourceInstanceEnv
	case IDFromConfig:
		return clitext.ServeIDSourceInstanceConfig
	}
	return clitext.ServeIDSourceInstanceUnknown
}

func ownerSourceKey(from IDSource) clitext.Key {
	switch from {
	case IDFromEnv:
		return clitext.ServeIDSourceOwnerEnv
	case IDFromConfig:
		return clitext.ServeIDSourceOwnerConfig
	case IDFromFlag:
	}
	return clitext.ServeIDSourceOwnerUnknown
}
