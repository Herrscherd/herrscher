package skills

import "testing"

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
