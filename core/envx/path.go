package envx

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// ReachUserCommands appends ~/.local/bin, where the vendor CLIs install themselves, to the PATH of this process. An ssh
// command or a service starts without it.
func ReachUserCommands() error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	return os.Setenv("PATH", withUserCommands(os.Getenv("PATH"), home))
}

func withUserCommands(path, home string) string {
	userCommands := filepath.Join(home, ".local", "bin")
	if path == "" {
		return userCommands
	}
	if slices.Contains(filepath.SplitList(path), userCommands) {
		return path
	}
	return strings.Join([]string{path, userCommands}, string(os.PathListSeparator))
}
