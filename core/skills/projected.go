package skills

import (
	"strings"
	"unicode"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

// IsProjected reports whether a learned skill is written to a session's projection: an active skill with a body and a name a folder can carry.
func IsProjected(node contracts.Node) bool {
	return isProjectableBody(node) && UsableName(LearnedName(node.Key))
}

// UsableName reports whether name can be the folder and the name of a skill on disk.
func UsableName(name string) bool {
	return name != "" && name != "." && name != ".." && !strings.ContainsAny(name, `/\`) && !strings.ContainsFunc(name, unsafeInName)
}

// LearnedName returns the name of the learned skill stored under key.
func LearnedName(key string) string {
	return key[strings.LastIndex(key, "/")+1:]
}

// RenderLearned returns the SKILL.md of a learned skill published under name, the one rendering shared by the projection and the promotion to the library.
func RenderLearned(name string, node contracts.Node) (string, bool) {
	if !isProjectableBody(node) || !UsableName(name) {
		return "", false
	}
	return "---\nname: " + name + "\ndescription: " + NormalizeDescription(node.Title) + "\n---\n" + strings.TrimSpace(node.Body) + "\n", true
}

func isProjectableBody(node contracts.Node) bool {
	return node.Kind == contracts.KindSkill && isLiveState(node.Meta[contracts.MetaState]) && strings.TrimSpace(node.Body) != ""
}

func isLiveState(state string) bool {
	return state == "" || state == contracts.StateActive
}

func unsafeInName(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }
