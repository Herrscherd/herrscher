package launch_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/session/launch"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/launchtest"
)

var errConfigUnreadable = errors.New("config unreadable")

func TestASessionRunsTheDefaultsWhenNothingIsAsked(t *testing.T) {
	got := choose(t, twoVendors(), launch.Wish{})
	if want := (launch.Runtime{Cmd: defaultCmd, Backend: "stream"}); got != want {
		t.Fatalf("runtime = %+v, want %+v", got, want)
	}
}

func TestASessionRunsWhatItsCallerAsks(t *testing.T) {
	got := choose(t, twoVendors(), launch.Wish{Cmd: "cedar --fast", Backend: "tmux", Agent: "rin", Vendor: "cedar", Model: "gw-cedar-1"})
	want := launch.Runtime{Cmd: "cedar --fast", CmdGiven: true, Backend: "tmux", Agent: "rin", Vendor: "cedar", Model: "gw-cedar-1"}
	if got != want {
		t.Fatalf("runtime = %+v, want %+v", got, want)
	}
}

func TestASessionThatNamesNoAgentRunsTheDefaultOne(t *testing.T) {
	world := twoVendors()
	world.DefaultAgent = "rin"
	if got := choose(t, world, launch.Wish{}); got.Agent != "rin" {
		t.Fatalf("agent = %q, want the default rin", got.Agent)
	}
	if got := choose(t, world, launch.Wish{Agent: "bob"}); got.Agent != "bob" {
		t.Fatalf("agent = %q, want the asked bob", got.Agent)
	}
}

func TestASessionAskedWithoutAnAgentIgnoresTheDefaultOne(t *testing.T) {
	world := twoVendors()
	world.DefaultAgent = "rin"
	world.Profiles = map[string]launch.Profile{"rin": {Vendor: "cedar", Model: "gw-cedar-1"}}
	got := choose(t, world, launch.Wish{NoAgent: true})
	if want := (launch.Runtime{Cmd: defaultCmd, Backend: "stream"}); got != want {
		t.Fatalf("runtime = %+v, want nothing of the default agent", got)
	}
	if err := refusedChoice(t, world, launch.Wish{Agent: "bob", NoAgent: true}); !errors.Is(err, launch.ErrConflictingAgent) {
		t.Fatalf("err = %v, want an agent and no agent refused together", err)
	}
}

func TestTheModelComesFromTheClosestSource(t *testing.T) {
	const daemonModel, vendorModel, agentModel, askedModel = "gw-banyan-opal-5", "gw-banyan-spruce-5", "gw-banyan-hazel-5", "gw-cedar-1"
	cases := []struct {
		name    string
		profile launch.Profile
		vendors map[string]string
		wish    launch.Wish
		want    string
	}{
		{"the daemon default serves a session that asks nothing", launch.Profile{}, nil, launch.Wish{}, daemonModel},
		{"the vendor default beats the daemon one", launch.Profile{}, map[string]string{"banyan": vendorModel}, launch.Wish{Vendor: "banyan"}, vendorModel},
		{"the vendor default of another vendor is not read", launch.Profile{}, map[string]string{"cedar": "gw-cedar-1"}, launch.Wish{Vendor: "banyan"}, daemonModel},
		{"the agent model beats the vendor and daemon ones", launch.Profile{Vendor: "banyan", Model: agentModel}, map[string]string{"banyan": vendorModel}, launch.Wish{Agent: "rin"}, agentModel},
		{"the vendor of the agent picks the vendor default", launch.Profile{Vendor: "banyan"}, map[string]string{"banyan": vendorModel}, launch.Wish{Agent: "rin"}, vendorModel},
		{"an agent model that does not fit the asked vendor is skipped", launch.Profile{Vendor: "banyan", Model: agentModel}, map[string]string{"cedar": "gw-cedar-1"}, launch.Wish{Agent: "rin", Vendor: "cedar"}, "gw-cedar-1"},
		{"a vendor default that does not fit its vendor is skipped", launch.Profile{}, map[string]string{"banyan": "gw-cedar-1"}, launch.Wish{Vendor: "banyan"}, daemonModel},
		{"the daemon default is skipped for another vendor", launch.Profile{}, nil, launch.Wish{Vendor: "cedar"}, ""},
		{"the asked model beats the agent one", launch.Profile{Model: agentModel}, nil, launch.Wish{Agent: "rin", Model: askedModel}, askedModel},
		{"an asked command names its own model", launch.Profile{Model: agentModel}, nil, launch.Wish{Agent: "rin", Cmd: "banyan --model whatever"}, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			world := twoVendors()
			world.DaemonModel = daemonModel
			world.VendorModels = tc.vendors
			world.Profiles = map[string]launch.Profile{"rin": tc.profile}
			if got := choose(t, world, tc.wish); got.Model != tc.want {
				t.Fatalf("model = %q, want %q", got.Model, tc.want)
			}
		})
	}
}

