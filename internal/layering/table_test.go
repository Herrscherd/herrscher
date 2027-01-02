package layering

type layer int

const (
	common layer = iota
	domain
	commands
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
	case commands:
		return "commands"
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
	case commands:
		return imported.layer == common || imported.layer == domain && imported.context == p.context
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

type shelf struct {
	placement placement
	packages  []string
}

func table() []shelf {
	return []shelf{
		{placement{layer: common}, []string{
			"core/accountlist",
			"core/cli",
			"core/clitext",
			"core/compactwire",
			"core/config",
			"core/contextwindow",
			"core/internal/worktreerules",
			"core/declaration",
			"core/envfile",
			"core/envx",
			"core/forgeport",
			"core/gitenv",
			"core/historywire",
			"core/identity",
			"core/internal/authz",
			"core/internal/checkout",
			"core/internal/ctxlock",
			"core/internal/dayfiles",
			"core/internal/deadline",
			"core/internal/duration",
			"core/internal/gitref",
			"core/internal/inflight",
			"core/internal/launchcmd",
			"core/internal/metrics",
			"core/internal/noticeroute",
			"core/internal/oauthflow",
			"core/internal/obs", "core/internal/pulse",
			"core/internal/openconn",
			"core/internal/redact",
			"core/internal/reviewview",
			"core/internal/runner",
			"core/internal/runtimedir",
			"core/internal/shellquote",
			"core/internal/singleturn",
			"core/internal/slug",
			"core/internal/sockfile",
			"core/internal/sshpolicy",
			"core/internal/tlspolicy",
			"core/internal/warnsink",
			"core/language",
			"core/localized",
			"core/mcpname",
			"core/outbox",
			"core/startupsecret",
			"core/statedir",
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
		}},
		{placement{layer: domain, context: "access"}, []string{"core/internal/access", "core/internal/access/admission", "core/internal/access/pluginwrites", "core/internal/access/sessiontoken", "core/internal/approval", "core/internal/approval/approvaldesk", "core/internal/approval/approvalprompt", "core/internal/approval/approvalview", "core/internal/approval/consent", "core/internal/approval/riskmodel"}},
		{placement{layer: commands, context: "access"}, []string{"core/internal/access/accesscmd", "core/internal/access/whoamicmd", "core/internal/approval/approvalhook", "core/internal/approval/approvecmd"}},
		{placement{layer: domain, context: "agent"}, []string{"core/internal/agent", "core/internal/agent/bots", "core/internal/agent/botdoor", "core/internal/agent/provision", "core/internal/agent/sessionpresence", "core/internal/agent/shipment", "core/internal/skilllibrary", "core/internal/skillopening", "core/internal/skillrepo", "core/skills"}},
		{placement{layer: commands, context: "agent"}, []string{"core/internal/agent/agentcmd", "core/internal/skilllibrary/skillcmd"}},
		{placement{layer: commands, context: "device"}, []string{"core/internal/devices/devicescmd", "core/internal/fleet/fleetcmd"}},
		{placement{layer: domain, context: "connection"}, []string{"core/accounts", "core/connectors", "core/internal/connection", "core/internal/connection/hosted", "core/internal/connection/launchenv", "core/internal/connection/relay", "core/internal/connlog", "core/keyproxy"}},
		{placement{layer: commands, context: "connection"}, []string{"core/accounts/accountcmd", "core/connectors/connectorcmd", "core/internal/connection/connectioncmd"}},
		{placement{layer: domain, context: "daemon"}, []string{"core/daemonlink", "core/daemonlock", "core/daemonproxy", "core/health", "core/instance", "core/internal/daemonsocket", "core/internal/health", "core/internal/healthcheck", "core/otelexport", "core/service"}},
		{placement{layer: commands, context: "daemon"}, []string{"core/health/healthcmd", "core/service/servicecmd"}},
		{placement{layer: domain, context: "device"}, []string{"core/discovery", "core/internal/devicelink", "core/internal/devices", "core/internal/devices/audit", "core/internal/fleet", "core/internal/tailscale"}},
		{placement{layer: domain, context: "forge"}, []string{
			"core/internal/ciloop",
			"core/internal/forge",
			"core/internal/issuetrigger",
			"core/internal/issuewebhook",
			"core/internal/localreview",
			"core/internal/prwatch",
			"core/internal/reviewloop",
			"core/internal/sessionforge",
		}},
		{placement{layer: commands, context: "forge"}, []string{"core/internal/localreview/localreviewcmd", "core/internal/sessionforge/forgecmd"}},
		{placement{layer: domain, context: "gateway"}, []string{"core/gateways"}},
		{placement{layer: domain, context: "mcp"}, []string{
			"core/internal/mcp",
			"core/internal/mcp/mcpauth",
			"core/internal/mcp/mcpcalls",
			"core/internal/mcp/mcpregistry",
			"core/internal/mcp/mcprelay",
			"core/internal/mcp/mcpweight",
			"core/selftools",
		}},
		{placement{layer: domain, context: "settings"}, []string{"core/internal/settings"}},
		{placement{layer: commands, context: "session"}, []string{
			"core/condensecmd",
			"core/internal/checkpoint/checkpointcmd",
			"core/internal/schedule/schedulecmd", "core/internal/sessionmove/movecmd",
			"core/internal/session/coordination/coordinationcmd",
			"core/internal/session/handover/handovercmd",
			"core/internal/session/queuecmd",
			"core/internal/session/sessioncmd",
		}},
		{placement{layer: commands, context: "settings"}, []string{"core/internal/settings/settingscmd"}},
		{placement{layer: domain, context: "ui"}, []string{"core/internal/ui"}},
		{placement{layer: commands, context: "ui"}, []string{"core/internal/ui/uicmd"}},
		{placement{layer: domain, context: "memory"}, []string{"core/internal/memory", "core/memorylink", "core/scope"}},
		{placement{layer: commands, context: "memory"}, []string{"core/internal/memory/memorycmd"}},
		{placement{layer: domain, context: "session"}, []string{
			"core/bridge",
			"core/internal/checkpoint",
			"core/internal/checkpoint/rewind",
			"core/internal/control",
			"core/internal/conversation",
			"core/internal/eventjournal",
			"core/internal/eventsocket",
			"core/internal/lease",
			"core/internal/rtk",
			"core/internal/schedule",
			"core/internal/schedule/scheduler",
			"core/internal/session/account",
			"core/internal/session/audience",
			"core/internal/session/backstage",
			"core/internal/session/backlog",
			"core/internal/session/board",
			"core/internal/session/bridgecall",
			"core/internal/session/bridgelink",
			"core/internal/session/budget",
			"core/internal/session/compaction",
			"core/internal/session/coordination",
			"core/internal/session/dayrelief",
			"core/internal/session/delivery",
			"core/internal/session/exchange",
			"core/internal/session/following",
			"core/internal/session/handover",
			"core/internal/session/home",
			"core/internal/session/homenotice",
			"core/internal/session/launch",
			"core/internal/session/lifecycle",
			"core/internal/session/live",
			"core/internal/session/mention",
			"core/internal/session/oneshot",
			"core/internal/session/openshells",
			"core/internal/session/outfiles",
			"core/internal/session/parkedturns",
			"core/internal/session/participants",
			"core/internal/session/pause",
			"core/internal/session/presence",
			"core/internal/session/readledger",
			"core/internal/session/record",
			"core/internal/session/roster",
			"core/internal/session/salon",
			"core/internal/session/selfrestart",
			"core/internal/session/shell",
			"core/internal/session/signinwait",
			"core/internal/session/trail",
			"core/internal/session/turn",
			"core/internal/session/turnqueue",
			"core/internal/session/voice",
			"core/internal/session/workplace",
			"core/internal/sessionmove", "core/internal/sessionmove/relocation",
			"core/internal/supervisor",
			"core/internal/transcripts",
			"core/internal/turnsummary",
			"core/sessionturns",
		}},
		{placement{layer: domain, context: "notice"}, []string{"core/internal/noticefeed", "core/internal/operatorpost", "core/internal/quiet"}},
		{placement{layer: commands, context: "notice"}, []string{"core/internal/noticefeed/noticecmd"}},
		{placement{layer: domain, context: "organisation"}, []string{"core/internal/organisation", "core/internal/projects"}},
		{placement{layer: commands, context: "organisation"}, []string{"core/internal/organisation/organisationcmd", "core/internal/projects/projectscmd"}},
		{placement{layer: domain, context: "usage"}, []string{"core/usage"}},
		{placement{layer: commands, context: "terminal"}, []string{"core/terminalcmd"}},
		{placement{layer: commands, context: "plugin"}, []string{"core/plugincmd"}},
		{placement{layer: commands, context: "usage"}, []string{"core/usage/usagecmd"}},
		{placement{layer: commands, context: "vault"}, []string{"core/vault/vaultcmd"}},
		{placement{layer: domain, context: "worktree"}, []string{"core/internal/sessiondiff", "core/internal/sessiongit", "core/internal/worktree"}},
		{placement{layer: commands, context: "worktree"}, []string{"core/internal/sessiongit/gitcmd", "core/internal/worktree/worktreecmd"}},
		{placement{layer: commands, context: "mcp"}, []string{"core/internal/mcp/mcpcmd"}},
		{placement{layer: domain, context: "model"}, []string{"core/backends", "core/modelcatalog"}},
		{placement{layer: commands, context: "model"}, []string{"core/modelcatalog/modelcmd"}},
		{placement{layer: storage}, []string{
			"core/internal/memory/recallfile",
			"core/internal/state",
			"core/internal/state/accessview",
			"core/internal/state/accountview",
			"core/internal/state/connectionview",
			"core/internal/state/coordinationview",
			"core/internal/state/daemonstore",
			"core/internal/state/hostview",
			"core/internal/state/launchview", "core/internal/state/mcpview",
			"core/internal/state/postureview",
			"core/internal/state/provisionview",
			"core/internal/state/sessionstore",
			"core/internal/state/sessionview",
			"core/internal/state/skillview",
			"core/internal/state/workplaceview",
		}},
		{placement{layer: assembly}, []string{
			"core/agentlaunch",
			"core/agenttools",
			"core/daemonclient",
			"core/errortext",
			"core/host",
			"core/internal/commandregistry",
			"core/internal/usagefeed",
			"core/operatorterminal",
		}},
		{placement{layer: edge}, []string{
			".",
			"manage",
		}},
		{placement{layer: tooling}, []string{
			"core/backendfixture",
			"core/connectors/connectorstest",
			"core/gitenv/gitenvtest",
			"core/internal/forge/forgefake",
			"core/internal/keyguard",
			"core/internal/schematest",
			"core/internal/sessionforge/sessionforgetest",
			"core/internal/sessiongit/sessiongittest",
			"core/internal/testsupport/budgettest",
			"core/internal/testsupport/daemontest",
			"core/internal/testsupport/eventview",
			"core/internal/testsupport/foldertest",
			"core/internal/testsupport/framestest",
			"core/internal/testsupport/gitspytest",
			"core/internal/testsupport/launchtest",
			"core/internal/testsupport/livetest",
			"core/internal/testsupport/runtimetest",
			"core/internal/testsupport/skilltest",
			"core/internal/testsupport/sshtest",
			"core/internal/testsupport/statesavestest",
			"core/internal/testsupport/stagingtest",
			"core/internal/testsupport/warntest",
			"core/internal/tailscale/tailscaletest",
			"core/internal/tlspolicy/tlspolicytest",
			"core/termpaint/termpainttest",
			"internal/testsupport/vaultstate",
		}},
	}
}
