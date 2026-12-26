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

func TestReachingUserCommandsCompletesThePathOfTheProcess(t *testing.T) {
	home := t.TempDir()
	setHome(t, home)
	t.Setenv("PATH", "system")

	if err := ReachUserCommands(); err != nil {
		t.Fatal(err)
	}

	if want := withUserCommands("system", home); os.Getenv("PATH") != want {
		t.Fatalf("PATH = %q, want %q", os.Getenv("PATH"), want)
	}
}

func TestThePathIsLeftAloneWithoutAHome(t *testing.T) {
	for name, home := range map[string]string{"unset": "", "missing": filepath.Join(t.TempDir(), "missing")} {
		t.Run(name, func(t *testing.T) {
			setHome(t, home)
			t.Setenv("PATH", "system")

			if err := ReachUserCommands(); err == nil {
				t.Fatal("no error without a home")
			}

			if os.Getenv("PATH") != "system" {
				t.Fatalf("PATH = %q, want it untouched", os.Getenv("PATH"))
			}
		})
	}
}

func setHome(t *testing.T, home string) {
	t.Helper()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
}
