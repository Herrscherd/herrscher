package layering

type layer int

const (
	common layer = iota
	domain
	storage
	assembly
	edge
	tooling
)

func (l layer) String() string {
	switch l {
	case common:
		return "common"
	case domain:
		return "domain"
	case storage:
		return "storage"
	case assembly:
		return "assembly"
	case edge:
		return "edge"
	case tooling:
		return "tooling"
	}
	return "unknown"
}

type placement struct {
	layer   layer
	context string
}

func (p placement) String() string {
	if p.context == "" {
		return p.layer.String()
	}
	return p.layer.String() + " " + p.context
}

func (p placement) mayImport(imported placement) bool {
	switch p.layer {
	case common:
		return imported.layer == common
	case domain:
		return imported.layer == common || imported == p
	case storage:
		return imported.layer == common || imported.layer == domain || imported.layer == storage
	case assembly:
		return imported.layer != edge && imported.layer != tooling
	case edge:
		return imported.layer != tooling
	case tooling:
		return true
	}
	return false
}

func layers() map[layer][]string {
	return map[layer][]string{
		common: {
			"core/cli",
			"core/clitext",
			"core/compactwire",
			"core/config",
			"core/contextwindow",
			"core/declaration",
			"core/envx",
			"core/eventwire",
			"core/forgeport",
			"core/gitenv",
			"core/historywire",
			"core/identity",
			"core/internal/authz",
			"core/internal/gitref",
			"core/internal/instanceid",
			"core/internal/metrics",
			"core/internal/oauthflow",
			"core/internal/obs",
			"core/internal/redact",
			"core/internal/runner",
			"core/internal/runtimedir",
			"core/internal/shellquote",
			"core/internal/sockfile",
			"core/internal/tasklist",
			"core/internal/tlspolicy",
			"core/language",
			"core/localized",
			"core/outbox",
			"core/probewire",
			"core/termpaint",
			"core/timeline",
			"core/vault",
			"internal/atomicfile",
			"internal/boundedbuf",
			"internal/boundedlines",
			"internal/errwriter",
			"internal/filelock",
			"internal/jsonl",
			"internal/localname",
			"platformtext",
		},
		storage: {
			"core/internal/state",
			"core/internal/state/skilllibrary",
		},
		assembly: {
			"core/host",
		},
		edge: {
			".",
			"manage",
		},
		tooling: {
			"core/backendfixture",
			"core/internal/keyguard",
			"internal/testsupport/vaultstate",
		},
	}
}

func contexts() map[string][]string {
	return map[string][]string{
		"access":     {"core/internal/approval"},
		"agent":      {"core/internal/agent", "core/skills"},
		"connection": {"core/accounts", "core/connectors", "core/internal/connlog", "core/keyproxy"},
		"daemon":     {"core/health", "core/internal/health", "core/otelexport", "core/service"},
		"device":     {"core/discovery", "core/internal/devices", "core/internal/tailscale"},
		"forge": {
			"core/internal/ciloop",
			"core/internal/forge",
			"core/internal/issuetrigger",
			"core/internal/issuewebhook",
			"core/internal/prwatch",
			"core/internal/reviewloop",
		},
		"mcp": {
			"core/internal/mcpauth",
			"core/internal/mcpregistry",
			"core/internal/mcprelay",
			"core/internal/mcpweight",
			"core/selftools",
		},
		"memory": {"core/scope"},
		"session": {
			"core/bridge",
			"core/internal/checkpoint",
			"core/internal/control",
			"core/internal/conversation",
			"core/internal/lease",
			"core/internal/manager",
			"core/internal/rtk",
			"core/internal/schedule",
			"core/internal/sessionmove",
			"core/internal/supervisor",
			"core/internal/transcripts",
			"core/sessionturns",
		},
		"usage":    {"core/usage"},
		"worktree": {"core/internal/sessiondiff", "core/internal/worktree"},
	}
}
