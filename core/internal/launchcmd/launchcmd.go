// Package launchcmd reads and edits the model and effort flags of the command that starts a session's agent.
package launchcmd

import "strings"

const (
	modelFlag  = "--model"
	effortFlag = "--effort"
)

// Model returns the model a launch command names, empty when it names none.
func Model(command string) string { return flagValue(command, modelFlag) }

// Effort returns the effort level a launch command names, empty when it names none.
func Effort(command string) string { return flagValue(command, effortFlag) }

// WithEffort returns the launch command with the effort level set to effort, dropping every level it named before. An empty effort leaves the command without one.
func WithEffort(command, effort string) string {
	var kept []string
	skipValue := false
	for _, field := range strings.Fields(command) {
		switch {
		case skipValue:
			skipValue = false
		case field == effortFlag:
			skipValue = true
		case strings.HasPrefix(field, effortFlag+"="):
		default:
			kept = append(kept, field)
		}
	}
	if effort != "" {
		kept = append(kept, effortFlag, effort)
	}
	return strings.Join(kept, " ")
}

func flagValue(command, flag string) string {
	fields := strings.Fields(command)
	for index, field := range fields {
		if field == flag && index+1 < len(fields) {
			return fields[index+1]
		}
		if value, ok := strings.CutPrefix(field, flag+"="); ok {
			return value
		}
	}
	return ""
}
