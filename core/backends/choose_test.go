package backends

import (
	"errors"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/envx"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/warntest"
	"github.com/Herrscherd/herrscher/core/modelcatalog"
)

func TestTheKindComesFromTheSessionThenTheCommandThenTheOperator(t *testing.T) {
	chooser := Chooser{Installed: []plugin.Plugin{withCommand("banyan", "banyan"), withCommand("cedar", "cedar")}}
	cases := []struct {
		name, env, want string
		wish            Wish
	}{
		{name: "an explicit vendor beats the command", wish: Wish{Vendor: "cedar", Cmd: "banyan --x"}, want: "cedar"},
		{name: "an explicit vendor beats the environment", env: "banyan", wish: Wish{Vendor: "cedar"}, want: "cedar"},
		{name: "the command names the vendor", wish: Wish{Cmd: "banyan --x"}, want: "banyan"},
		{name: "the command behind env names the vendor", wish: Wish{Cmd: "env HERRSCHER_X=1 /opt/bin/cedar"}, want: "cedar"},
		{name: "the environment names the vendor when nothing else does", env: "cedar", want: "cedar"},
		{name: "the command beats the environment", env: "cedar", wish: Wish{Cmd: "banyan --x"}, want: "banyan"},
		{name: "the command behind env beats the environment", env: "cedar", wish: Wish{Cmd: "env FOO=1 banyan"}, want: "banyan"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv(envx.BackendVar, tc.env)
			kind, err := chooser.Kind(tc.wish)
			if err != nil || kind != tc.want {
				t.Fatalf("Kind(%+v) = %q, %v; want %q", tc.wish, kind, err, tc.want)
			}
			chosen, err := chooser.ForLaunch(t.Context(), tc.wish)
			if err != nil || chosen.Plugin.Manifest.Kind != tc.want {
				t.Fatalf("ForLaunch(%+v) = %q, %v; want %q", tc.wish, chosen.Plugin.Manifest.Kind, err, tc.want)
			}
		})
	}
}

func TestSeveralBackendsWithoutAChoiceAreRefusedWhateverTheImportOrder(t *testing.T) {
	t.Setenv(envx.BackendVar, "")
	for _, kinds := range [][]string{{"cedar", "banyan", "pine"}, {"pine", "cedar", "banyan"}} {
		var registry plugin.Registry
		for _, kind := range kinds {
			registry.Register(withoutCommand(kind))
		}
		chooser := Chooser{Installed: registry.Backends()}
		if _, err := chooser.Kind(Wish{}); !errors.Is(err, ErrUnset) {
			t.Fatalf("Kind without a choice among %v: err = %v, want ErrUnset", kinds, err)
		}
		if _, err := chooser.ForLaunch(t.Context(), Wish{}); !errors.Is(err, ErrUnset) {
			t.Fatalf("ForLaunch without a choice among %v: err = %v, want ErrUnset", kinds, err)
		}
		if kind, err := chooser.KindIfAny(t.Context(), Wish{}); err != nil || kind != "" {
			t.Fatalf("KindIfAny without a choice among %v = %q, %v; want none", kinds, kind, err)
		}
	}
}

func TestTheOnlyInstalledBackendNeedsNoChoice(t *testing.T) {
	t.Setenv(envx.BackendVar, "")
	chooser := Chooser{Installed: []plugin.Plugin{{Manifest: contracts.Manifest{Kind: "without-backend"}}, withoutCommand("cedar")}}
	kind, err := chooser.Kind(Wish{})
	if err != nil || kind != "cedar" {
		t.Fatalf("Kind = %q, %v; want the only backend", kind, err)
	}
	chosen, err := chooser.ForLaunch(t.Context(), Wish{})
	if err != nil || chosen.Plugin.Manifest.Kind != "cedar" {
		t.Fatalf("ForLaunch = %q, %v; want the only backend", chosen.Plugin.Manifest.Kind, err)
	}
	if _, err := (Chooser{}).Kind(Wish{}); !errors.Is(err, ErrNone) {
		t.Fatalf("Kind with nothing installed: err = %v, want ErrNone", err)
	}
}

func TestLaunchingAnUninstalledBackendIsRefusedByName(t *testing.T) {
	t.Setenv(envx.BackendVar, "cedar")
	_, err := Chooser{Installed: []plugin.Plugin{withoutCommand("cedar")}}.ForLaunch(t.Context(), Wish{Vendor: "pine"})
	unknown, typed := errors.AsType[*UnknownError](err)
	if !typed || unknown.Name != "pine" {
		t.Fatalf("ForLaunch error = %v, want an UnknownError for pine", err)
	}
	if notice := unknown.Notice(); notice.Code != contracts.CodeEntityUnknown {
		t.Fatalf("notice code = %v, want %v", notice.Code, contracts.CodeEntityUnknown)
	}
}

