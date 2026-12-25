package runtimedir

import "testing"

func TestSafeNameKeepsOnlyWhatIsSafeInAFileName(t *testing.T) {
	names := map[string]string{
		"":              "",
		"Review-2_b":    "Review-2_b",
		"../etc/passwd": "---etc-passwd",
		"a b:c\\d":      "a-b-c-d",
		"é":             "-",
	}
	for name, want := range names {
		if got := SafeName(name); got != want {
			t.Errorf("SafeName(%q) = %q, want %q", name, got, want)
		}
	}
}
