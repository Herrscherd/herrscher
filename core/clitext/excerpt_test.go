package clitext

import (
	"strings"
	"testing"
)

func TestAnExcerptHoldsOnOneLineAndIsCut(t *testing.T) {
	long := strings.Repeat("é", ExcerptRunes)
	for _, tt := range []struct {
		name, text, want string
	}{
		{name: "a short text", text: "go test ./...", want: "go test ./..."},
		{name: "several lines", text: "one\r\ntwo\nthree", want: "one  two three"},
		{name: "the longest excerpt", text: long, want: long},
		{name: "a longer text", text: long + "é", want: long + "…"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := Excerpt(tt.text); got != tt.want {
				t.Fatalf("excerpt = %q, want %q", got, tt.want)
			}
		})
	}
}