func TestTheModelNamesTheBackendThatServesIt(t *testing.T) {
	t.Setenv(envx.BackendVar, "")
	chooser := listed(t, twoVendors())
	chosen, err := chooser.ForLaunch(t.Context(), Wish{Model: "b-native"})
	if err != nil {
		t.Fatalf("ForLaunch: %v", err)
	}
	if chosen.Plugin.Manifest.Kind != "beta" || chosen.Model.ID != "b-native" {
		t.Fatalf("ForLaunch = %s on %s, want b-native on beta", chosen.Model.ID, chosen.Plugin.Manifest.Kind)
	}
	if kind, kindErr := chooser.Kind(Wish{Model: "b-native"}); kindErr != nil || kind != "beta" {
		t.Fatalf("Kind = %q, %v; want beta", kind, kindErr)
	}
	_, err = chooser.ForLaunch(t.Context(), Wish{Vendor: "alpha", Model: "b-native"})
	mismatch, typed := errors.AsType[*modelcatalog.BackendMismatchError](err)
	if !typed || mismatch.Owner != "beta" || mismatch.Requested != "alpha" || mismatch.Model != "b-native" {
		t.Fatalf("a model wished on a backend that does not serve it: err = %v, want the mismatch", err)
	}
	t.Setenv(envx.BackendVar, "alpha")
	if _, err := chooser.Kind(Wish{Model: "b-native"}); err == nil {
		t.Fatal("a model the operator's backend does not serve must be refused")
	}
}

func TestAModelNoListHoldsYetIsListedBeforeTheChoice(t *testing.T) {
	t.Setenv(envx.BackendVar, "")
	wish := Wish{Model: "b-native"}
	if _, err := unlisted(t, twoVendors()).Kind(wish); err == nil {
		t.Fatal("Kind listed the model by itself, the test proves nothing")
	}
	for name, ask := range map[string]func(Chooser) (string, error){
		"kind once listed": func(chooser Chooser) (string, error) { return chooser.KindOnceListed(t.Context(), wish) },
		"kind if any":      func(chooser Chooser) (string, error) { return chooser.KindIfAny(t.Context(), wish) },
		"launch": func(chooser Chooser) (string, error) {
			chosen, err := chooser.ForLaunch(t.Context(), wish)
			return chosen.Plugin.Manifest.Kind, err
		},
	} {
		if kind, err := ask(unlisted(t, twoVendors())); err != nil || kind != "beta" {
			t.Errorf("%s = %q, %v; want beta", name, kind, err)
		}
	}
}

func TestALaunchWithoutAModelIsRefusedUnderGatewayOnly(t *testing.T) {
	t.Setenv(modelcatalog.EnvRoutePolicy, string(contracts.PolicyGatewayOnly))
	if _, err := (Chooser{Installed: []plugin.Plugin{withoutCommand("cedar")}}).ForLaunch(t.Context(), Wish{Vendor: "cedar"}); !errors.Is(err, ErrModelRequired) {
		t.Fatalf("ForLaunch with no model under gateway-only: err = %v, want ErrModelRequired", err)
	}
}

func TestAHiddenRoutePolicyIsHonoured(t *testing.T) {
	t.Setenv(envx.BackendVar, "")
	chooser := listed(t, twoVendors())
	if _, err := chooser.Kind(Wish{Model: "a-native"}); err != nil {
		t.Fatalf("a-native does not resolve without a policy, the test proves nothing: %v", err)
	}
	t.Setenv(modelcatalog.EnvRoutePolicy, string(contracts.PolicyGatewayOnly))
	restore := envx.Hide([]string{modelcatalog.EnvRoutePolicy})
	defer restore()
	if _, err := chooser.Kind(Wish{Model: "a-native"}); err == nil {
		t.Fatal("a native model resolved under a gateway-only policy that is only hidden from the process environment")
	}
}

func TestAModelHiddenByTheOperatorResolvesWithAWarningAndNeverSwitches(t *testing.T) {
	logs := warntest.CaptureDefaultLog(t)
	t.Setenv(envx.BackendVar, "")
	t.Setenv("HERRSCHER_MODELS_HIDDEN", "a-visible")
	retired := native("a-retired")
	retired.Hidden = true
	chosen, err := listed(t, []plugin.Plugin{serving("alpha", native("a-visible"), retired)}).ForLaunch(t.Context(), Wish{Model: "a-visible"})
	if err != nil {
		t.Fatalf("ForLaunch on an env-hidden model: %v", err)
	}
	if chosen.Plugin.Manifest.Kind != "alpha" || chosen.Model.ID != "a-visible" {
		t.Fatalf("resolved %q on %q, want a-visible on alpha: the choice must not switch", chosen.Model.ID, chosen.Plugin.Manifest.Kind)
	}
	if !strings.Contains(logs.String(), "hidden from the selector") || !strings.Contains(logs.String(), "a-visible") {
		t.Fatalf("no warning for the env-hidden model, logs: %s", logs.String())
	}
}
