package host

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

func (r idRequest) remedyKey() messageKey {
	if r.instanceFlag {
		return msgServeInstanceIdRemedyFlag
	}
	return msgServeInstanceIdRemedyEnv
}

func (r idRequest) requestKey() messageKey {
	if r.instance.Value != "" {
		return instanceSourceKey(r.instance.From)
	}
	return ownerSourceKey(r.owner.From)
}

func instanceSourceKey(from IDSource) messageKey {
	switch from {
	case IDFromFlag:
		return msgServeIdSourceInstanceFlag
	case IDFromEnv:
		return msgServeIdSourceInstanceEnv
	case IDFromConfig:
		return msgServeIdSourceInstanceConfig
	}
	return msgServeIdSourceInstanceUnknown
}

func ownerSourceKey(from IDSource) messageKey {
	switch from {
	case IDFromEnv:
		return msgServeIdSourceOwnerEnv
	case IDFromConfig:
		return msgServeIdSourceOwnerConfig
	case IDFromFlag:
	}
	return msgServeIdSourceOwnerUnknown
}
