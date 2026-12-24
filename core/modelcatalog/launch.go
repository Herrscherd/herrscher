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
