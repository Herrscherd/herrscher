package approval

import (
	"slices"
	"strings"

	"github.com/Herrscherd/herrscher/core/declaration"
)

// SubagentTools are the tools a session calls to start a sub-agent, all refused while the sub-agent switch is off.
func SubagentTools() []string {
	return []string{toolTask, toolAgent}
}

// WithoutSubagents is the policy that refuses every tool a session starts a sub-agent with.
func WithoutSubagents() Policy {
	tools := SubagentTools()
	policy := make(Policy, 0, len(tools))
	for _, tool := range tools {
		policy = append(policy, Rule{Decision: Deny, Tool: tool})
	}
	return policy
}

// VerbTool is the tool name a daemon verb carries when a session asks the operator to run it: `allow --always` writes the exact verb, and a wider rule such as `allow Herrscher(schedule add *)` is written by hand with `approve rule`.
const VerbTool = "Herrscher"

const (
	keyFilePath   = "file_path"
	toolBash      = "Bash"
	toolRead      = "Read"
	toolEdit      = "Edit"
	toolWrite     = "Write"
	toolWebFetch  = "WebFetch"
	toolWebSearch = "WebSearch"
	toolGrep      = "Grep"
	toolLS        = "LS"
	toolTask      = "Task"
	toolAgent     = "Agent"
)

const mcpToolPrefix = "mcp__"

// MCPTool returns the name a provider gives the tool of an MCP server, which approval rules name: mcp__<server>__<tool>.
func MCPTool(server, tool string) string {
	return mcpToolPrefix + server + "__" + tool
}

// CanonicalTool returns the name the approval rules use for a tool: a name a backend declares an alias for becomes the tool it stands for, any other name is kept. A tool the rules already know, one of an MCP server and a daemon verb are never renamed, an alias to a tool the rules do not know is ignored, and of two aliases the one the modes guard most wins.
func CanonicalTool(tool string) string {
	if isRuleTool(tool) || tool == VerbTool || strings.HasPrefix(tool, mcpToolPrefix) {
		return tool
	}
	canonical := ""
	for _, alias := range declaration.ApprovalAliases(tool) {
		if isRuleTool(alias) && (canonical == "" || guardOf(alias) > guardOf(canonical)) {
			canonical = alias
		}
	}
	if canonical == "" {
		return tool
	}
	return canonical
}

func isRuleTool(tool string) bool {
	return ReadOnly(tool) || editsFiles(tool) || runsCommand(tool) || slices.Contains(SubagentTools(), tool)
}

const (
	guardRead = iota
	guardOther
	guardEdit
	guardCommand
)

func guardOf(tool string) int {
	switch {
	case runsCommand(tool):
		return guardCommand
	case editsFiles(tool):
		return guardEdit
	case ReadOnly(tool):
		return guardRead
	}
	return guardOther
}

func subjectKeys(tool string) []string {
	switch tool {
	case toolBash:
		return []string{"command"}
	case toolEdit, toolWrite:
		return []string{keyFilePath}
	case toolRead:
		return []string{keyFilePath, "target_file"}
	case "NotebookEdit":
		return []string{"notebook_path", keyFilePath}
	case toolWebFetch:
		return []string{"url"}
	case toolWebSearch:
		return []string{"query"}
	}
	return nil
}

// SubjectOf pulls the part of a tool call that rules match against.
func SubjectOf(tool string, input map[string]any) string {
	for _, k := range subjectKeys(tool) {
		if s, ok := input[k].(string); ok && s != "" {
			return s
		}
	}
	return ""
}
