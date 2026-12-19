package skills

import (
	"strings"
	"testing"
)

func TestLearnedDirNameKeepsDistinctKeysApart(t *testing.T) {
	keys := []string{
		"agents/alpha/skills/deploy",
		"agents/beta/skills/deploy",
		"agents/alpha/skills/deploy/x",
		"agents%2Falpha%2Fskills%2Fdeploy",
		"agents/alpha-skills/deploy",
		".",
		"..",
	}
	seen := make(map[string]string, len(keys))
	for _, key := range keys {
		dir := LearnedDirName(key)
		if other, dup := seen[dir]; dup {
			t.Fatalf("keys %q and %q share the folder %q", other, key, dir)
		}
		seen[dir] = key
		for _, c := range []byte(dir) {
			if c == '/' || c == '\\' || c == '.' {
				t.Fatalf("folder %q of %q is not a plain name", dir, key)
			}
		}
	}
}

func TestLearnedDirNameStaysWithinNameMax(t *testing.T) {
	const nameMax = 255
	prefix := "agents/alpha/skills/"
	keys := map[string]string{
		"accented": prefix + strings.Repeat("é", 40),
		"cjk":      prefix + strings.Repeat("漢", 30),
		"long-one": prefix + strings.Repeat("x", 300) + "1",
		"long-two": prefix + strings.Repeat("x", 300) + "2",
	}
	seen := make(map[string]string, len(keys))
	for label, key := range keys {
		dir := LearnedDirName(key)
		if len(dir) > nameMax {
			t.Fatalf("folder of %s is %d bytes, over NAME_MAX %d", label, len(dir), nameMax)
		}
		if other, dup := seen[dir]; dup {
			t.Fatalf("%s and %s share the folder %q", other, label, dir)
		}
		seen[dir] = label
	}
}

func TestLearnedDirNameKeepsShortKeysReadable(t *testing.T) {
	if got := LearnedDirName("agents/alpha/skills/deploy"); got != "agents%2Falpha%2Fskills%2Fdeploy" {
		t.Fatalf("short key folder = %q, want its escaped key", got)
	}
}
