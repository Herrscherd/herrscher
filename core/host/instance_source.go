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

func (r idRequest) remedyKey() string {
	if r.instanceFlag {
		return "serve.instance_id_remedy.flag"
	}
	return "serve.instance_id_remedy.env"
}

func (r idRequest) socketTakenRemedyKey() string {
	if r.instanceFlag {
		return "serve.socket_taken_remedy.flag"
	}
	return "serve.socket_taken_remedy.env"
}

func (r idRequest) requestKey() string {
	if r.instance.Value != "" {
		return instanceSourceKey(r.instance.From)
	}
	return ownerSourceKey(r.owner.From)
}

func instanceSourceKey(from IDSource) string {
	switch from {
	case IDFromFlag:
		return "serve.id_source.instance_flag"
	case IDFromEnv:
		return "serve.id_source.instance_env"
	case IDFromConfig:
		return "serve.id_source.instance_config"
	}
	return "serve.id_source.instance_unknown"
}

func ownerSourceKey(from IDSource) string {
	switch from {
	case IDFromEnv:
		return "serve.id_source.owner_env"
	case IDFromConfig:
		return "serve.id_source.owner_config"
	case IDFromFlag:
	}
	return "serve.id_source.owner_unknown"
}
