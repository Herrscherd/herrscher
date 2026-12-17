package cli

import "testing"

func TestRedactCredentialsKeepsTheQueryKeysAndMasksTheirValues(t *testing.T) {
	cases := []struct {
		name  string
		value string
		want  string
	}{
		{name: "public URL without query", value: "https://example.test/r.git", want: "https://example.test/r.git"},
		{name: "public URL with query", value: "https://example.test/r.git?region=eu&token=abc", want: "https://example.test/r.git?region=" + RedactedValue + "&token=" + RedactedValue},
		{name: "URL with credentials and query", value: "https://user:pw@example.test/r.git?token=abc&region=eu", want: "https://example.test/r.git?token=" + RedactedValue + "&region=" + RedactedValue},
		{name: "bare query token", value: "https://example.test/r.git?abc123", want: "https://example.test/r.git?" + RedactedValue},
		{name: "empty pair kept as a separator", value: "https://example.test/r.git?a=1&&b=2", want: "https://example.test/r.git?a=" + RedactedValue + "&&b=" + RedactedValue},
		{name: "fragment is dropped", value: "https://example.test/r.git#token=abc", want: "https://example.test/r.git"},
		{name: "credentials, query and fragment", value: "https://user:pw@example.test/r.git?region=eu#token=abc", want: "https://example.test/r.git?region=" + RedactedValue},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := redactCredentials(c.value); got != c.want {
				t.Fatalf("redactCredentials(%q) = %q, want %q", c.value, got, c.want)
			}
		})
	}
}
