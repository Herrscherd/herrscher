package main

const (
	paramCeiling = "Ceiling"
	paramCommand = "Command"
	paramContent = "Content"
	paramCount   = "Count"
	paramFile    = "File"
	paramName    = "Name"
	paramOutput  = "Output"
	paramSession = "Session"
	paramSpent   = "Spent"
)

const (
	msgUsage           msgKey = "contextab.usage"
	msgFlagHerrscher   msgKey = "contextab.flag.herrscher"
	msgFlagState       msgKey = "contextab.flag.state"
	msgFlagRoot        msgKey = "contextab.flag.root"
	msgFlagInstance    msgKey = "contextab.flag.instance"
	msgFlagModel       msgKey = "contextab.flag.model"
	msgFlagBackend     msgKey = "contextab.flag.backend"
	msgFlagBackendCLI  msgKey = "contextab.flag.backend_cli"
	msgFlagMaxUSD      msgKey = "contextab.flag.max_usd"
	msgFlagJSON        msgKey = "contextab.flag.json"
	msgErrFlags        msgKey = "contextab.error.flags"
	msgErrRequired     msgKey = "contextab.error.required"
	msgErrMaxUSD       msgKey = "contextab.error.max_usd"
	msgErrVersion      msgKey = "contextab.error.version"
	msgErrCommand      msgKey = "contextab.error.command"
	msgErrSpendCap     msgKey = "contextab.error.spend_cap"
	msgErrAgentSwitch  msgKey = "contextab.error.agent_switch"
	msgErrTurnTimeout  msgKey = "contextab.error.turn_timeout"
	msgErrGit          msgKey = "contextab.error.git"
	msgErrNoSession    msgKey = "contextab.error.no_session"
	msgErrHistory      msgKey = "contextab.error.history"
	msgErrSessionInfo  msgKey = "contextab.error.session_info"
	msgErrUsageReport  msgKey = "contextab.error.usage_report"
	msgErrReadFile     msgKey = "contextab.error.read_file"
	msgErrReport       msgKey = "contextab.error.report"
	msgErrInterrupted  msgKey = "contextab.error.interrupted"
	msgErrSystem       msgKey = "contextab.error.system"
	msgMismatchAbsent  msgKey = "contextab.mismatch.still_exists"
	msgMismatchMissing msgKey = "contextab.mismatch.missing"
	msgMismatchContent msgKey = "contextab.mismatch.content"
	msgTableMode       msgKey = "contextab.table.mode"
	msgTableTasksOK    msgKey = "contextab.table.tasks_ok"
	msgTableTurns      msgKey = "contextab.table.turns"
	msgTableInputTurn  msgKey = "contextab.table.input_per_turn"
	msgTableCacheRate  msgKey = "contextab.table.cache_rate"
	msgTableCostTask   msgKey = "contextab.table.cost_per_task"
	msgTableTotal      msgKey = "contextab.table.total"
	msgTableTask       msgKey = "contextab.table.task"
	msgTableSuccess    msgKey = "contextab.table.success"
	msgTableSession    msgKey = "contextab.table.session"
	msgTableCost       msgKey = "contextab.table.cost"
	msgTableMismatches msgKey = "contextab.table.mismatches"
	msgYes             msgKey = "contextab.yes"
	msgNo              msgKey = "contextab.no"
)

type keyParams struct {
	key    msgKey
	params []string
}

func paramsOf(key msgKey) []string {
	for _, entry := range paramTable() {
		if entry.key == key {
			return entry.params
		}
	}
	return nil
}

func paramTable() []keyParams {
	return []keyParams{
		{key: msgErrRequired, params: []string{paramName}},
		{key: msgErrVersion, params: []string{paramName}},
		{key: msgErrCommand, params: []string{paramCommand}},
		{key: msgErrSpendCap, params: []string{paramSpent, paramCeiling}},
		{key: msgErrAgentSwitch, params: []string{paramFile}},
		{key: msgErrTurnTimeout, params: []string{paramSession, paramCount}},
		{key: msgErrGit, params: []string{paramCommand, paramOutput}},
		{key: msgErrNoSession, params: []string{paramName}},
		{key: msgErrReadFile, params: []string{paramFile}},
		{key: msgMismatchAbsent, params: []string{paramFile}},
		{key: msgMismatchMissing, params: []string{paramFile}},
		{key: msgMismatchContent, params: []string{paramFile, paramContent}},
	}
}
