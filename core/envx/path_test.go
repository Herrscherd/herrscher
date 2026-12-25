package envx

import (
	"os"
	"path/filepath"
	"testing"
)

func TestUserCommandsAreReachedAfterTheRestOfThePath(t *testing.T) {
	home := t.TempDir()
	userCommands := filepath.Join(home, ".local", "bin")
	system := filepath.Join(home, "system")
	separator := string(os.PathListSeparator)
	for _, tt := range []struct{ name, path, want string }{
		{"missing", system, system + separator + userCommands},
		{"already there", userCommands + separator + system, userCommands + separator + system},
		{"no path", "", userCommands},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := withUserCommands(tt.path, home); got != tt.want {
				t.Fatalf("path = %q, want %q", got, tt.want)
			}
		})
	}
}
