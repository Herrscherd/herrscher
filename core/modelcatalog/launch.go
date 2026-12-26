package modelcatalog

import "strings"

const (
	modelFlag  = "--model"
	effortFlag = "--effort"
)

// LaunchModel returns the model a launch command names, empty when it names none.
func LaunchModel(command string) string { return launchFlag(command, modelFlag) }

// LaunchEffort returns the effort level a launch command names, empty when it names none.
func LaunchEffort(command string) string { return launchFlag(command, effortFlag) }

// ReplaceEffort returns the launch command with the effort level set to effort, dropping every level it named before. An empty effort leaves the command without one.
func ReplaceEffort(command, effort string) string {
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

func launchFlag(command, flag string) string {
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
