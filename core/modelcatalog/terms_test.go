package modelcatalog

import (
	"errors"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func TestTermsComeFromTheCatalogue(t *testing.T) {
	sized := nativeModel("a-1")
	sized.ContextWindow, sized.Default = 400_000, true
	plugins := []contracts.Plugin{servingPlugin("alpha", sized)}
	models := listedModels(t, plugins, func(needs *Needs) {
		needs.Prices = &fakePrices{listed: listedPrices{"a-1": {Rates: Rates{Input: 3, Output: 15}}}}
	})
	resolve := models.Terms(plugins)
	named, err := resolve("alpha", "a-1")
	if err != nil || named != (Terms{Vendor: "alpha", Model: "a-1", Window: 400_000, Rates: Rates{Input: 3, Output: 15}}) {
		t.Fatalf("terms = %+v %v, want the window and the rates of a-1", named, err)
	}
	unnamed, err := resolve("alpha", "")
	if err != nil || unnamed != (Terms{Vendor: "alpha", Window: 400_000}) {
		t.Fatalf("terms without a model = %+v %v, want the window of the default model alone", unnamed, err)
	}
	gone, err := resolve("alpha", "a-gone")
	if _, ok := errors.AsType[*UnknownModelError](err); !ok || gone != (Terms{Vendor: "alpha", Model: "a-gone"}) {
		t.Fatalf("terms of a model gone = %+v %v, want its name and UnknownModelError", gone, err)
	}
}

func TestALaunchCommandNamesItsModelAndItsEffort(t *testing.T) {
	cases := map[string]struct{ model, effort string }{
		"tool --model a-1 --effort high": {"a-1", "high"},
		"tool --model=a-1 --effort=low":  {"a-1", "low"},
		"tool --model":                   {},
		"tool":                           {},
	}
	for command, want := range cases {
		if model, effort := LaunchModel(command), LaunchEffort(command); model != want.model || effort != want.effort {
			t.Fatalf("%q names %q and %q, want %+v", command, model, effort, want)
		}
	}
}
