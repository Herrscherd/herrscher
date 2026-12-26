package language

import "testing"

func TestTheSettingKeepsAutoAndNamesOnlyTheSupportedLanguages(t *testing.T) {
	cases := map[string]string{
		"":      Auto,
		"auto":  Auto,
		"fr":    "fr",
		"fr-FR": "fr",
		"en":    "en",
		"de":    "",
	}
	for configured, want := range cases {
		if got := Setting(configured); got != want {
			t.Fatalf("Setting(%q) = %q, want %q", configured, got, want)
		}
	}
}
