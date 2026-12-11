package vendortest

// Command is the name of the command line the suites outside this package put on PATH.
const Command = "claude"

// CommandPackage is the package, relative to the module root, that builds Command.
const CommandPackage = "e2e/vendortest/cmd/" + Command

// Model is a model the backend of Command runs.
const Model = "claude-haiku-5-5"

// ConfigEnv is the variable Command reads its configuration folder from.
const ConfigEnv = envConfigDir

// MemoryEnv is the variable the memory plugin reads its folder from.
const MemoryEnv = "OBSIDIAN_VAULT"

// QuietEnv is the environment that keeps Command from writing a memory of its own or reaching out.
func QuietEnv() []string {
	return []string{
		"CLAUDE_CODE_DISABLE_AUTO_MEMORY=1",
		"ENABLE_CLAUDEAI_MCP_SERVERS=false",
		"CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1",
	}
}
