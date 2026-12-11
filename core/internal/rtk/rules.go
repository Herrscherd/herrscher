package rtk

import (
	"errors"
	"io/fs"
	"os"
	"slices"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/declaration"
)

// HasUserHook reports whether one of the settings files the backends read for projectDir and home declares a hook that runs rtk.
func HasUserHook(projectDir, home string) bool {
	return anySettings(projectDir, home, func(settings contracts.ShellSettings, path string) bool {
		raw, err := os.ReadFile(path)
		return err == nil && slices.ContainsFunc(settings.Hooks(raw), runsRTK)
	})
}

func runsRTK(command string) bool {
	return strings.Contains(command, userHookMarker) || strings.Contains(command, userRewriteMarker)
}

// GovernedByRule reports whether a rule of one of the settings files the backends read for projectDir and home could hold the command back. A file that exists but cannot be read counts as a match, so the command runs as written and the backend applies its own rules.
func GovernedByRule(command, projectDir, home string) bool {
	return anySettings(projectDir, home, func(settings contracts.ShellSettings, path string) bool {
		raw, err := os.ReadFile(path)
		if errors.Is(err, fs.ErrNotExist) {
			return false
		}
		return err != nil || settings.Governs(raw, command)
	})
}

func anySettings(projectDir, home string, holds func(settings contracts.ShellSettings, path string) bool) bool {
	for _, decl := range declaration.All() {
		settings := decl.ShellSettings
		if settings == nil {
			continue
		}
		if slices.ContainsFunc(settings.Files(projectDir, home), func(path string) bool { return holds(settings, path) }) {
			return true
		}
	}
	return false
}
