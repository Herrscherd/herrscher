package backends

import (
	"errors"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/backend"
	"github.com/Herrscherd/herrscher-contracts/plugin"
)

func TestDefaultCommandIsTheConfiguredOneThenThePreferredOneThenTheFirstInstalled(t *testing.T) {
	installed := []plugin.Plugin{
		withoutCommand("without-command"),
		withCommand("first", "first-cli"),
		withCommand("second", "second-cli"),
	}
	for _, tc := range []struct {
		configured, preferred, want string
	}{
		{configured: "own --flag", preferred: "second", want: "own --flag"},
		{preferred: "second", want: "second-cli"},
		{preferred: "without-command", want: "first-cli"},
		{want: "first-cli"},
	} {
		got, err := DefaultCommand(tc.configured, tc.preferred, installed)
		if err != nil || got != tc.want {
			t.Errorf("DefaultCommand(%q, %q) = %q, %v; want %q", tc.configured, tc.preferred, got, err, tc.want)
		}
	}
	for idx, order := range map[int]int{1: 2, 2: 1} {
		installed[idx].Declaration = &backend.Declaration{Usage: backend.UsageDeclaration{Name: "shown", Order: order}}
	}
	if got, err := DefaultCommand("", "", installed); err != nil || got != "second-cli" {
		t.Errorf("DefaultCommand with declared places = %q, %v; want the backend shown first", got, err)
	}
	installed[2].Declaration.Usage.Name = ""
	if got, err := DefaultCommand("", "", installed); err != nil || got != "first-cli" {
		t.Errorf("DefaultCommand with one backend out of the panels = %q, %v; want the one shown", got, err)
	}
	if got, err := DefaultCommand("", "", installed[:1]); !errors.Is(err, ErrNone) {
		t.Fatalf("DefaultCommand without a backend = %q, %v; want ErrNone", got, err)
	}
}

func TestTheOwnerOfACommandIsReadBehindEnvAndQuotes(t *testing.T) {
	installed := []plugin.Plugin{withCommand("banyan", "banyan")}
	cases := map[string]string{
		"banyan --model x":             "banyan",
		"/usr/bin/banyan":              "banyan",
		"env HERRSCHER_X=1 banyan --x": "banyan",
		"env A=1 B=2 /opt/bin/banyan":  "banyan",
		"FOO=1 banyan --x":             "banyan",
		"env -i banyan":                "banyan",
		"env -u HOME banyan":           "banyan",
		"env -C /tmp banyan":           "banyan",
		"env -- banyan":                "banyan",
		"env -i FOO=1 -u HOME banyan":  "banyan",
		`"/opt/my tools/banyan" --x`:   "banyan",
		`'/opt/my tools/banyan' --x`:   "banyan",
		"cedar --x":                    "",
		"env":                          "",
		"":                             "",
	}
	for cmd, want := range cases {
		if got := ownerOf(cmd, installed); got != want {
			t.Errorf("ownerOf(%q) = %q, want %q", cmd, got, want)
		}
	}
}

func TestACommandOwnedByAnotherKindIsDropped(t *testing.T) {
	installed := []plugin.Plugin{withCommand("banyan", "banyan"), withCommand("cedar", "cedar")}
	cases := []struct{ vendor, cmd, want string }{
		{"banyan", "cedar --model x", ""},
		{"banyan", "/opt/wrapper.sh", "/opt/wrapper.sh"},
		{"banyan", "banyan", "banyan"},
		{"cedar", "cedar --debug", "cedar --debug"},
	}
	for _, c := range cases {
		chosen, err := Chooser{Installed: installed}.ForLaunch(t.Context(), Wish{Vendor: c.vendor, Cmd: c.cmd})
		if err != nil {
			t.Fatalf("ForLaunch(%q, %q): %v", c.vendor, c.cmd, err)
		}
		if chosen.Cmd != c.want || chosen.Plugin.Manifest.Kind != c.vendor {
			t.Errorf("ForLaunch(%q, %q) = %q on %s, want %q", c.vendor, c.cmd, chosen.Cmd, chosen.Plugin.Manifest.Kind, c.want)
		}
	}
}
