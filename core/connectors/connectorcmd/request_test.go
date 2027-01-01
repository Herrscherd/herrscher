//go:build !windows

package connectorcmd

import (
	"errors"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/connector"
)

func linkSpec(family string) connector.OperationSpec {
	return connector.OperationSpec{
		Name:   "link",
		Effect: contracts.EffectAdmin,
		Params: []connector.OperationParam{
			{Name: family, Role: connector.ParamTarget, Required: true},
			{Name: "meeting", Role: connector.ParamValue, Required: true},
			{Name: "session", Role: connector.ParamValue, Required: true},
		},
	}
}

func TestAValueParamIsAFlagAndOnlyTheTargetTakesAWord(t *testing.T) {
	const family = "alpha"
	commands := &Commands{}
	spec := linkSpec(family)

	request, err := commands.request(spec, command.Input{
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

	_, err := commands.request(spec, command.Input{Rest: []string{"acct", "m1", "s1"}})
	if !errors.Is(err, errMixedForms) {
		t.Fatalf("link <account> <meeting> <session>: err = %v, want errMixedForms", err)
	}
}