func TestWithoutADefaultTheModelStaysEmpty(t *testing.T) {
	if got := choose(t, twoVendors(), launch.Wish{}); got.Model != "" {
		t.Fatalf("model = %q, want none", got.Model)
	}
}

func TestAModelTheCatalogueRefusesIsRefused(t *testing.T) {
	cases := []struct {
		name string
		wish launch.Wish
		want []string
	}{
		{"unknown", launch.Wish{Model: "gw-banyan-opal-4"}, []string{"gw-banyan-opal-4"}},
		{"of another vendor", launch.Wish{Vendor: "cedar", Model: "gw-banyan-opal-5"}, []string{"cedar", "gw-banyan-opal-5"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := refusedChoice(t, twoVendors(), tc.wish)
			for _, named := range tc.want {
				if !strings.Contains(err.Error(), named) {
					t.Fatalf("err = %v, want it to name %q", err, named)
				}
			}
		})
	}
}

func TestADisabledBackendIsRefusedHoweverItIsReached(t *testing.T) {
	cases := map[string]launch.Wish{
		"by its name":    {Vendor: "cedar"},
		"by its command": {Cmd: "cedar --model gum-5-cedar"},
		"by its model":   {Model: "gw-cedar-1"},
		"by its agent":   {Agent: "rin"},
	}
	for name, wish := range cases {
		t.Run(name, func(t *testing.T) {
			world := twoVendors()
			world.Disabled = []string{"cedar"}
			world.Profiles = map[string]launch.Profile{"rin": {Vendor: "cedar"}}
			requireDisabled(t, refusedChoice(t, world, wish), "cedar")
		})
	}
}

func TestAnEnabledBackendIsNotRefusedForAnotherOne(t *testing.T) {
	world := twoVendors()
	world.Disabled = []string{"banyan"}
	if got := choose(t, world, launch.Wish{Vendor: "cedar"}); got.Vendor != "cedar" {
		t.Fatalf("vendor = %q, want cedar", got.Vendor)
	}
}

func TestAnUnreadableConfigurationRefusesTheSession(t *testing.T) {
	world := twoVendors()
	world.ConfigErr = errConfigUnreadable
	if err := refusedChoice(t, world, launch.Wish{Vendor: "cedar"}); !errors.Is(err, errConfigUnreadable) {
		t.Fatalf("err = %v, want the unreadable configuration", err)
	}
}

func TestTheEffortIsAddedToTheCommandOnceChecked(t *testing.T) {
	world := twoVendors()
	got := choose(t, world, launch.Wish{Model: "gw-banyan-opal-5", Effort: "high"})
	if got.Cmd != "banyan --effort high" {
		t.Fatalf("cmd = %q, want the effort added", got.Cmd)
	}
	if want := []launchtest.Effort{{Cmd: "banyan", Model: "gw-banyan-opal-5", Level: "high"}}; !slices.Equal(world.Efforts, want) {
		t.Fatalf("efforts checked = %+v, want %+v", world.Efforts, want)
	}
}

func TestAnEffortTheModelDoesNotOfferIsRefused(t *testing.T) {
	notOffered := errors.New("effort not offered")
	world := twoVendors()
	world.EffortErr = notOffered
	if err := refusedChoice(t, world, launch.Wish{Model: "gw-banyan-opal-5", Effort: "max"}); !errors.Is(err, notOffered) {
		t.Fatalf("err = %v, want the effort refused", err)
	}
	if got := choose(t, world, launch.Wish{Model: "gw-banyan-opal-5"}); got.Cmd != "banyan" {
		t.Fatalf("cmd = %q, want no effort when none is asked", got.Cmd)
	}
}

