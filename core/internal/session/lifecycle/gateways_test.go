package lifecycle

import (
	"errors"
	"slices"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/session/home"
)

func TestGateways(t *testing.T) {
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
			got, err := New(Needs{DefaultGateways: fixedGateways(tc.defaults)}).gatewaysOf(tc.list, tc.chat)
			if err != nil {
				t.Fatalf("gatewaysOf(%q,%v,%v) error %v", tc.list, tc.chat, tc.defaults, err)
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("gatewaysOf(%q,%v,%v) = %v, want %v", tc.list, tc.chat, tc.defaults, got, tc.want)
			}
		})
	}
}

func TestGatewaysRefusesAListForAChatlessHome(t *testing.T) {
	for _, list := range []string{"terminal", "chat", " , "} {
		_, err := New(Needs{DefaultGateways: fixedGateways([]string{"chat"})}).gatewaysOf(list, false)
		if refused, found := errors.AsType[*NoChatError](err); !found || refused.Gateways != list {
			t.Fatalf("gatewaysOf(%q) error = %v, want the list refused in a home without a chat gateway", list, err)
		}
	}
}

func TestAdoptionGrantsTheChatGatewayOnATerminalHome(t *testing.T) {
	desk := New(Needs{DefaultGateways: fixedGateways([]string{"chat"})})
	terminal := home.Ref{ID: home.Terminal, Type: home.Terminal}
	for adopted, want := range map[string][]string{"adopted-session": {"chat"}, "": nil} {
		options, err := desk.optionsOf(Wanted{CostGiven: true}, "", home.Place{Home: terminal, Adopted: adopted})
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(options.Gateways, want) {
			t.Fatalf("adopting %q on a terminal home gave the gateways %v, want %v", adopted, options.Gateways, want)
		}
	}
}

func fixedGateways(names []string) func() []string {
	return func() []string { return names }
}

func TestGatewaysRefusesAnExplicitGatewayThatIsCut(t *testing.T) {
	desk := New(Needs{
		DefaultGateways: fixedGateways([]string{"chat"}),
		GatewayCut:      func(kind string) bool { return kind == "alpha" },
	})
	_, err := desk.gatewaysOf("chat,alpha", true)
	if cut, ok := errors.AsType[*home.GatewayCutError](err); !ok || cut.Gateway != "alpha" {
		t.Fatalf("gatewaysOf with a cut gateway named = %v, want alpha refused", err)
	}
	if got, err := desk.gatewaysOf("chat", true); err != nil || !slices.Equal(got, []string{"chat"}) {
		t.Fatalf("gatewaysOf with only switched-on gateways = %v, %v", got, err)
	}
}
