package daemonproxy

import (
	"errors"
	"testing"
)

func TestParseChannelAcceptsTheTwoSocketsOnly(t *testing.T) {
	for name, want := range map[string]Channel{"command": Command, "events": Events} {
		got, err := ParseChannel(name)
		if err != nil || got != want || got.String() != name {
			t.Fatalf("ParseChannel(%q) = %v, %v; want %v", name, got, err, want)
		}
	}
	for _, name := range []string{"", "Command", "session", "approval", "command "} {
		if _, err := ParseChannel(name); !errors.Is(err, errUnknownChannel) {
			t.Fatalf("ParseChannel(%q) error = %v, want errUnknownChannel", name, err)
		}
	}
}