func TestTheEffortOfARunningSessionReplacesTheOneItHad(t *testing.T) {
	world := twoVendors()
	current := launch.Runtime{Cmd: "banyan --effort low --fast", Vendor: "banyan", Model: "gw-banyan-opal-5"}
	got, err := chooserIn(world).ChangeEffort(t.Context(), current, "high")
	if err != nil {
		t.Fatalf("ChangeEffort = %v", err)
	}
	if want := (launch.Runtime{Cmd: "banyan --fast --effort high", Vendor: "banyan", Model: "gw-banyan-opal-5"}); got != want {
		t.Fatalf("runtime = %+v, want %+v", got, want)
	}
	if want := []launchtest.Effort{{Cmd: "banyan --fast", Model: "gw-banyan-opal-5", Level: "high"}}; !slices.Equal(world.Efforts, want) {
		t.Fatalf("efforts checked = %+v, want the command without its former level: %+v", world.Efforts, want)
	}
}

func TestARunningSessionIsRefusedAnEffortItsModelDoesNotOffer(t *testing.T) {
	notOffered := errors.New("effort not offered")
	world := twoVendors()
	world.EffortErr = notOffered
	if _, err := chooserIn(world).ChangeEffort(t.Context(), launch.Runtime{Cmd: "banyan"}, "max"); !errors.Is(err, notOffered) {
		t.Fatalf("err = %v, want the effort refused", err)
	}
}

func TestTheEffortOfACommandIsCheckedAsItsCallerWroteIt(t *testing.T) {
	world := twoVendors()
	choose(t, world, launch.Wish{Cmd: "banyan --effort low", Effort: "high"})
	if want := []launchtest.Effort{{Cmd: "banyan --effort low", Level: "high"}}; !slices.Equal(world.Efforts, want) {
		t.Fatalf("efforts checked = %+v, want %+v", world.Efforts, want)
	}
}

func TestADaemonBoundToItsCatalogueRefusesWhatEscapesIt(t *testing.T) {
	world := twoVendors()
	world.CatalogueOnly = true
	if err := refusedChoice(t, world, launch.Wish{Model: "gw-banyan-opal-5", Cmd: "banyan --model opal-expensive"}); !errors.Is(err, launch.ErrExplicitCmdRefused) {
		t.Fatalf("err = %v, want the command refused", err)
	}
	if err := refusedChoice(t, world, launch.Wish{}); !errors.Is(err, launch.ErrModelRequired) {
		t.Fatalf("err = %v, want a model required", err)
	}
	if got := choose(t, world, launch.Wish{Model: "gw-banyan-opal-5"}); got.Model != "gw-banyan-opal-5" {
		t.Fatalf("model = %q, want the asked one", got.Model)
	}
	world.DaemonModel = "gw-banyan-spruce-5"
	if got := choose(t, world, launch.Wish{}); got.Model != "gw-banyan-spruce-5" {
		t.Fatalf("model = %q, want the default to fill the requirement", got.Model)
	}
}

func TestWithoutTheCataloguePolicyACommandAndNoModelAreAccepted(t *testing.T) {
	if got := choose(t, twoVendors(), launch.Wish{Cmd: "banyan --model whatever"}); got.Model != "" || !got.CmdGiven {
		t.Fatalf("runtime = %+v, want the asked command without a model", got)
	}
}

func TestTheVendorOfASessionIsReadFromWhatItRuns(t *testing.T) {
	cases := []struct {
		name    string
		runtime launch.Runtime
		want    string
	}{
		{"its own vendor", launch.Runtime{Vendor: "cedar", Agent: "rin"}, "cedar"},
		{"the vendor of its agent", launch.Runtime{Agent: "rin", Cmd: "cedar"}, "banyan"},
		{"its command", launch.Runtime{Cmd: "cedar --fast"}, "cedar"},
		{"its model", launch.Runtime{Model: "gw-cedar-1"}, "cedar"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			world := twoVendors()
			world.Profiles = map[string]launch.Profile{"rin": {Vendor: "banyan"}}
			got, err := chooserIn(world).Vendor(t.Context(), tc.runtime)
			if err != nil || got != tc.want {
				t.Fatalf("Vendor = %q, %v, want %q", got, err, tc.want)
			}
		})
	}
}

