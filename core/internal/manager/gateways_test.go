package manager

import (
	"errors"
	"slices"
	"testing"

	"github.com/Herrscherd/herrscher/core/cli"
)

func TestParseGateways(t *testing.T) {
	def := []string{"chat"}
	cases := []struct {
		name     string
		list     string
		chat     bool
		defaults []string
		want     []string
	}{
		{"default falls back to injected", "", true, def, []string{"chat"}},
		{"chatless home takes none", "", false, def, nil},
		{"explicit list", "chat,alpha", true, def, []string{"chat", "alpha"}},
		{"trims and drops empties", " chat , , alpha ", true, def, []string{"chat", "alpha"}},
		{"dedups", "chat,chat", true, def, []string{"chat"}},
		{"bare comma defaults", ",", true, def, []string{"chat"}},
		{"all empty separators default", " , , ", true, def, []string{"chat"}},
		{"case insensitive", "Chat", true, def, []string{"chat"}},
		{"drops invalid path entry", "../chat,alpha", true, def, []string{"alpha"}},
		{"drops invalid charset", "bad kind!,chat", true, def, []string{"chat"}},
		{"all invalid defaults", "bad kind!", true, def, []string{"chat"}},
		{"empty defaults yield nothing", "", true, nil, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ParseGateways(tc.list, tc.chat, tc.defaults)
			if err != nil {
				t.Fatalf("ParseGateways(%q,%v,%v) error %v", tc.list, tc.chat, tc.defaults, err)
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("ParseGateways(%q,%v,%v) = %v, want %v", tc.list, tc.chat, tc.defaults, got, tc.want)
			}
		})
	}
}

func TestParseGatewaysRefusesAListForAChatlessHome(t *testing.T) {
	for _, list := range []string{"terminal", "chat", " , "} {
		_, err := ParseGateways(list, false, []string{"chat"})
		var invalid *cli.InvalidValueError
		if !errors.As(err, &invalid) || invalid.Field != "gateways" {
			t.Fatalf("ParseGateways(%q) error = %v, want an invalid gateways value", list, err)
		}
	}
}
