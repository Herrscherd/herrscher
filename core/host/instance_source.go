package host

// IDSource names where a requested instance id or owner id came from, so a mismatch names the setting to change.
type IDSource int

// The places an instance id or an owner id is read from.
const (
	IDFromUnknown IDSource = iota
	IDFromFlag
	IDFromEnv
	IDFromConfig
)

// IDSources records where Options.InstanceID and Options.Owner came from.
type IDSources struct {
	Instance IDSource
	Owner    IDSource
}

func (s IDSources) requestKey(optID string) string {
	if optID != "" {
		return s.instanceKey()
	}
	return s.ownerKey()
}

func (s IDSources) instanceKey() string {
	switch s.Instance {
	case IDFromFlag:
		return "serve.id_source.instance_flag"
	case IDFromEnv:
		return "serve.id_source.instance_env"
	case IDFromConfig:
		return "serve.id_source.instance_config"
	case IDFromUnknown:
	}
	return "serve.id_source.instance_unknown"
}

func (s IDSources) ownerKey() string {
	switch s.Owner {
	case IDFromEnv:
		return "serve.id_source.owner_env"
	case IDFromConfig:
		return "serve.id_source.owner_config"
	case IDFromFlag, IDFromUnknown:
	}
	return "serve.id_source.owner_unknown"
}