func TestASwitchIsRefusedForWhatTheSessionCannotRun(t *testing.T) {
	cases := []struct {
		name   string
		change func(*launchtest.World)
		wanted launch.Runtime
		want   error
	}{
		{"the runtime it already has", nil, launch.Runtime{Vendor: "banyan", Cmd: "banyan", CmdGiven: true}, launch.ErrSwitchSameRuntime},
		{"a provider that is not installed", func(world *launchtest.World) { world.Missing = []string{"cedar"} }, launch.Runtime{Vendor: "cedar", Cmd: "cedar", CmdGiven: true}, launch.ErrVendorNotInstalled},
		{"a command outside the catalogue", func(world *launchtest.World) { world.CatalogueOnly = true }, launch.Runtime{Model: "gw-banyan-opal-5", Cmd: "banyan --model opal-expensive", CmdGiven: true}, launch.ErrExplicitCmdRefused},
		{"an unreadable configuration", func(world *launchtest.World) { world.ConfigErr = errConfigUnreadable }, launch.Runtime{Vendor: "cedar", Cmd: "cedar", CmdGiven: true}, errConfigUnreadable},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			world := twoVendors()
			if tc.change != nil {
				tc.change(world)
			}
			err := chooserIn(world).CheckSwitch(t.Context(), launch.Runtime{Vendor: "banyan", Cmd: "banyan"}, tc.wanted)
			if !errors.Is(err, tc.want) {
				t.Fatalf("CheckSwitch = %v, want %v", err, tc.want)
			}
		})
	}
}

func TestASwitchToADisabledBackendIsRefusedHoweverItIsReached(t *testing.T) {
	cases := map[string]launch.Runtime{
		"by its name":    {Vendor: "cedar", Cmd: "cedar --model gum-5-cedar", CmdGiven: true},
		"by its command": {Cmd: "cedar --model gum-5-cedar", CmdGiven: true},
		"by its model":   {Model: "gw-cedar-1"},
	}
	for name, wanted := range cases {
		t.Run(name, func(t *testing.T) {
			world := twoVendors()
			world.Disabled = []string{"cedar"}
			requireDisabled(t, chooserIn(world).CheckSwitch(t.Context(), launch.Runtime{Vendor: "banyan", Cmd: "banyan"}, wanted), "cedar")
		})
	}
}

func TestASwitchChecksTheModelAgainstTheNewVendor(t *testing.T) {
	chooser := chooserIn(twoVendors())
	current := launch.Runtime{Vendor: "banyan", Cmd: "banyan", Model: "gw-banyan-opal-5"}
	err := chooser.CheckSwitch(t.Context(), current, launch.Runtime{Vendor: "cedar", Cmd: "cedar", CmdGiven: true, Model: "gw-banyan-opal-5"})
	if err == nil || !strings.Contains(err.Error(), "cedar") || !strings.Contains(err.Error(), "gw-banyan-opal-5") {
		t.Fatalf("CheckSwitch = %v, want a refusal naming the vendor and the model", err)
	}
	for _, wanted := range []launch.Runtime{
		{Vendor: "cedar", Cmd: "cedar", CmdGiven: true, Model: "gw-cedar-1"},
		{Vendor: "cedar", Cmd: "cedar", CmdGiven: true},
		{Vendor: "banyan", Cmd: "banyan --effort high", CmdGiven: true, Model: "gw-banyan-opal-5"},
	} {
		if err := chooser.CheckSwitch(t.Context(), current, wanted); err != nil {
			t.Fatalf("CheckSwitch(%+v) = %v, want it accepted", wanted, err)
		}
	}
}

func TestASwitchToAnotherCataloguedModelIsAcceptedUnderTheCataloguePolicy(t *testing.T) {
	world := twoVendors()
	world.CatalogueOnly = true
	current := launch.Runtime{Vendor: "banyan", Cmd: "banyan", Model: "gw-banyan-opal-5"}
	if err := chooserIn(world).CheckSwitch(t.Context(), current, launch.Runtime{Model: "gw-banyan-spruce-5"}); err != nil {
		t.Fatalf("CheckSwitch = %v, want a switch of model accepted", err)
	}
}
