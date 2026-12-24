//go:build !windows

package connectorcmd

import (
	"errors"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func linkSpec(family string) contracts.OperationSpec {
	return contracts.OperationSpec{
		Name:   "link",
		Effect: contracts.EffectAdmin,
		Params: []contracts.OperationParam{
			{Name: family, Role: contracts.ParamTarget, Required: true},
			{Name: "meeting", Role: contracts.ParamValue, Required: true},
			{Name: "session", Role: contracts.ParamValue, Required: true},
		},
	}
}

func TestAValueParamIsAFlagAndOnlyTheTargetTakesAWord(t *testing.T) {
	const family = "alpha"
	commands := &Commands{}
	spec := linkSpec(family)

	request, err := commands.request(spec, contracts.Input{
		Rest: []string{"acct"},
		Args: map[string]string{"meeting": "m1", "session": "s1"},
	})
	if err != nil {
		t.Fatalf("link <account> --meeting --session: %v", err)
	}
	if request.Target != "acct" {
		t.Fatalf("target = %q, want acct", request.Target)
	}
	if request.Values["meeting"] != "m1" || request.Values["session"] != "s1" {
		t.Fatalf("values = %v, want meeting m1 and session s1", request.Values)
	}
}

func TestThePositionalLinkFormIsRefusedAsMixedForms(t *testing.T) {
	commands := &Commands{}
	spec := linkSpec("alpha")

	_, err := commands.request(spec, contracts.Input{Rest: []string{"acct", "m1", "s1"}})
	if !errors.Is(err, errMixedForms) {
		t.Fatalf("link <account> <meeting> <session>: err = %v, want errMixedForms", err)
	}
}
