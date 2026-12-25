package envx

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
)

var errForeignHome = errors.New("the home directory belongs to another user")

// ReachUserCommands appends ~/.local/bin, where the vendor CLIs install themselves, to the PATH of this process. An ssh
// command or a service starts without it. The home of another user, which sudo can leave in place, adds nothing.
func ReachUserCommands() error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	info, err := os.Stat(home)
	if err != nil {
		return err
	}
	if !ownedByThisUser(info) {
		return errForeignHome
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
	return path + string(os.PathListSeparator) + userCommands
}
