package slug_test

import (
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/slug"
)

func TestOf(t *testing.T) {
	for name, want := range map[string]string{
		"Roblox Dev":                         "roblox-dev",
		"  rin  ":                            "rin",
		"_a//b_":                             "a-b",
		"été":                                "t",
		"🙂":                                  "",
		"":                                   "",
		strings.Repeat("x", 80):              strings.Repeat("x", 64),
		strings.Repeat("x", 63) + "--" + "y": strings.Repeat("x", 63),
	} {
		if got := slug.Of(name); got != want {
			t.Errorf("Of(%q) = %q, want %q", name, got, want)
		}
	}
}
