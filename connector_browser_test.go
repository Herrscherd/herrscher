package main

import (
	"slices"
	"testing"
)

func TestTheBrowserOpensTheLinkWithTheSystemsOwnOpener(t *testing.T) {
	const link = "https://id.example/authorize?state=abc&code_challenge=def"
	cases := []struct {
		goos string
		name string
		args []string
	}{
		{"linux", "xdg-open", []string{link}},
		{"darwin", "open", []string{link}},
		{"windows", "rundll32", []string{"url.dll,FileProtocolHandler", link}},
	}
	for _, tc := range cases {
		name, args, ok := browserCommand(tc.goos, link)
		if !ok || name != tc.name || !slices.Equal(args, tc.args) {
			t.Errorf("browserCommand(%s) = %q %q %v, want %q %q", tc.goos, name, args, ok, tc.name, tc.args)
		}
	}
}

func TestAnUnknownSystemOpensNothingAndSaysNothing(t *testing.T) {
	if _, _, ok := browserCommand("plan9", "https://id.example/"); ok {
		t.Fatal("browserCommand on plan9 found an opener")
	}
}
