package rtk

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const (
	claudeDir       = ".claude"
	projectFile     = "settings.json"
	localFile       = "settings.local.json"
	bashTool        = "Bash"
	bashRuleOpen    = "Bash("
	bashRuleClose   = ")"
	prefixRuleEnd   = ":*"
	wildcardMarker  = "*"
	wildcardPattern = ".*"
)

type permissionsFile struct {
	Permissions struct {
		Ask  []string `json:"ask"`
		Deny []string `json:"deny"`
	} `json:"permissions"`
}

// SettingsPaths are the Claude settings files that govern a session: the project's own files under projectDir and the operator's file under home.
func SettingsPaths(projectDir, home string) []string {
	var paths []string
	if projectDir != "" {
		paths = append(paths, filepath.Join(projectDir, claudeDir, projectFile), filepath.Join(projectDir, claudeDir, localFile))
	}
	if home != "" {
		paths = append(paths, filepath.Join(home, claudeDir, projectFile))
	}
	return paths
}

// GovernedByRule reports whether an ask or deny rule of one of the settings files could match the Bash command. A file that exists but cannot be read or parsed counts as a match, so the command runs as written and Claude Code applies its own rules.
func GovernedByRule(command string, paths ...string) bool {
	for _, path := range paths {
		raw, err := os.ReadFile(path)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return true
		}
		var doc permissionsFile
		if err := json.Unmarshal(raw, &doc); err != nil {
			return true
		}
		for _, rule := range append(doc.Permissions.Ask, doc.Permissions.Deny...) {
			if bashRuleMatches(rule, command) {
				return true
			}
		}
	}
	return false
}

func bashRuleMatches(rule, command string) bool {
	if rule == bashTool {
		return true
	}
	if !strings.HasPrefix(rule, bashRuleOpen) || !strings.HasSuffix(rule, bashRuleClose) {
		return false
	}
	pattern := strings.TrimSuffix(strings.TrimPrefix(rule, bashRuleOpen), bashRuleClose)
	switch {
	case strings.HasSuffix(pattern, prefixRuleEnd):
		prefix := strings.TrimSuffix(pattern, prefixRuleEnd)
		return command == prefix || strings.HasPrefix(command, prefix+" ")
	case strings.Contains(pattern, wildcardMarker):
		return wildcardMatches(pattern, command)
	}
	return command == pattern
}

func wildcardMatches(pattern, command string) bool {
	parts := strings.Split(pattern, wildcardMarker)
	for i, part := range parts {
		parts[i] = regexp.QuoteMeta(part)
	}
	expression := regexp.MustCompile("^" + strings.Join(parts, wildcardPattern) + "$")
	return expression.MatchString(command)
}
