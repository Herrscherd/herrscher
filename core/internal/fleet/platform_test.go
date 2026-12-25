package fleet

import "testing"

func TestParsePlatformReadsWhatUnamePrints(t *testing.T) {
	cases := map[string]platform{
		"Linux x86_64\n": {goos: "linux", goarch: "amd64"},
		"Linux aarch64":  {goos: "linux", goarch: "arm64"},
		"Darwin arm64":   {goos: "darwin", goarch: "arm64"},
	}
	for uname, want := range cases {
		if got, err := parsePlatform(uname); err != nil || got != want {
			t.Errorf("parsePlatform(%q) = %+v, %v, want %+v", uname, got, err, want)
		}
	}
	for _, unsupported := range []string{"", "Linux", "Plan9 x86_64", "Linux vax"} {
		if _, err := parsePlatform(unsupported); err == nil {
			t.Errorf("parsePlatform(%q) accepted a platform no binary is built for", unsupported)
		}
	}
}
