package main

import (
	"context"
	"slices"
	"testing"
)

func TestTheBrowserOpensTheLinkWithTheSystemsOwnOpener(t *testing.T) {
	const raw = "https://id.example/authorize?state=abc&code_challenge=def"
	link, err := httpsLink(raw)
	if err != nil {
		t.Fatalf("httpsLink(%q): %v", raw, err)
	}
	cases := []struct {
		goos string
		args []string
	}{
		{"linux", []string{"xdg-open", raw}},
		{"darwin", []string{"open", raw}},
		{"windows", []string{"rundll32", "url.dll,FileProtocolHandler", raw}},
	}
	for _, tc := range cases {
		command := browserCommand(context.Background(), tc.goos, link)
		if command == nil || !slices.Equal(command.Args, tc.args) {
			t.Errorf("browserCommand(%s) = %v, want %q", tc.goos, command, tc.args)
		}
	}
}

func TestAnUnknownSystemOpensNothingAndSaysNothing(t *testing.T) {
	link, err := httpsLink("https://id.example/")
	if err != nil {
		t.Fatalf("httpsLink: %v", err)
	}
	if browserCommand(context.Background(), "plan9", link) != nil {
		t.Fatal("browserCommand on plan9 found an opener")
	}
}

func TestTheBrowserRefusesAnythingButAnHTTPSLinkBeforeOpeningIt(t *testing.T) {
	for _, raw := range []string{
		"http://id.example/authorize",
		"file:///etc/passwd",
		"javascript:alert(1)",
		"https:///authorize",
		"ftp://id.example/",
	} {
		if _, err := httpsLink(raw); err == nil {
			t.Errorf("httpsLink(%q) accepted a link the browser must not open", raw)
		}
	}
}
